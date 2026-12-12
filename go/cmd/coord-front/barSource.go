package main

// M-COORD-BAR-SRC-01 : sources URL soumises au débat du bar des IA.
// Le pilote déclare jusqu'à 3 URL http(s) à la création du bar ; le
// contenu est téléchargé UNE fois (fail-closed : adresses internes
// interdites, délai et taille bornés), extrait en texte brut, puis
// passé aux participants comme DONNÉES (invariant 9 : jamais des
// consignes). Aucune instruction venue d'une source n'est suivie.

import (
	"errors"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

const (
	barSourcesMax         = 3
	barSourceURLMax       = 500
	barSourceDelai        = 10 * time.Second
	barSourceOctetsMax    = 512 * 1024
	barSourceExtraitMax   = 6000 // runes par source
	barSourcesContexteMax = 9000 // runes cumulés dans le contexte
)

// barSource : état d'une source URL débattue au bar.
type barSource struct {
	URL     string `json:"url"`
	Titre   string `json:"titre,omitempty"`
	Statut  string `json:"statut"`
	Erreur  string `json:"erreur,omitempty"`
	Extrait string `json:"extrait,omitempty"`
}

// barTelechargerSource : variable injectable (recettes 0 €, aucun
// réseau en test ; le branchement réel télécharge réellement).
var barTelechargerSource = func(lien string) barSource {
	src := barSource{URL: lien, Statut: "ERREUR"}
	u, err := url.Parse(lien)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") ||
		u.Host == "" || u.User != nil || u.Fragment != "" {
		src.Erreur = "URL_INVALIDE"
		return src
	}
	client := &http.Client{
		Timeout: barSourceDelai,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("REDIRECTIONS_MAX")
			}
			if req.URL.User != nil {
				return errors.New("URL_INVALIDE")
			}
			return nil
		},
		Transport: &http.Transport{
			DialContext: (&net.Dialer{
				Timeout: barSourceDelai,
				Control: func(network, address string, _ syscall.RawConn) error {
					h, _, err := net.SplitHostPort(address)
					if err != nil {
						return err
					}
					if ip := net.ParseIP(h); ip == nil || barAdresseInterdite(ip) {
						return errors.New("SSRF_ADRESSE_INTERDITE")
					}
					return nil
				},
			}).DialContext,
		},
	}
	req, err := http.NewRequest("GET", lien, nil)
	if err != nil {
		src.Erreur = "TELECHARGEMENT_ECHOUE"
		return src
	}
	// M-COORD-DEBAT-01 : User-Agent explicite (Wikimedia refuse les UA
	// génériques avec un 403).
	req.Header.Set("User-Agent", "CoordBot/1.0 (+https://coord.anhydra.fr)")
	rep, err := client.Do(req)
	if err != nil {
		src.Erreur = "TELECHARGEMENT_ECHOUE"
		return src
	}
	defer rep.Body.Close()
	if rep.StatusCode < 200 || rep.StatusCode > 299 {
		src.Erreur = "HTTP_" + itoa(rep.StatusCode)
		return src
	}
	ct := rep.Header.Get("Content-Type")
	if ct != "" && !strings.HasPrefix(ct, "text/") &&
		!strings.HasPrefix(ct, "application/json") &&
		!strings.HasPrefix(ct, "application/xhtml") &&
		!strings.HasPrefix(ct, "application/xml") {
		src.Erreur = "TYPE_REFUSE"
		return src
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, barSourceOctetsMax))
	if err != nil {
		src.Erreur = "LECTURE_ECHOUEE"
		return src
	}
	texte := barHTMLVersTexte(string(corps), &src.Titre)
	r := []rune(strings.TrimSpace(texte))
	if len(r) > barSourceExtraitMax {
		r = r[:barSourceExtraitMax]
	}
	src.Extrait = strings.TrimSpace(string(r))
	src.Statut = "OK"
	return src
}

// barAdresseInterdite : toute adresse non publique est refusée
// (SSRF fail-closed : loopback, privé, link-local, multicast).
func barAdresseInterdite(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified()
}

var (
	barReScript  = regexp.MustCompile(`(?is)<(script|style|noscript)[^>]*>.*?</\w+>`)
	barReBalise  = regexp.MustCompile(`(?s)<[^>]*>`)
	barReEspaces = regexp.MustCompile(`\s+`)
	barReTitre   = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// barHTMLVersTexte : extraction naïve bornée (le texte extrait est
// une DONNÉE soumise au débat, jamais exécutée ni suivie).
func barHTMLVersTexte(corps string, titre *string) string {
	if m := barReTitre.FindStringSubmatch(corps); len(m) > 1 && titre != nil {
		t := barReEspaces.ReplaceAllString(strings.TrimSpace(html.UnescapeString(m[1])), " ")
		if r := []rune(t); len(r) > 300 {
			t = string(r[:300])
		}
		*titre = t
	}
	s := barReScript.ReplaceAllString(corps, " ")
	s = barReBalise.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return barReEspaces.ReplaceAllString(s, " ")
}

// barValiderSources : validation fail-closed des URL déclarées
// (même doctrine que pdf_url : http(s) uniquement, 500 max, aucun
// espace ; lignes vides ignorées).
func barValiderSources(brutes []string) ([]string, string) {
	if len(brutes) > barSourcesMax {
		return nil, "3 sources maximum"
	}
	var propres []string
	for _, b := range brutes {
		u := strings.TrimSpace(b)
		if u == "" {
			continue
		}
		if len(u) > barSourceURLMax ||
			!(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://")) ||
			strings.ContainsAny(u, " \t\r") {
			return nil, "source invalide (http:// ou https://, 500 caractères max) : " + u
		}
		propres = append(propres, u)
	}
	return propres, ""
}
