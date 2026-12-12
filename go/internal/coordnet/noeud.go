// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	_ "modernc.org/sqlite"
)

// Modele : fonction d'appel au modèle, injectée (tests, harnais). Le nœud
// note l'identifiant du paquet AVANT d'appeler le modèle, puis enregistre
// la réponse AVANT de l'envoyer (T4).
type Modele func(ctx context.Context, p Paquet) (Paquet, error)

// Noeud : coordnode — client HTTPS SORTANT uniquement (aucun port ouvert,
// T1). Poll long, accusé, appel modèle, dépôt de la réponse. Reconnexion
// avec backoff. Fail-closed partout.
type Noeud struct {
	nom       string
	jeton     string
	base      string // ex. http://127.0.0.1:8080 (loopback en dev)
	client    *http.Client
	modele    Modele
	stock     *sql.DB
	cacheBloc map[string]string // sha256 -> texte, vérifié à chaque usage
	delaiPoll time.Duration
	backoff   time.Duration
}

// OuvrirNoeud : ouvre le nœud avec son stockage local SQLite (réponses
// enregistrées avant envoi, reprise après arrêt brutal). Le jeton reste en
// mémoire / fichier de confiance local, jamais en dépôt (brief §4).
func OuvrirNoeud(nom, jeton, base, cheminStock string, modele Modele) (*Noeud, error) {
	if nom == "" || jeton == "" || base == "" {
		return nil, &ErrEtat{Motif: "nom, jeton et base requis"}
	}
	db, err := sql.Open("sqlite", cheminStock)
	if err != nil {
		return nil, fmt.Errorf("stock local indisponible : %w", err)
	}
	for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000"} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, err
		}
	}
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS paquet_local(
	  id TEXT PRIMARY KEY,
	  etat TEXT NOT NULL DEFAULT 'PRIS',
	  reponse BLOB
	)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Noeud{
		nom:       nom,
		jeton:     jeton,
		base:      base,
		client:    &http.Client{Timeout: 45 * time.Second},
		modele:    modele,
		stock:     db,
		cacheBloc: make(map[string]string),
		delaiPoll: 35 * time.Second,
		backoff:   time.Second,
	}, nil
}

// Fermer : ferme le stockage local.
func (n *Noeud) Fermer() error { return n.stock.Close() }

func (n *Noeud) appel(methode, chemin string, corps []byte) (*http.Response, error) {
	var body io.Reader
	if corps != nil {
		body = bytes.NewReader(corps)
	}
	req, err := http.NewRequest(methode, n.base+chemin, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+n.jeton)
	if corps != nil {
		req.Header.Set("Content-Type", "application/cbor")
	}
	return n.client.Do(req)
}

// TraiterUn : une itération — poll, accusé, réponse (renvoi sans rappel si
// déjà enregistrée, sinon appel modèle puis dépôt). Retourne true si un
// paquet a été traité.
func (n *Noeud) TraiterUn(ctx context.Context) (bool, error) {
	resp, err := n.appel("GET", "/v1/paquets/suivant", nil)
	if err != nil {
		return false, err // reconnexion gérée par Boucle (backoff)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNoContent {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("poll refuse : HTTP %d", resp.StatusCode)
	}
	brut, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, err
	}
	p, err := Decoder(brut) // fail-closed
	if err != nil {
		return false, err
	}
	if p.Vers.NodeID != n.nom {
		return false, &ErrPaquetInvalide{Motif: "paquet adresse a un autre noeud"}
	}
	// Vérification SHA-256 de chaque bloc, y compris depuis le cache (T4/T7).
	for _, b := range p.Blocs {
		if err := n.verifierBloc(ctx, b); err != nil {
			return false, err
		}
	}
	// Accusé de réception (PRIS -> ACQUITTE).
	if resp, err := n.appel("POST", "/v1/paquets/"+p.ID+"/ack", nil); err != nil {
		return false, err
	} else {
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return false, fmt.Errorf("ack refuse : HTTP %d", resp.StatusCode)
		}
	}
	// Réponse déjà enregistrée localement (arrêt brutal après l'appel) :
	// on la renvoie SANS rappeler le modèle (T4).
	if rep, ok, err := n.reponseConnue(p.ID); err != nil {
		return false, err
	} else if ok {
		return true, n.deposerReponse(rep)
	}
	// Note l'identifiant AVANT d'appeler le modèle (T4).
	if err := n.enregistrerPris(p.ID); err != nil {
		return false, err
	}
	rep, err := n.modele(ctx, p)
	if err != nil {
		// Échec signalé, sans rappel : réponse avec Usage.Erreur -> ECHEC.
		rep = p
		rep.ID = nouvelUUIDv7()
		rep.ReponseA = p.ID
		rep.Genre = "reponse"
		rep.Usage = &Usage{Erreur: err.Error(), Tentatives: 1}
	}
	// La réponse est émise par CE nœud : De = identité du jeton (T3).
	rep.De.NodeID = n.nom
	repBrut, err := Encoder(rep) // fail-closed, MTU respectée
	if err != nil {
		return false, err
	}
	// Enregistre la réponse AVANT de l'envoyer (T4).
	if err := n.enregistrerReponse(p.ID, repBrut); err != nil {
		return false, err
	}
	return true, n.deposerReponse(repBrut)
}

