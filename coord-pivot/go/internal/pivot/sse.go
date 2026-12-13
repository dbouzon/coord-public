// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

// Flux SSE texte seul (lot P2, spec v0.5 §6). Contrat ferme, fixe avant le
// lancement (criteres d'entree) : schemas chunk-delta.schema.json,
// chunk-terminal.schema.json, chunk-usage.schema.json, empreintes au
// manifeste. Ordre impose : chunks delta (texte seul), UN chunk terminal,
// UN chunk d'usage, puis le marqueur [DONE]. EOF premature = erreur ;
// annulation cooperative par contexte ; silence inter-chunk > timeout_ms =
// E_TIMEOUT ; texte accumule hors borne = abandon. Le texte complet n'est
// publie (retourne au hub) qu'APRES validation integrale des chunks et du
// marqueur : aucun fragment intermediaire ne quitte le pivot.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// PFlux : appel en flux SSE, meme ordre fail-closed que P (spec v0.5 §2),
// memes regles budgetaires §5. Le profil doit etre habilite (flux_sse).
// progression (optionnelle) ne transporte AUCUN contenu : seulement le
// nombre d'octets de texte accumules, pour une annulation cooperative.
func PFlux(ctx context.Context, conf *ProfilConfiance, deps Deps, req Requete, progression func(octets int64)) (*Reponse, *RejetPivot) {
	if conf == nil || conf.ID != req.Profil {
		return nil, rejet(CodeProfilInconnu, "profil inconnu ou absent")
	}
	if !conf.FluxSSE {
		return nil, rejet(CodePolicy, "profil non habilite pour le flux SSE")
	}
	if deps.RegistreInterne == nil || !deps.RegistreInterne.Autorise(req.Profil, req.Flux, deps.Demandeur) {
		return nil, rejet(CodeAnnexeRefusee, "flux ou profil non habilite")
	}
	if deps.Registre == nil || deps.Budget == nil {
		return nil, rejet(CodeProfilInconnu, "dependances absentes")
	}
	empreinte := EmpreinteEchange(req.Flux, req.Profil, req.Canonique)
	if rep, rej := deps.Registre.Verifier(req.EchangeID, empreinte); rej != nil || rep != nil {
		return rep, rej
	}
	if rej := ValiderCanonique(req.Canonique); rej != nil {
		deps.Registre.Abandonner(req.EchangeID)
		return nil, rej
	}
	if conf.Budget.Facturable {
		centimes, rej := estimationConservative(conf, req.Canonique)
		if rej != nil {
			deps.Registre.Abandonner(req.EchangeID)
			return nil, rej
		}
		if rej := deps.Budget.Reserver(req.EchangeID, centimes); rej != nil {
			deps.Registre.Abandonner(req.EchangeID)
			return nil, rej
		}
	}
	if n, ok := deps.Registre.(NotifieurEmission); ok {
		if rej := n.NotifierEmission(req.EchangeID); rej != nil {
			return nil, rej
		}
	}
	rep, rej := appelHTTPFlux(ctx, conf, req, progression)
	if rej != nil {
		// Le pivot signale, le hub tranche (matrice §5.2) : emission prouvee.
		return nil, rej
	}
	deps.Registre.Enregistrer(req.EchangeID, empreinte, rep)
	if conf.Budget.Facturable {
		deps.Budget.Regler(req.EchangeID, reelConservateur(conf, rep.Usage))
	}
	return rep, nil
}

