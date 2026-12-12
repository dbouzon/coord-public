package main

import (
	"encoding/json"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// -------------------------------------------------------------------
// M-COORD-SEO-01 puis M-COORD-SEO-02 : routage par History API et
// contenu rendu côté serveur. Le front est une SPA pilotée par
// window.location.pathname (fin du routage par hash « #/xxx »).
//
// M-COORD-SEO-02 (décision pilote) : le contenu rendu est servi à
// TOUT visiteur d'une route SPA — crawler déclaré, agent d'IA LLM
// (qui se présente souvent avec un User-Agent de navigateur) ou
// internaute. Aucune détection d'User-Agent : le HTML servi contient
// déjà le vrai contenu de la page, injecté dans la coquille
// index.html ; la SPA le remplace ensuite normalement au chargement
// (effacer() vide #contenu puis le routeur redessine). Les
// navigateurs ne perdent donc rien, et tout lecteur sans JavaScript
// (Googlebot, ChatGPT, Perplexity, lecteurs texte) lit la page.
// -------------------------------------------------------------------

// cheminsSPA : routes du routeur front (app.js). « / » est l'accueil.
var cheminsSPA = map[string]bool{
	"/":                 true,
	"/accueil":          true,
	"/presentation":     true,
	"/apropos":          true,
	"/engine":           true,
	"/creation":         true,
	"/console":          true,
	"/demo":             true,
	"/projet":           true,
	"/bar":              true,
	"/outils":           true,
	"/modelocal":        true,
	"/github":           true,
	"/tarifs":           true,
	"/mentions-legales": true,
}

// estRouteSPA : route connue de la SPA ou écran de mission
// (/mission/<id>, l'id étant libre).
func estRouteSPA(chemin string) bool {
	if cheminsSPA[chemin] {
		return true
	}
	return strings.HasPrefix(chemin, "/mission/")
}

// servirFront : aiguillage route SPA rendue / fichier statique.
func (g *gateway) servirFront(w http.ResponseWriter, r *http.Request) {
	chemin := r.URL.Path
	// M-COORD-I18N-01 : routes linguistiques (/xx, /xx/<page>) avant le routage SPA et le FileServer.
	if estCheminLangue(chemin) {
		g.servirPageLangue(w, r)
		return
	}
	if !estRouteSPA(chemin) {
		http.FileServer(http.Dir(g.frontDir)).ServeHTTP(w, r)
		return
	}
	// M-COORD-MISSION-INDEX-01 (pilote 04/12/2026) : une URL de
	// mission invisible pour le visiteur ne sert plus la coquille
	// générique, elle redirige vers l index du site.
	if strings.HasPrefix(chemin, "/mission/") {
		if !g.urlMissionVisible(r, strings.TrimPrefix(chemin, "/mission/")) {
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
	}
	g.servirPageRendue(w, chemin)
}

// urlMissionVisible : M-COORD-MISSION-INDEX-01 — vrai si le visiteur
// (cookie de session valide, compte connu) peut voir la mission :
// pour un compte démo, le moteur du compte la connaît (mémoire ou
// persistance) ; pour un compte réel, la mission vit dans l instance
// proxifiée, invisible au gateway : une session valide du compte
// reste servie (la SPA affiche son propre état). Tout le reste
// (session absente ou invalide, compte inconnu, mission inconnue,
// identifiant vide) est invisible.
func (g *gateway) urlMissionVisible(r *http.Request, id string) bool {
	if id == "" {
		return false
	}
	cookie, err := r.Cookie(cookieSession)
	if err != nil || cookie.Value == "" {
		return false
	}
	nom, _, _, ok := verifierSession(g.cfg.SecretSession, cookie.Value)
	if !ok {
		return false
	}
	for _, c := range g.cfg.Comptes {
		if c.Nom != nom {
			continue
		}
		if c.Demo {
			m := g.demos[nom]
			if m == nil {
				return false
			}
			m.mu.Lock()
			visible := m.idProjetExiste(id, g.subSession(r))
			m.mu.Unlock()
			return visible
		}
		return true
	}
	return false
}

// pageRendue : métadonnées + contenu d'une page rendue serveur.
type pageRendue struct {
	titre       string
	description string
	contenu     string // HTML de corps, DÉJÀ échappé si dynamique
}

// pageStatiqueRendue : contenu par route (français, langue de
// référence). /engine est rendu dynamiquement depuis la config (les
// connecteurs et leur état), voir pageEngine.
// routeSEO : une ligne de la table SEO embarquee dans
// front/assets/coord-seo.js (SOURCE UNIQUE des titres et
// descriptions, serveur ET client — M-COORD-SEO-03).
type routeSEO struct {
	Titre       string `json:"titre"`
	Description string `json:"description"`
}

const (
	titreSEOParDefaut       = "COORD by COORD"
	descriptionSEOParDefaut = "COORD by COORD : l'orchestration multi-agents sous gouvernance humaine."
)

// routesSEO : extraire la table JSON delimitee par DEBUT_SEO_JSON /
// FIN_SEO_JSON dans front/assets/coord-seo.js. Relue a chaque appel
// (deploiement a chaud, meme philosophie que chargementIndex).
// Fail-closed : fichier absent ou bloc illisible -> table vide, le
// rendu retombe sur la coquille generique ci-dessus.
func (g *gateway) routesSEO() map[string]routeSEO {
	raw, err := os.ReadFile(filepath.Join(g.frontDir, "assets", "coord-seo.js"))
	if err != nil {
		return nil
	}
	const marqueDebut = "/*DEBUT_SEO_JSON*/"
	const marqueFin = "/*FIN_SEO_JSON*/"
	i := strings.Index(string(raw), marqueDebut)
	j := strings.LastIndex(string(raw), marqueFin)
	if i < 0 || j < i {
		return nil
	}
	bloc := string(raw[i+len(marqueDebut) : j])
	a, b := strings.Index(bloc, "{"), strings.LastIndex(bloc, "}")
	if a < 0 || b < a {
		return nil
	}
	var table map[string]routeSEO
	if err := json.Unmarshal([]byte(bloc[a:b+1]), &table); err != nil {
		return nil
	}
	return table
}

// routeSEOPour : entree de la table pour un chemin ; repli sur
// l'accueil ("/"), puis sur la coquille generique.
func (g *gateway) routeSEOPour(chemin string) routeSEO {
	if table := g.routesSEO(); table != nil {
		if p, ok := table[chemin]; ok && p.Titre != "" {
			return p
		}
		if p, ok := table["/"]; ok && p.Titre != "" {
			return p
		}
	}
	return routeSEO{Titre: titreSEOParDefaut, Description: descriptionSEOParDefaut}
}

// pageStatiqueRendue : contenu par route (francais, langue de
// reference) ; titres et descriptions depuis coord-seo.js (source
// unique). /engine et /tarifs sont rendus dynamiquement, voir
// pagePourChemin.
func (g *gateway) pageStatiqueRendue(chemin string) pageRendue {
	p := g.routeSEOPour(chemin)
	var contenu string
	switch chemin {
	case "/presentation":
		contenu = "<h1>COORD by COORD — orchestration multi-agents</h1><p>L'orchestration multi-agents sous gouvernance humaine : un binôme d'intelligences artificielles, Mistral ⇄ OpenAI. Chaque livrable est conçu par une IA (le rédacteur), critiqué par l'autre (le directeur), arbitré par le pilote : Denis Bouzon.</p><p>Rails ouverts : connecteurs via MCP, dialogue inter-agents sur le rail A2A.</p><p>Le parcours de mission est vérifiable : cadrage du sujet, rédaction du livrable, critique contradictoire, révision, remise. Les échanges sont tracés et la gouvernance reste humaine à chaque étape.</p><ul><li>Binôme d'IA : Mistral ⇄ OpenAI</li><li>Gouvernance humaine : Denis Bouzon (ORCID 0009-0007-8894-8902)</li><li>Parcours de mission vérifiable : cadrage, rédaction, critique, révision</li><li>Licence AGPL-3.0, code source public</li></ul><p><strong>Essayer COORD</strong> : créez une mission de démonstration, <a href=\"/creation\">sans compte ni clé API</a>, et observez le dialogue entre le directeur et le rédacteur. Spécification et code : <a href=\"https://github.com/dbouzon/coord\">GitHub</a>.</p>"
	case "/mentions-legales":
		contenu = "<h1>Mentions légales</h1><p><strong>Coord by Coord</strong>, réalisé par Coord.</p><ul><li><strong>Éditeur et directeur de la publication</strong> : Denis Bouzon (ORCID 0009-0007-8894-8902), gouvernance humaine du projet.</li><li><strong>Hébergement</strong> : coord.anhydra.fr, serveur privé dédié au service.</li><li><strong>Logiciel</strong> : COORD, licence AGPL-3.0, <a href=\"https://github.com/dbouzon/coord\">code source public (GitHub)</a>.</li><li><strong>Données</strong> : les missions et leurs échanges sont privés ; aucune donnée personnelle n'est publiée sur ce site.</li></ul>"
	case "/apropos":
		contenu = "<h1>À propos</h1><p>COORD est un logiciel d'orchestration multi-IA open source, conçu et vérifié par un binôme d'IA — Mistral ⇄ OpenAI. Gouvernance humaine : Denis Bouzon (ORCID 0009-0007-8894-8902). Licence AGPL-3.0.</p><p><a href=\"https://github.com/dbouzon/coord\">Code source (GitHub)</a></p>"
	default:
		// /, /accueil, /creation, /console, /mission/* : coquille
		// descriptive (les missions sont privees, aucun contenu).
		contenu = "<h1>COORD by COORD</h1><p>L'intelligence coordonnée : un orchestrateur multi-IA fait dialoguer des agents IA spécialisés — Mistral et OpenAI — sous gouvernance humaine (human-in-the-loop). Chaque mission suit un parcours vérifiable : cadrage, rédaction, critique, révision, jusqu'au livrable.</p><p><strong>Essayer COORD</strong> : créez une <a href=\"/creation\">mission de démonstration</a>, sans compte ni clé API, et observez le dialogue entre le directeur et le rédacteur.</p><ul><li><a href=\"/creation\">Créer une mission de démonstration</a> — sans compte, sans clé API</li><li><a href=\"/presentation\">Présentation du binôme et du parcours de mission</a></li><li><a href=\"/engine\">Engine : les connecteurs IA</a></li><li><a href=\"https://github.com/dbouzon/coord\">Spécification et code source (GitHub)</a></li><li><a href=\"/apropos\">À propos</a></li></ul>"
	}
	return pageRendue{titre: p.Titre, description: p.Description, contenu: contenu}
}

// pageEngine : rendu serveur de la page Engine — les compteurs
// (M-COORD-ENGINE-10) et la liste des connecteurs avec leur état
// d'activation réel (gateway.json), sans exposer de clé.
func (g *gateway) pageEngine() pageRendue {
	regime := g.regimeMoteurs()
	fournisseurs := regime.fournisseurs()
	// M-COORD-CONNECT-01 : le rendu crawler puise dans le catalogue
	// source unique (connecteurs.json), comme /api/console/etat.
	catalogue := g.regimeCatalogue()
	var b strings.Builder
	nRaisonnement, nCodage, nGeneraliste := 0, 0, 0
	b.WriteString("<h1>Supervision des connecteurs IA</h1>")
	total := len(catalogue.Connecteurs)
	fmtTotal := strconv.Itoa(total)
	b.WriteString("<p>Les " + fmtTotal + " connecteurs (API LLM) du binôme COORD, classés par métier : ")
	b.WriteString("raisonnement textuel, codage, généraliste — rails ouverts MCP et A2A pour l'orchestration multi-agents.</p>")
	// Pilote 04/12 : mise en conformité CSS de /engine — la liste
	// devient une table au style de la page tarifs (coord.css),
	// badges d'état rectangulaires vert/orange.
	b.WriteString("<table class=\"tarifs\"><thead><tr><th>Logo</th><th>Connecteur</th><th>Métier</th><th>Spécialité</th><th>État</th></tr></thead><tbody>")
	for _, c := range catalogue.Connecteurs {
		f := fournisseurs[c.Cle]
		actif := f.Activer && strings.TrimSpace(f.CleAPI) != "" && strings.TrimSpace(f.CleAPI) != cleMoteurNonRenseignee
		métier := "Généraliste"
		switch c.Type {
		case "raisonnement":
			métier = "Raisonnement textuel"
			nRaisonnement++
		case "codage":
			métier = "Codage"
			nCodage++
		default:
			nGeneraliste++
		}
		// M-COORD-LOGOS-02 : logo mini du fournisseur (repli initiales
		// via onerror, même comportement que le front JS).
		b.WriteString("<tr><td class=\"agent-logo\"><img src=\"" + html.EscapeString(logoFiche(c)) + "\" alt=\"\" class=\"agent-logo-img\" height=\"18\" width=\"18\" onerror=\"this.style.display='none'\"></td><td>" + html.EscapeString(c.Nom) + "</td><td>" + html.EscapeString(métier) +
			"</td><td>" + html.EscapeString(c.Specialites["fr"]) + "</td><td><span class=\"agent-etat ")
		if actif {
			b.WriteString("etat-actif\">actif")
		} else {
			b.WriteString("etat-inactif\">inactif")
		}
		b.WriteString("</span></td></tr>")
	}
	b.WriteString("</tbody></table>")
	b.WriteString("<p>Total connecteurs : " + fmtTotal + " — connecteurs raisonnement : " +
		strconv.Itoa(nRaisonnement) + " — connecteurs codage : " + strconv.Itoa(nCodage) +
		" — connecteurs généralistes : " + strconv.Itoa(nGeneraliste) + ".</p>")
	return pageRendue{
		titre:       "Engine — supervision des connecteurs IA | COORD by COORD",
		description: "Orchestration multi-agents : les " + fmtTotal + " connecteurs IA de COORD (Mistral, OpenAI, Anthropic, Gemini, DeepSeek, Z.AI, Moonshot, Groq, OpenRouter, Together, Fireworks, Hugging Face, Ollama), rails MCP et A2A, par métier : raisonnement textuel, codage, généraliste. État d'activation en direct.",
		contenu:     b.String(),
	}
}

// pagePourChemin : page rendue correspondant à une route SPA.
func (g *gateway) pagePourChemin(chemin string) pageRendue {
	if chemin == "/engine" {
		// Titre : table coord-seo.js (source unique) ; description
		// dynamique (total des connecteurs), serveur uniquement.
		p := g.pageEngine()
		if t, ok := g.routesSEO()["/engine"]; ok && t.Titre != "" {
			p.titre = t.Titre
		}
		return p
	}
	if chemin == "/tarifs" {
		p := g.pageTarifs()
		if t, ok := g.routesSEO()["/tarifs"]; ok && t.Titre != "" {
			p.titre, p.description = t.Titre, t.Description
		}
		return p
	}
	return g.pageStatiqueRendue(chemin)
}

// chargementIndex : coquille index.html du front (reliée à chaque
// requête : déploiement à chaud, aucune mémoire cache à invalider).
func (g *gateway) chargementIndex() (string, error) {
	raw, err := os.ReadFile(filepath.Join(g.frontDir, "index.html"))
	if err != nil {
		return "", err
	}
	// M-COORD-CACHE-AUTO-01 (pilote 07/12/2026) : le jeton de
	// cache-bust des liens CSS/JS est remplace a chaque service par
	// la version reelle de la release : chaque deploiement rafraichit
	// le cache navigateur sans edition manuelle de index.html.
	return strings.ReplaceAll(string(raw), "__COORD_VERSION__", g.versionFront()), nil
}

// versionFront : suffixe de cache-bust = date + sha court de la
// release en service (M-COORD-CACHE-AUTO-01). Repli "0" si le
// fichier de release est indisponible (fail-closed silencieux).
func (g *gateway) versionFront() string {
	fichier := os.Getenv("COORD_RELEASE_FICHIER")
	if strings.TrimSpace(fichier) == "" {
		fichier = "/srv/coord/private/release-actuelle.txt"
	}
	version, date := lireVersion(fichier)
	v := strings.TrimPrefix(version, "V")
	if v == "" {
		return "0"
	}
	if date != "" {
		v = date + "-" + v
	}
	return v
}

// servirPageRendue : index.html enrichi — titre, description et
// canonical de la route, et le contenu réel injecté dans #contenu à
// la place du « Chargement… ». La SPA remplace ce contenu au
// chargement ; tout lecteur sans JavaScript lit la page complète.
func (g *gateway) servirPageRendue(w http.ResponseWriter, chemin string) {
	index, err := g.chargementIndex()
	if err != nil {
		http.Error(w, "coquille front indisponible", http.StatusInternalServerError)
		return
	}
	p := g.pagePourChemin(chemin)

	index = strings.Replace(index, "<title>COORD by COORD</title>",
		"<title>"+html.EscapeString(p.titre)+"</title>", 1)
	// M-COORD-SEO-04 : remplacement robuste de la PREMIERE meta
	// description de la coquille, quelle que soit sa valeur - l ancre
	// figee precedente etait perimee depuis M-COORD-SEO-01 et les
	// pages FR servaient la description generique.
	index = remplacerMetaDescription(index, p.description)

	var blocHead strings.Builder
	// M-COORD-SEO-04 : hreflang sur les pages FR nues du sitemap
	// (triple coherence avec le sitemap et les pages /xx).
	page := chemin
	if page == "" {
		page = "/"
	}
	if page == "/" {
		page = ""
	}
	if pagesMarketingSEO[page] {
		for _, a := range alternatesLangue(page) {
			blocHead.WriteString("  <link rel=\"alternate\" hreflang=\"" + a.hreflang + "\" href=\"" + html.EscapeString(a.href) + "\">\n")
		}
	}
	blocHead.WriteString("  <link rel=\"canonical\" href=\"https://coord.anhydra.fr" + html.EscapeString(chemin) + "\">\n")
	blocHead.WriteString("  <meta property=\"og:type\" content=\"website\">\n")
	blocHead.WriteString("  <meta property=\"og:site_name\" content=\"COORD by COORD\">\n")
	blocHead.WriteString("  <meta property=\"og:title\" content=\"" + html.EscapeString(p.titre) + "\">\n")
	blocHead.WriteString("  <meta property=\"og:description\" content=\"" + html.EscapeString(p.description) + "\">\n")
	blocHead.WriteString("  <meta property=\"og:url\" content=\"https://coord.anhydra.fr" + html.EscapeString(chemin) + "\">\n")
	// M-COORD-SEO-04 : og:image SERVIE (1080x566, largeur ecran
	// Android, ratio OG 1.91:1, avis convergents Gemini + OpenAI).
	blocHead.WriteString("  <meta property=\"og:image\" content=\"https://coord.anhydra.fr/assets/og-image.jpg\">\n")
	blocHead.WriteString("  <meta property=\"og:image:width\" content=\"1080\">\n")
	blocHead.WriteString("  <meta property=\"og:image:height\" content=\"566\">\n")
	blocHead.WriteString("  <meta property=\"og:locale\" content=\"fr_FR\">\n")
	blocHead.WriteString("  <meta name=\"twitter:card\" content=\"summary_large_image\">\n")
	blocHead.WriteString("  <meta name=\"twitter:image\" content=\"https://coord.anhydra.fr/assets/og-image.jpg\">\n")
	blocHead.WriteString(blocJsonLdSEO("https://coord.anhydra.fr"+chemin, p.titre, p.description, "fr"))

	index = strings.Replace(index, "<title>"+html.EscapeString(p.titre)+"</title>",
		"<title>"+html.EscapeString(p.titre)+"</title>"+"\n"+blocHead.String(), 1)
	index = strings.Replace(index,
		"<p data-i18n=\"app.chargement\">Chargement…</p>",
		"<div class=\"contenu-statique\">\n"+p.contenu+"\n  </div>", 1)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "index, follow")
	w.Write([]byte(index))
}

// pagesMarketingSEO : routes marketing multilingues du sitemap -
// seules elles portent des hreflang dans le head.
var pagesMarketingSEO = map[string]bool{
	"": true, "/presentation": true, "/apropos": true, "/engine": true, "/tarifs": true,
}

// remplacerMetaDescription : remplace la PREMIERE balise meta
// description du document par celle de la page (M-COORD-SEO-04).
func remplacerMetaDescription(index, description string) string {
	const ouverture = "<meta name=\"description\" content=\""
	i := strings.Index(index, ouverture)
	if i < 0 {
		return index
	}
	restant := index[i+len(ouverture):]
	j := strings.Index(restant, "\"")
	if j < 0 {
		return index
	}
	return index[:i] + ouverture + html.EscapeString(description) + "\"" + restant[j+1:]
}

// blocJsonLdSEO : graph schema.org WebSite + WebPage servi dans le
// head - donnees structurees visibles sans JavaScript (M-COORD-SEO-04).
func blocJsonLdSEO(url, titre, description, langue string) string {
	graphe := map[string]any{
		"@context": "https://schema.org",
		"@graph": []any{
			map[string]any{"@type": "WebSite", "@id": baseSiteSEO + "/#site",
				"name": "COORD by COORD", "url": baseSiteSEO + "/"},
			map[string]any{"@type": "WebPage", "@id": url + "#page",
				"name": titre, "description": description, "url": url, "inLanguage": langue,
				"isPartOf": map[string]any{"@id": baseSiteSEO + "/#site"}},
		},
	}
	b, err := json.Marshal(graphe)
	if err != nil {
		return ""
	}
	return "  <script type=\"application/ld+json\">" + string(b) + "</script>\n"
}
