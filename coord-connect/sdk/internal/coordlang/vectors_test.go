// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

package coordlang

import (
    "encoding/json"
    "os"
    "testing"
)

func TestSharedPacketVectors(t *testing.T) {
    b, err := os.ReadFile("../../../../schemas/vectors/coordlang-v1.json")
    if err != nil { t.Fatal(err) }
    var f struct { Cas []struct {
        ID string `json:"id"`
        Entree Paquet `json:"entree"`
        Attendue string `json:"sortie_attendue"`
    } `json:"cas"` }
    if err := json.Unmarshal(b, &f); err != nil { t.Fatal(err) }
    if len(f.Cas)==0 { t.Fatal("no vectors") }
    for _, c := range f.Cas {
        t.Run(c.ID, func(t *testing.T) {
            got := "OK"
            if r := c.Entree.ValiderForme(); r != nil { got = r.Code
            } else if r := c.Entree.VerifierEmpreinte(); r != nil { got = r.Code }
            if got != c.Attendue { t.Fatalf("got %s want %s", got, c.Attendue) }
        })
    }
}