// appelHTTPFlux : requete POST avec stream:true, reponse text/event-stream.
// Meme securite que appelHTTP (§4) : URL du profil, redirections interdites,
// DNS epingle, cle 0600 sans lien symbolique, proxy ignore. La limite de
// taille s'applique au texte accumule (apres trame SSE), ligne par ligne.
func appelHTTPFlux(ctx context.Context, conf *ProfilConfiance, req Requete, progression func(octets int64)) (*Reponse, *RejetPivot) {
	corps, err := corpsRequeteFlux(conf, req.Canonique)
	if err != nil {
		return nil, rejet(CodePayload, "corps inconstructible")
	}
	if int64(len(corps)) > conf.BorneRequeteOctets {
		return nil, rejet(CodePayload, "corps hors borne requete")
	}
	// Contexte du flux : annulable par le chien de garde du silence
	// inter-chunk (timeout_ms). C'est CE contexte qui porte la requete :
	// aucune lecture ne peut survivre au silence au-dela du delai.
	ctxFlux, annuler := context.WithCancel(ctx)
	defer annuler()
	var dernierOctet atomic.Int64
	dernierOctet.Store(time.Now().UnixNano())
	delai := time.Duration(conf.TimeoutMs) * time.Millisecond
	go func() {
		t := time.NewTicker(25 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-ctxFlux.Done():
				return
			case <-t.C:
				if time.Since(time.Unix(0, dernierOctet.Load())) > delai {
					annuler()
					return
				}
			}
		}
	}()
	hreq, err := http.NewRequestWithContext(ctxFlux, conf.Methode, conf.Endpoint, bytes.NewReader(corps))
	if err != nil {
		return nil, rejet(CodePayload, "requete inconstructible")
	}
	hreq.Header.Set("Content-Type", "application/json")
	cle, err := lireCle(conf.Auth.CheminCle)
	if err != nil {
		return nil, rejet(CodeProfilInconnu, "cle de confiance refusee")
	}
	if conf.Auth.Type == "bearer" {
		hreq.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(cle)))
	}
	client := &http.Client{
		// Pas de timeout global : le silence inter-chunk est borne par le
		// chien de garde, l'annulation vient du contexte.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirection interdite")
		},
		Transport: transportEpine(),
	}
	rep, err := client.Do(hreq)
	if err != nil {
		return nil, rejetFluxTransport(ctx, ctxFlux, err)
	}
	defer rep.Body.Close()
	ct := rep.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "text/event-stream") {
		return nil, rejet(CodePayload, "content-type invalide: "+ct)
	}
	if rep.StatusCode != http.StatusOK {
		return nil, rejet(CodePayload, "statut http "+rep.Status)
	}
	return consommerFlux(ctx, ctxFlux, conf, rep.Body, progression, &dernierOctet)
}

// corpsRequeteFlux : corps canonique du profil + stream:true, rien d'autre.
func corpsRequeteFlux(conf *ProfilConfiance, c RequeteCanonique) ([]byte, error) {
	corps, err := corpsRequete(conf, c)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(corps, &m); err != nil {
		return nil, err
	}
	m["stream"] = json.RawMessage("true")
	return json.Marshal(m)
}

// rejetFluxTransport : classe un echec de transport en flux. L'annulation
// demandee par l'appelant comme le silence inter-chunk surviennent APRES
// emission : issue inconnue ou timeout, jamais un second essai.
func rejetFluxTransport(ctx, ctxFlux context.Context, err error) *RejetPivot {
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return rejet(CodeTimeout, "delai fournisseur depasse")
		}
		return rejet(CodeIssueInconnue, "annulation demandee avant ou pendant l'appel")
	}
	if ctxFlux.Err() != nil {
		return rejet(CodeTimeout, "silence inter-chunk depasse")
	}
	if strings.Contains(strings.ToLower(err.Error()), "timeout") {
		return rejet(CodeTimeout, "delai fournisseur depasse")
	}
	return rejet(CodeIssueInconnue, "echec transport, issue inconnue")
}

