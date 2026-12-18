// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// coord-connect : CLI du mode déporté de Coord-Connect v0.6 (T4).
//
//	coord-connect run        -config <app>.json   démon sur socket Unix
//	coord-connect provision  -app <nom> [...]     provisionnement d'une app
//
// "provision" écrit une configuration déclarative JSON, un jeton client
// 0600 et un dossier de journal, et imprime les commandes systemd du
// gabarit coord-connect@<app> : c'est l'interface de pilotage attendue
// par COORD Manager (autant de démons que d'applications raccordées).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	coordcommun "github.com/dbouzon/coord-public/coord-commun-v0.3/coordcommun"
	"github.com/dbouzon/coord-public/coord-connect-v0.6/coordconnect"
)

// configDeclarative : une application raccordée en mode déporté.
type configDeclarative struct {
	Host        string `json:"host"`         // adresse de la coordinatrice
	Machine     string `json:"machine"`      // identité machine locale
	JetonChemin string `json:"jeton_chemin"` // jeton machine 0600
	Connecteur  string `json:"connecteur"`   // nom du connecteur cible (carte Net)
	Depart      string `json:"depart"`       // identité Lang servie (ex. "app@coord")
	Journal     string `json:"journal"`      // journal d'appels du démon
	Socket      string `json:"socket"`       // chemin de la socket Unix
	JetonClient string `json:"jeton_client"` // jeton applicatif 0600
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = cmdRun(os.Args[2:])
	case "provision":
		err = cmdProvision(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "coord-connect:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage : coord-connect run -config <app>.json | coord-connect provision -app <nom> [options]")
}

// cmdRun : démarre le démon déporté décrit par la configuration déclarative,
// sert jusqu'à SIGTERM/SIGINT, puis arrêt propre (nettoyage du chemin
// détenu, journal fermé, verrou libéré, connexion fermée).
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
	srv, err := coordconnect.OuvrirServeurDeporte(cc, carte, cfg.Depart, cfg.Journal, coordconnect.ConfigDeporte{
		CheminSocket: cfg.Socket, CheminJetonClient: cfg.JetonClient,
	})
	if err != nil {
		return err
	}
	errs := make(chan error, 1)
	go func() { errs <- srv.Servir() }()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, os.Interrupt)
	select {
	case err := <-errs:
		srv.Arreter()
		return fmt.Errorf("service : %w", err)
	case <-sig:
		srv.Arreter()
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
	if err := json.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("configuration invalide : %w", err)
	}
	manquants := []string{}
	for _, c := range []struct {
		valeur string
		nom    string
	}{
		{cfg.Host, "host"}, {cfg.Machine, "machine"}, {cfg.JetonChemin, "jeton_chemin"},
		{cfg.Connecteur, "connecteur"}, {cfg.Depart, "depart"}, {cfg.Journal, "journal"},
		{cfg.Socket, "socket"}, {cfg.JetonClient, "jeton_client"},
	} {
		if c.valeur == "" {
			manquants = append(manquants, c.nom)
		}
	}
	if len(manquants) > 0 {
		return cfg, fmt.Errorf("champs manquants : %s", manquants)
	}
	return cfg, nil
}

// cmdProvision : provisionne une application (pilotable par COORD Manager).
// Adoption M-COORD-COMMUN-01 : nom, jeton et layout délégués au socle
// coordcommun (NomInstanceValide, GenererJeton, ProvisionnerPlan).
// Fail-closed : aucun fichier existant n'est écrasé. Produit :
//   - <config-dir>/<app>.json        configuration déclarative (0600)
//   - <config-dir>/<app>.jeton       jeton client (0600, généré)
//   - <data-dir>/<app>/journal.jsonl  journal d'appels (dossier 0700)
//
// et imprime les commandes systemd du gabarit coord-connect@<app>.
func cmdProvision(args []string) error {
	fs := flag.NewFlagSet("provision", flag.ExitOnError)
	app := fs.String("app", "", "nom de l'application (instance systemd coord-connect@<app>)")
	host := fs.String("host", "127.0.0.1", "adresse de la coordinatrice")
	machine := fs.String("machine", "", "identité machine locale")
	jeton := fs.String("jeton", "", "chemin du jeton machine 0600")
	connecteur := fs.String("connecteur", "", "nom du connecteur cible (carte Net)")
	depart := fs.String("depart", "", "identité Lang servie (ex. app@coord)")
	socket := fs.String("socket", "", "chemin de la socket Unix (défaut /run/coord-connect/<app>.sock)")
	configDir := fs.String("config-dir", "/etc/coord-connect", "dossier des configurations")
	dataDir := fs.String("data-dir", "/var/lib/coord-connect", "dossier des journaux")
	_ = fs.Parse(args)
	if *app == "" || *machine == "" || *jeton == "" || *connecteur == "" || *depart == "" {
		return fmt.Errorf("les options -app, -machine, -jeton, -connecteur et -depart sont requises")
	}
	if !coordcommun.NomInstanceValide(*app) {
		return fmt.Errorf("nom d'application invalide : %q", *app)
	}
	if *socket == "" {
		*socket = filepath.Join("/run/coord-connect", *app+".sock")
	}

	cheminCfg := filepath.Join(*configDir, *app+".json")
	cheminJeton := filepath.Join(*configDir, *app+".jeton")
	cheminJournal := filepath.Join(*dataDir, *app, "journal.jsonl")

	// Adoption coord-commun (M-COORD-COMMUN-01) : le provisionnement
	// délègue au plan déclaratif du socle — répertoires 0700, fichiers
	// privés 0600 (chmod forcé), AUCUN écrasement (le plan entier est
	// refusé si un fichier cible existe, lien symbolique compris).
	jetonClient, err := coordcommun.GenererJeton(32)
	if err != nil {
		return fmt.Errorf("génération du jeton : %w", err)
	}

	cfg := configDeclarative{
		Host: *host, Machine: *machine, JetonChemin: *jeton, Connecteur: *connecteur,
		Depart: *depart, Journal: cheminJournal, Socket: *socket, JetonClient: cheminJeton,
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	plan := coordcommun.PlanProvision{
		Repertoires: []string{*configDir, filepath.Dir(cheminJournal)},
		FichiersPrives: map[string][]byte{
			cheminJeton: []byte(jetonClient),
			cheminCfg:   append(b, '\n'),
		},
	}
	if err := coordcommun.ProvisionnerPlan(plan); err != nil {
		return fmt.Errorf("provisionnement de %s refusé (aucun écrasement) : %w", *app, err)
	}

	fmt.Printf("Provisionné %s\n", *app)
	fmt.Printf("  configuration : %s (0600)\n", cheminCfg)
	fmt.Printf("  jeton client   : %s (0600)\n", cheminJeton)
	fmt.Printf("  journal        : %s\n", cheminJournal)
	fmt.Printf("  socket         : %s\n", *socket)
	fmt.Printf("Mise en service (gabarits systemd/coord-connect@.service et .socket) :\n")
	fmt.Printf("  sudo cp systemd/coord-connect@.service systemd/coord-connect@.socket /etc/systemd/system/\n")
	fmt.Printf("  sudo systemctl daemon-reload\n")
	fmt.Printf("  sudo systemctl enable --now coord-connect@%s.socket\n", *app)
	fmt.Printf("L'application raccordée lit le jeton client et parle à %s (auth, appel, info, etat, reprendre, en_attente).\n", *socket)
	return nil
}
