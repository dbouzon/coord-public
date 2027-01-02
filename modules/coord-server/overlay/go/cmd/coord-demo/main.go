// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// coord-demo is the autonomous demonstration of the COORD 1.0 Go reference
// engine: simulated adapters, no account, no API key, no network. Exit code 0
// if and only if every step is CONFORME. A demonstration is NOT evidence of
// authentication security: the engine never authenticates (spec 1, 11).
package main

import (
	"fmt"
	"os"

	"coordengine/internal/demo"
)

func main() {
	b := demo.Run()
	for _, d := range b.Details {
		fmt.Println(d)
	}
	fmt.Println()
	fmt.Printf("BILAN DEMO GO (adaptateurs SIMULES, moteur REEL) : CONFORME=%d ECART=%d\n", b.Conformes, b.Ecarts)
	fmt.Println("Limites rappelees : la demonstration ne constitue PAS une preuve de securite")
	fmt.Println("de l'authentification ; le moteur n'authentifie jamais (spec COORD 1.0, section 11).")
	if !b.OK() {
		os.Exit(1)
	}
}
