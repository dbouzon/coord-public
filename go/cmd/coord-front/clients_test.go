// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-CLIENT-01 : tests d'intégration de la gestion client (base
// SQLite active : bornage d'essai au POST /api/projets, console admin,
// solde débité à la clôture d'appel moteur).
package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"coordengine/internal/clients"
)

// configClients : base active, compte démo, console ouverte.
func configClients() config {
	cfg := configTest(compteConf{Nom: "demo", Demo: true})
	cfg.Clients = clientsConf{
		Activer: true, TarifEntree: 30, TarifSortie: 60, TarifRequete: 1,
	}
	cfg.Console = consoleConf{Activer: true}
	return cfg
}

func TestClientsBaseActiveBornageEssai(t *testing.T) {
	cfg := configClients()
	g, srv := gatewayTest(t, cfg)
	if g.baseClients == nil {
		t.Fatal("base clients non ouverte alors que clients.activer est vrai")
	}
	// Client en essai, identité OAuth dans le cookie signé.
	sub := "sub-essai-1"
	if err := g.baseClients.Creer(&clients.Client{
		Sub: sub, Compte: "demo", Statut: clients.StatutEssai,
		EssaiDebut: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if err := g.baseClients.ProvisionnerQuotaDemo(sub, clients.CibleQuotaDemoDef); err != nil {
		t.Fatal(err)
	}
	c := &client{base: srv.URL, token: signerSession(cfg.SecretSession, "demo", sub, strconv.FormatInt(time.Now().Unix(), 10))}
	// Les 20 missions de l'essai passent ; la 21e est refusée (409).
	for i := 0; i < clients.EssaiMissionsMax; i++ {
		statut, _, _ := c.req(t, "POST", "/api/projets",
			map[string]any{"id": "m-" + string(rune('a'+i)), "intention": "test"})
		if statut != 201 {
			t.Fatalf("mission %d : statut %d", i, statut)
		}
	}
	lu, err := g.baseClients.ParSub(sub)
	if err != nil {
		t.Fatal(err)
	}
	if lu.MissionsCreees != clients.EssaiMissionsMax {
		t.Fatalf("missions = %d, attendu %d", lu.MissionsCreees, clients.EssaiMissionsMax)
	}
	statut, _, brut := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "m-depasse", "intention": "test"})
	if statut != 409 || !strings.Contains(brut, "ESSAI_MISSIONS_EPUISEES") {
		t.Fatalf("quota non borné : statut %d %s", statut, brut)
	}
	// Le plafond d'appels moteurs de la mission créée par un client
	// d'essai est borné à 15.
	proj, ok := g.demos["demo"].projets["m-a"]
	if !ok || proj == nil {
		t.Fatal("projet démo absent")
	}
	if proj.SubClient != sub {
		t.Fatalf("sub client non stocké : %q", proj.SubClient)
	}
	if proj.PlafondAppels != clients.PlafondAppelsEssai {
		t.Fatalf("plafond essai = %d, attendu %d", proj.PlafondAppels, clients.PlafondAppelsEssai)
	}
}

