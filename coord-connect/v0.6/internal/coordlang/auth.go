// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Authentification (spec §4) : chaque emetteur a son jeton secret, transmis
// par Authorization: Bearer. La tour ne conserve que l'empreinte du jeton,
// sait le revoquer et n'en ecrit aucun dans les journaux.

// Jeton : empreinte, adresses depart couvertes, expiration, revoque.
type Jeton struct {
	Hash    string
	Departs map[string]bool
	Exp     time.Time
	Revoque bool
}

// Auth : annuaire des jetons par empreinte.
type Auth struct {
	parHash map[string]*Jeton
}

func NouvelleAuth() *Auth {
	return &Auth{parHash: map[string]*Jeton{}}

}

func EmpreinteJeton(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Emettre enregistre un jeton (secret jamais conserve).
func (a *Auth) Emettre(secret string, departs []string, exp time.Time) *Jeton {
	j := &Jeton{Hash: EmpreinteJeton(secret), Departs: map[string]bool{}, Exp: exp}
	for _, d := range departs {
		j.Departs[d] = true
	}
	a.parHash[j.Hash] = j
	return j
}

// Revoquer retire un jeton (l'empreinte reste connue, rejet 401).
func (a *Auth) Revoquer(secret string) {
	if j, ok := a.parHash[EmpreinteJeton(secret)]; ok {
		j.Revoque = true
	}
}

// Verifier : 401 si jeton absent, expire ou revoque ; 403 si le depart
// n'est pas couvert (§6, r3 : codes HTTP exacts, jamais un 400 generique).
func (a *Auth) Verifier(secret, depart string) *Rejet {
	j, ok := a.parHash[EmpreinteJeton(secret)]
	if !ok || j.Revoque || (!j.Exp.IsZero() && time.Now().After(j.Exp)) {
		return RejetEmetteurNonAutorise401()
	}
	if !j.Departs[depart] {
		return RejetEmetteurNonAutorise403()
	}
	return nil
}

// Couvre indique si l'adresse est lisible par ce jeton (boite, ack).
func (a *Auth) Couvre(secret, adresse string) bool {
	j, ok := a.parHash[EmpreinteJeton(secret)]
	return ok && !j.Revoque && (j.Exp.IsZero() || time.Now().Before(j.Exp)) && j.Departs[adresse]
}
{Ϳ