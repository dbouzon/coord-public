// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package facade : facade interne coord.facade.v1 (SPEC-ARCH-HUB-01 T1,
// issue #84). Elle raccorde le serveur MCP (vps-mcp) au bus COORD Lang :
// routes POST /demandes, GET /demandes/{id}/reponse, GET /demandes/{id}/etat.
//
// Contrat figé docs/contrats/coord.facade.v1.md : jeton de facade DISTINCT
// du jeton bus et des jetons LLMBridge, identité mappée côté serveur,
// limitation de débit 20 dépôts/min/identité + file bornée 100, corps
// <= 64 Ko, Idempotency-Key (empreinte SHA-256), expire_at fixé par la
// facade, erreurs bornées et expurgées. Loopback uniquement.
package facade

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/google/uuid"

	"coordengine/internal/coordlang"
	"coordengine/pkg/coordclient"
)

// Bornes du contrat coord.facade.v1 (§2, §3.1, §5).
const (
	TailleMaxCorps  = 64 << 10 // 64 Ko
	CleIdempMax     = 128
	DepotsParMinute = 20
	FileMax         = 100
)

// États d'une demande (§3.3).
const (
	EtatRecue        = "recue"
	EtatDeposeeBus   = "deposee_bus"
	EtatEnTraitement = "en_traitement"
	EtatTerminee     = "terminee"
	EtatEchec        = "echec"
	EtatExpiree      = "expiree"
)

// Codes d'erreur stables (§6).
const (
	CodeJetonInvalide       = "JETON_INVALIDE"
	CodeCorpsInvalide       = "CORPS_INVALIDE"
	CodeIdempotencyConflict = "IDEMPOTENCY_CONFLICT"
	CodeRateLimiteFacade    = "RATE_LIMITE_FACADE"
	CodeBusIndisponible     = "BUS_INDISPONIBLE"
)

// Defauts.
const (
	defautExpireDelai = 10 * time.Minute
	defautTour        = "1"
	defautIntention   = "DEMANDE"
	retentionIdemp    = 30 * 24 * time.Hour // §5 : rétention 30 jours
)

// IdentiteFacade : un jeton de facade identifie un participant unique,
// validé côté serveur (§1). Le client ne choisit jamais son identité.
type IdentiteFacade struct {
	ID       string `Json:"id"`        // identité appelante (ex. vps-mcp)
	JetonEnv string `Json:"jeton_env"` // variable d'environnement du jeton
}

// Config : configuration de la facade (validée en bloc, fail-closed).
type Config struct {
	Adresse     string // adresse bus de la facade, ex. facade@coord-connectd
	BusURL      string
	Journal     string // journal SDK (JSONL, FS local)
	DB          string // chemin SQLite de la facade
	ArriveeT2   string // adresse de destination des demandes (agent T2)
	Tour        string // défaut 1
	Intention   string // défaut DEMANDE
	ExpireDelai time.Duration
	Jeton       coordclient.FournisseurJeton // jeton BUS de la facade
	Transport   coordclient.Transport        // optionnel : factice (tests)
	Identites   []IdentiteFacade             // >= 1, sinon NON_EXECUTE
}

// Facade : service facade coord.facade.v1.
type Facade struct {
	cfg    Config
	client *coordclient.Client
	db     *sql.DB
	jetons map[string]string // valeur jeton -> identité
	mu     sync.Mutex
	log    *log.Logger
}

// chargerIdentites : résout les jetons depuis l'environnement, fail-closed.
func chargerIdentites(ids []IdentiteFacade) (map[string]string, error) {
	if len(ids) == 0 {
		return nil, errors.New("aucune identité configurée (fail closed)")
	}
	m := make(map[string]string, len(ids))
	for _, i := range ids {
		if strings.TrimSpace(i.ID) == "" || strings.TrimSpace(i.JetonEnv) == "" {
			return nil, errors.New("identité incomplète (id/jeton_env vide)")
		}
		v, ok := os.LookupEnv(i.JetonEnv)
		if !ok || strings.TrimSpace(v) == "" || len(strings.TrimSpace(v)) < 8 {
			return nil, fmt.Errorf("jeton facade de %s absent ou trop court (%s, fail closed)",
				i.ID, i.JetonEnv)
		}
		m[strings.TrimSpace(v)] = i.ID
	}
	return m, nil
}

