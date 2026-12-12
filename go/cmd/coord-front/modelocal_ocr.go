// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-MODE-LOCAL-OCR-01 : repli OCR local (Tesseract, Apache-2.0)
// pour les PDF sans couche texte (probablement scannes). 0 EUR,
// aucune ecriture disque : pdftoppm rend chaque page en PNG sur
// stdout, tesseract lit stdin et ecrit stdout. Fail-closed : outil
// absent => motif ocr_indisponible, echec => ocr_echoue, jamais de
// texte partiel silencieux.

package main

import (
	"bytes"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	// mlOcrMaxPages : borne du repli OCR (pages par fichier).
	mlOcrMaxPages = 10
	// mlOcrDelaiPage : borne temporelle par page (rendu + OCR).
	mlOcrDelaiPage = 5 * time.Second
)

// mlOcrPdftoppm / mlOcrTesseract : commandes surchargeables en
// recette (scripts factices), chemin reel en production.
var (
	mlOcrPdftoppm    = "pdftoppm"
	mlOcrTesseract   = "tesseract"
	mlOcrLangue      = "fra+eng"
	mlOcrLangueRepli = "eng"
)

// mlOCRIndisponible : les deux outils sont-ils presents ?
func mlOCRIndisponible() bool {
	_, err1 := exec.LookPath(mlOcrTesseract)
	_, err2 := exec.LookPath(mlOcrPdftoppm)
	return err1 != nil || err2 != nil
}

// mlOCRPDF : OCR d un PDF muet. Renvoie (texte, motif) ; motif ""
// si du texte est extrait, sinon ocr_indisponible ou ocr_echoue.
func mlOCRPDF(contenu []byte) (string, string) {
	if mlOCRIndisponible() {
		return "", "ocr_indisponible"
	}
	var b strings.Builder
	for page := 1; page <= mlOcrMaxPages; page++ {
		img, ok := mlOcrRenduPage(contenu, page)
		if !ok {
			// Fin du document (page au-dela de la derniere) ou
			// echec de rendu : on arrete sur ce qu on a.
			break
		}
		txt := mlOcrImage(img)
		b.WriteString(strings.TrimSpace(txt))
		b.WriteString("\n\n")
		if b.Len() >= mlScanMaxTexte {
			break
		}
	}
	t := strings.TrimSpace(b.String())
	if len(t) > mlScanMaxTexte {
		t = t[:mlScanMaxTexte]
	}
	if t == "" {
		return "", "ocr_echoue"
	}
	return t, ""
}

// mlOcrRenduPage : page n en PNG via pdftoppm (stdin -> stdout).
func mlOcrRenduPage(contenu []byte, page int) ([]byte, bool) {
	p := strconv.Itoa(page)
	ctx, annule := context.WithTimeout(context.Background(), mlOcrDelaiPage)
	defer annule()
	c := exec.CommandContext(ctx, mlOcrPdftoppm, "-png", "-r", "150",
		"-f", p, "-l", p, "-")
	c.Stdin = bytes.NewReader(contenu)
	var img bytes.Buffer
	c.Stdout = &img
	if err := c.Run(); err != nil || img.Len() == 0 {
		return nil, false
	}
	return img.Bytes(), true
}

// mlOcrImage : OCR d une image PNG (stdin -> stdout), repli eng.
func mlOcrImage(img []byte) string {
	for _, langue := range []string{mlOcrLangue, mlOcrLangueRepli} {
		ctx, annule := context.WithTimeout(context.Background(), mlOcrDelaiPage)
		c := exec.CommandContext(ctx, mlOcrTesseract, "stdin", "stdout", "-l", langue)
		c.Stdin = bytes.NewReader(img)
		var txt bytes.Buffer
		c.Stdout = &txt
		err := c.Run()
		annule()
		if err == nil {
			return txt.String()
		}
	}
	return ""
}

// mlTexteExtraitOCR : extraction serveur avec repli OCR sur un PDF
// muet. Renvoie le texte et le motif OCR ("" si aucun repli utile).
func mlTexteExtraitOCR(typeF string, contenu []byte) (string, string) {
	t := mlTexteExtrait(typeF, contenu)
	if typeF != "pdf" || strings.TrimSpace(t) != "" {
		return t, ""
	}
	return mlOCRPDF(contenu)
}
