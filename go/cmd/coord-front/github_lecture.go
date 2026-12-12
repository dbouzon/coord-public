// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Lecture seule du repo GitHub du client via le jeton partagé (M-COORD-FGH-02,
// spec v0.2 figée, critique OpenAI PLAN_ACCEPTE) :
//
//   - GET /api/github/arbre?chemin=X : listing d'un dossier du repo
//     (GET /repos/{repo}/contents/{chemin} sur le token chiffré existant) ;
//     chemin vide = racine ; plafonds : chemin ≤ 500 caractères,
//     1000 entrées, réponse GitHub ≤ 4 Mo (ARBRE_TROP_VOLUMINEUX) ;
//   - GET /api/github/pr?numero=N : état d'une pull request
//     (OUVERTE | FERMEE | FUSIONNEE via state + merged_at).
//
// Fail-closed identique aux routes existantes : sans session 401, sans
// partage 412 GITHUB_NON_PARTAGE / TOKEN_EXPIRE, sans activation 503.
// Aucun secret en réponse ni en erreur ; aucune permission nouvelle ;
// aucune écriture. Stdlib uniquement.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	// Plafonds de la route arbre (spec v0.2 §3).
	longueurMaxCheminArbre = 500
	maxEntreesArbre        = 1000
	tailleMaxReponseArbre  = 4 << 20
	// Plafond numéro de PR : entier positif raisonnable.
	numeroPRMax = 1 << 20
)

// githubArbre : GET ?chemin=X → listing dossier du repo partagé.
// Le contenu lu est une DONNÉE : seuls nom, type et taille sont
// propagés au front, jamais le contenu des fichiers.
func (g *gateway) githubArbre(w http.ResponseWriter, r *http.Request) {
	u, ok := g.utilisateurSession(w, r)
	if !ok {
		return
	}
	token, ok := g.tokenPartageValide(w, u)
	if !ok {
		return
	}
	chemin := strings.TrimSpace(r.URL.Query().Get("chemin"))
	if len(chemin) > longueurMaxCheminArbre {
		repondreErreur(w, http.StatusBadRequest, "CHEMIN_INVALIDE",
			"chemin trop long")
		return
	}
	// Chemin : relatif, sans traversée (pas de "..", pas de "/" absolu).
	if strings.Contains(chemin, "..") || strings.HasPrefix(chemin, "/") ||
		strings.HasPrefix(chemin, "./") {
		repondreErreur(w, http.StatusBadRequest, "CHEMIN_INVALIDE",
			"chemin relatif requis (sans .. ni / initial)")
		return
	}
	cheminAPI := "/repos/" + u.GitHubPartRepo + "/contents"
	if chemin != "" {
		if strings.Contains(chemin, "?") || strings.Contains(chemin, "#") {
			repondreErreur(w, http.StatusBadRequest, "CHEMIN_INVALIDE",
				"caractère interdit dans le chemin")
			return
		}
		cheminAPI += "/" + chemin
	}
	rep, err := appelPartage(token, http.MethodGet, cheminAPI, nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	defer rep.Body.Close()
	switch {
	case rep.StatusCode == http.StatusNotFound:
		repondreErreur(w, http.StatusNotFound, "DOSSIER_ABSENT",
			"dossier introuvable dans le repo")
		return
	case rep.StatusCode != http.StatusOK:
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS",
			fmt.Sprintf("GitHub : statut %d", rep.StatusCode))
		return
	}
	// Un chemin de FICHIER renvoie un objet, pas un tableau : refus net.
	var brut json.RawMessage
	if err := json.NewDecoder(io.LimitReader(rep.Body, tailleMaxReponseArbre)).Decode(&brut); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "ARBRE_TROP_VOLUMINEUX",
			"réponse GitHub trop volumineuse ou illisible")
		return
	}
	trim := strings.TrimSpace(string(brut))
	if !strings.HasPrefix(trim, "[") {
		repondreErreur(w, http.StatusBadRequest, "CHEMIN_FICHIER",
			"le chemin désigne un fichier, pas un dossier")
		return
	}
	var entrees []struct {
		Nom    string `json:"name"`
		Type   string `json:"type"`
		Taille int64  `json:"size"`
		URL    string `json:"html_url"`
	}
	if err := json.Unmarshal(brut, &entrees); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	if len(entrees) > maxEntreesArbre {
		repondreErreur(w, http.StatusRequestEntityTooLarge, "ARBRE_TROP_VOLUMINEUX",
			fmt.Sprintf("%d entrées (plafond %d)", len(entrees), maxEntreesArbre))
		return
	}
	sortie := make([]map[string]any, 0, len(entrees))
	for _, e := range entrees {
		typeEntree := "fichier"
		if e.Type == "dir" {
			typeEntree = "dossier"
		}
		sortie = append(sortie, map[string]any{
			"nom":           e.Nom,
			"type":          typeEntree,
			"taille_octets": e.Taille,
			"url":           e.URL,
		})
	}
	repondreJSON(w, http.StatusOK, map[string]any{"entrees": sortie})
}

