// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"coordengine/internal/coordlang"
)

// Version filaire : constante unique, même source que le champ
// lang_version du paquet (§4 : l'en-tête n'est pas purement informatif).
const VersionLang = coordlang.LangVersion07

// CodeRejetNonDocumente : sentinelle pour tout code inconnu (fail-closed,
// jamais ignoré, jamais retenté en silence).
const CodeRejetNonDocumente = "REJET_NON_DOCUMENTE"

// codesRejetConnus : les 16 codes documentés, tous endpoints confondus (§4).
// La valeur est le code coordlang correspondant (source unique).
var codesRejetConnus = map[string]bool{
	coordlang.CodeEmetteurNonAutorise:  true,
	coordlang.CodeVersionLangInconnue:  true,
	coordlang.CodeFormatInvalide:       true,
	coordlang.CodeVersionLangNonFigee:  true,
	coordlang.CodePayloadTropGros:      true,
	coordlang.CodeIntentionInconnue:    true,
	coordlang.CodeEmpreinteInvalide:    true,
	coordlang.CodeEmpreinteAlgoInconnu: true,
	coordlang.CodeDuplicateID:          true,
	coordlang.CodeIDConflit:            true,
	coordlang.CodeTourInvalide:         true,
	coordlang.CodeAdresseInconnue:      true,
	coordlang.CodeDestinataireAbsent:   true,
	coordlang.CodeDiffusionLimitee:     true,
	coordlang.CodeAckIdInconnu:         true,
	coordlang.CodeAckDejaFait:          true,
}

var errRedirection = errors.New("coordclient: redirection 3xx non suivie (§6)")
var errJetonIndisponible = errors.New("coordclient: jeton_indisponible")

// Transport : interface de transport interne (recette 16 : serveur factice
// loopback injecté en test). Toute erreur autre que *ErreurRejet est une
// erreur transport (potentiellement incertaine après envoi).
type Transport interface {
	// Deposer : 202 = nil, nil ; rejet serveur = *ErreurRejet ;
	// erreur transport = error non nil.
	Deposer(ctx context.Context, octets []byte) (*ErreurRejet, error)
	// Boite : 200 = *coordlang.Livre ; 204 = (nil, nil, nil) ; rejet = *ErreurRejet.
	Boite(ctx context.Context, adresse string) (*coordlang.Livre, *ErreurRejet, error)
	// Ack : code HTTP (200/403/404/409) ; 409 ACK_DEJA_FAIT = acquittement,
	// décidé par l'appelant selon la table d'états (§5.4/§5.5).
	Ack(ctx context.Context, id, adresse string) (statut int, rejet *ErreurRejet, err error)
	// Revalider : re-résolution de l'IP du bus + revalidation loopback
	// (§5, après N cycles d'échec, avant l'arrêt final).
	Revalider() error
}

// decisionBusDistant : contenu du fichier de décision pilote 0600 (§6).
type decisionBusDistant struct {
	Identifiant  string `json:"identifiant"`
	Date         string `json:"date"`
	URLAutorisee string `json:"url_autorisee"`
	SpecSHA      string `json:"spec"`
}

// transportHTTP : implémentation loopback épinglée (§6, double barrière
// contre le rebinding DNS : validation au chargement + contrôle de l'IP
// au dial), ou mode distant trois conditions (§6).
type transportHTTP struct {
	base     *url.URL
	jeton    *jetonMutex
	client   *http.Client
	distant  bool
	decision decisionBusDistant
	ipValide net.IP // mode loopback uniquement
}

// NouveauTransport : valide et épingle l'IP du bus (fail-closed).
func NouveauTransport(busURL string, jeton FournisseurJeton, distant ConfigBusDistant) (*transportHTTP, error) {
	u, err := url.Parse(strings.TrimSpace(busURL))
	if err != nil {
		return nil, fmt.Errorf("%w : URL du bus invalide : %v", ErrConfig, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, fmt.Errorf("%w : schéma %q non admis", ErrConfig, u.Scheme)
	}
	t := &transportHTTP{base: u, jeton: nouveauJetonMutex(jeton)}
	if err := t.valider(distant); err != nil {
		return nil, err
	}
	t.client = &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return errRedirection
		},
		Transport: &http.Transport{
			DialContext:       t.dialEpingle,
			DisableKeepAlives: false,
		},
	}
	return t, nil
}

