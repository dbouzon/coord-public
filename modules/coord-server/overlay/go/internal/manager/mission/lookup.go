// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

// Registre métier de lecture seule pour l'opération « mission-firefox.lookup »
// (issue #299) : index durable (owner_id, idempotency_key) -> job, distinct de
// la consultation d'état coord.lang.call.state.v1 indexée sur
// (demandeur, request_id). L'opération ne lance aucun job et n'appelle aucun
// LLM. Empreinte immuable pour la clé : même contenu -> job existant ;
// contenu différent -> CONFLIT. Métadonnées incomplètes ou registre
// indisponible -> état RECONCILIATION_REQUISE bloquant.

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
    "net/url"
    "path/filepath"
    "strings"
	"time"

	_ "modernc.org/sqlite"
)

// Codes figés de la recherche métier.
const (
	LookupTrouve           = "TROUVE"
	LookupInconnu          = "INCONNU"
	LookupConflit          = "CONFLIT_EMPREINTE"
	LookupReconciliation   = "RECONCILIATION_REQUISE"
)

// EntreeMetier : réservation métier persistante.
type EntreeMetier struct {
	OwnerID        string
	Cle            string
	Empreinte      string
	JobID          string
	Etat           string
	Metadonnees    string // JSON : instance_id HTTP, reçus, manifeste, SHA-256
	Horodatage     string
}

// ResultatLookup : réponse de la recherche (lecture seule).
type ResultatLookup struct {
	Code        string         `json:"code"`
	JobID       string         `json:"job_id,omitempty"`
	Etat        string         `json:"etat,omitempty"`
	Metadonnees json.RawMessage `json:"metadonnees,omitempty"`
}

// RegistreMetier : index durable (owner_id, idempotency_key).
type RegistreMetier struct {
	db *sql.DB
}

