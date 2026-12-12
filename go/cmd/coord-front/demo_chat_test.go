// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-CHAT-01 (T2) : flux chat du moteur DÉMO — parcours
// complet (ouverture, dialogue, synthèse versionnée, retour au
// dialogue illimité D3/D5, validation ancrée à la version et
// idempotente, exécution bidirectionnelle, clôture), garde-fous
// fail-closed (destinataire refusé, version divergente, confirmation
// de clôture) et isolation inter-comptes. Script déterministe, zéro
// appel réseau, 0 €.
package main

import (
	"strings"
	"testing"
)

func chatRequete(t *testing.T, c *client, chemin string, corps map[string]any) map[string]any {
	t.Helper()
	statut, m, brut := c.req(t, "POST", chemin, corps)
	if statut != 200 && statut != 201 {
		t.Fatalf("%s : attendu 200/201, reçu %d %s", chemin, statut, brut)
	}
	return m
}

func TestChatDemoParcoursComplet(t *testing.T) {
	g, srv := gatewayTest(t, configTest(compteConf{Nom: "alice", Demo: true}))
	_ = g
	alice := connecter(t, srv, "alice")

	// Mission SANS binôme désigné : ouverture du flux chat explicite.
	chatRequete(t, alice, "/api/projets", map[string]any{
		"id": "mission-chat", "intention": "Rédiger la note de synthèse",
	})

	// Avant ouverture : CHAT_ABSENT (l'écran front affiche « Ouvrir »).
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-chat/chat/messages?curseur=0", nil); s != 409 || m["code"] != "CHAT_ABSENT" {
		t.Fatalf("avant ouverture : attendu 409 CHAT_ABSENT, reçu %d %v", s, m)
	}

	etat := chatRequete(t, alice, "/api/projets/mission-chat/chat/ouvrir", map[string]any{
		"directeur": "directeur-essai", "redacteur": "redacteur-essai",
	})
	if etat["etat"] != "EN_DEFINITION" || etat["directeur"] != "directeur-essai" {
		t.Fatalf("ouverture : état chat inattendu %v", etat)
	}

	// Double ouverture refusée.
	if s, m, _ := alice.req(t, "POST", "/api/projets/mission-chat/chat/ouvrir",
		map[string]any{"directeur": "d", "redacteur": "r"}); s != 409 {
		t.Fatalf("double ouverture : attendu 409, reçu %d %v", s, m)
	}

	// Dialogue libre avec le directeur : AUCUNE génération
	// automatique, quel que soit le nombre de tours (directive
	// 01/12/2026).
	msg := func(texte string) map[string]any {
		return chatRequete(t, alice, "/api/projets/mission-chat/chat/messages",
			map[string]any{"texte": texte, "destinataire": "DIRECTEUR"})
	}
	r1 := msg("Bonjour, je veux une note de synthèse.")
	if r1["etat"].(map[string]any)["etat"] != "EN_DEFINITION" {
		t.Fatal("tour 1 : doit rester EN_DEFINITION")
	}
	fil := r1["messages"].([]any)
	derniere := fil[len(fil)-1].(map[string]any)
	if derniere["auteur"] != "DIRECTEUR" {
		t.Fatalf("tour 1 : attendu une réponse DIRECTEUR, reçu %v", derniere)
	}
	msg("Pour la fin de semaine, deux pages.")
	msg("Troisième échange, toujours sans génération.")
	r3 := msg("Quatrième échange.")
	etat3 := r3["etat"].(map[string]any)
	if etat3["version_synthese"] != float64(0) || etat3["validee"] != false {
		t.Fatalf("aucune génération automatique attendue, état %v", etat3)
	}

	// « Générer la mission » PUIS « Envoyer au rédacteur » (directive
	// 01/12/2026, 2e tour) : la génération PROPOSE la mission v1 en
	// prose SANS transmettre ; l'envoi explicite (/chat/valider)
	// transmet et le rédacteur répond dans le chat.
	rs := chatRequete(t, alice, "/api/projets/mission-chat/chat/synthese", map[string]any{})
	etatG := rs["etat"].(map[string]any)
	if etatG["version_synthese"] != float64(1) || etatG["validee"] != false ||
		etatG["etat"] != "EN_DEFINITION" {
		t.Fatalf("génération : attendu v1 proposée EN_DEFINITION, état %v", etatG)
	}
	if _, p, _ := alice.req(t, "GET", "/api/projets/mission-chat", nil); p["etat"] != "ORDRE_PROPOSE" {
		t.Fatalf("projet : attendu ORDRE_PROPOSE, reçu %v", p["etat"])
	}
	rv := chatRequete(t, alice, "/api/projets/mission-chat/chat/valider",
		map[string]any{"version": 1})
	etatV := rv["etat"].(map[string]any)
	if etatV["validee"] != true || etatV["version_validee"] != float64(1) ||
		etatV["etat"] != "EN_EXECUTION" {
		t.Fatalf("envoi : attendu v1 validée EN_EXECUTION, état %v", etatV)
	}
	filV := rv["messages"].([]any)
	// Directive pilote 01/12/2026 : après une critique favorable, la
	// discussion continue — remise du rédacteur puis clôture du
	// directeur (5 messages : ack, livrable, critique, remise, clôture).
	if len(filV) < 5 {
		t.Fatalf("envoi : attendu ack + livrable + critique + remise + cloture, fil trop court %v", filV)
	}
	seq := []string{}
	for _, mm := range filV[len(filV)-5:] {
		seq = append(seq, mm.(map[string]any)["auteur"].(string))
	}
	if seq[0] != "REDACTEUR" || seq[1] != "REDACTEUR" || seq[2] != "DIRECTEUR" ||
		seq[3] != "REDACTEUR" || seq[4] != "DIRECTEUR" {
		t.Fatalf("envoi : attendu [REDACTEUR ack, REDACTEUR livrable, DIRECTEUR critique, REDACTEUR remise, DIRECTEUR cloture], reçu %v", seq)
	}
	if _, p, _ := alice.req(t, "GET", "/api/projets/mission-chat", nil); p["etat"] != "TRANSMIS" {
		t.Fatalf("projet : attendu TRANSMIS, reçu %v", p["etat"])
	}

	// En exécution : rédacteur joignable, directeur à la demande.
	if s, m, _ := alice.req(t, "POST", "/api/projets/mission-chat/chat/messages",
		map[string]any{"texte": "destinataire inconnu", "destinataire": "INCONNU"}); s != 409 || m["code"] != "DESTINATAIRE_REFUSE" {
		t.Fatalf("destinataire inconnu : attendu 409 DESTINATAIRE_REFUSE, reçu %d %v", s, m)
	}
	rr := chatRequete(t, alice, "/api/projets/mission-chat/chat/messages",
		map[string]any{"texte": "Où en êtes-vous ?", "destinataire": "REDACTEUR"})
	fil = rr["messages"].([]any)
	derniere = fil[len(fil)-1].(map[string]any)
	if derniere["auteur"] != "REDACTEUR" {
		t.Fatalf("exécution : attendu une réponse REDACTEUR, reçu %v", derniere)
	}
	rd := chatRequete(t, alice, "/api/projets/mission-chat/chat/messages",
		map[string]any{"texte": "Un avis, directeur ?", "destinataire": "DIRECTEUR"})
	fil = rd["messages"].([]any)
	derniere = fil[len(fil)-1].(map[string]any)
	if derniere["auteur"] != "DIRECTEUR" {
		t.Fatalf("exécution : attendu une réponse DIRECTEUR, reçu %v", derniere)
	}

	// Curseur stable : la relecture ne renvoie que le nouveau.
	if s, m, _ := alice.req(t, "GET", "/api/projets/mission-chat/chat/messages?curseur=1000", nil); s != 200 {
		t.Fatalf("messages : attendu 200, reçu %d", s)
	} else if cur := m["curseur"]; cur == nil {
		t.Fatal("messages : curseur absent")
	}

	// Clôture : confirmation explicite exigée (fail-closed).
	if s, m, _ := alice.req(t, "POST", "/api/projets/mission-chat/chat/fermer",
		map[string]any{"confirmation": false}); s != 400 || m["code"] != "CONFIRMATION_REQUISE" {
		t.Fatalf("clôture sans confirmation : attendu 400, reçu %d %v", s, m)
	}
	rf := chatRequete(t, alice, "/api/projets/mission-chat/chat/fermer", map[string]any{"confirmation": true})
	if rf["etat"].(map[string]any)["etat"] != "CLOTUREE" {
		t.Fatalf("clôture : attendu CLOTUREE, reçu %v", rf["etat"])
	}
	// Après clôture : plus aucun message possible, le fil reste lisible.
	if s, m, _ := alice.req(t, "POST", "/api/projets/mission-chat/chat/messages",
		map[string]any{"texte": "après clôture", "destinataire": "REDACTEUR"}); s != 409 {
		t.Fatalf("message après clôture : attendu 409, reçu %d %v", s, m)
	}
	if s, _, _ := alice.req(t, "GET", "/api/projets/mission-chat/chat/messages?curseur=0", nil); s != 200 {
		t.Fatalf("fil après clôture : attendu 200, reçu %d", s)
	}
}