func (n *Noeud) deposerReponse(brut []byte) error {
	resp, err := n.appel("POST", "/v1/reponses", brut)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("depot reponse refuse : HTTP %d", resp.StatusCode)
	}
	return nil
}

// Boucle : poll en continu avec reconnexion (backoff exponentiel plafonné).
func (n *Noeud) Boucle(ctx context.Context) error {
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		_, err := n.TraiterUn(ctx)
		if err == nil {
			n.backoff = time.Second
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(n.backoff):
		}
		if n.backoff < 30*time.Second {
			n.backoff *= 2
		}
	}
}

// RepriseAuDemarrage : appel commencé sans réponse enregistrée (arrêt
// brutal) -> signale un échec au hub, ne rappelle pas le modèle (T4).
func (n *Noeud) RepriseAuDemarrage(ctx context.Context) error {
	rows, err := n.stock.Query("SELECT id FROM paquet_local WHERE reponse IS NULL")
	if err != nil {
		return err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		p := Paquet{
			Version:  Version,
			ID:       nouvelUUIDv7(),
			ReponseA: id,
			Passage:  "reprise",
			De:       Adresse{NetworkID: "coord", OrganizationID: "org", NodeID: n.nom},
			Vers:     Adresse{NetworkID: "coord", OrganizationID: "org", NodeID: "hub"},
			Genre:    "reponse",
			Usage:    &Usage{Erreur: "arrêt brutal avant réponse enregistrée", Tentatives: 1},
		}
		brut, err := Encoder(p)
		if err != nil {
			return err
		}
		if err := n.deposerReponse(brut); err != nil && ctx.Err() == nil {
			return err
		}
	}
	return nil
}

func (n *Noeud) enregistrerPris(id string) error {
	_, err := n.stock.Exec("INSERT OR IGNORE INTO paquet_local(id, etat) VALUES (?, ?)", id, EtatPris)
	return err
}

func (n *Noeud) enregistrerReponse(id string, brut []byte) error {
	_, err := n.stock.Exec("UPDATE paquet_local SET reponse=?, etat=? WHERE id=?", brut, EtatTermine, id)
	return err
}

func (n *Noeud) reponseConnue(id string) ([]byte, bool, error) {
	var brut []byte
	err := n.stock.QueryRow("SELECT reponse FROM paquet_local WHERE id=?", id).Scan(&brut)
	if err == sql.ErrNoRows || len(brut) == 0 {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return brut, true, nil
}

// verifierBloc : empreinte SHA-256 du bloc, y compris depuis le cache ;
// bloc altéré ou absent -> rejet du cache et retéléchargement (T7).
func (n *Noeud) verifierBloc(ctx context.Context, b RefBloc) error {
	if len(b.SHA256) != 64 {
		return &ErrPaquetInvalide{Motif: "empreinte de bloc mal formee"}
	}
	if texte, ok := n.cacheBloc[b.SHA256]; ok {
		if empreinte(texte) == b.SHA256 {
			return nil
		}
		delete(n.cacheBloc, b.SHA256) // altéré en cache : rejeté
	}
	resp, err := n.appel("GET", "/v1/blocs/"+b.SHA256, nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &ErrPaquetInvalide{Motif: "bloc indisponible ou non cite (HTTP " + fmt.Sprint(resp.StatusCode) + ")"}
	}
	corps, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if empreinte(string(corps)) != b.SHA256 {
		return &ErrPaquetInvalide{Motif: "bloc retélécharge dont l'empreinte ne correspond pas : rejet fail-closed"}
	}
	n.cacheBloc[b.SHA256] = string(corps)
	return nil
}

func empreinte(texte string) string {
	s := sha256.Sum256([]byte(texte))
	return hex.EncodeToString(s[:])
}

var errUUID = errors.New("uuid v7 indisponible")

// nouvelUUIDv7 : UUID v7 (128 bits aléatoires, version 7, variante RFC).
func nouvelUUIDv7() string {
	var b [16]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		panic(errUUID)
	}
	b[6] = (b[6] & 0x0f) | 0x70
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
