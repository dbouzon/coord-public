// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package agent : agent d'inférence permanent coord-agent (SPEC-ARCH-HUB-01
// §9 T2, issue #85). Il consomme les DEMANDE déposées par la facade
// (coord.facade.v1) sur le bus COORD Lang, vérifie l'échéance (marge de
// sécurité), appelle LLMBridge (contrat coord.llm.v1) avec un
// Idempotency-Key déterministe, publie le résultat ou un échec à code
// stable, puis traite les résolutions de quarantaine non acquittées à la
// cadence 60 s. Fail-closed : jetons par environnement, hub loopback
// uniquement, aucun secret ni prompt ni réponse intégrale en journal.
package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"coordengine/internal/coordlang"
	"coordengine/pkg/coordclient"
)

// Codes d'échec stables publiés vers la facade (spec §9 T2).
const (
	CodeLLMTimeout           = "LLM_TIMEOUT"
	CodeLLMRateLimit         = "LLM_RATE_LIMIT"
	CodeLLMInvalide          = "LLM_INVALID_RESPONSE"
	CodeLLMIndetermine       = "LLM_INDETERMINE"
	CodeLLMAbandonne         = "LLM_ABANDONNE"
	CodeQuotaDepasse         = "QUOTA_DEPASSE"
	CodeDestinationSuspendue = "DESTINATION_SUSPENDUE"
	CodeDemandeExpiree       = "DEMANDE_EXPIREE"
	CodeAutre                = "AUTRE"
)

// Défauts et bornes (spec §4.6, §9 ; contrat coord.llm.v1 §2).
const (
	defautMission    = "hub-t2"
	defautMaxTokens  = 1000
	maxTokensMax     = 2000
	defautMarge      = 60 * time.Second
	defautCadence    = 60 * time.Second
	defautDelaiHub   = 90 * time.Second
	corpsHubMax      = 1 << 20 // 1 Mo en lecture, défense en profondeur
	acquitDepose     = "deposee"
	acquitNonExecute = "non_executee"
)

// Config : configuration validée en bloc (fail-closed).
type Config struct {
	Adresse       string                       // adresse bus de l'agent, ex. agent@coord-agent
	BusURL        string                       // loopback
	Journal       string                       // journal SDK (JSONL, FS local)
	Etats         string                       // registre d attente (JSON, optionnel)
	Jeton         coordclient.FournisseurJeton // jeton BUS T2
	Transport     coordclient.Transport        // factice (tests)
	ArriveeFacade string                       // adresse bus de la facade (destination des réponses)
	Mission       string                       // étiquette mission de l'en-tête X-Coord-Mission
	Modele        string
	MaxTokens     int
	MargeExpire   time.Duration // marge de sécurité avant expire_at
	Cadence       time.Duration // cadence des notifications (défaut 60 s)
	DelaiHub      time.Duration
	HubURL        string // loopback LLMBridge (si Hub == nil)
	JetonHub      coordclient.FournisseurJeton
	Hub           Hub // injectable ; sinon HubHTTP
	Horloge       func() time.Time
}

// EnTeteMission : parties de l'en-tête X-Coord-Mission (coord.llm.v1 §4.3).
type EnTeteMission struct {
	Mission   string
	Paquet    string
	Empreinte string
	Tentative int
}

// RequeteCompletion : appel /v1/chat/completions vers LLMBridge.
type RequeteCompletion struct {
	EnTete EnTeteMission
	Cle    string // Idempotency-Key, déterministe
	Corps  []byte
}

// Hub : client LLMBridge injectable (HTTP en production, factice en test).
// Une erreur de transport est distincte d'un statut HTTP.
type Hub interface {
	Completion(ctx context.Context, r RequeteCompletion) (int, []byte, error)
	Resultat(ctx context.Context, idAppel string) (int, []byte, error)
	NonAcquittes(ctx context.Context) (int, []byte, error)
	Acquitter(ctx context.Context, idAppel, resultat string) int
}

// HubHTTP : client LLMBridge réel, loopback uniquement, jeton relu à chaque
// appel (rotation possible sans redémarrage, §5.2).
type HubHTTP struct {
	base   string
	jeton  coordclient.FournisseurJeton
	client *http.Client
}

