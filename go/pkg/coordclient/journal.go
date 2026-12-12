// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// États d'entrée du journal (§5.3). Sources uniques des transitions :
// §5.4 en boucle, §5.5 au démarrage.
const (
	EtatReserve        = "RESERVE"
	EtatErreur1        = "ERREUR_1"
	EtatExecute        = "EXECUTE"
	EtatAcquitte       = "ACQUITTE"
	EtatEchecSignale   = "ECHEC_SIGNALE"
	EtatEchecASignaler = "ECHEC_A_SIGNALER"
	EtatAckIntrouvable = "ACK_INTROUVABLE"
	EtatReponseRejetee = "REPONSE_REJETEE"
	EtatAdresseRefusee = "ADRESSE_REFUSEE"
)

// etatsTerminaux : purgeables (§5.3 prédicat de purge).
var etatsTerminaux = map[string]bool{
	EtatAcquitte:       true,
	EtatEchecSignale:   true,
	EtatAckIntrouvable: true,
	EtatReponseRejetee: true,
	EtatAdresseRefusee: true,
}

// schemaJournal : version du format de ligne (§5.3). Toute évolution
// future = incrément, refusé fail-closed par cette version.
const schemaJournal = 1

// entreeJournal : une ligne du journal (§5.3, format v1).
type entreeJournal struct {
	SchemaVersion  int             `json:"schema_version"`
	ID             string          `json:"id"`
	Etat           string          `json:"etat"`
	Tentatives     int             `json:"tentatives"`
	CreatedAt      int64           `json:"created_at"`                // epoch ns
	ReponsePending []byte          `json:"reponse_pending,omitempty"` // octets exacts du dépôt
	ReponseID      string          `json:"reponse_id,omitempty"`      // id du paquet réponse
	PaquetSource   []byte          `json:"paquet_source,omitempty"`   // paquet livré (reprise ERREUR_1, §5.5)
	Arrivee        string          `json:"arrivee,omitempty"`         // process du paquet source (routage du signal)
	Echec          json.RawMessage `json:"echec,omitempty"`           // payload ECHEC_TECHNIQUE conservé
	Detail         string          `json:"detail,omitempty"`
}

func (e *entreeJournal) terminal() bool { return etatsTerminaux[e.Etat] }

var etatsConnus = map[string]bool{
	EtatReserve: true, EtatErreur1: true, EtatExecute: true, EtatAcquitte: true,
	EtatEchecSignale: true, EtatEchecASignaler: true, EtatAckIntrouvable: true,
	EtatReponseRejetee: true, EtatAdresseRefusee: true,
}

// journal : journal d'idempotence append-only JSONL, fsync après chaque
// écriture, compaction atomique (§5.3).
type journal struct {
	mu        sync.Mutex
	chemin    string
	f         *os.File
	horloge   Horloge
	alertes   *alertes
	retention time.Duration
	plafond   int
	entrees   map[string]*entreeJournal
}

// ouvrirJournal : charge le journal existant (règle unique du journal
// invalide, fail-closed : aucune réparation automatique) ou le crée.
func ouvrirJournal(chemin string, horloge Horloge, alertes *alertes, retention time.Duration, plafond int) (*journal, error) {
	if err := os.MkdirAll(filepath.Dir(chemin), 0o700); err != nil {
		return nil, fmt.Errorf("%w : répertoire du journal inaccessible : %v", ErrJournalInvalide, err)
	}
	j := &journal{
		chemin: chemin, horloge: horloge, alertes: alertes,
		retention: retention, plafond: plafond,
		entrees: map[string]*entreeJournal{},
	}
	data, err := os.ReadFile(chemin)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("%w : lecture impossible : %v", ErrJournalInvalide, err)
		}
		f, err := os.OpenFile(chemin, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return nil, fmt.Errorf("%w : création impossible : %v", ErrJournalInvalide, err)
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

// charger : règle unique du journal invalide (§5.3). Seule exception
// déterministe : la DERNIÈRE ligne tronquée (crash avant fsync).
func (j *journal) charger(data []byte) error {
	lignes := splitLignes(data)
	for i, brut := range lignes {
		derniere := i == len(lignes)-1
		if len(brut) == 0 {
			if derniere {
				continue // fin de fichier naturelle
			}
			return fmt.Errorf("%w : ligne vide en milieu de fichier (ligne %d)", ErrJournalInvalide, i+1)
		}
		var e entreeJournal
		if err := json.Unmarshal(brut, &e); err != nil {
			if derniere {
				// Cas unique d'exception : dernière ligne tronquée (jamais
				// fsyncée, aucun traitement n'en a dépendu). WARN + ignorée.
				j.alertes.warn("JOURNAL_DERNIERE_LIGNE_TRONQUEE",
					"dernière ligne du journal ignorée (crash avant fsync, §5.3)")
				continue
			}
			return fmt.Errorf("%w : ligne %d non conforme : %v", ErrJournalInvalide, i+1, err)
		}
		if e.SchemaVersion != schemaJournal {
			return fmt.Errorf("%w : schema_version=%d non admis (v1 uniquement, fail-closed)", ErrJournalInvalide, e.SchemaVersion)
		}
		if e.ID == "" || !etatsConnus[e.Etat] || e.Tentatives < 1 || e.CreatedAt == 0 {
			return fmt.Errorf("%w : ligne %d incomplète (id/etat/tentatives/created_at)", ErrJournalInvalide, i+1)
		}
		copie := e // append-only : une même entrée a plusieurs lignes, la dernière fait foi
		j.entrees[e.ID] = &copie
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
		out = append(out, data[debut:]) // dernière ligne sans \n final
	}
	return out
}

// ecrire : append d'une ligne + fsync. Tout échec = JOURNAL_INVIABLE
// (fail-closed, jamais de succès silencieux, §5.3).
func (j *journal) ecrire(e *entreeJournal) error {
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
	j.entrees[e.ID] = &copie
	return nil
}

// transition : écrit la ligne mise à jour (append-only).
func (j *journal) transition(e *entreeJournal) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.ecrire(e)
}

