package main

/* M-COORD-DEBAT-03 (pilote 04/12/2026) : téléchargement du livrable
 * au format .docx — GET /api/projets/<id>/livrable.docx. Le livrable
 * texte (markdown léger : titres #, puces -, gras **) est converti en
 * document Word minimal (zip OOXML, archive/zip de la bibliothèque
 * standard, aucune dépendance). */

import (
	"archive/zip"
	"bytes"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

var ldMotifTitre = regexp.MustCompile("^(#{1,6})\\s+(.*)$")
var ldMotifPuce = regexp.MustCompile(`^[-*•]\s+(.*)$`)
var ldMotifGras = regexp.MustCompile(`\*\*([^*]+)\*\*`)

func ldEchapperXML(s string) string {
	s = strings.ReplaceAll(s, "&", "&amp;")
	s = strings.ReplaceAll(s, "<", "&lt;")
	s = strings.ReplaceAll(s, ">", "&gt;")
	s = strings.ReplaceAll(s, "\"", "&quot;")
	return s
}

func ldRun(texte string, gras bool) string {
	if texte == "" {
		return ""
	}
	pro := ""
	if gras {
		pro = "<w:rPr><w:b/></w:rPr>"
	}
	return "<w:r>" + pro + "<w:t xml:space=\"preserve\">" + ldEchapperXML(texte) + "</w:t></w:r>"
}

/* ldRunsGras : découpe le **gras** en runs Word. */
func ldRunsGras(texte string) string {
	var sb strings.Builder
	restant := texte
	for {
		loc := ldMotifGras.FindStringIndex(restant)
		if loc == nil {
			break
		}
		sb.WriteString(ldRun(restant[:loc[0]], false))
		sb.WriteString(ldRun(restant[loc[0]+2:loc[1]-2], true))
		restant = restant[loc[1]:]
	}
	sb.WriteString(ldRun(restant, false))
	return sb.String()
}

/* ldDocumentXML : markdown léger -> corps document.xml. */
func ldDocumentXML(texte string) string {
	var corps strings.Builder
	for _, ligne := range strings.Split(texte, "\n") {
		t := strings.TrimSpace(ligne)
		if t == "" {
			continue
		}
		if m := ldMotifTitre.FindStringSubmatch(t); m != nil {
			niv, _ := strconv.Atoi(m[1])
			if niv > 3 {
				niv = 3
			}
			corps.WriteString("<w:p><w:pPr><w:pStyle w:val=\"Heading" + strconv.Itoa(niv) + "\"/></w:pPr>" +
				ldRunsGras(m[2]) + "</w:p>")
			continue
		}
		if m := ldMotifPuce.FindStringSubmatch(t); m != nil {
			corps.WriteString("<w:p><w:pPr><w:ind w:left=\"720\"/></w:pPr>" +
				ldRun("• ", false) + ldRunsGras(m[1]) + "</w:p>")
			continue
		}
		corps.WriteString("<w:p>" + ldRunsGras(t) + "</w:p>")
	}
	return corps.String()
}

const ldCTXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
<Default Extension="xml" ContentType="application/xml"/>
<Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/>
<Override PartName="/word/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.styles+xml"/>
</Types>`

const ldRelsXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/>
</Relationships>`

const ldStylesXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:styles xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
<w:style w:type="paragraph" w:styleId="Title"><w:name w:val="Title"/>
<rPr><b/><sz w:val="40"/></rPr><w:pPr><spacing w:after="240"/></w:pPr></w:style>
<w:style w:type="paragraph" w:styleId="Heading1"><w:name w:val="heading 1"/>
<w:basedOn w:val="Normal"/><w:pPr><outlineLvl w:val="0"/><spacing w:before="280" w:after="140"/></w:pPr>
<rPr><b/><sz w:val="32"/></rPr></w:style>
<w:style w:type="paragraph" w:styleId="Heading2"><w:name w:val="heading 2"/>
<w:basedOn w:val="Normal"/><w:pPr><outlineLvl w:val="1"/><spacing w:before="240" w:after="120"/></w:pPr>
<rPr><b/><sz w:val="28"/></rPr></w:style>
<w:style w:type="paragraph" w:styleId="Heading3"><w:name w:val="heading 3"/>
<w:basedOn w:val="Normal"/><w:pPr><outlineLvl w:val="2"/><spacing w:before="200" w:after="100"/></w:pPr>
<rPr><b/><sz w:val="24"/></rPr></w:style>
</w:styles>`

/* servirLivrableDocx : GET /api/projets/<id>/livrable.docx. */
func (m *moteurDemo) servirLivrableDocx(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil || strings.TrimSpace(p.Chat.Livrable) == "" {
		repondreErreur(w, http.StatusNotFound, "LIVRABLE_ABSENT", "livrable non rédigé")
		return
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	entries := []struct {
		nom     string
		contenu string
	}{
		{"[Content_Types].xml", ldCTXML},
		{"_rels/.rels", ldRelsXML},
		{"word/styles.xml", ldStylesXML},
		{"word/document.xml", "<?xml version=\"1.0\" encoding=\"UTF-8\" standalone=\"yes\"?>" +
			"<w:document xmlns:w=\"http://schemas.openxmlformats.org/wordprocessingml/2006/main\"><w:body>" +
			"<w:p><w:pPr><w:pStyle w:val=\"Title\"/></w:pPr>" +
			ldRun("Livrable de la mission "+p.ID, false) + "</w:p>" +
			ldDocumentXML(p.Chat.Livrable) +
			"<w:sectPr><w:pgSz w:\"11906\" w:h=\"16838\"/></w:sectPr>" +
			"</w:body></w:document>"},
	}
	for _, e := range entries {
		f, err := zw.Create(e.nom)
		if err != nil {
			repondreErreur(w, http.StatusInternalServerError, "ERREUR_INTERNE", "génération du livrable impossible")
			return
		}
		_, _ = f.Write([]byte(e.contenu))
	}
	if err := zw.Close(); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "ERREUR_INTERNE", "génération du livrable impossible")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	w.Header().Set("Content-Disposition", "attachment; filename=\""+p.ID+"-livrable.docx\"")
	_, _ = w.Write(buf.Bytes())
}
