// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"coordengine/internal/manager/mission"
)

// Version est la version embarquee du serveur (injectee au build via ldflags).
var Version = "dev"

// Options configure un demarrage du Manager embarque.
type Options struct {
	Addr            string // adresse TCP loopback, ex. 127.0.0.1:8790
	Token           string // jeton local ; vide = generer un jeton aleatoire
	Inventory       string // fichier JSON d'inventaire local (facultatif)
	APICatalogue    string // chemin du catalogue public COORD OpenAPI
	MissionAScript  string // chemin absolu du script Mission A verifie
	MissionAData    string // dossier absolu des resultats Mission A
	FirefoxRegistre string // chemin persistant du registre SQLite mission-firefox (requis)
	FirefoxPubkey   string // cle publique Ed25519 hex (optionnelle)
	LinearTransport string // chemin de config du transport Linear (optionnel)
	// OnReady, si renseigne, est appele une fois l'ecoute ouverte et le
	// serveur pret (avant le blocage), avec l'adresse effective et le jeton.
	OnReady func(addr, token string)
}

// InitialiserRegistreFirefox cree une fois le registre SQLite mission-firefox.
func InitialiserRegistreFirefox(chemin string) error {
	if !filepath.IsAbs(chemin) {
		return errors.New("chemin absolu du registre requis")
	}
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("creation exclusive du registre : %w", err)
	}
	if err := f.Close(); err != nil {
		return err
	}
	registre, err := mission.OuvrirRegistreMetier(chemin)
	if err != nil {
		return fmt.Errorf("initialisation du registre : %w", err)
	}
	if err := registre.Fermer(); err != nil {
		return err
	}
	return nil
}

// Run demarre le Manager embarque et bloque jusqu'a l'arret demande
// (SIGINT/SIGTERM, ou fermeture du serveur). Retourne l'adresse d'ecoute
// effective et le jeton de session. L'arret est gracieux : fermeture ordonnee
// du serveur HTTP puis liberation du port.
func Run(o Options) (addr string, token string, err error) {
	host, _, err := net.SplitHostPort(o.Addr)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		return "", "", errors.New("adresse d'ecoute loopback numerique requise")
	}
	if o.Token == "" {
		var b [32]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", "", errors.New("generation du jeton impossible")
		}
		token = hex.EncodeToString(b[:])
	} else {
		token = o.Token
	}
	ln, err := net.Listen("tcp", o.Addr)
	if err != nil {
		return "", "", fmt.Errorf("ecoute impossible : %w", err)
	}
	defer ln.Close()
	ui, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		return "", "", err
	}
	app := newApp(token, o.Inventory)
	app.apiCatalogue = o.APICatalogue
	app.missiona = nouveauMissionAJobs(o.MissionAScript, o.MissionAData)
	if app.missiona.recuperationErr != nil {
		return "", "", fmt.Errorf("restauration Mission A impossible : %w", app.missiona.recuperationErr)
	}
	mvs, err := nouveauMissionVscodeService()
	if err != nil {
		return "", "", fmt.Errorf("définition mission-vscode invalide : %w", err)
	}
	app.missionvscode = mvs
	mls, err := nouveauMissionLinearService()
	if err != nil {
		return "", "", fmt.Errorf("définition mission-linear invalide : %w", err)
	}
	app.missionlinear = mls
	// Registre métier mission-firefox : stockage persistant CONFIGURÉ
	// (jamais de répertoire temporaire). Sans chemin valide et inscriptible,
	// le Manager refuse de démarrer (fail closed).
	if o.FirefoxRegistre == "" {
		return "", "", errors.New("registre SQLite mission-firefox requis (fail closed)")
	}
	regMetier, err := mission.OuvrirRegistreMetierExistant(o.FirefoxRegistre)
	if err != nil {
		return "", "", fmt.Errorf("registre métier mission-firefox indisponible : %w", err)
	}
	mfs, err := nouveauMissionFirefoxService(regMetier, o.FirefoxPubkey, app.missiona)
	if err != nil {
		return "", "", fmt.Errorf("service mission-firefox invalide : %w", err)
	}
	app.missionfirefox = mfs
	var arreterTransport func()
	if o.LinearTransport != "" {
		arreterTransport, err = mls.demarrerTransportLinear(o.LinearTransport)
		if err != nil {
			return "", "", fmt.Errorf("transport Linear invalide : %w", err)
		}
		defer arreterTransport()
	}
	handler := app.handler(http.FileServer(http.FS(ui)))
	srv := &http.Server{
		Handler: handler, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
	if o.OnReady != nil {
		o.OnReady(ln.Addr().String(), token)
	}
	err = srv.Serve(ln)
	if err != nil && err != http.ErrServerClosed {
		return "", "", err
	}
	return ln.Addr().String(), token, nil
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
