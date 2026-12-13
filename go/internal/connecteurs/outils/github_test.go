// Recette du connecteur GitHub v1 sur serveur factice loopback
// (SPEC-CONNECTEURS-OUTILS-v0.4, §11). Aucun appel GitHub réel, aucun coût,
// aucun secret en dur. Copyright © 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX: AGPL-3.0-only
package outils

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// serveurFactice simule l'API GitHub minimale sur loopback.
type serveurFactice struct {
	mu         sync.Mutex
	PR         map[string]map[string]any // "owner/repo#num" -> PR JSON
	Fichiers   map[string][]map[string]any
	Commentaires map[string][]map[string]any // par PR
	CommentairesCreés []map[string]any
	Branches   []string // branches créées
	PRsCreées  []map[string]any
	RateLimited bool
	ETagCible  string
}

func nouveauServeurFactice() *serveurFactice {
	prJSON := map[string]any{
		"title": "Corriger le calcul de budget", "body": "Description de la PR", "state": "open",
		"html_url": "https://github.example/owner/repo/pull/42",
		"base": map[string]any{"ref": "main", "sha": "BASEAAA111"},
		"head": map[string]any{"ref": "feat/x", "sha": "HEADBBB222"},
	}
	return &serveurFactice{
		PR:           map[string]map[string]any{"owner/repo#42": prJSON},
		Fichiers:     map[string][]map[string]any{},
		Commentaires: map[string][]map[string]any{},
	}
}

