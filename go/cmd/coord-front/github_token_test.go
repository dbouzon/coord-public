// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-AUTH-02 : partage GitHub fine-grained. Aucun appel
// réseau réel : GitHub est simulé par un serveur factice loopback
// (githubAPIPartage redirigé). Fail-closed vérifié sur chaque garde :
// token classic refusé, périmètre multi-repo refusé, permissions
// insuffisantes refusées, expiration expirée refusée, chemin hors
// coord/ refusé, secret détecté refusé, divergence → branche de
// reprise + commentaire PR, token chiffré au repos et masqué en
// lecture, purge immédiate.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	tokBon     = "github_pat_11AAAAgoodtoken0123456789AB"
	tokMauvais = "github_pat_11WRONGtoken0123456789ABC"
)

// facticeGitHub : serveur loopback simulant l'API GitHub pour les
// chemins utilisés par M-COORD-AUTH-02. Scenario pilotable.
type facticeGitHub struct {
	mu            sync.Mutex
	reposVus      int      // nombre de repos visibles par le token
	pushAutorise  bool     // permissions.push
	putBranches   []string // branches reçues en PUT contents
	refsCrees     []string // refs/heads créées
	pullsOuvertes []string // branches de PR ouvertes
	commentaires  []string // commentaires PR
	putChemins    []string // chemins reçus en PUT
	teteBranche   string   // SHA actuel de coord/missions/m1
	teteDivergee  bool     // la branche a-t-elle bougé côté client
	// M-COORD-FGH-02 (lecture seule) : réponses positives pilotables.
	arbreEntrees string            // corps JSON du listing contents ("" = 404)
	prNumero     map[int]string    // numero -> corps JSON d'objet PR
	prBranche    map[string]string // branche -> corps JSON (liste)
}

func (f *facticeGitHub) tete() string {
	if f.teteDivergee {
		return "sha-client-a-pousse"
	}
	return f.teteBranche
}

func serveurFactice(t *testing.T, f *facticeGitHub) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		auth := r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		chemin := r.URL.Path
		switch {
		case chemin == "/user":
			if auth != "Bearer "+tokBon {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `{"id":4242,"login":"client-un"}`)
		case chemin == "/user/repos":
			if auth != "Bearer "+tokBon {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			switch f.reposVus {
			case 0:
				fmt.Fprint(w, `[]`)
			case 1:
				fmt.Fprint(w, `[{"full_name":"client-un/travail"}]`)
			default:
				fmt.Fprint(w, `[{"full_name":"client-un/travail"},{"full_name":"client-un/autre"}]`)
			}
		case chemin == "/repos/client-un/travail" && r.Method == http.MethodGet:
			push := f.pushAutorise
			if push {
				fmt.Fprint(w, `{"default_branch":"main","permissions":{"push":true}}`)
			} else {
				fmt.Fprint(w, `{"default_branch":"main","permissions":{"push":false}}`)
			}
		case chemin == "/repos/client-un/travail/pulls" && r.Method == http.MethodGet:
			// M-COORD-FGH-02 : recherche de PR par tête de branche.
			if tete := r.URL.Query().Get("head"); tete != "" {
				if corps, ok := f.prBranche[tete]; ok {
					fmt.Fprint(w, corps)
					return
				}
			}
			fmt.Fprint(w, `[]`)
		case strings.HasPrefix(chemin, "/repos/client-un/travail/pulls/") && r.Method == http.MethodGet:
			// M-COORD-FGH-02 : état d'une PR par numéro.
			var numero int
			fmt.Sscanf(chemin, "/repos/client-un/travail/pulls/%d", &numero)
			if corps, ok := f.prNumero[numero]; ok {
				fmt.Fprint(w, corps)
				return
			}
			w.WriteHeader(http.StatusNotFound)
		case strings.HasPrefix(chemin, "/repos/client-un/travail/contents/coord/missions") &&
			r.Method == http.MethodGet && f.arbreEntrees != "":
			fmt.Fprint(w, f.arbreEntrees)
		case chemin == "/repos/client-un/travail/git/ref/heads/main":
			fmt.Fprint(w, `{"object":{"sha":"sha-base-main"}}`)
		case strings.HasPrefix(chemin, "/repos/client-un/travail/git/ref/heads/coord/"):
			fmt.Fprint(w, `{"object":{"sha":"`+f.tete()+`"}}`)
		case chemin == "/repos/client-un/travail/git/refs" && r.Method == http.MethodPost:
			var ref struct{ Ref, SHA string }
			json.NewDecoder(r.Body).Decode(&ref)
			if ref.SHA == "" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			f.refsCrees = append(f.refsCrees, ref.Ref)
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"ref":"`+ref.Ref+`"}`)
		case chemin == "/repos/client-un/travail/pulls" && r.Method == http.MethodPost:
			var pr struct{ Title, Head, Base string }
			json.NewDecoder(r.Body).Decode(&pr)
			f.pullsOuvertes = append(f.pullsOuvertes, pr.Head)
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"number":7,"html_url":"https://github.com/pr/7"}`)
		case strings.HasPrefix(chemin, "/repos/client-un/travail/issues/") &&
			strings.HasSuffix(chemin, "/comments") && r.Method == http.MethodPost:
			var c struct{ Body string }
			json.NewDecoder(r.Body).Decode(&c)
			f.commentaires = append(f.commentaires, c.Body)
			w.WriteHeader(http.StatusCreated)
		case chemin == "/repos/client-un/travail/contents/coord/README.md":
			// Premier PUT de mission : n'existe pas encore.
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.mu2put(w, r)
		case strings.HasPrefix(chemin, "/repos/client-un/travail/contents/"):
			if r.Method == http.MethodGet {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			f.mu2put(w, r)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	return srv
}

