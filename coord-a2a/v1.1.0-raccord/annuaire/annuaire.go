// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package annuaire : participant coord-a2a a l'annuaire live Coord Lang v0.7
// (SPEC v0.7 figée, profil coord.directory.v1). Client bus en loopback :
// POST /v1/paquets (DEMANDE coordinatrice@systeme), poll GET /v1/boite puis
// ack, correlation par request_id. Stdlib seule, aucun import du moteur COORD
// (regles R1..R4), aucun secret en depot, aucune donnee de mission.
// Fail-closed : toute anomalie devient une ErreurClient categorisee ;
// l'observation n'est jamais une autorisation (SPEC v0.7 §3.5), donc aucune
// erreur d'annuaire ne doit interrompre le serveur agent appelant.
package annuaire

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Constantes du rail (miroir local minimal de la SPEC v0.6/v0.7 ;
// jamais importees du moteur, regle R1).
const (
	VersionLang      = "0.7"
	ExtensionProfil  = "coord.directory.v1"
	AdresseTour      = "coordinatrice@systeme"
	IntentionDemande = "DEMANDE"
	IntentionInfo    = "INFO"
	algoEmpreinte    = "sha256-jcs"
	delaiDefaut      = 5 * time.Second
	tailleMaxDetail  = 512
)

// Categories d'erreur E1..E4 (plan v2, correction C1) : l'appelant
// journalise, jamais d'interruption du service A2A.
type CategorieErreur string

const (
	ErrReseau  CategorieErreur = "E1_reseau_timeout"
	ErrHTTP    CategorieErreur = "E2_http"
	ErrReponse CategorieErreur = "E3_reponse_invalide"
	ErrLogique CategorieErreur = "E4_conflit_logique"
)

// ErreurClient : echec d'une operation d'annuaire, categorise et observable.
type ErreurClient struct {
	Categorie CategorieErreur
	Evenement string // announce | heartbeat | withdraw | hello | boite | ack
	CodeHTTP  int
	Code      string // code fonctionnel (RATE_LIMITED, NOT_AUTHORIZED, ...)
	Detail    string
}

func (e *ErreurClient) Error() string {
	return fmt.Sprintf("annuaire %s : %s code=%s detail=%s", e.Evenement, e.Categorie, e.Code, e.Detail)
}

// Compteurs : observation par categorie, exposee a l'admin du serveur agent.
type Compteurs struct {
	mu sync.Mutex
	n  map[string]int
}

func newCompteurs() *Compteurs { return &Compteurs{n: map[string]int{}} }

func (c *Compteurs) Inc(cat CategorieErreur) {
	c.mu.Lock()
	c.n[string(cat)]++
	c.mu.Unlock()
}

func (c *Compteurs) Snapshot() map[string]int {
	c.mu.Lock()
	defer c.mu.Unlock()
	m := make(map[string]int, len(c.n))
	for k, v := range c.n {
		m[k] = v
	}
	return m
}

// Capacite : capacite publiee, declaration et non certification (§3.3).
// Miroir strict des balises JSON du profil ; verified_at sans omitempty,
// comme le decodeur strict du moteur.
type Capacite struct {
	ID          string   `json:"id"`
	Description string   `json:"description,omitempty"`
	Input       []string `json:"input,omitempty"`
	Output      []string `json:"output,omitempty"`
	Source      string   `json:"source,omitempty"`
	VerifiedAt  *string  `json:"verified_at"`
}

// Logiciel : logiciel annonce (§3.2).
type Logiciel struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

type participantAnnonce struct {
	ParticipantType string     `json:"participant_type"`
	DisplayName     string     `json:"display_name,omitempty"`
	CoordAddress    string     `json:"coord_address,omitempty"`
	Software        *Logiciel  `json:"software,omitempty"`
	Capabilities    []Capacite `json:"capabilities,omitempty"`
}

// Filtres : filtres facultatifs de hello (§4.6).
type Filtres struct {
	ParticipantType []string `json:"participant_type"`
	RailStatus      []string `json:"rail_status"`
	Capability      []string `json:"capability"`
}

// Inclusions : inclusions facultatives de hello (§4.6).
type Inclusions struct {
	Capabilities       bool `json:"capabilities"`
	Versions           bool `json:"versions"`
	HistorySummary     bool `json:"history_summary"`
	AccessForRequester bool `json:"access_for_requester"`
	Performance        bool `json:"performance"`
}

// demande : payload DEMANDE annuaire ; champs inconnus refuses par le
// moteur (DecodeRequete strict) : ne jamais ajouter un champ ici sans
// verifier la SPEC.
type demande struct {
	Extension      string              `json:"extension"`
	Operation      string              `json:"operation"`
	RequestID      string              `json:"request_id"`
	Filtres        *Filtres            `json:"filters,omitempty"`
	Include        *Inclusions         `json:"include,omitempty"`
	Participant    *participantAnnonce `json:"participant,omitempty"`
	ReportedAt     string              `json:"reported_at,omitempty"`
	UpstreamStatus string              `json:"upstream_status,omitempty"`
}

// ParticipantVue : fiche rendue par hello (§4.6).
type ParticipantVue struct {
	ParticipantID   string      `json:"participant_id"`
	ParticipantType string      `json:"participant_type"`
	DisplayName     string      `json:"display_name,omitempty"`
	CoordAddress    string      `json:"coord_address"`
	ProfileRevision uint64      `json:"profile_revision"`
	Presence        PresenceVue `json:"presence"`
}

type PresenceVue struct {
	RailStatus         string  `json:"rail_status"`
	UpstreamStatus     string  `json:"upstream_status"`
	LastSeenAt         *string `json:"last_seen_at"`
	StatusSince        *string `json:"status_since"`
	PresenceTTLSeconds int     `json:"presence_ttl_seconds"`
	StatusSource       string  `json:"status_source,omitempty"`
	StatusReason       string  `json:"status_reason,omitempty"`
}

type PageVue struct {
	PageSize   int     `json:"page_size"`
	NextCursor *string `json:"next_cursor"`
	Complete   bool    `json:"complete"`
}

// Reponse : payload INFO d'annuaire (hello.result, announce.result, ...).
type Reponse struct {
	Extension      string `json:"extension"`
	Operation      string `json:"operation"`
	RequestID      string `json:"request_id"`
	Code           string `json:"code"`
	Motif          string `json:"motif,omitempty"`
	GeneratedAt    string `json:"generated_at"`
	PresencePolicy struct {
		IntervalSeconds int `json:"interval_seconds"`
		TTLSeconds      int `json:"ttl_seconds"`
	} `json:"effective_presence_policy"`
	Participants []ParticipantVue `json:"participants"`
	Page         PageVue          `json:"page"`
}

// paquetBus : enveloppe v0.6, champs strictement requis par le bus.
type paquetBus struct {
	ID          string `json:"id"`
	LangVersion string `json:"lang_version"`
	Tour        int64  `json:"tour"`
	Depart      string `json:"depart"`
	Arrivee     string `json:"arrivee"`
	Intention   string `json:"intention"`
	Horodatage  string `json:"horodatage"`
	Empreinte   string `json:"empreinte"`
	Payload     string `json:"payload"`
}

type livreBus struct {
	Paquet paquetBus `json:"paquet"`
	Statut string    `json:"statut"`
}

// Config : parametres du client annuaire.
type Config struct {
	BusURL          string // http://127.0.0.1:PORT (loopback uniquement)
	Jeton           string // jeton bus couvrant Adresse
	Adresse         string // role@process du serveur agent
	DisplayName     string
	ParticipantType string // defaut ai_connector
	Software        *Logiciel
	Capabilities    []Capacite
	Client          *http.Client
	Delai           time.Duration // defaut 5 s ; <=0 = defaut
	Journal         func(cat CategorieErreur, evenement, detail string)
}

// Client : participant annuaire v0.7 pour un serveur agent A2A.
type Client struct {
	cfg       Config
	ht        *http.Client
	compteurs *Compteurs
}

// Nouveau : valide la config (fail-closed : URL loopback, jeton non vide,
// adresse role@process) et retourne le client.
func Nouveau(cfg Config) (*Client, error) {
	if !strings.HasPrefix(cfg.BusURL, "http://127.0.0.1:") && !strings.HasPrefix(cfg.BusURL, "http://localhost:") {
		return nil, fmt.Errorf("bus-url doit etre en loopback (http://127.0.0.1:...), pas %q", cfg.BusURL)
	}
	if cfg.Jeton == "" {
		return nil, fmt.Errorf("bus-jeton requis (fail closed)")
	}
	if !strings.Contains(cfg.Adresse, "@") || strings.ContainsAny(cfg.Adresse, " \t") {
		return nil, fmt.Errorf("coord-adresse invalide (role@process) : %q", cfg.Adresse)
	}
	if cfg.ParticipantType == "" {
		cfg.ParticipantType = "ai_connector"
	}
	if cfg.Delai <= 0 {
		cfg.Delai = delaiDefaut
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: cfg.Delai}
	}
	if cfg.Journal == nil {
		cfg.Journal = func(cat CategorieErreur, evenement, detail string) {
			log.Printf("[ANNUAIRE] %s %s : %s", evenement, cat, detail)
		}
	}
	return &Client{cfg: cfg, ht: cfg.Client, compteurs: newCompteurs()}, nil
}

