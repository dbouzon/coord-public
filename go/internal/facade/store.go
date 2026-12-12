// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package facade

import (
	"database/sql"
	"errors"
	"time"
)

// limiteDepots : fenêtre glissante 20 dépôts/min/identité (§2).
// Retourne (retry-après-s, autorisé). Enregistre le dépôt si autorisé.
func (f *Facade) limiteDepots(identite string, maintenant time.Time) (int64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.purgerFenetre(identite, maintenant)
	var n int
	f.db.QueryRow("SELECT COUNT(*) FROM depots WHERE identite = ?", identite).Scan(&n)
	if n >= DepotsParMinute {
		var plusAncien int64
		f.db.QueryRow("SELECT MIN(horodatage) FROM depots WHERE identite = ?",
			identite).Scan(&plusAncien)
		retry := plusAncien + int64(time.Minute/time.Millisecond) -
			maintenant.UnixMilli()
		if retry < 1 {
			retry = 1
		}
		return retry, false
	}
	if _, err := f.db.Exec("INSERT INTO depots (identite, horodatage) VALUES (?, ?)",
		identite, maintenant.UnixMilli()); err != nil {
		return 60, false // fail-closed : magasin indisponible = refus
	}
	return 0, true
}

// purgerFenetre : nettoie la fenêtre et la rétention idempotence (30 j).
func (f *Facade) purgerFenetre(identite string, maintenant time.Time) {
	f.db.Exec("DELETE FROM depots WHERE identite = ? AND horodatage < ?",
		identite, maintenant.Add(-time.Minute).UnixMilli())
	cutoff := maintenant.Add(-retentionIdemp).UnixMilli()
	f.db.Exec("DELETE FROM idempotence WHERE horodatage < ?", cutoff)
}

// filePleine : 100 requêtes actives par émetteur (§2).
func (f *Facade) filePleine(identite string) (bool, error) {
	var n int
	err := f.db.QueryRow("SELECT COUNT(*) FROM demandes WHERE identite = ? AND etat IN (?, ?, ?)",
		identite, EtatRecue, EtatDeposeeBus, EtatEnTraitement).Scan(&n)
	return n >= FileMax, err
}

// idempotence : (§5) même clé + même empreinte -> même request_id sans
// nouveau dépôt ; même clé + empreinte différente -> conflit.
func (f *Facade) idempotence(cle, identite, empreinte string, maintenant time.Time) (requestID string, conflit bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var emp, rid string
	e := f.db.QueryRow("SELECT empreinte, request_id FROM idempotence WHERE cle = ? AND identite = ?", cle, identite).Scan(&emp, &rid)
	switch {
	case errors.Is(e, sql.ErrNoRows):
		return "", false, nil
	case e != nil:
		return "", false, e
	case emp != empreinte:
		return "", true, nil
	default:
		return rid, false, nil
	}
}

// creerDemande : insère la demande (etat recue) + l'entrée idempotence.
func (f *Facade) creerDemande(requestID, cle, identite, empreinte string, expire time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	tx, err := f.db.Begin()
	if err != nil {
		return err
	}
	if _, err = tx.Exec("INSERT INTO demandes (request_id, identite, empreinte, expire_at, etat, horodatage) VALUES (?, ?, ?, ?, ?, ?)",
		requestID, identite, empreinte, expire.Unix(), EtatRecue,
		time.Now().UnixMilli()); err != nil {
		tx.Rollback()
		return err
	}
	if _, err = tx.Exec("INSERT INTO idempotence (cle, identite, empreinte, request_id, horodatage) VALUES (?, ?, ?, ?, ?)",
		cle, identite, empreinte, requestID, time.Now().UnixMilli()); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// abandonnerDemande : dépôt bus impossible -> la demande n'est pas mise
// en file (§3.1) : suppression de la demande ET de l'entrée idempotence.
func (f *Facade) abandonnerDemande(requestID, cle, identite string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.db.Exec("DELETE FROM demandes WHERE request_id = ? AND etat = ?",
		requestID, EtatRecue)
	f.db.Exec("DELETE FROM idempotence WHERE cle = ? AND identite = ? AND request_id = ?",
		cle, identite, requestID)
}

// marquerDeposee : dépôt bus accepté.
func (f *Facade) marquerDeposee(requestID, paquetID string) error {
	_, err := f.db.Exec("UPDATE demandes SET etat = ?, paquet_id = ? WHERE request_id = ?",
		EtatDeposeeBus, paquetID, requestID)
	return err
}

// marquerTerminee : réponse corrélée reçue du bus. Retourne (changé, err).
func (f *Facade) marquerTerminee(requestID, code, payload string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if code != "" {
		res, err := f.db.Exec("UPDATE demandes SET etat = ?, code_echec = ? WHERE request_id = ? AND etat IN (?, ?)",
			EtatEchec, code, requestID, EtatDeposeeBus, EtatEnTraitement)
		if err == nil {
			n, _ := res.RowsAffected()
			return n > 0, nil
		}
		return false, err
	}
	res, err := f.db.Exec("UPDATE demandes SET etat = ?, reponse = ? WHERE request_id = ? AND etat IN (?, ?)",
		EtatTerminee, payload, requestID, EtatDeposeeBus, EtatEnTraitement)
	if err == nil {
		n, _ := res.RowsAffected()
		return n > 0, nil
	}
	return false, err
}

type demandeRow struct {
	identite  string
	expireAt  int64
	etat      string
	codeEchec string
	reponse   string
	paquetID  string
}

// lireDemande : charge une demande pour son propriétaire uniquement.
// (false, false) = inconnue ; (false, true) = autre identité (conflit).
func (f *Facade) lireDemande(requestID, identite string) (demandeRow, bool, bool) {
	var d demandeRow
	var paquetID, code, reponse sql.NullString
	err := f.db.QueryRow("SELECT identite, expire_at, etat, code_echec, reponse, paquet_id FROM demandes WHERE request_id = ?", requestID).
		Scan(&d.identite, &d.expireAt, &d.etat, &code, &reponse, &paquetID)
	if errors.Is(err, sql.ErrNoRows) {
		return d, false, false
	}
	if err != nil {
		return d, false, false
	}
	d.codeEchec = code.String
	d.reponse = reponse.String
	d.paquetID = paquetID.String
	if d.identite != identite {
		return d, false, true
	}
	return d, true, false
}

// expirer : passe une demande à l'état expiree (§3.2 : 410 après échéance).
func (f *Facade) expirer(requestID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.db.Exec("UPDATE demandes SET etat = ? WHERE request_id = ? AND etat IN (?, ?) AND expire_at < ?",
		EtatExpiree, requestID, EtatRecue, EtatDeposeeBus, time.Now().Unix())
}
