// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"coordengine/internal/manager/mission"
)

//go:embed ui/*
var uiFiles embed.FS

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
		if err != nil { log.Fatal("lecture configuration : ", err) }
		var cfg struct { Manager struct { Addr string `json:"addr"` } `json:"manager"` }
		if err := json.Unmarshal(data, &cfg); err != nil { log.Fatal("configuration invalide : ", err) }
		addrExplicit := false
		flag.Visit(func(f *flag.Flag) { if f.Name == "addr" { addrExplicit = true } })
		if !addrExplicit && cfg.Manager.Addr != "" { *addr = cfg.Manager.Addr }
	}
    if *initialiserFirefox {
        chemin := os.Getenv("COORD_MISSION_FIREFOX_REGISTRE")
        if !filepath.IsAbs(chemin) { log.Fatal("chemin absolu du registre requis") }
        f, err := os.OpenFile(chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
        if err != nil { log.Fatal("création exclusive du registre : ", err) }
        if err := f.Close(); err != nil { log.Fatal(err) }
        registre, err := mission.OuvrirRegistreMetier(chemin)
        if err != nil { log.Fatal("initialisation du registre : ", err) }
        if err := registre.Fermer(); err != nil { log.Fatal(err) }
        return
    }
	host, _, err := net.SplitHostPort(*addr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("adresse d'ecoute loopback numerique requise")
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		log.Fatal("generation du jeton impossible")
	}
	token := hex.EncodeToString(b[:])
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal("ecoute impossible : ", err)
	}
	defer ln.Close()
	ui, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		log.Fatal(err)
	}
	app := newApp(token, *inventory)
	app.apiCatalogue = *apiCatalogue
	app.missiona = nouveauMissionAJobs(*missionaScript, *missionaData)
    if app.missiona.recuperationErr != nil { log.Fatal("restauration Mission A impossible : ", app.missiona.recuperationErr) }
	mvs, err := nouveauMissionVscodeService()
	if err != nil {
		log.Fatal("définition mission-vscode invalide : ", err)
	}
	app.missionvscode = mvs
	mls, err := nouveauMissionLinearService()
	if err != nil {
		log.Fatal("définition mission-linear invalide : ", err)
	}
	app.missionlinear = mls
	// Registre métier mission-firefox : stockage persistant CONFIGURÉ
	// (jamais de répertoire temporaire). Sans chemin valide et inscriptible,
	// le Manager refuse de démarrer (fail closed : aucun lancement possible
	// sans registre durable attendu).
	cheminRegistre := os.Getenv("COORD_MISSION_FIREFOX_REGISTRE")
	if cheminRegistre == "" {
		log.Fatal("COORD_MISSION_FIREFOX_REGISTRE requis : chemin persistant du registre SQLite mission-firefox (fail closed)")
	}
    // Un registre manquant est une perte potentielle de réservations.
    // La création initiale exige la commande explicite dédiée.
    regMetier, err := mission.OuvrirRegistreMetierExistant(cheminRegistre)
	if err != nil {
		log.Fatal("registre métier mission-firefox indisponible : ", err)
	}
	mfs, err := nouveauMissionFirefoxService(regMetier, os.Getenv("COORD_FIREFOX_ASSERTION_PUBKEY"), app.missiona)
	if err != nil {
		log.Fatal("service mission-firefox invalide (définition ou clé publique) : ", err)
	}
	app.missionfirefox = mfs
	if chemin := os.Getenv("COORD_LINEAR_TRANSPORT_CONFIG"); chemin != "" {
		arreter, err := mls.demarrerTransportLinear(chemin)
		if err != nil { log.Fatal("transport Linear invalide : ", err) }
		defer arreter()
	}
	handler := app.handler(http.FileServer(http.FS(ui)))
	srv := &http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	fmt.Printf("COORD Manager : http://%s/\nJeton local de session : %s\n", ln.Addr(), token)
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

// Le jeton est compare sous une longueur fixe et ne figure jamais dans une URL.
func validToken(got, expected string) bool {
	return len(got) == len(expected) && subtle.ConstantTimeCompare([]byte(got), []byte(expected)) == 1
}

func loopbackHost(host string) bool {
	h, _, err := net.SplitHostPort(host)
	if err != nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || (net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback())
}


