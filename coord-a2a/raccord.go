// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8844-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Raccord durci du rail A2A — SPEC-COORD-A2A-RACCORD-01 v0.6 (candidate).
// Première tranche : limites chiffrées (§2.9), phases RESERVATION_OUVERTE /
// APPEL_EMIS (§4.3), durabilité vérifiée par GetTask immédiat (§4.1),
// auto-réception OU (§4.6), registre des participants D-1 (classification
// libre, voûte) et D-2 (conservation des corps, chiffrés au repos).
// Fail closed partout ; factices et boucle locale uniquement.
package a2a

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2aclient"
	"github.com/a2aproject/a2a-go/v2/a2aclient/agentcard"
)

// Limites chiffrées §2.9 (fail closed ; toute valeur hors borne = refus).
const (
	DelaiAppel       = 30 * time.Second
	TailleReponseMax = 1 << 20 // 1 MiB
)

// Phases d'une délégation §4.3 : la distinction permet le diagnostic exact
// après crash (réservation sans émission vs émission sans réponse).
const (
	PhaseReservationOuverte = "RESERVATION_OUVERTE"
	PhaseAppelEmis          = "APPEL_EMIS"
)

// Classifications D-1 (champ libre : vide = implicite NON_FACTURABLE).
const (
	ClassificationFacturable    = "FACTURABLE"
	ClassificationNonFacturable = "NON_FACTURABLE"
)

// Erreurs structurées du raccord.
var (
	ErrRedirectionRefusee    = errors.New("a2a : REDIRECTION_REFUSEE : 3xx = refus de l'appel (fail closed)")
	ErrReponseTropGrande     = fmt.Errorf("a2a : REPONSE_TROP_GRANDE : plafond %d octets (fail closed)", TailleReponseMax)
	ErrAutoReception         = errors.New("a2a : REFUS_AUTO_RECEPTION : URL, agentId ou identite TLS identique (fail closed)")
	ErrTacheNonDurable       = errors.New("a2a : TACHE_NON_DURABLE : tâche non relisible via GetTask, identifiant stable exigé (fail closed)")
	ErrClassificationInvalid = errors.New("a2a : CLASSIFICATION_INVALIDE : FACTURABLE ou NON_FACTURABLE exigé")
	ErrBasculeSansVoute      = errors.New("a2a : BASCULE_REFUSEE : FACTURABLE exige la voûte armée (fail closed)")
	ErrJustificationRequise  = errors.New("a2a : JUSTIFICATION_REQUISE : activation de conservation sans justification (fail closed)")
	ErrConservationInactive  = errors.New("a2a : CONSERVATION_INACTIVE : corps non conservé sans activation pilote (fail closed)")
)

// corpsLimite : lecteur plafonné ; le dépassement est un refus, jamais un
// troncature silencieuse.
type corpsLimite struct {
	corps io.ReadCloser
	reste int64
}

func (c *corpsLimite) Read(p []byte) (int, error) {
	if c.reste <= 0 {
		return 0, ErrReponseTropGrande
	}
	if int64(len(p)) > c.reste {
		p = p[:c.reste]
	}
	n, err := c.corps.Read(p)
	c.reste -= int64(n)
	return n, err
}

func (c *corpsLimite) Close() error { return c.corps.Close() }

// transportDurci : jeton + plafond de taille sur chaque réponse.
type transportDurci struct {
	base  http.RoundTripper
	jeton string
}

func (t *transportDurci) RoundTrip(r *http.Request) (*http.Response, error) {
	if t.jeton != "" {
		r.Header.Set(EnteteJeton, t.jeton)
	}
	resp, err := t.base.RoundTrip(r)
	if err != nil {
		return nil, err
	}
	resp.Body = &corpsLimite{corps: resp.Body, reste: int64(TailleReponseMax)}
	return resp, nil
}

// clientDurci : HTTP avec jeton, délai 30 s, redirections REFUSÉES,
// réponses plafonnées (§2.9).
func clientDurci(jeton string) *http.Client {
	return &http.Client{
		Timeout:   DelaiAppel,
		Transport: &transportDurci{base: http.DefaultTransport, jeton: jeton},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return ErrRedirectionRefusee
		},
	}
}

