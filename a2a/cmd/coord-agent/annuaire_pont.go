// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/dbouzon/osnias-clearing/coord/a2a/annuaire"
)

// brancherAnnuaire : pont additif vers l'annuaire live Coord Lang v0.7
// (mission M-COORD-A2A-LANG07-01). INACTIF par defaut : sans -bus-url,
// rien ne change. Avec les trois options -bus-url/-bus-jeton/-coord-adresse :
// announce au demarrage, heartbeat periodique (30 s, SPEC §4.2 intervalle
// par defaut), withdraw volontaire a l'arret (SIGINT/SIGTERM).
// Aucune erreur d'annuaire n'est fatale : observation != autorisation
// (SPEC v0.7 §3.5) ; le serveur A2A reste le service principal.
func brancherAnnuaire(busURL, busJeton, coordAdresse string) {
	if busURL == "" {
		return // pont inactif, comportement inchang
	}
	if busJeton == "" || coordAdresse == "" {
		fmt.Fprintln(os.Stderr, "ERREUR : -bus-jeton et -coord-adresse requis avec -bus-url (fail closed)")
		os.Exit(2)
	}
	cl, err := annuaire.Nouveau(annuaire.Config{
		BusURL: busURL, Jeton: busJeton, Adresse: coordAdresse,
		DisplayName: "coord-agent",
		Software:    &annuaire.Logiciel{Name: "coord-agent", Version: "0.7"},
		Capabilities: []annuaire.Capacite{{
			ID:          "coord.agent.text",
			Description: "dialogue texte brut du serveur agent A2A",
			Input:       []string{"text/plain"},
			Output:      []string{"text/plain"},
		}},
		Journal: func(cat annuaire.CategorieErreur, evenement, detail string) {
			fmt.Fprintf(os.Stderr, "[ANNUAIRE] %s %s : %s\n", evenement, cat, detail)
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "ERREUR annuaire :", err)
		os.Exit(2)
	}
	ctx := context.Background()
	if _, ea := cl.Announce(ctx); ea != nil {
		fmt.Fprintln(os.Stderr, "ANNUAIRE_ANNONCE_ECHEC :", ea)
	} else {
		fmt.Println("ANNUAIRE_ANNONCE : OK", coordAdresse)
	}
	go func() {
		tick := time.NewTicker(30 * time.Second)
		defer tick.Stop()
		for range tick.C {
			if _, ea := cl.Heartbeat(ctx, "healthy"); ea != nil {
				fmt.Fprintln(os.Stderr, "ANNUAIRE_HEARTBEAT_ECHEC :", ea)
			}
		}
	}()
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		ctxRet, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if _, ea := cl.Withdraw(ctxRet); ea != nil {
			fmt.Fprintln(os.Stderr, "ANNUAIRE_WITHDRAW_ECHEC :", ea)
		} else {
			fmt.Println("ANNUAIRE_RETRAIT : OK")
		}
		os.Exit(0)
	}()
}