// mu2put : enregistre le PUT contents (branche, chemin) et répond 201.
func (f *facticeGitHub) mu2put(w http.ResponseWriter, r *http.Request) {
	var corps struct {
		Message string
		Content string
		Branch  string
		SHA     string
	}
	json.NewDecoder(r.Body).Decode(&corps)
	f.putBranches = append(f.putBranches, corps.Branch)
	f.putChemins = append(f.putChemins, r.URL.Path+"@"+corps.Branch)
	fmt.Fprint(w, `{"commit":{"sha":"sha-apres-put"}}`)
}

func configPartageTest(clePresente bool) config {
	cfg := configSRCTest()
	cfg.GitHub.Cle = ""
	if clePresente {
		cfg.GitHub.Cle = base64.StdEncoding.EncodeToString(make([]byte, 32))
	}
	return cfg
}

type environnementPartage struct {
	g      *gateway
	srv    *httptest.Server
	cookie string
	corps  func(*http.Response) string
}

// monterPartage : gateway + session + fake GitHub + token déjà posé.
func monterPartage(t *testing.T, f *facticeGitHub, clePresente bool) *environnementPartage {
	t.Helper()
	githubAPIPartage = "http://invalid.invalid"
	// Clé non nulle pour le chiffrement.
	cfg := configPartageTest(clePresente)
	if !clePresente {
		// clé invalide : chiffrerSecret refusera — voulu.
	}
	g := newGateway(cfg, ".", t.TempDir())
	u, err := g.provisionner("sub-auth02", "c@example.fr", "C", "")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(g.routes())
	t.Cleanup(srv.Close)
	w := httptest.NewRecorder()
	g.poserCookieSession(w, u.Compte, u.Sub)
	cookie := w.Result().Header.Get("Set-Cookie")
	if f != nil {
		fake := serveurFactice(t, f)
		t.Cleanup(fake.Close)
		githubAPIPartage = fake.URL
	}
	return &environnementPartage{g: g, srv: srv, cookie: cookie}
}

