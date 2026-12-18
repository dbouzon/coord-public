// Contrat commun de reprise (lot T3, SPEC-COORD-COMMUN-01 v0.2, issue
// #146). Ce fichier porte : les états observables alignés sur le journal
// d'appels de Connect T3 (aucun renommage dans les modules), le contrat
// Reprise (réserver clé + empreinte AVANT émission, conflit refusé, au
// plus une émission par clé) et l'implémentation de référence JSONL
// append-only fsync. Aucune émission n'a jamais lieu ici : les modules
// branchent leur mécanisme propre AU-DESSUS du journal.

// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

package coordcommun

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// ---------------------------------------------------------------------------
// États observables (alignés sur le journal d'appels Connect T3)
// ---------------------------------------------------------------------------

const (
	// EtatReserve : entrée réservée (fsync) AVANT toute émission.
	EtatReserve = "RESERVE"
	// EtatEmis : admission acquise, issue encore inconnue.
	EtatEmis = "EMIS"
	// EtatResolu : résultat journalisé (terminal).
	EtatResolu = "RESOLU"
	// EtatEchec : échec définitif journalisé (terminal).
	EtatEchec = "ECHEC"
	// EtatIncertain : issue indéterminée après échéance (terminal
	// explicite ; l'arbitrage appartient à l'application ou au pilote,
	// jamais à ce module ni au module consommateur).
	EtatIncertain = "INCERTAIN"
)

// EtatTerminal indique si un état est définitif (aucune transition sortante).
func EtatTerminal(etat string) bool {
	return etat == EtatResolu || etat == EtatEchec || etat == EtatIncertain
}

func etatRepriseConnu(etat string) bool {
	return etat == EtatReserve || etat == EtatEmis || EtatTerminal(etat)
}

// ---------------------------------------------------------------------------
// Erreurs (fail-closed)
// ---------------------------------------------------------------------------

var (
	// ErrJournalInvalide : journal non conforme, ouverture refusée
	// (aucune réparation automatique ; récupération manuelle = pilote).
	ErrJournalInvalide = errors.New("coordcommun: JOURNAL_INVALIDE — journal non conforme, ouverture refusée")
	// ErrJournalInviable : échec d'écriture/fsync du journal, arrêt
	// immédiat (jamais de succès silencieux).
	ErrJournalInviable = errors.New("coordcommun: JOURNAL_INVIABLE — écriture/fsync du journal échouée")
	// ErrVerrouOccupe : une autre instance tient déjà le verrou.
	ErrVerrouOccupe = errors.New("coordcommun: VERROU_OCCUPE — une autre instance tient déjà ce verrou")
	// ErrVerrouNonSupporte : verrou inter-processus indisponible sur cette
	// plateforme (refus explicite fail-closed, jamais de silencieux).
	ErrVerrouNonSupporte = errors.New("coordcommun: verrou inter-processus non supporté sur cette plateforme")
	// ErrEntreeInconnue : aucune entrée pour cette clé.
	ErrEntreeInconnue = errors.New("coordcommun: entrée inconnue")
	// ErrEntreeTerminale : transition refusée sur une entrée terminale.
	ErrEntreeTerminale = errors.New("coordcommun: entrée terminale, transition refusée")
	// ErrTransitionInvalide : transition d'état non admise.
	ErrTransitionInvalide = errors.New("coordcommun: transition d'état invalide")
)

// ---------------------------------------------------------------------------
// Entrée de reprise
// ---------------------------------------------------------------------------

// schemaReprise : version du format de ligne du journal. Toute évolution
// future = incrément, refusé fail-closed par cette version.
const schemaReprise = 1

// EntreeReprise : une entrée du journal de reprise (append-only, la
// dernière ligne d'une même clé fait foi).
type EntreeReprise struct {
	SchemaVersion int    `json:"schema_version"`
	Cle           string `json:"cle"`                // clé de reprise, jamais vide
	Empreinte     string `json:"empreinte"`          // Empreinte256(charge), jamais vide
	Etat          string `json:"etat"`               // l'un des cinq états ci-dessus
	Tentatives    int    `json:"tentatives"`         // >= 1
	CreeLe        int64  `json:"cree_le"`            // epoch ns
	Charge        []byte `json:"charge,omitempty"`   // octets exacts rejoués à l'identique
	Echeance      string `json:"echeance,omitempty"` // RFC3339, optionnelle
	Detail        string `json:"detail,omitempty"`
}