// lire : copie de l'entrée (nil si absente).
func (j *journal) lire(id string) *entreeJournal {
	j.mu.Lock()
	defer j.mu.Unlock()
	if e, ok := j.entrees[id]; ok {
		copie := *e
		return &copie
	}
	return nil
}

// toutes : copie des entrées, triées par created_at (ordre total, §5.3).
func (j *journal) toutes() []*entreeJournal {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]*entreeJournal, 0, len(j.entrees))
	for _, e := range j.entrees {
		copie := *e
		out = append(out, &copie)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].CreatedAt < out[b].CreatedAt })
	return out
}

// taille : nombre d'entrées.
func (j *journal) taille() int {
	j.mu.Lock()
	defer j.mu.Unlock()
	return len(j.entrees)
}

// reserver : écrit RESERVE (tentatives=1) AVANT toute action à effet
// externe ou facturable (§5.3).
func (j *journal) reserver(id string, paquetSource []byte) error {
	return j.transition(&entreeJournal{
		SchemaVersion: schemaJournal,
		ID:            id,
		Etat:          EtatReserve,
		Tentatives:    1,
		CreatedAt:     j.horloge.Maintenant().UnixNano(),
		PaquetSource:  paquetSource,
	})
}

// purger : éligibilité stricte (§5.3) : terminale ET plus ancienne ET
// plafond dépassé ET âge >= rétention. Compaction atomique (tmp+rename)
// + fsync du répertoire parent. JOURNAL_SATURE dédupliqué si aucun
// candidat éligible.
func (j *journal) purger() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if len(j.entrees) <= j.plafond {
		return nil
	}
	maintenant := j.horloge.Maintenant()
	var candidats []*entreeJournal
	for _, e := range j.entrees {
		if e.terminal() && maintenant.Sub(time.Unix(0, e.CreatedAt)) >= j.retention {
			candidats = append(candidats, e)
		}
	}
	sort.Slice(candidats, func(a, b int) bool { return candidats[a].CreatedAt < candidats[b].CreatedAt })
	aSupprimer := len(j.entrees) - j.plafond
	if len(candidats) == 0 {
		j.alertes.warn("JOURNAL_SATURE",
			fmt.Sprintf("plafond %d dépassé (%d entrées), aucune éligible à la purge", j.plafond, len(j.entrees)))
		return nil
	}
	if aSupprimer > len(candidats) {
		aSupprimer = len(candidats)
	}
	suppression := map[string]bool{}
	for _, e := range candidats[:aSupprimer] {
		suppression[e.ID] = true
	}
	// Compaction atomique : fichier temporaire + rename + fsync répertoire.
	tmp := j.chemin + ".compact"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("%w : compaction : %v", ErrJournalInviable, err)
	}
	for _, e := range j.entrees {
		if suppression[e.ID] {
			continue
		}
		octets, err := json.Marshal(e)
		if err != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("%w : compaction : %v", ErrJournalInviable, err)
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
func (j *journal) fermer() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.f != nil {
		return j.f.Close()
	}
	return nil
}
