// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Directive pilote 01/12/2026 (tour 10) : lecture RÉELLE du PDF de
// discussion. Jusqu'ici l'URL était envoyée en texte aux IA, qui ne
// voyaient que le nom du fichier ; désormais COORD télécharge le PDF,
// en extrait le texte (pdftotext de poppler-utils) et transmet ce
// texte dans les prompts du débat. Fail-closed : en cas d'échec
// (téléchargement, format, taille), le débat continue sur l'URL
// seule et un message SYSTÈME l'annonce dans le fil.
package main

import (
	"bytes"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

const (
	pdfMaxOctets  = 20 << 20 // 20 Mo de PDF maximum téléchargé.
	pdfMaxRunes   = 100000   // caractères transmis aux IA (100 Ko, pilote 07/12).
	pdfDelaiTotal = 30 * time.Second
)

// tronquerTextePDF limite le texte extrait à pdfMaxRunes caractères,
// en signalant la troncature aux IA.
func tronquerTextePDF(texte string) string {
	r := []rune(strings.TrimSpace(texte))
	if len(r) <= pdfMaxRunes {
		return string(r)
	}
	return string(r[:pdfMaxRunes]) +
		"\n[…texte tronqué : " +
		"seuls les " + itoa(pdfMaxRunes) +
		" premiers caractères sont transmis…]"
}

// itoa minimaliste (évite d'importer strconv pour un seul usage).
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var chiffres []byte
	for n > 0 {
		chiffres = append([]byte{byte('0' + n%10)}, chiffres...)
		n /= 10
	}
	return string(chiffres)
}

// extraireTextePDF télécharge le PDF à l'adresse url (http/https
// uniquement, déjà validée à la création) et en extrait le texte.
// Renvoie ("", false) en cas d'échec — le parcours débat continue
// alors avec l'URL seule (fail-closed, jamais bloquant).
func extraireTextePDF(url string) (string, bool) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", false
	}
	// M-COORD-DEBAT-01 : User-Agent explicite (Wikimedia refuse les UA
	// génériques avec un 403).
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", "CoordBot/1.0 (+https://coord.anhydra.fr)")
	client := &http.Client{Timeout: pdfDelaiTotal}
	rep, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return "", false
	}
	donnees, err := io.ReadAll(io.LimitReader(rep.Body, pdfMaxOctets))
	if err != nil || len(donnees) == 0 {
		return "", false
	}
	// Extraction : pdftotext lit le PDF sur l'entrée standard et
	// écrit le texte sur la sortie standard (UTF-8).
	cmd := exec.Command("pdftotext", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(donnees)
	var sortie bytes.Buffer
	cmd.Stdout = &sortie
	if err := cmd.Run(); err != nil {
		return "", false
	}
	texte := tronquerTextePDF(sortie.String())
	if texte == "" {
		return "", false
	}
	return texte, true
}