// Nouvelle : ouvre le magasin SQLite et le client bus, valide tout.
func Nouvelle(cfg Config) (*Facade, error) {
	if strings.TrimSpace(cfg.Adresse) == "" {
		return nil, errors.New("adresse bus de la facade vide")
	}
	if strings.TrimSpace(cfg.BusURL) == "" {
		return nil, errors.New("URL du bus vide")
	}
	if strings.TrimSpace(cfg.Journal) == "" {
		return nil, errors.New("chemin du journal vide")
	}
	if strings.TrimSpace(cfg.DB) == "" {
		return nil, errors.New("chemin de la base SQLite vide")
	}
	if strings.TrimSpace(cfg.ArriveeT2) == "" {
		return nil, errors.New("adresse de destination (agent T2) vide")
	}
	if cfg.ExpireDelai <= 0 {
		cfg.ExpireDelai = defautExpireDelai
	}
	if strings.TrimSpace(cfg.Tour) == "" {
		cfg.Tour = defautTour
	}
	if strings.TrimSpace(cfg.Intention) == "" {
		cfg.Intention = defautIntention
	}
	jetons, err := chargerIdentites(cfg.Identites)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", cfg.DB+"?_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)")
	if err != nil {
		return nil, fmt.Errorf("ouverture SQLite : %w", err)
	}
	if err := migrer(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("migration SQLite : %w", err)
	}
	f := &Facade{cfg: cfg, db: db, jetons: jetons,
		log: log.New(os.Stderr, "[coord-connectd] ", log.LstdFlags)}
	ccfg := coordclient.Config{
		Adresse:         cfg.Adresse,
		BusURL:          cfg.BusURL,
		Journal:         cfg.Journal,
		Jeton:           cfg.Jeton,
		Transport:       cfg.Transport,
		IntervalPolling: time.Second,
		// L'annuaire live n'est pas requis par coord.facade.v1 ; la
		// facade reste un simple déposant/récepteur (activation = T3).
		Annuaire: coordclient.ConfigAnnuaire{Desactive: true},
	}
	c, err := coordclient.NouveauClient(ccfg)
	if err != nil {
		db.Close()
		return nil, err
	}
	f.client = c
	return f, nil
}

// migrer : schéma minimal, idempotent.
func migrer(db *sql.DB) error {
	schema := `CREATE TABLE IF NOT EXISTS demandes (
  request_id TEXT PRIMARY KEY,
  identite    TEXT NOT NULL,
  empreinte   TEXT NOT NULL,
  expire_at   INTEGER NOT NULL,
  etat        TEXT NOT NULL,
  code_echec  TEXT,
  reponse     TEXT,
  paquet_id   TEXT,
  horodatage  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_demandes_identite ON demandes(identite);
CREATE TABLE IF NOT EXISTS idempotence (
  cle        TEXT NOT NULL,
  identite   TEXT NOT NULL,
  empreinte  TEXT NOT NULL,
  request_id TEXT NOT NULL,
  horodatage INTEGER NOT NULL,
  PRIMARY KEY (cle, identite)
);
CREATE TABLE IF NOT EXISTS depots (
  identite   TEXT NOT NULL,
  horodatage INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_depots_fenetre ON depots(identite, horodatage);
`
	_, err := db.Exec(schema)
	return err
}

// Fermer : arrêt propre.
func (f *Facade) Fermer() {
	f.client.Close()
	f.db.Close()
}

// Run : boucle SDK (réception des réponses bus) + serveur HTTP loopback.
// Bloquant jusqu'à l'arrêt du contexte.
func (f *Facade) Run(ctx context.Context) error {
	return f.RunEcoute(ctx, "127.0.0.1:0")
}

// RunEcoute : boucle SDK (reception des reponses bus) + serveur HTTP sur
// l adresse donnee (loopback uniquement, verifie par l appelant).
// Bloquant jusqu a l arret du contexte.
func (f *Facade) RunEcoute(ctx context.Context, adresse string) error {
	if adresse == "" {
		adresse = "127.0.0.1:0"
	}
	ln, nerr := net.Listen("tcp", adresse)
	if nerr != nil {
		return nerr
	}
	defer ln.Close()
	srv := &http.Server{Handler: f.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		srv.Close()
	}()
	errBus := make(chan error, 1)
	go func() { errBus <- f.client.Boucle(ctx, f) }()
	err := srv.Serve(ln)
	if errors.Is(err, http.ErrServerClosed) {
		err = nil
	}
	if berr := <-errBus; berr != nil && !errors.Is(berr, context.Canceled) && err == nil {
		err = berr
	}
	return err
}

