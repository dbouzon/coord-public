// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Journal d'appels du client (T3) : append-only JSONL, fsync après chaque
// écriture, compaction atomique. Comportements repris du journal
// d'idempotence du SDK v0.5 (go/pkg/coordclient, §5.3) adaptés au contrat
// d'appel SPEC-COORD-LANG-APPEL-01 : la clé de reprise est le couple
// (depart, request_id), l'empreinte d'appel celle de (operation, params).

// États d'une entrée d'appel. RESERVE est posé (fsync) AVANT toute
// émission ; EMIS après un reçu d'admission accepté, résultat inconnu ;
// les trois états terminaux ne donnent lieu à aucune action de reprise.
const (
	etatReserve   = "RESERVE"   // réservé avant émission
	etatEmis      = "EMIS"      // admission acquise, trame retour inconnue
	etatRésolu    = "RESOLU"    // résultat SUCCEEDED journalisé (terminal)
	etatÉchec     = "ECHEC"     // échec définitif journalisé (terminal)
	etatIncertain = "INCERTAIN" // issue indéterminée, échéance dépassée (terminal)
)

var etatsTerminaux = map[string]bool{
	etatRésolu: true, etatÉchec: true, etatIncertain: true,
}

var etatsConnus = map[string]bool{
	etatReserve: true, etatEmis: true, etatRésolu: true, etatÉchec: true, etatIncertain: true,
}

// schemaJournal : version du format de ligne. Toute évolution future =
// incrément, refusé fail-closed par cette version.
const schemaJournal = 1

// entreeAppel : une ligne du journal (la dernière ligne d'un même
// request_id fait foi, append-only).
type entreeAppel struct {
	SchemaVersion int             `json:"schema_version"`
	RequestID     string          `json:"request_id"`
	Etat          string          `json:"etat"`
	Tentatives    int             `json:"tentatives"`
	CreatedAt     int64           `json:"created_at"` // epoch ns
	Arrivee       string          `json:"arrivee,omitempty"`
	Charge        json.RawMessage `json:"charge,omitempty"` // octets exacts de coord.lang.call.v1
	DeadlineAt    string          `json:"deadline_at,omitempty"`
	Statut        string          `json:"statut,omitempty"` // dernier statut distant observé
	Detail        string          `json:"detail,omitempty"`
}

func (e *entreeAppel) terminal() bool { return etatsTerminaux[e.Etat] }

// journalAppels : journal append-only fsync, mutex interne. Fail-closed :
// un journal non conforme interdit l'ouverture (aucune réparation
// automatique) ; un échec d'écriture est JOURNAL_INVIABLE (arrêt immédiat).
type journalAppels struct {
	mu        sync.Mutex
	chemin    string
	f         *os.File
	retention time.Duration
	plafond   int
	entrees   map[string]*entreeAppel
}

// ouvrirJournalAppels : charge le journal existant ou le crée. Plafond et
// rétention régissent la purge des entrées terminales.
func ouvrirJournalAppels(chemin string, plafond int, retention time.Duration) (*journalAppels, error) {
	if chemin == "" {
		return nil, fmt.Errorf("%w : chemin du journal vide", ErrConfig)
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
	j := &journalAppels{
		chemin: chemin, plafond: plafond, retention: retention,
		entrees: map[string]*entreeAppel{},
	}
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
// déterministe : la DERNIÈRE ligne tronquée (sans \\n final : crash avant
// fsync, aucun traitement n'en a dépendu), ignorée. Une ligne complète
// mais non conforme est TOUJOURS un refus fail-closed.
func (j *journalAppels) charger(data []byte) error {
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
		var e entreeAppel
		if err := json.Unmarshal(brut, &e); err != nil {
			if derniere && !termineParNL {
				continue // ligne partielle, jamais fsyncée
			}
			return fmt.Errorf("%w : ligne %d non conforme : %v", ErrJournalInvalide, i+1, err)
		}
		if e.SchemaVersion != schemaJournal {
			return fmt.Errorf("%w : schema_version=%d non admis (v1 uniquement, fail-closed)", ErrJournalInvalide, e.SchemaVersion)
		}
		if e.RequestID == "" || !etatsConnus[e.Etat] || e.Tentatives < 1 || e.CreatedAt == 0 {
			return fmt.Errorf("%w : ligne %d incomplète (request_id/etat/tentatives/created_at)", ErrJournalInvalide, i+1)
		}
		copie := e
		j.entrees[e.RequestID] = &copie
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

// ecrire : append d'une ligne + fsync. Tout échec = JOURNAL_INVIABLE
// (fail-closed, jamais de succès silencieux).
func (j *journalAppels) ecrire(e *entreeAppel) error {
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
	j.entrees[e.RequestID] = &copie
	return nil
}

// transition : écrit la ligne mise à jour (append-only), dernière fait foi.
func (j *journalAppels) transition(e *entreeAppel) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.ecrire(e)
}

// lire : copie de l'entrée (nil si absente).
func (j *journalAppels) lire(id string) *entreeAppel {
	j.mu.Lock()
	defer j.mu.Unlock()
	if e, ok := j.entrees[id]; ok {
		copie := *e
		return &copie
	}
	return nil
}

// toutes : copie des entrées, triées par created_at (ordre total).
func (j *journalAppels) toutes() []*entreeAppel {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*entreeAppel, 0, len(j.entrees))
	for _, e := range j.entrees {
		copie := *e
		out = append(out, &copie)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt < out[b].CreatedAt })
	return out
}

// taille : nombre d'entrées.
func (j *journalAppels) taille() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.entrees)
}

// reserver : écrit RESERVE (tentatives=1) AVANT toute émission.
func (j *journalAppels) reserver(id, arrivee string, charge json.RawMessage, deadline string) error {
	return j.transition(&entreeAppel{
		SchemaVersion: schemaJournal,
		RequestID:     id,
		Etat:          etatReserve,
		Tentatives:    1,
		CreatedAt:     time.Now().UnixNano(),
		Arrivee:       arrivee,
		Charge:        charge,
		DeadlineAt:    deadline,
	})
}

// purger : entrées terminales, plus anciennes que la rétention, plafond
// dépassé. Compaction atomique (tmp + rename + fsync répertoire).
func (j *journalAppels) purger() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.entrees) <= j.plafond {
		return nil
	}
	maintenant := time.Now()
	var candidats []*entreeAppel
	for _, e := range j.entrees {
		if e.terminal() && maintenant.Sub(time.Unix(0, e.CreatedAt)) >= j.retention {
			candidats = append(candidats, e)
		}
	}
	if len(candidats) == 0 {
		return nil
	}
	sort.Slice(candidats, func(a, b int) bool { return candidats[a].CreatedAt < candidats[b].CreatedAt })
	aSupprimer := len(j.entrees) - j.plafond
	if aSupprimer > len(candidats) {
		aSupprimer = len(candidats)
	}
	suppression := map[string]bool{}
	for _, e := range candidats[:aSupprimer] {
		suppression[e.RequestID] = true
	}
	tmp := j.chemin + ".compact"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("%w : compaction : %v", ErrJournalInviable, err)
	}
	for _, e := range j.entrees {
		if suppression[e.RequestID] {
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
	for id := range suppression {
		delete(j.entrees, id)
	}
	return nil
}

// fermer : ferme le fichier (le verrou d'instance est libéré à part).
func (j *journalAppels) fermer() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f != nil {
		return j.f.Close()
	}
	return nil
}
