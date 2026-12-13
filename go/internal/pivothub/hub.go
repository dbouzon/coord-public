// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package pivothub : raccordement REEL du pivot au hub et a la voute
// (M-COORD-PIVOT-01, lot P1b, spec v0.5 §5.2). Etats persistes
// RESERVE -> EMIS -> RECU -> CLOTURE, verrou fichier exclusif multi-processus,
// voute monetaire durable en centimes entiers, rapprochement, reprise apres
// crash. Fail-closed partout : un registre, une voute ou un manifeste
// d'autorisations illisible ou corrompu interdit TOUT appel. Le pivot ne fait
// que signaler : c'est le hub qui tranche selon la matrice de resolution.
package pivothub

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"coordengine/internal/persist"
	"coordengine/internal/pivot"
)

// Config : parametres d'ouverture du hub.
type Config struct {
	// Repertoire : donnees durables du hub (registre.json, voute.json,
	// verrou, autorisations.json, journal.ndjson). Cree s'il manque (0700).
	Repertoire string
	// PlafondCentimes : plafond monetaire GLOBAL de la voute, en centimes
	// d'euro entiers. <= 0 : aucune reservation ne sera acceptee (fail-closed).
	PlafondCentimes int64
	// RapprochementMaxHeures : delai apres lequel une reservation non reglee
	// est marquee rapprochement (defaut 72, spec v0.5).
	RapprochementMaxHeures int
	// AttenteVerrouMs : delai max d'attente du verrou multi-processus
	// (defaut 15000). Au-dela : E_EN_COURS.
	AttenteVerrouMs int
	// CrashAt : point d'arret injecte pour la matrice de crashes (tests).
	// Valeurs : apres_reserve | apres_emis | apres_recu | avant_reglement |
	// avant_reglement_final | avant_cloture. Vide = aucun arret.
	CrashAt string
}

// Autorisations : manifeste interne des profils de confiance habilites
// (spec v0.5 §1 : registre interne, PAS d'annuaire CLRC/6).
type Autorisations struct {
	Profils    map[string][]string `json:"profils"`    // profilID -> flux habilites
	Demandeurs map[string][]string `json:"demandeurs"` // profilID -> demandeurs habilites
}

// errVerrouOccupe : un autre processus detient le verrou (nominal).
var errVerrouOccupe = errors.New("verrou occupe pendant la reprise")

type crashInjecte struct{ point string }

func (c crashInjecte) Error() string { return "crash injecte: " + c.point }

type EntreeJournal struct {
	Heure     int64  `json:"heure"`
	Point     string `json:"point"`
	EchangeID string `json:"echange_id"`
	Etat      string `json:"etat,omitempty"`
	Code      string `json:"code,omitempty"`
}

// Hub : facade durable qui implemente les interfaces du pivot
// (RegistreInterne, RegistreEchanges, Budget, NotifieurEmission) et porte la
// machine d'etats RESERVE -> EMIS -> RECU -> CLOTURE.
type Hub struct {
	cfg           Config
	verrou        *Verrou
	registre      *Registre
	voute         *Voute
	autorisations Autorisations
	journalChemin string
	muEnCours     sync.Mutex
	enCours       map[string]bool
	maintenant    func() int64
}

// Ouvrir : charge ou initialise le hub, applique la reprise (rapprochement
// des reservations non reglees perimees). Fail-closed sur toute corruption.
func Ouvrir(cfg Config) (*Hub, error) {
	if cfg.Repertoire == "" {
		return nil, fmt.Errorf("repertoire du hub requis")
	}
	if err := os.MkdirAll(cfg.Repertoire, 0o700); err != nil {
		return nil, fmt.Errorf("repertoire du hub: %w", err)
	}
	if cfg.RapprochementMaxHeures <= 0 {
		cfg.RapprochementMaxHeures = 72
	}
	if cfg.AttenteVerrouMs <= 0 {
		cfg.AttenteVerrouMs = 15000
	}
	verrou, err := OuvrirVerrou(filepath.Join(cfg.Repertoire, "verrou"))
	if err != nil {
		return nil, fmt.Errorf("verrou: %w", err)
	}
	h := &Hub{
		cfg:           cfg,
		verrou:        verrou,
		registre:      nouveauRegistre(filepath.Join(cfg.Repertoire, "registre.json")),
		voute:         nouvelleVoute(filepath.Join(cfg.Repertoire, "voute.json"), cfg.PlafondCentimes, int64(cfg.RapprochementMaxHeures)*3600),
		journalChemin: filepath.Join(cfg.Repertoire, "journal.ndjson"),
		enCours:       map[string]bool{},
		maintenant:    func() int64 { return time.Now().Unix() },
	}
	if err := h.autoriser(filepath.Join(cfg.Repertoire, "autorisations.json")); err != nil {
		verrou.Fermer()
		return nil, err
	}
	if _, err := h.Reprise(); err != nil && !errors.Is(err, errVerrouOccupe) {
		// Verrou occupe = un autre processus est actif : SA reprise balayera.
		// Fail-closed seulement sur une corruption reelle.
		verrou.Fermer()
		return nil, err
	}
	return h, nil
}

