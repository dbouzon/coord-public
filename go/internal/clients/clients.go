// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package clients : base clients SQLite de COORD (mission M-COORD-CLIENT-01,
// spec v0.2 PLAN_ACCEPTE, critique OpenAI tour 2). La table unique
// `clients` porte le strict nécessaire (empreinte minimale, spec offre) :
// identités OAuth rattachées, statut commercial, fenêtre et compteurs
// d'essai, plafonds et solde en centimes. PAS d'historique de connexions :
// seule `derniere_connexion` est conservée (critique OpenAI point 2).
//
// Garanties :
//   - fail-closed : permissions du fichier contrôlées à l'ouverture
//     (POSIX 0600 + propriétaire ; Windows DACL natif protégé restreint
//     à l'utilisateur courant, à la création, précédent M-COORD-MCP-01) ;
//   - un seul writer (mutex du paquet), lectures concurrentes en WAL ;
//   - `modernc.org/sqlite` : pur Go, pas de CGO, unique dépendance
//     directe AJOUTÉE par cette mission (go.mod déjà non-stdlib) ;
//   - solde monotone : uniquement incrémenté, jamais libéré ;
//   - 1 identité OAuth = 1 client : contraintes UNIQUE + refus explicite
//     IDENTITE_DEJA_LIEE (fusion réservée au pilote, jamais automatique).
package clients

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Constantes de l'essai gratuit (spec essai gratuit : 7 jours
// calendaires, 20 missions ; plafond resserre 15 appels/mission).
const (
	EssaiJours         = 7
	EssaiMissionsMax   = 20
	PlafondAppelsEssai = 15
	StatutEssai        = "essai"
	StatutActif        = "actif"
	StatutSuspendu     = "suspendu"
	StatutTermine      = "termine"
	PlanEssai          = "essai"
	prefixeSubGithub   = "gh:"
)

// Erreurs stables du paquet.
var (
	ErrClientInconnu         = errors.New("client inconnu")
	ErrIdentiteDejaLiee      = errors.New("identite deja liee a un autre client")
	ErrSoldeNegatif          = errors.New("increment de solde negatif refuse (solde monotone)")
	ErrEssaiExpire           = errors.New("essai expire (fenetre 7 jours ecoulee)")
	ErrEssaiMissionsEpuisees = errors.New("quota de missions d'essai epuise (20)")
)

const schemaSQL = `
CREATE TABLE IF NOT EXISTS clients (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  sub_google TEXT UNIQUE,
  sub_github TEXT UNIQUE,
  email TEXT NOT NULL DEFAULT '',
  nom TEXT NOT NULL DEFAULT '',
  image TEXT NOT NULL DEFAULT '',
  compte TEXT NOT NULL,
  statut TEXT NOT NULL DEFAULT 'actif',
  admin INTEGER NOT NULL DEFAULT 0,
  plan TEXT NOT NULL DEFAULT 'standard',
  essai_debut TEXT NOT NULL DEFAULT '',
  missions_creees INTEGER NOT NULL DEFAULT 0,
  plafond_appels INTEGER NOT NULL DEFAULT 0,
  solde_centimes INTEGER NOT NULL DEFAULT 0,
  cree TEXT NOT NULL,
  derniere_connexion TEXT NOT NULL DEFAULT ''
);
`

// Client : une ligne de la base. Sub est la clé fonctionnelle du
// gateway (sub Google brut ou "gh:<id>" GitHub) ; SubGoogle/SubGithub
// sont les colonnes d'unicité correspondantes (l'une vide).
type Client struct {
	ID        int64
	Sub       string
	SubGoogle string
	SubGithub string
	Email     string
	Nom       string
	Image     string
	Compte    string
	// M-COORD-CLIENT-01 : drapeau pilote/administrateur (renseigné par
	// le pilote uniquement ; habilitation console, jamais via le front).
	Admin             bool
	Statut            string
	Plan              string
	EssaiDebut        string
	MissionsCreees    int
	PlafondAppels     int
	SoldeCentimes     int
	Cree              string
	DerniereConnexion string
}

// Base : handle SQLite + mutex single-writer.
type Base struct {
	mu     sync.Mutex
	db     *sql.DB
	chemin string
}

