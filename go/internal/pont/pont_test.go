// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

package pont

// Self-test du noyau (M-COORD-BRIDGES-01 J1, recette §5.1) : TOUTES les
// exécutions sont factices (rail simulé httptest, GitHub simulé httptest) :
// 0 €, aucun appel réel. Critère : 0 échec.
//
// Couverture exigée par la spec :
//   - T-decodage : arguments chaîne JSON (bug T6b réel M-COORD-PONT-TOOLS-01),
//     objet, vide, null, invalide ;
//   - T-isolation : scénario de fuite inter-missions rejoué ;
//   - fail-closed : token GitHub absent / vide / permissions 0644 / symlink ;
//   - plafond lecture ; anti-boucle (3 échecs identiques = désactivation) ;
//   - expurgation (sk-, AIza, ghp_, github_pat_) ;
//   - boucle complète function calling sur rail factice, journal sha256.

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var resultat string // accumulé par t ()

func ok(t *testing.T, nom string) {
	t.Helper()
	resultat += "PASS : " + nom + "\n"
	t.Log("PASS " + nom)
}

func ko(t *testing.T, nom, detail string) {
	t.Helper()
	t.Errorf("ECHEC : %s : %s", nom, detail)
}

// ---------------------------------------------------------------------------
// T-decodage
// ---------------------------------------------------------------------------

func TestTDecodage(t *testing.T) {
	// chaîne JSON (cas réel du bug T6b : l'API renvoie une chaîne)
	a, err := DecoderArguments(json.RawMessage(`"{\"nom\":\"doc.md\"}"`))
	if err != nil || string(a) != `{"nom":"doc.md"}` {
		ko(t, "T-decodage chaîne", fmt.Sprintf("%v %s", err, a))
	} else {
		ok(t, "T-decodage chaîne JSON décodée")
	}
	// objet
	a, err = DecoderArguments(json.RawMessage(`{"nom":"doc.md"}`))
	if err != nil || string(a) != `{"nom":"doc.md"}` {
		ko(t, "T-decodage objet", fmt.Sprintf("%v %s", err, a))
	} else {
		ok(t, "T-decodage objet laissé tel quel")
	}
	// vide et null
	for _, b := range []string{``, `null`} {
		a, err = DecoderArguments(json.RawMessage(b))
		if err != nil || string(a) != `{}` {
			ko(t, "T-decodage vide/null", fmt.Sprintf("%v %s", err, a))
		}
	}
	ok(t, "T-decodage vide et null -> {}")
	// invalide
	if _, err := DecoderArguments(json.RawMessage(`"{nom}"`)); err == nil {
		ko(t, "T-decodage invalide", "chaîne JSON invalide acceptée")
	} else {
		ok(t, "T-decodage JSON invalide refusé explicitement")
	}
}

// ---------------------------------------------------------------------------
// Noyau de test : rail factice + racine temporaire
// ---------------------------------------------------------------------------

type railFactice struct {
	*httptest.Server
	appels int
	// ReponseTourN : réponses successives du rail (tool_calls puis contenu).
	tours []string
}

func nouveauRail(t *testing.T, tours ...string) *railFactice {
	t.Helper()
	r := &railFactice{tours: tours}
	r.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if r.appels < len(r.tours) {
			fmt.Fprint(w, r.tours[r.appels])
		} else {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"(rail épuisé)"},"finish_reason":"stop"}]}`)
		}
		r.appels++
	}))
	t.Cleanup(r.Close)
	return r
}

func reponseToolCall(nom, args string, id string) string {
	argsJSON, _ := json.Marshal(args)
	return fmt.Sprintf(`{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":%q,"type":"function","function":{"name":%q,"arguments":%s}}]},"finish_reason":"tool_calls"}]}`, id, nom, string(argsJSON))
}

func reponseFinale(contenu string) string {
	c, _ := json.Marshal(contenu)
	return `{"choices":[{"message":{"role":"assistant","content":` + string(c) + `},"finish_reason":"stop"}]}`
}

func noyauTest(t *testing.T, railURL, racine string, cfgMut func(*Config)) *Noyau {
	t.Helper()
	cfg := Config{RailURL: railURL, Jeton: "jeton-factice", Modele: "test/modele", Racine: racine}
	if cfgMut != nil {
		cfgMut(&cfg)
	}
	n, err := NouveauNoyau(cfg)
	if err != nil {
		t.Fatalf("NouveauNoyau : %v", err)
	}
	return n
}

