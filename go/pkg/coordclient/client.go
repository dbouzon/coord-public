// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"coordengine/internal/coordlang"
)

// Codes applicatifs standardisés du payload ECHEC_TECHNIQUE (v0.6 §8).
// EMPREINTE_ALGO_INCONNU n'y apparaît jamais (rejet bus, §5).
var codesAppErreurs = map[string]bool{
	"LLM_TIMEOUT":          true,
	"LLM_RATE_LIMIT":       true,
	"LLM_INVALID_RESPONSE": true,
	"AUTRE":                true,
}

// AppErreur : échec applicatif remonté par le driver (§5).
type AppErreur struct {
	Code             string // LLM_TIMEOUT, LLM_RATE_LIMIT, LLM_INVALID_RESPONSE, AUTRE
	Detail           string // expurgé puis tronqué par le SDK
	CoutEstimeJetons *int   // nil ou -1 = non fourni ; 0 explicite accepté tel quel
}

// Error : AppErreur est une erreur Go ; le driver peut la retourner
// telle quelle depuis OnPaquet.
func (e AppErreur) Error() string {
	return "coordclient: échec applicatif " + e.Code + " : " + e.Detail
}

// Client : client du bus Coord Lang v0.7 (atelier). Une instance = une
// adresse = un participant (§5.7).
type Client struct {
	cfg       Config
	transport Transport
	journal   *journal
	verrou    *verrou
	jeton     *jetonMutex
	horloge   Horloge
	aleatoire Aleatoire
	alertes   *alertes

	// Couche annuaire live v0.7 §5.7 (active par défaut).
	annuaireMu          sync.Mutex
	annuairePend        map[string]string // request_id -> opération en attente
	annuaireCompt       map[string]int    // compteurs observables
	annuaireAnnonceFait bool
	annuaireRetire      bool

	muGen        sync.Mutex // génération d'id (pas de doublon d'intention parallèle)
	boucleActive atomic.Bool
	boucleSortie atomic.Bool
	ferme        atomic.Bool
}

// NouveauClient : config + jeton + verrou d'instance + auto-test §5.1
// (+ announce annuaire §5.7 après verrou et auto-test, avant Boucle).
// Le verrou est libéré (defer) si l'auto-test échoue après acquisition.
func NouveauClient(cfg Config) (*Client, error) {
	if err := cfg.normaliser(); err != nil {
		return nil, err
	}
	alertes := nouvellesAlertes(cfg.Horloge)
	j, err := ouvrirJournal(cfg.Journal, cfg.Horloge, alertes, cfg.RetentionJournal, cfg.PlafondJournal)
	if err != nil {
		return nil, err
	}
	v, err := acquerirVerrou(cfg.Journal, cfg.Adresse, cfg.BusURL)
	if err != nil {
		j.fermer()
		return nil, err
	}
	// Auto-test AVANT tout appel réseau ; verrou libéré en cas d'échec.
	if err := autoTestVecteur(); err != nil {
		v.liberer()
		j.fermer()
		return nil, err
	}
	var transport Transport
	if cfg.Transport != nil {
		transport = cfg.Transport // serveur factice injecté (recette 16)
	} else {
		transport, err = NouveauTransport(cfg.BusURL, cfg.Jeton, cfg.BusDistant)
		if err != nil {
			v.liberer()
			j.fermer()
			return nil, err
		}
	}
	c := &Client{
		cfg: cfg, transport: transport, journal: j, verrou: v,
		jeton: nouveauJetonMutex(cfg.Jeton), horloge: cfg.Horloge,
		aleatoire: cfg.Aleatoire, alertes: alertes,
		annuairePend: map[string]string{}, annuaireCompt: map[string]int{},
	}
	c.annuaireAnnonce() // §5.7 : announce après verrou + auto-test (no-op si désactivé)
	return c, nil
}

// fermerInterne : libère verrou + journal, idempotent.
func (c *Client) fermerInterne() {
	if !c.ferme.CompareAndSwap(false, true) {
		return
	}
	c.annuaireRetrait() // §5.7 : withdraw au Close (no-op si désactivé)
	c.verrou.liberer()
	c.journal.fermer()
}

// Close : libère le verrou d'instance, idempotent ; requis si Boucle
// n'est jamais entrée (§5.3).
func (c *Client) Close() error {
	c.fermerInterne()
	return nil
}

