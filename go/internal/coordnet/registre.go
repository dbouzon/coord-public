// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Registre : registre SQLite du hub (spec v0.41 T5). Schéma T5 respecté
// à l'identique (noeud / paquet / contenu) ; WAL, un seul writer (mutex),
// lectures concurrentes. Aucun jeton en clair : seule l'empreinte SHA-256.
var (
	ErrNoeudInconnu    = errors.New("jeton inconnu")
	ErrNoeudRevoque    = errors.New("noeud revoque")
	ErrPaquetInconnu   = errors.New("paquet inconnu")
	ErrConflit         = errors.New("conflit d'etat ou de reponse")
	ErrDeInterdit      = errors.New("emetteur different de l'identite du jeton")
	ErrBlocIntrouvable = errors.New("bloc introuvable ou non cite par un paquet du noeud")
)

// DelaiAckDefaut : sans accusé sous 30 s, un paquet PRIS redevient
// EN_ATTENTE (T4).
const DelaiAckDefaut = 30 * time.Second

const schemaRegistre = `
CREATE TABLE IF NOT EXISTS noeud(
  nom TEXT PRIMARY KEY,
  jeton_sha256 TEXT NOT NULL UNIQUE,
  revoque INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE IF NOT EXISTS paquet(
  id TEXT PRIMARY KEY,
  passage TEXT NOT NULL,
  vers TEXT NOT NULL REFERENCES noeud(nom),
  cbor BLOB NOT NULL,
  etat TEXT NOT NULL DEFAULT 'EN_ATTENTE' CHECK(etat IN ('EN_ATTENTE','PRIS','ACQUITTE','TERMINE','ECHEC')),
  echeance TEXT,
  reponse BLOB
);
CREATE TABLE IF NOT EXISTS contenu(
  sha256 TEXT PRIMARY KEY,
  texte TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_paquet_vers_etat ON paquet(vers, etat);
`

// Registre : hub-side state store. Fail-closed partout.
type Registre struct {
	mu              sync.Mutex
	db              *sql.DB
	delaiAck        time.Duration
	delaiTraitement time.Duration // post-accusé : appels permis × délai par appel + 30 s (T4)
}

// OuvrirRegistre : ouvre (ou crée) le registre SQLite, applique le schéma.
func OuvrirRegistre(chemin string) (*Registre, error) {
	db, err := sql.Open("sqlite", chemin)
	if err != nil {
		return nil, fmt.Errorf("ouverture sqlite impossible : %w", err)
	}
	for _, pragma := range []string{
		"PRAGMA journal_mode=WAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA busy_timeout=5000",
	} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("pragma sqlite impossible : %w", err)
		}
	}
	if _, err := db.Exec(schemaRegistre); err != nil {
		db.Close()
		return nil, fmt.Errorf("schema registre impossible : %w", err)
	}
	return &Registre{
		db:              db,
		delaiAck:        DelaiAckDefaut,
		delaiTraitement: 5*60*time.Second + DelaiAckDefaut,
	}, nil
}

// Delais : fixe les délais d'accusé et de traitement (tests, harnais).
func (r *Registre) Delais(delaiAck, delaiTraitement time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if delaiAck > 0 {
		r.delaiAck = delaiAck
	}
	if delaiTraitement > 0 {
		r.delaiTraitement = delaiTraitement
	}
}

// Fermer : ferme la base.
func (r *Registre) Fermer() error { return r.db.Close() }

// EmpreinteJeton : SHA-256 hex du jeton ; seule forme stockée (T5/T6).
func EmpreinteJeton(jeton string) string {
	s := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(s[:])
}

// AjouterNoeud : enregistre un nœud avec l'empreinte de son jeton.
// Le jeton en clair n'est jamais stocké (T6).
func (r *Registre) AjouterNoeud(nom, jeton string) error {
	if nom == "" || jeton == "" {
		return &ErrEtat{Motif: "nom et jeton requis"}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.db.Exec("INSERT INTO noeud(nom, jeton_sha256) VALUES (?, ?)", nom, EmpreinteJeton(jeton))
	if err != nil {
		return &ErrEtat{Motif: "noeud deja enregistre ou empreinte en double"}
	}
	return nil
}

// RevoquerNoeud : révoque un nœud (T6, commande admin).
func (r *Registre) RevoquerNoeud(nom string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	res, err := r.db.Exec("UPDATE noeud SET revoque=1 WHERE nom=?", nom)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoeudInconnu
	}
	return nil
}