// Terminal indique si l'entrée est dans un état définitif.
func (e *EntreeReprise) Terminal() bool { return EtatTerminal(e.Etat) }

// EcheanceDepassee : échéance locale de l'entrée contre l'horloge locale.
// Une échéance absente n'expire jamais ; une échéance illisible est
// traitée comme dépassée (fail-closed).
func EcheanceDepassee(e *EntreeReprise) bool {
	if e.Echeance == "" {
		return false
	}
	d, err := time.Parse(time.RFC3339, e.Echeance)
	if err != nil {
		return true
	}
	return time.Now().UTC().After(d)
}

// ---------------------------------------------------------------------------
// Contrat Reprise (T3)
// ---------------------------------------------------------------------------

// Reprise est le contrat commun du journal de reprise. Les modules
// (Connect, Bridge, A2A) branchent leur mécanisme d'émission propre
// AU-DESSUS : ce contrat garantit la durabilité de la réservation, le
// refus des conflits, le passage unique RESERVE -> EMIS (au plus une
// première émission par clé) et l'observabilité des états ; il n'émet
// jamais rien par lui-même.
//
//   - Reserver inscrit RESERVE (fsync) AVANT toute émission. Une clé déjà
//     présente avec la MÊME empreinte est idempotente : l'entrée existante
//     est rendue, aucune nouvelle ligne n'est écrite. Une empreinte
//     divergente est un conflit refusé (ErrConflitIdentifiant). Une clé
//     terminale ne se réserve jamais : l'entrée terminale est rendue telle
//     quelle, le consommateur n'émet plus.
//   - MarquerEmis arme la PREMIÈRE émission : seul l'appel qui fait passer
//     RESERVE -> EMIS obtient nil ; tout appel sur une entrée EMIS est
//     refusé (ErrTransitionInvalide), une entrée terminale également
//     (ErrEntreeTerminale). La ré-émission d'une entrée EMIS (reprise
//     d'un effet incertain) ne repasse PAS par MarquerEmis : la clé
//     exacte est rejouée et le service déduplique de son côté.
//   - Terminer inscrit un état terminal (RESOLU, ECHEC ou INCERTAIN) ;
//     un état terminal n'est jamais quitté.
//   - Consulter rend l'entrée d'une clé (ErrEntreeInconnue si absente) ;
//     EnAttente rend les entrées non terminales.
type Reprise interface {
	Reserver(cle, empreinte string, charge []byte, echeance string) (*EntreeReprise, error)
	MarquerEmis(cle string) error
	Terminer(cle, etat, detail string) error
	Consulter(cle string) (*EntreeReprise, error)
	EnAttente() []EntreeReprise
	Fermer() error
}

// ---------------------------------------------------------------------------
// Implémentation de référence : JournalReprise (JSONL append-only, fsync)
// ---------------------------------------------------------------------------

// JournalReprise : implémentation de référence du contrat Reprise —
// journal append-only JSONL, fsync après chaque écriture, mutex interne,
// compaction atomique des entrées terminales (plafond + rétention).
// Fail-closed : ouverture refusée sur ligne non conforme (aucune
// réparation), échec d'écriture = ErrJournalInviable.
type JournalReprise struct {
	mu        sync.Mutex
	chemin    string
	f         *os.File
	retention time.Duration
	plafond   int
	entrees   map[string]*EntreeReprise
}

// OuvrirJournalReprise charge le journal existant ou le crée. Plafond et
// rétention régissent la purge des entrées terminales (plafond < 1 = 4096 ;
// rétention <= 0 = 24 h).
func OuvrirJournalReprise(chemin string, plafond int, retention time.Duration) (*JournalReprise, error) {
	if chemin == "" {
		return nil, fmt.Errorf("%w : chemin du journal vide", ErrJournalInvalide)
	}
	if plafond < 1 {
		plafond = 4096
	}
	if retention <= 0 {
		retention = 24 * time.Hour
	}
	if err := os.MkdirAll(filepath.Dir(chemin), 0o700); err != nil {
		return nil, fmt.Errorf("%w : répertoire du journal inaccessible : %v", ErrJournalInvalide, err)
	}
	j := &JournalReprise{chemin: chemin, plafond: plafond, retention: retention, entrees: map[string]*EntreeReprise{}}
	data, err := os.ReadFile(chemin)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("%w : lecture impossible : %v", ErrJournalInvalide, err)
		}
		f, cerr := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
		if cerr != nil {
			return nil, fmt.Errorf("%w : création impossible : %v", ErrJournalInvalide, cerr)
		}
		j.f = f
		return j, nil
	}
	if err := j.charger(data); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(chemin, os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("%w : ouverture impossible : %v", ErrJournalInvalide, err)
	}
	j.f = f
	return j, nil
}

