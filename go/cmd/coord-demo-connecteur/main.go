// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// coord-demo-connecteur : démonstrateur du SDK Coord-Connect
// (go/pkg/coordclient, mission M-COORD-CONNECT-01). Il montre le geste
// minimal pour SE CONNECTER au bus Coord Lang v0.7 (atelier) :
// NouveauClient (verrou + auto-test + announce annuaire), dépôt direct
// optionnel, puis Boucle mono-consommateur avec un AppAdapter echo.
// Aucune logique de tour ni de gouvernance (SEC-01) : c'est un client
// du bus, pas un décideur.
//
// Jeton : variable d'environnement COORD_JETON (jamais en CLI, jamais
// affiché). Sortie propre sur SIGINT/SIGTERM : withdraw annuaire,
// verrou et journal libérés par le SDK.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"coordengine/internal/coordlang"
	"coordengine/pkg/coordclient"
)

// echo : AppAdapter minimal — journalise chaque paquet reçu et répond
// un VERDICT si -repondre.
type echo struct {
	repondre bool
	vus      int
}

func (e *echo) OnPaquet(ctx context.Context, p coordclient.PaquetRecu) (*coordlang.Paquet, error) {
	e.vus++
	fmt.Printf("[REÇU] id=%s tour=%d depart=%s intention=%s payload=%q\n",
		p.Paquet.ID, p.Paquet.Tour, p.Paquet.Depart, p.Paquet.Intention, p.Paquet.Payload)
	if !e.repondre {
		return nil, nil // ack direct, aucune réponse
	}
	return &coordlang.Paquet{
		Tour:      p.Paquet.Tour,
		Arrivee:   p.Paquet.Depart,
		Intention: "VERDICT",
		Payload:   "coord-demo-connecteur : paquet " + p.Paquet.ID + " reçu",
	}, nil
}

func main() {
	adresse := flag.String("adresse", "", "adresse du connecteur role@process (obligatoire, jamais pilote@coord ni coordinatrice@systeme)")
	bus := flag.String("bus", "http://127.0.0.1:8790", "URL du bus (loopback v1, mode atelier v0.7)")
	journal := flag.String("journal", "coord-demo-connecteur-journal.jsonl", "chemin du journal de reprise/idempotence")
	deposer := flag.String("deposer", "", "payload à déposer une fois connecté (optionnel)")
	arrivee := flag.String("arrivee", "", "destination du dépôt (obligatoire si -deposer)")
	tour := flag.String("tour", "", "tour du dépôt (obligatoire si -deposer, sémantique = la tour)")
	intention := flag.String("intention", "CONTRIBUTION", "intention du dépôt")
	boucle := flag.Bool("boucle", false, "consommer la boîte en boucle après le dépôt éventuel")
	repondre := flag.Bool("repondre", false, "répondre un VERDICT à chaque paquet reçu (nécessite -boucle)")
	flag.Parse()

	if *adresse == "" {
		fmt.Fprintln(os.Stderr, "coord-demo-connecteur : -adresse role@process obligatoire")
		os.Exit(2)
	}
	if *deposer != "" && (*arrivee == "" || *tour == "") {
		fmt.Fprintln(os.Stderr, "coord-demo-connecteur : -deposer exige -arrivee et -tour")
		os.Exit(2)
	}
	if *repondre && !*boucle {
		fmt.Fprintln(os.Stderr, "coord-demo-connecteur : -repondre n'a d'effet qu'avec -boucle")
		os.Exit(2)
	}
	if os.Getenv("COORD_JETON") == "" {
		fmt.Fprintln(os.Stderr, "coord-demo-connecteur : COORD_JETON absent de l'environnement (refus local, aucun appel réseau)")
		os.Exit(2)
	}

	cfg := coordclient.Config{
		Adresse: *adresse,
		BusURL:  *bus,
		Journal: *journal,
		// Jeton/Horloge/Aleatoire : défauts du SDK (COORD_JETON, système).
		// Annuaire live §5.7 : actif par défaut (announce/heartbeat/withdraw).
	}
	c, err := coordclient.NouveauClient(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "coord-demo-connecteur : connexion impossible : %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("[CONNECTÉ] adresse=%s bus=%s journal=%s\n", *adresse, *bus, *journal)

	if *deposer != "" {
		p, err := c.Deposer(context.Background(), *tour, *intention, *arrivee, *deposer)
		if err != nil {
			fmt.Fprintf(os.Stderr, "coord-demo-connecteur : dépôt refusé : %v\n", err)
			_ = c.Close()
			os.Exit(1)
		}
		fmt.Printf("[DÉPOSÉ] id=%s empreinte=%s arrivee=%s\n", p.ID, p.Empreinte, p.Arrivee)
	}

	if !*boucle {
		if err := c.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "coord-demo-connecteur : Close : %v\n", err)
			os.Exit(1)
		}
		fmt.Println("[FERMÉ] withdraw émis, verrou et journal libérés")
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app := &echo{repondre: *repondre}
	err = c.Boucle(ctx, app) // ne retourne que sur signal, arrêt bus déterministe ou reprise impossible
	_ = c.Close()            // idempotent : withdraw/verrou déjà traités à la sortie de Boucle
	if err != nil && err != context.Canceled {
		fmt.Fprintf(os.Stderr, "coord-demo-connecteur : boucle arrêtée : %v (paquets vus : %d)\n", err, app.vus)
		os.Exit(1)
	}
	fmt.Printf("[ARRÊT PROPRE] signal reçu, %d paquet(s) traité(s)\n", app.vus)
}
