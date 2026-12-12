// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-MODE-LOCAL-VALID-01 : scan serveur du répertoire local.
// POST /api/modelocal/scan (multipart, public, page /modelocal) :
// 0 EUR, aucun appel moteur. Le serveur est seul juge de
// l'accessibilité des fichiers pour l'IA : extraction de texte
// md/txt/csv/json/pdf/docx (pdftotext + zip/XML réutilisés du mode
// Drive), verdict lu/non lu par fichier, contenus assemblés en
// DONNÉES et bornés. Le navigateur ne décide plus seul : un
// répertoire choisi est validé AVANT toute discussion ou étude.

package main

import (
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
)

const (
	// mlScanMaxTexte : texte extrait par fichier (borne).
	mlScanMaxTexte = 40 << 10
	// mlScanMaxContenus : borne des contenus assemblés renvoyés.
	mlScanMaxContenus = 100_000
)

// mlTexteExtrait : extraction serveur selon le type I5 (pdf via
// pdftotext, docx via zip/XML ; odt/images non développés en v1).
func mlTexteExtrait(typeF string, contenu []byte) string {
	if len(contenu) == 0 {
		return ""
	}
	var t string
	switch typeF {
	case "pdf":
		t = mlDriveTextePDF(contenu)
	case "office":
		t = mlDriveTexteDOCX(contenu)
	}
	if len(t) > mlScanMaxTexte {
		t = t[:mlScanMaxTexte]
	}
	return t
}

// servirModeLocalScan : plafonds identiques à /etude (20 Mo/fichier,
// 50 fichiers, 100 Mo total), liste blanche I5 par signature.
func (g *gateway) servirModeLocalScan(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, mlMaxTotalOctets+(64<<10))
	if err := r.ParseMultipartForm(mlMaxTotalOctets); err != nil {
		repondreErreur(w, http.StatusBadRequest, "ENTREE_INVALIDE",
			"multipart illisible ou corps trop grand (borne 100 Mo)")
		return
	}
	tetes := r.MultipartForm.File["fichiers"]
	if len(tetes) == 0 {
		repondreErreur(w, http.StatusBadRequest, "ENTREE_VIDE", "aucun fichier reçu")
		return
	}
	if len(tetes) > mlMaxFichiers {
		repondreErreur(w, http.StatusRequestEntityTooLarge, "PLAFOND_ENTREE",
			"trop de fichiers (borne 50)")
		return
	}
	var contenus strings.Builder
	totalOctets := 0
	lus := 0
	nonLus := map[string]bool{}
	fichiers := make([]map[string]any, 0, len(tetes))
	for _, tete := range tetes {
		src, err := tete.Open()
		if err != nil {
			repondreErreur(w, http.StatusBadRequest, "ENTREE_INVALIDE",
				"fichier illisible : "+filepath.Base(tete.Filename))
			return
		}
		contenu, err := io.ReadAll(io.LimitReader(src, mlMaxFichierOctets+1))
		src.Close()
		if err != nil {
			repondreErreur(w, http.StatusBadRequest, "ENTREE_INVALIDE",
				"lecture impossible : "+filepath.Base(tete.Filename))
			return
		}
		if len(contenu) > mlMaxFichierOctets {
			repondreErreur(w, http.StatusRequestEntityTooLarge, "PLAFOND_ENTREE",
				"fichier > 20 Mo : "+filepath.Base(tete.Filename))
			return
		}
		totalOctets += len(contenu)
		if totalOctets > mlMaxTotalOctets {
			repondreErreur(w, http.StatusRequestEntityTooLarge, "PLAFOND_ENTREE",
				"total des fichiers > 100 Mo")
			return
		}
		nom := filepath.Base(tete.Filename)
		typeF := mlExtensions[strings.ToLower(filepath.Ext(nom))]
		if typeF == "" {
			// M-COORD-MODE-LOCAL-VALID-03 : seule une extension hors
			// liste blanche fait echouer le scan (fail-closed).
			repondreErreur(w, http.StatusUnsupportedMediaType, "TYPE_REFUSE",
				"type non autorisé : "+nom)
			return
		}
		texte := ""
		raison := ""
		var motifOCR string
		if !mlTypeValide(nom, contenu) {
			// VALID-03 : un fichier deguise ne fait plus echouer tout
			// le scan : verdict par fichier, jamais de binaire a l IA.
			raison = mlDeguise(contenu)
			if raison == "" {
				raison = "binaire_deguise"
			}
		} else if typeF == "texte" {
			// M-COORD-MODE-LOCAL-VALID-02 : un binaire deguise en
			// fichier textuel n est jamais transmis brut a l IA.
			raison = mlDeguise(contenu)
			if raison == "" {
				if len(contenu) > mlScanMaxTexte {
					contenu = contenu[:mlScanMaxTexte]
				}
				texte = string(contenu)
			}
		} else {
			// M-COORD-MODE-LOCAL-OCR-01 : repli OCR sur un PDF muet.
			texte, motifOCR = mlTexteExtraitOCR(typeF, contenu)
			if motifOCR != "" {
				raison = motifOCR
			}
		}
		lu := strings.TrimSpace(texte) != ""
		if !lu {
			if raison == "" {
				if typeF == "pdf" {
					raison = "pdf_sans_texte"
				} else {
					raison = "extraction_vide"
				}
			}
			nonLus[strings.ToLower(strings.TrimPrefix(filepath.Ext(nom), "."))] = true
		} else {
			lus++
		}
		fichiers = append(fichiers, map[string]any{
			"nom": nom, "type": typeF, "octets": len(contenu), "lu": lu, "raison": raison,
		})
		if lu && contenus.Len() < mlScanMaxContenus {
			if contenus.Len() > 0 {
				contenus.WriteString("\n---\n")
			}
			contenus.WriteString("FICHIER " + nom + " :\n" + texte)
		}
	}
	c := contenus.String()
	if len(c) > mlScanMaxContenus {
		c = c[:mlScanMaxContenus]
	}
	extNonLues := make([]string, 0, len(nonLus))
	for e := range nonLus {
		extNonLues = append(extNonLues, e)
	}
	sort.Strings(extNonLues)
	repondreJSON(w, http.StatusOK, map[string]any{
		"nb":       len(tetes),
		"octets":   totalOctets,
		"contenus": c,
		"lus":      lus,
		"non_lus":  extNonLues,
		"fichiers": fichiers,
	})
}