// NouveauHubHTTP : hub réel. Refuse toute URL hors loopback (fail-closed).
func NouveauHubHTTP(base string, jeton coordclient.FournisseurJeton, delai time.Duration) (*HubHTTP, error) {
	u := strings.TrimRight(strings.TrimSpace(base), "/")
	if u == "" {
		return nil, errors.New("URL du hub absente (fail closed)")
	}
	if !strings.HasPrefix(u, "http://127.0.0.1") && !strings.HasPrefix(u, "http://localhost") &&
		!strings.HasPrefix(u, "http://[::1]") {
		return nil, errors.New("hub hors loopback refusé (fail closed)")
	}
	if jeton == nil {
		return nil, errors.New("jeton hub absent (fail closed)")
	}
	if delai <= 0 {
		delai = defautDelaiHub
	}
	return &HubHTTP{base: u, jeton: jeton,
		client: &http.Client{Timeout: delai}}, nil
}

func (h *HubHTTP) faire(ctx context.Context, methode, chemin string, corps []byte,
	r *RequeteCompletion) (int, []byte, error) {
	var lecteur io.Reader
	if corps != nil {
		lecteur = bytes.NewReader(corps)
	}
	req, err := http.NewRequestWithContext(ctx, methode, h.base+chemin, lecteur)
	if err != nil {
		return 0, nil, err
	}
	jeton, err := h.jeton.Jeton()
	if err != nil {
		return 0, nil, fmt.Errorf("jeton hub indisponible : %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+jeton)
	if r != nil {
		req.Header.Set("X-Coord-Mission", fmt.Sprintf("%s,%s,%s,%d",
			r.EnTete.Mission, r.EnTete.Paquet, r.EnTete.Empreinte, r.EnTete.Tentative))
		req.Header.Set("Idempotency-Key", r.Cle)
	}
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rep, err := h.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer rep.Body.Close()
	octets, err := io.ReadAll(io.LimitReader(rep.Body, corpsHubMax))
	if err != nil {
		return 0, nil, err
	}
	return rep.StatusCode, octets, nil
}

// Completion : POST /v1/chat/completions.
func (h *HubHTTP) Completion(ctx context.Context, r RequeteCompletion) (int, []byte, error) {
	return h.faire(ctx, http.MethodPost, "/v1/chat/completions", r.Corps, &r)
}

// Resultat : GET /v1/appels/{id}/resultat.
func (h *HubHTTP) Resultat(ctx context.Context, idAppel string) (int, []byte, error) {
	return h.faire(ctx, http.MethodGet, "/v1/appels/"+idAppel+"/resultat", nil, nil)
}

// NonAcquittes : GET /v1/appels?notifie=false.
func (h *HubHTTP) NonAcquittes(ctx context.Context) (int, []byte, error) {
	return h.faire(ctx, http.MethodGet, "/v1/appels?notifie=false", nil, nil)
}

// Acquitter : POST /v1/appels/{id}/acquitter.
func (h *HubHTTP) Acquitter(ctx context.Context, idAppel, resultat string) int {
	corps, err := json.Marshal(map[string]string{"resultat": resultat})
	if err != nil {
		return 0
	}
	st, _, _ := h.faire(ctx, http.MethodPost,
		"/v1/appels/"+idAppel+"/acquitter", corps, nil)
	return st
}

// demande : charge d'une DEMANDE facade (coord.facade.v1 §3.1).
type demande struct {
	requestID string
	expire    time.Time
	charge    json.RawMessage
}

// appelAttente : appel hub non encore publié (indéterminé, quarantaine).
type appelAttente struct {
	requestID string
	paquetID  string
	empreinte string
	tentative int
}

// Agent : service coord-agent.
type Agent struct {
	cfg       Config
	client    *coordclient.Client
	hub       Hub
	log       *log.Logger
	mu        sync.Mutex
	enAttente map[string]*appelAttente // clé = empreinte_paquet
}

// etatAttente : forme sérialisable (registre disque).
type etatAttente struct {
	RequestID string `json:"request_id"`
	PaquetID  string `json:"paquet_id"`
	Empreinte string `json:"empreinte"`
	Tentative int    `json:"tentative"`
}

// Nouveau : validation en bloc puis construction (fail-closed).
func Nouveau(cfg Config) (*Agent, error) {
	if strings.TrimSpace(cfg.Adresse) == "" || strings.TrimSpace(cfg.BusURL) == "" ||
		strings.TrimSpace(cfg.Journal) == "" || strings.TrimSpace(cfg.ArriveeFacade) == "" ||
		strings.TrimSpace(cfg.Modele) == "" || cfg.Jeton == nil {
		return nil, errors.New("configuration incomplète (fail closed)")
	}
	if cfg.Mission == "" {
		cfg.Mission = defautMission
	}
	if cfg.MaxTokens <= 0 {
		cfg.MaxTokens = defautMaxTokens
	}
	if cfg.MaxTokens > maxTokensMax {
		return nil, fmt.Errorf("max_tokens %d > borne %d", cfg.MaxTokens, maxTokensMax)
	}
	if cfg.MargeExpire <= 0 {
		cfg.MargeExpire = defautMarge
	}
	if cfg.Cadence <= 0 {
		cfg.Cadence = defautCadence
	}
	if cfg.DelaiHub <= 0 {
		cfg.DelaiHub = defautDelaiHub
	}
	if cfg.Horloge == nil {
		cfg.Horloge = time.Now
	}
	hub := cfg.Hub
	if hub == nil {
		h, err := NouveauHubHTTP(cfg.HubURL, cfg.JetonHub, cfg.DelaiHub)
		if err != nil {
			return nil, err
		}
		hub = h
	}
	cl, err := coordclient.NouveauClient(coordclient.Config{
		Adresse: cfg.Adresse, BusURL: cfg.BusURL, Journal: cfg.Journal,
		Jeton: cfg.Jeton, Transport: cfg.Transport,
		Annuaire: coordclient.ConfigAnnuaire{Desactive: true},
	})
	if err != nil {
		return nil, err
	}
	a := &Agent{cfg: cfg, client: cl, hub: hub, enAttente: make(map[string]*appelAttente),
		log: log.New(os.Stderr, "coord-agent ", log.LstdFlags|log.LUTC)}
	if err := a.chargeAttente(); err != nil {
		return nil, fmt.Errorf("registre d attente : %w", err)
	}
	return a, nil
}

// Fermer : libère le client bus.
func (a *Agent) Fermer() error { return a.client.Close() }

// Run : boucle SDK (consommation des DEMANDE) + boucle de notifications.
func (a *Agent) Run(ctx context.Context) error {
	go a.BoucleNotifications(ctx)
	return a.client.Boucle(ctx, a)
}

// OnPaquet : AppAdapter du SDK. Hors DEMANDE = ack sans réponse.
// Une demande non corrélable (request_id absent) est ackée sans réponse :
// la facade ne pourrait pas router un échec sans request_id.
func (a *Agent) OnPaquet(ctx context.Context, p coordclient.PaquetRecu) (*coordlang.Paquet, error) {
	if p.Paquet.Intention != "DEMANDE" {
		return nil, nil
	}
	d, err := analyserDemande(p.Paquet.Payload)
	if err != nil {
		a.log.Printf("WARN demande non corrélable : %v", err)
		return nil, nil
	}
	if !a.maintenant().Before(d.expire.Add(-a.cfg.MargeExpire)) {
		return a.reponseEchec(d.requestID, CodeDemandeExpiree), nil
	}
	return a.appeler(ctx, d, p.Paquet)
}

// analyserDemande : payload DEMANDE -> request_id, expire_at, charge.
func analyserDemande(payload string) (demande, error) {
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return demande{}, errors.New("payload non JSON")
	}
	var d demande
	if raw, ok := m["request_id"]; ok {
		if err := json.Unmarshal(raw, &d.requestID); err != nil || d.requestID == "" {
			return demande{}, errors.New("request_id absent ou invalide")
		}
	} else {
		return demande{}, errors.New("request_id absent")
	}
	var expireStr string
	if raw, ok := m["expire_at"]; ok {
		if err := json.Unmarshal(raw, &expireStr); err != nil {
			return demande{}, errors.New("expire_at invalide")
		}
	} else {
		return demande{}, errors.New("expire_at absent")
	}
	exp, err := time.Parse(time.RFC3339Nano, expireStr)
	if err != nil {
		return demande{}, errors.New("expire_at non RFC3339")
	}
	d.expire = exp
	d.charge = json.RawMessage("null")
	if raw, ok := m["charge"]; ok && len(raw) > 0 {
		d.charge = raw
	}
	return d, nil
}

// appeler : appel hub (tentative courante) puis traitement du verdict.
func (a *Agent) appeler(ctx context.Context, d demande, paq coordlang.Paquet) (*coordlang.Paquet, error) {
	rec := &appelAttente{requestID: d.requestID, paquetID: paq.ID,
		empreinte: paq.Empreinte, tentative: 1}
	return a.tenter(ctx, d, rec)
}

// tenter : un appel hub, verdict mappé en réponse bus ou attente.
func (a *Agent) tenter(ctx context.Context, d demande, rec *appelAttente) (*coordlang.Paquet, error) {
	enTete := EnTeteMission{Mission: a.cfg.Mission, Paquet: rec.paquetID,
		Empreinte: rec.empreinte, Tentative: rec.tentative}
	cle := cleDeterministe(enTete, a.cfg.Modele)
	corps, err := corpsCompletion(a.cfg, d.charge)
	if err != nil {
		return a.reponseEchec(rec.requestID, CodeAutre), nil
	}
	if nerr := a.noter(rec); nerr != nil {
		// Fail-closed : la demande n'est pas durablement enregistrée,
		// aucun appel hub ne part (pas d'inférence non tracée).
		a.log.Printf("WARN demande non enregistrée request=%s : %v", rec.requestID, nerr)
		return a.reponseEchec(rec.requestID, CodeAutre), nil
	}
	statut, reponse, err := a.hub.Completion(ctx, RequeteCompletion{EnTete: enTete, Cle: cle, Corps: corps})
	if err != nil {
		// Transport coupé : l'état réel de l'appel est inconnu ; le hub
		// reçoit une demande idempotente en cas de redélivrance bus.
		a.oublier(rec)
		a.log.Printf("hub injoignable request=%s", rec.requestID)
		return a.reponseEchec(rec.requestID, CodeLLMTimeout), nil
	}
	return a.traiterVerdict(ctx, rec, statut, reponse)
}

// traiterVerdict : statut hub -> réponse bus, échec stable ou attente.
func (a *Agent) traiterVerdict(ctx context.Context, rec *appelAttente, statut int, reponse []byte) (*coordlang.Paquet, error) {
	typ := typeDepuisCorps(reponse)
	switch {
	case statut == http.StatusOK:
		if !reponseValide(reponse) {
			a.oublier(rec)
			return a.reponseEchec(rec.requestID, CodeLLMInvalide), nil
		}
		a.oublier(rec)
		return a.reponseSucces(rec.requestID, reponse), nil
	case statut == http.StatusTooManyRequests && typ == CodeQuotaDepasse:
		a.oublier(rec)
		return a.reponseEchec(rec.requestID, CodeQuotaDepasse), nil
	case statut == http.StatusTooManyRequests && typ == CodeDestinationSuspendue:
		a.oublier(rec)
		return a.reponseEchec(rec.requestID, CodeDestinationSuspendue), nil
	case statut == http.StatusTooManyRequests:
		a.oublier(rec)
		return a.reponseEchec(rec.requestID, CodeLLMRateLimit), nil
	case statut == http.StatusGatewayTimeout && typ == "DELAi_DEPASSE" || typ == "DELAI_DEPASSE":
		// Indéterminé : l'appel est en quarantaine ; la résolution du
		// pilote arrivera par la boucle de notifications. Pas d'échec
		// immédiat (spec §9 T2).
		a.log.Printf("indéterminé request=%s, attente de résolution", rec.requestID)
		return nil, nil
	case statut == http.StatusConflict && typ == "RESULTAT_DISPONIBLE":
		// Rejeu de la même cle sur un appel terminé (redélivrance bus après
		// crash) : le résultat CONSERVÉ est récupéré au magasin chiffré
		// (registre T0), sans nouvel appel amont ni double facturation.
		idAppel := idAppelHub(EnTeteMission{Mission: a.cfg.Mission,
			Paquet: rec.paquetID, Empreinte: rec.empreinte,
			Tentative: rec.tentative}, a.cfg.Modele)
		st, corps, rerr := a.hub.Resultat(ctx, idAppel)
		if rerr != nil || st != http.StatusOK || !reponseValide(corps) {
			a.oublier(rec)
			a.log.Printf("résultat indisponible request=%s : %v", rec.requestID, rerr)
			return a.reponseEchec(rec.requestID, CodeAutre), nil
		}
		a.oublier(rec)
		return a.reponseSucces(rec.requestID, corps), nil
	default:
		a.oublier(rec)
		a.log.Printf("échec hub request=%s statut=%d type=%s", rec.requestID, statut, typ)
		return a.reponseEchec(rec.requestID, CodeAutre), nil
	}
}

// BoucleNotifications : interroge les résolutions non acquittées puis
// acquitte, à la cadence configurée (défaut 60 s, spec §4.6).
func (a *Agent) BoucleNotifications(ctx context.Context) {
	t := time.NewTicker(a.cfg.Cadence)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.TraiterResolutions(ctx); err != nil {
				a.log.Printf("WARN resolutions : %v", err)
			}
		}
	}
}

