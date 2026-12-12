// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Liens magiques de connexion par email (M-COORD-AUTH-EMAIL-01, spec
// v0.3 PLAN_ACCEPTE). Table `liens_email` de la base clients (même
// fichier 0600, même single-writer, fail-closed) :
//
//   - le JETON n'est JAMAIS stocké : uniquement son sha256 (base64
//     standard, clé primaire) — la base compromise ne permet aucune
//     connexion ;
//   - expiration RFC3339 (15 min par défaut, max 30) ;
//   - usage unique : consommation ATOMIQUE (UPDATE ... WHERE consomme=0
//     ... RETURNING) — deux clics = le second est refusé ;
//   - un seul jeton actif par adresse : CreerLien invalide (consomme=1)
//     tout jeton précédent de la même adresse, dans la même transaction
//     que l'insertion ;
//   - purge des liens expirés de plus de 24 h à chaque demande
//     (empreinte minimale : la table ne garde rien d'inutile).
package clients

import (
	"database/sql"
	"errors"
	"time"
)

// ErrLienInconnu : hash absent, déjà consommé ou expiré (le consommateur
// ne distingue JAMAIS la cause : anti-énumération).
var ErrLienInconnu = errors.New("lien inconnu, consomme ou expire")

const schemaLiensEmail = `
CREATE TABLE IF NOT EXISTS liens_email (
  hash TEXT PRIMARY KEY,
  email TEXT NOT NULL,
  expiration TEXT NOT NULL,
  consomme INTEGER NOT NULL DEFAULT 0,
  cree TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_liens_email_email ON liens_email (email);
`

// assurerLiensEmail : crée la table si absente (idempotent, appelé à
// chaque opération : coût nul une fois la table en place).
func (b *Base) assurerLiensEmail() error {
	_, err := b.db.Exec(schemaLiensEmail)
	if err != nil {
		return errors.New("creation du schema liens_email impossible : " + err.Error())
	}
	return nil
}

// CreerLien : insère un nouveau lien et invalide atomiquement tout jeton
// précédent de la même adresse (un seul jeton actif, spec §3).
func (b *Base) CreerLien(hash, email string, expiration time.Time) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.assurerLiensEmail(); err != nil {
		return err
	}
	tx, err := b.db.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE liens_email SET consomme = 1 WHERE email = ? AND consomme = 0", email); err != nil {
		tx.Rollback()
		return err
	}
	if _, err := tx.Exec(`INSERT INTO liens_email (hash, email, expiration, consomme, cree)
		VALUES (?,?,?,0,?)`,
		hash, email, expiration.UTC().Format(time.RFC3339),
		time.Now().UTC().Format(time.RFC3339)); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// ConsommerLien : usage unique, ATOMIQUE. Renvoie l'adresse rattachée au
// lien si trouvé VIVANT et NON consommé, ErrLienInconnu sinon (jamais de
// distinction de cause vers l'appelant : anti-énumération).
func (b *Base) ConsommerLien(hash string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.assurerLiensEmail(); err != nil {
		return "", err
	}
	var email string
	err := b.db.QueryRow(`UPDATE liens_email SET consomme = 1
		WHERE hash = ? AND consomme = 0 AND expiration > ?
		RETURNING email`,
		hash, time.Now().UTC().Format(time.RFC3339)).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrLienInconnu
	}
	if err != nil {
		return "", err
	}
	return email, nil
}

// LienRecent : true si un lien a déjà été créé pour cette adresse dans
// la fenêtre (garde 1 email / adresse / 5 min, spec §3 — la limite
// compte les demandes, envoyées ou non).
func (b *Base) LienRecent(email string, fenetre time.Duration) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.assurerLiensEmail(); err != nil {
		return false, err
	}
	var n int
	err := b.db.QueryRow("SELECT COUNT(*) FROM liens_email WHERE email = ? AND cree > ?",
		email, time.Now().UTC().Add(-fenetre).Format(time.RFC3339)).Scan(&n)
	return n > 0, err
}

// CompterLiens : nombre de liens créés depuis l'instant donné (plafond
// horaire global, spec §3).
func (b *Base) CompterLiens(depuis time.Time) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.assurerLiensEmail(); err != nil {
		return 0, err
	}
	var n int
	err := b.db.QueryRow("SELECT COUNT(*) FROM liens_email WHERE cree > ?",
		depuis.UTC().Format(time.RFC3339)).Scan(&n)
	return n, err
}

// PurgerLiens : suppression des liens expirés depuis plus de 24 h
// (empreinte minimale ; appelée à chaque demande, best-effort).
func (b *Base) PurgerLiens(anciens time.Duration) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.assurerLiensEmail(); err != nil {
		return err
	}
	_, err := b.db.Exec("DELETE FROM liens_email WHERE expiration < ?",
		time.Now().UTC().Add(-anciens).Format(time.RFC3339))
	return err
}
