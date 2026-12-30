// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"database/sql"
	"encoding/json"
	"errors"

	_ "modernc.org/sqlite"
)

// ErrAckIdInconnu : aucun paquet livre sous cet id pour cette adresse.
var ErrAckIdInconnu = errors.New("ACK_ID_INCONNU")

// Registre des id : seuls les paquets acceptes y entrent, il survit au
// redemarrage (spec §6). Un rejet n'y laisse jamais de trace negative.
// La table livraisons est la boite durable : une livraison y reste jusqu'a
// acquittement metier (ACK), la lecture est repetable apres crash et avant
// ACK, l'ACK est idempotent (décision pilote #288).
type Registre struct {
	db *sql.DB
}

// OuvrirRegistre ouvre (cree si besoin) la base SQLite du registre.
func OuvrirRegistre(chemin string) (*Registre, error) {
	db, err := sql.Open("sqlite", chemin+"?_pragma=journal_mode(WAL)&_pragma=synchronous(FULL)")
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
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS livraisons (
		adresse TEXT NOT NULL,
		paquet_id TEXT NOT NULL,
		paquet TEXT NOT NULL,
		statut TEXT NOT NULL,
		livre_le TEXT NOT NULL,
		ack_le TEXT,
		PRIMARY KEY (adresse, paquet_id))`)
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

// Livraison prepare une copie a adresser dans la transaction d'admission.
type livraison struct {
    adresse string
    livre Livre
    date string
}

// admettre inscrit les paquets et toutes leurs livraisons dans une transaction.
// Aucune acceptation ne subsiste si une insertion echoue.
func (r *Registre) admettre(paquets []Paquet, livraisons []livraison) error {
    tx, err := r.db.Begin()
    if err != nil { return err }
    defer tx.Rollback()
    for _, p := range paquets {
        if _, err = tx.Exec(`INSERT INTO paquets_acceptes (id,empreinte,algo,horodatage) VALUES(?,?,?,?)`,
            p.ID,p.Empreinte,AlgoEmpreinte,p.Horodatage); err != nil { return err }
    }
    for _, l := range livraisons {
        brut, err := json.Marshal(l.livre.Paquet)
        if err != nil { return err }
        if _, err = tx.Exec(`INSERT INTO livraisons (adresse,paquet_id,paquet,statut,livre_le)
            VALUES(?,?,?,?,?)`,l.adresse,l.livre.Paquet.ID,brut,l.livre.Statut,l.date); err != nil { return err }
    }
    return tx.Commit()
}

// ProchaineLivraison : lecture REPEATABLE de la tete de boite non acquittee.
// La lecture ne supprime rien : apres crash, la meme livraison est relue.
func (r *Registre) ProchaineLivraison(adresse string) (Livre, bool, error) {
	var l Livre
	var paquet []byte
	err := r.db.QueryRow(`SELECT paquet, statut FROM livraisons
		WHERE adresse = ? AND ack_le IS NULL ORDER BY rowid LIMIT 1`, adresse).Scan(&paquet, &l.Statut)
	if errors.Is(err, sql.ErrNoRows) {
		return Livre{}, false, nil
	}
	if err != nil {
		return Livre{}, false, err
	}
	if err := json.Unmarshal(paquet, &l.Paquet); err != nil {
		return Livre{}, false, err
	}
	return l, true, nil
}

// acquitter conserve la date initiale et distingue un nouvel ACK d'un rejeu.
func (r *Registre) acquitter(adresse, id, date string) (string, bool, error) {
    tx, err := r.db.Begin()
    if err != nil { return "", false, err }
    defer tx.Rollback()
    res, err := tx.Exec(`UPDATE livraisons SET ack_le=?
        WHERE adresse=? AND paquet_id=? AND ack_le IS NULL`, date, adresse, id)
    if err != nil { return "", false, err }
    n, err := res.RowsAffected()
    if err != nil { return "", false, err }
    var ack string
    err = tx.QueryRow(`SELECT ack_le FROM livraisons WHERE adresse=? AND paquet_id=?`,
        adresse,id).Scan(&ack)
    if errors.Is(err,sql.ErrNoRows) { return "", false, ErrAckIdInconnu }
    if err != nil { return "", false, err }
    if err = tx.Commit(); err != nil { return "", false, err }
    return ack,n == 0,nil
}

// AcquitterDate retourne la date du premier ACK, y compris au rejeu.
func (r *Registre) AcquitterDate(adresse,id,date string) (string,error) {
    ack,_,err := r.acquitter(adresse,id,date)
    return ack,err
}

// Acquitter conserve l'interface historique.
func (r *Registre) Acquitter(adresse,id,date string) (bool,error) {
    _,deja,err := r.acquitter(adresse,id,date)
    return deja,err
}
