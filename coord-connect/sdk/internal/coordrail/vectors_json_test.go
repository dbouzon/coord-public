// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

package coordrail

import (
    "encoding/json"
    "os"
    "testing"
)

func TestSharedStrictJSONVectors(t *testing.T) {
    b, err := os.ReadFile("../../../../schemas/vectors/coordlang-json-v1.json")
    if err != nil { t.Fatal(err) }
    var f struct { Cas []struct {
        ID string `json:"id"`
        Entree string `json:"entree"`
        Attendue bool `json:"sortie_attendue"`
    } `json:"cas"` }
    if err := json.Unmarshal(b, &f); err != nil { t.Fatal(err) }
    if len(f.Cas)==0 { t.Fatal("no vectors") }
    for _, c := range f.Cas {
        t.Run(c.ID, func(t *testing.T) {
            var v map[string]any
            ok := décoderJSONStrict([]byte(c.Entree), &v) == nil
            if ok != c.Attendue { t.Fatalf("got %v want %v", ok, c.Attendue) }
        })
    }
}
