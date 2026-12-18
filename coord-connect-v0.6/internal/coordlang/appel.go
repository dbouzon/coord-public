// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

// Contrat d'appel et reprise (SPEC-COORD-LANG-APPEL-01) : charges typées,
// empreinte d'opération et registre d'appel durable. La clé d'appel est
// (demandeur, request_id) ; l'empreinte JCS de [operation, params] tranche les
// conflits. Inscription durable AVANT l'effet externe, résultat terminal
// persisté AVANT son envoi, transition ACCEPTED -> RUNNING atomique contre
// la double exécution. Une clé absente après expiration ne justifie jamais
// une nouvelle exécution.

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/dbouzon/coord-public/coord-connect-v0.6/internal/jcs"
)

// Statuts d'appel (§2) et codes d'erreur figés.
const (
	AppelAccepté     = "ACCEPTED"
	AppelRunning     = "RUNNING"
	AppelRéussi      = "SUCCEEDED"
	AppelÉchoué      = "FAILED"
	AppelInconnu     = "UNKNOWN"
	AppelExpiré      = "EXPIRED" // tombstone : clé purgée, jamais réexécutée
	CodeConflitAppel = "REQUEST_CONFLICT"

	TypeCallV1       = "coord.lang.call.v1"
	TypeCallResultV1 = "coord.lang.call.result.v1"
	TypeCallErrorV1  = "coord.lang.call.error.v1"
	TypeCallStateV1  = "coord.lang.call.state.v1"
)

// ChargeAppel : charge coord.lang.call.v1 d'une intention DEMANDE.
type ChargeAppel struct {
	Type       string          `json:"type"`
	RequestID  string          `json:"request_id"`
	Operation  string          `json:"operation"`
	Params     json.RawMessage `json:"params"`
	DeadlineAt string          `json:"deadline_at"`
}

// ChargeRésultatAppel : charge coord.lang.call.result.v1 (intention CONTRIBUTION).
type ChargeRésultatAppel struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"`
	Status    string          `json:"status"`
	Result    json.RawMessage `json:"result,omitempty"`
}

// ChargeErreurAppel : charge coord.lang.call.error.v1 (intention ECHEC_TECHNIQUE).
type ChargeErreurAppel struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	Code      string `json:"code"`
}

// ChargeÉtatAppel : charge coord.lang.call.state.v1 (intention INFO).
type ChargeÉtatAppel struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id"`
	Status    string `json:"status"`
}

// ValiderChargeAppel : forme figée de la demande (schéma call.schema.json).
func (c *ChargeAppel) Valider() error {
	if c.Type != TypeCallV1 {
		return errors.New("appel : type != coord.lang.call.v1")
	}
	if !uuidRe.MatchString(c.RequestID) {
		return errors.New("appel : request_id non UUID")
	}
	if c.Operation == "" || len(c.Operation) > 128 {
		return errors.New("appel : operation hors 1..128")
	}
	if len(c.Params) == 0 || string(c.Params) == "null" {
		return errors.New("appel : params objet requis")
	}
	if _, err := time.Parse(time.RFC3339, c.DeadlineAt); err != nil {
		return errors.New("appel : deadline_at non RFC3339")
	}
	return nil
}

// formatHorodatage : UTC à nanosecondes fixes, ordre lexicographique exact
// (RFC3339 tronqué à la seconde casserait la comparaison des purges).
func formatHorodatage(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000000Z")
}

// EmpreinteAppel : empreinte immuable de l'opération et des paramètres (JCS).
func EmpreinteAppel(operation string, params json.RawMessage) (string, error) {
	var p any
	if err := json.Unmarshal(params, &p); err != nil {
		return "", err
	}
	can, err := jcs.Canonical([]any{operation, p})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(can)
	return AlgoEmpreinte + ":" + hex.EncodeToString(sum[:]), nil
}

// Appel : ligne du registre d'appel.
type Appel struct {
	Demandeur  string
	RequestID  string
	Empreinte  string
	Statut     string
	Resultat   string // JSON, vide sauf résultat terminal persisté
	Code       string // code d'erreur terminal, vide sinon
	Deadline   string
	Horodatage string
}