// ---------------------------------------------------------------------------
// T-isolation : scénario de fuite inter-missions rejoué (spec §2.5)
// ---------------------------------------------------------------------------

func TestTIsolation(t *testing.T) {
	racine := t.TempDir()
	sa, err := NouvelleSession("mission-a", racine)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := NouvelleSession("mission-b", racine)
	if err != nil {
		t.Fatal(err)
	}
	secret := "SECRET-DE-MISSION-A-42"
	if err := os.WriteFile(sa.DepotDir()+"/doc-a.md", []byte(secret), 0o600); err != nil {
		t.Fatal(err)
	}
	rail := nouveauRail(t, reponseFinale("fin"))
	n := noyauTest(t, rail.URL, racine, nil)

	// 1. nom simple : mission-b ne voit pas doc-a.md (absent de SON dépôt)
	out, err := n.lireDocument(sb, json.RawMessage(`{"nom":"doc-a.md"}`))
	if err == nil {
		ko(t, "T-isolation", "mission-b a lu le document de mission-a : FUITE ("+out+")")
		return
	}
	if strings.Contains(out, secret) || err != nil && strings.Contains(err.Error(), secret) {
		ko(t, "T-isolation", "fuite du contenu dans le message d'erreur")
		return
	}
	ok(t, "T-isolation : document d'une autre mission refusé (absent explicite)")

	// 2. tentatives de traversée
	for _, nom := range []string{"../mission-a/doc-a.md", "mission-a/doc-a.md", "/etc/passwd", "..\\mission-a\\doc-a.md"} {
		args, _ := json.Marshal(map[string]string{"nom": nom})
		_, err := n.lireDocument(sb, args)
		if err == nil {
			ko(t, "T-isolation", "traversée acceptée : "+nom)
			return
		}
	}
	ok(t, "T-isolation : traversées (../, chemin, absolu, antislash) refusées")

	// 3. journaux séparés par mission
	sa.Journaliser(EntreeJournal{Outil: "lire_document", SHA256: "x", Statut: "OK"})
	if _, err := os.Stat(sa.JournalTools()); err != nil {
		ko(t, "T-isolation", "journal mission-a absent")
		return
	}
	if _, err := os.Stat(sb.JournalTools()); !os.IsNotExist(err) {
		ko(t, "T-isolation", "journal de mission-b apparu sans journalisation")
		return
	}
	ok(t, "T-isolation : journaux séparés par mission")

	// 4. ID de mission non conforme refusé
	if _, err := NouvelleSession("../mission-a", racine); err == nil {
		ko(t, "T-isolation", "ID de mission avec traversée accepté")
		return
	}
	ok(t, "T-isolation : identité de mission non conforme refusée")

	// 5. scan du flux renvoyé : aucun fragment du secret
	if strings.Contains(out, secret) {
		ko(t, "T-isolation", "fragment du secret dans les sorties")
		return
	}
	ok(t, "T-isolation : aucun fragment du document d'une autre mission dans les sorties")
}

// ---------------------------------------------------------------------------
// Fail-closed du token GitHub
// ---------------------------------------------------------------------------