func (c *Client) Compteurs() *Compteurs { return c.compteurs }

// erreur : construit, journalise et compte une ErreurClient ; le jeton est
// expurge, le detail tronque a 512 octets.
func (c *Client) erreur(evenement string, cat CategorieErreur, codeHTTP int, code, detail string) *ErreurClient {
	if c.cfg.Jeton != "" {
		detail = strings.ReplaceAll(detail, c.cfg.Jeton, "[EXPURGE]")
	}
	if len(detail) > tailleMaxDetail {
		detail = detail[:tailleMaxDetail] + "...[tronque]"
	}
	e := &ErreurClient{Categorie: cat, Evenement: evenement, CodeHTTP: codeHTTP, Code: code, Detail: detail}
	c.compteurs.Inc(cat)
	c.cfg.Journal(cat, evenement, detail)
	return e
}

// nouvelID : UUID v4 (le bus exige un UUID au champ id).
func nouvelID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("entropie indisponible")
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// empJCS : sha256-jcs du tableau [id,tour,depart,arrivee,intention,payload],
// payload normalise LF (§3.2). Encodage RFC 8785 minimal ; parite prouvee
// par vecteurs d'or generes par le moteur (tests) et par E2E contre le bus.
func empJCS(id string, tour int64, depart, arrivee, intention, payload string) string {
	payload = strings.ReplaceAll(payload, "\r\n", "\n")
	var sb strings.Builder
	sb.WriteByte('[')
	encoderChaine(&sb, id)
	sb.WriteByte(',')
	sb.WriteString(strconv.FormatInt(tour, 10))
	sb.WriteByte(',')
	encoderChaine(&sb, depart)
	sb.WriteByte(',')
	encoderChaine(&sb, arrivee)
	sb.WriteByte(',')
	encoderChaine(&sb, intention)
	sb.WriteByte(',')
	encoderChaine(&sb, payload)
	sb.WriteByte(']')
	sum := sha256.Sum256([]byte(sb.String()))
	return algoEmpreinte + ":" + hex.EncodeToString(sum[:])
}