// ajouterUtilisateur : provisionne une personne comme le ferait un login
// Google (write-through banque → base clients), avec drapeau admin.
func ajouterUtilisateur(t *testing.T, g *gateway, sub string, admin bool) {
	t.Helper()
	if err := g.users.maj(func(m map[string]*utilisateur) error {
		m[sub] = &utilisateur{Sub: sub, Compte: "demo", Admin: admin}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestClientsConsoleAdmin(t *testing.T) {
	cfg := configClients()
	g, srv := gatewayTest(t, cfg)
	subAdmin := "sub-admin"
	ajouterUtilisateur(t, g, subAdmin, true)
	// L'admin (drapeau dans la base) voit la liste.
	adm := &client{base: srv.URL, token: signerSession(cfg.SecretSession, "demo", subAdmin, strconv.FormatInt(time.Now().Unix(), 10))}
	statut, _, brut := adm.req(t, "GET", "/api/console/clients", nil)
	if statut != 200 || !strings.Contains(brut, "sub_masque") {
		t.Fatalf("console clients admin : statut %d %s", statut, brut)
	}
	var rep struct {
		Clients []map[string]any `json:"clients"`
	}
	if err := json.Unmarshal([]byte(brut), &rep); err != nil {
		t.Fatal(err)
	}
	if len(rep.Clients) != 1 {
		t.Fatalf("clients listés : %d", len(rep.Clients))
	}
	// Action pilote : réinitialiser l'essai d'un client d'essai épuisé.
	subEssai := "sub-essai-2"
	if err := g.baseClients.Creer(&clients.Client{
		Sub: subEssai, Compte: "demo", Statut: clients.StatutEssai,
		EssaiDebut: time.Now().UTC().AddDate(0, 0, -30).Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	ajouterUtilisateur(t, g, subEssai, false)
	if err := g.baseClients.VerifierEssai(subEssai); err == nil {
		t.Fatal("essai expiré accepté")
	}
	statut, _, _ = adm.req(t, "POST", "/api/console/clients/action",
		map[string]any{"sub": subEssai, "action": "reinit_essai"})
	if statut != 200 {
		t.Fatalf("reinit essai : statut %d", statut)
	}
	if err := g.baseClients.VerifierEssai(subEssai); err != nil {
		t.Fatalf("essai réinitialisé refusé : %v", err)
	}
	// Suspendre puis réactiver.
	if statut, _, _ = adm.req(t, "POST", "/api/console/clients/action",
		map[string]any{"sub": subEssai, "action": "suspendre"}); statut != 200 {
		t.Fatalf("suspendre : statut %d", statut)
	}
	lu, _ := g.baseClients.ParSub(subEssai)
	if lu.Statut != clients.StatutSuspendu {
		t.Fatalf("statut = %s", lu.Statut)
	}
	if statut, _, _ = adm.req(t, "POST", "/api/console/clients/action",
		map[string]any{"sub": subEssai, "action": "reactiver"}); statut != 200 {
		t.Fatalf("reactiver : statut %d", statut)
	}
	// Non-admin : console refusée.
	subSimple := "sub-simple"
	ajouterUtilisateur(t, g, subSimple, false)
	simple := &client{base: srv.URL, token: signerSession(cfg.SecretSession, "demo", subSimple, strconv.FormatInt(time.Now().Unix(), 10))}
	if statut, _, _ := simple.req(t, "GET", "/api/console/clients", nil); statut == 200 {
		t.Fatal("console clients ouverte à un non-admin")
	}
}

func TestClientsSoldeConsigneMoteur(t *testing.T) {
	cfg := configClients()
	g, _ := gatewayTest(t, cfg)
	sub := "sub-solde"
	if err := g.baseClients.Creer(&clients.Client{
		Sub: sub, Compte: "demo", Statut: clients.StatutActif,
	}); err != nil {
		t.Fatal(err)
	}
	// 1,5 M jetons entrée (30 c/M) + 0,5 M sortie (60 c/M) + 1 c
	// requête = 76 centimes (arrondi au centime supérieur).
	g.consignerMoteur(entreeJournalMoteur{
		Instant: time.Now().UTC().Format(time.RFC3339), Mission: "m1",
		JetonsEntree: 1500000, JetonsSortie: 500000, Resultat: "ok",
		SubClient: sub,
	})
	lu, err := g.baseClients.ParSub(sub)
	if err != nil {
		t.Fatal(err)
	}
	if lu.SoldeCentimes != 76 {
		t.Fatalf("solde = %d, attendu 76", lu.SoldeCentimes)
	}
	// Sans SubClient (tests console) : rien n'est débité.
	g.consignerMoteur(entreeJournalMoteur{
		Instant: time.Now().UTC().Format(time.RFC3339), Mission: "__test_api__",
		JetonsEntree: 1000000, JetonsSortie: 1000000, Resultat: "ok",
	})
	lu, _ = g.baseClients.ParSub(sub)
	if lu.SoldeCentimes != 76 {
		t.Fatalf("solde modifié par un test console : %d", lu.SoldeCentimes)
	}
}

func TestClientsBaseInactiveRepli(t *testing.T) {
	// clients.activer absent : comportement v1 inchangé (base nil, JSON).
	g, _ := gatewayTest(t, configTest(compteConf{Nom: "demo", Demo: true}))
	if g.baseClients != nil {
		t.Fatal("base clients ouverte sans clients.activer")
	}
	if g.users.base != nil {
		t.Fatal("banque en mode base sans clients.activer")
	}
}

// TestClientsSuspensionBloqueCreation (M-COORD-CLIENT-02) : un client
// suspendu (ou terminé) ne peut plus créer de mission, même avec une
// session encore valide.
func TestClientsSuspensionBloqueCreation(t *testing.T) {
	cfg := configClients()
	g, srv := gatewayTest(t, cfg)
	sub := "sub-suspendu"
	if err := g.baseClients.Creer(&clients.Client{
		Sub: sub, Compte: "demo", Statut: clients.StatutActif,
	}); err != nil {
		t.Fatal(err)
	}
	if err := g.baseClients.ProvisionnerQuotaDemo(sub, clients.CibleQuotaDemoDef); err != nil {
		t.Fatal(err)
	}
	c := &client{base: srv.URL, token: signerSession(cfg.SecretSession, "demo", sub, strconv.FormatInt(time.Now().Unix(), 10))}
	if statut, _, _ := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "m-1", "intention": "test"}); statut != 201 {
		t.Fatalf("client actif refuse : statut %d", statut)
	}
	lu, _ := g.baseClients.ParSub(sub)
	if lu.MissionsCreees != 1 {
		t.Fatalf("missions = %d, attendu 1", lu.MissionsCreees)
	}
	for _, cas := range []struct{ statut, code string }{
		{clients.StatutSuspendu, "CLIENT_SUSPENDU"},
		{clients.StatutTermine, "CLIENT_TERMINE"},
	} {
		if err := g.baseClients.ChangerStatut(sub, cas.statut); err != nil {
			t.Fatal(err)
		}
		statut, _, brut := c.req(t, "POST", "/api/projets",
			map[string]any{"id": "m-2", "intention": "test"})
		if statut != http.StatusForbidden || !strings.Contains(brut, cas.code) {
			t.Fatalf("statut %s non appliqué : %d %s", cas.statut, statut, brut)
		}
	}
	lu, _ = g.baseClients.ParSub(sub)
	if lu.MissionsCreees != 1 {
		t.Fatalf("missions consommées par des créations refusées : %d", lu.MissionsCreees)
	}
}

// TestClientsEchecCreationNeConsommePasQuota (M-COORD-CLIENT-02) : un
// corps invalide ou un identifiant déjà pris ne décrémente pas le quota
// d'essai ; seule la création effective (201) compte.
func TestClientsEchecCreationNeConsommePasQuota(t *testing.T) {
	cfg := configClients()
	g, srv := gatewayTest(t, cfg)
	sub := "sub-quota"
	if err := g.baseClients.Creer(&clients.Client{
		Sub: sub, Compte: "demo", Statut: clients.StatutEssai,
		EssaiDebut: time.Now().UTC().Format(time.RFC3339),
	}); err != nil {
		t.Fatal(err)
	}
	if err := g.baseClients.ProvisionnerQuotaDemo(sub, clients.CibleQuotaDemoDef); err != nil {
		t.Fatal(err)
	}
	c := &client{base: srv.URL, token: signerSession(cfg.SecretSession, "demo", sub, strconv.FormatInt(time.Now().Unix(), 10))}
	// Corps invalide (nom avec barre oblique) : 400, aucune mission
	// consommee (nom libre depuis la directive pilote 01/12/2026).
	if statut, _, _ := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "m/x", "intention": "test"}); statut != 400 {
		t.Fatalf("corps invalide : statut %d", statut)
	}
	// Identifiant déjà pris : 409, aucune mission consommée.
	if statut, _, _ := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "m-x", "intention": "test"}); statut != 201 {
		t.Fatalf("première création : statut %d", statut)
	}
	if statut, _, _ := c.req(t, "POST", "/api/projets",
		map[string]any{"id": "m-x", "intention": "test"}); statut != 409 {
		t.Fatalf("doublon : statut %d", statut)
	}
	lu, _ := g.baseClients.ParSub(sub)
	if lu.MissionsCreees != 1 {
		t.Fatalf("missions = %d, attendu 1 (échecs ne doivent pas consommer)", lu.MissionsCreees)
	}
}