// githubPrEtat : GET ?numero=N (ou ?branche=coord/missions/x) → état
// d'une pull request du repo partagé.
func (g *gateway) githubPrEtat(w http.ResponseWriter, r *http.Request) {
	u, ok := g.utilisateurSession(w, r)
	if !ok {
		return
	}
	token, ok := g.tokenPartageValide(w, u)
	if !ok {
		return
	}
	numeroTxt := strings.TrimSpace(r.URL.Query().Get("numero"))
	branche := strings.TrimSpace(r.URL.Query().Get("branche"))
	if numeroTxt == "" && branche == "" {
		repondreErreur(w, http.StatusBadRequest, "NUMERO_INVALIDE",
			"numero ou branche requis")
		return
	}
	cheminAPI := ""
	if numeroTxt != "" {
		numero, err := strconv.Atoi(numeroTxt)
		if err != nil || numero <= 0 || numero > numeroPRMax {
			repondreErreur(w, http.StatusBadRequest, "NUMERO_INVALIDE",
				"numéro de pull request invalide")
			return
		}
		cheminAPI = fmt.Sprintf("/repos/%s/pulls/%d", u.GitHubPartRepo, numero)
	} else {
		// Recherche par tête de branche : liste ≤ 10, la plus récente suffit.
		if len(branche) > 200 || strings.ContainsAny(branche, "?#") ||
			strings.Contains(branche, "..") {
			repondreErreur(w, http.StatusBadRequest, "BRANCHE_INVALIDE",
				"branche invalide")
			return
		}
		cheminAPI = fmt.Sprintf("/repos/%s/pulls?head=%s:%s&state=all&per_page=1",
			u.GitHubPartRepo, u.GitHubPartLogin, branche)
	}
	rep, err := appelPartage(token, http.MethodGet, cheminAPI, nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	defer rep.Body.Close()
	switch {
	case rep.StatusCode == http.StatusNotFound:
		repondreErreur(w, http.StatusNotFound, "PR_ABSENTE",
			"pull request introuvable")
		return
	case rep.StatusCode != http.StatusOK:
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS",
			fmt.Sprintf("GitHub : statut %d", rep.StatusCode))
		return
	}
	var pr struct {
		Number   int    `json:"number"`
		State    string `json:"state"`
		MergedAt string `json:"merged_at"`
		HTMLURL  string `json:"html_url"`
	}
	if numeroTxt != "" {
		if err := json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&pr); err != nil {
			repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
			return
		}
	} else {
		// Réponse en liste : vide = aucune PR pour cette branche.
		var liste []struct {
			Number   int    `json:"number"`
			State    string `json:"state"`
			MergedAt string `json:"merged_at"`
			HTMLURL  string `json:"html_url"`
		}
		if err := json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&liste); err != nil {
			repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
			return
		}
		if len(liste) == 0 {
			repondreJSON(w, http.StatusOK, map[string]any{
				"numero": 0, "etat": "ABSENTE", "url": "",
			})
			return
		}
		pr.Number, pr.State, pr.MergedAt, pr.HTMLURL =
			liste[0].Number, liste[0].State, liste[0].MergedAt, liste[0].HTMLURL
	}
	etat := "OUVERTE"
	switch {
	case pr.MergedAt != "" && pr.MergedAt != "null":
		etat = "FUSIONNEE"
	case pr.State == "closed":
		etat = "FERMEE"
	}
	repondreJSON(w, http.StatusOK, map[string]any{
		"numero": pr.Number,
		"etat":   etat,
		"url":    pr.HTMLURL,
	})
}