// TestChatDemoIsolationEtReplis : une mission chat d'un autre client
// est INCONNUE ; message vide et destinataire refusé en définition.
func TestChatDemoIsolationEtReplis(t *testing.T) {
	_, srv := gatewayTest(t, configTest(
		compteConf{Nom: "alice", Demo: true},
		compteConf{Nom: "bob", Demo: true},
	))
	alice := connecter(t, srv, "alice")
	bob := connecter(t, srv, "bob")

	chatRequete(t, alice, "/api/projets", map[string]any{"id": "chat-alice", "intention": "I"})
	chatRequete(t, alice, "/api/projets/chat-alice/chat/ouvrir",
		map[string]any{"directeur": "d", "redacteur": "r"})

	if s, m, _ := bob.req(t, "GET", "/api/projets/chat-alice/chat/messages?curseur=0", nil); s != 404 || m["code"] != "PROJET_INCONNU" {
		t.Fatalf("isolation : attendu 404 PROJET_INCONNU, reçu %d %v", s, m)
	}
	if s, m, _ := alice.req(t, "POST", "/api/projets/chat-alice/chat/messages",
		map[string]any{"texte": "   ", "destinataire": "DIRECTEUR"}); s != 400 || m["code"] != "MESSAGE_VIDE" {
		t.Fatalf("message vide : attendu 400 MESSAGE_VIDE, reçu %d %v", s, m)
	}
	// (v0.6 T-A) : le rédacteur est joignable en définition — réponse de
	// discussion dans le fil, sans privilège ni changement d'état.
	if s, m, _ := alice.req(t, "POST", "/api/projets/chat-alice/chat/messages",
		map[string]any{"texte": "au rédacteur en définition", "destinataire": "REDACTEUR"}); s != 200 {
		t.Fatalf("rédacteur en définition (v0.6) : attendu 200, reçu %d %v", s, m)
	}
	// Destinataire inconnu : toujours refusé (garde inchangée).
	if s, m, _ := alice.req(t, "POST", "/api/projets/chat-alice/chat/messages",
		map[string]any{"texte": "au hasard", "destinataire": "INCONNU"}); s != 409 || m["code"] != "DESTINATAIRE_REFUSE" {
		t.Fatalf("destinataire inconnu : attendu 409 DESTINATAIRE_REFUSE, reçu %d %v", s, m)
	}
}