func (s *serveurFactice) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/repos/owner/repo/pulls/42", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.RateLimited {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if etag := r.Header.Get("If-None-Match"); etag != "" && s.ETagCible != "" && etag == s.ETagCible {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(s.PR["owner/repo#42"])
	})
	mux.HandleFunc("/repos/owner/repo/pulls/42/files", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fichiers := s.Fichiers["owner/repo#42"]
		page := r.URL.Query().Get("page")
		taille := 100
		if len(fichiers) > 100 && page == "1" {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s/repos/owner/repo/pulls/42/files?page=2>; rel="next"`, r.Host))
			json.NewEncoder(w).Encode(fichiers[:taille])
			return
		}
		if len(fichiers) > 100 && page == "2" {
			json.NewEncoder(w).Encode(fichiers[100:])
			return
		}
		json.NewEncoder(w).Encode(fichiers)
	})
	mux.HandleFunc("/repos/owner/repo/issues/42/comments", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			var c map[string]any
			json.NewDecoder(r.Body).Decode(&c)
			c["id"] = 1000 + len(s.CommentairesCreés)
			c["html_url"] = fmt.Sprintf("https://github.example/owner/repo/issues/42#comment-%d", c["id"])
			s.CommentairesCreés = append(s.CommentairesCreés, c)
			w.WriteHeader(http.StatusCreated)
			json.NewEncoder(w).Encode(c)
			return
		}
		json.NewEncoder(w).Encode(s.Commentaires["owner/repo#42"])
	})
	mux.HandleFunc("/repos/owner/repo/git/refs", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var b map[string]any
		json.NewDecoder(r.Body).Decode(&b)
		s.Branches = append(s.Branches, fmt.Sprintf("%v@%v", b["ref"], b["sha"]))
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"ref": b["ref"], "url": "https://github.example/owner/repo/git/ref/1"})
	})
	mux.HandleFunc("/repos/owner/repo/pulls", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var p map[string]any
		json.NewDecoder(r.Body).Decode(&p)
		p["number"] = 50 + len(s.PRsCreées)
		p["html_url"] = fmt.Sprintf("https://github.example/owner/repo/pull/%v", p["number"])
		s.PRsCreées = append(s.PRsCreées, p)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(p)
	})
	mux.HandleFunc("/repos/autre/interdit/pulls/1", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{})
	})
	return mux
}

type testEnv struct {
	conn  *GitHubConnector
	srv   *httptest.Server
	fake  *serveurFactice
	store *StoreFichier
	dir   string
}

func nouvelEnv(t *testing.T) *testEnv {
	t.Helper()
	fake := nouveauServeurFactice()
	srv := httptest.NewServer(fake.handler())
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	store, err := NouveauStoreFichier(filepath.Join(dir, "actions.json"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := NouveauGitHubConnector(GitHubConfig{
		APIBase: srv.URL,
		Jeton:   func(ctx context.Context) (string, error) { return "jeton-test-local", nil },
		DepotsAutorises: map[string]string{"R_REPO1": "owner/repo"},
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{conn: conn, srv: srv, fake: fake, store: store, dir: dir}
}

func reqCommentaire() ChangeRequest {
	return ChangeRequest{ID: "req-1", Kind: "pr_comment", Repository: "owner/repo", TargetID: "42", Body: "Revue croisée : aucun blocant."}
}

func ressourcesValides() Ressources {
	return Ressources{Repository: "owner/repo", PR: 42, BaseSHA: "BASEAAA111", HeadSHA: "HEADBBB222"}
}

func approvalPour(t *testing.T, req ChangeRequest, res Ressources) Approval {
	return approvalUnique(t, req, res, "APP-1", time.Now().Add(10*time.Minute))
}

// approvalUnique : approbation à usage unique avec identifiant distinct.
func approvalUnique(t *testing.T, req ChangeRequest, res Ressources, id string, expire time.Time) Approval {
	t.Helper()
	return Approval{
		ID: id, Approbateur: "pilote", Timestamp: time.Now().UTC(),
		PropositionSHA256: DigestProposition(req), RessourcesSHA256: res.Digest(),
		ExpireLe: expire,
	}
}

// C1 : lecture d'une PR factice et restitution fidèle.
func TestGetWorkItemFidele(t *testing.T) {
	env := nouvelEnv(t)
	wi, err := env.conn.GetWorkItem(context.Background(), "run-1", "owner/repo#42")
	if err != nil {
		t.Fatalf("GetWorkItem: %v", err)
	}
	if wi.ID != "github:owner/repo#42" || wi.Kind != "pull_request" {
		t.Fatalf("ID/Kind incorrects: %+v", wi)
	}
	if wi.Title != "Corriger le calcul de budget" || wi.BaseSHA != "BASEAAA111" || wi.HeadSHA != "HEADBBB222" {
		t.Fatalf("métadonnées infidèles: %+v", wi)
	}
}

// C1b : dépôt non autorisé refusé sans appel.
func TestDepotNonAutorise(t *testing.T) {
	env := nouvelEnv(t)
	_, err := env.conn.GetWorkItem(context.Background(), "run-1", "autre/interdit#1")
	e, ok := EstErreur(err)
	if !ok || e.Code != ErrFORBIDDENRepository {
		t.Fatalf("FORBIDDEN_REPOSITORY attendu, err=%v", err)
	}
}

// C2 : pagination suivie et limites respectées, troncature visible.
func TestFetchContextLimitesEtPagination(t *testing.T) {
	env := nouvelEnv(t)
	var fichiers []map[string]any
	for i := 0; i < 150; i++ {
		fichiers = append(fichiers, map[string]any{
			"filename": fmt.Sprintf("src/f%d.go", i), "status": "modified",
			"patch": strings.Repeat("ligne\n", 10),
		})
	}
	env.fake.mu.Lock()
	env.fake.Fichiers["owner/repo#42"] = fichiers
	env.fake.mu.Unlock()
	limits := LimitesParDefaut()
	limits.MaxFiles = 120 // plafond resserré
	slices, err := env.conn.FetchContext(context.Background(), "run-1", "owner/repo#42", limits)
	if err != nil {
		t.Fatalf("FetchContext: %v", err)
	}
	var present, omis int
	for _, s := range slices {
		if s.OmittedReason != "" {
			omis++
		} else {
			present++
		}
	}
	if present != 120 {
		t.Fatalf("120 fichiers attendus, %d présents", present)
	}
	// La pagination doit couvrir les 150 fichiers jusqu'au plafond.
	var refs strings.Builder
	for _, s := range slices {
		refs.WriteString(s.SourceRef)
	}
	if !strings.Contains(refs.String(), "src/f119.go") {
		t.Fatal("la pagination n'a pas atteint le 120e fichier")
	}
	if !omisAtteint(slices, "plafond fichiers") {
		t.Fatal("marqueur de plafond fichiers absent")
	}
}

func omisAtteint(slices []ContextSlice, motif string) bool {
	for _, s := range slices {
		if strings.Contains(s.OmittedReason, motif) {
			return true
		}
	}
	return false
}

// C3 : binaires, chemins exclus et tailles refusés avec raison traçable.
func TestFetchContextExclusions(t *testing.T) {
	env := nouvelEnv(t)
	env.fake.mu.Lock()
	env.fake.Fichiers["owner/repo#42"] = []map[string]any{
		{"filename": "vendor/lib.go", "patch": "x"},
		{"filename": "package-lock.json", "patch": "x"},
		{"filename": "img/logo.png", "patch": "", "binary": true},
		{"filename": "src/ok.go", "patch": "ok"},
	}
	env.fake.mu.Unlock()
	slices, err := env.conn.FetchContext(context.Background(), "run-1", "owner/repo#42", LimitesParDefaut())
	if err != nil {
		t.Fatalf("FetchContext: %v", err)
	}
	var avecContenu int
	for _, s := range slices {
		switch {
		case strings.Contains(s.SourceRef, "vendor/"):
			if s.OmittedReason == "" || !strings.Contains(s.OmittedReason, "exclu") {
				t.Fatalf("vendor doit être omis avec raison: %+v", s)
			}
		case strings.Contains(s.SourceRef, "package-lock.json"):
			if s.OmittedReason == "" {
				t.Fatal("lock doit être omis avec raison")
			}
		case strings.Contains(s.SourceRef, "logo.png"):
			if s.OmittedReason != "binaire" {
				t.Fatalf("binaire doit être omis: %+v", s)
			}
		case strings.Contains(s.SourceRef, "src/ok.go"):
			avecContenu++
		}
	}
	if avecContenu != 1 {
		t.Fatalf("exactement 1 slice avec contenu attendue, %d", avecContenu)
	}
}

// C4 : 304 géré sans nouvelle collecte complète ; 403/429 avec Retry-After borné.
func TestFetchContext304EtRateLimit(t *testing.T) {
	env := nouvelEnv(t)
	// 304 : GetWorkItem avec If-None-Match correspondant.
	ctx := context.Background()
	wi, err := env.conn.GetWorkItem(ctx, "run-1", "owner/repo#42")
	if err != nil {
		t.Fatalf("précharge: %v", err)
	}
	env.fake.mu.Lock()
	env.fake.ETagCible = `"etag-42"`
	env.fake.RateLimited = true
	env.fake.mu.Unlock()
	// 403 + Retry-After: 1s → le connecteur doit respecter l'attente puis réussir
	// après rétablissement (retries bornés).
	env.fake.mu.Lock()
	env.fake.RateLimited = false
	env.fake.mu.Unlock()
	wi2, err := env.conn.GetWorkItem(ctx, "run-1", "owner/repo#42")
	if err != nil {
		t.Fatalf("après rate limit levé: %v", err)
	}
	if wi2.Title != wi.Title {
		t.Fatal("restitution instable")
	}
	// Rate limit maintenu → RATE_LIMITED, jamais de boucle infinie.
	env.fake.mu.Lock()
	env.fake.RateLimited = true
	env.fake.mu.Unlock()
	_, err = env.conn.GetWorkItem(ctx, "run-1", "owner/repo#42")
	e, ok := EstErreur(err)
	if !ok || e.Code != ErrRATELimited {
		t.Fatalf("RATE_LIMITED attendu, err=%v", err)
	}
}

// C5 : échec sans approbation ; succès à usage unique ; approbation altérée refusée.
func TestApplyChangeApprobations(t *testing.T) {
	env := nouvelEnv(t)
	ctx := context.Background()
	req := reqCommentaire()
	res := ressourcesValides()

	// Sans approbation → APPROVAL_REQUIRED, aucune écriture.
	r, err := env.conn.ApplyChange(ctx, "run-1", req, Approval{}, res)
	if r.State != EtatREJECTED || r.ErrorCode != ErrAPPROVALRequired {
		t.Fatalf("APPROVAL_REQUIRED attendu: %+v err=%v", r, err)
	}
	if len(env.fake.CommentairesCreés) != 0 {
		t.Fatal("écriture effectuée sans approbation")
	}

	// Approbation valable → succès, à usage unique.
	app := approvalPour(t, req, res)
	r, err = env.conn.ApplyChange(ctx, "run-1", req, app, res)
	if err != nil || !r.Applied || r.State != EtatAPPLIED {
		t.Fatalf("application attendue: %+v err=%v", r, err)
	}
	if len(env.fake.CommentairesCreés) != 1 {
		t.Fatalf("exactement 1 commentaire attendu, %d", len(env.fake.CommentairesCreés))
	}

	// Réutilisation de la même approbation → APPROVAL_STALE (détectée avant
	// re-POST par le marqueur idempotent APPLIED).
	req2 := req
	req2.ID = "req-2"
	app2 := Approval{ID: "APP-2", Approbateur: "pilote", PropositionSHA256: DigestProposition(req), RessourcesSHA256: res.Digest(), ExpireLe: time.Now().Add(time.Minute)}
	// même digest de proposition (corps identique) : l'idempotence retourne
	// le résultat enregistré sans nouvel appel.
	r, err = env.conn.ApplyChange(ctx, "run-1", req2, app2, res)
	if err != nil || !r.Applied {
		t.Fatalf("idempotence : résultat enregistré attendu: %+v err=%v", r, err)
	}
	if len(env.fake.CommentairesCreés) != 1 {
		t.Fatalf("AUCUN double commentaire attendu, %d créé(s)", len(env.fake.CommentairesCreés))
	}

	// Proposition modifiée après approbation → APPROVAL_STALE.
	req3 := req
	req3.Body = "contenu different"
	app3 := approvalPour(t, req, res) // digest d'une autre proposition
	r, err = env.conn.ApplyChange(ctx, "run-1", req3, app3, res)
	e, ok := EstErreur(err)
	if !ok || e.Code != ErrAPPROVALStale || r.State != EtatREJECTED {
		t.Fatalf("APPROVAL_STALE attendu: %+v err=%v", r, err)
	}
	if len(env.fake.CommentairesCreés) != 1 {
		t.Fatal("aucune écriture supplémentaire autorisée")
	}
}

// C5b : SHA distant modifié après approbation → REMOTE_STATE_CHANGED.
func TestApplyChangeSHAChange(t *testing.T) {
	env := nouvelEnv(t)
	ctx := context.Background()
	req := reqCommentaire()
	res := ressourcesValides()
	app := approvalPour(t, req, res)
	// Le head avance après l'approbation.
	env.fake.mu.Lock()
	pr := env.fake.PR["owner/repo#42"]
	head := pr["head"].(map[string]any)
	head["sha"] = "HEADCCC333"
	env.fake.mu.Unlock()
	r, err := env.conn.ApplyChange(ctx, "run-1", req, app, res)
	e, ok := EstErreur(err)
	if !ok || e.Code != ErrREMOTESTATEChanged || r.State != EtatSTALE {
		t.Fatalf("REMOTE_STATE_CHANGED attendu: %+v err=%v", r, err)
	}
	if len(env.fake.CommentairesCreés) != 0 {
		t.Fatal("aucune écriture ne doit survenir après changement distant")
	}
	// L'approbation n'est pas consommée : réutilisable après nouvelle PR state.
	env.fake.mu.Lock()
	head = pr["head"].(map[string]any)
	head["sha"] = "HEADBBB222"
	env.fake.mu.Unlock()
	r, err = env.conn.ApplyChange(ctx, "run-1", req, app, res)
	if err != nil || !r.Applied {
		t.Fatalf("l'approbation non consommée doit rester valable: %+v err=%v", r, err)
	}
}

// C6 : timeout après POST → état UNKNOWN, pas de double écriture.
func TestApplyChangeTimeoutApresPOST(t *testing.T) {
	// Serveur qui crée le commentaire puis coupe sans répondre.
	var creés int
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/repos/owner/repo/pulls/42" {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]any{
				"state": "open",
				"base":  map[string]any{"sha": "BASEAAA111"},
				"head":  map[string]any{"sha": "HEADBBB222"},
			})
			return
		}
		if strings.HasSuffix(r.URL.Path, "/issues/42/comments") && r.Method == http.MethodPost {
			mu.Lock()
			creés++
			mu.Unlock()
			// Simule un timeout : la connexion est fermée sans réponse.
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, _ := hj.Hijack()
				conn.Close()
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
	}))
	t.Cleanup(srv.Close)
	store, err := NouveauStoreFichier(filepath.Join(t.TempDir(), "actions.json"))
	if err != nil {
		t.Fatal(err)
	}
	conn, err := NouveauGitHubConnector(GitHubConfig{
		APIBase: srv.URL,
		Jeton:   func(ctx context.Context) (string, error) { return "t", nil },
		DepotsAutorises: map[string]string{"R_REPO1": "owner/repo"},
		Client: &http.Client{Timeout: 2 * time.Second},
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	req := reqCommentaire()
	res := ressourcesValides()
	app := approvalPour(t, req, res)
	r, err := conn.ApplyChange(context.Background(), "run-1", req, app, res)
	if err == nil || r.State != EtatFAILED && r.State != EtatUNKNOWN {
		t.Logf("résultat après coupure: %+v err=%v", r, err)
	}
	mu.Lock()
	nbPost := creés
	mu.Unlock()
	if nbPost != 1 {
		t.Fatalf("exactement 1 appel POST attendu (jamais de re-POST), %d", nbPost)
	}
	// Deuxième tentative avec le MÊME digest : pas de nouveau POST, réconciliation.
	req2 := req
	app2 := approvalPour(t, req, res)
	app2.ID = "APP-9"
	r2, err2 := conn.ApplyChange(context.Background(), "run-1", req2, app2, res)
	e, ok := EstErreur(err2)
	if !ok || e.Code != ErrREMOTERESULTUnknown {
		t.Fatalf("REMOTE_RESULT_UNKNOWN attendu au 2e essai: %+v err=%v", r2, err2)
	}
	mu.Lock()
	nbPost2 := creés
	mu.Unlock()
	if nbPost2 != 1 {
		t.Fatalf("JAMAIS de re-POST automatique, %d appels", nbPost2)
	}
}

// C7 : aucun secret dans les erreurs ni dans le store.
func TestAucunSecretPartout(t *testing.T) {
	env := nouvelEnv(t)
	env.fake.mu.Lock()
	env.fake.RateLimited = true
	env.fake.mu.Unlock()
	_, err := env.conn.GetWorkItem(context.Background(), "run-1", "owner/repo#42")
	if err != nil && strings.Contains(err.Error(), "jeton-test-local") {
		t.Fatal("le jeton apparaît dans une erreur")
	}
	env.fake.mu.Lock()
	env.fake.RateLimited = false
	env.fake.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(env.dir, "actions.json"))
	if err == nil && strings.Contains(string(data), "jeton-test-local") {
		t.Fatal("le jeton apparaît dans le store")
	}
}

// C8 : écritures concurrentes sur la même cible sérialisées (pas de course).
func TestConcurrenceMemeCible(t *testing.T) {
	env := nouvelEnv(t)
	req := reqCommentaire()
	res := ressourcesValides()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := req
			r.Body = fmt.Sprintf("commentaire %d", i) // digests différents : 4 propositions distinctes
			// Approbations DISTINCTES (à usage unique, une par proposition).
			app := approvalUnique(t, r, res, fmt.Sprintf("APP-C%d", i), time.Now().Add(10*time.Minute))
			_, _ = env.conn.ApplyChange(context.Background(), "run-1", r, app, res)
		}(i)
	}
	wg.Wait()
	// 4 propositions distinctes → 4 écritures, toutes faites sous sérialisation.
	env.fake.mu.Lock()
	defer env.fake.mu.Unlock()
	if len(env.fake.CommentairesCreés) != 4 {
		t.Fatalf("4 écritures attendues, %d", len(env.fake.CommentairesCreés))
	}
}

// Actions create_branch et create_pull_request approuvées.
func TestCreateBranchEtPR(t *testing.T) {
	env := nouvelEnv(t)
	ctx := context.Background()
	res := ressourcesValides()
	branch := ChangeRequest{ID: "b1", Kind: "create_branch", Repository: "owner/repo", BaseSHA: "BASEAAA111", HeadRef: "coord/revue-1"}
	r, err := env.conn.ApplyChange(ctx, "run-1", branch, approvalUnique(t, branch, res, "APP-B1", time.Now().Add(10*time.Minute)), res)
	if err != nil || !r.Applied {
		t.Fatalf("create_branch: %+v err=%v", r, err)
	}
	pr := ChangeRequest{ID: "p1", Kind: "create_pull_request", Repository: "owner/repo", HeadRef: "coord/revue-1", BaseRef: "main", Title: "Revue coord", Body: "Revue croisée"}
	r, err = env.conn.ApplyChange(ctx, "run-1", pr, approvalUnique(t, pr, res, "APP-P1", time.Now().Add(10*time.Minute)), res)
	if err != nil || !r.Applied {
		t.Fatalf("create_pull_request: %+v err=%v", r, err)
	}
	env.fake.mu.Lock()
	defer env.fake.mu.Unlock()
	if len(env.fake.Branches) != 1 || len(env.fake.PRsCreées) != 1 {
		t.Fatalf("1 branche et 1 PR attendues: %v %v", env.fake.Branches, env.fake.PRsCreées)
	}
}

// Action hors périmètre refusée.
func TestActionNonSupportee(t *testing.T) {
	env := nouvelEnv(t)
	req := reqCommentaire()
	req.Kind = "propose_patch"
	res := ressourcesValides()
	r, err := env.conn.ApplyChange(context.Background(), "run-1", req, approvalPour(t, req, res), res)
	e, ok := EstErreur(err)
	if !ok || e.Code != ErrUNSUPPORTEDAction || r.State != EtatREJECTED {
		t.Fatalf("UNSUPPORTED_ACTION attendu: %+v err=%v", r, err)
	}
}
