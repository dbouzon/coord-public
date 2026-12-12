// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// verif-vecteur : recette 1bis — digest du vecteur §3.2 recomputé par
// une implémentation INDÉPENDANTE du SDK (critère 1bis) : ce programme
// ne partage AUCUN code avec le SDK testé (aucun import coordengine,
// sérialiseur JCS RFC 8785 réimplémenté ici). Les octets d'entrée sont
// ceux du fichier passé en argument, jamais une copie en prose. Tout
// écart = échec : le fichier est réputé faux et signalé au pilote,
// l'implémentation n'est JAMAIS corrigée pour matcher le vecteur.
//
// Usage : go run ./tools/verif-vecteur pkg/coordclient/testdata/vecteur_3_2.json
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type vecteur struct {
	ID        string `json:"id"`
	Tour      int64  `json:"tour"`
	Depart    string `json:"depart"`
	Arrivee   string `json:"arrivee"`
	Intention string `json:"intention"`
	Payload   string `json:"payload"`
	Empreinte string `json:"empreinte"`
}

// echapperJCS : chaîne JSON conforme RFC 8785 (JCS) : pas d'échappement
// HTML (chevrons et esperluette littéraux), formes courtes b t n f r,
// autres contrôles en u+4 hexa minuscule. Réimplémentation locale,
// indépendante d'internal/jcs.
func echapperJCS(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString("\\\"")
		case '\\':
			b.WriteString("\\\\")
		case '\b':
			b.WriteString("\\b")
		case '\t':
			b.WriteString("\\t")
		case '\n':
			b.WriteString("\\n")
		case '\f':
			b.WriteString("\\f")
		case '\r':
			b.WriteString("\\r")
		default:
			if r < 0x20 {
				fmt.Fprintf(&b, "\\u%04x", r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func main() {
	chemin := "pkg/coordclient/testdata/vecteur_3_2.json"
	if len(os.Args) > 1 {
		chemin = os.Args[1]
	}
	octets, err := os.ReadFile(chemin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "VERIF-VECTEUR : lecture impossible : %v\n", err)
		os.Exit(2)
	}
	var v vecteur
	if err := json.Unmarshal(octets, &v); err != nil {
		fmt.Fprintf(os.Stderr, "VERIF-VECTEUR : vecteur illisible : %v\n", err)
		os.Exit(2)
	}
	// §3.2 : CRLF du payload remplacés par LF avant hachage.
	payload := strings.ReplaceAll(v.Payload, "\r\n", "\n")
	// Tableau [id,tour,depart,arrivee,intention,payload] en JCS.
	canonique := "[" + echapperJCS(v.ID) + "," + strconv.FormatInt(v.Tour, 10) + "," +
		echapperJCS(v.Depart) + "," + echapperJCS(v.Arrivee) + "," +
		echapperJCS(v.Intention) + "," + echapperJCS(payload) + "]"
	sum := sha256.Sum256([]byte(canonique))
	calcule := "sha256-jcs:" + hex.EncodeToString(sum[:])
	if calcule != v.Empreinte {
		fmt.Fprintf(os.Stderr, "VERIF-VECTEUR : ÉCHEC\n"+
			"  fichier           : %s\n  empreinte annoncée : %s\n  empreinte recalculée : %s\n"+
			"  forme canonique    : %s\n"+
			"  Le fichier vecteur est réputé FAUX : le signaler au pilote.\n"+
			"  L'implémentation n'est jamais corrigée pour matcher le vecteur.\n",
			chemin, v.Empreinte, calcule, canonique)
		os.Exit(1)
	}
	fmt.Println("VERIF-VECTEUR : CONFORME " + calcule + " (fichier " + chemin + ")")
}