func TestChatDemoSyntheseChaqueCycle(t *testing.T) {
	_, srv := gatewayTest(t, configTest(compteConf{Nom: "alice", Demo: true}))
	alice := connecter(t, srv, "alice")
	chatRequete(t, alice, "/api/projets", map[string]any{"id": "chat-cycles", "intention": "I"})
	chatRequete(t, alice, "/api/projets/chat-cycles/chat/ouvrir",
		map[string]any{"directeur": "d", "redacteur": "r"})
	// La mission n'est générée QUE sur demande du pilote : quatre
	// tours de dialogue ne produisent jamais de génération.
	for i := 0; i < 4; i++ {
		chatRequete(t, alice, "/api/projets/chat-cycles/chat/messages",
			map[string]any{"texte": "tour", "destinataire": "DIRECTEUR"})
	}
	s, m, _ := alice.req(t, "GET", "/api/projets/chat-cycles/chat/messages?curseur=0", nil)
	if s != 200 {
		t.Fatalf("messages : %d", s)
	}
	etat := m["etat"].(map[string]any)
	if etat["version_synthese"] != float64(0) {
		t.Fatalf("avant génération : version %v, attendu 0", etat["version_synthese"])
	}
	// « Générer la mission » : version 1 PROPOSÉE, pas encore envoyée.
	chatRequete(t, alice, "/api/projets/chat-cycles/chat/synthese", map[string]any{})
	s, m, _ = alice.req(t, "GET", "/api/projets/chat-cycles/chat/messages?curseur=0", nil)
	if s != 200 {
		t.Fatalf("messages après génération : %d", s)
	}
	etat = m["etat"].(map[string]any)
	if etat["version_synthese"] != float64(1) || etat["validee"] != false ||
		etat["etat"] != "EN_DEFINITION" {
		t.Fatalf("après génération : attendu v1 proposée EN_DEFINITION, reçu %v", etat)
	}
	// « Envoyer au rédacteur » : transmission explicite + retour du
	// rédacteur dans le chat (directive 01/12/2026, 2e tour).
	rv := chatRequete(t, alice, "/api/projets/chat-cycles/chat/valider",
		map[string]any{"version": 1})
	if etatV := rv["etat"].(map[string]any); etatV["validee"] != true ||
		etatV["version_validee"] != float64(1) || etatV["etat"] != "EN_EXECUTION" {
		t.Fatalf("après envoi : attendu v1 validée EN_EXECUTION, reçu %v", etatV)
	}
	filV := rv["messages"].([]any)
	if len(filV) < 3 {
		t.Fatalf("après envoi : attendu ack + livrable + critique, fil trop court %v", filV)
	}
	dernier := filV[len(filV)-1].(map[string]any)
	avant := filV[len(filV)-2].(map[string]any)
	if dernier["auteur"] != "DIRECTEUR" || avant["auteur"] != "REDACTEUR" {
		t.Fatalf("après envoi : attendu livrable REDACTEUR puis critique DIRECTEUR, reçu %v / %v",
			avant, dernier)
	}
	if _, p, _ := alice.req(t, "GET", "/api/projets/chat-cycles", nil); p["etat"] != "TRANSMIS" {
		t.Fatalf("projet : attendu TRANSMIS, reçu %v", p["etat"])
	}
}