// TraiterResolutions : un passage de poll des résolutions (§9 T2).
func (a *Agent) TraiterResolutions(ctx context.Context) error {
	statut, corps, err := a.hub.NonAcquittes(ctx)
	if err != nil {
		return fmt.Errorf("poll non acquittés : %w", err)
	}
	if statut != http.StatusOK {
		return fmt.Errorf("poll non acquittés : statut %d", statut)
	}
	var listing struct {
		Appels []struct {
			IdAppel         string `json:"id_appel"`
			Etat            string `json:"etat"`
			EmpreintePaquet string `json:"empreinte_paquet"`
		} `json:"appels"`
	}
	if err := json.Unmarshal(corps, &listing); err != nil {
		return fmt.Errorf("poll non acquittés : %w", err)
	}
	for _, ap := range listing.Appels {
		a.traiterResolution(ctx, ap.IdAppel, ap.Etat, ap.EmpreintePaquet)
	}
	return nil
}

// traiterResolution : une résolution de quarantaine.
func (a *Agent) traiterResolution(ctx context.Context, idAppel, etat, empreinte string) {
	rec := a.chercher(empreinte)
	switch {
	case rec == nil:
		// Empreinte inconnue (redémarrage de l'agent, purge mémoire) :
		// acquittée sans exécution, sans publication (fail-closed).
		a.log.Printf("résolution %s empreinte inconnue : non exécutée", idAppel)
		a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
	case etat == "resolu_consomme":
		a.resoudreConsomme(ctx, rec, idAppel)
	case etat == "resolu_relance":
		a.resoudreRelance(ctx, rec, idAppel)
	case etat == "resolu_abandonne":
		if err := a.publierEchec(ctx, rec.requestID, CodeLLMAbandonne); err != nil {
			a.log.Printf("WARN publication abandon request=%s : %v", rec.requestID, err)
		}
		a.oublier(rec)
		a.hub.Acquitter(ctx, idAppel, acquitDepose)
	default:
		a.log.Printf("état de résolution inconnu %s : %s", idAppel, etat)
		a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
	}
}

