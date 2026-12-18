// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// coord-connectd : démon MCP de Coord-Connect v0.6 (T5, portage de la
// PR #82 sur la pile CNET/TCC/LANG).
//
//	coord-connectd run -config <mcp>.json   démon façade sur loopback TCP
//
// Le démon ouvre UNE session sortante journalisée (T3) vers le connecteur
// de dépôt et sert UNE adresse Lang (isolation des identités, mode
// service du CR T1). L'API locale de compatibilité v0.2 (/etat /paquets
// /deposer /repondre /signal) est exposée sur loopback TCP UNIQUEMENT
// (ValiderAdresseAPI, fail-closed), protégée par un jeton façade 0600
// distinct du jeton machine. Le branchement entrant (ServiceAppel) est
// réalisé par le connecteur qui sert l'adresse du démon, côté
// coordinatrice ; les restrictions de la migration sont documentées dans
// MIGRATION-coord-connectd.md.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/dbouzon/coord-public/coord-connect/v0.6/coordconnect"
)

// configDeclarative : un démon MCP raccordé (interface de pilotage COORD
// Manager, autant de coord-connectd que de serveurs MCP).
type configDeclarative struct {
	Host        string `json:"host"`         // adresse de la coordinatrice
	Machine     string `json:"machine"`      // identité machine locale
	JetonChemin string `json:"jeton_chemin"` // jeton machine 0600
	Connecteur  string `json:"connecteur"`   // connecteur de dépôt (carte Net)
	Depart      string `json:"depart"`       // adresse Lang servie (ex. "mcp@atelier")
	Journal     string `json:"journal"`      // journal d'appels du démon
	API         string `json:"api"`          // adresse loopback de l'API façade (ex. "127.0.0.1:8087")
	JetonFacade string `json:"jeton_facade"` // jeton façade 0600, distinct du jeton machine
	DelaiMs     int    `json:"delai_ms"`     // délai max de traitement d'un appel par l'agent
}

func main() {
	if len(os.Args) < 2 || os.Args[1] != "run" {
		fmt.Fprintln(os.Stderr, "usage : coord-connectd run -config <mcp>.json")
		os.Exit(2)
	}
	if err := cmdRun(os.Args[2:]); err != nil {
		fmt.Fprintln(os.Stderr, "coord-connectd:", err)
		os.Exit(1)
	}
}

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	chemin := fs.String("config", "", "chemin de la configuration déclarative JSON")
	_ = fs.Parse(args)
	if *chemin == "" {
		return fmt.Errorf("-config requis")
	}
	cfg, err := chargerConfig(*chemin)
	if err != nil {
		return err
	}
	// Loopback UNIQUEMENT (retour de réception) : jamais d'écoute publique.
	if err := coordconnect.ValiderAdresseAPI(cfg.API); err != nil {
		return err
	}
	cc := coordconnect.Config{Host: cfg.Host, Machine: cfg.Machine, JetonChemin: cfg.JetonChemin}

	cartes, err := coordconnect.DemanderCarte(cc)
	if err != nil {
		return fmt.Errorf("carte Net : %w", err)
	}
	var carte coordconnect.Carte
	for _, c := range cartes {
		if c.Nom == cfg.Connecteur {
			carte = c
			break
		}
	}
	if carte.Nom == "" {
		return fmt.Errorf("connecteur %q introuvable dans la carte Net", cfg.Connecteur)
	}

	jeton, err := chargerJetonFacade(cfg.JetonFacade)
	if err != nil {
		return err
	}

	s, err := coordconnect.OuvrirSession(cc, carte, cfg.Depart, cfg.Journal)
	if err != nil {
		return fmt.Errorf("session : %w", err)
	}
	f := coordconnect.NouvelleFaçadeMCP(s, cfg.Depart, jeton, time.Duration(cfg.DelaiMs)*time.Millisecond)

	ln, err := net.Listen("tcp", cfg.API)
	if err != nil {
		s.Fermer()
		return fmt.Errorf("écoute façade : %w", err)
	}
	srv := &http.Server{Handler: f.Mux()}
	errs := make(chan error, 1)
	go func() { errs <- srv.Serve(ln) }()

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	select {
	case err := <-errs:
		f.Arreter()
		s.Fermer()
		return fmt.Errorf("façade : %w", err)
	case <-sig:
		// Arrêt propre : appels en attente rendus AUTRE au demandeur,
		// écoute fermée, journal fermé, verrou libéré.
		f.Arreter()
		_ = srv.Close()
		s.Fermer()
		return nil
	}
}

// chargerConfig : configuration déclarative complète exigée (fail-closed).
func chargerConfig(chemin string) (configDeclarative, error) {
	var cfg configDeclarative
	b, err := os.ReadFile(chemin)
	if err != nil {
		return cfg, fmt.Errorf("configuration illisible : %w", err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&cfg); err != nil {
		return cfg, fmt.Errorf("configuration invalide : %w", err)
	}
	switch {
	case cfg.Host == "", cfg.Machine == "", cfg.JetonChemin == "",
		cfg.Connecteur == "", cfg.Depart == "", cfg.Journal == "",
		cfg.API == "", cfg.JetonFacade == "", cfg.DelaiMs <= 0:
		return cfg, fmt.Errorf("configuration incomplète (host, machine, jeton_chemin, connecteur, depart, journal, api, jeton_facade, delai_ms requis)")
	}
	return cfg, nil
}

// chargerJetonFacade : jeton façade local 0600 exact (défense en
// profondeur, distinct du jeton machine, jamais journalisé). Un fichier
// vide ou ne contenant que des espaces est REFUSÉ (retour de réception :
// un jeton vide ne doit jamais ouvrir l'accès).
func chargerJetonFacade(chemin string) (string, error) {
	st, err := os.Stat(chemin)
	if err != nil {
		return "", fmt.Errorf("jeton façade : %w", err)
	}
	if st.Mode().Perm() != 0o600 {
		return "", fmt.Errorf("jeton façade : permissions %o, 0600 exigé", st.Mode().Perm())
	}
	b, err := os.ReadFile(chemin)
	if err != nil {
		return "", fmt.Errorf("jeton façade : %w", err)
	}
	if len(b) == 0 || len(b) > 4096 {
		return "", fmt.Errorf("jeton façade : taille invalide")
	}
	jeton := strings.TrimSpace(string(b))
	if jeton == "" {
		return "", fmt.Errorf("jeton façade : vide (espaces seuls refusés)")
	}
	return jeton, nil
}
