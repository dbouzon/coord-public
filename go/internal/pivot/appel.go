// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// capacite declaree par le profil pivot dans l'annuaire.
const Capacite = "llm-chat"

// P : la fonction du pivot (spec v0.3 §2). Ordre des verifications fail-closed :
// profil -> annuaire -> idempotence -> requete -> budget -> appel unique ->
// validation -> normalisation. Aucun etat entre deux appels : le registre, le
// journal et le budget appartiennent au hub.
func P(conf *ProfilConfiance, deps Deps, req Requete) (*Reponse, *RejetPivot) {
	// 1. Profil de confiance.
	if conf == nil || conf.ID != req.Profil {
		return nil, rejet(CodeProfilInconnu, "profil inconnu ou absent")
	}
	// 2. Annuaire : profil annonce et autorise avant tout appel.
	if deps.Annuaire == nil || !deps.Annuaire.Autorise(req.Profil, Capacite) {
		return nil, rejet(CodeAnnexeRefusee, "profil non annonce ou non autorise")
	}
	// 3. Idempotence (hub).
	if deps.Registre == nil || deps.Budget == nil {
		return nil, rejet(CodeProfilInconnu, "dependances absentes")
	}
	empreinte := EmpreinteEchange(req.Canonique)
	if rep, rej := deps.Registre.Verifier(req.EchangeID, empreinte); rej != nil || rep != nil {
		return rep, rej
	}
	// 4. Requete canonique.
	if rej := ValiderCanonique(req.Canonique); rej != nil {
		deps.Registre.Abandonner(req.EchangeID)
		return nil, rej
	}
	// 5. Budget : reservation pre-appel sur estimation conservatrice (spec §5).
	if conf.Budget.Facturable {
		estimation, ok := estimationConservative(conf, req.Canonique)
		if !ok {
			deps.Registre.Abandonner(req.EchangeID)
			return nil, rejet(CodePolicy, "estimation impossible, appel facturable refuse")
		}
		if rej := deps.Budget.Reserver(req.EchangeID, estimation); rej != nil {
			deps.Registre.Abandonner(req.EchangeID)
			return nil, rej
		}
	}
	// 6. Appel HTTP unique ; tout echec libere le budget et l'echange.
	rep, rej := appelHTTP(conf, deps, req)
	if rej != nil {
		deps.Budget.Liberer(req.EchangeID)
		deps.Registre.Abandonner(req.EchangeID)
		return nil, rej
	}
	// 7-8. Normalisation + enregistrement + reglement borne par la reservation.
	deps.Registre.Enregistrer(req.EchangeID, empreinte, rep)
	if conf.Budget.Facturable {
		deps.Budget.Regler(req.EchangeID, reelConservateur(conf, rep.Usage))
	}
	return rep, nil
}

// estimationConservative : entree bornee par la taille reelle de la requete,
// sortie bornee par max_tokens ou la borne du profil ; en micro-centimes.
func estimationConservative(conf *ProfilConfiance, c RequeteCanonique) (int64, bool) {
	entree := len(c.Model)
	for _, m := range c.Messages {
		entree += len(m.Content) + len(m.Role)
	}
	if entree > conf.Budget.BornesTokens[0] {
		entree = conf.Budget.BornesTokens[0]
	}
	sortie := conf.Budget.BornesTokens[1]
	if c.MaxTokens > 0 && c.MaxTokens < sortie {
		sortie = c.MaxTokens
	}
	if entree <= 0 || sortie <= 0 {
		return 0, false
	}
	return (int64(entree)*conf.Budget.TarifEntreeMicroC + int64(sortie)*conf.Budget.TarifSortieMicroC) / 1000, true
}

// reelConservateur : reglement au reel (usage du fournisseur), jamais au-dela de
// l'estimation ; converti en micro-centimes puis centimes.
func reelConservateur(conf *ProfilConfiance, u UsageTokens) int64 {
	reel := (int64(u.PromptTokens)*conf.Budget.TarifEntreeMicroC + int64(u.CompletionTokens)*conf.Budget.TarifSortieMicroC) / 1000
	if reel < 0 {
		reel = 0
	}
	return reel
}

// appelHTTP : securite de la spec §4. HTTPS obligatoire (exception localhost
// pour les serveurs factices), allow-list verifiee au chargement du profil,
// redirections interdites, corps borne, timeout borne, un seul essai.
func appelHTTP(conf *ProfilConfiance, deps Deps, req Requete) (*Reponse, *RejetPivot) {
	corps, err := corpsRequete(conf, req.Canonique)
	if err != nil {
		return nil, rejet(CodePayload, "corps de requete inconstructible")
	}
	hreq, err := http.NewRequest(conf.Methode, conf.Endpoint, bytes.NewReader(corps))
	if err != nil {
		return nil, rejet(CodePayload, "requete inconstructible")
	}
	hreq.Header.Set("Content-Type", "application/json")
	cle, err := os.ReadFile(conf.Auth.CheminCle)
	if err != nil {
		return nil, rejet(CodeProfilInconnu, "cle de confiance illisible")
	}
	if conf.Auth.Type == "bearer" {
		hreq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(cle)))
	}
	client := &http.Client{
		Timeout: time.Duration(conf.TimeoutMs) * time.Millisecond,
		// Redirections interdites : toute 3xx est un echec, aucun suivi.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirection interdite")
		},
	}
	if deps.Transport != nil {
		client.Transport = deps.Transport
	}
	rep, err := client.Do(hreq)
	if err != nil {
		if hreq.Context().Err() == context.DeadlineExceeded || strings.Contains(err.Error(), "Timeout") {
			return nil, rejet(CodeTimeout, "delai fournisseur depasse")
		}
		// Erreur reseau avant tout verdict : le resultat externe est inconnu.
		return nil, rejet(CodeIssueInconnue, "echec transport")
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return nil, rejet(CodePayload, "statut http "+rep.Status)
	}
	lus, err := io.ReadAll(io.LimitReader(rep.Body, conf.BorneOctets+1))
	if err != nil {
		return nil, rejet(CodeIssueInconnue, "lecture interrompue")
	}
	if int64(len(lus)) > conf.BorneOctets {
		return nil, rejet(CodePayload, "corps hors borne")
	}
	return ValiderReponse(lus)
}

// corpsRequete : champs canoniques + champs fixes du profil (le profil de
// confiance est autoritaire en cas de conflit).
func corpsRequete(conf *ProfilConfiance, c RequeteCanonique) ([]byte, error) {
	m := map[string]any{"model": c.Model, "messages": c.Messages}
	if c.Temperature != nil {
		m["temperature"] = *c.Temperature
	}
	if c.MaxTokens > 0 {
		m["max_tokens"] = c.MaxTokens
	}
	for k, v := range conf.ChampsFixes {
		m[k] = v
	}
	return json.Marshal(m)
}

[exit 0]