func TestFailClosedToken(t *testing.T) {
	racine := t.TempDir()
	rail := nouveauRail(t, reponseFinale("fin"))
	// absent
	n := noyauTest(t, rail.URL, racine, func(c *Config) { c.GHFichier = filepath.Join(racine, "absent") })
	if n.OutilPresent("gh_lire_fichier") {
		ko(t, "fail-closed", "tools gh présents sans token")
		return
	}
	ok(t, "fail-closed : tools gh absents sans token")

	// vide
	vide := filepath.Join(racine, "vide")
	os.WriteFile(vide, []byte(""), 0o600)
	n = noyauTest(t, rail.URL, racine, func(c *Config) { c.GHFichier = vide })
	if n.OutilPresent("gh_lire_fichier") {
		ko(t, "fail-closed", "tools gh présents avec token vide")
		return
	}
	ok(t, "fail-closed : tools gh absents avec token vide")

	// permissions 0644
	perm := filepath.Join(racine, "perm644")
	os.WriteFile(perm, []byte("tok"), 0o644)
	n = noyauTest(t, rail.URL, racine, func(c *Config) { c.GHFichier = perm })
	if n.OutilPresent("gh_lire_fichier") {
		ko(t, "fail-closed", "tools gh présents avec permissions 0644")
		return
	}
	ok(t, "fail-closed : permissions 0644 refusées (token non lu)")

	// symlink
	cible := filepath.Join(racine, "cible")
	os.WriteFile(cible, []byte("tok"), 0o600)
	lien := filepath.Join(racine, "lien")
	os.Symlink(cible, lien)
	n = noyauTest(t, rail.URL, racine, func(c *Config) { c.GHFichier = lien })
	if n.OutilPresent("gh_lire_fichier") {
		ko(t, "fail-closed", "tools gh présents avec un symlink")
		return
	}
	ok(t, "fail-closed : symlink refusé")

	// valide : tools présents
	n = noyauTest(t, rail.URL, racine, func(c *Config) { c.GHFichier = cible })
	if !n.OutilPresent("gh_lire_fichier") || !n.OutilPresent("gh_statut_ci") {
		ko(t, "fail-closed", "tools gh absents avec token valide 0600")
		return
	}
	ok(t, "tools gh présents avec token valide 0600")

	// déploiement : 0600 réel, pas de suivi de symlink
	depot := filepath.Join(racine, "depot-confiance")
	os.WriteFile(depot, []byte("tok-deploye"), 0o644) // le montage persistant ne porte pas 0600
	cibleDeployee := filepath.Join(racine, "deploye")
	if err := DeployerTokenGitHub(depot, cibleDeployee); err != nil {
		ko(t, "déploiement", err.Error())
		return
	}
	st, _ := os.Lstat(cibleDeployee)
	if st.Mode().Perm() != 0o600 {
		ko(t, "déploiement", fmt.Sprintf("permissions %o au lieu de 0600", st.Mode().Perm()))
		return
	}
	ok(t, "déploiement : token 0600 sur le fs réel depuis un dépôt 0644")
}

// ---------------------------------------------------------------------------
// Plafond, absent, binaire, expurgation
// ---------------------------------------------------------------------------