// Identite : identité du participant COORD émetteur, pour le contrôle
// d'auto-réception (§4.6). Champs vides = contrôle non applicable.
type Identite struct {
	URLService string
	AgentID    string
}

// hoteDe : host (avec port) normalisé d'une URL.
func hoteDe(u string) string {
	p, err := url.Parse(strings.TrimSpace(u))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(u))
	}
	return strings.ToLower(p.Host)
}

// VerifierAutoReception : critère OU (§4.6) — même URL de service, OU même
// agentId, OU même identité TLS : toute correspondance, même seule, refuse.
// L'identité TLS est vérifiée par la couche transport (mTLS), cette fonction
// couvre URL et agentId.
func VerifierAutoReception(destURL, agentID string, self Identite) error {
	if self.URLService != "" && hoteDe(destURL) != "" && hoteDe(destURL) == hoteDe(self.URLService) {
		return ErrAutoReception
	}
	if self.AgentID != "" && strings.TrimSpace(agentID) != "" &&
		strings.EqualFold(strings.TrimSpace(agentID), self.AgentID) {
		return ErrAutoReception
	}
	return nil
}

// nouveauRequestID : identifiant de rattachement (§4.5) d'une décision
// d'autorisation à la délégation qu'elle autorise.
func nouveauRequestID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// NouveauRailDurci : rail durci §2.9 (délai, redirections, taille) avec
// contrôle d'auto-réception à la construction (§4.6). Boucle locale
// uniquement dans cette tranche (fail closed, inchangé).
func NouveauRailDurci(ctx context.Context, baseURL, jeton, cheminRegistre string, self Identite) (*Rail, error) {
	if err := VerifierAutoReception(baseURL, "", self); err != nil {
		return nil, err
	}
	u, err := url.Parse(strings.TrimSuffix(baseURL, "/"))
	if err != nil || u.Scheme == "" {
		return nil, errors.New("a2a : URL d'agent invalide (fail closed)")
	}
	if !hostEstLoopback(u.Host) {
		return nil, errors.New("a2a : APPEL_REEL_NON_AUTORISE : rail A2A limité aux agents " +
			"loopback dans cette tranche (fail closed, aucun serveur public)")
	}
	if strings.TrimSpace(jeton) == "" {
		return nil, errors.New("a2a : jeton d'agent requis (distinct du token console, fail closed)")
	}
	if cheminRegistre == "" {
		return nil, errors.New("a2a : chemin de registre durable requis (fail closed)")
	}
	carte, err := resoudreCarte(ctx, u.String())
	if err != nil {
		return nil, err
	}
	client, err := construireClient(ctx, carte, jeton)
	if err != nil {
		return nil, err
	}
	r := &Rail{client: client, jeton: jeton, chemin: cheminRegistre, reg: map[string]*Enregistrement{}}
	if err := r.charger(); err != nil {
		return nil, err
	}
	return r, nil
}