// construirePaquet : validation locale SANS réseau (§4) puis sérialisation
// une seule fois (les retentes renvoient les mêmes octets, recette 8b).
func (c *Client) construirePaquet(id, tour, intention, arrivee, payload string) (coordlang.Paquet, []byte, error) {
	var p coordlang.Paquet
	if strings.TrimSpace(tour) == "" {
		return p, nil, &ErreurRejet{Code: coordlang.CodeFormatInvalide, HTTP: 400, Detail: "tour vide (refus local)"}
	}
	tourEntier, err := strconv.ParseInt(strings.TrimSpace(tour), 10, 64)
	if err != nil || tourEntier < 0 {
		return p, nil, &ErreurRejet{Code: coordlang.CodeFormatInvalide, HTTP: 400, Detail: "tour non entier (refus local)"}
	}
	if strings.TrimSpace(intention) == "" {
		return p, nil, &ErreurRejet{Code: coordlang.CodeFormatInvalide, HTTP: 400, Detail: "intention vide (refus local)"}
	}
	if strings.TrimSpace(arrivee) == "" {
		return p, nil, &ErreurRejet{Code: coordlang.CodeFormatInvalide, HTTP: 400, Detail: "arrivee vide (refus local)"}
	}
	if len(payload) > coordlang.TailleMaxPaquet {
		return p, nil, &ErreurRejet{Code: coordlang.CodePayloadTropGros, HTTP: 413, Detail: "payload > 1 Mio (refus local)"}
	}
	p = coordlang.Paquet{
		ID:          id,
		LangVersion: VersionLang,
		Tour:        tourEntier,
		Depart:      c.cfg.Adresse, // toujours l'adresse de l'instance (§4)
		Arrivee:     arrivee,
		Intention:   intention,
		Horodatage:  c.horloge.Maintenant().UTC().Format(time.RFC3339Nano),
		Payload:     coordlang.NormaliserPayload(payload), // CRLF -> LF à l'émission (§3.2)
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		return p, nil, fmt.Errorf("coordclient: empreinte : %w", err)
	}
	p.Empreinte = emp
	octets, err := json.Marshal(p)
	if err != nil {
		return p, nil, fmt.Errorf("coordclient: sérialisation : %w", err)
	}
	return p, octets, nil
}

// nouvelID : UUIDv7 strict (§5.1, RFC 9562 §3.2, compteur monotone
// interne à google/uuid quand l'horloge recule) ; jamais de fallback v4.
// Sous mutex : pas de doublon d'intention parallèle (§5).
func (c *Client) nouvelID() (string, error) {
	c.muGen.Lock()
	defer c.muGen.Unlock()
	u, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("coordclient: génération UUIDv7 impossible : %w", err)
	}
	return u.String(), nil
}

// validerUUIDv7Strict : id valide UUIDv7 strict (variant RFC 4122),
// sinon FORMAT_INVALIDE local sans réseau (§4, recette 12).
func validerUUIDv7Strict(id string) error {
	u, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return fmt.Errorf("id non UUID")
	}
	if u.Version() != uuid.Version(7) || u.Variant() != uuid.RFC4122 {
		return fmt.Errorf("id non UUIDv7 strict (version=%d variant=%d)", u.Version(), u.Variant())
	}
	return nil
}

// attendre : attente via l'Horloge injectée (aucun sommeil réel en
// test, recette 16) ; interruption par ctx.
func (c *Client) attendre(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	tk := c.horloge.Ticker(d)
	defer tk.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-tk.C():
		return nil
	}
}

// delaiBackoff : initial ×2^n plafonné, jitter ±fraction (§5).
func (c *Client) delaiBackoff(n int) time.Duration {
	d := c.cfg.BackoffInitial
	for i := 0; i < n && d < c.cfg.BackoffPlafond; i++ {
		d *= 2
	}
	if d > c.cfg.BackoffPlafond {
		d = c.cfg.BackoffPlafond
	}
	jitter := 1.0 + (2*c.aleatoire.Float64()-1)*c.cfg.JitterFraction
	return time.Duration(float64(d) * jitter)
}

// Deposer : dépôt direct hors boucle (§4). Retentes internes sur erreur
// transport avec les MÊMES octets (même id, même empreinte, recette 8b),
// backoff d'erreur ; à l'épuisement : ErreurIncertaine au driver (§5b).
// DUPLICATE_ID = succès-idempotent. Nouvel appel logique = nouvel id.
func (c *Client) Deposer(ctx context.Context, tour, intention, arrivee, payload string) (coordlang.Paquet, error) {
	if c.boucleSortie.Load() || c.ferme.Load() {
		return coordlang.Paquet{}, ErrBoucleTerminee
	}
	id, err := c.nouvelID()
	if err != nil {
		return coordlang.Paquet{}, err
	}
	return c.deposerAvecOctets(ctx, id, tour, intention, arrivee, payload)
}

// DeposerAvecID : rejeu d'un dépôt incertain par le driver avec l'id
// d'origine (§4) ; id validé UUIDv7 strict localement.
func (c *Client) DeposerAvecID(ctx context.Context, id, tour, intention, arrivee, payload string) (coordlang.Paquet, error) {
	if c.boucleSortie.Load() || c.ferme.Load() {
		return coordlang.Paquet{}, ErrBoucleTerminee
	}
	if err := validerUUIDv7Strict(id); err != nil {
		return coordlang.Paquet{}, &ErreurRejet{Code: coordlang.CodeFormatInvalide, HTTP: 400, Detail: err.Error() + " (refus local)"}
	}
	return c.deposerAvecOctets(ctx, strings.TrimSpace(id), tour, intention, arrivee, payload)
}