// resoudreConsomme : le pilote valide le résultat tel quel.
func (a *Agent) resoudreConsomme(ctx context.Context, rec *appelAttente, idAppel string) {
	statut, corps, err := a.hub.Resultat(ctx, idAppel)
	switch {
	case err != nil:
		a.log.Printf("WARN résultat %s injoignable : %v", idAppel, err)
		a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
		return
	case statut == http.StatusOK && reponseValide(corps):
		if err := a.publierSucces(ctx, rec.requestID, corps); err != nil {
			a.log.Printf("WARN publication request=%s : %v", rec.requestID, err)
			a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
			return
		}
	case statut == http.StatusGone: // RESULTAT_PURGE
		if err := a.publierEchec(ctx, rec.requestID, CodeAutre); err != nil {
			a.log.Printf("WARN publication request=%s : %v", rec.requestID, err)
			a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
			return
		}
	default:
		a.log.Printf("résultat %s inattendu (statut %d) : non exécuté", idAppel, statut)
		a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
		return
	}
	a.oublier(rec)
	a.hub.Acquitter(ctx, idAppel, acquitDepose)
}

// resoudreRelance : le pilote autorise une nouvelle tentative ; elle garde
// la même empreinte (l'autorisation hub est indexée par empreinte).
func (a *Agent) resoudreRelance(ctx context.Context, rec *appelAttente, idAppel string) {
	rec.tentative++
	d := demande{requestID: rec.requestID}
	rep, err := a.tenter(ctx, d, rec)
	switch {
	case err != nil: // échec technique : relance non exécutée
		a.log.Printf("WARN relance request=%s : %v", rec.requestID, err)
		a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
	case rep == nil: // nouvel indéterminé : la quarantaine reprendra
		a.hub.Acquitter(ctx, idAppel, acquitDepose)
	default:
		// Publication d abord ; l acquittement suit l issue réelle
		// (jamais avant, sinon une demande peut être perdue).
		if perr := a.publier(ctx, rep); perr != nil {
			a.log.Printf("WARN publication relance request=%s : %v", rec.requestID, perr)
			a.hub.Acquitter(ctx, idAppel, acquitNonExecute)
			return
		}
		a.hub.Acquitter(ctx, idAppel, acquitDepose)
	}
}