// charger : règle unique du journal invalide. Seule exception
// déterministe : la DERNIÈRE ligne tronquée (sans \n final : crash avant
// fsync, aucun traitement n'en a dépendu), ignorée. Une ligne complète
// mais non conforme est TOUJOURS un refus fail-closed.
func (j *JournalReprise) charger(data []byte) error {
	lignes := splitLignes(data)
	termineParNL := len(data) > 0 && data[len(data)-1] == '\n'
	for i, brut := range lignes {
		derniere := i == len(lignes)-1
		if len(brut) == 0 {
			if derniere {
				continue
			}
			return fmt.Errorf("%w : ligne vide en milieu de fichier (ligne %d)", ErrJournalInvalide, i+1)
		}
		var e EntreeReprise
		if err := json.Unmarshal(brut, &e); err != nil {
			if derniere && !termineParNL {
				continue // ligne partielle, jamais fsyncée
			}
			return fmt.Errorf("%w : ligne %d non conforme : %v", ErrJournalInvalide, i+1, err)
		}
		if e.SchemaVersion != schemaReprise {
			return fmt.Errorf("%w : schema_version=%d non admis (v1 uniquement, fail-closed)", ErrJournalInvalide, e.SchemaVersion)
		}
		if e.Cle == "" || e.Empreinte == "" || !etatRepriseConnu(e.Etat) || e.Tentatives < 1 || e.CreeLe == 0 {
			return fmt.Errorf("%w : ligne %d incomplète (cle/empreinte/etat/tentatives/cree_le)", ErrJournalInvalide, i+1)
		}
		copie := e
		j.entrees[e.Cle] = &copie
	}
	return nil
}

func splitLignes(data []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	var out [][]byte
	debut := 0
	for i := 0; i < len(data); i++ {
		if data[i] == '\n' {
			out = append(out, data[debut:i])
			debut = i + 1
		}
	}
	if debut < len(data) {
		out = append(out, data[debut:])
	}
	return out
}

// ecrire : append d'une ligne + fsync. Tout échec = ErrJournalInviable.
func (j *JournalReprise) ecrire(e *EntreeReprise) error {
	octets, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("%w : sérialisation : %v", ErrJournalInviable, err)
	}
	if _, err := j.f.Write(append(octets, '\n')); err != nil {
		return fmt.Errorf("%w : écriture : %v", ErrJournalInviable, err)
	}
	if err := j.f.Sync(); err != nil {
		return fmt.Errorf("%w : fsync : %v", ErrJournalInviable, err)
	}
	copie := *e
	j.entrees[e.Cle] = &copie
	return nil
}

