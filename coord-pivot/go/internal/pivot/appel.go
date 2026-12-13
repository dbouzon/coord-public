// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

// P : la fonction du pivot (spec v0.5 §2). Ordre fail-closed : profil ->
// registre interne -> idempotence -> requete -> budget -> appel unique ->
// validation -> normalisation.
func P(conf *ProfilConfiance, deps Deps, req Requete) (*Reponse, *RejetPivot) {
	if conf == nil || conf.ID != req.Profil {
		return nil, rejet(CodeProfilInconnu, "profil inconnu ou absent")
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
	rep, rej := appelHTTP(conf, req)
	if rej != nil {
		// Issue inconnue ou echec prouve : le hub decide de la resolution selon
		// la matrice (liberation ou rapprochement) — le pivot signale, il ne
		// resout pas (spec v0.5 §5.2).
		return nil, rej
	}
	deps.Registre.Enregistrer(req.EchangeID, empreinte, rep)
	if conf.Budget.Facturable {
		deps.Budget.Regler(req.EchangeID, reelConservateur(conf, rep.Usage))
	}
	return rep, nil
}

// estimationConservative (spec v0.5 §5.1) : entree = octets + surcout de
// formatage (+32 tokens par message) ; REJET si la borne calculee excède le
// plafond du profil — jamais de plafonnement silencieux. Sortie = min(requete,
// profil), plafond TOUJOURS envoye au fournisseur (verifie par appelHTTP).
func estimationConservative(conf *ProfilConfiance, c RequeteCanonique) (int64, *RejetPivot) {
	var entree int64
	for _, m := range c.Messages {
		entree += int64(len(m.Content)) + int64(len(m.Role)) + 32 // marqueurs de conversation
	}
	if entree <= 0 {
		return 0, rejet(CodePolicy, "estimation impossible")
	}
	if entree > int64(conf.Budget.BornesTokens[0]) {
		return 0, rejet(CodePayload, "entree hors borne du profil, rejet avant emission")
	}
	sortie := int64(conf.Budget.BornesTokens[1])
	if c.MaxTokens > 0 && int64(c.MaxTokens) < sortie {
		sortie = int64(c.MaxTokens)
	}
	if sortie <= 0 {
		return 0, rejet(CodePolicy, "plafond de sortie non prouvable, appel refuse")
	}
	entreeMicro := mulDeborde(entree, conf.Budget.TarifEntreeMicroC)
	sortieMicro := mulDeborde(sortie, conf.Budget.TarifSortieMicroC)
	if entreeMicro < 0 || sortieMicro < 0 {
		return 0, rejet(CodePolicy, "debordement arithmetique, appel refuse")
	}
	totalMicro, ok := addDeborde(entreeMicro, sortieMicro)
	if !ok {
		return 0, rejet(CodePolicy, "debordement arithmetique, appel refuse")
	}
	// arrondi au centime superieur : micro-centimes -> centimes.
	centimes := (totalMicro + 999) / 1000
	if centimes < 0 || centimes > math.MaxInt64-1 {
		return 0, rejet(CodePolicy, "debordement arithmetique, appel refuse")
	}
	return centimes, nil
}

func mulDeborde(a, b int64) int64 {
	if a == 0 || b == 0 {
		return 0
	}
	if a > math.MaxInt64/b || b > math.MaxInt64/a {
		return -1
	}
	return a * b
}

func addDeborde(a, b int64) (int64, bool) {
	s := a + b
	if (s > a) != (b > 0) {
		return 0, false
	}
	return s, true
}

func reelConservateur(conf *ProfilConfiance, u UsageTokens) int64 {
	reel := (mulDeborde(u.PromptTokens, conf.Budget.TarifEntreeMicroC) + mulDeborde(u.CompletionTokens, conf.Budget.TarifSortieMicroC)) / 1000
	if reel < 0 {
		reel = 0
	}
	return reel
}

// appelHTTP : securite spec v0.5 §4. Un seul essai ; redirections interdites ;
// DNS epingle anti-rebinding ; Content-Type exige ; corps borne apres lecture.
func appelHTTP(conf *ProfilConfiance, req Requete) (*Reponse, *RejetPivot) {
	corps, err := corpsRequete(conf, req.Canonique)
	if err != nil {
		return nil, rejet(CodePayload, "corps inconstructible")
	}
	if int64(len(corps)) > conf.BorneRequeteOctets {
		return nil, rejet(CodePayload, "corps hors borne requete")
	}
	hreq, err := http.NewRequest(conf.Methode, conf.Endpoint, bytes.NewReader(corps))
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
		Timeout: time.Duration(conf.TimeoutMs) * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errors.New("redirection interdite")
		},
		Transport: transportEpine(),
	}
	rep, err := client.Do(hreq)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || strings.Contains(strings.ToLower(err.Error()), "timeout") {
			return nil, rejet(CodeTimeout, "delai fournisseur depasse")
		}
		return nil, rejet(CodeIssueInconnue, "echec transport, issue inconnue")
	}
	defer rep.Body.Close()
	ct := rep.Header.Get("Content-Type")
	if !strings.HasPrefix(ct, "application/json") {
		return nil, rejet(CodePayload, "content-type invalide: "+ct)
	}
	if rep.StatusCode != http.StatusOK {
		return nil, rejet(CodePayload, "statut http "+rep.Status)
	}
	lus, err := io.ReadAll(io.LimitReader(rep.Body, conf.BorneReponseOctets+1))
	if err != nil {
		return nil, rejet(CodeIssueInconnue, "lecture interrompue")
	}
	if int64(len(lus)) > conf.BorneReponseOctets {
		return nil, rejet(CodePayload, "corps hors borne")
	}
	return ValiderReponse(lus, conf.Model)
}

