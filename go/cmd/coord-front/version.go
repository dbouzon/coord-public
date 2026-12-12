// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-VERSION-01 (pilote 30/11) : version en service. GET
// /api/version sert le numéro et la date de la release lue dans le
// release-actuelle.txt du déploiement (écrit par coord-deploy à
// chaque bascule). Aucun secret : sha court + date uniquement.
// Fichier configurable par COORD_RELEASE_FICHIER ; réponse vide
// (fail-closed silencieux) si le fichier est absent.
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var (
	regexpVersionRelease = regexp.MustCompile(`(?m)^Release\s+:\s+(\S+)`)
	regexpVersionDate    = regexp.MustCompile(`(\d{4}-\d{2}-\d{2})`)
)

// lireVersion : extrait version ("V" + sha court) et date (ISO) du
// release-actuelle.txt. Chaînes vides si indisponible.
func lireVersion(fichier string) (version string, date string) {
	data, err := os.ReadFile(fichier)
	if err != nil {
		return "", ""
	}
	texte := string(data)
	if m := regexpVersionRelease.FindStringSubmatch(texte); len(m) > 1 {
		sha := m[1]
		if len(sha) > 8 {
			sha = sha[:8]
		}
		version = "V" + sha
	}
	if m := regexpVersionDate.FindStringSubmatch(texte); len(m) > 1 {
		date = m[1]
	}
	return version, date
}

func (g *gateway) servirVersion(w http.ResponseWriter, r *http.Request) {
	fichier := os.Getenv("COORD_RELEASE_FICHIER")
	if strings.TrimSpace(fichier) == "" {
		fichier = "/srv/coord/private/release-actuelle.txt"
	}
	version, date := lireVersion(fichier)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(map[string]string{
		"version": version,
		"date":    date,
	})
}