// Authentifier : jeton -> nom du nœud. Fail-closed : inconnu ou révoqué.
func (r *Registre) Authentifier(jeton string) (string, error) {
	if jeton == "" {
		return "", ErrNoeudInconnu
	}
	var nom string
	var revoque int
	err := r.db.QueryRow("SELECT nom, revoque FROM noeud WHERE jeton_sha256=?", EmpreinteJeton(jeton)).Scan(&nom, &revoque)
	if err != nil {
		return "", ErrNoeudInconnu
	}
	if revoque != 0 {
		return "", ErrNoeudRevoque
	}
	return nom, nil
}

// DeposerPaquet : enregistre un paquet EN_ATTENTE. L'émetteur (De.NodeID)
// doit être l'identité du jeton : le hub remplace De par cette identité
// et refuse toute différence (T3, 403).
func (r *Registre) DeposerPaquet(emetteur string, p Paquet, brut []byte) error {
	if err := p.Valider(); err != nil {
		return err
	}
	if p.De.NodeID != emetteur {
		return ErrDeInterdit
	}
	if len(brut) == 0 || len(brut) > MTUNet {
		return &ErrPaquetInvalide{Motif: "CBOR vide ou depassant la MTU"}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.db.Exec(
		"INSERT INTO paquet(id, passage, vers, cbor, etat) VALUES (?, ?, ?, ?, ?)",
		p.ID, p.Passage, p.Vers.NodeID, brut, EtatEnAttente)
	if err != nil {
		return ErrConflit
	}
	return nil
}

func echeanceTexte(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// ProchainPaquet : pour le nœud, réclame d'abord les PRIS expirés, puis
// prend le plus ancien EN_ATTENTE qui lui est adressé : transition PRIS,
// échéance d'accusé = maintenant + delaiAck (T4). Retourne le CBOR brut.
func (r *Registre) ProchainPaquet(nom string) ([]byte, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maintenant := echeanceTexte(time.Now())
	// Récupère les PRIS dont l'accusé n'est pas arrivé à temps (T4).
	if _, err := r.db.Exec(
		"UPDATE paquet SET etat=?, echeance=NULL WHERE etat=? AND echeance IS NOT NULL AND echeance < ?",
		EtatEnAttente, EtatPris, maintenant); err != nil {
		return nil, false, err
	}
	var id string
	var brut []byte
	err := r.db.QueryRow(
		"SELECT id, cbor FROM paquet WHERE vers=? AND etat=? ORDER BY rowid LIMIT 1",
		nom, EtatEnAttente).Scan(&id, &brut)
	if err == sql.ErrNoRows {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	echeance := echeanceTexte(time.Now().Add(r.delaiAck))
	if _, err := r.db.Exec("UPDATE paquet SET etat=?, echeance=? WHERE id=? AND etat=?",
		EtatPris, echeance, id, EtatEnAttente); err != nil {
		return nil, false, err
	}
	return brut, true, nil
}

// AckPaquet : accusé de réception par le destinataire : PRIS -> ACQUITTE,
// nouvelle échéance = maintenant + delaiTraitement (T4). Le nœud ne peut
// accuser que ses propres paquets (404 sinon, 409 si état incompatible).
func (r *Registre) AckPaquet(nom, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var vers string
	var etat string
	err := r.db.QueryRow("SELECT vers, etat FROM paquet WHERE id=?", id).Scan(&vers, &etat)
	if err == sql.ErrNoRows {
		return ErrPaquetInconnu
	}
	if err != nil {
		return err
	}
	if vers != nom || etat != EtatPris {
		return ErrConflit
	}
	echeance := echeanceTexte(time.Now().Add(r.delaiTraitement))
	_, err = r.db.Exec("UPDATE paquet SET etat=?, echeance=? WHERE id=?", EtatAcquitte, echeance, id)
	return err
}

// DeposerReponse : dépose la réponse d'un paquet (p.ReponseA = id de
// l'original). Idempotent : même réponse déposée deux fois = OK ; réponse
// différente pour le même paquet = ErrConflit (409, T4). TERMINE, ou ECHEC
// si la réponse porte Usage.Erreur (arrêt brutal signalé par le nœud, T4).
func (r *Registre) DeposerReponse(nom string, p Paquet, brut []byte) (string, error) {
	if err := p.Valider(); err != nil {
		return "", err
	}
	if p.De.NodeID != nom {
		return "", ErrDeInterdit
	}
	if !EstUUIDv7(p.ReponseA) {
		return "", &ErrPaquetInvalide{Motif: "ReponseA doit designer le paquet original (UUID v7)"}
	}
	if len(brut) > MTUNet {
		return "", &ErrPaquetInvalide{Motif: "reponse depassant la MTU (413)"}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var etat string
	var reponse []byte
	err := r.db.QueryRow("SELECT etat, reponse FROM paquet WHERE id=?", p.ReponseA).Scan(&etat, &reponse)
	if err == sql.ErrNoRows {
		return "", ErrPaquetInconnu
	}
	if err != nil {
		return "", err
	}
	if len(reponse) > 0 {
		// Réponse déjà enregistrée : identique = 200 idempotent, différente = 409.
		if string(reponse) != string(brut) {
			return "", ErrConflit
		}
		return etat, nil
	}
	if etat != EtatAcquitte {
		return "", ErrConflit
	}
	etatFinal := EtatTermine
	if p.Usage != nil && p.Usage.Erreur != "" {
		etatFinal = EtatEchec
	}
	_, err = r.db.Exec("UPDATE paquet SET etat=?, reponse=?, echeance=NULL WHERE id=?", etatFinal, brut, p.ReponseA)
	if err != nil {
		return "", err
	}
	return etatFinal, nil
}

// LireBloc : un nœud n'accède qu'aux blocs cités par ses paquets (T3).
// Non cité ou absent = ErrBlocIntrouvable (404, fail-closed).
func (r *Registre) LireBloc(nom, sha string) (string, error) {
	if len(sha) != 64 {
		return "", ErrBlocIntrouvable
	}
	rows, err := r.db.Query("SELECT cbor FROM paquet WHERE vers=?", nom)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	cite := false
	for rows.Next() {
		var brut []byte
		if err := rows.Scan(&brut); err != nil {
			return "", err
		}
		p, err := Decoder(brut)
		if err != nil {
			continue // paquet illisible : jamais de fuite au mieux
		}
		for _, b := range p.Blocs {
			if b.SHA256 == sha {
				cite = true
			}
		}
	}
	if !cite {
		return "", ErrBlocIntrouvable
	}
	var texte string
	err = r.db.QueryRow("SELECT texte FROM contenu WHERE sha256=?", sha).Scan(&texte)
	if err == sql.ErrNoRows {
		return "", ErrBlocIntrouvable
	}
	if err != nil {
		return "", err
	}
	return texte, nil
}

// DeposerContenu : méthode interne (CLI admin) — la spec T3 ne définit pas
// de route d'upload de blocs ; consigné dans le plan v0.41.
func (r *Registre) DeposerContenu(sha, texte string) error {
	if len(sha) != 64 || texte == "" {
		return &ErrEtat{Motif: "sha256 (64 hex) et texte requis"}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	_, err := r.db.Exec("INSERT OR REPLACE INTO contenu(sha256, texte) VALUES (?, ?)", sha, texte)
	return err
}

// BalayerEcheances : PRIS sans accusé -> EN_ATTENTE ; ACQUITTE au-delà du
// délai de traitement -> ECHEC, passage INCOMPLET (T4). Retourne le nombre
// de paquets retombés EN_ATTENTE.
func (r *Registre) BalayerEcheances() (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maintenant := echeanceTexte(time.Now())
	res, err := r.db.Exec(
		"UPDATE paquet SET etat=?, echeance=NULL WHERE etat=? AND echeance IS NOT NULL AND echeance < ?",
		EtatEnAttente, EtatPris, maintenant)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	if _, err := r.db.Exec(
		"UPDATE paquet SET etat=?, echeance=NULL WHERE etat=? AND echeance IS NOT NULL AND echeance < ?",
		EtatEchec, EtatAcquitte, maintenant); err != nil {
		return int(n), err
	}
	return int(n), nil
}

// EtatPaquet : état courant d'un paquet (tests, harnais, supervision).
func (r *Registre) EtatPaquet(id string) (string, error) {
	var etat string
	err := r.db.QueryRow("SELECT etat FROM paquet WHERE id=?", id).Scan(&etat)
	if err == sql.ErrNoRows {
		return "", ErrPaquetInconnu
	}
	return etat, err
}