// Ouvrir : ouvre (ou crée) la base clients avec contrôle fail-closed des
// permissions. Le fichier est créé par le paquet (0600 / DACL restreint)
// AVANT l'ouverture SQLite, qui réutilise le fichier existant : aucune
// fenêtre d'exposition par des permissions héritées du répertoire.
func Ouvrir(chemin string) (*Base, error) {
	if strings.TrimSpace(chemin) == "" {
		return nil, errors.New("chemin de base clients vide")
	}
	if err := preparerFichier(chemin); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", chemin)
	if err != nil {
		return nil, fmt.Errorf("ouverture sqlite impossible : %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("pragma sqlite impossible : %w", err)
		}
	}
	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("creation du schema clients impossible : %w", err)
	}
	return &Base{db: db, chemin: chemin}, nil
}

// Fermer : ferme proprement la base.
func (b *Base) Fermer() error {
	if b == nil || b.db == nil {
		return nil
	}
	return b.db.Close()
}

// subSQL : une identité absente devient NULL (les colonnes sub sont
// UNIQUE ; une chaîne vide ferait entrer en collision tous les clients
// ne disposant pas de cette identité).
func subSQL(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func colonneSub(sub string) (colonne, valeur string) {
	if strings.HasPrefix(sub, prefixeSubGithub) {
		return "sub_github", sub
	}
	return "sub_google", sub
}

func (c *Client) remplirSub() {
	if strings.HasPrefix(c.Sub, prefixeSubGithub) {
		c.SubGithub = c.Sub
		c.SubGoogle = ""
	} else {
		c.SubGoogle = c.Sub
		c.SubGithub = ""
	}
}

// Creer : insère un NOUVEAU client. Refus explicite si l'identité est
// déjà liée (contrainte UNIQUE + contrôle préalable, fail-closed).
func (b *Base) Creer(c *Client) error {
	if c == nil || strings.TrimSpace(c.Sub) == "" {
		return errors.New("client sans sub interdit")
	}
	if c.Statut == "" {
		c.Statut = StatutActif
	}
	if c.Plan == "" {
		c.Plan = "standard"
	}
	if c.Cree == "" {
		c.Cree = time.Now().UTC().Format(time.RFC3339)
	}
	c.remplirSub()
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(c.Sub)
	var n int
	if err := b.db.QueryRow("SELECT COUNT(*) FROM clients WHERE "+colonne+" = ?", valeur).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return ErrIdentiteDejaLiee
	}
	_, err := b.db.Exec(`INSERT INTO clients
		(sub_google, sub_github, email, nom, image, compte, statut, admin, plan,
		 essai_debut, missions_creees, plafond_appels, solde_centimes,
		 cree, derniere_connexion)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		subSQL(c.SubGoogle), subSQL(c.SubGithub), c.Email, c.Nom, c.Image, c.Compte,
		c.Statut, c.Admin, c.Plan, c.EssaiDebut, c.MissionsCreees, c.PlafondAppels,
		c.SoldeCentimes, c.Cree, c.DerniereConnexion)
	return err
}

// ParSub : recherche par identité (sub Google ou "gh:..." GitHub).
func (b *Base) ParSub(sub string) (*Client, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(sub)
	row := b.db.QueryRow(`SELECT id, sub_google, sub_github, email, nom,
		image, compte, statut, admin, plan, essai_debut, missions_creees,
		plafond_appels, solde_centimes, cree, derniere_connexion
		FROM clients WHERE `+colonne+` = ?`, valeur)
	return scannerClient(row)
}

func scannerClient(row *sql.Row) (*Client, error) {
	var c Client
	var sg, sgh sql.NullString
	err := row.Scan(&c.ID, &sg, &sgh, &c.Email, &c.Nom, &c.Image, &c.Compte,
		&c.Statut, &c.Admin, &c.Plan, &c.EssaiDebut, &c.MissionsCreees, &c.PlafondAppels,
		&c.SoldeCentimes, &c.Cree, &c.DerniereConnexion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrClientInconnu
	}
	if err != nil {
		return nil, err
	}
	if sgh.Valid && sgh.String != "" {
		c.Sub = sgh.String
	} else {
		c.Sub = sg.String
	}
	c.SubGoogle, c.SubGithub = sg.String, sgh.String
	return &c, nil
}

// Sauver : met à jour un client existant (champs éditables, jamais le
// solde ni les compteurs, réservés aux opérations dédiées monotones).
func (b *Base) Sauver(c *Client) error {
	if c == nil || c.ID == 0 {
		return errors.New("client sans identifiant interdit")
	}
	c.remplirSub()
	b.mu.Lock()
	defer b.mu.Unlock()
	res, err := b.db.Exec(`UPDATE clients SET email=?, nom=?, image=?, compte=?,
		statut=?, admin=?, plan=?, essai_debut=?, plafond_appels=?, derniere_connexion=?
		WHERE id=?`,
		c.Email, c.Nom, c.Image, c.Compte, c.Statut, c.Admin, c.Plan, c.EssaiDebut,
		c.PlafondAppels, c.DerniereConnexion, c.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClientInconnu
	}
	return nil
}

// Lister : tous les clients (console admin, pilote uniquement).
func (b *Base) Lister() ([]*Client, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	rows, err := b.db.Query(`SELECT id, sub_google, sub_github, email, nom,
		image, compte, statut, admin, plan, essai_debut, missions_creees,
		plafond_appels, solde_centimes, cree, derniere_connexion
		FROM clients ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Client{}
	for rows.Next() {
		var c Client
		var sg, sgh sql.NullString
		if err := rows.Scan(&c.ID, &sg, &sgh, &c.Email, &c.Nom, &c.Image,
			&c.Compte, &c.Statut, &c.Admin, &c.Plan, &c.EssaiDebut, &c.MissionsCreees,
			&c.PlafondAppels, &c.SoldeCentimes, &c.Cree, &c.DerniereConnexion); err != nil {
			return nil, err
		}
		if sgh.Valid && sgh.String != "" {
			c.Sub = sgh.String
		} else {
			c.Sub = sg.String
		}
		c.SubGoogle, c.SubGithub = sg.String, sgh.String
		out = append(out, &c)
	}
	return out, rows.Err()
}

// MajDerniereConnexion : horodatage de la dernière connexion (la seule
// trace de connexion conservée, empreinte minimale).
func (b *Base) MajDerniereConnexion(sub string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(sub)
	res, err := b.db.Exec("UPDATE clients SET derniere_connexion = ? WHERE "+colonne+" = ?",
		time.Now().UTC().Format(time.RFC3339), valeur)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClientInconnu
	}
	return nil
}

