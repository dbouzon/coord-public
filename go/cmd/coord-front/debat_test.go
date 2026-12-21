// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests du parcours « débat » (directive pilote du 01/12/2026) :
// débat complet sans moteurs (replis factices, déterministe, 0 €),
// garde-fous fail-closed (sans chat, hors définition, double débat),
// rapport en livrable, mission TRANSMIS puis clôture inchangée.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"runtime"
	"path/filepath"
	"strings"
	"testing"
)

func TestDebatParcoursComplet(t *testing.T) {
	g, srv := gatewayTest(t, configTest(compteConf{Nom: "alice", Demo: true}))
	_ = g
	alice := connecter(t, srv, "alice")

	// Mission de type chat avec sujet (intention) et binôme désigné.
	chatRequete(t, alice, "/api/projets", map[string]any{
		"id": "mission-debat", "intention": "Les IA doivent-elles avoir des droits ?",
		"type": "chat",
	})
	etat := chatRequete(t, alice, "/api/projets/mission-debat/chat/ouvrir", map[string]any{
		"directeur": "directeur-essai", "redacteur": "redacteur-essai",
	})
	if etat["etat"] != "EN_DEFINITION" {
		t.Fatalf("ouverture : état chat inattendu %v", etat)
	}

	// Débat : sans moteurs, le déroulé est déterministe — avis du
	// directeur (≤200 caractères), avis du rédacteur (≤200 mots),
	// arrêt au premier tour d'affinage (fail-open), rapport ≤1500 mots.
	rep := chatRequete(t, alice, "/api/projets/mission-debat/chat/debat", map[string]any{})
	chat, ok := rep["etat"].(map[string]any)
	if !ok {
		t.Fatalf("débat : réponse sans état %v", rep)
	}
	if chat["debat"] != "TERMINE" || chat["etat"] != "EN_EXECUTION" {
		t.Fatalf("débat : attendu TERMINE/EN_EXECUTION, reçu %v/%v", chat["debat"], chat["etat"])
	}
	livrable, _ := chat["livrable"].(string)
	if livrable == "" {
		t.Fatalf("débat : rapport absent du livrable")
	}
	msgs, _ := rep["messages"].([]any)
	if len(msgs) < 4 {
		t.Fatalf("débat : fil trop court (%d messages)", len(msgs))
	}
	fil := ""
	for _, mm := range msgs {
		if m, ok := mm.(map[string]any); ok {
			if a, _ := m["auteur"].(string); a == "DIRECTEUR" {
				if tx, _ := m["texte"].(string); strings.Contains(tx, "rapport") {
					fil = "ok"
				}
			}
		}
	}
	if fil == "" {
		t.Fatalf("débat : aucun message du directeur mentionnant le rapport")
	}

	// Mission passée TRANSMIS (comme la validation historique).
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-debat", nil); s != 200 || m["etat"] != "TRANSMIS" {
		t.Fatalf("mission : attendu 200 TRANSMIS, reçu %d %v", s, m)
	}

	// Double débat refusé (état EN_EXECUTION : ACTION_INTERDITE,
	// ou OPERATION_DEJA_FAITE si le flux était resté en définition).
	if s, m, _ := alice.req(t, "POST", "/api/projets/mission-debat/chat/debat",
		map[string]any{}); s != 409 {
		t.Fatalf("double débat : attendu 409, reçu %d %v", s, m)
	} else if code, _ := m["code"].(string); code != "ACTION_INTERDITE" && code != "OPERATION_DEJA_FAITE" {
		t.Fatalf("double débat : code inattendu %v", m["code"])
	}

	// Clôture inchangée depuis EN_EXECUTION.
	chatRequete(t, alice, "/api/projets/mission-debat/chat/fermer", map[string]any{"confirmation": true})
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-debat/chat/messages?curseur=0", nil); s != 200 {
		t.Fatalf("messages après clôture : %d", s)
	} else if c, _ := m["etat"].(map[string]any); c["etat"] != "CLOTUREE" {
		t.Fatalf("clôture : attendu CLOTUREE, reçu %v", c["etat"])
	}
}

func TestDebatGardeFous(t *testing.T) {
	_, srv := gatewayTest(t, configTest(compteConf{Nom: "bob", Demo: true}))
	bob := connecter(t, srv, "bob")

	// Sans flux chat ouvert : CHAT_ABSENT.
	chatRequete(t, bob, "/api/projets", map[string]any{
		"id": "mission-sans-chat", "type": "chat",
	})
	if s, m, _ := bob.req(t, "POST", "/api/projets/mission-sans-chat/chat/debat",
		map[string]any{}); s != 409 || m["code"] != "CHAT_ABSENT" {
		t.Fatalf("sans chat : attendu 409 CHAT_ABSENT, reçu %d %v", s, m)
	}
}