// consommerFlux : machine a etats du contrat ferme : deltas* -> terminal ->
// usage -> [DONE]. Le chien de garde (appelHTTPFlux) annule ctxFlux en cas
// de silence inter-chunk ; les lectures echouent alors.
func consommerFlux(ctx, ctxFlux context.Context, conf *ProfilConfiance, corps interface{ Read([]byte) (int, error) }, progression func(octets int64), dernierOctet *atomic.Int64) (*Reponse, *RejetPivot) {
	lecteur := bufio.NewScanner(corps)
	lecteur.Buffer(make([]byte, 64*1024), int(conf.BorneReponseOctets)+8192)

	var texte strings.Builder
	var finish string
	var usage *UsageTokens
	terminalRecu, usageRecu, done := false, false, false

	traiter := func(donnees string) *RejetPivot {
		if done {
			return rejet(CodePayload, "donnees apres le marqueur [DONE]")
		}
		if donnees == "[DONE]" {
			if !terminalRecu {
				return rejet(CodePayload, "[DONE] sans chunk terminal")
			}
			if !usageRecu && conf.Budget.Facturable {
				return rejet(CodePayload, "[DONE] sans chunk d'usage : reglement impossible")
			}
			done = true
			return nil
		}
		brut := map[string]json.RawMessage{}
		dec := json.NewDecoder(strings.NewReader(donnees))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&brut); err != nil {
			return rejet(CodePayload, "chunk non JSON")
		}
		if err := verifierInertes(brut, conf.Model); err != nil {
			return err
		}
		if brut["usage"] != nil {
			if usageRecu {
				return rejet(CodePayload, "chunk d'usage duplique")
			}
			if !terminalRecu {
				return rejet(CodePayload, "usage avant le chunk terminal")
			}
			u, err := validerUsageChunk(brut["usage"])
			if err != nil {
				return err
			}
			usage, usageRecu = &u, true
			return nil
		}
		if brut["choices"] == nil {
			return rejet(CodePayload, "chunk sans charge utile")
		}
		if usageRecu {
			return rejet(CodePayload, "chunk de texte apres l'usage")
		}
		choix, err := decouperChoix(brut["choices"])
		if err != nil {
			return err
		}
		if terminalRecu {
			return rejet(CodePayload, "chunk de texte apres le terminal")
		}
		fr, contenu, err := validerChoixChunk(choix)
		if err != nil {
			return err
		}
		if fr != "" {
			terminalRecu = true
			finish = fr
			return nil
		}
		texte.WriteString(contenu)
		if int64(texte.Len()) > conf.BorneReponseOctets {
			return rejet(CodePayload, "texte accumule hors borne : abandon")
		}
		if progression != nil {
			progression(int64(texte.Len()))
		}
		return nil
	}

	donneesEvent := []string{}
	for lecteur.Scan() {
		dernierOctet.Store(time.Now().UnixNano())
		ligne := strings.TrimSuffix(lecteur.Text(), "\r")
		switch {
		case ligne == "":
			if len(donneesEvent) == 0 {
				continue
			}
			if rej := traiter(strings.Join(donneesEvent, "\n")); rej != nil {
				return nil, rej
			}
			donneesEvent = donneesEvent[:0]
		case strings.HasPrefix(ligne, ":"):
			// commentaire SSE : ignore
		case strings.HasPrefix(ligne, "data:"):
			donneesEvent = append(donneesEvent, strings.TrimPrefix(strings.TrimPrefix(ligne, "data:"), " "))
		case strings.HasPrefix(ligne, "event:"), strings.HasPrefix(ligne, "id:"), strings.HasPrefix(ligne, "retry:"):
			return nil, rejet(CodePayload, "champ SSE hors contrat: "+ligne)
		default:
			return nil, rejet(CodePayload, "ligne SSE non conforme")
		}
	}
	if err := lecteur.Err(); err != nil {
		if ctx.Err() != nil {
			return nil, rejet(CodeIssueInconnue, "annulation demandee pendant le flux")
		}
		if ctxFlux.Err() != nil {
			return nil, rejet(CodeTimeout, "silence inter-chunk depasse")
		}
		return nil, rejet(CodeIssueInconnue, "lecture interrompue")
	}
	if len(donneesEvent) > 0 {
		if rej := traiter(strings.Join(donneesEvent, "\n")); rej != nil {
			return nil, rej
		}
	}
	if !done {
		if !terminalRecu || (conf.Budget.Facturable && !usageRecu) {
			return nil, rejet(CodeIssueInconnue, "EOF premature : flux inacheve")
		}
		return nil, rejet(CodePayload, "marqueur [DONE] absent")
	}
	if usage == nil {
		usage = &UsageTokens{}
	}
	return &Reponse{Contenu: texte.String(), FinishReason: finish, Usage: *usage}, nil
}

