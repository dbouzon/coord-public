// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"database/sql"
	"errors"

	_ "modernc.org/sqlite"
)

// Registre des id : seuls les paquets acceptes y entrent, il survit au
// redemarrage (spec §6). Un rejet n'y laisse jamais de trace negative.
type Registre struct {
	db *sql.DB
}

// OuvrirRegistre ouvre (cree si besoin) la base SQLite du registre.
func OuvrirRegistre(chemin string) (*Registre, error) {
	db, err := sql.Open("sqlite", chemin+"?_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS paquets_acceptes (
		id TEXT PRIMARY KEY,
		empreinte TEXT NOT NULL,
		algo TEXT NOT NULL,
		horodatage TEXT NOT NULL)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Registre{db: db}, nil
}

// Fermer libere la base.
func (r *Registre) Fermer() error { return r.db.Close() }

// Ajouter consigne un paquet accepte. Retourne false si l'id y figure deja
// (l'appelant tranche alors DUPLICATE_ID ou ID_CONFLIT).
func (r *Registre) Ajouter(id, empreinte, algo, horodatage string) (bool, error) {
	res, err := r.db.Exec(`INSERT OR IGNORE INTO paquets_acceptes (id, empreinte, algo, horodatage) VALUES (?,?,?,?)`,
		id, empreinte, algo, horodatage)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return n > 0, nil
}

// EmpreinteDe retourne l'empreinte enregistree pour un id accepte.
func (r *Registre) EmpreinteDe(id string) (string, bool, error) {
	var e string
	err := r.db.QueryRow(`SELECT empreinte FROM paquets_acceptes WHERE id = ?`, id).Scan(&e)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return e, true, nil
}
{Ϳ