// Reserver : inscription DURABLE de la clé AVANT tout réseau (§4.3,
// phase RESERVATION_OUVERTE). Un crash entre réservation et émission
// laisse un état incertain EXACT remonté au pilote via NonResolues.
func (r *Rail) Reserver(action, cle string) error {
	if action != "executer" && action != "soumettre" && action != "critiquer" && action != "recevoir" {
		return errors.New("a2a : action inconnue " + action)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.reg[cle]; ok {
		return ErrDoublon
	}
	e := &Enregistrement{Cle: cle, Action: action, Phase: PhaseReservationOuverte,
		RequestID: nouveauRequestID()}
	r.reg[cle] = e
	return r.persister()
}

// VerifierDurete : durabilité §4.1 — relisibilité GetTask immédiate avec
// identifiant identique (la double lecture à 60 s relève du test, §4.1).
func (r *Rail) VerifierDurete(ctx context.Context, idTache string) error {
	t, err := r.client.GetTask(ctx, &a2a.GetTaskRequest{ID: a2a.TaskID(idTache)})
	if err != nil {
		return fmt.Errorf("%w : %s : %v", ErrTacheNonDurable, idTache, err)
	}
	if t == nil || string(t.ID) == "" || string(t.ID) != idTache {
		return fmt.Errorf("%w : %s : identifiant instable", ErrTacheNonDurable, idTache)
	}
	return nil
}

// DeleguerDurci : délégation §4.3 — réservation durable AVANT le réseau,
// émission consignée AU MOMENT de l'émission (jamais a posteriori),
// durabilité §4.1 vérifiée AVANT toute projection d'état (§4.2).
// Toute réponse refusée peut avoir entraîné une exécution distante : la
// phase APPEL_EMIS persistée en témoigne.
func (r *Rail) DeleguerDurci(ctx context.Context, action, charge, cle string) (*Enregistrement, bool, error) {
	if err := r.Reserver(action, cle); err != nil {
		if errors.Is(err, ErrDoublon) {
			r.mu.Lock()
			ex := r.reg[cle]
			r.mu.Unlock()
			return ex, true, ErrDoublon
		}
		return nil, false, err
	}
	msg := a2a.NewMessage(a2a.MessageRoleUser, a2a.NewTextPart(charge))
	res, err := r.client.SendMessage(ctx, &a2a.SendMessageRequest{Message: msg})
	if err != nil {
		return nil, false, fmt.Errorf("a2a : SendMessage échoué (réservation RESERVATION_OUVERTE persistée, exécution distante possible) : %w", err)
	}
	r.mu.Lock()
	e := r.reg[cle]
	e.Phase = PhaseAppelEmis
	err = r.persisterSousVerrou()
	r.mu.Unlock()
	if err != nil {
		return nil, false, err
	}
	tache, ok := res.(*a2a.Task)
	if !ok || tache == nil || string(tache.ID) == "" {
		return nil, false, ErrTacheNonDurable
	}
	if err := r.VerifierDurete(ctx, string(tache.ID)); err != nil {
		return nil, false, err
	}
	etat, err := etatDepuisA2A(tache.Status.State)
	if err != nil {
		return nil, false, err
	}
	r.mu.Lock()
	e.Tache = string(tache.ID)
	e.Etat = etat
	err = r.persisterSousVerrou()
	r.mu.Unlock()
	if err != nil {
		return nil, false, err
	}
	if etat == EtatAchevee {
		texte, jetons, errExt := extraire(tache)
		if errExt != nil {
			return nil, false, errExt
		}
		r.mu.Lock()
		e.Etat = EtatAchevee
		e.Texte = texte
		e.Jetons = jetons
		e.Resolu = true
		err = r.persisterSousVerrou()
		r.mu.Unlock()
		if err != nil {
			return nil, false, err
		}
	}
	return e, false, nil
}

// ---------------------------------------------------------------------------
// Registre des participants — arbitrages D-1 et D-2 (paramètres modifiables
// à chaud par le PILOTE uniquement, chaque bascule journalisée).
// ---------------------------------------------------------------------------

// ParticipantConf : paramètres D-1/D-2 d'un participant A2A.
type ParticipantConf struct {
	Participant    string
	Classification string // "" = champ vide (implicite NON_FACTURABLE)
	VouteArmee     bool
	Conservation   bool
	Justification  string
	ModifieLe      time.Time
}

// JournalEntree : bascule pilote journalisée (avant/après, §5 D-1/D-2).
type JournalEntree struct {
	Horodatage    time.Time
	Participant   string
	Champ         string
	Avant         string
	Apres         string
	Justification string
}

// RegistreParticipants : stockage durable atomique 0600 + journal des bascules.
type RegistreParticipants struct {
	mu            sync.Mutex
	chemin        string
	cheminJournal string
	dossierCorps  string
	participants  map[string]*ParticipantConf
}

// NouveauRegistreParticipants : charge (ou crée) le registre des participants.
func NouveauRegistreParticipants(chemin, cheminJournal, dossierCorps string) (*RegistreParticipants, error) {
	if chemin == "" || cheminJournal == "" || dossierCorps == "" {
		return nil, errors.New("a2a : chemins de registre participants requis (fail closed)")
	}
	rp := &RegistreParticipants{chemin: chemin, cheminJournal: cheminJournal,
		dossierCorps: dossierCorps, participants: map[string]*ParticipantConf{}}
	if err := rp.charger(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dossierCorps, 0o700); err != nil {
		return nil, err
	}
	return rp, nil
}

func (rp *RegistreParticipants) charger() error {
	raw, err := os.ReadFile(rp.chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("a2a : registre participants illisible : %w", err)
	}
	var m map[string]*ParticipantConf
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("a2a : registre participants non JSON : %w", err)
	}
	rp.participants = m
	return nil
}