// TestClientsMigrationUtilisateursExistants (M-COORD-QUALIF-VPS-01) :
// à l'activation de la base, les personnes déjà présentes dans
// utilisateurs.json sont migrées (ligne clients, statut actif) et
// leurs SECRETS (refresh Drive, token GitHub, drapeau admin) sont
// conservés : en mémoire au démarrage ET dans le JSON à chaque maj.
func TestClientsMigrationUtilisateursExistants(t *testing.T) {
	dir := t.TempDir()
	fichierUsers := filepath.Join(dir, "utilisateurs.json")
	ancien := map[string]*utilisateur{"sub-ancien": {
		Sub: "sub-ancien", Email: "ancien@recette.test", Nom: "Ancien",
		Compte: "demo", Admin: true, DriveRefresh: "refresh-secret",
		GitHubToken: "gh-secret", Cree: time.Now().UTC(),
	}}
	raw, err := json.MarshalIndent(ancien, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fichierUsers, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := configClients()
	cfg.FichierUtilisateurs = fichierUsers
	g, _ := gatewayTest(t, cfg)
	// Migration : ligne clients créée, statut actif, admin conservé.
	lu, err := g.baseClients.ParSub("sub-ancien")
	if err != nil {
		t.Fatal("personne existante non migrée vers la base :", err)
	}
	if lu.Statut != clients.StatutActif {
		t.Fatalf("statut migré = %s, attendu actif", lu.Statut)
	}
	if !lu.Admin {
		t.Fatal("drapeau admin perdu à la migration")
	}
	// Secrets fusionnés en mémoire (aucun secret ne va en base).
	u, ok := g.users.parSub("sub-ancien")
	if !ok || u.DriveRefresh != "refresh-secret" || u.GitHubToken != "gh-secret" {
		t.Fatal("secrets Drive/GitHub perdus à l'activation de la base")
	}
	// Write-through : le JSON reste le magasin des secrets.
	if err := g.users.maj(func(m map[string]*utilisateur) error {
		m["sub-ancien"].GitHubLogin = "octocat"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	relu, err := os.ReadFile(fichierUsers)
	if err != nil {
		t.Fatal(err)
	}
	var apres map[string]*utilisateur
	if err := json.Unmarshal(relu, &apres); err != nil {
		t.Fatal(err)
	}
	if apres["sub-ancien"] == nil || apres["sub-ancien"].GitHubLogin != "octocat" ||
		apres["sub-ancien"].DriveRefresh != "refresh-secret" {
		t.Fatal("secrets non persistés dans utilisateurs.json (perdus au redémarrage)")
	}
}
