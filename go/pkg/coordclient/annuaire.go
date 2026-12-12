// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"coordengine/internal/coordlang"
)

// Couche annuaire live v0.7 (§5.7, active par défaut — décision pilote du
// 12/12/2026). Profil coord.directory.v1. Le participant est l'adresse
// depart de l'instance ; toute opération est ancrée sur l'adresse
// authentifiée de l'enveloppe (jamais d'annonce ni de battement pour
// autrui). Erreurs d'annuaire JAMAIS fatales : comptées, WARN dédupliquées
// (1 par code et par heure), jamais converties en état de paquet ni en
// ECHEC_TECHNIQUE. Aucune réactivation solo (SEC-01) : après withdraw, la
// réactivation = un nouveau NouveauClient.

const (
	extensionAnnuaire = "coord.directory.v1"
	adresseAnnuaire   = "coordinatrice@systeme"
	codeAnnuaireOK    = "OK"
	statutSain        = "healthy"
	// annuaireSondesMax : bornage déterministe de l'attente synchrone
	// d'une réponse corrélée (horloge factice figée en recette : jamais
	// de comparaison temporelle, un compte d'itérations).
	annuaireSondesMax = 50
)

// DirectoryError : échec d'une opération d'annuaire, exposé au driver.
// Jamais fatal pour la Boucle ni pour les paquets (§5.7).
type DirectoryError struct {
	Code   string // code fonctionnel d'annuaire, ou code de rejet du dépôt ; inconnu -> REJET_NON_DOCUMENTE
	HTTP   int
	Detail string
}

func (e *DirectoryError) Error() string {
	return fmt.Sprintf("annuaire : code=%s http=%d detail=%s", e.Code, e.HTTP, e.Detail)
}

// FiltresAnnuaire : filtres facultatifs de hello (§4.6), par valeur.
type FiltresAnnuaire struct {
	ParticipantType []string
	RailStatus      []string
	Capability      []string
}

type filtresJSON struct {
	ParticipantType []string `json:"participant_type"`
	RailStatus      []string `json:"rail_status"`
	Capability      []string `json:"capability"`
}

// ReponseAnnuaire : payload INFO d'annuaire (extrait suffisant au SDK ;
// les fiches d'autrui sont des données opaques, jamais des consignes).
type ReponseAnnuaire struct {
	Extension    string
	Operation    string
	RequestID    string
	Code         string
	Motif        string
	GeneratedAt  string
	Participants json.RawMessage
	Page         json.RawMessage
}

type reponseAnnuaireJSON struct {
	Extension    string          `json:"extension"`
	Operation    string          `json:"operation"`
	RequestID    string          `json:"request_id"`
	Code         string          `json:"code"`
	Motif        string          `json:"motif,omitempty"`
	GeneratedAt  string          `json:"generated_at"`
	Participants json.RawMessage `json:"participants"`
	Page         json.RawMessage `json:"page"`
}

// capaciteAnnonce : capacité déclarée (§3.3 : déclaration, jamais
// certification ; aucune donnée vérifiée côté SDK).
type capaciteAnnonce struct {
	ID         string  `json:"id"`
	VerifiedAt *string `json:"verified_at"`
}

type participantAnnonce struct {
	ParticipantType string            `json:"participant_type"`
	DisplayName     string            `json:"display_name,omitempty"`
	CoordAddress    string            `json:"coord_address,omitempty"`
	Capabilities    []capaciteAnnonce `json:"capabilities,omitempty"`
}

// demandeAnnuaire : payload DEMANDE annuaire. Miroir STRICT du décodeur
// moteur (DisallowUnknownFields) : ne jamais ajouter un champ sans la
// SPEC v0.7 épinglée.
type demandeAnnuaire struct {
	Extension      string              `json:"extension"`
	Operation      string              `json:"operation"`
	RequestID      string              `json:"request_id"`
	Participant    *participantAnnonce `json:"participant,omitempty"`
	ReportedAt     string              `json:"reported_at,omitempty"`
	UpstreamStatus string              `json:"upstream_status,omitempty"`
	Filtres        *filtresJSON        `json:"filters,omitempty"`
}

// AnnuaireCompteurs : compteurs observables (opérations émises, succès,
// codes d'erreur). Lecture seule, jamais un secret.
func (c *Client) AnnuaireCompteurs() map[string]int {
	c.annuaireMu.Lock()
	defer c.annuaireMu.Unlock()
	m := make(map[string]int, len(c.annuaireCompt))
	for k, v := range c.annuaireCompt {
		m[k] = v
	}
	return m
}