// RegistreAppels : registre durable des appels (SQLite, survit au redémarrage).
type RegistreAppels struct {
	db *sql.DB
	// Retention : durée de conservation d'une clé après son horodatage ;
	// 0 = illimitée (le pilote fixe la rétention avant recette, §3).
	Retention time.Duration
	// TailleMax : plafond de lignes ; 0 = pas de plafond imposé ici.
	TailleMax int64
	// PanneTerminer : injection de panne déterministe (recette) — Terminer
	// échoue, aucun résultat terminal ne doit alors être envoyé.
	PanneTerminer bool
	// HookApresCheckExpiré : hook de test, appelé dans la transaction
	// d'enregistrement après le contrôle de tombstone et avant l'insertion.
	HookApresCheckExpiré func()
}

// OuvrirRegistreAppels ouvre (crée si besoin) le registre des appels.
func OuvrirRegistreAppels(chemin string) (*RegistreAppels, error) {
	// _txlock=immediate : toute transaction prend le verrou d'écriture
	// immédiatement (BEGIN IMMEDIATE), sérialisant Enregistrer et Purger.
	db, err := sql.Open("sqlite", chemin+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_txlock=immediate")
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS appels (
		demandeur TEXT NOT NULL,
		request_id TEXT NOT NULL,
		empreinte TEXT NOT NULL,
		statut TEXT NOT NULL,
		resultat TEXT NOT NULL DEFAULT '',
		code TEXT NOT NULL DEFAULT '',
		deadline TEXT NOT NULL,
		horodatage TEXT NOT NULL,
		PRIMARY KEY (demandeur, request_id))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	// Tombstones : une clé purgée reste connue et ne peut jamais être
	// recréée pour une nouvelle exécution (§3).
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS appels_expires (
		demandeur TEXT NOT NULL,
		request_id TEXT NOT NULL,
		empreinte TEXT NOT NULL,
		expire_le TEXT NOT NULL,
		PRIMARY KEY (demandeur, request_id))`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &RegistreAppels{db: db}, nil
}

// Fermer libère la base.
func (r *RegistreAppels) Fermer() error { return r.db.Close() }

// Enregistrer : inscription durable AVANT tout effet externe. Le contrôle de
// la tombstone et l'insertion sont ATOMIQUES (transaction IMMEDIATE) : une
// purge concurrente ne peut pas s'intercaler et faire réussir l'insertion
// d'une clé expirée. Retourne l'appel existant (créé=false) si la clé est
// déjà connue, ou la tombstone (créé=false, expiré=true) si la clé a été
// purgée : une clé expirée ne déclenche JAMAIS de nouvelle exécution (§3).
func (r *RegistreAppels) Enregistrer(demandeur, requestID, empreinte, deadline string) (a *Appel, créé bool, expiré bool, err error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, false, false, err
	}
	defer tx.Rollback()
	// tombstone d'abord : une clé purgée ne peut JAMAIS être recréée (§3).
	var emp, expireLe string
	err = tx.QueryRow(`SELECT empreinte, expire_le FROM appels_expires
		WHERE demandeur = ? AND request_id = ?`, demandeur, requestID).
		Scan(&emp, &expireLe)
	if err == nil {
		if err := tx.Commit(); err != nil {
			return nil, false, false, err
		}
		return &Appel{Demandeur: demandeur, RequestID: requestID, Empreinte: emp,
			Statut: AppelExpiré, Horodatage: expireLe}, false, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, false, err
	}
	if r.HookApresCheckExpiré != nil {
		r.HookApresCheckExpiré() // fenêtre testée : la purge concurrente est bloquée par le verrou
	}
	horodatage := formatHorodatage(time.Now())
	res, err := tx.Exec(`INSERT OR IGNORE INTO appels
		(demandeur, request_id, empreinte, statut, resultat, code, deadline, horodatage)
		VALUES (?,?,?,?,?,?,?,?)`,
		demandeur, requestID, empreinte, AppelAccepté, "", "", deadline, horodatage)
	if err != nil {
		return nil, false, false, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		if err := tx.Commit(); err != nil {
			return nil, false, false, err
		}
		return &Appel{Demandeur: demandeur, RequestID: requestID, Empreinte: empreinte,
			Statut: AppelAccepté, Deadline: deadline, Horodatage: horodatage}, true, false, nil
	}
	var empStockee, statut, resultat, code, dl, horo string
	err = tx.QueryRow(`SELECT empreinte, statut, resultat, code, deadline, horodatage FROM appels
		WHERE demandeur = ? AND request_id = ?`, demandeur, requestID).
		Scan(&empStockee, &statut, &resultat, &code, &dl, &horo)
	if err != nil {
		return nil, false, false, fmt.Errorf("appel : clé %s/%s illisible après tentative d'insertion: %w", demandeur, requestID, err)
	}
	if err := tx.Commit(); err != nil {
		return nil, false, false, err
	}
	return &Appel{Demandeur: demandeur, RequestID: requestID, Empreinte: empStockee,
		Statut: statut, Resultat: resultat, Code: code, Deadline: dl, Horodatage: horo}, false, false, nil
}

// PasserRunning : transition atomique ACCEPTED -> RUNNING ; un seul
// concurrent gagne (RowsAffected == 1), les autres voient false.
func (r *RegistreAppels) PasserRunning(demandeur, requestID string) (bool, error) {
	res, err := r.db.Exec(`UPDATE appels SET statut = ? WHERE demandeur = ? AND request_id = ? AND statut = ?`,
		AppelRunning, demandeur, requestID, AppelAccepté)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Terminer : persiste le résultat terminal AVANT son envoi. L'appelant doit
// vérifier l'erreur : sans persistance confirmée, aucun résultat n'est envoyé.
func (r *RegistreAppels) Terminer(demandeur, requestID, statut, resultat, code string) error {
	if r.PanneTerminer {
		return errors.New("panne de persistance injectée")
	}
	res, err := r.db.Exec(`UPDATE appels SET statut = ?, resultat = ?, code = ?
		WHERE demandeur = ? AND request_id = ? AND statut IN (?, ?)`,
		statut, resultat, code, demandeur, requestID, AppelAccepté, AppelRunning)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		// zéro ligne modifiée : rien n'a été persisté, aucun résultat ne
		// peut être annoncé (la ligne a pu disparaître, ex. purge concurrente)
		return fmt.Errorf("appel : aucune ligne terminée pour %s/%s", demandeur, requestID)
	}
	return nil
}

// Consulter : état enregistré d'une clé d'appel.
func (r *RegistreAppels) Consulter(demandeur, requestID string) (*Appel, bool, error) {
	var a Appel
	err := r.db.QueryRow(`SELECT demandeur, request_id, empreinte, statut, resultat, code, deadline, horodatage
		FROM appels WHERE demandeur = ? AND request_id = ?`, demandeur, requestID).
		Scan(&a.Demandeur, &a.RequestID, &a.Empreinte, &a.Statut, &a.Resultat, &a.Code, &a.Deadline, &a.Horodatage)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &a, true, nil
}

// Purger : expiration des clés selon la rétention fixée (§3). Les clés purgées
// passent en tombstone (appels_expires) : elles restent connues et une
// nouvelle DEMANDE portant la même clé ne peut plus recréer la ligne ni
// déclencher une seconde exécution.
func (r *RegistreAppels) Purger(avant time.Time) (int64, error) {
	if r.Retention <= 0 {
		return 0, nil
	}
	limite := formatHorodatage(avant.Add(-r.Retention))
	// IMMEDIATE : sérialise avec Enregistrer, la tombstone et la suppression
	// sont atomiques ; seules les lignes TERMINALES sont purgées, les appels
	// en cours (ACCEPTED/RUNNING) sont protégés.
	tx, err := r.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	terminaux := "'" + AppelRéussi + "','" + AppelÉchoué + "'"
	if _, err := tx.Exec(`INSERT OR IGNORE INTO appels_expires
		(demandeur, request_id, empreinte, expire_le)
		SELECT demandeur, request_id, empreinte, ? FROM appels
		WHERE horodatage < ? AND statut IN (`+terminaux+`)`,
		formatHorodatage(avant), limite); err != nil {
		return 0, err
	}
	res, err := tx.Exec(`DELETE FROM appels WHERE horodatage < ? AND statut IN (`+terminaux+`)`, limite)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