// TestDebatAvancement (directive pilote 01/12/2026, tour 4) : les
// retours des connecteurs sont lisibles EN DIRECT pendant le débat,
// via GET /chat/debat/avancement servi SANS le verrou moteur ;
// instantané publié à chaque retour, purgé à la fin, isolation par
// sous-client.
func TestDebatAvancement(t *testing.T) {
	g, srv := gatewayTest(t, configTest(compteConf{Nom: "alice", Demo: true}))
	_ = g
	alice := connecter(t, srv, "alice")
	chatRequete(t, alice, "/api/projets", map[string]any{
		"id": "mission-av", "intention": "Sujet de discussion entre les IA",
		"type": "chat",
	})
	chatRequete(t, alice, "/api/projets/mission-av/chat/ouvrir", map[string]any{
		"directeur": "directeur-essai", "redacteur": "redacteur-essai",
	})

	// Sans débat en cours : route servie, vide, en_cours faux.
	if s, m, _ := alice.req(t, "GET",
		"/api/projets/mission-av/chat/debat/avancement?curseur=0", nil); s != 200 {
		t.Fatalf("avancement sans débat : attendu 200, reçu %d %v", s, m)
	} else if m["en_cours"] != false {
		t.Fatalf("avancement sans débat : en_cours attendu false, reçu %v", m["en_cours"])
	}

	// Publication d'un instantané (comme chatDebat à chaque retour
	// de connecteur) : lisible en direct, curseur incrémental.
	mot := g.demos["alice"]
	mot.mu.Lock()
	p := mot.projets["mission-av"]
	mot.appendChat(p, chatRoleDirecteur, chatRoleRedacteur,
		"Retour du connecteur reçu (avis initial du directeur).", "RECU")
	mot.publierAvancement(p)
	mot.mu.Unlock()
	s, m, _ := alice.req(t, "GET",
		"/api/projets/mission-av/chat/debat/avancement?curseur=0", nil)
	if s != 200 || m["en_cours"] != true {
		t.Fatalf("avancement en direct : attendu 200 en_cours=true, reçu %d %v", s, m)
	}
	msgs, _ := m["messages"].([]any)
	trouve := false
	for _, mm := range msgs {
		if msg, ok := mm.(map[string]any); ok {
			if tx, _ := msg["texte"].(string); strings.Contains(tx, "Retour du connecteur") {
				trouve = true
			}
		}
	}
	if !trouve {
		t.Fatalf("avancement : retour du connecteur absent : %v", msgs)
	}
	if c, _ := m["curseur"].(float64); c <= 0 {
		t.Fatalf("avancement : curseur non avancé : %v", m["curseur"])
	}

	// Curseur : un second appel repart du dernier message, rien de neuf.
	s, m, _ = alice.req(t, "GET",
		"/api/projets/mission-av/chat/debat/avancement?curseur=9999", nil)
	if s != 200 {
		t.Fatalf("avancement curseur haut : attendu 200, reçu %d", s)
	}
	if msgs2, _ := m["messages"].([]any); len(msgs2) != 0 {
		t.Fatalf("avancement curseur haut : messages inattendus %v", msgs2)
	}

	// Purgé après le débat : plus d'instantané.
	mot.mu.Lock()
	mot.purgerAvancement(mot.projets["mission-av"])
	mot.mu.Unlock()
	if s, m, _ = alice.req(t, "GET",
		"/api/projets/mission-av/chat/debat/avancement?curseur=0", nil); s != 200 || m["en_cours"] != false {
		t.Fatalf("avancement purgé : attendu 200 en_cours=false, reçu %d %v", s, m)
	}
}

// serveurSourceFactice : page HTML servant de SUPPORT de discussion
// (mission document via URL, encore supportée) sur un serveur loopback.
func serveurSourceFactice(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		io.WriteString(w, "<html><body><p>Rapport de la commission. "+
			"La commission a audite 12 sites sur 3 ans "+
			"et conclut a la robustesse de la methode.</p></body></html>")
	}))
	t.Cleanup(srv.Close)
	return srv
}

