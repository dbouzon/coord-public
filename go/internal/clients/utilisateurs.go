// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0004-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-USERS-01 : rôles, journal des connexions, quota démo et
// historique utilisateur (spec v0.2 FIGÉE du 09/12/2026).
//
// Fail-closed :
//   - rôle absent/corrompu → RoleUtilisateur ;
//   - quota démo absent → cible 0 : AUCUN essai démo tant que le
//     compte n'a pas été provisionné par le pilote ;
//   - email masqué d***@domaine.tld dans TOUTE écriture durable ;
//   - purge automatique > 6 mois (183 jours), alignée sur l'historique.
package clients

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Rôles (liste fermée).
const (
	RoleUtilisateur   = "utilisateur"
	RoleGestionnaire  = "gestionnaire"
	CibleQuotaDemoDef = 20
)

// Erreurs fermées du volet utilisateurs.
var (
	ErrQuotaDemoEpuise = errors.New("quota d'essais demo epuise")
	ErrRoleInconnu     = errors.New("role refuse (liste fermee)")
)

// EntreeConnexion : une ligne du journal des connexions. Aucune adresse
// en clair : l'email est masqué AVANT l'écriture, jamais après.
type EntreeConnexion struct {
	Moment        string
	Sub           string
	EmailMasque   string
	Role          string
	IP            string
	Resultat      string // SUCCES, DECONNEXION, EXPIRATION_INACTIVITE, LIEN_INVALIDE
	DebutSession  string
	FinSession    string
	DureeSecondes int64
}

// EssaiDemo : un essai de démonstration consommé (page Démo uniquement).
type EssaiDemo struct {
	Moment   string
	Sub      string
	Resultat string
}

const schemaUtilisateursSQL = `
CREATE TABLE IF NOT EXISTS journal_connexions (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  moment TEXT NOT NULL,
  sub TEXT NOT NULL,
  email_masque TEXT NOT NULL DEFAULT '',
  role TEXT NOT NULL DEFAULT 'utilisateur',
  ip TEXT NOT NULL DEFAULT '',
  resultat TEXT NOT NULL DEFAULT '',
  debut_session TEXT NOT NULL DEFAULT '',
  fin_session TEXT NOT NULL DEFAULT '',
  duree_secondes INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_journal_sub ON journal_connexions(sub, moment);
CREATE TABLE IF NOT EXISTS essais_demo (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  moment TEXT NOT NULL,
  sub TEXT NOT NULL,
  resultat TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_essais_demo_sub ON essais_demo(sub, moment);
CREATE TABLE IF NOT EXISTS quota_demo (
  sub TEXT PRIMARY KEY,
  consomme INTEGER NOT NULL DEFAULT 0,
  cible INTEGER NOT NULL DEFAULT 0
);
`