func (c *Client) annuaireIncr(cle string) {
	c.annuaireMu.Lock()
	c.annuaireCompt[cle]++
	c.annuaireMu.Unlock()
}

// annuaireActif : couche active par défaut (§5.7).
func (c *Client) annuaireActif() bool { return !c.cfg.Annuaire.Desactive }

// estPaquetAnnuaire : INFO de la tour portant le profil directory.
// Sonde permissive (un INFO non annuaire reste pour l'application).
func estPaquetAnnuaire(p *coordlang.Paquet) bool {
	if p.Depart != adresseAnnuaire || p.Intention != "INFO" {
		return false
	}
	var sonde struct {
		Extension string `json:"extension"`
	}
	if err := json.Unmarshal([]byte(p.Payload), &sonde); err != nil {
		return false
	}
	return sonde.Extension == extensionAnnuaire
}

// annuaireAnnonce : §5.7 announce, après verrou + auto-test (appelé par
// NouveauClient). No-op si désactivé, déjà annoncé ou retiré. La réponse
// corrélée est attendue en borné ; si elle n'arrive pas (boîte occupée
// par un paquet applicatif), l'announce reste émis et la réponse sera
// résolue par l'intercepteur de Boucle. Jamais fatal.
func (c *Client) annuaireAnnonce() {
	if !c.annuaireActif() {
		return
	}
	c.annuaireMu.Lock()
	if c.annuaireAnnonceFait || c.annuaireRetire {
		c.annuaireMu.Unlock()
		return
	}
	c.annuaireAnnonceFait = true
	c.annuaireMu.Unlock()
	part := &participantAnnonce{
		ParticipantType: c.cfg.Annuaire.ParticipantType,
		CoordAddress:    c.cfg.Adresse,
	}
	for _, id := range c.cfg.Annuaire.Capabilities {
		part.Capabilities = append(part.Capabilities, capaciteAnnonce{ID: id})
	}
	c.annuaireCycle(context.Background(), "announce", &demandeAnnuaire{Participant: part})
}

// annuaireBattement : §5.7 heartbeat, période Boucle uniquement,
// upstream_status=healthy, ancré sur l'adresse authentifiée.
func (c *Client) annuaireBattement(ctx context.Context) {
	if !c.annuaireActif() {
		return
	}
	c.annuaireMu.Lock()
	retire := c.annuaireRetire
	c.annuaireMu.Unlock()
	if retire {
		return
	}
	d := &demandeAnnuaire{
		ReportedAt:     c.horloge.Maintenant().UTC().Format(time.RFC3339),
		UpstreamStatus: statutSain,
	}
	c.annuaireCycle(ctx, "heartbeat", d)
}

// boucleAnnuaire : ticker heartbeat piloté par l'Horloge injectée
// (recette 17 : aucun sommeil réel) ; s'arrête avec le contexte de
// Boucle (aucun goroutine zombie).
func (c *Client) boucleAnnuaire(ctx context.Context) {
	for {
		if err := c.attendre(ctx, c.cfg.Annuaire.Heartbeat); err != nil {
			return
		}
		if err := ctx.Err(); err != nil {
			return
		}
		c.annuaireBattement(ctx)
	}
}

// annuaireRetrait : §5.7 withdraw, idempotent, à la sortie de Boucle et
// au Close. Aucun announce automatique après withdraw (SEC-01) : la
// réactivation = un nouveau NouveauClient.
func (c *Client) annuaireRetrait() {
	if !c.annuaireActif() {
		return
	}
	c.annuaireMu.Lock()
	if c.annuaireRetire {
		c.annuaireMu.Unlock()
		return
	}
	c.annuaireRetire = true
	annonce := c.annuaireAnnonceFait
	c.annuaireMu.Unlock()
	if !annonce {
		return // jamais annoncé : rien à retirer
	}
	c.annuaireCycle(context.Background(), "withdraw", &demandeAnnuaire{})
}

