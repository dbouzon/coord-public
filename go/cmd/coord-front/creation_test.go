// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-CREATION-01 : création de mission typée avec binôme
// de connecteurs (spec v0.2, R6). Validation fail-closed dans le
// gateway AVANT l'aiguillage (démo et réel), isolation des missions
// par client (D4), cycle fille soumettre/reception avec verdict du
// contrôleur (D7). Serveurs factices loopback uniquement, 0 €.
package main

import (
	"coordengine/internal/clients"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// configCreation : compte alice en démo, quatre fournisseurs activés
// (mistral_codage et openai_codage de type codage, mistral et openai
// de type raisonnement), clés factices, sans grille de niveaux (les
// tests de validation ne font AUCUN appel réseau).
func configCreation() config {
	cfg := configTest(compteConf{Nom: "alice", Demo: true})
	cfg.Moteurs = moteursConf{
		MistralCodage: fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-mistral-codage"},
		OpenaiCodage:  fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-openai-codage"},
		Mistral:       fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-mistral"},
		Openai:        fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-openai"},
	}
	cfg.Console = consoleConf{Activer: true}
	return cfg
}

// poserPreuveValide : dépose dans tests-moteurs.json un test réussi à
// l'empreinte de configuration courante du fournisseur (actif strict,
// D1). Aucun appel réseau : l'entrée est consignée directement.
func poserPreuveValide(t *testing.T, g *gateway, nom, cle, url, modele string) {
	t.Helper()
	f := g.regimeMoteurs().fournisseurs()[nom]
	if cle != "" {
		f.CleAPI = cle
	}
	if url != "" {
		f.URLAPI = url
	}
	g.consignerTest(entreeTestMoteur{
		Instant: time.Now().UTC().Format(time.RFC3339), Fournisseur: nom,
		Type: "reel", Modele: modele, Resultat: "ok",
		Empreinte: empreinteConfig(nom, f.CleAPI, f.URLAPI, modele),
	})
}

// clientSub : session posée sur le compte alice pour un sub donné
// (isolation D4 : chaque sub ne voit que ses missions).
func clientSub(t *testing.T, g *gateway, srv *httptest.Server, compte, sub string) *client {
	t.Helper()
	// M-COORD-USERS-01 : les tests de missions réelles passent par un
	// rôle gestionnaire (la page Missions est fermée aux utilisateurs).
	// Fail-closed : la base est ouverte si absente, le client créé s'il
	// manque, le rôle fixé par cette voie admin de test uniquement.
	if g.baseClients == nil {
		b, err := clients.Ouvrir(filepath.Join(t.TempDir(), "clients-test.db"))
		if err != nil {
			t.Fatal(err)
		}
		g.baseClients = b
		t.Cleanup(func() { b.Fermer() })
	}
	if _, err := g.baseClients.ParSub(sub); err != nil {
		if err := g.baseClients.Creer(&clients.Client{Sub: sub, Compte: compte,
			Cree: time.Now().UTC().Format(time.RFC3339)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.baseClients.FixerRole(sub, clients.RoleGestionnaire); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	g.poserCookieSession(w, compte, sub)
	cookie := w.Result().Header.Get("Set-Cookie")
	valeur := strings.Split(strings.Split(cookie, "=")[1], ";")[0]
	return &client{base: srv.URL, token: valeur}
}

// corpsCreation : corps POST /api/projets de la mission typée.
func corpsCreation() map[string]any {
	return map[string]any{
		"id": "mission-crea", "intention": "Produire un module de calcul",
		"niveau": "avance", "type": "codage",
		"controleur": "mistral_codage", "redacteur": "openai_codage",
	}
}

// TestNomAutoAnalyse (pilote 04/12/2026) : une mission document
// sans id SE NOMME ELLE-MEME, 16 caracteres max, derivee du theme,
// unique par sous-client ; les autres types gardent l id obligatoire.
func TestNomAutoAnalyse(t *testing.T) {
	cfg := configCreation()
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "alice", "sub-nomauto")
	poserPreuveValide(t, g, "mistral", "", "", "")
	poserPreuveValide(t, g, "openai", "", "", "")

	doc := func() map[string]any {
		x := corpsCreation()
		x["type"] = "document"
		x["controleur"] = "mistral"
		x["redacteur"] = "openai"
		x["intention"] = "Le nucléaire est-il soutenable ?"
		delete(x, "id")
		return x
	}

	// Premiere mission : slug du theme, 16 caracteres max.
	statut, m, _ := c.req(t, "POST", "/api/projets", doc())
	if statut != 201 {
		t.Fatalf("nommage auto : attendu 201, reçu %d %v", statut, m)
	}
	id1, _ := m["id"].(string)
	if id1 != "le-nucleaire-est" {
		t.Fatalf("slug attendu le-nucleaire-est, reçu %q", id1)
	}

	// Deuxieme mission identique : suffixe de collision, 16 max.
	statut, m, _ = c.req(t, "POST", "/api/projets", doc())
	if statut != 201 {
		t.Fatalf("collision : attendu 201, reçu %d %v", statut, m)
	}
	id2, _ := m["id"].(string)
	if id2 == id1 || len(id2) > 16 || !strings.HasPrefix(id2, "le-nucleaire") {
		t.Fatalf("collision : id2=%q (id1=%q)", id2, id1)
	}

	// Type non document sans id : l identifiant reste obligatoire.
	chat := doc()
	chat["type"] = "chat"
	delete(chat, "pdf_url")
	statut, m, _ = c.req(t, "POST", "/api/projets", chat)
	if statut != 400 || m["code"] != "INTENTION_VIDE" {
		t.Fatalf("chat sans id : attendu 400 INTENTION_VIDE, reçu %d %v", statut, m)
	}
}

// TestCreationCodesValidation : chaque règle R6 répond son code et son
// statut, fail-closed, sans aucun appel réseau fournisseur.
func TestCreationCodesValidation(t *testing.T) {
	cfg := configCreation()
	cfg.Moteurs.Gemini = fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-gemini"} /* M-COORD-DEMO-12 */
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "alice", "sub-crea")

	// Préus : preuves valides pour les quatre fournisseurs.
	poserPreuveValide(t, g, "mistral_codage", "", "", "")
	poserPreuveValide(t, g, "openai_codage", "", "", "")
	poserPreuveValide(t, g, "mistral", "", "", "")
	poserPreuveValide(t, g, "openai", "", "", "")

	cas := []struct {
		nom    string
		corps  map[string]any
		statut int
		code   string
	}{
		{"type inconnu", func() map[string]any { x := corpsCreation(); x["type"] = "inconnu"; return x }(), 400, "TYPE_INVALIDE"},
		{"nom barre oblique", func() map[string]any { x := corpsCreation(); x["id"] = "nom/interdit"; return x }(), 400, "NOM_INVALIDE"},
		{"nom 101 caracteres", func() map[string]any { x := corpsCreation(); x["id"] = strings.Repeat("a", 101); return x }(), 400, "NOM_INVALIDE"},
		{"fournisseur inconnu", func() map[string]any { x := corpsCreation(); x["controleur"] = "fournisseur-x"; return x }(), 404, "FOURNISSEUR_INCONNU"},
		{"controleur hors type document", func() map[string]any { x := corpsCreation(); x["type"] = "document"; return x }(), 400, "FOURNISSEUR_HORS_TYPE"},
		{"redacteur hors type document", func() map[string]any {
			x := corpsCreation()
			x["type"] = "document"
			x["controleur"] = "mistral"
			return x
		}(), 400, "FOURNISSEUR_HORS_TYPE"},
		{"roles identiques", func() map[string]any { x := corpsCreation(); x["redacteur"] = "mistral_codage"; return x }(), 409, "ROLES_IDENTIQUES"},
		{"chat refuse connecteur codage", func() map[string]any { x := corpsCreation(); x["type"] = "chat"; return x }(), 400, "FOURNISSEUR_HORS_TYPE"},
	}
	for _, cas := range cas {
		t.Run(cas.nom, func(t *testing.T) {
			statut, m, _ := c.req(t, "POST", "/api/projets", cas.corps)
			if statut != cas.statut || m["code"] != cas.code {
				t.Fatalf("attendu %d %s, reçu %d %v", cas.statut, cas.code, statut, m["code"])
			}
		})
	}

	// Nom de 24 caractères exactement : accepté.
	x := corpsCreation()
	x["id"] = "a2345678901234567890123"
	statut, m, _ := c.req(t, "POST", "/api/projets", x)
	if statut != 201 {
		t.Fatalf("nom 24 caracteres : attendu 201, reçu %d %v", statut, m)
	}

	// Chat + connecteurs RAISONNEMENT : accepté (pilote 01/12/2026 :
	// le parcours débat utilise raisonnement et généraliste).
	chatRais := corpsCreation()
	chatRais["type"] = "chat"
	chatRais["controleur"] = "mistral"
	chatRais["redacteur"] = "openai"
	chatRais["id"] = "debat-ia-01"
	chatRais["intention"] = "Sujet de discussion entre les IA (96 caracteres)"
	statut, m, _ = c.req(t, "POST", "/api/projets", chatRais)
	if statut != 201 {
		t.Fatalf("chat raisonnement : attendu 201, reçu %d %v", statut, m)
	}

	// Nom de 25 caractères : refusé (limite R6, pilote tour 3).
	z25 := corpsCreation()
	z25["id"] = "a234567890123456789012345"
	statut, m, _ = c.req(t, "POST", "/api/projets", z25)
	if statut != 400 || m["code"] != "NOM_INVALIDE" {
		t.Fatalf("nom 25 caracteres : attendu 400 NOM_INVALIDE, reçu %d %v", statut, m)
	}

	// M-COORD-DEMO-06 (pilote 03/12/2026) : pour le type bar, le nom
	// est le « Nom du thème » : LIBRE, 16 caractères maximum. Accents,
	// espaces et ponctuation acceptés ; 17 caractères refusés.
	corpsBar := func() map[string]any {
		x := corpsCreation()
		x["type"] = "bar"
		x["theme"] = "Un thème libre pour le débat."
		x["participants"] = []string{"mistral", "openai", "anthropic"}
		x["plafond"] = 50
		delete(x, "controleur")
		delete(x, "redacteur")
		return x
	}
	barLibre := corpsBar()
	barLibre["id"] = "Énergie gratuite"
	statut, m, _ = c.req(t, "POST", "/api/projets", barLibre)
	if statut != 201 {
		t.Fatalf("bar nom libre accents/espaces : attendu 201, reçu %d %v", statut, m)
	}
	barTrop := corpsBar()
	barTrop["id"] = "abcdefghijklmnopq"
	statut, m, _ = c.req(t, "POST", "/api/projets", barTrop)
	if statut != 400 || m["code"] != "NOM_INVALIDE" {
		t.Fatalf("bar nom 17 caracteres : attendu 400 NOM_INVALIDE, reçu %d %v", statut, m)
	}
	barSlash := corpsBar()
	barSlash["id"] = "thème/interdit"
	statut, m, _ = c.req(t, "POST", "/api/projets", barSlash)
	if statut != 400 || m["code"] != "NOM_INVALIDE" {
		t.Fatalf("bar nom separateur chemin : attendu 400 NOM_INVALIDE, reçu %d %v", statut, m)
	}

	// M-COORD-DEMO-10 (pilote 03/12/2026) : pour le type document, le
	// nom est le « Nom de l'analyse » : LIBRE, 16 caractères maximum.
	corpsDoc := func() map[string]any {
		x := corpsCreation()
		x["type"] = "document"
		x["controleur"] = "mistral"
		x["redacteur"] = "openai"
		x["sujet"] = "Analyse du document fourni"
		x["pdf_url"] = "https://exemple.org/rapport.pdf"
		return x
	}
	docLibre := corpsDoc()
	docLibre["id"] = "Analyse énergie"
	statut, m, _ = c.req(t, "POST", "/api/projets", docLibre)
	if statut != 201 {
		t.Fatalf("document nom libre accents/espaces : attendu 201, reçu %d %v", statut, m)
	}
	docTrop := corpsDoc()
	docTrop["id"] = "abcdefghijklmnopq"
	statut, m, _ = c.req(t, "POST", "/api/projets", docTrop)
	if statut != 400 || m["code"] != "NOM_INVALIDE" {
		t.Fatalf("document nom 17 caracteres : attendu 400 NOM_INVALIDE, reçu %d %v", statut, m)
	}

	// M-COORD-DEMO-12 (pilote 03/12/2026) : les missions document
	// acceptent aussi les connecteurs GÉNÉRALISTES (même ensemble
	// que chat). Ici : binôme raisonnement + généraliste accepté.
	docGeneraliste := corpsCreation()
	docGeneraliste["type"] = "document"
	docGeneraliste["controleur"] = "gemini"
	docGeneraliste["redacteur"] = "mistral"
	docGeneraliste["id"] = "analyse-gen"
	statut, m, _ = c.req(t, "POST", "/api/projets", docGeneraliste)
	if statut != 201 {
		t.Fatalf("document generaliste : attendu 201, reçu %d %v", statut, m)
	}

	// Nom avec accents et espaces : refusé (alphanumérique R6).
	zacc := corpsCreation()
	zacc["id"] = "Récit de Roswell"
	statut, m, _ = c.req(t, "POST", "/api/projets", zacc)
	if statut != 400 || m["code"] != "NOM_INVALIDE" {
		t.Fatalf("nom accents : attendu 400 NOM_INVALIDE, reçu %d %v", statut, m)
	}

	// Nom d'un caractère : accepté.
	y := corpsCreation()
	y["id"] = "a"
	statut, _, _ = c.req(t, "POST", "/api/projets", y)
	if statut != 201 {
		t.Fatalf("nom 1 caractere : attendu 201, reçu %d", statut)
	}

	// M-COORD-CREATION-02 : le statut est INFORMATION, pas un critère
	// bloquant. gemini n'a PAS de clé (non actif) : la création reste
	// ACCEPTÉE ; un éventuel échec se produira proprement à l'appel
	// moteur (fail-closed, MOTEUR_DESACTIVE).
	z := corpsCreation()
	z["id"] = "mission-libre"
	z["controleur"] = "gemini"
	statut, m, _ = c.req(t, "POST", "/api/projets", z)
	if statut != 201 {
		t.Fatalf("connecteur non actif : attendu 201 (statut informatif), reçu %d %v", statut, m)
	}

	// Mission document avec binôme raisonnement : acceptée, champs
	// servis par l'historique (GET).
	d := corpsCreation()
	d["id"] = "mission-doc"
	d["type"] = "document"
	d["controleur"] = "mistral"
	d["redacteur"] = "openai"
	statut, m, _ = c.req(t, "POST", "/api/projets", d)
	if statut != 201 {
		t.Fatalf("mission document : attendu 201, reçu %d %v", statut, m)
	}
	if m["type"] != "document" || m["controleur_id"] != "mistral" || m["redacteur_id"] != "openai" {
		t.Fatalf("champs de création absents : %v", m)
	}
	if m["etat"] != etatDialogue {
		t.Fatalf("binôme désigné : dialogue attendu d'emblée, reçu %v", m["etat"])
	}
	statut, m, _ = c.req(t, "GET", "/api/projets/mission-doc", nil)
	if statut != 200 || m["type"] != "document" || m["controleur_id"] != "mistral" {
		t.Fatalf("GET mission : attendu 200 avec champs, reçu %d %v", statut, m)
	}
}

// TestCreationReelRevalidation : la validation fail-closed protège
// AUSSI le mode réel — un corps invalide est refusé AVANT toute
// requête vers l'instance du compte (le proxy n'est jamais touché).
func TestCreationReelRevalidation(t *testing.T) {
	appels := 0
	var mu sync.Mutex
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		appels++
		mu.Unlock()
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{}`))
	}))
	t.Cleanup(backend.Close)

	cfg := configTest(compteConf{Nom: "reel", URL: backend.URL, Token: "jeton-test"})
	cfg.Moteurs = configCreation().Moteurs
	cfg.Console = consoleConf{Activer: true}
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "reel", "sub-reel")
	poserPreuveValide(t, g, "mistral_codage", "", "", "")
	poserPreuveValide(t, g, "openai_codage", "", "", "")

	corps := corpsCreation()
	corps["redacteur"] = "mistral_codage" // rôles identiques : 409
	statut, m, _ := c.req(t, "POST", "/api/projets", corps)
	if statut != 409 || m["code"] != "ROLES_IDENTIQUES" {
		t.Fatalf("attendu 409 ROLES_IDENTIQUES, reçu %d %v", statut, m)
	}
	mu.Lock()
	recus := appels
	mu.Unlock()
	if recus != 0 {
		t.Fatalf("le proxy réel a été touché %d fois pour une création refusée", recus)
	}
}

// TestHistoriqueParCompte (D4) : chaque client ne voit que SES
// missions ; la mission d'un autre sub est inconnue (404), jamais
// exposée, y compris en liste et à l'ouverture.
func TestHistoriqueParCompte(t *testing.T) {
	cfg := configCreation()
	g, srv := gatewayTest(t, cfg)
	alpha := clientSub(t, g, srv, "alice", "sub-alpha")
	beta := clientSub(t, g, srv, "alice", "sub-beta")

	poserPreuveValide(t, g, "mistral_codage", "", "", "")
	poserPreuveValide(t, g, "openai_codage", "", "", "")

	// Alpha crée SA mission.
	statut, _, _ := alpha.req(t, "POST", "/api/projets", corpsCreation())
	if statut != 201 {
		t.Fatalf("création alpha : attendu 201, reçu %d", statut)
	}

	// Alpha voit et ouvre sa mission.
	statut, m, _ := alpha.req(t, "GET", "/api/projets", nil)
	if statut != 200 || fmt.Sprint(m["projets"]) != "[mission-crea]" {
		t.Fatalf("liste alpha : attendu [mission-crea], reçu %v", m["projets"])
	}
	statut, _, _ = alpha.req(t, "GET", "/api/projets/mission-crea", nil)
	if statut != 200 {
		t.Fatalf("ouverture alpha : attendu 200, reçu %d", statut)
	}

	// Bêta ne voit RIEN et la mission d'alpha est inconnue chez lui.
	statut, m, _ = beta.req(t, "GET", "/api/projets", nil)
	if statut != 200 || fmt.Sprint(m["projets"]) != "[]" {
		t.Fatalf("liste beta : attendu vide, reçu %v", m["projets"])
	}
	statut, m, _ = beta.req(t, "GET", "/api/projets/mission-crea", nil)
	if statut != 404 || m["code"] != "PROJET_INCONNU" {
		t.Fatalf("ouverture beta : attendu 404 PROJET_INCONNU, reçu %d %v", statut, m["code"])
	}

	// Reprise alpha inchangée après l'intrusion de bêta.
	statut, _, _ = alpha.req(t, "GET", "/api/projets/mission-crea", nil)
	if statut != 200 {
		t.Fatalf("reprise alpha : attendu 200, reçu %d", statut)
	}
}

// serveurFacticeReception : backend OpenAI-compatible qui COMPTE les
// réceptions et déroule le script de la mission : trois tours de
// dialogue, une critique suffisant, puis deux réceptions (A_CORRIGER
// puis ACCEPTE).
type serveurFacticeReception struct {
	mu         sync.Mutex
	receptions int
}

func (s *serveurFacticeReception) serveur(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("chemin factice inattendu : %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		s.mu.Lock()
		s.receptions++
		n := s.receptions
		s.mu.Unlock()
		texte := "Réponse factice du connecteur."
		switch n {
		case 4:
			texte = `{"suffisant": true, "remarques": []}`
		case 5:
			texte = `{"verdict": "A_CORRIGER", "remarques": ["preuves incomplètes"]}`
		case 6:
			texte = `{"verdict": "ACCEPTE", "remarques": []}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": texte}}},
			"usage":   map[string]any{"prompt_tokens": 9, "completion_tokens": 2},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// TestReceptionIndependente : parcours complet d'une mission typée —
// création 0 appel, trois tours, qualification, validation,
// publication, transmission, puis cycle fille : soumission, réception
// A_CORRIGER (contrôleur connecteur), idempotence, nouvelle révision,
// réception ACCEPTE. Le verdict vient du connecteur du CONTRÔLEUR.
func TestReceptionIndependente(t *testing.T) {
	factice := &serveurFacticeReception{}
	backend := factice.serveur(t)

	cfg := configTest(compteConf{Nom: "alice", Demo: true})
	cfg.Moteurs = moteursConf{
		MistralCodage: fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-mistral-codage", URLAPI: backend.URL},
		OpenaiCodage:  fournisseurMoteurConf{Activer: true, CleAPI: "cle-test-openai-codage", URLAPI: backend.URL},
		Niveaux: map[string]niveauMoteurConf{
			"avance": {
				Cadrage:   etapeMoteurConf{Moteur: "mistral_codage", Modele: "modele-factice"},
				Redaction: etapeMoteurConf{Moteur: "mistral_codage", Modele: "modele-factice"},
				Critique:  etapeMoteurConf{Moteur: "mistral_codage", Modele: "modele-factice"},
				Revision:  etapeMoteurConf{Moteur: "mistral_codage", Modele: "modele-factice"},
			},
		},
	}
	cfg.Console = consoleConf{Activer: true}
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "alice", "sub-reception")

	// Preuves à l'empreinte du régimg factice (URL de substitution).
	poserPreuveValide(t, g, "mistral_codage", "", backend.URL, "modele-factice")
	poserPreuveValide(t, g, "openai_codage", "", backend.URL, "")

	statut, m, _ := c.req(t, "POST", "/api/projets", corpsCreation())
	if statut != 201 {
		t.Fatalf("création : attendu 201, reçu %d %v", statut, m)
	}
	factice.mu.Lock()
	recus := factice.receptions
	factice.mu.Unlock()
	if recus != 0 {
		t.Fatalf("la création a déclenché %d appels fournisseur (0 attendu)", recus)
	}
	// Ouverture de la mission : toujours aucun appel fournisseur.
	statut, m, _ = c.req(t, "GET", "/api/projets/mission-crea", nil)
	if statut != 200 || m["etat"] != etatDialogue {
		t.Fatalf("ouverture : attendu 200 DIALOGUE, reçu %d %v", statut, m["etat"])
	}
	factice.mu.Lock()
	recus = factice.receptions
	factice.mu.Unlock()
	if recus != 0 {
		t.Fatalf("l'ouverture a déclenché %d appels fournisseur (0 attendu)", recus)
	}

	// Trois tours de dialogue : QUESTION, CLARIFICATION, PROPOSITION.
	for i := 0; i < 3; i++ {
		statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/tour",
			map[string]any{"entree": "précision du client"})
		if statut != 200 {
			t.Fatalf("tour %d : attendu 200, reçu %d %v", i+1, statut, m)
		}
	}
	if m["projet"] == nil || m["reponse"] == nil {
		t.Fatalf("tour 3 : réponse sans projet/reponse : %v", m)
	}
	projet := m["projet"].(map[string]any)
	if projet["etat"] != etatOrdrePropose {
		t.Fatalf("tour 3 : attendu ORDRE_PROPOSE, reçu %v", projet["etat"])
	}

	// Qualification : critique du contrôleur (4e réception).
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/qualifier", nil)
	if statut != 200 {
		t.Fatalf("qualification : attendu 200, reçu %d %v", statut, m)
	}
	factice.mu.Lock()
	if factice.receptions != 4 {
		factice.mu.Unlock()
		t.Fatalf("qualification : attendu 4 réceptions factices, reçu %d", factice.receptions)
	}
	factice.mu.Unlock()

	// Validation, publication, transmission.
	if statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/valider",
		map[string]any{"jeton_action": "pilote-demo"}); statut != 200 {
		t.Fatalf("validation : attendu 200, reçu %d %v", statut, m)
	}
	if statut, _, _ = c.req(t, "POST", "/api/projets/mission-crea/publier", nil); statut != 200 {
		t.Fatalf("publication : attendu 200, reçu %d", statut)
	}
	if statut, _, _ = c.req(t, "POST", "/api/projets/mission-crea/transmettre", nil); statut != 200 {
		t.Fatalf("transmission : attendu 200, reçu %d", statut)
	}

	// Mission fille : réceptionnaire = contrôleur, exécutant = rédacteur.
	statut, m, _ = c.req(t, "GET", "/api/projets/mission-crea/fille", nil)
	if statut != 200 || m["receptionnaire"] != "mistral_codage" || m["executant"] != "openai_codage" {
		t.Fatalf("mission fille : attendu controleur/rédacteur, reçu %d %v", statut, m)
	}
	if m["type"] != "codage" || m["revision_soumise"] != float64(0) {
		t.Fatalf("mission fille : champs cycle absents : %v", m)
	}

	// Soumission du livrable : révision 1, empreinte posée, verdict nil.
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/fille/soumettre",
		map[string]any{"livrable": "# Livrable\nContenu de la mission.", "preuves": "journal de tests"})
	if statut != 200 || m["revision_soumise"] != float64(1) || m["verdict"] != nil {
		t.Fatalf("soumission : attendu 200 révision 1 sans verdict, reçu %d %v", statut, m)
	}
	if s := fmt.Sprint(m["empreinte_preuves"]); len(s) != 64 {
		t.Fatalf("soumission : empreinte sha256 absente : %v", m["empreinte_preuves"])
	}

	// Première réception : A_CORRIGER par le connecteur du contrôleur.
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/fille/reception", nil)
	if statut != 200 {
		t.Fatalf("réception 1 : attendu 200, reçu %d %v", statut, m)
	}
	v := m["verdict"].(map[string]any)
	if v["verdict"] != "A_CORRIGER" || v["controleur"] != "mistral_codage" {
		t.Fatalf("réception 1 : attendu A_CORRIGER du contrôleur, reçu %v", v)
	}

	// Idempotence : même révision, même verdict, aucun nouvel appel.
	factice.mu.Lock()
	avant := factice.receptions
	factice.mu.Unlock()
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/fille/reception", nil)
	if statut != 200 || m["verdict"].(map[string]any)["verdict"] != "A_CORRIGER" {
		t.Fatalf("réception idempotente : verdict changé : %v", m["verdict"])
	}
	factice.mu.Lock()
	if factice.receptions != avant {
		factice.mu.Unlock()
		t.Fatalf("idempotence : nouvel appel fournisseur (%d → %d)", avant, factice.receptions)
	}
	factice.mu.Unlock()

	// Nouvelle soumission (révision 2) : le verdict est réinitialisé,
	// la réception est ACCEPTE (6e réception).
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/fille/soumettre",
		map[string]any{"livrable": "# Livrable v2\nVersion corrigée.", "preuves": "journal v2"})
	if statut != 200 || m["revision_soumise"] != float64(2) || m["verdict"] != nil {
		t.Fatalf("soumission 2 : attendu révision 2 sans verdict, reçu %d %v", statut, m)
	}
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-crea/fille/reception", nil)
	if statut != 200 {
		t.Fatalf("réception 2 : attendu 200, reçu %d %v", statut, m)
	}
	v = m["verdict"].(map[string]any)
	if v["verdict"] != "ACCEPTE" || v["revision"] != float64(2) {
		t.Fatalf("réception 2 : attendu ACCEPTE révision 2, reçu %v", v)
	}
	factice.mu.Lock()
	if factice.receptions != 6 {
		factice.mu.Unlock()
		t.Fatalf("parcours : attendu 6 réceptions factices au total, reçu %d", factice.receptions)
	}
	factice.mu.Unlock()
}

