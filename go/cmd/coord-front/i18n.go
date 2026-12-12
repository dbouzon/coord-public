// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-I18N-01 (issue #60, plan v2 PLAN_ACCEPTE — critique Gemini
// via le rail llmbridge, 08/12/2026) : routes linguistiques serveur.
//
// 25 URL servies en rendu serveur : 5 pages marketing (/, /presentation,
// /engine, /tarifs, /apropos) x 5 langues (fr, en, de, es, zh). La version
// française vit aux URL NUES (canonical unique) : /fr et /fr/<page>
// redirigent en 301 vers l'URL nue (plan v2, correction 2 : aucune
// redirection Accept-Language, jamais).
//
// Invariants du plan v2 :
//   - canonical AUTO-RÉFÉRENT sur chaque URL servie (correction 1) ;
//   - hreflang en double cohérence ici : head HTML + en-tête HTTP Link,
//     le sitemap front/sitemap.xml portant les mêmes alternates
//     (correction 4, test TestCoherenceSitemapLangues) ;
//   - Cache-Control explicite, PAS de Vary: Accept-Language — chaque
//     langue a une URL propre (correction 3) ;
//   - URL sans slash final, 301 unique depuis la variante avec slash
//     (correction 5) ;
//   - x-default vers l'URL nue française ;
//   - traductions RÉUTILISÉES des tables front/js/langues/*.js (aucune
//     nouvelle traduction de contenu) ; repli français fail-fermé si
//     une table est illisible (lacune journalisée, jamais de page vide).
//
// Les seules chaînes nouvelles sont les libellés courts de la table
// /engine (libellesEngine ci-dessous), absents des tables i18n :
// documentées au rapport de mission.
//
// Moteur normatif coordengine : INCHANGÉ — routes purement additives
// du gateway (aucun impact missions, voûte monétaire, SEC-01).
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// baseSiteSEO : origine absolue des URL canoniques (cohérente avec
// le canonical servi par seo.go pour les pages françaises).
const baseSiteSEO = "https://coord.anhydra.fr"

// languesSEO : langues servies en rendu serveur (parité avec le
// sélecteur du front et TestLanguesParite).
var languesSEO = []string{"fr", "en", "de", "es", "zh"}

var languesSEOSet = map[string]bool{}

func init() {
	for _, l := range languesSEO {
		languesSEOSet[l] = true
	}
}

// pagesSEOLangue : pages marketing servies dans toutes les langues.
// La chaîne vide est l'accueil.
var pagesSEOLangue = map[string]bool{
	"":              true,
	"/presentation": true,
	"/engine":       true,
	"/tarifs":       true,
	"/apropos":      true,
}

// localesOG : valeur og:locale par langue.
var localesOG = map[string]string{
	"fr": "fr_FR", "en": "en_US", "de": "de_DE", "es": "es_ES", "zh": "zh_CN",
}

// nomsLanguesSEO : intitulé des liens de navigation linguistiques
// (chaque langue s'écrit dans sa propre graphie).
var nomsLanguesSEO = map[string]string{
	"fr": "Français", "en": "English", "de": "Deutsch", "es": "Español", "zh": "中文",
}

// libellesEngine : libellés courts de la table /engine dans les 5
// langues (seules chaînes NOUVELLES de la mission — le contenu
// marketing, lui, est réutilisé des tables front/js/langues/*.js).
var libellesEngine = map[string]struct {
	titre   string
	h1      string
	entetes [5]string
	metiers [3]string
	actif   string
	inactif string
}{
	"fr": {"Engine — supervision des connecteurs IA | COORD by COORD", "Supervision des connecteurs IA",
		[5]string{"Logo", "Connecteur", "Métier", "Spécialité", "État"},
		[3]string{"Raisonnement textuel", "Codage", "Généraliste"}, "actif", "inactif"},
	"en": {"Engine — AI connector supervision | COORD by COORD", "AI connector supervision",
		[5]string{"Logo", "Connector", "Role", "Specialty", "State"},
		[3]string{"Textual reasoning", "Coding", "Generalist"}, "active", "inactive"},
	"de": {"Engine — KI-Konnektoren im Blick | COORD by COORD", "KI-Konnektoren im Blick",
		[5]string{"Logo", "Konnektor", "Metier", "Spezialität", "Status"},
		[3]string{"Textverständnis", "Codierung", "Generalist"}, "aktiv", "inaktiv"},
	"es": {"Engine — supervisión de conectores de IA | COORD by COORD", "Supervisión de conectores de IA",
		[5]string{"Logo", "Conector", "Oficio", "Especialidad", "Estado"},
		[3]string{"Razonamiento textual", "Programación", "Generalista"}, "activo", "inactivo"},
	"zh": {"Engine — AI 连接商一览 | COORD by COORD", "AI 连接商一览",
		[5]string{"图标", "连接商", "职能", "专长", "状态"},
		[3]string{"文本推理", "编码", "通用"}, "启用", "停用"},
}

