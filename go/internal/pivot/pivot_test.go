// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

// Batterie P1 (M-COORD-PIVOT-01) : serveur factice buffer deterministe, aucune
// cle, aucun reseau externe. Chaque chemin fail-closed de la spec v0.3 est
// eprouve ; l'idempotence, le budget et l'annuaire sont des doublures.

import (
	"crypto/sha256"
	"encoding/hex"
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

// --- doublures -------------------------------------------------------------

type annuaireFactice struct{ refus bool }

func (a annuaireFactice) Autorise(profil, capacite string) bool { return !a.refus }

type entreeRegistre struct {
	empreinte string
	rep       *Reponse
}

type registreFactice struct {
	mu       sync.Mutex
	reponses map[string]entreeRegistre
	encours  map[string]bool
}

func nouveauRegistre() *registreFactice {
	return &registreFactice{reponses: map[string]entreeRegistre{}, encours: map[string]bool{}}
}

func (r *registreFactice) Verifier(echangeID, empreinte string) (*Reponse, *RejetPivot) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.reponses[echangeID]; ok {
		if e.empreinte != empreinte {
			return nil, rejet(CodeRejeu, "empreinte differente")
		}
		return e.rep, nil
	}
	if r.encours[echangeID] {
		return nil, rejet(CodeEnCours, "echange en cours")
	}
	r.encours[echangeID] = true
	return nil, nil
}

func (r *registreFactice) Enregistrer(echangeID, empreinte string, rep *Reponse) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reponses[echangeID] = entreeRegistre{empreinte: empreinte, rep: rep}
	delete(r.encours, echangeID)
}

func (r *registreFactice) Abandonner(echangeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.encours, echangeID)
}

type budgetFactice struct {
	mu      sync.Mutex
	plafond int64
	reserve int64
	regle   int64
	libere  int
	appels  int
}

func (b *budgetFactice) Reserver(echangeID string, centimes int64) *RejetPivot {
	b.mu.Lock()
	defer b.mu.Unlock()
	if centimes > b.plafond {
		return rejet(CodePolicy, "plafond depasse")
	}
	b.reserve = centimes
	b.appels++
	return nil
}

func (b *budgetFactice) Regler(echangeID string, reel int64) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if reel > b.reserve {
		reel = b.reserve
	}
	b.regle = reel
}

func (b *budgetFactice) Liberer(echangeID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.libere++
}

// --- environnement ----------------------------------------------------------

const corpsFactice = `{"choices":[{"message":{"content":"reponse deterministe"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`

type envTest struct {
	conf     *ProfilConfiance
	deps     Deps
	registre *registreFactice
	budget   *budgetFactice
	appels   int
	mu       sync.Mutex
	srv      *httptest.Server
}

func (e *envTest) compteur() int { e.mu.Lock(); defer e.mu.Unlock(); return e.appels }

// monter : serveur factice buffer deterministe sur 127.0.0.1 (exception
// localhost de la spec §4), profil de confiance et cle en fichiers temporaires 0600.
func monter(t *testing.T, modifier func(*ProfilConfiance), handler http.HandlerFunc) *envTest {
	t.Helper()
	e := &envTest{registre: nouveauRegistre(), budget: &budgetFactice{plafond: 1 << 20}}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		e.appels++
		e.mu.Unlock()
		if handler != nil {
			handler(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(corpsFactice))
	}))
	t.Cleanup(e.srv.Close)
	dir := t.TempDir()
	cheminCle := filepath.Join(dir, "cle.key")
	if err := os.WriteFile(cheminCle, []byte("cle-test"), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := &ProfilConfiance{
		ID: "factice", Profil: "openai-chat-v1", Endpoint: e.srv.URL, Methode: "POST",
		HotesAutorises: []string{strings.TrimPrefix(e.srv.URL, "http://")},
		BorneOctets:    1 << 20, TimeoutMs: 3000,
	}
	conf.Auth.Type = "bearer"
	conf.Auth.CheminCle = cheminCle
	conf.Budget.Facturable = true
	conf.Budget.TarifEntreeMicroC = 1000
	conf.Budget.TarifSortieMicroC = 4000
	conf.Budget.BornesTokens = [2]int{4096, 1024}
	if modifier != nil {
		modifier(conf)
	}
	e.conf = conf
	e.deps = Deps{Annuaire: annuaireFactice{}, Registre: e.registre, Budget: e.budget}
	return e
}

