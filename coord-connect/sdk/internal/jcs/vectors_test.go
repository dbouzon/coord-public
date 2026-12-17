// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

package jcs

import (
    "encoding/json"
    "os"
    "testing"
)

func TestSharedVectors(t *testing.T) {
    b, err := os.ReadFile("../../../../schemas/vectors/jcs-v1.json")
    if err != nil { t.Fatal(err) }
    var file struct { Cas []struct {
        ID string `json:"id"`
        Entree json.RawMessage `json:"entree"`
        Attendue *string `json:"sortie_attendue"`
    } `json:"cas"` }
    if err := json.Unmarshal(b, &file); err != nil { t.Fatal(err) }
    if len(file.Cas) == 0 { t.Fatal("no vectors") }
    for _, c := range file.Cas {
        t.Run(c.ID, func(t *testing.T) {
            var v any
            if err := json.Unmarshal(c.Entree, &v); err != nil { t.Fatal(err) }
            got, err := Canonical(v)
            if c.Attendue == nil {
                if err == nil { t.Fatalf("expected rejection, got %s", got) }
                return
            }
            if err != nil { t.Fatal(err) }
            if string(got) != *c.Attendue { t.Fatalf("got %q want %q", got, *c.Attendue) }
        })
    }
}