// assurerUtilisateurs : création idempotente des tables et de la colonne
// role (ALTER surveillé : SQLite n'a pas de IF NOT EXISTS sur ALTER TABLE).
func (b *Base) assurerUtilisateurs() error {
	if _, err := b.db.Exec(schemaUtilisateursSQL); err != nil {
		return fmt.Errorf("creation du schema utilisateurs impossible : %w", err)
	}
	var nb int
	if err := b.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('clients') WHERE name='role'`).Scan(&nb); err != nil {
		return fmt.Errorf("lecture des colonnes clients impossible : %w", err)
	}
	if nb == 0 {
		if _, err := b.db.Exec(`ALTER TABLE clients ADD COLUMN role TEXT NOT NULL DEFAULT '` + RoleUtilisateur + `'`); err != nil {
			return fmt.Errorf("ajout de la colonne role impossible : %w", err)
		}
	}
	return nil
}

// MasquerEmail : d***@domaine.tld. Partie locale réduite à son premier
// caractère ; aucune adresse complète ne sort jamais de ce paquet vers
// une écriture durable.
func MasquerEmail(email string) string {
	e := strings.TrimSpace(email)
	if e == "" {
		return ""
	}
	if i := strings.IndexByte(e, '@'); i > 0 {
		return string(e[0]) + "***@" + e[i+1:]
	}
	return string(e[0]) + "***"
}

// Role : rôle du compte, fail-closed sur RoleUtilisateur. Un sub inconnu
// est un simple utilisateur (jamais gestionnaire par défaut).
func (b *Base) Role(sub string) (string, error) {
	if b == nil || b.db == nil {
		return RoleUtilisateur, errors.New("base clients fermee")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return RoleUtilisateur, err
	}
	var role string
	err := b.db.QueryRow(`SELECT COALESCE(role, '') FROM clients WHERE sub_google = ? OR sub_github = ?`, sub, sub).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return RoleUtilisateur, nil
	}
	if err != nil {
		return RoleUtilisateur, err
	}
	switch role {
	case RoleGestionnaire:
		return RoleGestionnaire, nil
	default:
		return RoleUtilisateur, nil
	}
}

// FixerRole : opération admin (pilote / console). Liste fermée.
func (b *Base) FixerRole(sub, role string) error {
	if role != RoleUtilisateur && role != RoleGestionnaire {
		return ErrRoleInconnu
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	res, err := b.db.Exec(`UPDATE clients SET role = ? WHERE sub_google = ? OR sub_github = ?`, role, sub, sub)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("client inconnu : role non fixe (fail-closed)")
	}
	return nil
}

// JournaliserConnexion : écrit une entrée masquée du journal.
func (b *Base) JournaliserConnexion(e EntreeConnexion) error {
	if b == nil || b.db == nil {
		return errors.New("base clients fermee")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return err
	}
	if e.Role != RoleGestionnaire {
		e.Role = RoleUtilisateur
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	_, err := b.db.Exec(`INSERT INTO journal_connexions
		(moment, sub, email_masque, role, ip, resultat, debut_session, fin_session, duree_secondes)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Moment, e.Sub, MasquerEmail(e.EmailMasque), e.Role, e.IP, e.Resultat,
		e.DebutSession, e.FinSession, e.DureeSecondes)
	return err
}

// JournalConnexions : lecture (gestionnaire / root / MCP). L'email est
// déjà masqué en base ; jamais démasqué ici.
func (b *Base) JournalConnexions(limite int) ([]EntreeConnexion, error) {
	if b == nil || b.db == nil {
		return nil, errors.New("base clients fermee")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return nil, err
	}
	if limite <= 0 || limite > 1000 {
		limite = 200
	}
	rows, err := b.db.Query(`SELECT moment, sub, email_masque, role, ip, resultat,
		debut_session, fin_session, duree_secondes
		FROM journal_connexions ORDER BY id DESC LIMIT ?`, limite)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EntreeConnexion
	for rows.Next() {
		var e EntreeConnexion
		if err := rows.Scan(&e.Moment, &e.Sub, &e.EmailMasque, &e.Role, &e.IP, &e.Resultat,
			&e.DebutSession, &e.FinSession, &e.DureeSecondes); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// ConsommerEssaiDemo : décompte atomique côté serveur, refusé si le
// quota est épuisé OU si la ligne de quota est absente (fail-closed :
// aucun essai sans provision explicite du pilote). La consommation
// n'est journalisée dans essais_demo qu'APRÈS le décompte réussi.
func (b *Base) ConsommerEssaiDemo(sub string) error {
	if b == nil || b.db == nil {
		return errors.New("base clients fermee")
	}
	if strings.TrimSpace(sub) == "" {
		return errors.New("sub vide : essai demo refuse")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var consomme, cible int
	if err := b.db.QueryRow(`SELECT consomme, cible FROM quota_demo WHERE sub = ?`, sub).Scan(&consomme, &cible); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrQuotaDemoEpuise // fail-closed : cible 0
		}
		return err
	}
	if consomme >= cible {
		return ErrQuotaDemoEpuise
	}
	if _, err := b.db.Exec(`UPDATE quota_demo SET consomme = consomme + 1 WHERE sub = ?`, sub); err != nil {
		return err
	}
	_, err := b.db.Exec(`INSERT INTO essais_demo (moment, sub, resultat) VALUES (?, ?, 'SUCCES')`,
		time.Now().UTC().Format(time.RFC3339), sub)
	return err
}

// EtatQuotaDemo : (consommé, cible). Absent → (0, 0).
func (b *Base) EtatQuotaDemo(sub string) (int, int, error) {
	if b == nil || b.db == nil {
		return 0, 0, errors.New("base clients fermee")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return 0, 0, err
	}
	var consomme, cible int
	err := b.db.QueryRow(`SELECT consomme, cible FROM quota_demo WHERE sub = ?`, sub).Scan(&consomme, &cible)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, 0, nil
	}
	return consomme, cible, err
}