// ---------- publication ----------

// reponseSucces : paquet bus {request_id, reponse} pour la facade.
func (a *Agent) reponseSucces(requestID string, reponse []byte) *coordlang.Paquet {
	payload, err := json.Marshal(map[string]any{
		"request_id": requestID, "reponse": json.RawMessage(reponse)})
	if err != nil {
		return a.reponseEchec(requestID, CodeAutre)
	}
	return &coordlang.Paquet{Arrivee: a.cfg.ArriveeFacade,
		Intention: "CONTRIBUTION", Payload: string(payload)}
}

// reponseEchec : paquet bus {request_id, code_echec} pour la facade.
func (a *Agent) reponseEchec(requestID, code string) *coordlang.Paquet {
	payload, _ := json.Marshal(map[string]string{
		"request_id": requestID, "code_echec": code})
	return &coordlang.Paquet{Arrivee: a.cfg.ArriveeFacade,
		Intention: "CONTRIBUTION", Payload: string(payload)}
}

// publierSucces / publierEchec : dépôt direct (hors OnPaquet, §9 T2).
func (a *Agent) publierSucces(ctx context.Context, requestID string, reponse []byte) error {
	return a.publier(ctx, a.reponseSucces(requestID, reponse))
}

func (a *Agent) publierEchec(ctx context.Context, requestID, code string) error {
	return a.publier(ctx, a.reponseEchec(requestID, code))
}

