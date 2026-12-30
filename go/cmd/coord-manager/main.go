// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

//go:embed ui/*
var uiFiles embed.FS

func main() {
	addr := flag.String("addr", "127.0.0.1:8790", "adresse TCP loopback")
	inventory := flag.String("inventory", "", "fichier JSON d'inventaire local (facultatif)")
	apiCatalogue := flag.String("api-catalogue", "", "chemin du catalogue public COORD OpenAPI")
	flag.Parse()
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
	if chemin := os.Getenv("COORD_LINEAR_TRANSPORT_CONFIG"); chemin != "" {
		arreter, err := mls.demarrerTransportLinear(chemin)
		if err != nil {
			log.Fatal("transport Linear invalide : ", err)
		}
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