// serveurIAFactice : endpoint chat-completions loopback qui scripte le
// débat convergent : prise de position (phase A), [ACCORD] du
// Challenger en D1, synthèse du Leader (phase D). Les réponses sont
// reconnues par le CONTENU du prompt, jamais par l'ordre d'arrivée :
// la phase A est parallèle et l'attribution du Lead est
// indéterministe (C8).
func serveurIAFactice(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var corps struct {
			Messages []messageMoteur `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&corps)
		demande := ""
		if n := len(corps.Messages); n > 0 {
			demande = corps.Messages[n-1].Contenu
		}
		texte := "réponse factice"
		switch {
		case strings.Contains(demande, "Prends position en max 3 affirmations"):
			texte = "1. Le rapport est solide : \"La commission a audite 12 sites sur 3 ans\".\n" +
				"2. La methode est reproductible."
		case strings.Contains(demande, "Tu es Challenger."):
			texte = "[ACCORD] Le rapport est solide et sa methode est robuste et reproductible."
		case strings.Contains(demande, "Synthétise. Commence par reprendre VERBATIM"):
			texte = "Position commune : le rapport est solide.\n" +
				"Accords : \"La commission a audite 12 sites sur 3 ans\".\n" +
				"Points non tranchés : la pérennité du financement.\n" +
				"Limites de la source : un seul document."
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"message":       map[string]any{"content": texte},
				"finish_reason": "stop",
			}},
			"usage": map[string]any{"prompt_tokens": 11, "completion_tokens": 7},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// pdfMinimalTest : PDF d'une page (xref exact) contenant texte, pour
// tester le dépôt et l'extraction locale par pdftotext.
func pdfMinimalTest(texte string) []byte {
	contenu := "BT /F1 12 Tf 20 100 Td (" + texte + ") Tj ET"
	objets := []string{
		"<</Type/Catalog/Pages 2 0 R>>",
		"<</Type/Pages/Kids[3 0 R]/Count 1>>",
		"<</Type/Page/Parent 2 0 R/MediaBox[0 0 300 200]" +
			"/Resources<</Font<</F1 4 0 R>>>>/Contents 5 0 R>>",
		"<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>",
		fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(contenu), contenu),
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := []int{}
	for i, o := range objets {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objets)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n",
		len(objets)+1, xref)
	return b.Bytes()
}

// deposerPDFTest : POST /api/projets/<id>/source en multipart (champ pdf).
func deposerPDFTest(t *testing.T, c *client, chemin string, donnees []byte) (int, map[string]any) {
	t.Helper()
	corps := &bytes.Buffer{}
	mw := multipart.NewWriter(corps)
	part, err := mw.CreateFormFile("pdf", "rapport.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(donnees); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest("POST", c.base+chemin, corps)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: cookieSession, Value: c.token})
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	raw, _ := io.ReadAll(rep.Body)
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return rep.StatusCode, m
}

// TestDocumentDebat (M-COORD-DEBAT-01) : mission DOCUMENT avec binôme
// désigné à la création et PDF DÉPOSÉ depuis la machine du pilote
// (décision 03/12/2026) — débat convergent scripté par un serveur
// chat-completions loopback : positions (phase A), [ACCORD] du
// Challenger en D1, synthèse du Leader en livrable, mission TRANSMIS.
// Garde-fous : PDF invalide refusé, sans binôme 409 BINOME_ABSENT,
// URL non http(s) refusée fail-closed à la création.
func TestDocumentDebat(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("extraction PDF non fiable sur Windows (pdftotext) : test non rejouable ici")
	}
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("pdftotext absent (poppler-utils) : test d'extraction PDF non rejouable ici")
	}
	src := serveurSourceFactice(t)
	ia := serveurIAFactice(t)
	cfg := configTest(compteConf{Nom: "alice", Demo: true})
	cfg.Moteurs = moteursConf{
		Mistral: fournisseurMoteurConf{Activer: true, CleAPI: "cle-test", URLAPI: ia.URL},
		Openai:  fournisseurMoteurConf{Activer: true, CleAPI: "cle-test", URLAPI: ia.URL},
	}
	g, srv := gatewayTest(t, cfg)
	_ = g
	alice := connecter(t, srv, "alice")

	// URL non http(s) : refusée fail-closed à la création.
	if s, m, _ := alice.req(t, "POST", "/api/projets", map[string]any{
		"id": "doc-invalide", "type": "document", "pdf_url": "ftp://x/y.pdf",
		"controleur": "mistral", "redacteur": "openai",
	}); s != 400 || m["code"] != "PDF_URL_INVALIDE" {
		t.Fatalf("pdf_url invalide : attendu 400 PDF_URL_INVALIDE, reçu %d %v", s, m)
	}

	// Mission document SANS binôme désigné à la création : le débat
	// convergent refuse (spec §3 : binôme de deux IA requis).
	chatRequete(t, alice, "/api/projets", map[string]any{
		"id": "doc-sans-binome", "type": "document",
		"intention": "Le rapport est-il solide ?",
		"pdf_url":   src.URL + "/rapport.html",
	})
	chatRequete(t, alice, "/api/projets/doc-sans-binome/chat/ouvrir", map[string]any{
		"directeur": "mistral", "redacteur": "openai",
	})
	if s, m, _ := alice.req(t, "POST", "/api/projets/doc-sans-binome/chat/debat",
		map[string]any{}); s != 409 || m["code"] != "BINOME_ABSENT" {
		t.Fatalf("sans binôme : attendu 409 BINOME_ABSENT, reçu %d %v", s, m)
	}

	// Mission document : thème (intention) et binôme de connecteurs
	// raisonnement désignés à la création.
	chatRequete(t, alice, "/api/projets", map[string]any{
		"id": "mission-doc", "type": "document",
		"intention":  "Le rapport de la commission est-il solide ?",
		"controleur": "mistral", "redacteur": "openai",
	})

	// Dépôt d'un fichier qui n'est pas un PDF : refusé fail-closed.
	if s, m := deposerPDFTest(t, alice, "/api/projets/mission-doc/source",
		[]byte("ceci n'est pas un pdf")); s != 400 || m["code"] != "PDF_INVALIDE" {
		t.Fatalf("faux PDF : attendu 400 PDF_INVALIDE, reçu %d %v", s, m)
	}

	// Dépôt du PDF source depuis la machine du pilote.
	if s, m := deposerPDFTest(t, alice, "/api/projets/mission-doc/source",
		pdfMinimalTest("La commission a audite 12 sites sur 3 ans "+
			"et conclut a la robustesse de la methode.")); s != 200 {
		t.Fatalf("dépôt PDF : attendu 200, reçu %d %v", s, m)
	}
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-doc", nil); s != 200 ||
		m["pdf_fichier"] != "mission-doc.pdf" || m["type"] != "document" {
		t.Fatalf("mission doc : source déposée absente, %d %v", s, m)
	}

	// Ouverture du flux chat : PAS de message d'accueil du directeur
	// pour une mission document (décision pilote 03/12/2026).
	chatRequete(t, alice, "/api/projets/mission-doc/chat/ouvrir", map[string]any{})

	// Débat convergent complet : positions, [ACCORD] du Challenger
	// en D1, synthèse du Leader en livrable.
	rep := chatRequete(t, alice, "/api/projets/mission-doc/chat/debat", map[string]any{})
	chat, ok := rep["etat"].(map[string]any)
	if !ok || chat["debat"] != "TERMINE" || chat["etat"] != "EN_EXECUTION" {
		t.Fatalf("débat doc : état inattendu %v", rep["etat"])
	}
	livrable, _ := chat["livrable"].(string)
	if !strings.Contains(livrable, "Position commune") {
		t.Fatalf("débat doc : synthèse absente du livrable : %q", livrable)
	}
	msgs, _ := rep["messages"].([]any)
	accord, support, accueil := false, false, false
	for _, mm := range msgs {
		if msg, ok := mm.(map[string]any); ok {
			tx, _ := msg["texte"].(string)
			if strings.Contains(tx, "[ACCORD]") {
				accord = true
			}
			if strings.Contains(tx, "Support de discussion lu") {
				support = true
			}
			if strings.Contains(tx, "je suis votre directeur") {
				accueil = true
			}
		}
	}
	if !accord || !support {
		t.Fatalf("débat doc : fil incomplet (accord=%v support=%v)", accord, support)
	}
	if accueil {
		t.Fatalf("débat doc : accueil du directeur présent dans une mission document")
	}
	if jd, _ := chat["journal_debat"].([]any); len(jd) < 4 {
		t.Fatalf("débat doc : journal trop court (%d entrées)", len(jd))
	}

	// Mission TRANSMIS comme le parcours chat.
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-doc", nil); s != 200 ||
		m["etat"] != "TRANSMIS" {
		t.Fatalf("mission doc : attendu 200 TRANSMIS, reçu %d %v", s, m)
	}

	// M-COORD-DEBAT-03 : le PDF depose est SUPPRIME a la fin du
	// debat (COORD ne conserve aucun document entrant), et le livrable
	// se telecharge en .docx (zip OOXML).
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-doc", nil); s != 200 ||
		m["pdf_fichier"] != nil && m["pdf_fichier"] != "" {
		t.Fatalf("mission doc : PDF source non supprime, %d %v", s, m["pdf_fichier"])
	}
	if _, err := os.Stat(filepath.Join(g.dossierPersist, dossierSourcesPDF, "mission-doc.pdf")); !os.IsNotExist(err) {
		t.Fatalf("mission doc : fichier PDF residuel sur disque")
	}
	code, _, corps := alice.req(t, "GET", "/api/projets/mission-doc/livrable.docx", nil)
	if code != 200 || !strings.HasPrefix(corps, "PK") {
		t.Fatalf("livrable.docx : attendu 200 zip OOXML, reçu %d %q", code, corps[:min(20, len(corps))])
	}
}
