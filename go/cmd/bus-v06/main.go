// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Commande bus-v06 : tour de controle COORD Lang v0.6. Service HTTP en
// loopback uniquement (spec §5), /metrics sur un listener loopback separe,
// boucle de reproposition des paquets non acquittes (defaut 30 s).
package main

import (
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"coordengine/internal/coordlang"
)

// configFile : processes + jetons, administre par le pilote (§2).
type configFile struct {
	DB           string            `json:"db"`
	Addr         string            `json:"addr"`
	MetricsAddr  string            `json:"metrics_addr"`
	RequeueSec   int               `json:"requeue_sec"`
	SilenceSeuil int               `json:"silence_seuil"`
	Production   bool              `json:"production"`
	Annuaire     configAnnuaire    `json:"annuaire"`
	Versions     map[string]string `json:"versions"`
	Processes    []struct {
		Nom      string   `json:"nom"`
		Adresses []string `json:"adresses"`
	} `json:"processes"`
	Jetons []struct {
		Secret  string   `json:"secret"`
		Departs []string `json:"departs"`
		Exp     string   `json:"exp"`
	} `json:"jetons"`
}

func main() {
	cfgPath := flag.String("config", "bus-v06.json", "chemin du fichier de configuration JSON")
	addr := flag.String("addr", "127.0.0.1:8790", "adresse d'ecoute API (loopback)")
	metrics := flag.String("metrics", "127.0.0.1:9790", "adresse d'ecoute /metrics (loopback)")
	db := flag.String("db", "", "chemin SQLite du registre (surcharge la config)")
	requeue := flag.Int("requeue", 30, "periode de reproposition en secondes")
	flag.Parse()

	raw, err := os.ReadFile(*cfgPath)
	if err != nil {
		log.Fatalf("lecture config %s : %v", *cfgPath, err)
	}
	var cfg configFile
	if err := json.Unmarshal(raw, &cfg); err != nil {
		log.Fatalf("config invalide : %v", err)
	}
	// le flag explicite (non defaut) prime sur la config
	if *addr == "127.0.0.1:8790" && cfg.Addr != "" {
		*addr = cfg.Addr
	}
	if *db != "" {
		cfg.DB = *db
	}
	if cfg.DB == "" {
		log.Fatal("chemin db obligatoire (config ou -db)")
	}

	bus, err := coordlang.NouveauBus(coordlang.Config{
		DB:           cfg.DB,
		SilenceSeuil: cfg.SilenceSeuil,
		Production:   cfg.Production,
		Versions:     cfg.Versions,
	})
	if err != nil {
		log.Fatalf("ouverture bus : %v", err)
	}
	defer bus.Fermer()

	for _, pr := range cfg.Processes {
		bus.InscrireProcess(pr.Nom, pr.Adresses)
	}

	// Annuaire live v0.7 (M-COORD-HUB-T3-01, #87) : montage fail-closed.
	// Persistance SQLite exigee des que la v0.7 sort du draft ou en
	// production ; sans chemin, seul le mode draft en memoire est admis.
	if err := validerVersions07(cfg.Production, cfg.Versions); err != nil {
		log.Fatalf("versions : %v", err)
	}
	dir, fermerAnnuaire, err := monterAnnuaire(cfg.Production, cfg.Versions, cfg.Annuaire)
	if err != nil {
		log.Fatalf("annuaire : %v", err)
	}
	defer fermerAnnuaire()
	for _, pr := range cfg.Processes {
		for _, a := range pr.Adresses {
			if err := dir.Inscrire("application", a, pr.Nom); err != nil {
				log.Fatalf("annuaire : %v", err)
			}
		}
	}
	bus.AttacherAnnuaire(dir)
	for _, j := range cfg.Jetons {
		var exp time.Time
		if j.Exp != "" {
			e, err := time.Parse(time.RFC3339, j.Exp)
			if err != nil {
				log.Fatalf("expiration jeton invalide : %v", err)
			}
			exp = e
		}
		bus.EmettreJeton(j.Secret, j.Departs, exp)
	}

	srv := coordlang.NouveauServeur(bus)

	// API : loopback obligatoire, refuse toute adresse non loopback (§5).
	apiLn, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatalf("ecoute API %s : %v", *addr, err)
	}
	if !estLoopback(*addr) {
		log.Fatalf("refus : %s n est pas loopback (spec §5)", *addr)
	}

	// /metrics : listener loopback separe (§10).
	if *metrics == "127.0.0.1:9790" && cfg.MetricsAddr != "" {
		*metrics = cfg.MetricsAddr
	}
	mLn, err := net.Listen("tcp", *metrics)
	if err != nil {
		log.Fatalf("ecoute metrics %s : %v", *metrics, err)
	}
	if !estLoopback(*metrics) {
		log.Fatalf("refus : %s n est pas loopback (spec §10)", *metrics)
	}

	// Boucle de reproposition (§5).
	if *requeue == 30 && cfg.RequeueSec > 0 {
		*requeue = cfg.RequeueSec
	}
	d := time.Duration(*requeue) * time.Second
	go func() {
		t := time.NewTicker(d)
		defer t.Stop()
		for range t.C {
			bus.Reproposer()
		}
	}()

	go func() {
		log.Printf("metrics sur %s", *metrics)
		if err := http.Serve(mLn, srv.MetricsHandler()); err != nil {
			log.Fatalf("serveur metrics : %v", err)
		}
	}()

	log.Printf("bus v0.6 API sur %s (registre %s)", *addr, cfg.DB)
	if err := http.Serve(apiLn, srv); err != nil {
		log.Fatalf("serveur API : %v", err)
	}
}

// estLoopback : l'API et les metrics n'ecoutent que le loopback (§5, §10).
func estLoopback(addr string) bool {
	h, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