// Reserver : contrat Reprise (voir doc de l'interface).
func (j *JournalReprise) Reserver(cle, empreinte string, charge []byte, echeance string) (*EntreeReprise, error) {
	if strings.TrimSpace(cle) == "" {
		return nil, ErrIdentifiantVide
	}
	if strings.TrimSpace(empreinte) == "" {
		return nil, ErrEmpreinteVide
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if existante, ok := j.entrees[cle]; ok {
		if existante.Empreinte != empreinte {
			return nil, fmt.Errorf("%w : clé %s déjà réservée avec une autre empreinte", ErrConflitIdentifiant, cle)
		}
		copie := *existante
		return &copie, nil
	}
	e := &EntreeReprise{
		SchemaVersion: schemaReprise,
		Cle:           cle,
		Empreinte:     empreinte,
		Etat:          EtatReserve,
		Tentatives:    1,
		CreeLe:        time.Now().UnixNano(),
		Charge:        charge,
		Echeance:      echeance,
	}
	if err := j.ecrire(e); err != nil {
		return nil, err
	}
	copie := *e
	return &copie, nil
}

// MarquerEmis : passage unique RESERVE -> EMIS (armement de la première
// émission). Refus sur entrée EMIS (ErrTransitionInvalide) ou terminale
// (ErrEntreeTerminale).
func (j *JournalReprise) MarquerEmis(cle string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.entrees[cle]
	if !ok {
		return ErrEntreeInconnue
	}
	if e.Terminal() {
		return ErrEntreeTerminale
	}
	if e.Etat == EtatEmis {
		return fmt.Errorf("%w : clé %s déjà EMIS (ré-émission sans MarquerEmis)", ErrTransitionInvalide, cle)
	}
	e.Etat = EtatEmis
	return j.ecrire(e)
}

// Terminer : inscription d'un état terminal. Refus sur état non terminal
// inconnu, entrée absente, ou entrée déjà terminale.
func (j *JournalReprise) Terminer(cle, etat, detail string) error {
	if !EtatTerminal(etat) {
		return fmt.Errorf("%w : %s n'est pas un état terminal", ErrTransitionInvalide, etat)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.entrees[cle]
	if !ok {
		return ErrEntreeInconnue
	}
	if e.Terminal() {
		return ErrEntreeTerminale
	}
	e.Etat = etat
	e.Detail = detail
	if err := j.ecrire(e); err != nil {
		return err
	}
	return j.compacter()
}

// Consulter : copie de l'entrée d'une clé.
func (j *JournalReprise) Consulter(cle string) (*EntreeReprise, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	e, ok := j.entrees[cle]
	if !ok {
		return nil, ErrEntreeInconnue
	}
	copie := *e
	return &copie, nil
}

// EnAttente : copies des entrées non terminales, triées par cree_le.
func (j *JournalReprise) EnAttente() []EntreeReprise {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]EntreeReprise, 0, len(j.entrees))
	for _, e := range j.entrees {
		if !e.Terminal() {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreeLe < out[b].CreeLe })
	return out
}

// compacter : entrées terminales plus anciennes que la rétention, quand le
// plafond est dépassé. Compaction atomique (tmp + rename + fsync
// répertoire). Appelée sous mutex après une écriture terminale.
func (j *JournalReprise) compacter() error {
	if len(j.entrees) <= j.plafond {
		return nil
	}
	maintenant := time.Now()
	var candidats []*EntreeReprise
	for _, e := range j.entrees {
		if e.Terminal() && maintenant.Sub(time.Unix(0, e.CreeLe)) >= j.retention {
			candidats = append(candidats, e)
		}
	}
	if len(candidats) == 0 {
		return nil
	}
	sort.Slice(candidats, func(a, b int) bool { return candidats[a].CreeLe < candidats[b].CreeLe })
	aSupprimer := len(j.entrees) - j.plafond
	if aSupprimer > len(candidats) {
		aSupprimer = len(candidats)
	}
	suppression := map[string]bool{}
	for _, e := range candidats[:aSupprimer] {
		suppression[e.Cle] = true
	}
	tmp := j.chemin + ".compact"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("%w : compaction : %v", ErrJournalInviable, err)
	}
	for _, e := range j.entrees {
		if suppression[e.Cle] {
			continue
		}
		octets, merr := json.Marshal(e)
		if merr != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("%w : compaction : %v", ErrJournalInviable, merr)
		}
		if _, err := f.Write(append(octets, '\n')); err != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("%w : compaction : %v", ErrJournalInviable, err)
		}
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("%w : compaction fsync : %v", ErrJournalInviable, err)
	}
	f.Close()
	j.f.Close()
	if err := os.Rename(tmp, j.chemin); err != nil {
		return fmt.Errorf("%w : compaction rename : %v", ErrJournalInviable, err)
	}
	dir, err := os.Open(filepath.Dir(j.chemin))
	if err != nil {
		return fmt.Errorf("%w : fsync répertoire : %v", ErrJournalInviable, err)
	}
	dir.Sync()
	dir.Close()
	nf, err := os.OpenFile(j.chemin, os.O_APPEND|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("%w : réouverture du journal : %v", ErrJournalInviable, err)
	}
	j.f = nf
	for cle := range suppression {
		delete(j.entrees, cle)
	}
	return nil
}

// Fermer : ferme le fichier (le verrou d'instance est libéré à part).
func (j *JournalReprise) Fermer() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f != nil {
		return j.f.Close()
	}
	return nil
}