func (h *Hub) Fermer() { h.verrou.Fermer() }

// autoriser : charge le manifeste. Absent = tout refuse (fail-closed).
func (h *Hub) autoriser(chemin string) error {
	h.autorisations = Autorisations{Profils: map[string][]string{}, Demandeurs: map[string][]string{}}
	corps, err := os.ReadFile(chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("autorisations illisibles: %w", err)
	}
	if len(corps) == 0 {
		return nil
	}
	if err := json.Unmarshal(corps, &h.autorisations); err != nil {
		return fmt.Errorf("autorisations corrompues: %w", err)
	}
	if h.autorisations.Profils == nil {
		return fmt.Errorf("autorisations corrompues: profils absents")
	}
	return nil
}

// Reprise : balayage des reservations non reglees perimees -> rapprochement.
// Les fiches EMIS non cloturees restent des tombstones E_ISSUE_INCONNUE.
func (h *Hub) Reprise() (int, error) {
	if !h.verrou.Acquerir(time.Duration(h.cfg.AttenteVerrouMs) * time.Millisecond) {
		return 0, errVerrouOccupe
	}
	defer h.verrou.Liberer()
	if err := h.voute.recharger(); err != nil {
		return 0, err
	}
	return h.voute.reprise(h.maintenant())
}

// Appeler : transaction complete sous verrou. Toute reponse est soit une
// reponse validee et durable, soit un rejet fail-closed ; aucun etat
// intermediaire ne peut produire un second appel pour un meme echange emis.
func (h *Hub) Appeler(conf *pivot.ProfilConfiance, demandeur string, req pivot.Requete) (rep *pivot.Reponse, rej *pivot.RejetPivot) {
	defer func() {
		if p := recover(); p != nil {
			if c, ok := p.(crashInjecte); ok {
				h.noter(req.EchangeID, "crash", c.point)
				rep, rej = nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "crash injecte: " + c.point}
				return
			}
			panic(p)
		}
	}()
	if !h.verrou.Acquerir(time.Duration(h.cfg.AttenteVerrouMs) * time.Millisecond) {
		return nil, &pivot.RejetPivot{Code: pivot.CodeEnCours, Detail: "verrou du hub occupe"}
	}
	defer h.verrou.Liberer()
	if !h.marquerEnCours(req.EchangeID) {
		return nil, &pivot.RejetPivot{Code: pivot.CodeEnCours, Detail: "echange deja en cours dans ce processus"}
	}
	defer h.oterEnCours(req.EchangeID)
	if err := h.registre.recharger(); err != nil {
		h.noter(req.EchangeID, "refus_interne", err.Error())
		return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "registre indisponible"}
	}
	if err := h.voute.recharger(); err != nil {
		h.noter(req.EchangeID, "refus_interne", err.Error())
		return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "voute indisponible"}
	}
	rep, rej = pivot.P(conf, pivot.Deps{RegistreInterne: h, Registre: h, Budget: h, Demandeur: demandeur}, req)
	h.resoudre(req.EchangeID, conf, rep, rej)
	return rep, rej
}

// --- interfaces du pivot ---------------------------------------------------

// Autorise : registre interne (spec v0.5 §1). Absent = refuse.
func (h *Hub) Autorise(profilID, flux, demandeur string) bool {
	if !contient(h.autorisations.Profils[profilID], flux) {
		return false
	}
	if d, ok := h.autorisations.Demandeurs[profilID]; ok && !contient(d, demandeur) {
		return false
	}
	return true
}