// OuvrirRegistreMetier ouvre (crée si besoin) l'index métier.
func OuvrirRegistreMetier(chemin string) (*RegistreMetier, error) {
	db, err := sql.Open("sqlite", chemin+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS reservations (
		owner_id TEXT NOT NULL,
		cle TEXT NOT NULL,
		empreinte TEXT NOT NULL,
		job_id TEXT NOT NULL,
		etat TEXT NOT NULL,
		metadonnees TEXT NOT NULL DEFAULT '',
		horodatage TEXT NOT NULL,
		PRIMARY KEY (owner_id, cle))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &RegistreMetier{db: db}, nil
}

// ouvrirExistant ne crée jamais de fichier ni de schéma. Une base absente ou
// vide ne constitue pas un registre métier valide.
func ouvrirExistant(chemin, mode string) (*sql.DB, error) {
    if !filepath.IsAbs(chemin) {
        return nil, errors.New("chemin absolu du registre requis")
    }
    // URI file: portable — Windows ("C:\...") exige un hôte vide et un
    // chemin absolu en slashes ("file:///C:/..."), sinon le lecteur lit
    // « C: » comme une autorité invalide.
    slash := filepath.ToSlash(chemin)
    if !strings.HasPrefix(slash, "/") { slash = "/" + slash }
    u := url.URL{Scheme: "file", Path: slash}
    q := u.Query()
    q.Set("mode", mode)
    q.Set("_pragma", "busy_timeout(5000)")
    u.RawQuery = q.Encode()
    db, err := sql.Open("sqlite", u.String())
    if err != nil { return nil, err }
    rows, err := db.Query("SELECT owner_id, cle, empreinte, job_id, etat, metadonnees, horodatage FROM reservations LIMIT 0")
    if err != nil { db.Close(); return nil, err }
    if err := rows.Close(); err != nil { db.Close(); return nil, err }
    return db, nil
}

// OuvrirRegistreMetierExistant est le chemin normal de démarrage.
func OuvrirRegistreMetierExistant(chemin string) (*RegistreMetier, error) {
    db, err := ouvrirExistant(chemin, "rw")
    if err != nil { return nil, err }
    return &RegistreMetier{db: db}, nil
}

// AutoriserSignature vérifie une réservation sans modifier le registre.
// Une nouvelle clé est autorisée pour open uniquement. Une clé déjà liée à
// un autre propriétaire est refusée, ainsi qu'une empreinte divergente.
func AutoriserSignature(chemin, owner, cle, empreinte, operation string) error {
    db, err := ouvrirExistant(chemin, "ro")
    if err != nil { return fmt.Errorf("registre indisponible: %w", err) }
    defer db.Close()
    var attendue string
    err = db.QueryRow("SELECT empreinte FROM reservations WHERE owner_id = ? AND cle = ?", owner, cle).Scan(&attendue)
    if err == nil {
        if attendue != empreinte { return errors.New("empreinte divergente") }
        return nil
    }
    if !errors.Is(err, sql.ErrNoRows) { return err }
    var autre int
    if err := db.QueryRow("SELECT COUNT(*) FROM reservations WHERE cle = ? AND owner_id <> ?", cle, owner).Scan(&autre); err != nil { return err }
    if autre != 0 { return errors.New("proprietaire divergent") }
    if operation != "mission-firefox.open" { return errors.New("reservation inconnue") }
    return nil
}

// Fermer libère la base.
func (r *RegistreMetier) Fermer() error { return r.db.Close() }

// Enregistrer réserve durablement (owner_id, cle) avant tout effet. INSERT OR
// IGNORE + relecture atomique : un concurrent qui a déjà inséré la clé gagne.
func (r *RegistreMetier) Enregistrer(ownerID, cle, empreinte, jobID, etat string, metadonnees json.RawMessage) (bool, error) {
	horo := time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
	meta := ""
	if len(metadonnees) > 0 {
		meta = string(metadonnees)
	}
	tx, err := r.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT OR IGNORE INTO reservations
		(owner_id, cle, empreinte, job_id, etat, metadonnees, horodatage)
		VALUES (?,?,?,?,?,?,?)`, ownerID, cle, empreinte, jobID, etat, meta, horo)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		if err := tx.Commit(); err != nil {
			return false, err
		}
		return true, nil
	}
	return false, tx.Commit()
}

// DefinirJob : après un lancement réussi, relie durablement la réservation à
// l'identifiant RÉEL du job Mission A. Avant cet appel, la réservation a un
// job_id vide -> Lookup retourne RECONCILIATION_REQUISE (jamais de job
// inexistant annoncé après crash).
func (r *RegistreMetier) DefinirJob(ownerID, cle, jobID, etat string) error {
	res, err := r.db.Exec(`UPDATE reservations SET job_id = ?, etat = ?
		WHERE owner_id = ? AND cle = ? AND job_id = ''`, jobID, etat, ownerID, cle)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return fmt.Errorf("réservation %s/%s introuvable ou déjà liée", ownerID, cle)
	}
	return nil
}

// Lookup : recherche en lecture seule par (owner_id, cle) avec comparaison
// d'empreinte. Ne lance rien, ne modifie rien. Une absence de résultat ne
// prouve pas que le lancement n'a jamais eu lieu.
func (r *RegistreMetier) Lookup(ownerID, cle, empreinte string) (ResultatLookup, error) {
	var e EntreeMetier
	err := r.db.QueryRow(`SELECT owner_id, cle, empreinte, job_id, etat, metadonnees, horodatage
		FROM reservations WHERE owner_id = ? AND cle = ?`, ownerID, cle).
		Scan(&e.OwnerID, &e.Cle, &e.Empreinte, &e.JobID, &e.Etat, &e.Metadonnees, &e.Horodatage)
	if errors.Is(err, sql.ErrNoRows) {
		return ResultatLookup{Code: LookupInconnu}, nil
	}
	if err != nil {
		// Registre illisible : intégrité incertaine, état bloquant.
		return ResultatLookup{Code: LookupReconciliation}, fmt.Errorf("registre metier illisible: %w", err)
	}
	if e.Empreinte != empreinte {
		return ResultatLookup{Code: LookupConflit}, nil
	}
	if e.JobID == "" || e.Etat == "" {
		return ResultatLookup{Code: LookupReconciliation}, nil
	}
	var meta json.RawMessage
	if e.Metadonnees != "" {
		meta = json.RawMessage(e.Metadonnees)
	}
	return ResultatLookup{Code: LookupTrouve, JobID: e.JobID, Etat: e.Etat, Metadonnees: meta}, nil
}