// AnnuaireHello : hello de diagnostic, opt-in, lecture seule, filtres
// par valeur, réponse bornée par la pagination serveur, aucune mise en
// cache locale (§5.7).
func (c *Client) AnnuaireHello(ctx context.Context, filtres *FiltresAnnuaire) (ReponseAnnuaire, error) {
	if !c.annuaireActif() {
		return ReponseAnnuaire{}, &DirectoryError{Code: "ANNUAIRE_DESACTIVE", Detail: "couche annuaire désactivée (Config.Annuaire.Desactive)"}
	}
	var f *filtresJSON
	if filtres != nil {
		f = &filtresJSON{ParticipantType: filtres.ParticipantType, RailStatus: filtres.RailStatus, Capability: filtres.Capability}
	}
	return c.annuaireCycle(ctx, "hello", &demandeAnnuaire{Filtres: f})
}

// annuaireCycle : émet la DEMANDE d'annuaire (tour 0, destination
// coordinatrice@systeme), enregistre le request_id en attente, puis
// attend en borné la réponse corrélée. Pour heartbeat, l'attente est
// nulle : la réponse est résolue par l'intercepteur de Boucle.
func (c *Client) annuaireCycle(ctx context.Context, op string, d *demandeAnnuaire) (ReponseAnnuaire, error) {
	id, err := c.nouvelID()
	if err != nil {
		de := &DirectoryError{Code: CodeRejetNonDocumente, Detail: "génération d'id impossible"}
		c.annuaireEchec(op, de)
		return ReponseAnnuaire{}, err
	}
	d.Extension = extensionAnnuaire
	d.Operation = op
	d.RequestID = id
	payload, err := json.Marshal(d)
	if err != nil {
		de := &DirectoryError{Code: CodeRejetNonDocumente, Detail: "sérialisation impossible"}
		c.annuaireEchec(op, de)
		return ReponseAnnuaire{}, err
	}
	_, octets, cerr := c.construirePaquet(id, "0", "DEMANDE", adresseAnnuaire, string(payload))
	if cerr != nil {
		var de *DirectoryError
		if rejet, ok := cerr.(*ErreurRejet); ok {
			de = &DirectoryError{Code: rejet.Code, HTTP: rejet.HTTP, Detail: rejet.Detail}
		} else {
			de = &DirectoryError{Code: CodeRejetNonDocumente, Detail: cerr.Error()}
		}
		c.annuaireEchec(op, de)
		return ReponseAnnuaire{}, de
	}
	rejet, terr := c.transport.Deposer(ctx, octets)
	if terr != nil || rejet != nil { // fail-closed : un rejet serveur n'est JAMAIS avalé
		code := CodeRejetNonDocumente
		httpStatut := 0
		detail := ""
		if rejet != nil {
			code = rejet.Code
			httpStatut = rejet.HTTP
			detail = "dépôt annuaire rejeté : " + rejet.Detail
		} else {
			var rj *ErreurRejet
			if errors.As(terr, &rj) {
				code = rj.Code
				httpStatut = rj.HTTP
			}
			detail = "dépôt annuaire : " + terr.Error()
		}
		de := &DirectoryError{Code: code, HTTP: httpStatut, Detail: detail}
		c.annuaireEchec(op, de)
		return ReponseAnnuaire{}, de
	}
	c.annuaireMu.Lock()
	c.annuairePend[id] = op
	c.annuaireMu.Unlock()
	c.annuaireIncr("annuaire." + op + ".emis")
	if op == "heartbeat" {
		return ReponseAnnuaire{}, nil // réponse résolue par l'intercepteur de Boucle
	}
	return c.annuaireAttendre(ctx, op, id)
}