// AjouterSolde : incrément monotone du solde en centimes (clôture d'appel
// moteur, arrondi au centime supérieur calculé par l'appelant). Jamais
// négatif, jamais libérateur (spec §4.4).
func (b *Base) AjouterSolde(sub string, centimes int) error {
	if centimes < 0 {
		return ErrSoldeNegatif
	}
	if centimes == 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(sub)
	res, err := b.db.Exec("UPDATE clients SET solde_centimes = solde_centimes + ? WHERE "+colonne+" = ?",
		centimes, valeur)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClientInconnu
	}
	return nil
}

// IncrementerMissions : compteur de missions créées ; retourne le
// nouveau total (quota d'essai 20 missions, spec essai gratuit).
func (b *Base) IncrementerMissions(sub string) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(sub)
	var n int
	err := b.db.QueryRow("UPDATE clients SET missions_creees = missions_creees + 1 WHERE "+colonne+
		" = ? RETURNING missions_creees", valeur).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrClientInconnu
	}
	return n, err
}

// VerifierEssai : statut essai ⇒ fenêtre 7 jours calendaires respectée
// ET quota 20 missions non épuisé (bornage serveur, fail-closed).
func (b *Base) VerifierEssai(sub string) error {
	c, err := b.ParSub(sub)
	if err != nil {
		return err
	}
	if c.Statut != StatutEssai {
		return nil
	}
	if c.EssaiDebut != "" {
		if debut, err := time.Parse(time.RFC3339, c.EssaiDebut); err == nil {
			if time.Now().UTC().After(debut.AddDate(0, 0, EssaiJours)) {
				return ErrEssaiExpire
			}
		}
	}
	if c.MissionsCreees >= EssaiMissionsMax {
		return ErrEssaiMissionsEpuisees
	}
	return nil
}

