// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordconnect : Coord-Connect v0.6 — raccord d'une application locale
// au réseau COORD sur le profil LANG (CNET v2 + TCC v0.2 + Coord Lang v0.7).
// Modes embarqué (cette bibliothèque) et déporté (démon sur socket Unix).
// Pile figée embarquée : codecs coordrail v0.47 et règles coordlang v0.7,
// copies conformes de go/internal @91bd1d58 — aucune dérive autorisée.
package coordconnect

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect/v0.6/internal/coordlang"
	rail "github.com/dbouzon/coord-public/coord-connect/v0.6/internal/coordrail"
)

// Config : raccord d'une application. JetonChemin : fichier jeton machine,
// permissions 0600 exigées (fail-closed).
type Config struct {
	Host        string // adresse de la coordinatrice (loopback de référence)
	Machine     string // identité de la machine locale (ex. "atelier-b")
	JetonChemin string // fichier jeton machine, 0600 exact
}

// Carte : entrée de la carte Net publiée par la coordinatrice.
type Carte struct {
	Nom     string
	Adresse string
	Type    string
	Octet   byte
	Port    int
}

// Reçu : reçu d'admission corrélé (coord.lang.admission.v1).
type Reçu struct {
	Type      string
	PacketID  string
	Empreinte string
	Statut    string
	Code      string
}

// Réponse : trame retour applicative d'un appel (CONTRIBUTION/ECHEC_TECHNIQUE).
type Réponse struct {
	Opcode  byte
	Payload json.RawMessage
}

// État : état d'un appel dans le registre distant (coord.lang.call.state.v1).
type État struct {
	RequestID string
	Status    string
}

// Raccord : connexion CNET v2 authentifiée vers un connecteur LANG.
type Raccord struct {
	conn   *rail.Connexion
	depart string
}

// DemanderCarte : récupère la carte Net (nécessite jeton machine).
func DemanderCarte(cfg Config) ([]Carte, error) {
	jeton, err := chargerJeton(cfg.JetonChemin)
	if err != nil {
		return nil, err
	}
	c, err := rail.DemanderCarte(cfg.Host, cfg.Machine, jeton)
	if err != nil {
		return nil, err
	}
	cs := make([]Carte, 0, len(c.Connecteurs))
	for _, x := range c.Connecteurs {
		cs = append(cs, Carte{Nom: x.Nom, Adresse: x.Adresse, Type: x.Type, Octet: x.Octet, Port: x.Port})
	}
	return cs, nil
}

// Ouvrir : négocie la connexion CNET v2 avec le connecteur cible.
// depart : adresse Lang de l'application (ex. "app@coord").
func Ouvrir(cfg Config, c Carte, depart string) (*Raccord, error) {
	jeton, err := chargerJeton(cfg.JetonChemin)
	if err != nil {
		return nil, err
	}
	conn, err := rail.Connecter(cfg.Host, cfg.Machine, jeton, rail.ConnecteurCarte{
		Nom: c.Nom, Adresse: c.Adresse, Type: c.Type, Octet: c.Octet, Port: c.Port})
	if err != nil {
		return nil, err
	}
	return &Raccord{conn: conn, depart: depart}, nil
}

// nouveauID : UUID v4 (l'ID d'un paquet Lang est un UUID, forme figée).
func nouveauID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return hex.EncodeToString(b[:4]) + "-" + hex.EncodeToString(b[4:6]) + "-" + hex.EncodeToString(b[6:8]) + "-" + hex.EncodeToString(b[8:10]) + "-" + hex.EncodeToString(b[10:])
}

// paquet : construit un paquet Lang avec empreinte canonique.
func paquet(arrivee, intention, payload string) (lang.Paquet, error) {
	p := lang.Paquet{
		ID: nouveauID(), LangVersion: lang.LangVersion, Tour: 0,
		Depart:     "",
		Arrivee:    arrivee,
		Intention:  intention,
		Horodatage: time.Now().UTC().Format(time.RFC3339),
		Payload:    payload,
	}
	emp, err := lang.EmpreinteJCS(p)
	if err != nil {
		return lang.Paquet{}, err
	}
	p.Empreinte = emp
	return p, nil
}