// encoderChaine : echappement minimal RFC 8785 3.2.2.2 (UTF-8 passe tel quel).
func encoderChaine(sb *strings.Builder, s string) {
	sb.WriteByte('"')
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			switch c {
			case '"':
				sb.WriteString("\\\"")
			case '\\':
				sb.WriteString("\\\\")
			case '\b':
				sb.WriteString("\\b")
			case '\f':
				sb.WriteString("\\f")
			case '\n':
				sb.WriteString("\\n")
			case '\r':
				sb.WriteString("\\r")
			case '\t':
				sb.WriteString("\\t")
			default:
				if c < 0x20 {
					fmt.Fprintf(sb, "\\u00%x%x", c>>4, c&0xF)
				} else {
					sb.WriteByte(c)
				}
			}
			i++
			continue
		}
		_, n := utf8.DecodeRuneInString(s[i:])
		sb.WriteString(s[i : i+n])
		i += n
	}
	sb.WriteByte('"')
}

// construirePaquet : enveloppe DEMANDE vers la tour, tour=0 (annuaire sans
// controle de tour, SPEC v0.7 §2).
func (c *Client) construirePaquet(op string, d demande) (paquetBus, string, error) {
	id := nouvelID()
	d.Extension = ExtensionProfil
	d.Operation = op
	d.RequestID = id
	payload, err := json.Marshal(d)
	if err != nil {
		return paquetBus{}, "", err
	}
	p := paquetBus{
		ID: id, LangVersion: VersionLang, Tour: 0,
		Depart: c.cfg.Adresse, Arrivee: AdresseTour,
		Intention:  IntentionDemande,
		Horodatage: time.Now().UTC().Format(time.RFC3339),
		Payload:    string(payload),
	}
	p.Empreinte = empJCS(p.ID, p.Tour, p.Depart, p.Arrivee, p.Intention, p.Payload)
	return p, id, nil
}