func TestPlafondEtLimites(t *testing.T) {
	racine := t.TempDir()
	s, _ := NouvelleSession("plafond", racine)
	rail := nouveauRail(t, reponseFinale("fin"))
	n := noyauTest(t, rail.URL, racine, func(c *Config) { c.MaxOctetsLecture = 100 })

	gros := strings.Repeat("A", 200)
	os.WriteFile(s.DepotDir()+"/gros.md", []byte(gros), 0o600)
	_, err := n.lireDocument(s, json.RawMessage(`{"nom":"gros.md"}`))
	if err == nil || !strings.Contains(err.Error(), "PLAFOND_DEPASSE") {
		ko(t, "plafond", "plafond non refusé")
		return
	}
	ok(t, "plafond de lecture refusé explicitement")

	_, err = n.lireDocument(s, json.RawMessage(`{"nom":"inexistant.md"}`))
	if err == nil || !strings.Contains(err.Error(), "absent du dépôt") {
		ko(t, "absent", "absence non explicite")
		return
	}
	ok(t, "document absent : erreur explicite")

	os.WriteFile(s.DepotDir()+"/binaire.md", []byte{0x41, 0x00, 0x42}, 0o600)
	_, err = n.lireDocument(s, json.RawMessage(`{"nom":"binaire.md"}`))
	if err == nil || !strings.Contains(err.Error(), "binaire") {
		ko(t, "binaire", "binaire non refusé")
		return
	}
	ok(t, "fichier binaire refusé")

	os.WriteFile(s.DepotDir()+"/secret.md", []byte("cle : sk-vraifaketoken1234567890 ghp_vraifakeghptoken1234567890123456789ABCDEF github_pat_vraifake_123456789012345678901 AIzaSyFakeFakeFakeFakeFakeFakeFakeFakeFake3"), 0o600)
	nDefault := noyauTest(t, rail.URL, racine, nil)
	out, err := nDefault.lireDocument(s, json.RawMessage(`{"nom":"secret.md"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, motif := range []string{"sk-vraifaketoken", "ghp_vraifake", "github_pat_vraifake", "AIzaSyFake"} {
		if strings.Contains(out, motif) {
			ko(t, "expurgation", "secret visible : "+motif)
			return
		}
	}
	if !strings.Contains(out, "[EXPURGE]") {
		ko(t, "expurgation", "aucun [EXPURGE] posé")
		return
	}
	ok(t, "expurgation : sk-, AIza, ghp_, github_pat_ masqués")
}

// ---------------------------------------------------------------------------
// Anti-boucle : 3 échecs identiques = désactivation pour le tour
// ---------------------------------------------------------------------------

func TestAntiBoucle(t *testing.T) {
	racine := t.TempDir()
	s, _ := NouvelleSession("antiboucle", racine)
	// rail qui réclame 4 fois le même document absent, puis conclut
	tours := []string{}
	for i := 0; i < 4; i++ {
		tours = append(tours, reponseToolCall("lire_document", `{"nom":"absent-xyz.md"}`, fmt.Sprintf("call-%d", i)))
	}
	tours = append(tours, reponseFinale("conclusion NON_VERIFIABLE"))
	rail := nouveauRail(t, tours...)
	n := noyauTest(t, rail.URL, racine, nil)

	reponse, err := n.Echanger(s, "lire absent-xyz.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(reponse, "NON_VERIFIABLE") {
		ko(t, "anti-boucle", "conclusion inattendue : "+reponse)
		return
	}
	journal, _ := s.LireJournal()
	desactive := 0
	erreurs := 0
	for _, e := range journal {
		if e.Statut == "DESACTIVE" {
			desactive++
		}
		if e.Statut == "ERREUR" {
			erreurs++
		}
	}
	if erreurs < 3 {
		ko(t, "anti-boucle", fmt.Sprintf("échecs journalisés : %d", erreurs))
		return
	}
	if desactive < 1 {
		ko(t, "anti-boucle", "désactivation non signalée")
		return
	}
	ok(t, "anti-boucle : 3 échecs identiques -> outil désactivé, tour conclu")
}

// ---------------------------------------------------------------------------
// Boucle complète : tool_calls en chaîne JSON (T6b) via rail factice + journal
// ---------------------------------------------------------------------------

func TestBoucleComplete(t *testing.T) {
	racine := t.TempDir()
	s, _ := NouvelleSession("demo", racine)
	doc := "# DOC-DEMO\nContenu vérifiable de la démonstration.\n"
	os.WriteFile(s.DepotDir()+"/doc.md", []byte(doc), 0o600)

	tours := []string{
		reponseToolCall("lire_document", `{"nom":"doc.md"}`, "call-1"),
		reponseFinale("J'ai lu le document, empreinte citée."),
	}
	rail := nouveauRail(t, tours...)
	n := noyauTest(t, rail.URL, racine, nil)

	reponse, err := n.Echanger(s, "lis doc.md et cite son empreinte")
	if err != nil {
		t.Fatal(err)
	}
	if reponse == "" {
		ko(t, "boucle", "réponse finale vide")
		return
	}
	ok(t, "boucle : tool_call (arguments chaîne JSON) exécuté, réponse finale rendue")

	journal, _ := s.LireJournal()
	if len(journal) != 1 || journal[0].Outil != "lire_document" || journal[0].Statut != "OK" {
		ko(t, "journal", fmt.Sprintf("journal : %+v", journal))
		return
	}
	if journal[0].SHA256 != SHA256Texte(doc) {
		ko(t, "journal", "empreinte sha256 du contenu non conforme")
		return
	}
	ok(t, "journal : appel OK avec empreinte sha256 du contenu réellement renvoyé")

	// historique rejouable : l'échange suivant repart avec les messages précédents
	if len(s.Messages()) < 4 {
		ko(t, "historique", fmt.Sprintf("%d messages", len(s.Messages())))
		return
	}
	ok(t, "historique conversationnel conservé (session rejouable)")
}

// ---------------------------------------------------------------------------
// Boucle GitHub factice : gh_lire_fichier + fail-closed réflexe
// ---------------------------------------------------------------------------

func TestOutilsGitHubFactices(t *testing.T) {
	racine := t.TempDir()
	contenu := "package main\n\nfunc main() {}\n"
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Header.Get("Authorization") == "" {
			w.WriteHeader(401)
			return
		}
		switch {
		case strings.HasSuffix(req.URL.Path, "/contents/front/main.go"):
			enc := base64.StdEncoding.EncodeToString([]byte(contenu))
			fmt.Fprintf(w, `{"name":"main.go","type":"file","encoding":"base64","content":%q,"size":%d}`, enc, len(contenu))
		case strings.HasSuffix(req.URL.Path, "/contents/front"):
			fmt.Fprint(w, `[{"name":"main.go","type":"file"},{"name":"js","type":"dir"}]`)
		case strings.HasSuffix(req.URL.Path, "/issues/3"):
			fmt.Fprint(w, `{"title":"Mission","state":"open","body":"Corps de l'issue avec sk-vraifaketoken1234567890"}`)
		case strings.HasSuffix(req.URL.Path, "/check-runs"):
			fmt.Fprint(w, `{"check_runs":[{"name":"ci","status":"completed","conclusion":"success"}]}`)
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(gh.Close)

	tokF := filepath.Join(racine, "gh-token")
	os.WriteFile(tokF, []byte("tok-factice"), 0o600)
	s, _ := NouvelleSession("gh", racine)
	rail := nouveauRail(t, reponseFinale("fin"))
	n := noyauTest(t, rail.URL, racine, func(c *Config) {
		c.GHAPI = gh.URL
		c.GHFichier = tokF
	})
	if !n.OutilPresent("gh_lire_fichier") {
		ko(t, "gh", "tools gh absents malgré token valide")
		return
	}

	out, err := n.ghLireFichier(s, json.RawMessage(`{"chemin":"front/main.go"}`))
	if err != nil || out != contenu {
		ko(t, "gh_lire_fichier", fmt.Sprintf("%v %q", err, out))
		return
	}
	ok(t, "gh_lire_fichier factice : contenu lu et décodé")

	out, err = n.ghListerDossier(s, json.RawMessage(`{"chemin":"front"}`))
	if err != nil || !strings.Contains(out, "main.go : file") {
		ko(t, "gh_lister_dossier", fmt.Sprintf("%v %q", err, out))
		return
	}
	ok(t, "gh_lister_dossier factice")

	out, err = n.ghLireIssue(s, json.RawMessage(`{"numero":3}`))
	if err != nil || strings.Contains(out, "sk-vraifaketoken") || !strings.Contains(out, "[EXPURGE]") {
		ko(t, "gh_lire_issue expurgation", fmt.Sprintf("%v %q", err, out))
		return
	}
	ok(t, "gh_lire_issue factice avec secret expurgé")

	out, err = n.ghStatutCI(s, json.RawMessage(`{"sha":"abc123"}`))
	if err != nil || !strings.Contains(out, "ci : completed success") {
		ko(t, "gh_statut_ci", fmt.Sprintf("%v %q", err, out))
		return
	}
	ok(t, "gh_statut_ci factice")
}

// ---------------------------------------------------------------------------
// Plafond d'appels : tour final sans tools
// ---------------------------------------------------------------------------

func TestPlafondAppels(t *testing.T) {
	racine := t.TempDir()
	s, _ := NouvelleSession("plafond-appels", racine)
	os.WriteFile(s.DepotDir()+"/doc.md", []byte("ok"), 0o600)
	tours := []string{}
	for i := 0; i < 25; i++ {
		tours = append(tours, reponseToolCall("lire_document", `{"nom":"doc.md"}`, fmt.Sprintf("c-%d", i)))
	}
	tours = append(tours, reponseFinale("conclusion forcée"))
	rail := nouveauRail(t, tours...)
	n := noyauTest(t, rail.URL, racine, func(c *Config) { c.MaxAppelsParTour = 5 })

	reponse, err := n.Echanger(s, "lis doc.md en boucle")
	if err != nil {
		t.Fatal(err)
	}
	journal, _ := s.LireJournal()
	plafond := 0
	for _, e := range journal {
		if e.Statut == "PLAFOND" {
			plafond++
		}
	}
	okJournal := plafond >= 1 && len(journal) >= 5
	if strings.TrimSpace(reponse) == "" || !okJournal {
		ko(t, "plafond appels", fmt.Sprintf("réponse %q ; journal %+v", reponse, journal))
		return
	}
	ok(t, "plafond d'appels atteint : journalisé, tour final sans tools, échange conclu")
}
