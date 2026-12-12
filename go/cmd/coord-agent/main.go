// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// coord-agent : agent d'inférence permanent (SPEC-ARCH-HUB-01 §9 T2,
// issue #85). Consomme les DEMANDE facade, appelle LLMBridge, publie
// résultat ou échec à code stable, traite les résolutions non acquittées.
// Fail-closed : jetons par environnement uniquement, hub loopback,
// aucun secret en argument CLI ni en journal.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"coordengine/internal/agent"
	"coordengine/pkg/coordclient"
)

func main() {
	var cfg agent.Config
	adresse := flag.String("adresse", "agent@coord-agent", "adresse bus de l'agent")
	bus := flag.String("bus", "", "URL du bus COORD Lang (loopback)")
	journal := flag.String("journal", "", "chemin du journal SDK (JSONL, FS local)")
	facade := flag.String("facade", "", "adresse bus de la facade (destination des réponses)")
	hub := flag.String("hub", "", "URL LLMBridge (loopback uniquement)")
	modele := flag.String("modele", "", "modèle demandé au hub")
	mission := flag.String("mission", "hub-t2", "étiquette mission X-Coord-Mission")
	maxTokens := flag.Int("max-tokens", 1000, "max_tokens (borne 2000)")
	jetonEnv := flag.String("jeton-env", "COORD_JETON_BUS_T2", "variable du jeton bus T2")
	jetonHubEnv := flag.String("jeton-hub-env", "COORD_JETON_HUB_T2", "variable du jeton hub T2")
	jetonBusFichier := flag.String("jeton-bus-fichier", "", "fichier du jeton bus T2 (0600, prioritaire sur --jeton-env)")
	jetonHubFichier := flag.String("jeton-hub-fichier", "", "fichier du jeton hub T2 (0600, prioritaire sur --jeton-hub-env)")
	etats := flag.String("etats", "", "chemin du registre d appels en attente (JSON, reprise après redémarrage)")
	marge := flag.String("marge", "60s", "marge avant expire_at (durée Go)")
	cadence := flag.String("cadence", "60s", "cadence des notifications (durée Go)")
	delaiHub := flag.String("delai-hub", "90s", "délai HTTP hub (durée Go)")
	flag.Parse()

	var jeton, jetonHub coordclient.FournisseurJeton
	jeton = coordclient.JetonEnvironnement{Variable: *jetonEnv}
	if *jetonBusFichier != "" {
		jeton = coordclient.JetonFichier{Chemin: *jetonBusFichier}
	}
	jetonHub = coordclient.JetonEnvironnement{Variable: *jetonHubEnv}
	if *jetonHubFichier != "" {
		jetonHub = coordclient.JetonFichier{Chemin: *jetonHubFichier}
	}
	cfg = agent.Config{
		Adresse:       *adresse,
		BusURL:        *bus,
		Journal:       *journal,
		Jeton:         jeton,
		ArriveeFacade: *facade,
		Mission:       *mission,
		Modele:        *modele,
		MaxTokens:     *maxTokens,
		HubURL:        *hub,
		JetonHub:      jetonHub,
		Etats:         *etats,
	}
	var err error
	if cfg.MargeExpire, err = time.ParseDuration(*marge); err != nil {
		log.Fatalf("marge invalide : %v", err)
	}
	if cfg.Cadence, err = time.ParseDuration(*cadence); err != nil {
		log.Fatalf("cadence invalide : %v", err)
	}
	if cfg.DelaiHub, err = time.ParseDuration(*delaiHub); err != nil {
		log.Fatalf("delai-hub invalide : %v", err)
	}
	a, err := agent.Nouveau(cfg)
	if err != nil {
		log.Fatalf("démarrage impossible (fail closed) : %v", err)
	}
	defer a.Fermer()
	ctx, stop := signal.NotifyContext(context.Background(),
		os.Interrupt, syscall.SIGTERM)
	defer stop()
	log.Printf("coord-agent en service : modele=%s max_tokens=%d cadence=%s",
		*modele, *maxTokens, *cadence)
	if err := a.Run(ctx); err != nil {
		log.Fatalf("boucle : %v", err)
	}
}