// TestCreationV11 : spec v1.1 §7.1-7.2 — type Chat accepté, champ
// Intention facultatif, nouveaux niveaux Essai/Analyse/Excellent
// (affichage canonique à la lecture, aucune migration de base).
func TestCreationV11(t *testing.T) {
	cfg := configCreation()
	g, srv := gatewayTest(t, cfg)
	c := clientSub(t, g, srv, "alice", "sub-v11")
	poserPreuveValide(t, g, "mistral_codage", "", "", "")
	poserPreuveValide(t, g, "openai_codage", "", "", "")
	poserPreuveValide(t, g, "mistral", "", "", "")
	poserPreuveValide(t, g, "openai", "", "", "")

	// Type chat SANS intention, niveau analyse : 201, dialogue ouvert
	// (connecteurs RAISONNEMENT, pilote 01/12/2026).
	corps := map[string]any{
		"id": "mission-chat", "niveau": "analyse", "type": "chat",
		"controleur": "mistral", "redacteur": "openai",
	}
	statut, m, _ := c.req(t, "POST", "/api/projets", corps)
	if statut != 201 {
		t.Fatalf("création chat : attendu 201, reçu %d %v", statut, m)
	}
	if m["etat"] != etatDialogue {
		t.Fatalf("création chat : dialogue attendu, reçu %v", m["etat"])
	}

	// GET : niveau servi en libellé informatif "analyse", type "chat".
	statut, m, _ = c.req(t, "GET", "/api/projets/mission-chat", nil)
	if statut != 200 || m["niveau"] != "analyse" || m["type"] != "chat" {
		t.Fatalf("GET mission chat : attendu niveau analyse / type chat, reçu %d %v", statut, m)
	}

	// Mission historique (niveau avance) : affichée "analyse" (canon).
	corps2 := map[string]any{
		"id": "mission-v10", "intention": "Ancienne mission", "niveau": "avance", "type": "codage",
		"controleur": "mistral_codage", "redacteur": "openai_codage",
	}
	statut, _, _ = c.req(t, "POST", "/api/projets", corps2)
	if statut != 201 {
		t.Fatalf("création historique : attendu 201, reçu %d", statut)
	}
	statut, m, _ = c.req(t, "GET", "/api/projets/mission-v10", nil)
	if statut != 200 || m["niveau"] != "analyse" {
		t.Fatalf("GET mission historique : attendu niveau analyse (canon), reçu %v", m["niveau"])
	}

	// Niveau inconnu : refusé fail-closed.
	corps3 := map[string]any{
		"id": "mission-niveau-ko", "niveau": "or", "type": "chat",
		"controleur": "mistral", "redacteur": "openai",
	}
	statut, m, _ = c.req(t, "POST", "/api/projets", corps3)
	if statut != 400 || m["code"] != "NIVEAU_INCONNU" {
		t.Fatalf("niveau inconnu : attendu 400 NIVEAU_INCONNU, reçu %d %v", statut, m["code"])
	}
}