// valider : résolution au chargement + conditions du mode distant (§6).
func (t *transportHTTP) valider(distant ConfigBusDistant) error {
	ips, err := net.LookupIP(t.base.Hostname())
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("%w : résolution du bus %q impossible : %v", ErrConfig, t.base.Hostname(), err)
	}
	toutLoopback := true
	for _, ip := range ips {
		if !ip.IsLoopback() {
			toutLoopback = false
		}
	}
	if toutLoopback {
		if t.base.Scheme == "https" {
			// Admis sans conditions (loopback) ; l'épinglage reste actif.
			t.ipValide = ips[0]
			return nil
		}
		if t.base.Scheme != "http" {
			return fmt.Errorf("%w : schéma %q non admis en loopback", ErrConfig, t.base.Scheme)
		}
		t.ipValide = ips[0]
		return nil
	}
	// IP non loopback : mode distant obligatoire, trois conditions ET (§6).
	if !distant.Autorise {
		return fmt.Errorf("%w : IP du bus non loopback sans bus_distant_autorise", ErrConfig)
	}
	if os.Getenv("COORD_BUS_DISTANT") != "1" {
		return fmt.Errorf("%w : COORD_BUS_DISTANT != 1", ErrConfig)
	}
	if strings.TrimSpace(distant.Decision) == "" {
		return fmt.Errorf("%w : fichier de décision pilote absent de la config", ErrConfig)
	}
	info, err := os.Stat(distant.Decision)
	if err != nil {
		return fmt.Errorf("%w : fichier de décision pilote injoignable : %v", ErrConfig, err)
	}
	if info.Mode().Perm() != 0o600 {
		return fmt.Errorf("%w : permissions du fichier de décision %o != 0600 (fail-closed non contournable)", ErrConfig, info.Mode().Perm())
	}
	b, err := os.ReadFile(distant.Decision)
	if err != nil {
		return fmt.Errorf("%w : lecture du fichier de décision impossible : %v", ErrConfig, err)
	}
	var d decisionBusDistant
	if err := json.Unmarshal(b, &d); err != nil {
		return fmt.Errorf("%w : fichier de décision non conforme : %v", ErrConfig, err)
	}
	if strings.TrimSpace(d.Identifiant) == "" || strings.TrimSpace(d.URLAutorisee) == "" {
		return fmt.Errorf("%w : fichier de décision incomplet (identifiant, url_autorisee)", ErrConfig)
	}
	if t.base.String() != strings.TrimSpace(d.URLAutorisee) {
		return fmt.Errorf("%w : URL du bus != url_autorisee du fichier de décision", ErrConfig)
	}
	if t.base.Scheme != "https" {
		return fmt.Errorf("%w : %v (bus distant = https obligatoire)", ErrConfig, ErrBusNonSecure)
	}
	t.distant = true
	t.decision = d
	return nil
}

// dialEpingle : barrière au dial (§6). Loopback : IP exactement celle
// validée. Distant : IP re-résolue depuis l'hôte autorisé à chaque dial
// et épinglée pour la connexion.
func (t *transportHTTP) dialEpingle(ctx context.Context, reseau, addrStr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addrStr)
	if err != nil {
		return nil, fmt.Errorf("coordclient: adresse de dial invalide : %w", err)
	}
	var d net.Dialer
	if t.distant {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil || len(ips) == 0 {
			return nil, fmt.Errorf("coordclient: résolution du bus distant impossible : %v", err)
		}
		return d.DialContext(ctx, reseau, net.JoinHostPort(ips[0].IP.String(), port))
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.Equal(t.ipValide) {
		return nil, fmt.Errorf("coordclient: ip %s non épinglée/refusée (rebinding DNS, §6)", host)
	}
	return d.DialContext(ctx, reseau, net.JoinHostPort(host, port))
}

// Revalider : re-résolution + revalidation loopback (§5, après N échecs).
func (t *transportHTTP) Revalider() error {
	if t.distant {
		return nil // re-résolution déjà faite à chaque dial
	}
	ips, err := net.LookupIP(t.base.Hostname())
	if err != nil || len(ips) == 0 {
		return fmt.Errorf("coordclient: re-résolution du bus impossible : %v", err)
	}
	for _, ip := range ips {
		if !ip.IsLoopback() {
			return fmt.Errorf("coordclient: re-résolution : %s n'est plus loopback (arrêt déterministe, §6)", ip)
		}
	}
	t.ipValide = ips[0]
	return nil
}

