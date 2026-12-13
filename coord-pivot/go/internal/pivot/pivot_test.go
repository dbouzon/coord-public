// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

// Batterie P1a (M-COORD-PIVOT-01, spec v0.5) : factice buffer deterministe,
// aucune cle, aucun reseau externe. Chaque chemin fail-closed eprouve ; le
// registre interne, l'idempotence et le budget sont des doublures.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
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

type registreInterneFactice struct{ refus bool }

func (r registreInterneFactice) Autorise(profilID, flux, demandeur string) bool { return !r.refus }

type entreeRegistre struct {
	empreinte string
	rep       *Reponse
}

type registreFactice struct {
	mu       sync.Mutex
	reponses map[string]entreeRegistre
	tombe    map[string]bool
	encours  map[string]bool
}

func nouveauRegistre() *registreFactice {
	return &registreFactice{reponses: map[string]entreeRegistre{}, tombe: map[string]bool{}, encours: map[string]bool{}}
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
	if r.tombe[echangeID] {
		// Tombstone : l'identifiant n'est jamais libre (spec v0.5 §5.3).
		return nil, rejet(CodePolicy, "echange cloture, reponse purgee (tombstone)")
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

// Purger : simule la purge de retention ; le tombstone subsiste.
func (r *registreFactice) Purger(echangeID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if e, ok := r.reponses[echangeID]; ok && e.rep != nil {
		delete(r.reponses, echangeID)
		r.tombe[echangeID] = true
	}
}

type budgetFactice struct {
	mu      sync.Mutex
	plafond int64
	reserve int64
	regle   int64
	libere  int
}

func (b *budgetFactice) Reserver(echangeID string, centimes int64) *RejetPivot {
	b.mu.Lock()
	defer b.mu.Unlock()
	if centimes > b.plafond {
		return rejet(CodePolicy, "plafond depasse")
	}
	b.reserve = centimes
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

// reponseFactice : reponse au format officiel OpenAI (fixture, metadonnees inertes incluses).
const reponseFactice = `{"id":"chatcmpl-factice","object":"chat.completion","created":1765632000,"model":"factice-modele-1","choices":[{"message":{"content":"reponse deterministe"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`

type envTest struct {
	conf      *ProfilConfiance
	deps      Deps
	registre  *registreFactice
	budget    *budgetFactice
	appels    int
	mu        sync.Mutex
	corpsRecu []byte
	srv       *httptest.Server
}

func (e *envTest) compteur() int { e.mu.Lock(); defer e.mu.Unlock(); return e.appels }

func monter(t *testing.T, modifier func(*ProfilConfiance), handler http.HandlerFunc) *envTest {
	t.Helper()
	e := &envTest{registre: nouveauRegistre(), budget: &budgetFactice{plafond: 1 << 20}}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		e.appels++
		corps, _ := readAll(r)
		e.corpsRecu = corps
		e.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if handler != nil {
			handler(w, r)
			return
		}
		_, _ = w.Write([]byte(reponseFactice))
	}))
	t.Cleanup(e.srv.Close)
	dir := t.TempDir()
	cheminCle := filepath.Join(dir, "cle.key")
	if err := os.WriteFile(cheminCle, []byte("cle-test"), 0o600); err != nil {
		t.Fatal(err)
	}
	conf := &ProfilConfiance{
		ID: "factice", Profil: "openai-chat-v1", Model: "factice-modele-1", ChampBorneSortie: "max_tokens",
		Endpoint: e.srv.URL, Methode: "POST",
		HotesAutorises:     []string{strings.TrimPrefix(e.srv.URL, "http://")},
		BorneRequeteOctets: 1 << 18, BorneReponseOctets: 1 << 20, TimeoutMs: 3000,
		RapprochementMaxHeures: 72,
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
	e.deps = Deps{RegistreInterne: registreInterneFactice{}, Registre: e.registre, Budget: e.budget, Demandeur: "exec-test"}
	return e
}

func readAll(r *http.Request) ([]byte, error) {
	buf := make([]byte, 4096)
	n, _ := r.Body.Read(buf)
	if n == len(buf) {
		return append(buf[:n:n], []byte("...")...), nil
	}
	return buf[:n], nil
}

func requeteNominal() Requete {
	return Requete{
		Profil: "factice", Flux: "plan", EchangeID: "e-1",
		Canonique: RequeteCanonique{Messages: []MessageChat{{Role: "user", Content: "bonjour"}}},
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
	// Plafond de sortie TOUJOURS envoye + model du profil (spec v0.5 §3, §5.1).
	var corps map[string]any
	if json.Unmarshal(e.corpsRecu, &corps) != nil {
		t.Fatal("corps recu non JSON")
	}
	if corps["model"] != "factice-modele-1" {
		t.Fatalf("model du profil absent: %v", corps["model"])
	}
	if corps["max_tokens"] != float64(1024) {
		t.Fatalf("plafond de sortie non envoye: %v", corps["max_tokens"])
	}
	if e.budget.regle <= 0 {
		t.Fatalf("budget non regle")
	}
}

func TestChampBorneMaxCompletionTokens(t *testing.T) {
	e := monter(t, func(c *ProfilConfiance) { c.ChampBorneSortie = "max_completion_tokens" }, nil)
	if _, rej := P(e.conf, e.deps, requeteNominal()); rej != nil {
		t.Fatal(rej)
	}
	var corps map[string]any
	_ = json.Unmarshal(e.corpsRecu, &corps)
	if corps["max_completion_tokens"] != float64(1024) || corps["max_tokens"] != nil {
		t.Fatalf("mapping max_completion_tokens inattendu: %v", corps)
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
		t.Fatalf("rejeu : appel rejoue (%d)", e.compteur())
	}
}

func TestTombstoneApresPurge(t *testing.T) {
	e := monter(t, nil, nil)
	if _, rej := P(e.conf, e.deps, requeteNominal()); rej != nil {
		t.Fatal(rej)
	}
	e.registre.Purger("e-1")
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodePolicy {
		t.Fatalf("tombstone : attendu E_POLICY, obtenu %v", rej)
	}
	if e.compteur() != 1 {
		t.Fatalf("tombstone : second appel facturable emis (%d)", e.compteur())
	}
}

func TestRejeuConcurrent(t *testing.T) {
	e := monter(t, nil, nil)
	e.registre.encours["e-1"] = true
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

func TestRegistreInterneRefuse(t *testing.T) {
	e := monter(t, nil, nil)
	e.deps.RegistreInterne = registreInterneFactice{refus: true}
	if _, rej := P(e.conf, e.deps, requeteNominal()); rej == nil || rej.Code != CodeAnnexeRefusee {
		t.Fatalf("attendu E_ANNEXE_REFUSEE, obtenu %v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("appel emis malgre registre interne refuse")
	}
}

func TestDecoderRequeteStrict(t *testing.T) {
	vectors := map[string]string{
		"model":       `{"model":"m","messages":[{"role":"user","content":"c"}]}`,
		"stream":      `{"messages":[{"role":"user","content":"c"}],"stream":true}`,
		"tools":       `{"messages":[{"role":"user","content":"c"}],"tools":[]}`,
		"inconnu":     `{"messages":[{"role":"user","content":"c"}],"n":2}`,
		"role":        `{"messages":[{"role":"admin","content":"c"}]}`,
		"pasmessages": `{}`,
		"residu":      `{"messages":[{"role":"user","content":"c"}]} residu`,
	}
	for nom, corps := range vectors {
		if _, rej := DecoderRequeteStrict([]byte(corps)); rej == nil {
			t.Fatalf("%s : attendu un rejet", nom)
		}
	}
	if c, rej := DecoderRequeteStrict([]byte(`{"messages":[{"role":"user","content":"c"}]}`)); rej != nil || len(c.Messages) != 1 {
		t.Fatalf("requete valide rejetee: %v %v", c, rej)
	}
}

func TestEntreeHorsBorneRejetee(t *testing.T) {
	e := monter(t, nil, nil)
	req := requeteNominal()
	req.EchangeID = "e-2"
	req.Canonique.Messages[0].Content = strings.Repeat("a", 5000) // borne entree = 4096
	_, rej := P(e.conf, e.deps, req)
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD (entree hors borne), obtenu %v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("entree hors borne emise malgre tout (%d appels)", e.compteur())
	}
}

func TestBudgetInsuffisant(t *testing.T) {
	e := monter(t, nil, nil)
	e.budget.plafond = 1
	if _, rej := P(e.conf, e.deps, requeteNominal()); rej == nil || rej.Code != CodePolicy {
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
}

func TestContentTypeExige(t *testing.T) {
	e := monter(t, nil, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Del("Content-Type")
		_, _ = w.Write([]byte(reponseFactice))
	})
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD (content-type), obtenu %v", rej)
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
}

func TestCorpsHorsBorne(t *testing.T) {
	e := monter(t, func(c *ProfilConfiance) { c.BorneReponseOctets = 32 }, nil)
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD, obtenu %v", rej)
	}
}

func TestTimeoutFournisseur(t *testing.T) {
	e := monter(t, func(c *ProfilConfiance) { c.TimeoutMs = 80 }, func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(400 * time.Millisecond)
		_, _ = w.Write([]byte(reponseFactice))
	})
	_, rej := P(e.conf, e.deps, requeteNominal())
	if rej == nil || rej.Code != CodeTimeout {
		t.Fatalf("attendu E_TIMEOUT, obtenu %v", rej)
	}
}

func TestReponseHorsSchema(t *testing.T) {
	vectors := map[string]string{
		"sans usage":           `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}]}`,
		"champ inconnu":        `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2},"z":"x"}`,
		"inert invalide":       `{"id":42,"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
		"usage incoherent":     `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":2,"completion_tokens":3,"total_tokens":6}}`,
		"usage supplementaire": `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2,"x":1}}`,
		"model divergent":      `{"model":"autre-modele","choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
		"deux choix":           `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"},{"message":{"content":"d"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
		"finish inconnu":       `{"choices":[{"message":{"content":"c"},"finish_reason":"peut-etre"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`,
		"usage flottant":       `{"choices":[{"message":{"content":"c"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1.5,"completion_tokens":1,"total_tokens":2}}`,
		"non json":             `pas du json`,
	}
	for nom, corps := range vectors {
		if _, rej := ValiderReponse([]byte(corps), "factice-modele-1"); rej == nil {
			t.Fatalf("%s : attendu un rejet", nom)
		}
	}
	if rep, rej := ValiderReponse([]byte(reponseFactice), "factice-modele-1"); rej != nil || rep.Contenu != "reponse deterministe" {
		t.Fatalf("fixture officielle rejetee: %v %v", rep, rej)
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

func TestAdresseGlobale(t *testing.T) {
	refusees := []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "169.254.1.1", "0.0.0.0", "240.0.0.1", "::1", "fe80::1", "fc00::1", "fd12::1", "::ffff:10.0.0.1", "ff02::1"}
	for _, s := range refusees {
		if adresseGlobale(net.ParseIP(s)) {
			t.Fatalf("adresse non globale acceptee: %s", s)
		}
	}
	globales := []string{"93.184.216.34", "2001:db8::1", "2a01::1"}
	for _, s := range globales {
		if !adresseGlobale(net.ParseIP(s)) {
			t.Fatalf("adresse globale refusee: %s", s)
		}
	}
}

func TestProfilInvalide(t *testing.T) {
	c := &ProfilConfiance{ID: "x", Profil: "openai-chat-v1", Model: "m", ChampBorneSortie: "max_tokens", Methode: "POST", TimeoutMs: 1000, RapprochementMaxHeures: 72, BorneRequeteOctets: 1024, BorneReponseOctets: 1024, PortAutorise: 443}
	c.Endpoint = "https://api.exemple.tld/v1/chat/completions?q=1"
	c.HotesAutorises = []string{"api.exemple.tld"}
	if err := c.Valider(); err == nil {
		t.Fatal("endpoint avec query accepte")
	}
	c.Endpoint = "https://api.exemple.tld/v1/chat/completions"
	c.PortAutorise = 8443
	if err := c.Valider(); err == nil {
		t.Fatal("port non autorise accepte")
	}
	c.PortAutorise = 443
	c.ChampBorneSortie = "autre"
	if err := c.Valider(); err == nil {
		t.Fatal("champ_borne_sortie invalide accepte")
	}
}

func TestCleSymlinkRefusee(t *testing.T) {
	dir := t.TempDir()
	cible := filepath.Join(dir, "cible")
	if err := os.WriteFile(cible, []byte("cle"), 0o600); err != nil {
		t.Fatal(err)
	}
	lien := filepath.Join(dir, "lien")
	if err := os.Symlink(cible, lien); err != nil {
		t.Skip("symlink indisponible")
	}
	if _, err := lireCle(lien); err == nil {
		t.Fatal("cle symlink acceptee")
	}
}

func TestProfilPermissions(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "p.json")
	if err := os.WriteFile(chemin, []byte(`{"id":"x"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ChargerProfil(chemin); err == nil {
		t.Fatal("profil 0644 accepte : attendu un echec")
	}
}