// Info : dépose une intention INFO, rend le reçu d'admission corrélé.
// L'ID du paquet (UUID) est généré et rendu dans le reçu.
func (r *Raccord) Info(arrivee, payload string) (Reçu, error) {
	p, err := paquet(arrivee, lang.IntentionInfo, payload)
	if err != nil {
		return Reçu{}, err
	}
	p.Depart = r.depart
	p.Empreinte, err = lang.EmpreinteJCS(p)
	if err != nil {
		return Reçu{}, err
	}
	rec, err := r.conn.EnvoyerInfo(p)
	if err != nil {
		return Reçu{}, err
	}
	return reçuDe(rec), nil
}

// Appel : dépose une intention DEMANDE (charge coord.lang.call.v1) et lit la
// réponse applicative sur la même connexion. Le RequestID (UUID) est généré
// et rendu : l'application le conserve pour la reprise (État).
func (r *Raccord) Appel(arrivee, operation string, params json.RawMessage, delai time.Duration) (Reçu, Réponse, string, error) {
	requestID := nouveauID()
	charge := lang.ChargeAppel{
		Type:       lang.TypeCallV1,
		RequestID:  requestID,
		Operation:  operation,
		Params:     params,
		DeadlineAt: time.Now().UTC().Add(delai).Format(time.RFC3339),
	}
	raw, err := json.Marshal(charge)
	if err != nil {
		return Reçu{}, Réponse{}, "", err
	}
	p, err := paquet(arrivee, lang.IntentionDemande, string(raw))
	if err != nil {
		return Reçu{}, Réponse{}, "", err
	}
	p.Depart = r.depart
	p.Empreinte, err = lang.EmpreinteJCS(p)
	if err != nil {
		return Reçu{}, Réponse{}, "", err
	}
	rec, rep, err := r.conn.Appeler(p, charge)
	if err != nil {
		return Reçu{}, Réponse{}, "", err
	}
	return reçuDe(rec), Réponse{Opcode: rep.Opcode, Payload: append(json.RawMessage(nil), rep.Payload...)}, requestID, nil
}

// État : consulte l'état d'un appel dans le registre distant
// (coord.lang.call.state.v1). La charge doit être posée avant l'empreinte :
// ConsulterÉtat réécrit un payload identique côté client transport.
func (r *Raccord) État(arrivee, requestID string) (Reçu, État, error) {
	charge, _ := json.Marshal(lang.ChargeÉtatAppel{
		Type: lang.TypeCallStateV1, RequestID: requestID, Status: ""})
	p, err := paquet(arrivee, lang.IntentionInfo, string(charge))
	if err != nil {
		return Reçu{}, État{}, err
	}
	p.Depart = r.depart
	p.Empreinte, err = lang.EmpreinteJCS(p)
	if err != nil {
		return Reçu{}, État{}, err
	}
	rec, etat, err := r.conn.ConsulterÉtat(p, requestID)
	if err != nil {
		return Reçu{}, État{}, err
	}
	return reçuDe(rec), État{RequestID: etat.RequestID, Status: etat.Status}, nil
}

// Fermer : arrête la connexion (l'annonce d'annuaire relève du service).
func (r *Raccord) Fermer() { r.conn.Fermer() }

func reçuDe(rec rail.ReçuAdmission) Reçu {
	return Reçu{Type: rec.Type, PacketID: rec.PacketID, Empreinte: rec.PacketFingerprint, Statut: rec.Status, Code: rec.Code}
}

// chargerJeton : lecture du fichier jeton, permissions 0600 exactes.
func chargerJeton(chemin string) ([]byte, error) {
	info, err := os.Stat(chemin)
	if err != nil {
		return nil, fmt.Errorf("jeton machine introuvable : %w", err)
	}
	if info.Mode().Perm() != 0o600 {
		return nil, fmt.Errorf("jeton machine %s : permissions %o, 0600 exigé (fail-closed)", chemin, info.Mode().Perm())
	}
	return os.ReadFile(chemin)
}