// Handler : routes coord.facade.v1 (testable hors Run).
func (f *Facade) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /demandes", f.deposerDemande)
	mux.HandleFunc("GET /demandes/{id}/reponse", f.lireReponse)
	mux.HandleFunc("GET /demandes/{id}/etat", f.lireEtat)
	return mux
}

// authentifier : jeton Bearer -> identité, comparaison à temps constant
// sur l'ensemble des jetons (§1). 401 JETON_INVALIDE sinon.
func (f *Facade) authentifier(r *http.Request) (string, bool) {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	const pfx = "Bearer "
	if len(h) <= len(pfx) || !strings.EqualFold(h[:len(pfx)], pfx) {
		return "", false
	}
	tok := strings.TrimSpace(h[len(pfx):])
	var ident string
	for jeton, id := range f.jetons {
		if subtle.ConstantTimeCompare([]byte(tok), []byte(jeton)) == 1 {
			ident = id
			break
		}
	}
	return ident, ident != ""
}

// ecrireErreur : erreur bornée et expurgée (§6).
func (f *Facade) ecrireErreur(w http.ResponseWriter, statut int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statut)
	json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{"type": code, "message": expurger(message)},
	})
}

// expurger : jamais de jeton ni de corps dans les messages d'erreur.
func expurger(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > 200 {
		s = s[:200] + "..."
	}
	return s
}

// deposerDemande : POST /demandes (§3.1).
func (f *Facade) deposerDemande(w http.ResponseWriter, r *http.Request) {
	identite, ok := f.authentifier(r)
	if !ok {
		f.ecrireErreur(w, 401, CodeJetonInvalide, "jeton Bearer de facade requis (fail closed)")
		return
	}
	if ct := r.Header.Get("Content-Type"); ct != "" && !strings.Contains(ct, "application/json") {
		f.ecrireErreur(w, 400, CodeCorpsInvalide, "Content-Type application/json requis")
		return
	}
	corps, err := io.ReadAll(http.MaxBytesReader(w, r.Body, TailleMaxCorps))
	if err != nil {
		f.ecrireErreur(w, 400, CodeCorpsInvalide, "corps > 64 Ko ou illisible")
		return
	}
	cle := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if cle == "" || len(cle) > CleIdempMax {
		f.ecrireErreur(w, 400, CodeCorpsInvalide, "Idempotency-Key requis (<= 128)")
		return
	}
	var demande map[string]json.RawMessage
	if err := json.Unmarshal(corps, &demande); err != nil {
		f.ecrireErreur(w, 400, CodeCorpsInvalide, "corps JSON invalide")
		return
	}
	// Champs d'identité/role/tour/destination fournis par le client :
	// ignorés (§1), jamais recopiés dans le paquet déposé.
	var typeDemande string
	if raw, present := demande["type_demande"]; present {
		if err := json.Unmarshal(raw, &typeDemande); err != nil ||
			strings.TrimSpace(typeDemande) == "" || len(typeDemande) > 64 {
			f.ecrireErreur(w, 400, CodeCorpsInvalide, "type_demande requis (chaîne <= 64)")
			return
		}
	} else {
		f.ecrireErreur(w, 400, CodeCorpsInvalide, "type_demande requis")
		return
	}
	charge, present := demande["charge"]
	if present && len(charge) > 32<<10 {
		f.ecrireErreur(w, 400, CodeCorpsInvalide, "charge utile > 32 Ko")
		return
	}
	maintenant := time.Now().UTC()
	// Rate limit : 20 dépôts/min/identité, AVANT tout dépôt bus (§2).
	if retry, ok := f.limiteDepots(identite, maintenant); !ok {
		w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
		f.ecrireErreur(w, 429, CodeRateLimiteFacade,
			"limite de 20 dépôts/min atteinte pour cette identité")
		return
	}
	// File bornée : 100 requêtes actives par émetteur (§2).
	if plein, _ := f.filePleine(identite); plein {
		w.Header().Set("Retry-After", "60")
		f.ecrireErreur(w, 429, CodeRateLimiteFacade,
			"file bornée (100) atteinte pour cette identité")
		return
	}
	// Idempotence (§5).
	somme := sha256.Sum256(corps)
	empreinte := hex.EncodeToString(somme[:])
	requestID, conflit, err := f.idempotence(cle, identite, empreinte, maintenant)
	if err != nil {
		f.ecrireErreur(w, 503, CodeBusIndisponible, "magasin indisponible")
		return
	}
	if conflit {
		f.ecrireErreur(w, 409, CodeIdempotencyConflict,
			"même Idempotency-Key avec un corps différent")
		return
	}
	if requestID != "" { // redélivrance : même 202, aucun nouveau dépôt
		f.ecrireDemande(w, requestID, cle)
		return
	}
	// Nouvelle demande : expire_at fixé par la facade (§3.1).
	requestID = nouvelID()
	expire := maintenant.Add(f.cfg.ExpireDelai)
	if err := f.creerDemande(requestID, cle, identite, empreinte, expire); err != nil {
		f.ecrireErreur(w, 503, CodeBusIndisponible, "magasin indisponible")
		return
	}
	payload, err := json.Marshal(map[string]any{
		"request_id":   requestID,
		"type_demande": typeDemande,
		"expire_at":    expire.Format(time.RFC3339Nano),
		"charge":       json.RawMessage(orNull(charge)),
	})
	if err != nil {
		f.ecrireErreur(w, 500, CodeBusIndisponible, "sérialisation impossible")
		return
	}
	paquet, err := f.client.Deposer(r.Context(), f.cfg.Tour, f.cfg.Intention,
		f.cfg.ArriveeT2, string(payload))
	if err != nil {
		// Le dépôt a échoué : la demande n'est PAS mise en file (§3.1).
		f.abandonnerDemande(requestID, cle, identite)
		f.ecrireErreur(w, 503, CodeBusIndisponible, "dépôt sur le bus impossible")
		return
	}
	if err := f.marquerDeposee(requestID, paquet.ID); err != nil {
		f.log.Printf("WARN marqueur deposee_bus %s : %v", requestID, err)
	}
	f.log.Printf("demande %s identite=%s paquet=%s expire=%s",
		requestID, identite, paquet.ID, expire.Format(time.RFC3339))
	f.ecrireDemande(w, requestID, cle)
}

func orNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

func nouvelID() string {
	return uuid.NewString() // request_id facade ; le paquet bus reste UUIDv7 côté SDK
}

func (f *Facade) ecrireDemande(w http.ResponseWriter, requestID, cle string) {
	var expireAt int64
	var expire time.Time
	row := f.db.QueryRow("SELECT expire_at FROM demandes WHERE request_id = ?", requestID)
	if err := row.Scan(&expireAt); err == nil {
		expire = time.Unix(expireAt, 0).UTC()
	} else {
		expire = time.Now().Add(f.cfg.ExpireDelai).UTC()
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]string{
		"request_id": requestID,
		"expire_at":  expire.Format(time.RFC3339Nano),
	})
}

// OnPaquet : AppAdapter du SDK. Corrèle les réponses bus aux demandes
// (request_id embarqué dans la charge). Aucune réponse n'est redéposée :
// (nil, nil) = acquittement direct du paquet reçu.
func (f *Facade) OnPaquet(ctx context.Context, p coordclient.PaquetRecu) (*coordlang.Paquet, error) {
	if err := f.correler(p.Paquet.Payload); err != nil {
		f.log.Printf("WARN corrélation : %v", err)
	}
	return nil, nil // l'échec de corrélation n'invalide jamais l'acquittement
}

// correler : payload d'une réponse bus -> demande locale.
// Formats acceptés : {"request_id":..., "reponse":...} ou
// {"request_id":..., "code_echec":...}. Hors périmètre = ignoré
// (journalisé, sans effet).
func (f *Facade) correler(payload string) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return errors.New("payload de réponse non JSON")
	}
	var requestID string
	if raw, ok := m["request_id"]; ok {
		if err := json.Unmarshal(raw, &requestID); err != nil || requestID == "" {
			return errors.New("request_id absent ou invalide")
		}
	} else {
		return errors.New("request_id absent")
	}
	var code string
	if raw, ok := m["code_echec"]; ok {
		_ = json.Unmarshal(raw, &code)
	}
	if _, err := f.marquerTerminee(requestID, code, payload); err != nil {
		return err
	}
	f.log.Printf("réponse corrélée %s code=%q", requestID, code)
	return nil
}
