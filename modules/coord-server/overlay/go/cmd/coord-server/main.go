// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// coord-server est le lanceur unique plug & play du pack COORD Server P0 :
// un binaire, aucun argument obligatoire, aucune variable d'environnement,
// aucun compte externe. Premier lancement : cree data/, le registre SQLite,
// config.toml et un jeton local persistant, puis sert le Manager embarque.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"

	"coordengine/internal/managerapp"
)

// version est injectee au build via ldflags (-X main.version=...).
var version = "dev"

const (
	defaultAddr      = "127.0.0.1:8790"
	defaultConfig    = "config.toml"
	defaultDataDir   = "data"
	defaultRegistre  = "coord.db"
	configPerm       = 0600
	dataDirPerm      = 0700
	tokenAfficheOnce = true
)

type config struct {
	Manager struct {
		Addr            string `toml:"addr"`
		Token           string `toml:"token"`
		AssertionPubkey string `toml:"assertion_pubkey"`
	} `toml:"manager"`
	Paths struct {
		Data     string `toml:"data"`
		Registre string `toml:"registre"`
	} `toml:"paths"`
}

func main() {
	configPath := flag.String("config", defaultConfig, "chemin du fichier de configuration TOML")
	port := flag.Int("port", 0, "port d'ecoute (remplace celui de la configuration)")
	versionFlag := flag.Bool("version", false, "affiche la version puis quitte")
	flag.Parse()
	if *versionFlag {
		fmt.Printf("coord-server %s\n", version)
		return
	}
	if err := run(*configPath, *port); err != nil {
		fmt.Fprintln(os.Stderr, "coord-server :", err)
		os.Exit(1)
	}
}

func run(configPath string, port int) error {
	managerapp.Version = version
	absConfig, err := filepath.Abs(configPath)
	if err != nil {
		return err
	}
	base := filepath.Dir(absConfig)

	var cfg config
	cree := false
	if _, err := os.Stat(absConfig); errors.Is(err, os.ErrNotExist) {
		cree = true
		cfg.Manager.Addr = defaultAddr
		cfg.Paths.Data = defaultDataDir
		cfg.Paths.Registre = filepath.Join(defaultDataDir, defaultRegistre)
	} else if err != nil {
		return err
	} else if _, err := toml.DecodeFile(absConfig, &cfg); err != nil {
		return fmt.Errorf("configuration invalide : %w", err)
	}

	if cfg.Manager.Addr == "" {
		cfg.Manager.Addr = defaultAddr
	}
	if cfg.Paths.Data == "" {
		cfg.Paths.Data = defaultDataDir
	}
	if cfg.Paths.Registre == "" {
		cfg.Paths.Registre = filepath.Join(cfg.Paths.Data, defaultRegistre)
	}
	dataDir := cfg.Paths.Data
	if !filepath.IsAbs(dataDir) {
		dataDir = filepath.Join(base, dataDir)
	}
	registre := cfg.Paths.Registre
	if !filepath.IsAbs(registre) {
		registre = filepath.Join(base, registre)
	}
	if port != 0 {
		host, _, err := net.SplitHostPort(cfg.Manager.Addr)
		if err != nil {
			host = cfg.Manager.Addr
		}
		cfg.Manager.Addr = net.JoinHostPort(host, fmt.Sprintf("%d", port))
	}

	if err := os.MkdirAll(dataDir, dataDirPerm); err != nil {
		return fmt.Errorf("creation de data/ : %w", err)
	}

	nouveauToken := false
	if cfg.Manager.Token == "" {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			return errors.New("generation du jeton impossible")
		}
		cfg.Manager.Token = hex.EncodeToString(b[:])
		nouveauToken = true
	}
	nouvelleCle := false
	if cfg.Manager.AssertionPubkey == "" {
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return errors.New("generation de la paire locale impossible")
		}
		clePath := filepath.Join(dataDir, "cle-assertion.key")
		if err := os.WriteFile(clePath, priv, configPerm); err != nil {
			return fmt.Errorf("ecriture de la cle locale : %w", err)
		}
		cfg.Manager.AssertionPubkey = hex.EncodeToString(pub)
		nouvelleCle = true
	}

	if _, err := os.Stat(registre); errors.Is(err, os.ErrNotExist) {
		if err := managerapp.InitialiserRegistreFirefox(registre); err != nil {
			return fmt.Errorf("initialisation du registre : %w", err)
		}
	} else if err != nil {
		return err
	}

	if cree || nouveauToken || nouvelleCle {
		if err := ecrireConfig(absConfig, &cfg); err != nil {
			return err
		}
	}

	addr, _, err := managerapp.Run(managerapp.Options{
		Addr:            cfg.Manager.Addr,
		Token:           cfg.Manager.Token,
		FirefoxRegistre: registre,
		FirefoxPubkey:   cfg.Manager.AssertionPubkey,
		OnReady: func(adresse, token string) {
			fmt.Println("COORD Server prêt")
			fmt.Printf("  Statut  : http://%s/\n", adresse)
			fmt.Printf("  Santé   : http://%s/health\n", adresse)
			if tokenAfficheOnce && nouveauToken {
				fmt.Printf("  Token   : %s (aussi stocké dans %s)\n", token, configPath)
			} else {
				fmt.Printf("  Token   : stocké dans %s\n", configPath)
			}
			fmt.Println("  Arrêt   : Ctrl+C")
		},
	})
	if err != nil {
		return err
	}
	fmt.Println("COORD Server arrêté proprement")
	_ = addr
	return nil
}

func ecrireConfig(path string, cfg *config) error {
	var sb strings.Builder
	sb.WriteString("# Configuration generee automatiquement par coord-server. Aucun secret externe.\n")
	sb.WriteString("[manager]\n")
	fmt.Fprintf(&sb, "addr = %q\n", cfg.Manager.Addr)
	fmt.Fprintf(&sb, "token = %q\n", cfg.Manager.Token)
	fmt.Fprintf(&sb, "assertion_pubkey = %q\n", cfg.Manager.AssertionPubkey)
	sb.WriteString("\n[paths]\n")
	fmt.Fprintf(&sb, "data = %q\n", cfg.Paths.Data)
	fmt.Fprintf(&sb, "registre = %q\n", cfg.Paths.Registre)
	return os.WriteFile(path, []byte(sb.String()), configPerm)
}