func requeteNominal() Requete {
	return Requete{
		Profil:    "factice",
		EchangeID: "e-1",
		Canonique: RequeteCanonique{
			Model:    "factice-1",
			Messages: []MessageChat{{Role: "user", Content: "bonjour"}},
		},
	}
}

// --- vecteurs ----------------------------------------------------------------

func TestPivotNominal(t *testing.T) {
	e := monter(t, nil, nil)
	rep, rej := P(e.conf, e.deps, requeteNominal())
	if rej != nil {
		t.Fatalf("rejet inattendu: %v", rej)
	}
	if rep.Contenu != "reponse deterministe" || rep.FinishReason != "stop" || rep.Usage.TotalTokens != 17 {
		t.Fatalf("reponse inattendue: %+v", rep)
	}
	if e.compteur() != 1 {
		t.Fatalf("appels http = %d", e.compteur())
	}
	if e.budget.regle <= 0 {
		t.Fatalf("budget non regle")
	}
}

func TestRejeuIdentique(t *testing.T) {
	e := monter(t, nil, nil)
	rep1, rej := P(e.conf, e.deps, requeteNominal())
	if rej != nil {
		t.Fatal(rej)
	}
	rep2, rej := P(e.conf, e.deps, requeteNominal())
	if rej != nil {
		t.Fatal(rej)
	}
	if rep1.Contenu != rep2.Contenu {
		t.Fatal("rejeu : reponses differentes")
	}
	if e.compteur() != 1 {
		t.Fatalf("rejeu : appel http rejoue (%d)", e.compteur())
	}
}

func TestRejeuConcurrent(t *testing.T) {
	e := monter(t, nil, nil)
	e.registre.encours["e-1"] = true // echange deja en cours
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodeEnCours {
		t.Fatalf("attendu E_EN_COURS, obtenu %v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("appel emis pendant un echange en cours")
	}
}

func TestRejeuContenuDifferent(t *testing.T) {
	e := monter(t, nil, nil)
	if _, rej := P(e.conf, e.deps, requeteNominal()); rej != nil {
		t.Fatal(rej)
	}
	req := requeteNominal()
	req.Canonique.Messages[0].Content = "autre chose"
	_, rej := P(e.conf, e.deps, req)
	if rej == nil || rej.Code != CodeRejeu {
		t.Fatalf("attendu E_REJEU, obtenu %v", rej)
	}
}

func TestProfilInconnu(t *testing.T) {
	e := monter(t, nil, nil)
	if _, rej := P(nil, e.deps, requeteNominal()); rej == nil || rej.Code != CodeProfilInconnu {
		t.Fatalf("attendu E_PROFIL_INCONNU, obtenu %v", rej)
	}
}

func TestAnnuaireRefuse(t *testing.T) {
	e := monter(t, nil, nil)
	e.deps.Annuaire = annuaireFactice{refus: true}
	if _, rej := P(e.conf, e.deps, requeteNominal()); rej == nil || rej.Code != CodeAnnexeRefusee {
		t.Fatalf("attendu E_ANNEXE_REFUSEE, obtenu %v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("appel emis malgre annuaire refuse")
	}
}

func TestDecoderRequeteStrict(t *testing.T) {
	vectors := map[string]string{
		"stream":      `{"model":"m","messages":[{"role":"user","content":"c"}],"stream":true}`,
		"tools":       `{"model":"m","messages":[{"role":"user","content":"c"}],"tools":[]}`,
		"inconnu":     `{"model":"m","messages":[{"role":"user","content":"c"}],"n":2}`,
		"role":        `{"model":"m","messages":[{"role":"admin","content":"c"}]}`,
		"pasmessages": `{"model":"m"}`,
		"residu":      `{"model":"m","messages":[{"role":"user","content":"c"}]} residu`,
	}
	for nom, corps := range vectors {
		if _, rej := DecoderRequeteStrict([]byte(corps)); rej == nil {
			t.Fatalf("%s : attendu un rejet", nom)
		}
	}
	if c, rej := DecoderRequeteStrict([]byte(`{"model":"m","messages":[{"role":"user","content":"c"}]}`)); rej != nil || c.Model != "m" {
		t.Fatalf("requete valide rejetee: %v %v", c, rej)
	}
}

func TestBudgetInsuffisant(t *testing.T) {
	e := monter(t, nil, nil)
	e.budget.plafond = 1 // 1 centime : reservation conservatrice refusee
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodePolicy {
		t.Fatalf("attendu E_POLICY, obtenu %v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("appel emis malgre budget refuse")
	}
}

func TestStatutHTTPErreur(t *testing.T) {
	e := monter(t, nil, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD, obtenu %v", rej)
	}
	if e.budget.libere != 1 {
		t.Fatalf("reservation non liberee apres erreur fournisseur")
	}
}

func TestRedirectionInterdite(t *testing.T) {
	e := monter(t, nil, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://127.0.0.1:1/ailleurs", http.StatusFound)
	})
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil {
		t.Fatal("redirection suivie : attendu un rejet")
	}
	if rej.Code != CodeIssueInconnue && rej.Code != CodePayload {
		t.Fatalf("code inattendu: %v", rej)
	}
}

func TestCorpsHorsBorne(t *testing.T) {
	e := monter(t, func(c *ProfilConfiance) { c.BorneOctets = 32 }, nil)
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD, obtenu %v", rej)
	}
}

func TestTimeoutFournisseur(t *testing.T) {
	e := monter(t, func(c *ProfilConfiance) { c.TimeoutMs = 80 }, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		_, _ = w.Write([]byte(corpsFactice))
	})
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodeTimeout {
		t.Fatalf("attendu E_TIMEOUT, obtenu %v", rej)
	}
	if e.budget.libere != 1 {
		t.Fatalf("reservation non liberee apres timeout")
	}
}