// ---------------------------------------------------------------
// Chargement des tables i18n (front/js/langues/*.js)
// ---------------------------------------------------------------

var (
	muLanguesSEO  sync.Mutex
	tablesLangues map[string]map[string]string
	dirLanguesSEO string
)

// chargerLanguesSEO : charge une fois les tables des 5 langues.
// Échec d'une table = table absente + journal ; la langue servie
// retombe sur le français (fail-fermé, jamais de page vide).
func chargerLanguesSEO(frontDir string) map[string]map[string]string {
	muLanguesSEO.Lock()
	defer muLanguesSEO.Unlock()
	if tablesLangues != nil && dirLanguesSEO == frontDir {
		return tablesLangues
	}
	t := map[string]map[string]string{}
	for _, l := range languesSEO {
		table, err := analyserTableLangue(filepath.Join(frontDir, "js", "langues", l+".js"))
		if err != nil {
			log.Printf("LANGUES_SEO_ILLISIBLE (%s): %v", l, err)
			continue
		}
		t[l] = table
	}
	tablesLangues = t
	dirLanguesSEO = frontDir
	return t
}

// rechargerLanguesSEO : purge le cache (tests unitaires).
func rechargerLanguesSEO() {
	muLanguesSEO.Lock()
	defer muLanguesSEO.Unlock()
	tablesLangues = nil
	dirLanguesSEO = ""
}

// analyserTableLangue : extrait l'objet JSON de
// CoordLangues["<l>"] = { ... }. Les commentaires // et /* */ sont
// retirés HORS chaînes (machine à états, échappements respectés),
// les virgules finales tolérées, puis décodage strict.
func analyserTableLangue(chemin string) (map[string]string, error) {
	raw, err := os.ReadFile(chemin)
	if err != nil {
		return nil, err
	}
	s := string(raw)
	marqueur := strings.LastIndex(s, "CoordLangues")
	debut := -1
	if marqueur >= 0 {
		if rel := strings.Index(s[marqueur:], "{"); rel >= 0 {
			debut = marqueur + rel
		}
	}
	if debut < 0 {
		debut = strings.Index(s, "{")
	}
	if debut < 0 {
		return nil, fmt.Errorf("objet JSON absent")
	}
	fin := strings.LastIndex(s, "}")
	if fin <= debut {
		return nil, fmt.Errorf("objet JSON non fermé")
	}
	obj := retirerCommentairesJS(s[debut : fin+1])
	obj = strings.ReplaceAll(obj, ",\n}", "\n}")
	obj = strings.ReplaceAll(obj, ",\n]", "\n]")
	obj = strings.ReplaceAll(obj, ",}", "}")
	obj = strings.ReplaceAll(obj, ",]", "]")
	var table map[string]string
	if err := json.Unmarshal([]byte(obj), &table); err != nil {
		return nil, err
	}
	if len(table) == 0 {
		return nil, fmt.Errorf("table vide")
	}
	return table, nil
}