func (e *environnementPartage) req(methode, chemin, corps string) (*http.Response, string) {
	req, _ := http.NewRequest(methode, e.srv.URL+chemin, strings.NewReader(corps))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", e.cookie)
	rep, err := e.srv.Client().Do(req)
	if err != nil {
		return nil, err.Error()
	}
	b := make([]byte, 8192)
	n, _ := rep.Body.Read(b)
	return rep, string(b[:n])
}

// ---------------------------------------------------------------------------
// Validation à la saisie (spec §2.2).
// ---------------------------------------------------------------------------

func TestPartageRefuseTokenClassic(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 1, pushAutorise: true}, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "TOKEN_INVALIDE") {
		t.Fatalf("token classic accepté : %d %s", rep.StatusCode, corps)
	}
}

func TestPartageRefuseExpirationAbsenteOuPassee(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 1, pushAutorise: true}, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "EXPIRATION_REQUISE") {
		t.Fatalf("expiration absente acceptée : %d %s", rep.StatusCode, corps)
	}
	hier := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	rep, corps = e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"`+hier+`"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "EXPIRATION_INVALIDE") {
		t.Fatalf("expiration passée acceptée : %d %s", rep.StatusCode, corps)
	}
}

func TestPartageRefuseTokenRefuse(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 1, pushAutorise: true}, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokMauvais+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusUnauthorized || !strings.Contains(corps, "TOKEN_INVALIDE") {
		t.Fatalf("token refusé par GitHub accepté : %d %s", rep.StatusCode, corps)
	}
	// Rien n'a été enregistré (fail-closed : aucun stockage partiel).
	if u, ok := e.g.users.parSub("sub-auth02"); ok && u.GitHubPartRepo != "" {
		t.Fatalf("stockage malgré validation échouée")
	}
}

func TestPartageRefuseAucunRepo(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 0, pushAutorise: true}, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "AUCUN_REPO") {
		t.Fatalf("token sans repo accepté : %d %s", rep.StatusCode, corps)
	}
}

func TestPartageRefusePerimetreTropLarge(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 2, pushAutorise: true}, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "PERIMETRE_TROP_LARGE") {
		t.Fatalf("token multi-repo accepté : %d %s", rep.StatusCode, corps)
	}
}

func TestPartageRefusePermissionsInsuffisantes(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 1, pushAutorise: false}, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "PERMISSIONS_INSUFFISANTES") {
		t.Fatalf("token sans Contents write accepté : %d %s", rep.StatusCode, corps)
	}
}

func TestPartageAccepteEtStockeChiffre(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusOK || !strings.Contains(corps, "client-un/travail") {
		t.Fatalf("partage refusé : %d %s", rep.StatusCode, corps)
	}
	u, _ := e.g.users.parSub("sub-auth02")
	if u.GitHubPartChiffre == "" || strings.Contains(u.GitHubPartChiffre, tokBon) {
		t.Fatalf("token stocké en clair")
	}
	if clair, err := dechiffrerSecret(e.g.cfg.GitHub.Cle, u.GitHubPartChiffre); err != nil || clair != tokBon {
		t.Fatalf("token indéchiffrable : %v", err)
	}
	// État : token masqué, jamais le token complet.
	_, corps = e.req(http.MethodGet, "/api/github/partage", "")
	if strings.Contains(corps, tokBon) {
		t.Fatalf("token exposé dans l'état : %s", corps)
	}
	if !strings.Contains(corps, `"masque"`) || !strings.Contains(corps, "89AB") {
		t.Fatalf("masque absent : %s", corps)
	}
	if !strings.Contains(corps, `"repo":"client-un/travail"`) {
		t.Fatalf("repo absent de l'état : %s", corps)
	}
	// Journalisation : le token ne doit JAMAIS apparaître dans les logs
	// de la gateway (les handlers utilisent log.Printf sans token).
}