func (c *Client) deposerAvecOctets(ctx context.Context, id, tour, intention, arrivee, payload string) (coordlang.Paquet, error) {
	p, octets, err := c.construirePaquet(id, tour, intention, arrivee, payload)
	if err != nil {
		return p, err
	}
	var dernierErr error
	for tentative := 0; tentative <= c.cfg.RetentesIncertaines; tentative++ {
		if tentative > 0 {
			if err := c.attendre(ctx, c.delaiBackoff(tentative-1)); err != nil {
				return p, &ErreurIncertaine{ID: p.ID, Paquet: octets}
			}
		}
		rejet, terr := c.transport.Deposer(ctx, octets)
		if terr == nil {
			if rejet == nil || rejet.Code == coordlang.CodeDuplicateID {
				return p, nil // 202, ou DUPLICATE_ID = succès-idempotent (§5)
			}
			return p, rejet
		}
		dernierErr = terr
	}
	// Épuisement, dépôt direct sans entrée durable : remontée au driver
	// (§5b), jamais de ECHEC_TECHNIQUE automatique, jamais de perte
	// silencieuse.
	_ = dernierErr
	return p, &ErreurIncertaine{ID: p.ID, Paquet: octets}
}

// SignalerEchec : signalement hors boucle (§5). Garde anti-boucle ;
// garde anti-double ; l'échec du signalement lui-même est remonté au
// driver (retente à sa charge) ; jamais de perte silencieuse côté SDK.
func (c *Client) SignalerEchec(ctx context.Context, echec AppErreur) error {
	if c.boucleActive.Load() {
		return ErrHorsBoucleRequis
	}
	if c.boucleSortie.Load() || c.ferme.Load() {
		return ErrBoucleTerminee
	}
	arrivee := c.cfg.Adresse[strings.IndexByte(c.cfg.Adresse, '@')+1:] // son propre process (la tour relaie)
	return c.envoyerEchecTechnique(ctx, arrivee, c.payloadEchec(echec, 1))
}

// envoyerEchecTechnique : dépôt du paquet ECHEC_TECHNIQUE, octets
// reconstruits à l'identique à chaque retente. Retourne l'erreur
// éventuelle (transport ou rejet) sans l'avaler.
func (c *Client) envoyerEchecTechnique(ctx context.Context, arrivee string, payload json.RawMessage) error {
	id, err := c.nouvelID()
	if err != nil {
		return err
	}
	_, octets, err := c.construirePaquet(id, "0", coordlang.IntentionEchecTechnique, arrivee, string(payload))
	if err != nil {
		return err
	}
	rejet, terr := c.transport.Deposer(ctx, octets)
	if terr != nil {
		return terr
	}
	if rejet != nil {
		return rejet
	}
	return nil
}

// payloadEchec : payload JSON exact §8 v0.6 {cout_estime_jetons,
// tentatives, derniere_erreur}. Expurgation par valeur puis troncature
// 512 octets à la frontière de rune, dans cet ordre (§5.3).
func (c *Client) payloadEchec(e AppErreur, tentatives int) json.RawMessage {
	code := e.Code
	if !codesAppErreurs[code] {
		c.alertes.warn("CODE_APPLICATIF_INCONNU", "code applicatif "+code+" remplacé par AUTRE")
		code = "AUTRE"
	}
	cout := -1
	if e.CoutEstimeJetons != nil {
		cout = *e.CoutEstimeJetons
	}
	if cout < 0 {
		cout = c.cfg.CoutJetonsDefaut // omis/-1 : estimation conservatrice non nulle (§5.6)
	} // 0 explicite : accepté tel quel (§5.6)
	if c.cfg.MaxJetonsProcessus > 0 && cout > c.cfg.MaxJetonsProcessus {
		cout = c.cfg.MaxJetonsProcessus
	}
	detail := c.expurger(e.Detail)
	detail = tronquerRune(detail, 512)
	objet := struct {
		CoutEstimeJetons int    `json:"cout_estime_jetons"`
		Tentatives       int    `json:"tentatives"`
		DerniereErreur   string `json:"derniere_erreur"`
	}{CoutEstimeJetons: cout, Tentatives: tentatives, DerniereErreur: code + " " + detail}
	b, _ := json.Marshal(objet)
	return b
}

// expurger : remplacement PAR VALEUR de tout secret de configuration
// (jeton uniquement en v1, aucune découverte dynamique) par [EXPURGE],
// sur toute sous-chaîne exacte (§5.3).
func (c *Client) expurger(s string) string {
	for _, secret := range c.jeton.ValeursSecretes() {
		s = strings.ReplaceAll(s, secret, "[EXPURGE]")
	}
	return s
}

// tronquerRune : coupe à la frontière de rune, suffixe [...], <= max octets.
func tronquerRune(s string, max int) string {
	if len(s) <= max {
		return s
	}
	coupe := s[:max]
	for len(coupe) > 0 && !estFrontiereRune(coupe) {
		coupe = coupe[:len(coupe)-1]
	}
	return coupe + "[...]"
}

func estFrontiereRune(s string) bool {
	if len(s) == 0 {
		return true
	}
	// Le dernier octet ne doit pas être un octet de continuation UTF-8.
	return s[len(s)-1]&0xC0 != 0x80
}