// retirerCommentairesJS : supprime les commentaires // et /* */
// hors chaînes ; respecte les échappements à l'intérieur des chaînes.
func retirerCommentairesJS(s string) string {
	var b strings.Builder
	dansChaine := false
	echappe := false
	n := len(s)
	for i := 0; i < n; i++ {
		c := s[i]
		if dansChaine {
			b.WriteByte(c)
			if echappe {
				echappe = false
			} else if c == '\\' {
				echappe = true
			} else if c == '"' {
				dansChaine = false
			}
			continue
		}
		switch {
		case c == '"':
			dansChaine = true
			b.WriteByte(c)
		case c == '/' && i+1 < n && s[i+1] == '/':
			for i < n && s[i] != '\n' {
				i++
			}
			if i < n {
				b.WriteByte('\n')
			}
		case c == '/' && i+1 < n && s[i+1] == '*':
			i += 2
			for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
				i++
			}
			i++
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// ---------------------------------------------------------------
// Routage des routes linguistiques
// ---------------------------------------------------------------

// estCheminLangue : le chemin commence par une langue servie
// (/xx ou /xx/...). Vérification bon marché, appelée avant le
// routage SPA et le FileServer.
func estCheminLangue(chemin string) bool {
	if !strings.HasPrefix(chemin, "/") || len(chemin) < 3 {
		return false
	}
	reste := chemin[1:]
	if i := strings.IndexByte(reste, '/'); i >= 0 {
		return languesSEOSet[reste[:i]]
	}
	return languesSEOSet[reste]
}

// analyserCheminLangue : "/en" → ("en", ""), "/en/presentation" →
// ("en", "/presentation"). ok = false si la langue est inconnue ou
// si la page n'est pas une page marketing (404 explicite : aucune
// URL /xx/<route-SPA> n'est promise au référencement).
func analyserCheminLangue(chemin string) (langue, page string, ok bool) {
	reste := strings.TrimPrefix(chemin, "/")
	if i := strings.IndexByte(reste, '/'); i >= 0 {
		langue, page = reste[:i], reste[i:]
	} else {
		langue, page = reste, ""
	}
	if !languesSEOSet[langue] || !pagesSEOLangue[page] {
		return "", "", false
	}
	return langue, page, true
}

// servirPageLangue : point d'entrée des routes linguistiques.
// Normalisation 301 unique de l'URL avec slash final (plan v2
// correction 5), redirection /fr vers l'URL nue (correction 2 :
// canonical français unique), rendu serveur pour les autres langues.
func (g *gateway) servirPageLangue(w http.ResponseWriter, r *http.Request) {
	chemin := r.URL.Path
	if strings.HasSuffix(chemin, "/") && chemin != "/" {
		http.Redirect(w, r, strings.TrimSuffix(chemin, "/"), http.StatusMovedPermanently)
		return
	}
	langue, page, ok := analyserCheminLangue(chemin)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if langue == "fr" {
		cible := page
		if cible == "" {
			cible = "/"
		}
		http.Redirect(w, r, cible, http.StatusMovedPermanently)
		return
	}
	g.servirPageLangueRendue(w, langue, page)
}

// alternateSEO : couple hreflang/URL d'une page.
type alternateSEO struct {
	hreflang string
	href     string
}

// urlLanguePage : URL absolue d'une page dans une langue. fr → URL
// nue (/, /presentation...), autres → /xx ou /xx/<page>.
func urlLanguePage(langue, page string) string {
	if langue == "fr" {
		if page == "" {
			return baseSiteSEO + "/"
		}
		return baseSiteSEO + page
	}
	return baseSiteSEO + "/" + langue + page
}

// alternatesLangue : alternates d'une page, x-default en tête vers
// l'URL française, puis toutes les langues dans l'ordre languesSEO.
func alternatesLangue(page string) []alternateSEO {
	alt := make([]alternateSEO, 0, len(languesSEO)+1)
	alt = append(alt, alternateSEO{"x-default", urlLanguePage("fr", page)})
	for _, l := range languesSEO {
		alt = append(alt, alternateSEO{l, urlLanguePage(l, page)})
	}
	return alt
}

// servirPageLangueRendue : coquille index.html enrichie pour la
// langue — titre et description traduits, canonical AUTO-RÉFÉRENT
// de l'URL demandée, bloc hreflang dans le head, og:locale, et
// en-tête HTTP Link strictement équivalent (correction 4).
func (g *gateway) servirPageLangueRendue(w http.ResponseWriter, langue, page string) {
	index, err := g.chargementIndex()
	if err != nil {
		http.Error(w, "coquille front indisponible", http.StatusInternalServerError)
		return
	}
	p := g.pageLangueRendue(page, langue)
	// M-COORD-SEO-04 : lang reel de la page, pas le fr de la coquille.
	index = strings.Replace(index, `<html lang="fr">`, `<html lang="`+langue+`">`, 1)
	canonique := urlLanguePage(langue, page)

	var blocHead strings.Builder
	for _, a := range alternatesLangue(page) {
		blocHead.WriteString(`  <link rel="alternate" hreflang="` + a.hreflang + `" href="` + html.EscapeString(a.href) + `">
`)
	}
	blocHead.WriteString(`  <link rel="canonical" href="` + html.EscapeString(canonique) + `">
`)
	blocHead.WriteString(`  <meta property="og:type" content="website">
`)
	blocHead.WriteString(`  <meta property="og:site_name" content="COORD by COORD">
`)
	blocHead.WriteString(`  <meta property="og:title" content="` + html.EscapeString(p.titre) + `">
`)
	blocHead.WriteString(`  <meta property="og:description" content="` + html.EscapeString(p.description) + `">
`)
	blocHead.WriteString(`  <meta property="og:url" content="` + html.EscapeString(canonique) + `">
`)
	blocHead.WriteString(`  <meta property="og:image" content="` + baseSiteSEO + `/assets/og-image.jpg">
`)
	blocHead.WriteString(`  <meta property="og:image:width" content="1080">
`)
	blocHead.WriteString(`  <meta property="og:image:height" content="566">
`)
	blocHead.WriteString(`  <meta property="og:locale" content="` + localesOG[langue] + `">
`)
	blocHead.WriteString(`  <meta name="twitter:card" content="summary_large_image">
`)
	blocHead.WriteString(`  <meta name="twitter:image" content="` + baseSiteSEO + `/assets/og-image.jpg">
`)
	// M-COORD-SEO-04 : donnees structurees serveur.
	blocHead.WriteString(blocJsonLdSEO(canonique, p.titre, p.description, langue))

	index = remplacerMetaDescription(index, p.description)
	index = strings.Replace(index, "<title>COORD by COORD</title>",
		"<title>"+html.EscapeString(p.titre)+"</title>\n  "+blocHead.String()+"  ", 1)
	index = strings.Replace(index,
		`<p data-i18n="app.chargement">Chargement…</p>`,
		`<div class="contenu-statique">
`+p.contenu+`
  </div>`, 1)

	// En-tête HTTP Link : équivalent exact du head (correction 4).
	liens := make([]string, 0, len(languesSEO)+1)
	for _, a := range alternatesLangue(page) {
		liens = append(liens, `<`+a.href+`>; rel="alternate"; hreflang="`+a.hreflang+`"`)
	}
	w.Header().Set("Link", strings.Join(liens, ", "))

	// Cache-Control par type de page (correction 3) : la grille
	// /tarifs est rafraîchie toutes les heures côté serveur ; les
	// pages stables 24 h. Jamais de Vary: Accept-Language.
	if page == "/tarifs" {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "index, follow")
	w.Write([]byte(index))
}

// ---------------------------------------------------------------
// Contenu traduit des pages (tables front/js/langues/*.js)
// ---------------------------------------------------------------

// texteLangue : valeur d'une clé pour la langue, repli français
// fail-fermé si la table de la langue est absente ou la clé vide.
func (g *gateway) texteLangue(langue, cle string) string {
	tables := chargerLanguesSEO(g.frontDir)
	if langue != "fr" {
		if t := tables[langue]; t != nil {
			if v := t[cle]; v != "" {
				return v
			}
		}
	}
	if t := tables["fr"]; t != nil {
		return t[cle]
	}
	return ""
}

// pageLangueRendue : dispatch d'une page traduite par route.
func (g *gateway) pageLangueRendue(page, langue string) pageRendue {
	switch page {
	case "":
		return g.pageAccueilLangue(langue)
	case "/presentation":
		return g.pagePresentationLangue(langue)
	case "/apropos":
		return g.pageAproposLangue(langue)
	case "/engine":
		return g.pageEngineLangue(langue)
	case "/tarifs":
		return g.pageTarifsLangue(langue)
	}
	return pageRendue{titre: "COORD by COORD", description: "COORD by COORD"}
}

// blocLiensLangues : navigation linguistique en vrais liens HTML
// crawlables (plan v2 correction 2 : le sélecteur JavaScript du
// front reste inchangé, les pages serveur offrent des liens réels).
func blocLiensLangues(page string) string {
	var b strings.Builder
	b.WriteString(`<nav class="langues-seo" aria-label="Languages">
`)
	for _, l := range languesSEO {
		href := "/" + l + page
		if l == "fr" {
			href = page
			if href == "" {
				href = "/"
			}
		}
		b.WriteString(` <a href="` + href + `" hreflang="` + l + `">` + nomsLanguesSEO[l] + `</a>
`)
	}
	b.WriteString("</nav>")
	return b.String()
}

// pageAccueilLangue : accueil traduit (guide de connexion).
func (g *gateway) pageAccueilLangue(l string) pageRendue {
	intro := g.texteLangue(l, "connexion.guide.intro")
	var b strings.Builder
	b.WriteString("<h1>COORD by COORD</h1>\n")
	b.WriteString("<p>" + html.EscapeString(intro) + "</p>\n")
	b.WriteString("<h2>" + html.EscapeString(g.texteLangue(l, "connexion.guide.titre")) + "</h2>\n<ol>\n")
	for _, e := range []string{"connexion.guide.etape1", "connexion.guide.etape2", "connexion.guide.etape3"} {
		b.WriteString("<li>" + html.EscapeString(g.texteLangue(l, e)) + "</li>\n")
	}
	b.WriteString("</ol>\n")
	b.WriteString("<p>" + html.EscapeString(g.texteLangue(l, "connexion.guide.securite")) + "</p>\n")
	b.WriteString(blocLiensLangues(""))
	return pageRendue{titre: "COORD by COORD - " + g.texteLangue(l, "app.sousTitre"), description: intro, contenu: b.String()}
}

// pagePresentationLangue : page /presentation traduite.
func (g *gateway) pagePresentationLangue(l string) pageRendue {
	var b strings.Builder
	h1 := g.texteLangue(l, "presentation.h1")
	declinaison := g.texteLangue(l, "presentation.declinaison")
	b.WriteString("<h1>" + html.EscapeString(h1) + "</h1>\n")
	b.WriteString("<p><strong>" + html.EscapeString(declinaison) + "</strong></p>\n")
	for i := 1; i <= 4; i++ {
		titre := g.texteLangue(l, "presentation.bloc"+strconv.Itoa(i)+".titre")
		texte := g.texteLangue(l, "presentation.bloc"+strconv.Itoa(i)+".texte")
		b.WriteString("<h2>" + html.EscapeString(titre) + "</h2>\n<p>" + html.EscapeString(texte) + "</p>\n")
	}
	b.WriteString("<h2>" + html.EscapeString(g.texteLangue(l, "presentation.commentTitre")) + "</h2>\n")
	b.WriteString("<p>" + html.EscapeString(g.texteLangue(l, "presentation.cycleIntro")) + "</p>\n<ul>\n")
	for i := 1; i <= 4; i++ {
		b.WriteString("<li>" + html.EscapeString(g.texteLangue(l, "presentation.cycle"+strconv.Itoa(i))) + "</li>\n")
	}
	b.WriteString("</ul>\n")
	b.WriteString("<p><em>" + html.EscapeString(g.texteLangue(l, "presentation.formule")) + "</em></p>\n")
	b.WriteString("<p>" + html.EscapeString(g.texteLangue(l, "presentation.cta")) +
		" <small>" + html.EscapeString(g.texteLangue(l, "presentation.ctaAide")) + "</small></p>\n")
	b.WriteString(blocLiensLangues("/presentation"))
	return pageRendue{titre: h1 + " — COORD by COORD", description: declinaison, contenu: b.String()}
}

// pageAproposLangue : page /apropos traduite.
func (g *gateway) pageAproposLangue(l string) pageRendue {
	var b strings.Builder
	titre := g.texteLangue(l, "apropos.titre")
	histoire := g.texteLangue(l, "apropos.histoireTexte")
	b.WriteString("<h1>" + html.EscapeString(titre) + "</h1>\n")
	b.WriteString("<h2>" + html.EscapeString(g.texteLangue(l, "apropos.histoireTitre")) + "</h2>\n<p>" + html.EscapeString(histoire) + "</p>\n")
	b.WriteString("<h2>" + html.EscapeString(g.texteLangue(l, "apropos.tracabiliteTitre")) + "</h2>\n<p>" + html.EscapeString(g.texteLangue(l, "apropos.tracabiliteTexte")) + "</p>\n")
	b.WriteString("<h2>" + html.EscapeString(g.texteLangue(l, "apropos.creditsTitre")) + "</h2>\n<ul>\n")
	for _, c := range []string{"apropos.creditPilote", "apropos.creditBinome", "apropos.creditLicence"} {
		b.WriteString("<li>" + html.EscapeString(g.texteLangue(l, c)) + "</li>\n")
	}
	b.WriteString("</ul>\n")
	b.WriteString(blocLiensLangues("/apropos"))
	return pageRendue{titre: titre + " — COORD by COORD", description: histoire, contenu: b.String()}
}

// pageEngineLangue : table /engine traduite (même construction que
// pageEngine — boucle catalogue, repli FR des spécialités manquantes,
// badges d'état, logos). Le calcul est dupliqué volontairement :
// dette documentée au rapport (refactor à un extracteur commun).
func (g *gateway) pageEngineLangue(l string) pageRendue {
	lib, ok := libellesEngine[l]
	if !ok {
		lib = libellesEngine["fr"]
	}
	catalogue := g.regimeCatalogue()
	fournisseurs := g.regimeMoteurs().fournisseurs()
	var b strings.Builder
	b.WriteString("<h1>" + html.EscapeString(lib.h1) + "</h1>\n")
	b.WriteString(`<table class="tarifs"><thead><tr><th>` + lib.entetes[0] + `</th><th>` + lib.entetes[1] +
		`</th><th>` + lib.entetes[2] + `</th><th>` + lib.entetes[3] + `</th><th>` + lib.entetes[4] +
		`</th></tr></thead><tbody>
`)
	nR, nC, nG := 0, 0, 0
	for _, c := range catalogue.Connecteurs {
		f := fournisseurs[c.Cle]
		actif := f.Activer && strings.TrimSpace(f.CleAPI) != "" && strings.TrimSpace(f.CleAPI) != cleMoteurNonRenseignee
		metier := 2
		switch c.Type {
		case "raisonnement":
			metier = 0
			nR++
		case "codage":
			metier = 1
			nC++
		default:
			nG++
		}
		specialite := c.Specialites[l]
		if specialite == "" {
			specialite = c.Specialites["fr"]
		}
		b.WriteString(`<tr><td class="agent-logo"><img src="` + html.EscapeString(logoFiche(c)) +
			`" alt="" class="agent-logo-img" height="18" width="18" onerror="this.style.display='none'"></td><td>` +
			html.EscapeString(c.Nom) + `</td><td>` + html.EscapeString(lib.metiers[metier]) +
			`</td><td>` + html.EscapeString(specialite) + `</td><td><span class="agent-etat `)
		if actif {
			b.WriteString(`etat-actif">` + lib.actif)
		} else {
			b.WriteString(`etat-inactif">` + lib.inactif)
		}
		b.WriteString(`</span></td></tr>
`)
	}
	b.WriteString(`</tbody></table>
`)
	b.WriteString("<p>" + strconv.Itoa(len(catalogue.Connecteurs)) + " · " + strconv.Itoa(nR) + " " +
		html.EscapeString(lib.metiers[0]) + " · " + strconv.Itoa(nC) + " " + html.EscapeString(lib.metiers[1]) +
		" · " + strconv.Itoa(nG) + " " + html.EscapeString(lib.metiers[2]) + "</p>\n")
	b.WriteString(blocLiensLangues("/engine"))
	return pageRendue{titre: lib.titre, description: lib.h1 + " — COORD by COORD", contenu: b.String()}
}

// ligneTarifSEO : ligne de la grille (même forme que la page /tarifs,
// calcul identique à pageTarifs — voir pageTarifsLangue).
type ligneTarifSEO struct {
	cle    string
	entree *float64
	sortie *float64
	actif  bool
}

// pageTarifsLangue : page /tarifs traduite. Le calcul des lignes est
// IDENTIQUE à pageTarifs (tarifs.go) mais DUPLIQUÉ ici : dette
// technique documentée au rapport (extraction commune prévue).
// Pied = indicatif + date de mise à jour RFC 3339 (clé tarifs.maj).
func (g *gateway) pageTarifsLangue(l string) pageRendue {
	compte := tarifsAvecRepliIntegre(g.regimeTarifs())
	g.muTarifs.Lock()
	grille := g.grilleMarche
	maj := g.majMarche
	g.muTarifs.Unlock()
	perime := false
	if !maj.IsZero() && time.Since(maj) > tarifsPeremptionMarche {
		perime = true
	}

	lignes := []ligneTarifSEO{}
	moteurs := g.regimeMoteurs().fournisseurs()
	for cle, c := range compte {
		ligne := ligneTarifSEO{cle: cle}
		if fm, ok := moteurs[cle]; ok {
			ligne.actif = fm.Activer &&
				strings.TrimSpace(fm.CleAPI) != "" &&
				strings.TrimSpace(fm.CleAPI) != cleMoteurNonRenseignee
		}
		fournisseur := c.FournisseurMarche
		if fournisseur == "" {
			fournisseur = cle
		}
		if !perime && len(grille) > 0 {
			if modeles, ok := grille[fournisseur]; ok {
				if pr, ok := modeles[c.Modele]; ok {
					in, out := pr[0], pr[1]
					ligne.entree = &in
					ligne.sortie = &out
				}
			}
		}
		if c.Entree != nil {
			v := *c.Entree
			ligne.entree = &v
		}
		if c.Sortie != nil {
			v := *c.Sortie
			ligne.sortie = &v
		}
		lignes = append(lignes, ligne)
	}
	sort.SliceStable(lignes, func(i, j int) bool {
		li, lj := lignes[i], lignes[j]
		if (li.entree == nil) != (lj.entree == nil) {
			return li.entree != nil
		}
		if li.entree != nil && *li.entree != *lj.entree {
			return *li.entree < *lj.entree
		}
		if (li.sortie == nil) != (lj.sortie == nil) {
			return li.sortie != nil
		}
		if li.sortie != nil && *li.sortie != *lj.sortie {
			return *li.sortie < *lj.sortie
		}
		return li.cle < lj.cle
	})

	f := func(v *float64) string {
		if v == nil {
			return "&mdash;"
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	h1 := g.texteLangue(l, "tarifs.titre")
	sous := g.texteLangue(l, "tarifs.sous")
	var b strings.Builder
	b.WriteString("<h1>" + html.EscapeString(h1) + "</h1>\n<p>" + html.EscapeString(sous) + "</p>\n")
	b.WriteString(`<table class="tarifs"><thead><tr><th>Logo</th><th>` + html.EscapeString(g.texteLangue(l, "tarifs.ia")) +
		`</th><th>` + html.EscapeString(g.texteLangue(l, "tarifs.etat")) + `</th><th>` + html.EscapeString(g.texteLangue(l, "tarifs.entree")) +
		`</th><th>` + html.EscapeString(g.texteLangue(l, "tarifs.sortie")) + `</th></tr></thead><tbody>
`)
	for _, ligne := range lignes {
		b.WriteString(`<tr><td class="agent-logo"><img src="/assets/logo-` + html.EscapeString(ligne.cle) +
			`.svg" alt="" class="agent-logo-img" height="18" width="18" onerror="this.style.display='none'"></td><td>` +
			html.EscapeString(ligne.cle) + `</td>`)
		if ligne.actif {
			b.WriteString(`<td><span class="agent-etat etat-actif">` + html.EscapeString(g.texteLangue(l, "tarifs.actif")) + `</span></td>`)
		} else {
			b.WriteString(`<td><span class="agent-etat etat-inactif">` + html.EscapeString(g.texteLangue(l, "tarifs.inactif")) + `</span></td>`)
		}
		if ligne.entree == nil && ligne.sortie == nil {
			b.WriteString(`<td colspan="2">` + html.EscapeString(g.texteLangue(l, "tarifs.indisponible")) + `</td></tr>
`)
			continue
		}
		b.WriteString("<td>" + f(ligne.entree) + "</td><td>" + f(ligne.sortie) + `</td></tr>
`)
	}
	b.WriteString(`</tbody></table>
`)
	pied := g.texteLangue(l, "tarifs.indicatif")
	if !maj.IsZero() {
		pied += " " + strings.ReplaceAll(g.texteLangue(l, "tarifs.maj"), "{date}", maj.UTC().Format(time.RFC3339))
	}
	b.WriteString("<p>" + html.EscapeString(pied) + "</p>\n")
	b.WriteString(blocLiensLangues("/tarifs"))
	return pageRendue{titre: h1 + " — COORD by COORD", description: sous, contenu: b.String()}
}