func TestPartageFailClosedSansCle(t *testing.T) {
	e := monterPartage(t, &facticeGitHub{reposVus: 1, pushAutorise: true}, false)
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusServiceUnavailable || !strings.Contains(corps, "PARTAGE_DESACTIVE") {
		t.Fatalf("partage sans clé de chiffrement accepté : %d %s", rep.StatusCode, corps)
	}
}

func TestPartagePurge(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	if _, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`); !strings.Contains(corps, "client-un") {
		t.Fatalf("partage non posé")
	}
	rep, corps := e.req(http.MethodDelete, "/api/github/partage", "")
	if rep.StatusCode != http.StatusOK || !strings.Contains(corps, `"supprime":true`) {
		t.Fatalf("purge refusée : %d %s", rep.StatusCode, corps)
	}
	u, _ := e.g.users.parSub("sub-auth02")
	if u.GitHubPartChiffre != "" || u.GitHubPartRepo != "" {
		t.Fatalf("purge incomplète")
	}
	_, corps = e.req(http.MethodGet, "/api/github/partage", "")
	if !strings.Contains(corps, `"partage":null`) {
		t.Fatalf("état non purgé : %s", corps)
	}
}

// ---------------------------------------------------------------------------
// Mission : répertoire par mission, branche, PR (spec §3-4).
// ---------------------------------------------------------------------------

func poserPartage(t *testing.T, e *environnementPartage) {
	t.Helper()
	rep, corps := e.req(http.MethodPost, "/api/github/partage",
		`{"token":"`+tokBon+`","expiration":"2027-01-28"}`)
	if rep.StatusCode != http.StatusOK {
		t.Fatalf("partage non posé : %s", corps)
	}
}

func TestMissionRepertoireEtPR(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	rep, corps := e.req(http.MethodPost, "/api/github/mission", `{"mission":"m1"}`)
	if rep.StatusCode != http.StatusOK || !strings.Contains(corps, `"pr":7`) {
		t.Fatalf("mission refusée : %d %s", rep.StatusCode, corps)
	}
	// Branche dédiée créée depuis main.
	if len(f.refsCrees) != 1 || f.refsCrees[0] != "refs/heads/coord/missions/m1" {
		t.Fatalf("branche de mission inattendue : %v", f.refsCrees)
	}
	// PR ouverte sur cette branche.
	if len(f.pullsOuvertes) != 1 || f.pullsOuvertes[0] != "coord/missions/m1" {
		t.Fatalf("PR inattendue : %v", f.pullsOuvertes)
	}
	// Un répertoire PAR MISSION : les 4 fichiers sous coord/.
	presents := 0
	for _, c := range f.putChemins {
		if strings.Contains(c, "coord/") {
			presents++
		}
		if !strings.Contains(c, "@coord/missions/m1") &&
			!strings.Contains(c, "coord/README.md@") {
			t.Fatalf("fichier hors périmètre : %s", c)
		}
	}
	if presents != 4 {
		t.Fatalf("fichiers de mission inattendus : %d (%v)", presents, f.putChemins)
	}
	if !strings.Contains(strings.Join(f.putChemins, ","), "mission.md") ||
		!strings.Contains(strings.Join(f.putChemins, ","), "knowledge/.gitkeep") ||
		!strings.Contains(strings.Join(f.putChemins, ","), "rapports/.gitkeep") {
		t.Fatalf("répertoire de mission incomplet : %v", f.putChemins)
	}
}

func TestPousserRefuseCheminHorsCoord(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	if _, corps := e.req(http.MethodPost, "/api/github/mission", `{"mission":"m1"}`); !strings.Contains(corps, `"pr":7`) {
		t.Fatalf("mission non créée : %s", corps)
	}
	rep, corps := e.req(http.MethodPost, "/api/github/pousser",
		`{"mission":"m1","chemin":"autre/chose.md","contenu":"x","message":"m"}`)
	if rep.StatusCode != http.StatusBadRequest || !strings.Contains(corps, "CHEMIN_HORS_COORD") {
		t.Fatalf("chemin hors coord/ accepté : %d %s", rep.StatusCode, corps)
	}
	rep, corps = e.req(http.MethodPost, "/api/github/pousser",
		`{"mission":"m1","chemin":"coord/missions/m1/../x.md","contenu":"x","message":"m"}`)
	if rep.StatusCode != http.StatusBadRequest {
		t.Fatalf("traversée acceptée : %d %s", rep.StatusCode, corps)
	}
}

func TestPousserRefuseSecret(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	e.req(http.MethodPost, "/api/github/mission", `{"mission":"m1"}`)
	rep, corps := e.req(http.MethodPost, "/api/github/pousser",
		`{"mission":"m1","chemin":"coord/missions/m1/knowledge/note.md",
		"contenu":"ma clé : github_pat_11SUPERSECRET0123456789AB","message":"m"}`)
	if rep.StatusCode != http.StatusBadGateway || !strings.Contains(corps, "secret") {
		t.Fatalf("secret poussé : %d %s", rep.StatusCode, corps)
	}
	for _, c := range f.putChemins {
		if strings.Contains(c, "note.md") {
			t.Fatalf("fichier à secret accepté : %v", f.putChemins)
		}
	}
}

func TestPousserDivergenceRepriseSansForce(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	e.req(http.MethodPost, "/api/github/mission", `{"mission":"m1"}`)
	// Le client pousse lui-même sur la branche : la tête diverge.
	f.mu.Lock()
	f.teteDivergee = true
	f.mu.Unlock()
	rep, corps := e.req(http.MethodPost, "/api/github/pousser",
		`{"mission":"m1","chemin":"coord/missions/m1/knowledge/note.md",
		"contenu":"note saine","message":"m"}`)
	if rep.StatusCode != http.StatusOK || !strings.Contains(corps, `"statut":"REPRISE"`) {
		t.Fatalf("reprise attendue : %d %s", rep.StatusCode, corps)
	}
	// Branche de reprise créée depuis l'état réel (jamais de force push
	// sur la branche divergée : aucun PUT direct dessus).
	trouve := false
	for _, ref := range f.refsCrees {
		if ref == "refs/heads/coord/missions/m1-reprise-1" {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("branche de reprise absente : %v", f.refsCrees)
	}
	for _, c := range f.putChemins {
		if strings.Contains(c, "note.md") && !strings.Contains(c, "reprise-1") {
			t.Fatalf("push sur branche divergée (force push virtuel) : %v", f.putChemins)
		}
	}
	// Commentaire sur la PR.
	if len(f.commentaires) != 1 || !strings.Contains(f.commentaires[0], "reprise") {
		t.Fatalf("commentaire PR absent : %v", f.commentaires)
	}
}

func TestPousserConvergeSansReprise(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	e.req(http.MethodPost, "/api/github/mission", `{"mission":"m1"}`)
	rep, corps := e.req(http.MethodPost, "/api/github/pousser",
		`{"mission":"m1","chemin":"coord/missions/m1/knowledge/note.md",
		"contenu":"note","message":"m"}`)
	if rep.StatusCode != http.StatusOK || !strings.Contains(corps, `"statut":"POUSSE"`) {
		t.Fatalf("push simple refusé : %d %s", rep.StatusCode, corps)
	}
	if len(f.refsCrees) != 1 { // seulement la branche de mission
		t.Fatalf("reprise inutile créée : %v", f.refsCrees)
	}
}

func TestTokenExpireFailClosed(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	// Expiration rétroactive (simulée : date passée stockée).
	if err := e.g.users.maj(func(m map[string]*utilisateur) error {
		m["sub-auth02"].GitHubPartExpire = "2020-01-01"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	rep, corps := e.req(http.MethodPost, "/api/github/mission", `{"mission":"m1"}`)
	if rep.StatusCode != http.StatusPreconditionFailed || !strings.Contains(corps, "TOKEN_EXPIRE") {
		t.Fatalf("mission acceptée avec token expiré : %d %s", rep.StatusCode, corps)
	}
	// Aucun effet de bord GitHub.
	if len(f.refsCrees) != 0 || len(f.putChemins) != 0 {
		t.Fatalf("opérations GitHub malgré expiration : %v %v", f.refsCrees, f.putChemins)
	}
}

func TestAlertesExpiration(t *testing.T) {
	f := &facticeGitHub{reposVus: 1, pushAutorise: true}
	f.teteBranche = "sha-apres-put"
	e := monterPartage(t, f, true)
	poserPartage(t, e)
	// Expiration à J-3 → alerte J-7.
	jm3 := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	if err := e.g.users.maj(func(m map[string]*utilisateur) error {
		m["sub-auth02"].GitHubPartExpire = jm3
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, corps := e.req(http.MethodGet, "/api/github/partage", "")
	if !strings.Contains(corps, `"alerte":"J-7"`) {
		t.Fatalf("alerte J-7 absente : %s", corps)
	}
	// À J-1.
	j1 := time.Now().AddDate(0, 0, 1).Format("2006-01-02")
	if err := e.g.users.maj(func(m map[string]*utilisateur) error {
		m["sub-auth02"].GitHubPartExpire = j1
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, corps = e.req(http.MethodGet, "/api/github/partage", "")
	if !strings.Contains(corps, `"alerte":"J-1"`) {
		t.Fatalf("alerte J-1 absente : %s", corps)
	}
}

// ---------------------------------------------------------------------------
// Chiffrement et garde-fous unitaires.
// ---------------------------------------------------------------------------

func TestChiffrementSecret(t *testing.T) {
	cle := base64.StdEncoding.EncodeToString(make([]byte, 32))
	chiffre, err := chiffrerSecret(cle, "secret-partage")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(chiffre, "secret-partage") {
		t.Fatalf("secret visible dans le chiffré")
	}
	clair, err := dechiffrerSecret(cle, chiffre)
	if err != nil || clair != "secret-partage" {
		t.Fatalf("déchiffrement : %v %q", err, clair)
	}
	// Clé divergente : indéchiffrable (fail-closed).
	autre := base64.StdEncoding.EncodeToString(append(make([]byte, 31), 1))
	if _, err := dechiffrerSecret(autre, chiffre); err == nil {
		t.Fatalf("déchiffrement avec mauvaise clé réussi")
	}
}

func TestCheminCoordValide(t *testing.T) {
	for _, ok := range []string{
		"coord/README.md",
		"coord/missions/m1/mission.md",
		"coord/missions/m1/knowledge/note.md",
		"coord/missions/m1/rapports/rapport-mission.md",
	} {
		if !cheminCoordValide(ok) {
			t.Fatalf("chemin refusé à tort : %s", ok)
		}
	}
	for _, ko := range []string{
		"missions/m1/x.md",
		"coord/",
		"coord/../x",
		"coord//x",
		"coord/x y.md",
		"coord/missions/m1/entrée.md",
	} {
		if cheminCoordValide(ko) {
			t.Fatalf("chemin dangereux accepté : %s", ko)
		}
	}
}

func TestSecretDetecte(t *testing.T) {
	for _, ok := range []string{
		"voici ma clé github_pat_11ABCDEFGHijklmnop0123456789",
		"sk-proj1234567890abcdefghij",
		"-----BEGIN RSA PRIVATE KEY-----",
		"AKIAIOSFODNN7EXAMPLE",
		"ghp_ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghij",
	} {
		if !secretDetecte(ok) {
			t.Fatalf("secret non détecté : %s", ok)
		}
	}
	if secretDetecte("contenu sain sans secret") {
		t.Fatalf("faux positif")
	}
}
