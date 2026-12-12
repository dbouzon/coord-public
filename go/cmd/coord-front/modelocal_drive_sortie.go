// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-MODE-LOCAL-DRIVE-02 : depôt des livrables dans le Drive du
// pilote. Le dossier de sortie (dossier_sortie de la section drive
// de gateway.json) est partagé au compte de service ; le livrable
// ANALYSE est converti en DOCX (zip/XML natif Go, sans écriture
// disque) et téléversé en UNE requête multipart. Moindre privilège :
// sans dossier de sortie, le jeton reste drive.readonly et rien
// n'est jamais déposé. Fail-closed : si le dépôt échoue, le livrable
// est TOUJOURS retourné en téléchargement (jamais perdu).

package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	mlDriveMimeDOCX      = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	mlDriveScopeEcriture = "https://www.googleapis.com/auth/drive"
	mlDocxMaxTexte       = 500_000
)

// mlDriveScopeRecalc : lecture seule sans dossier de sortie,
// lecture+écriture sinon (moindre privilège, I2).
func (g *gateway) mlDriveScopeRecalc() string {
	if g.cfg.Drive.DossierSortie != "" {
		return mlDriveScopeEcriture
	}
	return mlDriveScope
}

func mlEchappeXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	return s
}

// mlDocxDepuisTexte : DOCX minimal construit en mémoire, un paragraphe
// par ligne du livrable Markdown (I3 : aucune écriture disque).
func mlDocxDepuisTexte(texte string) []byte {
	if len(texte) > mlDocxMaxTexte {
		texte = texte[:mlDocxMaxTexte]
	}
	var doc strings.Builder
	doc.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, ligne := range strings.Split(texte, "\n") {
		doc.WriteString(`<w:p><w:r><w:t xml:space="preserve">`)
		doc.WriteString(mlEchappeXML(ligne))
		doc.WriteString(`</w:t></w:r></w:p>`)
	}
	doc.WriteString(`</w:body></w:document>`)
	entetes := [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		{"word/document.xml", doc.String()},
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entetes {
		w, err := zw.Create(e[0])
		if err != nil {
			continue
		}
		_, _ = w.Write([]byte(e[1]))
	}
	_ = zw.Close()
	return buf.Bytes()
}

// mlDriveDeposer : téléversement multipart (métadonnées + média) dans
// le dossier de sortie configuré, jeton déjà obtenu via mlDriveJeton.
func (g *gateway) mlDriveDeposer(jeton, nom string, contenu []byte) (string, *erreurMoteur) {
	dossier := g.cfg.Drive.DossierSortie
	if dossier == "" || jeton == "" {
		return "", &erreurMoteur{http.StatusServiceUnavailable, "DRIVE_INACTIF",
			"dossier de sortie non configuré"}
	}
	var corps bytes.Buffer
	frontiere := "coord-frontiere-mode-local"
	meta, errM := json.Marshal(map[string]any{"name": nom, "parents": []string{dossier}})
	if errM != nil {
		return "", &erreurMoteur{http.StatusInternalServerError, "DRIVE_REFUS",
			"métadonnées du dépôt illisibles"}
	}
	corps.WriteString("--" + frontiere + "\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n")
	corps.Write(meta)
	corps.WriteString("\r\n--" + frontiere + "\r\nContent-Type: " + mlDriveMimeDOCX + "\r\n\r\n")
	corps.Write(contenu)
	corps.WriteString("\r\n--" + frontiere + "--\r\n")
	req, err := http.NewRequest("POST",
		g.mlDriveBase()+"/upload/drive/v3/files?uploadType=multipart&fields=id,name",
		bytes.NewReader(corps.Bytes()))
	if err != nil {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"requête de dépôt impossible"}
	}
	req.Header.Set("Authorization", "Bearer "+jeton)
	req.Header.Set("Content-Type", "multipart/related; boundary="+frontiere)
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"Drive injoignable au dépôt"}
	}
	defer rep.Body.Close()
	lu, _ := io.ReadAll(io.LimitReader(rep.Body, 64<<10))
	if rep.StatusCode != http.StatusOK {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"dépôt refusé (statut " + strconv.Itoa(rep.StatusCode) + ")"}
	}
	var sortie struct {
		Id  string `json:"id"`
		Nom string `json:"name"`
	}
	if err := json.Unmarshal(lu, &sortie); err != nil || sortie.Id == "" {
		return "", &erreurMoteur{http.StatusBadGateway, "DRIVE_REFUS",
			"réponse de dépôt invalide"}
	}
	return sortie.Id, nil
}
