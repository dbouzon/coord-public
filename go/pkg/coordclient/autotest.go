// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"coordengine/internal/coordlang"
)

// vecteur32 : octets exacts de testdata/vecteur_3_2.json, copie
// verbatim de v0.6 §3.2 (repris tel quel par la v0.7). Jamais réécrit
// en prose (§5.1).
//
//go:embed testdata/vecteur_3_2.json
var vecteur32 []byte

type vecteurDeTest struct {
	ID        string `json:"id"`
	Tour      int64  `json:"tour"`
	Depart    string `json:"depart"`
	Arrivee   string `json:"arrivee"`
	Intention string `json:"intention"`
	Payload   string `json:"payload"`
	Empreinte string `json:"empreinte"`
}

// autoTestVecteur : rejoue le vecteur de référence champ pour champ
// (§5.1), avec injection d'un CRLF (recette 1 : la normalisation
// CRLF->LF est couverte). Écart = refus de démarrer,
// VECTEUR_NON_CONFORME. L'implémentation n'est jamais corrigée pour
// matcher le vecteur : le fichier fait foi.
func autoTestVecteur() error {
	var v vecteurDeTest
	if err := json.Unmarshal(vecteur32, &v); err != nil {
		return fmt.Errorf("%w : vecteur illisible : %v", ErrVecteurNonConforme, err)
	}
	p := coordlang.Paquet{
		ID: v.ID, Tour: v.Tour, Depart: v.Depart, Arrivee: v.Arrivee,
		Intention: v.Intention,
		Payload:   strings.ReplaceAll(v.Payload, "\n", "\r\n"), // injection CRLF
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		return fmt.Errorf("%w : %v", ErrVecteurNonConforme, err)
	}
	if emp != v.Empreinte {
		return fmt.Errorf("%w : empreinte calculée %s != annoncée %s", ErrVecteurNonConforme, emp, v.Empreinte)
	}
	return nil
}