// verifierInertes : metadonnees inertes du chunk verifiees de forme puis
// ignorees, model retourne = model du profil (divergence = rejet).
func verifierInertes(brut map[string]json.RawMessage, modeleAttendu string) *RejetPivot {
	for k, v := range brut {
		switch k {
		case "choices", "usage":
		case "id":
			var s string
			if json.Unmarshal(v, &s) != nil {
				return rejet(CodePayload, "id invalide")
			}
		case "object":
			var s string
			if json.Unmarshal(v, &s) != nil || s != "chat.completion.chunk" {
				return rejet(CodePayload, "object invalide")
			}
		case "created":
			var n int64
			if json.Unmarshal(v, &n) != nil || n < 0 {
				return rejet(CodePayload, "created invalide")
			}
		case "model":
			var s string
			if json.Unmarshal(v, &s) != nil {
				return rejet(CodePayload, "model invalide")
			}
			if modeleAttendu != "" && s != modeleAttendu {
				return rejet(CodePayload, "model retourne divergent")
			}
		default:
			return rejet(CodePayload, "champ inconnu "+k)
		}
	}
	return nil
}

func decouperChoix(brut json.RawMessage) ([]map[string]json.RawMessage, *RejetPivot) {
	var choix []map[string]json.RawMessage
	if json.Unmarshal(brut, &choix) != nil || len(choix) != 1 {
		return nil, rejet(CodePayload, "choices invalides")
	}
	for k := range choix[0] {
		if k != "index" && k != "delta" && k != "finish_reason" {
			return nil, rejet(CodePayload, "champ inconnu dans choix "+k)
		}
	}
	var index int64
	if json.Unmarshal(choix[0]["index"], &index) != nil || index != 0 {
		return nil, rejet(CodePayload, "index invalide")
	}
	return choix, nil
}

// validerChoixChunk : delta de texte ou chunk terminal (schemas fixes).
// Retour : finish non vide = terminal ; sinon fragment de texte.
func validerChoixChunk(choix []map[string]json.RawMessage) (string, string, *RejetPivot) {
	fr, contenu := "", ""
	if raw := choix[0]["finish_reason"]; raw != nil {
		var s string
		if json.Unmarshal(raw, &s) == nil && s != "" {
			switch s {
			case "stop", "length", "content_filter":
				fr = s
			default:
				return "", "", rejet(CodePayload, "finish_reason inconnu "+s)
			}
		} else if string(raw) != "null" {
			return "", "", rejet(CodePayload, "finish_reason invalide")
		}
	}
	var delta map[string]json.RawMessage
	if json.Unmarshal(choix[0]["delta"], &delta) != nil {
		return "", "", rejet(CodePayload, "delta invalide")
	}
	for k := range delta {
		if k != "content" {
			return "", "", rejet(CodePayload, "champ inconnu dans delta "+k)
		}
	}
	if delta["content"] != nil {
		if json.Unmarshal(delta["content"], &contenu) != nil {
			return "", "", rejet(CodePayload, "content invalide")
		}
		if fr != "" {
			return "", "", rejet(CodePayload, "chunk terminal avec texte")
		}
	}
	if fr != "" && len(delta) != 0 {
		return "", "", rejet(CodePayload, "chunk terminal avec delta non vide")
	}
	return fr, contenu, nil
}

// validerUsageChunk : usage du chunk, memes regles que la reponse (§3) :
// trois entiers, invariant total = prompt + completion, sans surplus.
func validerUsageChunk(brut json.RawMessage) (UsageTokens, *RejetPivot) {
	var usage map[string]json.RawMessage
	if json.Unmarshal(brut, &usage) != nil || len(usage) != 3 {
		return UsageTokens{}, rejet(CodePayload, "usage invalide")
	}
	u := UsageTokens{}
	for k, v := range usage {
		n, err := entierStrict(v)
		if err != nil {
			return UsageTokens{}, rejet(CodePayload, "usage non entier "+k)
		}
		switch k {
		case "prompt_tokens":
			u.PromptTokens = n
		case "completion_tokens":
			u.CompletionTokens = n
		case "total_tokens":
			u.TotalTokens = n
		default:
			return UsageTokens{}, rejet(CodePayload, "champ inconnu dans usage "+k)
		}
	}
	if u.TotalTokens != u.PromptTokens+u.CompletionTokens {
		return UsageTokens{}, rejet(CodePayload, "usage incoherent : total != prompt + completion")
	}
	return u, nil
}