func (a *Agent) publier(ctx context.Context, p *coordlang.Paquet) error {
	_, err := a.client.Deposer(ctx, "1", p.Intention, p.Arrivee, p.Payload)
	if err != nil {
		return fmt.Errorf("dépôt bus : %w", err)
	}
	return nil
}

// ---------- registre des appels en attente (mémoire + disque) ----------

// noter : enregistre l'appel AVANT l'appel hub ; en cas d'échec de
// persistance, aucune inférence ne part (fail-closed : pas d'appel
// sans demande durablement enregistrée).
func (a *Agent) noter(rec *appelAttente) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.enAttente[rec.empreinte] = rec
	if err := a.persisteAttente(); err != nil {
		delete(a.enAttente, rec.empreinte)
		return fmt.Errorf("persistance attente : %w", err)
	}
	return nil
}

func (a *Agent) chercher(empreinte string) *appelAttente {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.enAttente[empreinte]
}

func (a *Agent) oublier(rec *appelAttente) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.enAttente, rec.empreinte)
	if err := a.persisteAttente(); err != nil {
		// Conservateur : l'entrée reste sur disque ; au pire une
		// notification de résolution inconnue sera acquittée non_executee.
		a.log.Printf("WARN persistance attente : %v", err)
	}
}

// persisteAttente : écriture atomique (temp + rename, 0600), sous verrou.
// L'erreur est REMONTÉE : l'appelant décide (fail-closed avant l'appel hub,
// conservateur à la suppression). Le fichier est un point de reprise.
func (a *Agent) persisteAttente() error {
	if a.cfg.Etats == "" {
		return nil
	}
	etat := make(map[string]etatAttente, len(a.enAttente))
	for k, rec := range a.enAttente {
		etat[k] = etatAttente{RequestID: rec.requestID, PaquetID: rec.paquetID,
			Empreinte: rec.empreinte, Tentative: rec.tentative}
	}
	b, err := json.Marshal(etat)
	if err != nil {
		return fmt.Errorf("sérialisation : %w", err)
	}
	tmp := a.cfg.Etats + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("écriture %s : %w", tmp, err)
	}
	if err := os.Rename(tmp, a.cfg.Etats); err != nil {
		return fmt.Errorf("remplacement %s : %w", a.cfg.Etats, err)
	}
	return nil
}

