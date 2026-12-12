// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// coord-connectd : facade coord.facade.v1 entre le serveur MCP (vps-mcp)
// et le bus COORD Lang (SPEC-ARCH-HUB-01 T1, M-COORD-HUB-T1-01, #84).
// Loopback uniquement, fail-closed : aucun secret en argument CLI.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"coordengine/internal/facade"
	"coordengine/pkg/coordclient"
)

func main() {
	var (
		adresse   = flag.String("adresse", "facade@coord-connectd", "adresse bus de la facade")
		busURL    = flag.String("bus-url", "", "URL du bus COORD Lang (loopback)")
		journal   = flag.String("journal", "", "chemin du journal SDK JSONL")
		db        = flag.String("db", "", "chemin SQLite de la facade")
		ecoute    = flag.String("ecoute", "127.0.0.1:8790", "adresse d'écoute HTTP (loopback)")
		arriveeT2 = flag.String("arrivee-t2", "", "adresse de destination des demandes (agent T2)")
		jetonEnv  = flag.String("jeton-env", "COORD_FACADE_JETON_BUS", "variable du jeton BUS de la facade")
		identites = flag.String("identites", "", "identites autorisées : id:VAR_ENV,id:VAR_ENV")
	)
	flag.Parse()
	if *busURL == "" || *journal == "" || *db == "" || *arriveeT2 == "" || *identites == "" {
		fmt.Fprintln(os.Stderr, "NON_EXECUTE : bus-url, journal, db, arrivee-t2 et identites requis (fail closed)")
		os.Exit(3)
	}
	// Loopback uniquement : refuser toute adresse non locale.
	h, _, err := net.SplitHostPort(*ecoute)
	if err != nil {
		fmt.Fprintln(os.Stderr, "NON_EXECUTE : adresse d'ecoute invalide (fail closed)")
		os.Exit(3)
	}
	ip := net.ParseIP(h)
	if ip == nil || !ip.IsLoopback() {
		fmt.Fprintln(os.Stderr, "NON_EXECUTE : écoute loopback uniquement (fail closed)")
		os.Exit(3)
	}
	var ids []facade.IdentiteFacade
	for _, part := range strings.Split(*identites, ",") {
		champs := strings.SplitN(strings.TrimSpace(part), ":", 2)
		if len(champs) != 2 || champs[0] == "" || champs[1] == "" {
			fmt.Fprintln(os.Stderr, "NON_EXECUTE : identite mal formée (attendu id:VAR_ENV)")
			os.Exit(3)
		}
		ids = append(ids, facade.IdentiteFacade{ID: champs[0], JetonEnv: champs[1]})
	}
	f, err := facade.Nouvelle(facade.Config{
		Adresse:   *adresse,
		BusURL:    *busURL,
		Journal:   *journal,
		DB:        *db,
		ArriveeT2: *arriveeT2,
		Jeton:     coordclient.JetonEnvironnement{Variable: *jetonEnv},
		Identites: ids,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "NON_EXECUTE :", err)
		os.Exit(3)
	}
	defer f.Fermer()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	fmt.Println("FACADE_PRETE", *ecoute)
	if err := f.RunEcoute(ctx, *ecoute); err != nil {
		fmt.Fprintln(os.Stderr, "NON_EXECUTE :", err)
		os.Exit(1)
	}
}