// Verifier : idempotence durable.
func (h *Hub) Verifier(echangeID, empreinte string) (*pivot.Reponse, *pivot.RejetPivot) {
	e := h.registre.fiche(echangeID)
	if e == nil {
		h.registre.ouvrirReserve(echangeID, empreinte, h.maintenant())
		if err := h.registre.persister(); err != nil {
			return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "persistance registre impossible"}
		}
		return nil, nil
	}
	if e.Empreinte != empreinte {
		return nil, &pivot.RejetPivot{Code: pivot.CodeRejeu, Detail: "rejeu conflictuel : meme echange, autre empreinte"}
	}
	switch e.Etat {
	case EtatRecu, EtatCloture:
		return e.Reponse, nil
	case EtatAnnule:
		// Tentative anterieure annulee AVANT toute emission : rejeu permis.
		h.registre.ouvrirReserve(echangeID, empreinte, h.maintenant())
		if err := h.registre.persister(); err != nil {
			return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "persistance registre impossible"}
		}
		return nil, nil
	case EtatReserve:
		// RESERVE trouve hors appel en cours = crash AVANT emission : l'envoi
		// n'a jamais eu lieu, la reservation est liberee (durable), nouvelle
		// tentative permise. Rien ne peut relancer un envoi avant cette
		// liberation persistee.
		if err := h.voute.liberer(echangeID); err != nil {
			return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "liberation impossible"}
		}
		h.registre.ouvrirReserve(echangeID, empreinte, h.maintenant())
		if err := h.registre.persister(); err != nil {
			return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "persistance registre impossible"}
		}
		return nil, nil
	case EtatEmis:
		// EMIS durable trouve hors appel en cours = crash APRES emission :
		// issue inconnue, l'incertitude est payee, aucun second envoi JAMAIS.
		return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "crash apres emission : issue inconnue, echange conserve"}
	}
	return nil, &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "etat inconnu: " + e.Etat}
}

// Enregistrer : RECU durable (reponse validee persistee).
func (h *Hub) Enregistrer(echangeID, empreinte string, rep *pivot.Reponse) {
	e := h.registre.fiche(echangeID)
	if e == nil {
		e = &Enregistrement{EchangeID: echangeID, Empreinte: empreinte}
		h.registre.donnees.Echanges[echangeID] = e
	}
	e.Empreinte = empreinte
	e.Etat = EtatRecu
	e.Reponse = rep
	_ = h.registre.persister()
	h.pointArret("apres_recu")
}

// Abandonner : la tentative a echoue AVANT emission (validation, policy) :
// la fiche passe ANNULE, rejeu permis, reservation liberee par la matrice.
func (h *Hub) Abandonner(echangeID string) {
	if e := h.registre.fiche(echangeID); e != nil && (e.Etat == EtatReserve || e.Etat == EtatAnnule) {
		e.Etat = EtatAnnule
		e.Resolution = "annulee_avant_emission"
		_ = h.registre.persister()
	}
}

// NotifierEmission : EMIS durable AVANT l'appel HTTP (spec v0.5 §5.2). C'est
// la preuve d'envoi : si le process meurt ensuite, l'echange est une issue
// inconnue CONSERVEE, jamais rejouee.
func (h *Hub) NotifierEmission(echangeID string) *pivot.RejetPivot {
	e := h.registre.fiche(echangeID)
	if e == nil {
		return &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "emission sans reservation durable"}
	}
	e.Etat = EtatEmis
	e.EmetLe = h.maintenant()
	if err := h.registre.persister(); err != nil {
		return &pivot.RejetPivot{Code: pivot.CodeIssueInconnue, Detail: "persistance emission impossible"}
	}
	h.pointArret("apres_emis")
	return nil
}

// Reserver : reservation monetaire durable AVANT emission.
func (h *Hub) Reserver(echangeID string, centimes int64) *pivot.RejetPivot {
	if err := h.voute.reserver(echangeID, centimes, h.maintenant()); err != nil {
		return &pivot.RejetPivot{Code: pivot.CodePolicy, Detail: err.Error()}
	}
	if e := h.registre.fiche(echangeID); e != nil {
		e.ReserveCentimes = centimes
		_ = h.registre.persister()
	}
	h.pointArret("apres_reserve")
	return nil
}

// Regler : reglement reel durable, plafonne au montant reserve (conservateur).
func (h *Hub) Regler(echangeID string, reel int64) {
	h.pointArret("avant_reglement")
	if reel < 0 {
		reel = 0
	}
	if e := h.registre.fiche(echangeID); e != nil && e.ReserveCentimes > 0 && reel > e.ReserveCentimes {
		reel = e.ReserveCentimes
	}
	_ = h.voute.regler(echangeID, reel)
}