// deposer : POST /v1/paquets ; 202 attendu, sinon E2.
func (c *Client) deposer(ctx context.Context, p paquetBus, evenement string) *ErreurClient {
	corps, err := json.Marshal(p)
	if err != nil {
		return c.erreur(evenement, ErrReponse, 0, "", err.Error())
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.BusURL+"/v1/paquets", strings.NewReader(string(corps)))
	if err != nil {
		return c.erreur(evenement, ErrReseau, 0, "", err.Error())
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.Jeton)
	req.Header.Set("X-Coord-Lang-Version", VersionLang)
	rep, err := c.ht.Do(req)
	if err != nil {
		return c.erreur(evenement, ErrReseau, 0, "", err.Error())
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusAccepted {
		extrait, _ := io.ReadAll(io.LimitReader(rep.Body, tailleMaxDetail))
		return c.erreur(evenement, ErrHTTP, rep.StatusCode, "", string(extrait))
	}
	return nil
}

// boite : GET /v1/boite ; 204 = rien, 200 = un livre {paquet, statut}.
func (c *Client) boite(ctx context.Context) (livreBus, bool, *ErreurClient) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BusURL+"/v1/boite?adresse="+c.cfg.Adresse, nil)
	if err != nil {
		return livreBus{}, false, c.erreur("boite", ErrReseau, 0, "", err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Jeton)
	rep, err := c.ht.Do(req)
	if err != nil {
		return livreBus{}, false, c.erreur("boite", ErrReseau, 0, "", err.Error())
	}
	defer rep.Body.Close()
	if rep.StatusCode == http.StatusNoContent {
		return livreBus{}, false, nil
	}
	if rep.StatusCode != http.StatusOK {
		extrait, _ := io.ReadAll(io.LimitReader(rep.Body, tailleMaxDetail))
		return livreBus{}, false, c.erreur("boite", ErrHTTP, rep.StatusCode, "", string(extrait))
	}
	var l livreBus
	if err := json.NewDecoder(rep.Body).Decode(&l); err != nil {
		return livreBus{}, false, c.erreur("boite", ErrReponse, 0, "", err.Error())
	}
	return l, true, nil
}