// lireCle : fichier 0600, REFUS des liens symboliques (spec v0.5 §4).
func lireCle(chemin string) ([]byte, error) {
	info, err := os.Lstat(chemin)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("cle : lien symbolique refuse")
	}
	if info.Mode().Perm() != 0o600 {
		return nil, errors.New("cle : permissions invalides")
	}
	return os.ReadFile(chemin)
}

// transportEpine : DNS epingle (anti-rebinding/TOCTOU, spec v0.5 §4). Toutes
// les A/AAAA verifiees avant connexion ; plages non globales refusees (RFC1918,
// loopback, link-local, ULA IPv6, IPv4-mappees) sauf factices localhost ; le
// dialer seipe a l'adresse verifiee, aucune re-resolution libre ; le nom DNS
// original reste utilise pour TLS/SNI par le transport.
func transportEpine() *http.Transport {
	return &http.Transport{
		Proxy: nil, // proxy systeme ignore
		DialContext: func(ctx context.Context, reseau, addr string) (net.Conn, error) {
			hote, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if estLocalFactice(hote) {
				var d net.Dialer
				return d.DialContext(ctx, reseau, addr)
			}
			ips, err := resoudreEtVerifier(ctx, hote)
			if err != nil {
				return nil, err
			}
			var d net.Dialer
			return d.DialContext(ctx, reseau, net.JoinHostPort(ips[0], port))
		},
	}
}

func estLocalFactice(hote string) bool {
	return hote == "127.0.0.1" || hote == "localhost" || hote == "::1"
}

// resoudreEtVerifier : resolution unique, TOUTES les adresses verifiees,
// connexion epinglee a la premiere adresse globale.
func resoudreEtVerifier(ctx context.Context, hote string) ([]string, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, hote)
	if err != nil {
		return nil, err
	}
	var ok []string
	for _, a := range addrs {
		if !adresseGlobale(a.IP) {
			return nil, errors.New("adresse non globale refusee: " + a.IP.String())
		}
		ok = append(ok, a.IP.String())
	}
	if len(ok) == 0 {
		return nil, errors.New("aucune adresse resolvable")
	}
	return ok, nil
}

// adresseGlobale : refuse toutes les plages non globales, y compris ULA IPv6
// et IPv4-mappees IPv6.
func adresseGlobale(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 0 || ip4[0] >= 240 {
			return false
		}
		return true
	}
	// IPv6 : refuse ULA (fc00::/7), IPv4-mappees (::ffff:0:0/96), loopback,
	// link-local, multicast (ff00::/8), unicast-local (fe80::/10 deja couvert).
	if ip.To16() == nil {
		return false
	}
	b := ip.To16()
	if (b[0] == 0xfc || b[0] == 0xfd) || (len(b) == 16 && b[10] == 0xff && b[11] == 0xff) {
		return false
	}
	if b[0] == 0xff {
		return false
	}
	return !(b[0] == 0 && b[1] == 0 && b[2] == 0 && b[3] == 0 && b[4] == 0 && b[5] == 0 && b[6] == 0 && b[7] == 0 && b[8] == 0 && b[9] == 0 && b[10] == 0 && b[11] == 1)
}

// corpsRequete : model du profil (jamais de la requete), plafond de sortie
// TOUJOURS envoye (champ mapping ferme du profil), champs fixes du profil
// prioritaires ; conflit = rejet (jamais d'ecrasement silencieux).
func corpsRequete(conf *ProfilConfiance, c RequeteCanonique) ([]byte, error) {
	sortie := int64(conf.Budget.BornesTokens[1])
	if c.MaxTokens > 0 && int64(c.MaxTokens) < sortie {
		sortie = int64(c.MaxTokens)
	}
	m := map[string]any{"model": conf.Model, "messages": c.Messages, conf.ChampBorneSortie: sortie}
	if c.Temperature != nil {
		m["temperature"] = *c.Temperature
	}
	for k, v := range conf.ChampsFixes {
		if _, existe := m[k]; existe && k != "temperature" {
			return nil, errors.New("conflit champs fixes: " + k)
		}
		if k == conf.ChampBorneSortie || k == "model" || k == "messages" {
			return nil, errors.New("champ fixe interdit: " + k)
		}
		m[k] = v
	}
	return json.Marshal(m)
}

// ReglementConservateur : reglement reel en centimes calcule depuis l'usage
// DECLARE par le fournisseur (spec v0.5 section 5.1), expose au hub (P1b).
// Le hub plafonne lui-meme au montant reserve.
func ReglementConservateur(conf *ProfilConfiance, u UsageTokens) int64 {
	return reelConservateur(conf, u)
}