// Liberer : decision de la matrice uniquement (absence d'emission prouvee).
func (h *Hub) Liberer(echangeID string) {
	_ = h.voute.liberer(echangeID)
}

// --- matrice de resolution ---------------------------------------------------

// resoudre : applique la matrice apres retour de P. Le pivot signale, le hub
// tranche et persiste.
func (h *Hub) resoudre(echangeID string, conf *pivot.ProfilConfiance, rep *pivot.Reponse, rej *pivot.RejetPivot) {
	e := h.registre.fiche(echangeID)
	if e == nil {
		return
	}
	switch {
	case rep != nil && (e.Etat == EtatRecu || e.Etat == EtatEmis):
		// Reponse recue ; si le reglement manque (rejeu d'un echange RECU
		// non cloture, crash avant reglement), le completer idempotemment.
		h.pointArret("avant_reglement_final")
		if _, nonRegle := h.voute.donnees.Reserves[echangeID]; nonRegle && conf != nil && conf.Budget.Facturable && e.ReserveCentimes > 0 {
			_ = h.voute.regler(echangeID, pivot.ReglementConservateur(conf, usageReponse(rep)))
		}
		h.pointArret("avant_cloture")
		e.Etat = EtatCloture
		e.Resolution = "reglee"
		_ = h.registre.persister()
		h.noter(echangeID, "cloture", "")
	case rep != nil && e.Etat == EtatCloture:
		// Rejeu normal d'un echange cloture : rien a faire.
		h.noter(echangeID, "rejeu", e.Etat)
	case rej != nil && e.Etat == EtatEmis:
		// Emission prouvee sans reponse exploitable : l'incertitude est
		// payee, la reservation est conservee en rapprochement, jamais
		// liberee, jamais rejouee.
		e.Resolution = "rapprochement"
		_ = h.registre.persister()
		_ = h.voute.passageRapprochement(echangeID, h.maintenant())
		h.noter(echangeID, "rapprochement", rej.Code)
	case rej != nil && (e.Etat == EtatReserve || e.Etat == EtatAnnule):
		// Echec PROUVE avant emission (validation, plafond, profil) :
		// reservation liberee durablement, rejeu permis.
		e.Etat = EtatAnnule
		e.Resolution = "liberee_avant_emission"
		_ = h.registre.persister()
		_ = h.voute.liberer(echangeID)
		h.noter(echangeID, "liberation", rej.Code)
	default:
		h.noter(echangeID, "inchange", e.Etat)
	}
}

func usageReponse(rep *pivot.Reponse) pivot.UsageTokens {
	if rep == nil {
		return pivot.UsageTokens{}
	}
	return rep.Usage
}

// --- utilitaires --------------------------------------------------------------

func (h *Hub) marquerEnCours(id string) bool {
	h.muEnCours.Lock()
	defer h.muEnCours.Unlock()
	if h.enCours[id] {
		return false
	}
	h.enCours[id] = true
	return true
}

func (h *Hub) oterEnCours(id string) {
	h.muEnCours.Lock()
	defer h.muEnCours.Unlock()
	delete(h.enCours, id)
}

func (h *Hub) pointArret(point string) {
	if h.cfg.CrashAt != "" && h.cfg.CrashAt == point {
		panic(crashInjecte{point: point})
	}
}

// noter : journal d'audit durable (annexes, idempotent par ligne).
func (h *Hub) noter(echangeID, point, detail string) {
	e, _, _ := h.registre.signaler(echangeID)
	_, _ = persist.JournalExecute([]any{EntreeJournal{
		Heure:     h.maintenant(),
		Point:     point,
		EchangeID: echangeID,
		Etat:      e,
		Code:      detail,
	}}, h.journalChemin)
}

// Signal : etat durable d'un echange, pour l'audit et les tests.
func (h *Hub) Signal(echangeID string) (string, string, bool) {
	if err := h.registre.recharger(); err != nil {
		return "", "", false
	}
	return h.registre.signaler(echangeID)
}

// StatsVoute : encours, plafond et nombre de rapprochements.
func (h *Hub) StatsVoute() (int64, int64, int) {
	if err := h.voute.recharger(); err != nil {
		return -1, -1, -1
	}
	e, p, r := h.voute.stats()
	return e, p, r
}

func contient(liste []string, v string) bool {
	for _, e := range liste {
		if e == v {
			return true
		}
	}
	return false
}