// faire : requête authentifiée avec rotation 401 (§5.2 : relecture du
// jeton puis UN SEUL réessai ; POST réutilise les mêmes octets, donc le
// même id). 3xx = erreur transport (§6).
func (t *transportHTTP) faire(ctx context.Context, methode, chemin string, query url.Values, corps []byte) (*http.Response, error) {
	u := *t.base
	u.Path = strings.TrimSuffix(u.Path, "/") + chemin
	if query != nil {
		u.RawQuery = query.Encode()
	}
	for tentative := 0; tentative < 2; tentative++ {
		jeton, err := t.jeton.Jeton()
		if err != nil {
			return nil, errJetonIndisponible
		}
		var body io.Reader
		if corps != nil {
			body = bytes.NewReader(corps)
		}
		req, err := http.NewRequestWithContext(ctx, methode, u.String(), body)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+jeton)
		req.Header.Set("X-Coord-Lang-Version", VersionLang)
		if corps != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := t.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusUnauthorized && tentative == 0 {
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			continue // relecture du jeton puis un seul réessai (§5.2)
		}
		return resp, nil
	}
	return nil, fmt.Errorf("coordclient: 401 persistant après réessai")
}

// corpsRejet : décode {"code": "..."} et mappe vers ErreurRejet ; code
// inconnu -> sentinelle REJET_NON_DOCUMENTE (§4, fail-closed).
func corpsRejet(statut int, corps []byte) *ErreurRejet {
	var envelope struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(corps, &envelope)
	code := strings.TrimSpace(envelope.Code)
	if !codesRejetConnus[code] {
		return &ErreurRejet{Code: CodeRejetNonDocumente, HTTP: statut, Detail: code}
	}
	return &ErreurRejet{Code: code, HTTP: statut}
}

func (t *transportHTTP) Deposer(ctx context.Context, octets []byte) (*ErreurRejet, error) {
	resp, err := t.faire(ctx, http.MethodPost, "/v1/paquets", nil, octets)
	if err != nil {
		return nil, traduireErrTransport(err)
	}
	defer resp.Body.Close()
	corps, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusAccepted:
		return nil, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return &ErreurRejet{Code: coordlang.CodeEmetteurNonAutorise, HTTP: resp.StatusCode}, nil
	case resp.StatusCode >= 400:
		return corpsRejet(resp.StatusCode, corps), nil
	default:
		return nil, fmt.Errorf("coordclient: statut dépôt inattendu %d", resp.StatusCode)
	}
}

func (t *transportHTTP) Boite(ctx context.Context, adresse string) (*coordlang.Livre, *ErreurRejet, error) {
	q := url.Values{"adresse": []string{adresse}}
	resp, err := t.faire(ctx, http.MethodGet, "/v1/boite", q, nil)
	if err != nil {
		return nil, nil, traduireErrTransport(err)
	}
	defer resp.Body.Close()
	corps, _ := io.ReadAll(io.LimitReader(resp.Body, coordlang.TailleMaxPaquet+4096))
	switch {
	case resp.StatusCode == http.StatusOK:
		var l coordlang.Livre
		if err := json.Unmarshal(corps, &l); err != nil {
			return nil, nil, fmt.Errorf("coordclient: boîte illisible : %w", err)
		}
		return &l, nil, nil
	case resp.StatusCode == http.StatusNoContent:
		return nil, nil, nil
	case resp.StatusCode == http.StatusUnauthorized:
		return nil, &ErreurRejet{Code: coordlang.CodeEmetteurNonAutorise, HTTP: resp.StatusCode}, nil
	case resp.StatusCode >= 400:
		return nil, corpsRejet(resp.StatusCode, corps), nil
	default:
		return nil, nil, fmt.Errorf("coordclient: statut boîte inattendu %d", resp.StatusCode)
	}
}

func (t *transportHTTP) Ack(ctx context.Context, id, adresse string) (int, *ErreurRejet, error) {
	q := url.Values{"adresse": []string{adresse}}
	resp, err := t.faire(ctx, http.MethodPost, "/v1/paquets/"+id+"/ack", q, nil)
	if err != nil {
		return 0, nil, traduireErrTransport(err)
	}
	defer resp.Body.Close()
	corps, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusConflict:
		return resp.StatusCode, nil, nil // 409 ACK_DEJA_FAIT vaut acquittement (§4)
	case resp.StatusCode == http.StatusUnauthorized:
		return resp.StatusCode, &ErreurRejet{Code: coordlang.CodeEmetteurNonAutorise, HTTP: resp.StatusCode}, nil
	case resp.StatusCode >= 400:
		return resp.StatusCode, corpsRejet(resp.StatusCode, corps), nil
	default:
		return resp.StatusCode, nil, fmt.Errorf("coordclient: statut ack inattendu %d", resp.StatusCode)
	}
}

// traduireErrTransport : erreurs spécifiques du transport (§5.2 jeton,
// §6 redirection), le reste reste une erreur transport générique.
func traduireErrTransport(err error) error {
	switch {
	case errors.Is(err, errJetonIndisponible):
		return errJetonIndisponible
	default:
		return err
	}
}