// ProvisionnerQuotaDemo : opération admin (console/pilote). Cible
// bornée [0, 20] : jamais au-dessus de la valeur de la spec.
func (b *Base) ProvisionnerQuotaDemo(sub string, cible int) error {
	if cible < 0 || cible > CibleQuotaDemoDef {
		return errors.New("cible de quota demo refusee (0..20)")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	_, err := b.db.Exec(`INSERT INTO quota_demo (sub, consomme, cible) VALUES (?, 0, ?)
		ON CONFLICT(sub) DO UPDATE SET cible = excluded.cible`, sub, cible)
	return err
}

// ReinitialiserQuotaDemo : remise à 0 consommé, cible conservée ou
// remise à 20. Opération gestionnaire, journalisée par l'appelant.
func (b *Base) ReinitialiserQuotaDemo(sub string) error {
	if err := b.assurerUtilisateurs(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	res, err := b.db.Exec(`UPDATE quota_demo SET consomme = 0 WHERE sub = ?`, sub)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return errors.New("quota demo absent : rien a reinitialiser")
	}
	return nil
}

// HistoriqueUtilisateur : sessions et essais démo du compte, pour la
// page « Mon historique ». Lecture limitée à son propre sub par
// l'appelant (jamais l'historique d'autrui).
func (b *Base) HistoriqueUtilisateur(sub string, limite int) ([]EntreeConnexion, []EssaiDemo, error) {
	if b == nil || b.db == nil {
		return nil, nil, errors.New("base clients fermee")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return nil, nil, err
	}
	if limite <= 0 || limite > 500 {
		limite = 100
	}
	sessions := []EntreeConnexion{}
	rows, err := b.db.Query(`SELECT moment, sub, email_masque, role, ip, resultat,
		debut_session, fin_session, duree_secondes
		FROM journal_connexions WHERE sub = ? ORDER BY id DESC LIMIT ?`, sub, limite)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var e EntreeConnexion
		if err := rows.Scan(&e.Moment, &e.Sub, &e.EmailMasque, &e.Role, &e.IP, &e.Resultat,
			&e.DebutSession, &e.FinSession, &e.DureeSecondes); err != nil {
			rows.Close()
			return nil, nil, err
		}
		sessions = append(sessions, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	essais := []EssaiDemo{}
	rows2, err := b.db.Query(`SELECT moment, sub, resultat FROM essais_demo
		WHERE sub = ? ORDER BY id DESC LIMIT ?`, sub, limite)
	if err != nil {
		return nil, nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var e EssaiDemo
		if err := rows2.Scan(&e.Moment, &e.Sub, &e.Resultat); err != nil {
			return nil, nil, err
		}
		essais = append(essais, e)
	}
	return sessions, essais, rows2.Err()
}

// PurgerUtilisateurs : purge > 6 mois (183 jours) du journal et des
// essais démo. Appelée paresseusement à la journalisation.
func (b *Base) PurgerUtilisateurs(anciens time.Duration) error {
	if b == nil || b.db == nil {
		return errors.New("base clients fermee")
	}
	if err := b.assurerUtilisateurs(); err != nil {
		return err
	}
	limite := time.Now().UTC().Add(-anciens).Format(time.RFC3339)
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, err := b.db.Exec(`DELETE FROM journal_connexions WHERE moment < ?`, limite); err != nil {
		return err
	}
	_, err := b.db.Exec(`DELETE FROM essais_demo WHERE moment < ?`, limite)
	return err
}