// ack : accuse de reception (r3 : sinon reproposition par la tour).
func (c *Client) ack(ctx context.Context, id string) *ErreurClient {
	url := c.cfg.BusURL + "/v1/paquets/" + id + "/ack?adresse=" + c.cfg.Adresse
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return c.erreur("ack", ErrReseau, 0, "", err.Error())
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Jeton)
	rep, err := c.ht.Do(req)
	if err != nil {
		return c.erreur("ack", ErrReseau, 0, "", err.Error())
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		extrait, _ := io.ReadAll(io.LimitReader(rep.Body, tailleMaxDetail))
		return c.erreur("ack", ErrHTTP, rep.StatusCode, "", string(extrait))
	}
	return nil
}

// attendre : poll la boite jusqu'au INFO corrélé par request_id ; les
// paquets non concernes sont ackes puis ignores. Timeout = E1.
func (c *Client) attendre(ctx context.Context, evenement, idAttendu string) (*Reponse, *ErreurClient) {
	deadline := time.Now().Add(c.cfg.Delai)
	for {
		if err := ctx.Err(); err != nil {
			return nil, c.erreur(evenement, ErrReseau, 0, "", err.Error())
		}
		l, dispo, err := c.boite(ctx)
		if err != nil {
			return nil, err
		}
		if dispo {
			if ea := c.ack(ctx, l.Paquet.ID); ea != nil {
				return nil, ea
			}
			if l.Paquet.Intention == IntentionInfo {
				var sonde struct {
					RequestID string `json:"request_id"`
				}
				if err := json.Unmarshal([]byte(l.Paquet.Payload), &sonde); err != nil {
					return nil, c.erreur(evenement, ErrReponse, 0, "", "payload INFO indecodable : "+err.Error())
				} else if sonde.RequestID == idAttendu {
					var rep Reponse
					if err := json.Unmarshal([]byte(l.Paquet.Payload), &rep); err != nil {
						return nil, c.erreur(evenement, ErrReponse, 0, "", "payload INFO indecodable : "+err.Error())
					}
					if rep.Code != "OK" {
						return nil, c.erreur(evenement, ErrLogique, 0, rep.Code, rep.Motif)
					}
					return &rep, nil
				}
			}
		}
		if time.Now().After(deadline) {
			return nil, c.erreur(evenement, ErrReseau, 0, "", "delai depasse sans INFO corrélé")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// demander : cycle complet DEMANDE -> INFO corrélé.
func (c *Client) demander(ctx context.Context, evenement, op string, d demande) (*Reponse, *ErreurClient) {
	p, id, err := c.construirePaquet(op, d)
	if err != nil {
		return nil, c.erreur(evenement, ErrReponse, 0, "", err.Error())
	}
	if ea := c.deposer(ctx, p, evenement); ea != nil {
		return nil, ea
	}
	return c.attendre(ctx, evenement, id)
}

// Announce : publie la fiche derivee de la config (profil coord.directory.v1).
func (c *Client) Announce(ctx context.Context) (*Reponse, *ErreurClient) {
	return c.demander(ctx, "announce", "announce", demande{Participant: &participantAnnonce{
		ParticipantType: c.cfg.ParticipantType,
		DisplayName:     c.cfg.DisplayName,
		CoordAddress:    c.cfg.Adresse,
		Software:        c.cfg.Software,
		Capabilities:    c.cfg.Capabilities,
	}})
}

// Heartbeat : presence periodique authentifiee (§4.2).
func (c *Client) Heartbeat(ctx context.Context, statutAmont string) (*Reponse, *ErreurClient) {
	return c.demander(ctx, "heartbeat", "heartbeat", demande{
		ReportedAt:     time.Now().UTC().Format(time.RFC3339),
		UpstreamStatus: statutAmont,
	})
}

// Withdraw : retrait volontaire ; reactivation operateur uniquement (§4.5).
func (c *Client) Withdraw(ctx context.Context) (*Reponse, *ErreurClient) {
	return c.demander(ctx, "withdraw", "withdraw", demande{})
}

// Hello : photographie filtree de l'annuaire (§4.6).
func (c *Client) Hello(ctx context.Context, filtres *Filtres, include *Inclusions) (*Reponse, *ErreurClient) {
	return c.demander(ctx, "hello", "hello", demande{Filtres: filtres, Include: include})
}