func TestReponseHorsSchema(t *testing.T) {
	vectors := map[string]string{
		"sans usage":     `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}]}`,
		"champ inconnu":  `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2},"id":"x"}`,
		"deux choix":     `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"},{"message":{"content":"d"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
		"finish inconnu": `{"choices":[{"message":{"content":"c"},"finish_reason":"peut-etre"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
		"usage flottant": `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1.5,"completion_tokens":1,"total_tokens":2}}`,
		"non json":       `pas du json`,
	}
	for nom, corps := range vectors {
		if _, rej := ValiderReponse([]byte(corps)); rej == nil {
			t.Fatalf("%s : attendu un rejet", nom)
		}
	}
}

func TestEmpreintesSchemas(t *testing.T) {
	manifeste := map[string]string{}
	corps, err := os.ReadFile("schemas/manifeste.json")
	if err != nil {
		t.Fatalf("manifeste illisible: %v", err)
	}
	for _, ligne := range strings.Split(strings.TrimSpace(string(corps)), "\n") {
		champs := strings.Fields(ligne)
		if len(champs) != 2 {
			t.Fatalf("ligne manifeste invalide: %q", ligne)
		}
		manifeste[champs[1]] = champs[0]
	}
	for _, nom := range []string{"requete.schema.json", "reponse.schema.json"} {
		b, err := os.ReadFile("schemas/" + nom)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != manifeste[nom] {
			t.Fatalf("empreinte divergente pour %s", nom)
		}
	}
}

func TestProfilPermissions(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "p.json")
	if err := os.WriteFile(chemin, []byte(`{"id":"x","profil":"openai-chat-v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ChargerProfil(chemin); err == nil {
		t.Fatal("profil 0644 accepte : attendu un echec")
	}
}

func TestProfilValideHote(t *testing.T) {
	if err := (&ProfilConfiance{ID: "x", Endpoint: "https://api.exemple.tld/v1/chat/completions"}).Valider(); err == nil {
		t.Fatal("hote non autorise accepte")
	}
	c := &ProfilConfiance{ID: "x", Profil: "openai-chat-v1", Methode: "POST", TimeoutMs: 1000, BorneOctets: 1024}
	c.Endpoint = "http://api.exemple.tld/v1/chat/completions"
	c.HotesAutorises = []string{"api.exemple.tld"}
	if err := c.Valider(); err == nil {
		t.Fatal("endpoint http non local accepte")
	}
}

var _ = fmt.Sprintf // garde fmt pour les vecteurs futurs

[exit 0]