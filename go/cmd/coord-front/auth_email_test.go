// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-AUTH-EMAIL-01 : lien magique de connexion par email.
// Aucun SMTP réel : envoyerLienEmail est substitué par un capteur
// (loopback uniquement). Le test d'envoiSMTP vit dans le harnais
// serveur SMTP factice avec STARTTLS (auth_email_smtp_test.go).
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"coordengine/internal/clients"
)

// capteurCourriels : substitut du worker SMTP (enregistre sans envoyer).
type capteurCourriels struct {
	mu        sync.Mutex
	courriels []courrielLien
}

func (c *capteurCourriels) ajouter(cc courrielLien) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.courriels = append(c.courriels, cc)
}

func (c *capteurCourriels) liste() []courrielLien {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]courrielLien{}, c.courriels...)
}

// attendreCourriels attend le worker SMTP asynchrone avant de lire le capteur.
func attendreCourriels(t *testing.T, cap *capteurCourriels, nombre int) []courrielLien {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		recus := cap.liste()
		if len(recus) >= nombre {
			return recus
		}
		if time.Now().After(deadline) {
			t.Fatalf("courriels attendus : %d, reçus : %d", nombre, len(recus))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// reinitGardeRythmeEmail : les fenêtres sont globales au processus ;
// les tests les remettent à zéro pour être indépendants.
func reinitGardeRythmeEmail() {
	gardeRythmeEmail.Lock()
	gardeRythmeEmail.fenetre = map[string][]time.Time{}
	gardeRythmeEmail.Unlock()
}

// configEmailTest : base clients ACTIVE (table liens_email, fail-closed
// sinon), section email armée ; la clé SMTP passe par l'environnement
// comme en production (jamais dans la config).
func configEmailTest() config {
	cfg := configTest(compteConf{Nom: "demo", Demo: true})
	cfg.Clients = clientsConf{Activer: true, TarifEntree: 30, TarifSortie: 60}
	cfg.Email = emailConf{
		Activer:         true,
		SMTPHote:        "smtp.infomaniak.com",
		SMTPPort:        587,
		SMTPUtilisateur: "expediteur@anhydra.fr",
		Expediteur:      "COORD <expediteur@anhydra.fr>",
		URLBase:         "https://coord.anhydra.fr",
		DureeJetonMin:   15,
		PlafondHoraire:  100,
	}
	return cfg
}

// gatewayEmailTest : gateway armé + capteur SMTP branché AVANT le
// démarrage du worker (newGateway lance demarrerEmail).
func gatewayEmailTest(t *testing.T, cfg config) (*gateway, *httptest.Server, *capteurCourriels) {
	t.Helper()
	reinitGardeRythmeEmail()
	t.Setenv("COORD_SMTP_CLE", "cle-smtp-de-test")
	cap := &capteurCourriels{}
	brancherEnvoiEmail(func(c emailConf, cc courrielLien) error {
		cap.ajouter(cc)
		return nil
	})
	g, srv := gatewayTest(t, cfg)
	return g, srv, cap
}

// preinscrire : inscription d'une adresse par le pilote (spec §6) :
// une personne `email:<adresse>` dans la banque (write-through base).
func preinscrire(t *testing.T, g *gateway, adresse, compte string) {
	t.Helper()
	u := &utilisateur{
		Sub: prefixeSubEmail + adresse, Email: adresse, Nom: adresse,
		Compte: compte, Cree: time.Now().UTC(),
	}
	if err := g.users.maj(func(m map[string]*utilisateur) error {
		m[u.Sub] = u
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func demanderEmail(t *testing.T, srv *httptest.Server, adresse string) (int, map[string]any, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", srv.URL+"/api/auth/email/demander",
		strings.NewReader(`{"email":"`+adresse+`"}`))
	req.Header.Set("Content-Type", "application/json")
	rep, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	brut, _ := io.ReadAll(rep.Body)
	var corps map[string]any
	_ = json.Unmarshal(brut, &corps)
	return rep.StatusCode, corps, string(brut)
}

func etatEmail(t *testing.T, srv *httptest.Server) map[string]any {
	t.Helper()
	rep, err := srv.Client().Get(srv.URL + "/api/auth/email/etat")
	if err != nil {
		t.Fatal(err)
	}
	defer rep.Body.Close()
	var corps map[string]any
	if err := json.NewDecoder(rep.Body).Decode(&corps); err != nil {
		t.Fatal(err)
	}
	return corps
}

// TestEmailFailClosedSansCle : sans COORD_SMTP_CLE : etat activer:false,
// demander répond 200 IDENTIQUE (aucune information d'armement), aucun
// envoi même pour une adresse inscrite.
func TestEmailFailClosedSansCle(t *testing.T) {
	cfg := configEmailTest()
	g, srv, cap := gatewayEmailTest(t, cfg)
	os.Unsetenv("COORD_SMTP_CLE")
	defer os.Setenv("COORD_SMTP_CLE", "cle-smtp-de-test")
	preinscrire(t, g, "inscrit@example.fr", "demo")

	if etatEmail(t, srv)["activer"] != false {
		t.Fatal("etat armé à tort sans COORD_SMTP_CLE")
	}
	code, corps, _ := demanderEmail(t, srv, "inscrit@example.fr")
	if code != http.StatusOK || corps["demande"] != "recue" {
		t.Fatalf("réponse désarmée divergente : %d %v", code, corps)
	}
	if n := len(cap.liste()); n != 0 {
		t.Fatalf("envoi effectué alors que la section est désarmée : %d", n)
	}
}

// TestEmailFailClosedSansBase : base clients désactivée → fail-closed.
func TestEmailFailClosedSansBase(t *testing.T) {
	cfg := configEmailTest()
	cfg.Clients = clientsConf{Activer: false, TarifEntree: 30, TarifSortie: 60}
	g, srv, cap := gatewayEmailTest(t, cfg)
	if g.emailActif() {
		t.Fatal("emailActif vrai sans base clients")
	}
	code, corps, _ := demanderEmail(t, srv, "quiconque@example.fr")
	if code != http.StatusOK || corps["demande"] != "recue" {
		t.Fatalf("réponse divergente : %d %v", code, corps)
	}
	if len(cap.liste()) != 0 {
		t.Fatal("envoi effectué sans base clients")
	}
}

// TestEmailConfigIncompleteFailClosed : expéditeur absent → désarmé.
func TestEmailConfigIncompleteFailClosed(t *testing.T) {
	cfg := configEmailTest()
	cfg.Email.Expediteur = ""
	g, srv, cap := gatewayEmailTest(t, cfg)
	preinscrire(t, g, "inscrit@example.fr", "demo")
	if g.emailActif() {
		t.Fatal("emailActif vrai avec expéditeur absent")
	}
	code, corps, _ := demanderEmail(t, srv, "inscrit@example.fr")
	if code != http.StatusOK || corps["demande"] != "recue" {
		t.Fatalf("réponse divergente : %d %v", code, corps)
	}
	if len(cap.liste()) != 0 {
		t.Fatal("envoi effectué avec config incomplète")
	}
}

// TestEmailEtatArme : section entièrement armée → activer:true.
func TestEmailEtatArme(t *testing.T) {
	g, srv, _ := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")
	if etatEmail(t, srv)["activer"] != true {
		t.Fatal("etat désarmé à tort (config complète + clé)")
	}
}

// TestEmailDemande200Constante : adresse inscrite, inconnue, invalide :
// même statut, même corps — aucune énumération possible.
func TestEmailDemande200Constante(t *testing.T) {
	g, srv, cap := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")

	_, corps1, brut1 := demanderEmail(t, srv, "inscrit@example.fr")
	_, corps2, brut2 := demanderEmail(t, srv, "inconnu@example.fr")
	_, corps3, brut3 := demanderEmail(t, srv, "invalide@@example")
	if brut1 != brut2 || brut1 != brut3 ||
		corps1["demande"] != "recue" || corps2["demande"] != "recue" || corps3["demande"] != "recue" {
		t.Fatalf("réponses divergentes : %q vs %q vs %q", brut1, brut2, brut3)
	}
	// Une seule adresse inscrite a reçu un lien : les autres non.
	recus := attendreCourriels(t, cap, 1)
	if len(recus) != 1 || recus[0].adresse != "inscrit@example.fr" {
		t.Fatalf("envois inattendus : %+v", recus)
	}
}

// TestEmailValidationSessionEtUsageUnique : le lien reçu vaut connexion
// (cookie HMAC), 302 FIXE vers /, et un second clic est refusé.
func TestEmailValidationSessionEtUsageUnique(t *testing.T) {
	g, srv, cap := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")
	demanderEmail(t, srv, "inscrit@example.fr")
	jeton := attendreCourriels(t, cap, 1)[0].jeton
	sansSuivre := &http.Client{CheckRedirect: func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}}

	rep, err := sansSuivre.Get(srv.URL + "/api/auth/email/valider?j=" + jeton)
	if err != nil {
		t.Fatal(err)
	}
	rep.Body.Close()
	if rep.StatusCode != http.StatusFound || rep.Header.Get("Location") != "/" {
		t.Fatalf("redirection attendue 302 vers / : %d %s", rep.StatusCode, rep.Header.Get("Location"))
	}
	if len(rep.Cookies()) == 0 {
		t.Fatal("aucun cookie de session posé")
	}
	// Usage unique : le même jeton est refusé au second clic (page sobre).
	rep3, err3 := sansSuivre.Get(srv.URL + "/api/auth/email/valider?j=" + jeton)
	if err3 != nil {
		t.Fatal(err3)
	}
	defer rep3.Body.Close()
	brut, _ := io.ReadAll(rep3.Body)
	if rep3.StatusCode != http.StatusOK || !strings.Contains(string(brut), "Lien invalide ou expiré") {
		t.Fatalf("second clic accepté : %d %s", rep3.StatusCode, brut)
	}
}

// TestEmailJetonHashéEnBase : la table ne contient JAMAIS le jeton en
// clair, uniquement son sha256 base64.
func TestEmailJetonHashéEnBase(t *testing.T) {
	g, srv, cap := gatewayEmailTest(t, configEmailTest())
	preinscrire(t, g, "inscrit@example.fr", "demo")
	demanderEmail(t, srv, "inscrit@example.fr")
	jeton := attendreCourriels(t, cap, 1)[0].jeton
	// Consommation via le hash : preuve que la base ne stocke que ça.
	if _, err := g.baseClients.ConsommerLien(hashJeton(jeton)); err != nil {
		t.Fatalf("lien introuvable par hash : %v", err)
	}
	// Et le clair ne passe pas comme clé.
	if _, err := g.baseClients.ConsommerLien(jeton); err != clients.ErrLienInconnu {
		t.Fatalf("le jeton clair ne doit rien consommer : %v", err)
	}
}

// TestEmailUnSeulJetonActifParAdresse : une nouvelle demande invalide
// le lien précédent de la même adresse (spec §3, test au niveau base —
// la garde 1/adresse/5min du handler est testée séparément).
func TestEmailUnSeulJetonActifParAdresse(t *testing.T) {
	g, _, _ := gatewayEmailTest(t, configEmailTest())
	_ = g
	if err := g.baseClients.CreerLien(hashJeton("jeton-1"), "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := g.baseClients.CreerLien(hashJeton("jeton-2"), "a@example.fr", time.Now().Add(15*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.baseClients.ConsommerLien(hashJeton("jeton-1")); err != clients.ErrLienInconnu {
		t.Fatalf("lien précédent non invalidé : %v", err)
	}
	if _, err := g.baseClients.ConsommerLien(hashJeton("jeton-2")); err != nil {
		t.Fatalf("lien récent refusé : %v", err)
	}
}

// TestEmailGardeUneAdresseCinqMinutes : dans la fenêtre, un seul envoi
// par adresse ; la réponse reste 200 constante.
func TestEmailGardeUneAdresseCinqMinutes(t *testing.T) {
	g, srv, cap := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")
	demanderEmail(t, srv, "inscrit@example.fr")
	demanderEmail(t, srv, "inscrit@example.fr")
	if n := len(attendreCourriels(t, cap, 1)); n != 1 {
		t.Fatalf("1/adresse/5min : %d envois", n)
	}
}

// TestEmailGardeRythmeIP : 5 demandes/minute/IP, puis 429 (spec §3).
func TestEmailGardeRythmeIP(t *testing.T) {
	g, srv, _ := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")
	for i := 0; i < 5; i++ {
		code, corps, _ := demanderEmail(t, srv, "inscrit@example.fr")
		if code != http.StatusOK || corps["demande"] != "recue" {
			t.Fatalf("demande %d refusée à tort : %d", i, code)
		}
	}
	code, _, _ := demanderEmail(t, srv, "inscrit@example.fr")
	if code != http.StatusTooManyRequests {
		t.Fatalf("6e demande : 429 attendu, %d obtenu", code)
	}
}

// TestEmailPlafondHoraire : plafond global 100/h atteint (via inserts
// directs) → aucun nouvel envoi, réponse 200 constante.
func TestEmailPlafondHoraire(t *testing.T) {
	g, srv, cap := gatewayEmailTest(t, configEmailTest())
	preinscrire(t, g, "inscrit@example.fr", "demo")
	for i := 0; i < 100; i++ {
		if err := g.baseClients.CreerLien(fmt.Sprintf("hash-remplissage-%08d", i),
			fmt.Sprintf("remplissage%08d@example.fr", i), time.Now().Add(15*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	code, corps, _ := demanderEmail(t, srv, "inscrit@example.fr")
	if code != http.StatusOK || corps["demande"] != "recue" {
		t.Fatalf("plafond : réponse divergente %d %v", code, corps)
	}
	if n := len(cap.liste()); n != 0 {
		t.Fatalf("plafond horaire contourné : %d envois", n)
	}
}

// TestEmailExpiration : lien expiré → page sobre, sans session.
func TestEmailExpiration(t *testing.T) {
	g, srv, _ := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")
	if err := g.baseClients.CreerLien(hashJeton("jeton-expire"),
		"inscrit@example.fr", time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	rep, errR := srv.Client().Get(srv.URL + "/api/auth/email/valider?j=jeton-expire")
	if errR != nil {
		t.Fatal(errR)
	}
	defer rep.Body.Close()
	brut, _ := io.ReadAll(rep.Body)
	if rep.StatusCode != http.StatusOK || !strings.Contains(string(brut), "Lien invalide ou expiré") {
		t.Fatalf("lien expiré : page sobre attendue, %d obtenu", rep.StatusCode)
	}
}

// TestEmailLienInconnu : jeton jamais émis → page sobre (anti-énumération).
func TestEmailLienInconnu(t *testing.T) {
	g, srv, _ := gatewayEmailTest(t, configEmailTest())
	_ = g
	preinscrire(t, g, "inscrit@example.fr", "demo")
	rep, errR := srv.Client().Get(srv.URL + "/api/auth/email/valider?j=inconnu")
	if errR != nil {
		t.Fatal(errR)
	}
	defer rep.Body.Close()
	brut, _ := io.ReadAll(rep.Body)
	if rep.StatusCode != http.StatusOK || !strings.Contains(string(brut), "Lien invalide ou expiré") {
		t.Fatalf("jeton inconnu : page sobre attendue, %d obtenu", rep.StatusCode)
	}
}

// TestEmailCorpsCourriel : le message porte le lien, la durée de
// validité et l'avertissement usage unique (spec §7).
func TestEmailCorpsCourriel(t *testing.T) {
	cfg := configEmailTest()
	corps := corpsCourriel(cfg.Email, courrielLien{adresse: "a@example.fr", jeton: "JETON123"})
	if !strings.Contains(corps, "https://coord.anhydra.fr/api/auth/email/valider?j=JETON123") {
		t.Fatal("lien absent du courriel")
	}
	if !strings.Contains(corps, "15 minutes") {
		t.Fatal("durée de validité absente du courriel")
	}
	if !strings.Contains(corps, "usage unique") {
		t.Fatal("avertissement usage unique absent")
	}
}

// TestEmailDureeJetonBornée : clamp [1, 30] minutes (spec : 30 max).
func TestEmailDureeJetonBornée(t *testing.T) {
	var ec emailConf
	if ec.dureeJeton() != 15*time.Minute {
		t.Fatal("défaut attendu : 15 minutes")
	}
	ec.DureeJetonMin = 45
	if ec.dureeJeton() != 30*time.Minute {
		t.Fatal("plafond 30 minutes non appliqué")
	}
}

// TestEmailMasquage : journal sans adresse en clair (spec §3).
func TestEmailMasquage(t *testing.T) {
	if m := masquerEmail("denis@example.fr"); m != "d***@example.fr" {
		t.Fatalf("masquage cassé : %q", m)
	}
	if m := masquerEmail("pas-un-email"); m != "***" {
		t.Fatalf("masquage sans @ : %q", m)
	}
}

// TestEmailFichierSansJetonClair : paranoïa du harnais — le jeton en
// clair ne figure dans AUCUN fichier de la base (db, -wal, -shm).
func TestEmailFichierSansJetonClair(t *testing.T) {
	cfg := configEmailTest()
	cfg.Clients.Fichier = filepath.Join(t.TempDir(), "clients.db")
	g, srv, cap := gatewayEmailTest(t, cfg)
	preinscrire(t, g, "inscrit@example.fr", "demo")
	demanderEmail(t, srv, "inscrit@example.fr")
	jeton := attendreCourriels(t, cap, 1)[0].jeton
	for _, suffixe := range []string{"", "-wal", "-shm"} {
		raw, err := os.ReadFile(cfg.Clients.Fichier + suffixe)
		if err != nil {
			continue // -wal/-shm absents tant qu'ils n'existent pas
		}
		if strings.Contains(string(raw), jeton) {
			t.Fatalf("JETON EN CLAIR dans %s : fail-closed violé", suffixe)
		}
	}
}