// chargeAttente : recharge le registre au démarrage (absence = vide).
func (a *Agent) chargeAttente() error {
	if a.cfg.Etats == "" {
		return nil
	}
	b, err := os.ReadFile(a.cfg.Etats)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var etat map[string]etatAttente
	if err := json.Unmarshal(b, &etat); err != nil {
		return fmt.Errorf("registre %s invalide : %w", a.cfg.Etats, err)
	}
	for _, e := range etat {
		a.enAttente[e.Empreinte] = &appelAttente{requestID: e.RequestID,
			paquetID: e.PaquetID, empreinte: e.Empreinte, tentative: e.Tentative}
	}
	return nil
}

func (a *Agent) maintenant() time.Time { return a.cfg.Horloge() }

// ---------- helpers purs ----------

// cleDeterministe : Idempotency-Key = SHA-256 hex(mission|paquet|empreinte|
// modele|tentative) (spec §4.3 : identique pour un même appel rejoué).
func cleDeterministe(e EnTeteMission, modele string) string {
	h := sha256.Sum256([]byte(e.Mission + "|" + e.Paquet + "|" + e.Empreinte +
		"|" + modele + "|" + fmt.Sprintf("%d", e.Tentative)))
	return hex.EncodeToString(h[:])
}

// idAppelHub : SHA-256 hex(mission|paquet|empreinte|destination|modele|
// tentative), formule du registre T0 (coord.llm.v1). Destination =
// premier segment du modele + / (liste fermée de prefixes du hub).
func idAppelHub(e EnTeteMission, modele string) string {
	destination := modele
	if i := strings.Index(modele, "/"); i >= 0 {
		destination = modele[:i+1]
	}
	h := sha256.Sum256([]byte(e.Mission + "|" + e.Paquet + "|" + e.Empreinte +
		"|" + destination + "|" + modele + "|" + fmt.Sprintf("%d", e.Tentative)))
	return hex.EncodeToString(h[:])
}

// corpsCompletion : corps coord.llm.v1 {model, messages, max_tokens}.
func corpsCompletion(cfg Config, charge json.RawMessage) ([]byte, error) {
	if len(charge) == 0 {
		charge = json.RawMessage("null")
	}
	return json.Marshal(map[string]any{
		"model": cfg.Modele,
		"messages": []map[string]string{
			{"role": "user", "content": string(charge)}},
		"max_tokens": cfg.MaxTokens,
	})
}

// reponseValide : le corps hub doit exposer choices[0].message.content non
// vide (spec §9 T2 : LLM_INVALID_RESPONSE sinon).
func reponseValide(corps []byte) bool {
	var r struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(corps, &r); err != nil {
		return false
	}
	return len(r.Choices) > 0 && strings.TrimSpace(r.Choices[0].Message.Content) != ""
}

// typeDepuisCorps : champ type d'une erreur hub coord.llm.v1, au format
// réel (error.type imbriqué) ; la racine reste acceptée en compatibilité.
func typeDepuisCorps(corps []byte) string {
	var e struct {
		Erreur struct {
			Type string `json:"type"`
		} `json:"error"`
	}
	if json.Unmarshal(corps, &e) == nil && e.Erreur.Type != "" {
		return e.Erreur.Type
	}
	var m map[string]string
	if json.Unmarshal(corps, &m) != nil {
		return ""
	}
	return m["type"]
}