// TestClotureCadrageV11 : spec v1.1 — le chat de cadrage est clôturé
// à la validation du pilote (qualification) ; la saisie y est
// refusée, la réouverture n'a lieu que sur demande motivée, jamais
// depuis un état engagé (VALIDE).
func TestClotureCadrageV11(t *testing.T) {
	// Même socle que le scénario démo (repli scripté, aucun appel
	// fournisseur) : le comportement de clôture est serveur.
	_, srv := gatewayTest(t, configTest(
		compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()},
	))
	c := connecter(t, srv, "alice")

	statut, m, _ := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "mission-cloture", "intention": "Cadrer la mission"})
	if statut != 201 {
		t.Fatalf("création : attendu 201, reçu %d %v", statut, m)
	}
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-cloture/dialogue",
		map[string]any{"directeur": "openai-dir", "executant": "openai-exec"})
	if statut != 200 {
		t.Fatalf("dialogue : attendu 200, reçu %d %v", statut, m)
	}
	for i := 0; i < 3; i++ {
		statut, _, _ = c.req(t, "POST", "/api/projets/mission-cloture/tour", map[string]any{"entree": "précision"})
		if statut != 200 {
			t.Fatalf("tour %d : attendu 200, reçu %d", i+1, statut)
		}
	}
	if statut, _, _ = c.req(t, "POST", "/api/projets/mission-cloture/qualifier", nil); statut != 200 {
		t.Fatalf("qualification : attendu 200, reçu %d", statut)
	}

	// Clôture : la saisie dans le chat de cadrage est refusée.
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-cloture/tour", map[string]any{"entree": "hors clôture"})
	if statut != 409 || m["code"] != "ACTION_INTERDITE" {
		t.Fatalf("tour après clôture : attendu 409 ACTION_INTERDITE, reçu %d %v", statut, m["code"])
	}

	// Réouverture : uniquement sur demande motivée du pilote.
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-cloture/retour-dialogue",
		map[string]any{"motif": "changement substantiel demandé"})
	if statut != 200 || m["etat"] != etatDialogue {
		t.Fatalf("retour dialogue : attendu 200 DIALOGUE, reçu %d %v", statut, m["etat"])
	}

	// Un état engagé (VALIDE) ne rouvre JAMAIS le cadrage.
	for i := 0; i < 3; i++ {
		c.req(t, "POST", "/api/projets/mission-cloture/tour", map[string]any{"entree": "précision"})
	}
	if statut, _, _ = c.req(t, "POST", "/api/projets/mission-cloture/qualifier", nil); statut != 200 {
		t.Fatalf("requalification : attendu 200, reçu %d", statut)
	}
	if statut, _, _ = c.req(t, "POST", "/api/projets/mission-cloture/valider",
		map[string]any{"jeton_action": "pilote-demo"}); statut != 200 {
		t.Fatalf("validation : attendu 200, reçu %d", statut)
	}
	statut, m, _ = c.req(t, "POST", "/api/projets/mission-cloture/retour-dialogue",
		map[string]any{"motif": "trop tard"})
	if statut != 409 || m["code"] != "ACTION_INTERDITE" {
		t.Fatalf("retour depuis VALIDE : attendu 409 ACTION_INTERDITE, reçu %d %v", statut, m["code"])
	}
}
