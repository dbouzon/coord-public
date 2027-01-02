// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "encoding/json"
    "io"
    "os"
)

// Only the public catalogue fields are exposed. No connector is invoked.
type publicAPI struct {
    Key string `json:"cle"`
    Name string `json:"nom"`
    Kind string `json:"type"`
    Base string `json:"endpoint_base"`
    Protocol string `json:"protocole"`
    Model *string `json:"modele_reference"`
    Prices struct {
        Input *float64 `json:"entree_usd_par_million_jetons"`
        Output *float64 `json:"sortie_usd_par_million_jetons"`
    } `json:"tarifs_publics"`
    PriceSource string `json:"source_tarif"`
}

type publicCatalogue struct {
    Catalogue string `json:"catalogue"`
    Version string `json:"version"`
    Updated string `json:"mise_a_jour_utc"`
    APIs []publicAPI `json:"apis"`
}

func readPublicCatalogue(path string) (*publicCatalogue, bool) {
    if path == "" { return nil, false }
    f, err := os.Open(path)
    if err != nil { return nil, false }
    defer f.Close()
    const max = 4 << 20
    b, err := io.ReadAll(io.LimitReader(f, max+1))
    if err != nil || len(b) > max { return nil, false }
    var c publicCatalogue
    if json.Unmarshal(b, &c) != nil || c.Catalogue != "coord-api" || c.APIs == nil {
        return nil, false
    }
    for _, api := range c.APIs {
        if api.Key == "" || api.Name == "" { return nil, false }
    }
    return &c, true
}