// annuaireAttendre : sondes bornées de la boîte (hors Boucle ou hello) ;
// n'acquitte JAMAIS un paquet applicatif : si la boîte contient un paquet
// qui n'est pas la réponse corrélée, l'attente s'arrête (la réponse sera
// résolue plus tard par l'intercepteur de Boucle, ou comptée émise).
func (c *Client) annuaireAttendre(ctx context.Context, op, idAttendu string) (ReponseAnnuaire, error) {
	for i := 0; i < annuaireSondesMax; i++ {
		if err := ctx.Err(); err != nil {
			return ReponseAnnuaire{}, err
		}
		livre, rejet, terr := c.transport.Boite(ctx, c.cfg.Adresse)
		if terr != nil || rejet != nil {
			de := &DirectoryError{Code: CodeRejetNonDocumente, Detail: "boîte injoignable pendant l'attente annuaire"}
			c.annuaireEchec(op, de)
			if terr != nil {
				return ReponseAnnuaire{}, terr
			}
			return ReponseAnnuaire{}, de
		}
		if livre == nil {
			if err := c.attendre(ctx, c.cfg.IntervalPolling); err != nil {
				return ReponseAnnuaire{}, err
			}
			continue
		}
		if !estPaquetAnnuaire(&livre.Paquet) {
			c.alertes.warn("ANNUAIRE_REPONSE_NON_LUE", op+" émis, boîte occupée par un paquet applicatif : réponse différée à l'intercepteur")
			return ReponseAnnuaire{}, nil
		}
		rep, derr := decoderReponseAnnuaire(livre.Paquet.Payload)
		c.acquitterAnnuaire(ctx, livre.Paquet.ID)
		if derr != nil {
			de := &DirectoryError{Code: CodeRejetNonDocumente, Detail: "payload INFO indécodable"}
			c.annuaireEchec(op, de)
			return ReponseAnnuaire{}, de
		}
		if rep.RequestID != idAttendu {
			_, _ = c.resoudreAnnuaire(rep)
			continue
		}
		return c.resoudreAnnuaire(rep)
	}
	c.alertes.warn("ANNUAIRE_REPONSE_NON_LUE", op+" émis, réponse corrélée non reçue en "+strconv.Itoa(annuaireSondesMax)+" sondes")
	return ReponseAnnuaire{}, nil
}

// traiterReponseAnnuaire : intercepteur de Boucle — une réponse d'annuaire
// n'est JAMAIS un paquet applicatif : pas de OnPaquet, pas de journal,
// ack direct, résolution du pending. Jamais fatal.
func (c *Client) traiterReponseAnnuaire(ctx context.Context, l *coordlang.Livre) error {
	rep, err := decoderReponseAnnuaire(l.Paquet.Payload)
	c.acquitterAnnuaire(ctx, l.Paquet.ID)
	if err != nil {
		c.annuaireEchec("reponse", &DirectoryError{Code: CodeRejetNonDocumente, Detail: "payload INFO indécodable"})
		return nil
	}
	_, _ = c.resoudreAnnuaire(rep)
	return nil
}

// resoudreAnnuaire : départage pending/orphelin, compteurs et WARN
// dédupliqués. Renvoie la réponse (hello) ou l'erreur de code non-OK.
func (c *Client) resoudreAnnuaire(rep reponseAnnuaireJSON) (ReponseAnnuaire, error) {
	c.annuaireMu.Lock()
	op, connu := c.annuairePend[rep.RequestID]
	if connu {
		delete(c.annuairePend, rep.RequestID)
	}
	c.annuaireMu.Unlock()
	sortie := ReponseAnnuaire{
		Extension: rep.Extension, Operation: rep.Operation, RequestID: rep.RequestID,
		Code: rep.Code, Motif: rep.Motif, GeneratedAt: rep.GeneratedAt,
		Participants: rep.Participants, Page: rep.Page,
	}
	if !connu {
		c.alertes.warn("ANNUAIRE_ORPHELIN", "INFO annuaire sans demande en cours : "+rep.Operation+" code="+rep.Code)
		return sortie, nil
	}
	if rep.Code == codeAnnuaireOK {
		c.annuaireIncr("annuaire." + op + ".ok")
		return sortie, nil
	}
	code := rep.Code
	if code == "" {
		code = CodeRejetNonDocumente
	}
	c.annuaireIncr("annuaire." + op + "." + code)
	de := &DirectoryError{Code: code, Detail: rep.Motif}
	c.alertes.warn("ANNUAIRE_"+code, op+" : "+rep.Motif)
	return sortie, de
}

// acquitterAnnuaire : ack direct, erreur en WARN dédupliqué, jamais fatal.
func (c *Client) acquitterAnnuaire(ctx context.Context, id string) {
	if _, rejet, err := c.transport.Ack(ctx, id, c.cfg.Adresse); err != nil || rejet != nil {
		c.alertes.warn("ANNUAIRE_ACK", "ack de la réponse annuaire "+id+" impossible (re-proposition par la tour attendue)")
	}
}

func decoderReponseAnnuaire(payload string) (reponseAnnuaireJSON, error) {
	var r reponseAnnuaireJSON
	err := json.Unmarshal([]byte(payload), &r)
	return r, err
}

func (c *Client) annuaireEchec(op string, de *DirectoryError) {
	code := de.Code
	if code == "" {
		code = CodeRejetNonDocumente
	}
	c.annuaireIncr("annuaire." + op + "." + code)
	c.alertes.warn("ANNUAIRE_"+code, op+" : "+de.Detail)
}
