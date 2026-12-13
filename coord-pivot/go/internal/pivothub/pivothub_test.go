// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivothub

// Batterie P1b (M-COORD-PIVOT-01) : factice deterministe sur 127.0.0.1, aucune
// cle reelle, aucun reseau externe. Chaque transition durable eprouvee, y
// compris la matrice de crashes point par point et la reprise apres
// redemarrage (reouverture du hub sur le meme repertoire).

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"coordengine/internal/pivot"
)

const reponseFactice = `{"id":"chatcmpl-factice","object":"chat.completion","created":1765632000,"model":"factice-modele-1","choices":[{"message":{"content":"reponse deterministe"},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`

type envTest struct {
	srv     *httptest.Server
	appels  int32
	mu      sync.Mutex
	conf    *pivot.ProfilConfiance
	dir     string
	cle     string
	support func(w http.ResponseWriter, r *http.Request)
}

func (e *envTest) compteur() int { return int(atomic.LoadInt32(&e.appels)) }

func monter(t *testing.T, modifier func(*pivot.ProfilConfiance)) *envTest {
	t.Helper()
	e := &envTest{}
	e.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&e.appels, 1)
		e.mu.Lock()
		buf := make([]byte, 65536)
		_, _ = r.Body.Read(buf)
		e.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if e.support != nil {
			e.support(w, r)
			return
		}
		_, _ = w.Write([]byte(reponseFactice))
	}))
	t.Cleanup(e.srv.Close)
	e.dir = t.TempDir()
	hubDir := filepath.Join(e.dir, "hub")
	if err := os.MkdirAll(hubDir, 0o700); err != nil {
		t.Fatal(err)
	}
	e.cle = filepath.Join(e.dir, "cle.key")
	if err := os.WriteFile(e.cle, []byte("cle-test"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hubDir, "autorisations.json"),
		[]byte(`{"profils":{"factice":["plan","preuve"]},"demandeurs":{"factice":["exec-test","enfant"]}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	e.conf = &pivot.ProfilConfiance{
		ID: "factice", Profil: "openai-chat-v1", Model: "factice-modele-1",
		ChampBorneSortie: "max_tokens", Endpoint: e.srv.URL, Methode: "POST",
		HotesAutorises:     []string{"127.0.0.1"},
		BorneRequeteOctets: 1 << 18, BorneReponseOctets: 1 << 20, TimeoutMs: 5000,
		RapprochementMaxHeures: 72,
	}
	e.conf.Auth.Type = "bearer"
	e.conf.Auth.CheminCle = e.cle
	e.conf.Budget.Facturable = true
	e.conf.Budget.TarifEntreeMicroC = 1000
	e.conf.Budget.TarifSortieMicroC = 4000
	e.conf.Budget.BornesTokens = [2]int{4096, 1024}
	if modifier != nil {
		modifier(e.conf)
	}
	return e
}

func configHub(e *envTest, opts ...func(*Config)) Config {
	cfg := Config{Repertoire: filepath.Join(e.dir, "hub"), PlafondCentimes: 1 << 24, RapprochementMaxHeures: 72}
	for _, o := range opts {
		o(&cfg)
	}
	return cfg
}

func ouvrirHub(t *testing.T, cfg Config) *Hub {
	t.Helper()
	h, err := Ouvrir(cfg)
	if err != nil {
		t.Fatalf("Ouvrir: %v", err)
	}
	t.Cleanup(h.Fermer)
	return h
}

func requeteNom() pivot.Requete {
	return pivot.Requete{
		Profil: "factice", Flux: "plan", EchangeID: "e-1",
		Canonique: pivot.RequeteCanonique{Messages: []pivot.MessageChat{{Role: "user", Content: "bonjour"}}},
	}
}

func codeDe(rej *pivot.RejetPivot) string {
	if rej == nil {
		return ""
	}
	return rej.Code
}

// --- nominal -----------------------------------------------------------------

func TestP1bNominalComplet(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e))
	rep, rej := h.Appeler(e.conf, "exec-test", requeteNom())
	if rej != nil {
		t.Fatalf("rejet inattendu: %s %s", rej.Code, rej.Detail)
	}
	if rep == nil || rep.Contenu != "reponse deterministe" {
		t.Fatalf("reponse inattendue: %+v", rep)
	}
	if e.compteur() != 1 {
		t.Fatalf("appels serveur = %d, attendu 1", e.compteur())
	}
	etat, resolution, ok := h.Signal("e-1")
	if !ok || etat != EtatCloture || resolution != "reglee" {
		t.Fatalf("etat = %s/%s ok=%v", etat, resolution, ok)
	}
	enc, plaf, rapp := h.StatsVoute()
	if enc != 0 || plaf != 1<<24 || rapp != 0 {
		t.Fatalf("voute = %d/%d/%d", enc, plaf, rapp)
	}
	// Rejeu : reponse rejouee depuis le disque, AUCUN second appel reseau.
	rep2, rej := h.Appeler(e.conf, "exec-test", requeteNom())
	if rej != nil || rep2 == nil || rep2.Contenu != rep.Contenu {
		t.Fatalf("rejeu: %+v rej=%+v", rep2, rej)
	}
	if e.compteur() != 1 {
		t.Fatalf("rejeu a produit un second appel: %d", e.compteur())
	}
}

func TestP1bRejeuConflitEmpreinte(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e))
	req := requeteNom()
	if _, rej := h.Appeler(e.conf, "exec-test", req); rej != nil {
		t.Fatal(rej)
	}
	req2 := req
	req2.Canonique.Messages = []pivot.MessageChat{{Role: "user", Content: "autre contenu"}}
	_, rej := h.Appeler(e.conf, "exec-test", req2)
	if rej == nil || rej.Code != pivot.CodeRejeu {
		t.Fatalf("attendu E_REJEU, obtenu %+v", rej)
	}
	if e.compteur() != 1 {
		t.Fatalf("conflit a produit un appel: %d", e.compteur())
	}
}

func TestP1bRefusAutorisation(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e))
	req := requeteNom()
	req.Flux = "inconnu"
	_, rej := h.Appeler(e.conf, "exec-test", req)
	if rej == nil || rej.Code != pivot.CodeAnnexeRefusee {
		t.Fatalf("attendu E_ANNEXE_REFUSEE: %+v", rej)
	}
	req = requeteNom()
	_, rej = h.Appeler(e.conf, "personne-non-habilitee", req)
	if rej == nil || rej.Code != pivot.CodeAnnexeRefusee {
		t.Fatalf("attendu E_ANNEXE_REFUSEE (demandeur): %+v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("appel emis malgre le refus: %d", e.compteur())
	}
	enc, _, _ := h.StatsVoute()
	if enc != 0 {
		t.Fatalf("reservation malgre refus: %d", enc)
	}
}

func TestP1bPlafondDepasse(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e, func(c *Config) { c.PlafondCentimes = 100 }))
	_, rej := h.Appeler(e.conf, "exec-test", requeteNom())
	if rej == nil || rej.Code != pivot.CodePolicy {
		t.Fatalf("attendu E_POLICY: %+v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("appel emis malgre plafond: %d", e.compteur())
	}
	enc, _, _ := h.StatsVoute()
	if enc != 0 {
		t.Fatalf("reservation non liberee apres refus: %d", enc)
	}
	etat, resolution, _ := h.Signal("e-1")
	if etat != EtatAnnule || resolution != "liberee_avant_emission" {
		t.Fatalf("etat = %s/%s", etat, resolution)
	}
	// Liberation durable : le rejeu repart proprement quand le plafond monte.
	h2 := ouvrirHub(t, configHub(e, func(c *Config) { c.PlafondCentimes = 1 << 24 }))
	rep, rej := h2.Appeler(e.conf, "exec-test", requeteNom())
	if rej != nil || rep == nil {
		t.Fatalf("rejeu apres liberation: %+v", rej)
	}
	if e.compteur() != 1 {
		t.Fatalf("appels = %d, attendu 1", e.compteur())
	}
}

func TestP1bConcurrenceMemProcessus(t *testing.T) {
	e := monter(t, nil)
	e.support = func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(reponseFactice))
	}
	h := ouvrirHub(t, configHub(e))
	var wg sync.WaitGroup
	codes := make([]string, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, rej := h.Appeler(e.conf, "exec-test", requeteNom())
			codes[i] = codeDe(rej)
		}(i)
	}
	wg.Wait()
	succes, enCours := 0, 0
	for _, c := range codes {
		switch c {
		case "":
			succes++
		case pivot.CodeEnCours:
			enCours++
		default:
			t.Fatalf("code inattendu: %s", c)
		}
	}
	if succes != 1 || enCours != 3 {
		t.Fatalf("succes=%d enCours=%d codes=%v", succes, enCours, codes)
	}
	if e.compteur() != 1 {
		t.Fatalf("appels = %d, attendu 1", e.compteur())
	}
}

func TestP1bRegistreCorrompuFailClosed(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e))
	if _, rej := h.Appeler(e.conf, "exec-test", requeteNom()); rej != nil {
		t.Fatal(rej)
	}
	if err := os.WriteFile(filepath.Join(e.dir, "hub", "registre.json"), []byte("{corrompu"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, rej := h.Appeler(e.conf, "exec-test", pivot.Requete{
		Profil: "factice", Flux: "plan", EchangeID: "e-2",
		Canonique: pivot.RequeteCanonique{Messages: []pivot.MessageChat{{Role: "user", Content: "bonjour"}}},
	})
	if rej == nil || rej.Code != pivot.CodeIssueInconnue || !strings.Contains(rej.Detail, "registre") {
		t.Fatalf("attendu refus registre: %+v", rej)
	}
	if e.compteur() != 1 {
		t.Fatalf("appel emis malgre registre corrompu: %d", e.compteur())
	}
	// Voute corrompue : ouverture impossible (fail-closed).
	if err := os.WriteFile(filepath.Join(e.dir, "hub", "voute.json"), []byte("{corrompu"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Ouvrir(configHub(e)); err == nil {
		t.Fatal("ouverture reussie malgre voute corrompue")
	}
}

func TestP1bRapprochementPeremption(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e, func(c *Config) { c.CrashAt = "apres_emis" }))
	_, rej := h.Appeler(e.conf, "exec-test", requeteNom())
	if rej == nil || !strings.Contains(rej.Detail, "crash") {
		t.Fatalf("crash attendu: %+v", rej)
	}
	enc, _, rapp := h.StatsVoute()
	if enc == 0 || rapp != 0 {
		t.Fatalf("reservation attendue: enc=%d rapp=%d", enc, rapp)
	}
	// Reouverture avec horloge decalee au-dela du delai de rapprochement.
	h2 := ouvrirHub(t, configHub(e))
	h2.maintenant = func() int64 { return time.Now().Unix() + 1000*3600 }
	passes, err := h2.Reprise()
	if err != nil || passes != 1 {
		t.Fatalf("reprise = %d err=%v", passes, err)
	}
	enc, _, rapp = h2.StatsVoute()
	if enc == 0 || rapp != 1 {
		t.Fatalf("rapprochement attendu: enc=%d rapp=%d", enc, rapp)
	}
}

// --- matrice de crashes : point par point --------------------------------------

// Pour chaque point d'arret : un crash simule PENDANT la transaction, puis
// reouverture du hub sur le MEME repertoire et rejeu. Les attentes viennent
// de la matrice de la spec v0.5 §5.2.
func TestP1bMatriceDeCrashes(t *testing.T) {
	cas := []struct {
		point       string
		appelsInit  int // appels serveur au moment du crash
		etatCrash   string
		codeRejeu   string // code attendu au rejeu apres reouverture
		detailRejeu string
		appelsRejeu int   // appels serveur apres le rejeu
		encours     int64 // encours voute apres le rejeu
		etatFinal   string
	}{
		{"apres_reserve", 0, EtatReserve, "", "", 1, 0, EtatCloture},
		{"apres_emis", 0, EtatEmis, pivot.CodeIssueInconnue, "crash apres emission", 0, 4139, EtatEmis},
		{"apres_recu", 1, EtatRecu, "", "", 1, 0, EtatCloture},
		{"avant_reglement", 1, EtatRecu, "", "", 1, 0, EtatCloture},
		{"avant_cloture", 1, EtatRecu, "", "", 1, 0, EtatCloture},
	}
	for _, c := range cas {
		c := c
		t.Run(c.point, func(t *testing.T) {
			e := monter(t, nil)
			h := ouvrirHub(t, configHub(e, func(cfg *Config) { cfg.CrashAt = c.point }))
			_, rej := h.Appeler(e.conf, "exec-test", requeteNom())
			if rej == nil || rej.Code != pivot.CodeIssueInconnue || !strings.Contains(rej.Detail, "crash injecte") {
				t.Fatalf("crash attendu, obtenu %+v", rej)
			}
			if e.compteur() != c.appelsInit {
				t.Fatalf("appels au crash = %d, attendu %d", e.compteur(), c.appelsInit)
			}
			etat, _, ok := h.Signal("e-1")
			if !ok || etat != c.etatCrash {
				t.Fatalf("etat persiste = %s, attendu %s", etat, c.etatCrash)
			}
			h.Fermer()
			// REOUVERTURE : reprise apres "redemarrage" du hub.
			h2 := ouvrirHub(t, configHub(e))
			rep, rej := h2.Appeler(e.conf, "exec-test", requeteNom())
			if c.codeRejeu == "" {
				if rej != nil || rep == nil || rep.Contenu != "reponse deterministe" {
					t.Fatalf("rejeu attendu en succes: rep=%+v rej=%+v", rep, rej)
				}
			} else if rej == nil || rej.Code != c.codeRejeu || !strings.Contains(rej.Detail, c.detailRejeu) {
				t.Fatalf("rejeu attendu %s (%s): %+v", c.codeRejeu, c.detailRejeu, rej)
			}
			if e.compteur() != c.appelsRejeu {
				t.Fatalf("appels apres rejeu = %d, attendu %d", e.compteur(), c.appelsRejeu)
			}
			enc, _, _ := h2.StatsVoute()
			if enc != c.encours {
				t.Fatalf("encours = %d, attendu %d", enc, c.encours)
			}
			etat, resolution, _ := h2.Signal("e-1")
			if etat != c.etatFinal {
				t.Fatalf("etat final = %s/%s, attendu %s", etat, resolution, c.etatFinal)
			}
			// REJEU SUPPLEMENTAIRE : aucun nouvel appel, jamais.
			_, _ = h2.Appeler(e.conf, "exec-test", requeteNom())
			if e.compteur() != c.appelsRejeu {
				t.Fatalf("rejeu supplementaire a emis: %d", e.compteur())
			}
		})
	}
}

// Residu de crash (fichier temporaire d'ecriture atomique) : nettoyage et
// reprise propres.
func TestP1bNettoyageTemporaire(t *testing.T) {
	e := monter(t, nil)
	h := ouvrirHub(t, configHub(e))
	tmp := filepath.Join(e.dir, "hub", "registre.json.tmp")
	if err := os.WriteFile(tmp, []byte("residu"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, rej := h.Appeler(e.conf, "exec-test", requeteNom()); rej != nil {
		t.Fatal(rej)
	}
	if _, err := os.Stat(tmp); !os.IsNotExist(err) {
		t.Fatalf("residu non purge: %v", err)
	}
}
