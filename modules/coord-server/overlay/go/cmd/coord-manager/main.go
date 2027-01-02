// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"

	"coordengine/internal/managerapp"
)

func main() {
	config := flag.String("config", "", "fichier JSON de configuration du pack")
	addr := flag.String("addr", "127.0.0.1:8790", "adresse TCP loopback")
	inventory := flag.String("inventory", "", "fichier JSON d'inventaire local (facultatif)")
	apiCatalogue := flag.String("api-catalogue", "", "chemin du catalogue public COORD OpenAPI")
	missionaScript := flag.String("missiona-script", "", "chemin absolu du script Mission A vérifié")
	missionaData := flag.String("missiona-data", "", "dossier absolu des résultats Mission A")
	initialiserFirefox := flag.Bool("initialiser-registre-firefox", false, "créer une fois le registre SQLite puis quitter")
	flag.Parse()
	if *config != "" {
		data, err := os.ReadFile(*config)
		if err != nil {
			log.Fatal("lecture configuration : ", err)
		}
		var cfg struct {
			Manager struct {
				Addr string `json:"addr"`
			} `json:"manager"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			log.Fatal("configuration invalide : ", err)
		}
		addrExplicit := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "addr" {
				addrExplicit = true
			}
		})
		if !addrExplicit && cfg.Manager.Addr != "" {
			*addr = cfg.Manager.Addr
		}
	}
	if *initialiserFirefox {
		chemin := os.Getenv("COORD_MISSION_FIREFOX_REGISTRE")
		if err := managerapp.InitialiserRegistreFirefox(chemin); err != nil {
			log.Fatal(err)
		}
		return
	}
	_, _, err := managerapp.Run(managerapp.Options{
		Addr:            *addr,
		Inventory:       *inventory,
		APICatalogue:    *apiCatalogue,
		MissionAScript:  *missionaScript,
		MissionAData:    *missionaData,
		FirefoxRegistre: os.Getenv("COORD_MISSION_FIREFOX_REGISTRE"),
		FirefoxPubkey:   os.Getenv("COORD_FIREFOX_ASSERTION_PUBKEY"),
		LinearTransport: os.Getenv("COORD_LINEAR_TRANSPORT_CONFIG"),
		OnReady: func(addr, token string) {
			fmt.Printf("COORD Manager : http://%s/\nJeton local de session : %s\n", addr, token)
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
