// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette M-COORD-MODE-LOCAL-OCR-01 : repli OCR SIMULE par scripts
// factices surcharges dans le PATH de recette (0 EUR, aucun appel
// moteur). Le PDF muet temoin n est pas un vrai PDF : pdftotext ne
// peut pas en extraire de texte, le repli OCR prend le relais.

package main

import (
	"os/exec"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func scriptOCR(t *testing.T, nom, corps string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, nom)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+corps), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func pdfMuetOCR() []byte {
	// En-tete PDF valide pour mlTypeValide, sans couche texte.
	return []byte("%PDF-1.4\n1 0 obj\n<</Type/Barcode>>\n%%EOF\n")
}

// TestScanOCRIndisponible : Tesseract absent => motif explicite,
// fichier non lu, aucun texte transmis.
func TestScanOCRIndisponible(t *testing.T) {
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	tesseractAvant, pdftoppmAvant := mlOcrTesseract, mlOcrPdftoppm
	mlOcrTesseract = filepath.Join(t.TempDir(), "tesseract-absent")
	mlOcrPdftoppm = scriptOCR(t, "faux-pdftoppm", "cat >/dev/null; printf PNG")
	t.Cleanup(func() { mlOcrTesseract, mlOcrPdftoppm = tesseractAvant, pdftoppmAvant })

	statut, corps := postScan(t, srv, map[string][]byte{
		"scan.pdf": pdfMuetOCR(),
		"note.md":  []byte("Note lisible."),
	})
	if statut != 200 {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	raisons := map[string]string{}
	for _, f := range corps["fichiers"].([]any) {
		m := f.(map[string]any)
		raisons[m["nom"].(string)] = m["raison"].(string)
	}
	if raisons["scan.pdf"] != "ocr_indisponible" {
		t.Fatalf("motif ocr_indisponible attendu : %+v", raisons)
	}
	if corps["lus"].(float64) != 1 || strings.Contains(corps["contenus"].(string), "PNG") {
		t.Fatalf("PDF muet non lu attendu : %+v", corps)
	}
}

// TestScanOCRSucces : le repli OCR extrait le texte, fichier lu.
func TestScanOCRSucces(t *testing.T) {
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract absent : OCR non rejouable ici")
	}
	var mu sync.Mutex
	appels := 0
	url := facticeEtude(t, &appels, &mu)
	cfg := configMoteursTest(compteConf{Nom: "alice", Demo: true, DossierDrive: t.TempDir()}, url.URL, 50)
	_, srv := gatewayTest(t, cfg)
	tesseractAvant, pdftoppmAvant := mlOcrTesseract, mlOcrPdftoppm
	mlOcrPdftoppm = scriptOCR(t, "faux-pdftoppm", "cat >/dev/null; printf PNGTEM")
	mlOcrTesseract = scriptOCR(t, "faux-tesseract", "cat >/dev/null; echo TEXTE-OCR-TEMOIN")
	t.Cleanup(func() { mlOcrTesseract, mlOcrPdftoppm = tesseractAvant, pdftoppmAvant })

	statut, corps := postScan(t, srv, map[string][]byte{
		"scan.pdf": pdfMuetOCR(),
	})
	if statut != 200 {
		t.Fatalf("statut %d, corps %+v", statut, corps)
	}
	if corps["lus"].(float64) != 1 {
		t.Fatalf("PDF scanne lu via OCR attendu : %+v", corps)
	}
	if !strings.Contains(corps["contenus"].(string), "TEXTE-OCR-TEMOIN") {
		t.Fatalf("texte OCR absent des contenus : %s", corps["contenus"])
	}
	mu.Lock()
	n := appels
	mu.Unlock()
	if n != 0 {
		t.Fatalf("l OCR ne doit jamais appeler le moteur : %d appel(s)", n)
	}
}

// TestPromptOCR : le prompt d etude integre le texte OCR (PDF muet).
func TestPromptOCR(t *testing.T) {
	if _, err := exec.LookPath("tesseract"); err != nil {
		t.Skip("tesseract absent : OCR non rejouable ici")
	}
	tesseractAvant, pdftoppmAvant := mlOcrTesseract, mlOcrPdftoppm
	mlOcrPdftoppm = scriptOCR(t, "faux-pdftoppm", "cat >/dev/null; printf PNGTEM")
	mlOcrTesseract = scriptOCR(t, "faux-tesseract", "cat >/dev/null; echo TEXTE-OCR-TEMOIN")
	t.Cleanup(func() { mlOcrTesseract, mlOcrPdftoppm = tesseractAvant, pdftoppmAvant })

	p, err := mlAssemblePrompt([]mlFichier{{
		Nom: "scan.pdf", Type: "pdf",
		Contenu: pdfMuetOCR(), Empreinte: "abcdef0123456789",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p, "TEXTE-OCR-TEMOIN") {
		t.Fatalf("texte OCR absent du prompt : %s", p)
	}
	if strings.Contains(p, "PNGTEM") {
		t.Fatalf("image binaire dans le prompt : %s", p)
	}
}