// TestChatDemoReponseForme : la réponse /chat/message porte bien les
// clés attendues par le front (messages, etat) et chaque message son
// auteur (D7/D8 : bulles par rôle).
func TestChatDemoReponseForme(t *testing.T) {
	gw, srv := gatewayTest(t, configTest(compteConf{Nom: "alice", Demo: true}))
	_ = gw
	alice := connecter(t, srv, "alice")
	chatRequete(t, alice, "/api/projets", map[string]any{"id": "chat-forme", "intention": "I"})
	ouvert := chatRequete(t, alice, "/api/projets/chat-forme/chat/ouvrir",
		map[string]any{"directeur": "d", "redacteur": "r"})
	if _, ok := ouvert["etat"]; !ok {
		t.Fatal("ouverture : clé etat absente")
	}
	rep := chatRequete(t, alice, "/api/projets/chat-forme/chat/messages",
		map[string]any{"texte": "bonjour", "destinataire": "DIRECTEUR"})
	fil, ok := rep["messages"].([]any)
	if !ok || len(fil) != 3 {
		t.Fatalf("message : attendu 3 entrées (système, pilote, directeur), reçu %v", fil)
	}
	roles := []string{}
	for _, x := range fil {
		m := x.(map[string]any)
		roles = append(roles, m["auteur"].(string))
		if m["instant_utc"] == "" {
			t.Fatal("message : horodatage serveur absent")
		}
	}
	voulu := "DIRECTEUR PILOTE DIRECTEUR"
	if strings.Join(roles, " ") != voulu {
		t.Fatalf("auteurs : attendu %s, reçu %v", voulu, roles)
	}
}
