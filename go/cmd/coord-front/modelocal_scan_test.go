// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-MODE-LOCAL-VALID-01 : scan serveur SIMULE sur
// serveur factice loopback (0 EUR, aucun appel moteur). Le DOCX
// temoin est construit par zip (word/document.xml), le PDF releve
// de pdftotext et n'est pas re-teste ici.

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func docxTemoinScan(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fw, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fw.Write([]byte("<w:document><w:body><w:p>CONTENU DOCX TEMOIN</w:p></w:body></w:document>")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func postScan(t *testing.T, srv *httptest.Server, fichiers map[string][]byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for nom, contenu := range fichiers {
		fw, err := mw.CreateFormFile("fichiers", nom)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(contenu); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Post(srv.URL+"/api/modelocal/scan", mw.FormDataContentType(), &buf)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	corps, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	var sortie map[string]any
	if err := json.Unmarshal(corps, &sortie); err != nil {
		t.Fatalf("reponse non JSON : %s", corps)
	}
	return resp.StatusCode, sortie
}

func TestScanExtractionServeur(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postScan(t, srv, map[string][]byte{
		"note.md":  []byte("Point local du repertoire."),
		"doc.docx": docxTemoinScan(t),
		"img.jpg":  {0xFF, 0xD8, 0xFF, 0xE0, 1, 2},
	})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["lus"].(float64) != 2 {
		t.Fatalf("lus attendu 2, corps %+v", corps)
	}
	c := corps["contenus"].(string)
	if !strings.Contains(c, "Point local du repertoire.") || !strings.Contains(c, "CONTENU DOCX TEMOIN") {
		t.Fatalf("contenus incomplets : %s", c)
	}
	fichiers := corps["fichiers"].([]any)
	if len(fichiers) != 3 {
		t.Fatalf("3 fichiers attendus : %+v", fichiers)
	}
	vus := map[string]bool{}
	for _, f := range fichiers {
		m := f.(map[string]any)
		vus[m["nom"].(string)] = m["lu"].(bool)
	}
	if !vus["note.md"] || !vus["doc.docx"] || vus["img.jpg"] {
		t.Fatalf("verdict lu incoherent : %+v", vus)
	}
	mu.Lock()
	n := appels
	mu.Unlock()
	if n != 0 {
		t.Fatalf("scan ne doit jamais appeler le moteur : %d appel(s)", n)
	}
}

func TestScanTypeRefuse(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	statut, corps := postScan(t, srv, map[string][]byte{
		"malveillant.exe": []byte("MZoctets"),
	})
	if statut != http.StatusUnsupportedMediaType || corps["code"] != "TYPE_REFUSE" {
		t.Fatalf("TYPE_REFUSE attendu : statut %d, corps %+v", statut, corps)
	}
}

func TestScanPlafondFichiers(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	trop := map[string][]byte{}
	for i := 0; i < 51; i++ {
		trop["f"+strings.ToLower(hex.EncodeToString([]byte{byte(i)}))+".txt"] = []byte("x")
	}
	statut, corps := postScan(t, srv, trop)
	if statut != http.StatusRequestEntityTooLarge || corps["code"] != "PLAFOND_ENTREE" {
		t.Fatalf("PLAFOND_ENTREE attendu : statut %d, corps %+v", statut, corps)
	}
}

func TestAssemblePromptDeveloppeDOCX(t *testing.T) {
	b := docxTemoinScan(t)
	s := sha256.Sum256(b)
	fichiers := []mlFichier{
		{Nom: "doc.docx", Type: "office", Contenu: b, Empreinte: hex.EncodeToString(s[:])},
		{Nom: "image.jpg", Type: "jpg", Contenu: []byte{0xFF, 0xD8, 0x00, 0x01}, Empreinte: strings.Repeat("a", 64)},
	}
	p, err := mlAssemblePrompt(fichiers)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "CONTENU DOCX TEMOIN") {
		t.Fatalf("texte docx non developpe : %s", p)
	}
	if !strings.Contains(p, "[document binaire jpg") {
		t.Fatalf("image non decrite : %s", p)
	}
}

// M-COORD-MODE-LOCAL-VALID-02 : un binaire deguise en .txt n est
// jamais transmis brut ; le scan renvoie un motif par fichier non lu.
func TestScanDeguise(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	// OCR-01 : repli OCR deterministe (indisponible) dans cette recette.
	tesseractAvant, pdftoppmAvant := mlOcrTesseract, mlOcrPdftoppm
	mlOcrTesseract = filepath.Join(t.TempDir(), "tesseract-absent")
	t.Cleanup(func() { mlOcrTesseract, mlOcrPdftoppm = tesseractAvant, pdftoppmAvant })

	statut, corps := postScan(t, srv, map[string][]byte{
		"SPEC.docx.txt": append([]byte{'P', 'K', 3, 4}, bytes.Repeat([]byte{1}, 64)...),
		"note.txt":      []byte("Texte honnete et lisible."),
		"scan.pdf":      []byte("%PDF-1.4 sans couche texte"),
	})
	if statut != http.StatusOK {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["lus"].(float64) != 1 {
		t.Fatalf("lus attendu 1, corps %+v", corps)
	}
	raisons := map[string]string{}
	lus := map[string]bool{}
	for _, f := range corps["fichiers"].([]any) {
		m := f.(map[string]any)
		lus[m["nom"].(string)] = m["lu"].(bool)
		raisons[m["nom"].(string)] = m["raison"].(string)
	}
	if !lus["note.txt"] || lus["SPEC.docx.txt"] || lus["scan.pdf"] {
		t.Fatalf("verdicts incoherents : %+v", lus)
	}
	if raisons["SPEC.docx.txt"] != "docx_deguise" {
		t.Fatalf("motif docx_deguise attendu : %+v", raisons)
	}
	if raisons["scan.pdf"] != "ocr_indisponible" {
		t.Fatalf("motif ocr_indisponible attendu (repli OCR) : %+v", raisons)
	}
	if strings.Contains(corps["contenus"].(string), "PK") {
		t.Fatalf("binaire deguise transmis : %s", corps["contenus"])
	}
	mu.Lock()
	n := appels
	mu.Unlock()
	if n != 0 {
		t.Fatalf("scan ne doit jamais appeler le moteur : %d appel(s)", n)
	}
}

// M-COORD-MODE-LOCAL-VALID-03 : un DOCX binaire complet deguise en
// .txt (octets nuls => signature invalide) ne fait plus echouer le
// scan entier : verdict par fichier, motif explicite, 0 binaire
// transmis (plus de repli navigateur qui lit le binaire).
func TestScanDeguiseBinaireComplet(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)

	statut, corps := postScan(t, srv, map[string][]byte{
		"spec.docx.txt": docxTemoinScan(t),
		"note.md":       []byte("Note lisible."),
	})
	if statut != http.StatusOK {
		t.Fatalf("le scan ne doit plus echouer entier : statut %d, corps %+v", statut, corps)
	}
	if corps["lus"].(float64) != 1 {
		t.Fatalf("1 fichier lisible attendu : %+v", corps)
	}
	raisons := map[string]string{}
	for _, f := range corps["fichiers"].([]any) {
		m := f.(map[string]any)
		raisons[m["nom"].(string)] = m["raison"].(string)
	}
	if raisons["spec.docx.txt"] != "docx_deguise" {
		t.Fatalf("motif docx_deguise attendu : %+v", raisons)
	}
	c := corps["contenus"].(string)
	if strings.Contains(c, "PK") || strings.Contains(c, "CONTENU DOCX TEMOIN") {
		t.Fatalf("binaire deguise transmis : %s", c)
	}
	if !strings.Contains(c, "Note lisible.") {
		t.Fatalf("texte honnete absent : %s", c)
	}
	mu.Lock()
	n := appels
	mu.Unlock()
	if n != 0 {
		t.Fatalf("scan ne doit jamais appeler le moteur : %d appel(s)", n)
	}
}