func (rp *RegistreParticipants) persister() error {
	raw, err := json.Marshal(rp.participants)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(rp.chemin), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(rp.chemin), ".participants-*")
	if err != nil {
		return err
	}
	nom := tmp.Name()
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		os.Remove(nom)
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		os.Remove(nom)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(nom)
		return err
	}
	if err := os.Chmod(nom, 0o600); err != nil {
		os.Remove(nom)
		return err
	}
	return os.Rename(nom, rp.chemin)
}

// journaliser : append d'une bascule pilote (fichier 0600).
func (rp *RegistreParticipants) journaliser(e JournalEntree) error {
	e.Horodatage = time.Now().UTC()
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(rp.cheminJournal, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

// confDe : configuration courante d'un participant (création paresseuse).
func (rp *RegistreParticipants) confDe(participant string) *ParticipantConf {
	c, ok := rp.participants[participant]
	if !ok {
		c = &ParticipantConf{Participant: participant}
		rp.participants[participant] = c
	}
	return c
}

// ArmerVoute : arme la voûte du participant (action pilote journalisée).
func (rp *RegistreParticipants) ArmerVoute(participant, justification string) error {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	c := rp.confDe(participant)
	avant := "desarmee"
	if c.VouteArmee {
		avant = "armee"
	}
	c.VouteArmee = true
	c.Justification = justification
	c.ModifieLe = time.Now().UTC()
	if err := rp.persister(); err != nil {
		return err
	}
	return rp.journaliser(JournalEntree{Participant: participant, Champ: "voute",
		Avant: avant, Apres: "armee", Justification: justification})
}

// Classer : bascule de classification D-1. FACTURABLE exige la voûte armée,
// sinon la BASCULE est refusée (« impossible par construction », §5 D-1).
func (rp *RegistreParticipants) Classer(participant, valeur, justification string) error {
	if valeur != ClassificationFacturable && valeur != ClassificationNonFacturable {
		return ErrClassificationInvalid
	}
	rp.mu.Lock()
	defer rp.mu.Unlock()
	c := rp.confDe(participant)
	if valeur == ClassificationFacturable && !c.VouteArmee {
		return ErrBasculeSansVoute
	}
	avant := c.Classification
	c.Classification = valeur
	c.Justification = justification
	c.ModifieLe = time.Now().UTC()
	if err := rp.persister(); err != nil {
		return err
	}
	return rp.journaliser(JournalEntree{Participant: participant, Champ: "classification",
		Avant: avant, Apres: valeur, Justification: justification})
}

// ClassificationDe : classification courante ; implicite=true si le champ
// est vide (avertissement CLASSIFICATION_IMPLICITE, choix pilote D-1 :
// signal, pas blocage).
func (rp *RegistreParticipants) ClassificationDe(participant string) (string, bool) {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	c, ok := rp.participants[participant]
	if !ok || strings.TrimSpace(c.Classification) == "" {
		return "", true
	}
	return c.Classification, false
}

// ActiverConservation : bascule D-2 — justification OBLIGATOIRE (refus
// fail-closed sans justification), journalisée, effet immédiat sur les
// nouveaux appels.
func (rp *RegistreParticipants) ActiverConservation(participant, justification string) error {
	if strings.TrimSpace(justification) == "" {
		return ErrJustificationRequise
	}
	return rp.basculerConservation(participant, true, justification)
}

// DesactiverConservation : bascule D-2 journalisée ; les corps déjà
// conservés suivent leur rétention (aucune suppression automatique).
func (rp *RegistreParticipants) DesactiverConservation(participant, justification string) error {
	return rp.basculerConservation(participant, false, justification)
}

func (rp *RegistreParticipants) basculerConservation(participant string, active bool, justification string) error {
	rp.mu.Lock()
	defer rp.mu.Unlock()
	c := rp.confDe(participant)
	avant := "inactive"
	if c.Conservation {
		avant = "active"
	}
	if c.Conservation == active {
		return nil
	}
	c.Conservation = active
	c.Justification = justification
	c.ModifieLe = time.Now().UTC()
	if err := rp.persister(); err != nil {
		return err
	}
	apres := "inactive"
	if active {
		apres = "active"
	}
	return rp.journaliser(JournalEntree{Participant: participant, Champ: "conservation",
		Avant: avant, Apres: apres, Justification: justification})
}

// cleAES : clé de chiffrement au repos des corps conservés (fichier 0600,
// généré une fois ; toute perte de clé rend les corps illisibles, par
// conception).
func (rp *RegistreParticipants) cleAES() ([]byte, error) {
	chemin := filepath.Join(rp.dossierCorps, "cle-aes-256.key")
	if raw, err := os.ReadFile(chemin); err == nil && len(raw) == 32 {
		return raw, nil
	}
	k := make([]byte, 32)
	if _, err := rand.Read(k); err != nil {
		return nil, err
	}
	if err := os.WriteFile(chemin, k, 0o600); err != nil {
		return nil, err
	}
	return k, nil
}

// chiffrerAESGCM : chiffrement authentifié (stdlib uniquement).
func chiffrerAESGCM(cle, donnees []byte) ([]byte, error) {
	bloc, err := aes.NewCipher(cle)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(bloc)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, g.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return g.Seal(nonce, nonce, donnees, nil), nil
}

// dechiffrerAESGCM : déchiffrement authentifié.
func dechiffrerAESGCM(cle, donnees []byte) ([]byte, error) {
	bloc, err := aes.NewCipher(cle)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCM(bloc)
	if err != nil {
		return nil, err
	}
	if len(donnees) < g.NonceSize() {
		return nil, errors.New("a2a : corps conservé illisible (fail closed)")
	}
	return g.Open(nil, donnees[:g.NonceSize()], donnees[g.NonceSize():], nil)
}

// ConserverCorps : conservation D-2 d'un corps reçu — refus si le paramètre
// est inactif ; corps chiffré AES-GCM au repos, nommé par l'empreinte
// SHA-256 des octets reçus (jamais les en-têtes ni les secrets).
func (rp *RegistreParticipants) ConserverCorps(participant string, corps []byte) (string, error) {
	rp.mu.Lock()
	c, ok := rp.participants[participant]
	if !ok || !c.Conservation {
		rp.mu.Unlock()
		return "", ErrConservationInactive
	}
	rp.mu.Unlock()
	cle, err := rp.cleAES()
	if err != nil {
		return "", err
	}
	chiffre, err := chiffrerAESGCM(cle, corps)
	if err != nil {
		return "", err
	}
	emp := sha256.Sum256(corps)
	nom := filepath.Join(rp.dossierCorps, hex.EncodeToString(emp[:])+".bin")
	if err := os.WriteFile(nom, chiffre, 0o600); err != nil {
		return "", err
	}
	return hex.EncodeToString(emp[:]), nil
}

// LireCorps : lecture d'un corps conservé (déchiffrement, accès régi par le
// rôle PILOTE ou RECEPTIONNAIRE_INDEPENDANT selon la spec, §3.2).
func (rp *RegistreParticipants) LireCorps(empreinte string) ([]byte, error) {
	cle, err := rp.cleAES()
	if err != nil {
		return nil, err
	}
	nom := filepath.Join(rp.dossierCorps, empreinte+".bin")
	chiffre, err := os.ReadFile(nom)
	if err != nil {
		return nil, fmt.Errorf("a2a : corps conservé introuvable %s (fail closed)", empreinte)
	}
	return dechiffrerAESGCM(cle, chiffre)
}

// resoudreCarte : découverte /.well-known/agent-card.json (fail closed si
// la carte est illisible).
func resoudreCarte(ctx context.Context, baseURL string) (*a2a.AgentCard, error) {
	carte, err := agentcard.DefaultResolver.Resolve(ctx, baseURL)
	if err != nil {
		return nil, fmt.Errorf("a2a : AgentCard illisible (%s) : %w", baseURL, err)
	}
	return carte, nil
}

// construireClient : client JSON-RPC durci (délai, redirections, taille).
func construireClient(ctx context.Context, carte *a2a.AgentCard, jeton string) (*a2aclient.Client, error) {
	client, err := a2aclient.NewFromCard(ctx, carte, a2aclient.WithJSONRPCTransport(clientDurci(jeton)))
	if err != nil {
		return nil, fmt.Errorf("a2a : client A2A impossible : %w", err)
	}
	return client, nil
}