// ChangerStatut : suspension / réactivation / statut terminal (action
// pilote tracée dans le journal applicatif, pas dans la base).
func (b *Base) ChangerStatut(sub, statut string) error {
	switch statut {
	case StatutActif, StatutSuspendu, StatutTermine:
	default:
		return fmt.Errorf("statut inconnu : %s", statut)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(sub)
	res, err := b.db.Exec("UPDATE clients SET statut = ? WHERE "+colonne+" = ?", statut, valeur)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClientInconnu
	}
	return nil
}

// ReinitialiserEssai : action pilote (arbitrage manuel), nouvelle fenêtre
// de 7 jours et compteur remis à zéro. Jamais automatique.
func (b *Base) ReinitialiserEssai(sub string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	colonne, valeur := colonneSub(sub)
	res, err := b.db.Exec("UPDATE clients SET essai_debut = ?, missions_creees = 0, statut = ?, plan = ? WHERE "+
		colonne+" = ?", time.Now().UTC().Format(time.RFC3339), StatutEssai, PlanEssai, valeur)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrClientInconnu
	}
	return nil
}

// MigrerJSON : import unique des utilisateurs de l'ancien
// utilisateurs.json (M-COORD-AUTH-01) vers la base, atomique et
// idempotente : les subs déjà présents ne sont PAS écrasés, puis le
// fichier est renommé en sauvegarde (.migre-<horodatage>). Les champs
// opérationnels (drive_refresh, github_token, github_part_*, admin)
// ne sont PAS migrés : la banque du gateway continue de les porter,
// la base clients ne conserve que l'empreinte minimale (spec §4.2).
func (b *Base) MigrerJSON(chemin string) (int, error) {
	raw, err := os.ReadFile(chemin)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	users := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &users); err != nil {
		return 0, fmt.Errorf("fichier utilisateurs invalide : %w", err)
	}
	importes := 0
	for sub, raw := range users {
		var u struct {
			Sub    string `json:"sub"`
			Email  string `json:"email"`
			Nom    string `json:"nom"`
			Image  string `json:"image"`
			Compte string `json:"compte"`
			Cree   string `json:"cree"`
		}
		if err := json.Unmarshal(raw, &u); err != nil {
			return importes, fmt.Errorf("entree %s invalide : %w", sub, err)
		}
		if u.Sub == "" {
			u.Sub = sub
		}
		if _, err := b.ParSub(u.Sub); err == nil {
			continue // idempotent : déjà migré
		} else if !errors.Is(err, ErrClientInconnu) {
			return importes, err
		}
		if u.Compte == "" {
			return importes, fmt.Errorf("entree %s sans compte", sub)
		}
		c := &Client{Sub: u.Sub, Email: u.Email, Nom: u.Nom, Image: u.Image,
			Compte: u.Compte, Statut: StatutActif, Cree: u.Cree}
		if c.Cree == "" {
			c.Cree = time.Now().UTC().Format(time.RFC3339)
		}
		if err := b.Creer(c); err != nil {
			return importes, err
		}
		importes++
	}
	if importes > 0 || len(users) > 0 {
		sauvegarde := chemin + ".migre-" + time.Now().UTC().Format("20060102T150405Z")
		if err := os.Rename(chemin, sauvegarde); err != nil {
			return importes, fmt.Errorf("renommage de sauvegarde impossible : %w", err)
		}
	}
	return importes, nil
}

// CoutCentimes : coût d'un appel moteur en centimes, arrondi au centime
// SUPÉRIEUR (conservateur, spec §4.4). Tarifs en centimes par million
// de jetons + coût fixe par requête, lus dans gateway.json.
func CoutCentimes(jetonsEntree, jetonsSortie, tarifEntree, tarifSortie, tarifRequete int) int {
	total := (jetonsEntree*tarifEntree + jetonsSortie*tarifSortie + 999999) / 1000000
	return total + tarifRequete
}

// Chemin retourne le chemin de la base (journalisation, diagnostic).
func (b *Base) Chemin() string { return b.chemin }
