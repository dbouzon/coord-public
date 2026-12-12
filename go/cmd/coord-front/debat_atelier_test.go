// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-ATELIER-01 / V03-01 : mission « atelier » v0.3 — validation
// fail-closed de la création (objectif, 2 à 5 participants distincts et connus,
// synthèse et coordinatrice parmi les participants, rôles refusés), chat
// ouvert d'emblée, atelier joué en script factice déterministe (0 €, aucun
// réseau) avec réponses plafonnées à 2 Ko, livrable ≤ 10 Ko, puis UNE passe
// de correction (spec §5).
package main

import (
	"strings"
	"testing"
)

// configAtelier : compte alice en démo, fournisseurs connus sans clé
// active : l'atelier joue le script factice (fail-open, 0 €).
func configAtelier() config {
	cfg := configTest(compteConf{Nom: "alice", Demo: true})
	cfg.Console = consoleConf{Activer: true}
	return cfg
}

// corpsAtelier : corps POST /api/projets d'un atelier valide.
func corpsAtelier() map[string]any {
	return map[string]any{
		"id": "atelier-test", "niveau": "essai", "type": "atelier",
		"theme":        "Améliorer l'accueil des nouveaux pilotes sur COORD",
		"participants": []string{"mistral", "openai"},
		"synthese":     "mistral",
	}
}

// TestAtelierT1Creation : validations de création fail-closed.
func TestAtelierT1Creation(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-atelier")

	// T1 : création valide, 2 participants, chat pré-ouvert.
	statut, m, _ := c.req(t, "POST", "/api/projets", corpsAtelier())
	if statut != 201 {
		t.Fatalf("T1 : attendu 201, reçu %d %v", statut, m)
	}
	at, ok := m["atelier"].(map[string]any)
	if !ok || at["etat"] != "OUVERT" {
		t.Fatalf("T1 : état atelier inattendu : %v", m)
	}
	ch, ok := m["chat"].(map[string]any)
	if !ok || ch["etat"] != chatDef {
		t.Fatalf("T1 : chat attendu ouvert d'emblée (%s), reçu %v", chatDef, m)
	}

	// T1a : objectif manquant.
	x := corpsAtelier()
	x["id"] = "atelier-sans-objectif"
	x["theme"] = ""
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 400 || m["code"] != "ATELIER_OBJECTIF_MANQUANT" {
		t.Fatalf("T1a objectif : reçu %d %v", s, m)
	}

	// T1a2 : un seul participant.
	x = corpsAtelier()
	x["id"] = "atelier-solo"
	x["participants"] = []string{"mistral"}
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 400 || m["code"] != "ATELIER_PARTICIPANTS_INVALIDES" {
		t.Fatalf("T1a solo : reçu %d %v", s, m)
	}

	// T1a3 : six participants.
	x = corpsAtelier()
	x["id"] = "atelier-six"
	x["participants"] = []string{"a", "b", "c", "d", "e", "f"}
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 400 || m["code"] != "ATELIER_PARTICIPANTS_INVALIDES" {
		t.Fatalf("T1a six : reçu %d %v", s, m)
	}

	// T1a4 : participant inconnu.
	x = corpsAtelier()
	x["id"] = "atelier-inconnu"
	x["participants"] = []string{"mistral", "fantome"}
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 404 || m["code"] != "ATELIER_PARTICIPANT_INCONNU" {
		t.Fatalf("T1a inconnu : reçu %d %v", s, m)
	}

	// T1b : synthèse hors participants.
	x = corpsAtelier()
	x["id"] = "atelier-syn-hors"
	x["participants"] = []string{"mistral", "openai"}
	x["synthese"] = "gemini"
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 409 || m["code"] != "ATELIER_SYNTHESE_HORS_PARTICIPANTS" {
		t.Fatalf("T1b syn hors : reçu %d %v", s, m)
	}

	// T1b2 : synthèse absente.
	x = corpsAtelier()
	x["id"] = "atelier-syn-abs"
	x["synthese"] = ""
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 400 || m["code"] != "ATELIER_SYNTHESE_MANQUANTE" {
		t.Fatalf("T1b2 syn absente : reçu %d %v", s, m)
	}

	// T1c : rôles binôme refusés.
	x = corpsAtelier()
	x["id"] = "atelier-roles"
	x["controleur"] = "gemini"
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 400 || m["code"] != "ATELIER_ROLES_REFUSES" {
		t.Fatalf("T1c rôles : reçu %d %v", s, m)
	}

	// T1d (v0.3, pilote 08/12) : la coordinatrice n est pas une cliente.
	x = corpsAtelier()
	x["id"] = "atelier-coord-cliente"
	x["coordinatrice"] = "mistral"
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 409 || m["code"] != "ATELIER_COORDINATRICE_HORS_CLIENTES" {
		t.Fatalf("T1d coordinatrice cliente : reçu %d %v", s, m)
	}

	// T1f (pilote 08/12) : coordinatrice valide hors clientes, sans synthese.
	x = corpsAtelier()
	x["id"] = "atelier-coord-ok"
	x["coordinatrice"] = "gemini"
	delete(x, "synthese")
	if s, _, _ := c.req(t, "POST", "/api/projets", x); s != 201 {
		t.Fatalf("T1f coordinatrice valide : reçu %d", s)
	}

	// T1e (v0.3, spec §2) : coordinatrice inconnue.
	x = corpsAtelier()
	x["id"] = "atelier-coord-inconnue"
	x["coordinatrice"] = "fantome"
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 404 || m["code"] != "ATELIER_COORDINATRICE_INCONNUE" {
		t.Fatalf("T1e coordinatrice inconnue : reçu %d %v", s, m)
	}
}

// TestAtelierT2Deroule : l'atelier joué en script factice produit un
// fil avec posts plafonnés à 500 caractères et un rapport livrable ;
// le double appel est refusé (OPERATION_DEJA_FAITE).
func TestAtelierT2Deroule(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-atelier-t2")

	if s, m, _ := c.req(t, "POST", "/api/projets", corpsAtelier()); s != 201 {
		t.Fatalf("création : reçu %d %v", s, m)
	}

	// Lancement de l'atelier.
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat", map[string]any{}); s != 200 {
		t.Fatalf("débat : reçu %d %v", s, m)
	}

	// Fil (v0.3, spec §4) : chaque réponse d'IA respecte le plafond de 2 Ko.
	statut, m, _ := c.req(t, "GET", "/api/projets/atelier-test/chat/messages?curseur=0", nil)
	if statut != 200 {
		t.Fatalf("chat : reçu %d", statut)
	}
	msgs, ok := m["messages"].([]any)
	if !ok || len(msgs) == 0 {
		t.Fatalf("chat : aucun message : %v", m)
	}
	for _, mm := range msgs {
		msg := mm.(map[string]any)
		role, _ := msg["role"].(string)
		contenu, _ := msg["contenu"].(string)
		if role == chatRoleSysteme {
			continue
		}
		if len(contenu) > atelierMaxReponseOctets {
			t.Fatalf("post > %d octets (%d) : %q", atelierMaxReponseOctets, len(contenu), contenu[:80])
		}
	}

	// Livrable : rapport priorisé présent et plafonné.
	statut, m, _ = c.req(t, "GET", "/api/projets/atelier-test", nil)
	if statut != 200 {
		t.Fatalf("projet : reçu %d", statut)
	}
	ch, ok := m["chat"].(map[string]any)
	if !ok || ch["debat"] != debatTermine {
		t.Fatalf("débat attendu %s : %v", debatTermine, m)
	}
	livrable, _ := ch["livrable"].(string)
	if strings.TrimSpace(livrable) == "" {
		t.Fatalf("livrable vide")
	}
	if len(livrable) > atelierMaxLivrableOctets {
		t.Fatalf("livrable > %d octets (%d)", atelierMaxLivrableOctets, len(livrable))
	}

	// Second lancement refusé.
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat", map[string]any{}); s != 409 ||
		(m["code"] != "OPERATION_DEJA_FAITE" && m["code"] != "ACTION_INTERDITE") {
		t.Fatalf("double appel : reçu %d %v", s, m)
	}
}

// TestAtelierT3Correction : après clôture, UNE passe de correction sur
// consignes du pilote (spec §5), puis refus CORRECTION_DEJA_FAITE ;
// consignes vides refusées avant toute passe.
func TestAtelierT3Correction(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-atelier-t3")
	if s, m, _ := c.req(t, "POST", "/api/projets", corpsAtelier()); s != 201 {
		t.Fatalf("création : reçu %d %v", s, m)
	}
	if s, _, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat", map[string]any{}); s != 200 {
		t.Fatalf("débat : reçu %d", s)
	}
	// Consignes vides : refusées sans consommer la passe.
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat?mode=correction", map[string]any{}); s != 400 ||
		m["code"] != "CORRECTION_CONSIGNES_VIDES" {
		t.Fatalf("correction sans consignes : reçu %d %v", s, m)
	}
	// Passe unique valide.
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat?mode=correction&consignes=Resserrer%20la%20synthese", map[string]any{}); s != 200 {
		t.Fatalf("correction : reçu %d %v", s, m)
	}
	// Deuxième passe refusée (fail-closed).
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-test/chat/debat?mode=correction&consignes=Encore", map[string]any{}); s != 409 ||
		m["code"] != "CORRECTION_DEJA_FAITE" {
		t.Fatalf("double correction : reçu %d %v", s, m)
	}
}

// TestAtelierAncrage : l'ancrage mesure la part des mots du fil
// repris par le rapport — un rapport inventé passe sous le seuil,
// un rapport qui reprend les idées le dépasse (M-COORD-ATELIER-SYNTHESE-01).
func TestAtelierAncrage(t *testing.T) {
	fil := "Proposition de mistral : lancer un sandbox de demonstrations interactives avec un compteur de places."
	ancré := atelierAncrage("Le rapport valorise le sandbox de demonstrations interactives et le compteur de places.", fil)
	if ancré < atelierSeuilAncrage {
		t.Fatalf("rapport ancré sous le seuil : %.2f", ancré)
	}
	hors := atelierAncrage("Integrer les api majeures, refondre l ux du tableau bord operateur, creer un programme ambassadeur grands comptes.", fil)
	if hors >= atelierSeuilAncrage {
		t.Fatalf("rapport inventé au-dessus du seuil : %.2f", hors)
	}
}

// M-COORD-ATELIER-ETQ (pilote 09/12/2026) : le format demande a la
// coordinatrice est "<id> : INTEGRE - motif" — l'etiquette suit l'id.
// Regression du bug "non etiquetee a chaque tour" (ancien parseur la
// cherchait en tete de ligne).
func TestAtelierParseEtiquetteFormatIdPuisEtiquette(t *testing.T) {
	cibles := []string{"deepseek_codage", "groq_raisonnement"}
	cas := []struct {
		ligne, id, etq, motif string
	}{
		{"deepseek_codage : INTEGRE - trame utile", "deepseek_codage", "INTEGRE", "trame utile"},
		{"deepseek_codage : INTEGRE : trame utile", "deepseek_codage", "INTEGRE", "trame utile"},
		{"Deepseek_codage : Intégré - trame utile", "deepseek_codage", "INTEGRE", "trame utile"},
		{"groq_raisonnement : REJETE - hors sujet", "groq_raisonnement", "REJETE", "hors sujet"},
		{"groq_raisonnement : réservé - attend la mesure", "groq_raisonnement", "RESERVE", "attend la mesure"},
		{"deepseek_codage : **INTEGRE** - trame claire", "deepseek_codage", "INTEGRE", "trame claire"},
	}
	for _, c := range cas {
		id, etq, motif := atelierParseEtiquette(c.ligne, cibles)
		if id != c.id || etq != c.etq || motif != c.motif {
			t.Fatalf("ligne %q : attendu (%s, %s, %s), reçu (%s, %s, %s)",
				c.ligne, c.id, c.etq, c.motif, id, etq, motif)
		}
	}
	// Ligne sans etiquette : id reconnu, etiquette vide, motif explicite.
	id, etq, motif := atelierParseEtiquette("deepseek_codage : peut-être", cibles)
	if id != "deepseek_codage" || etq != "" || motif != "non étiquetée" {
		t.Fatalf("sans etiquette : reçu (%s, %s, %s)", id, etq, motif)
	}
	// Ligne sans id vise : totalement ignoree.
	id, etq, motif = atelierParseEtiquette("INTEGRE - personne visee", cibles)
	if id != "" || etq != "" || motif != "" {
		t.Fatalf("sans id : reçu (%s, %s, %s)", id, etq, motif)
	}
}

// ---- Tests M-COORD-ATELIER-RELANCE-01 (spec v0.3, pilote 09/12/2026).

// TestAtelierExtraireChamp (R1/R3) : lecture « <CHAMP>: valeur », casse,
// accents et gras Markdown tolérés, champ absent => vide.
func TestAtelierExtraireChamp(t *testing.T) {
	if v := atelierExtraireChamp("RELANCE: divergences sur le format ; questions", "relance"); v != "divergences sur le format ; questions" {
		t.Fatalf("relance : reçu %q", v)
	}
	if v := atelierExtraireChamp("COUVERT: OUI", "couvert"); v != "OUI" {
		t.Fatalf("couvert : reçu %q", v)
	}
	if v := atelierExtraireChamp("**COUVERT : NON**", "couvert"); v != "NON" {
		t.Fatalf("gras/accents : reçu %q", v)
	}
	if v := atelierExtraireChamp("EXIGENCES: E1. couvrir hexa E2. benchmark", "exigences"); v != "E1. couvrir hexa E2. benchmark" {
		t.Fatalf("exigences : reçu %q", v)
	}
	if v := atelierExtraireChamp("aucun champ ici", "couvert"); v != "" {
		t.Fatalf("absent : reçu %q", v)
	}
	if v := atelierExtraireChamp("MANQUES:", "manques"); v != "" {
		t.Fatalf("valeur vide : reçu %q", v)
	}
}

// TestAtelierExigencesCreation (R5) : les exigences du pilote sont
// stockées à la création et restituées dans l'état de l'atelier.
func TestAtelierExigencesCreation(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-exigences")
	x := corpsAtelier()
	x["id"] = "atelier-exigences"
	x["exigences"] = "E1. couvrir l'hexadécimal. E2. chiffrer les tokens."
	statut, m, _ := c.req(t, "POST", "/api/projets", x)
	if statut != 201 {
		t.Fatalf("création : attendu 201, reçu %d %v", statut, m)
	}
	at, ok := m["atelier"].(map[string]any)
	if !ok || at["exigences"] != "E1. couvrir l'hexadécimal. E2. chiffrer les tokens." {
		t.Fatalf("exigences non restituées : %v", m)
	}
}

// TestAtelierForceClotureGardees (Q2) : mode reconnu mais refusé hors
// ATTENTE_PILOTE (fail-closed, sans moteurs).
func TestAtelierForceClotureGardees(t *testing.T) {
	g, srv := gatewayTest(t, configAtelier())
	_ = g
	c := clientSub(t, g, srv, "alice", "sub-force")
	x := corpsAtelier()
	x["id"] = "atelier-force"
	if s, m, _ := c.req(t, "POST", "/api/projets", x); s != 201 {
		t.Fatalf("création : reçu %d %v", s, m)
	}
	// Atelier OUVERT : la clôture forcée est refusée (pas MODE_INCONNU).
	s, m, _ := c.req(t, "POST", "/api/projets/atelier-force/chat/debat?mode=force_cloture", nil)
	if s != 409 || m["code"] != "FORCE_CLOTURE_IMPOSSIBLE" {
		t.Fatalf("force_cloture sur OUVERT : reçu %d %v", s, m)
	}
	// Mode inconnu toujours rejeté.
	if s, m, _ := c.req(t, "POST", "/api/projets/atelier-force/chat/debat?mode=nimporte", nil); s != 400 || m["code"] != "MODE_INCONNU" {
		t.Fatalf("mode inconnu : reçu %d %v", s, m)
	}
}

// ---- Tests M-COORD-LANG-IMPL-01 : dialecte COORD Lang sur l'étiquetage.

// TestAtelierEtqDialecte : les pièces « ETIQ: <id> : ETIQUETTE - motif »
// sont parsées par le parseur existant, casse et gras tolérés.
func TestAtelierEtqDialecte(t *testing.T) {
	cibles := []string{"mistral", "openai"}
	lignes := "ETIQ: mistral : INTEGRE - contribution structurante\nETIQ: openai : RESERVE - chiffre à éclaircir\nFIN\n"
	id, etq, motif := atelierParseEtiquette("ETIQ: mistral : INTEGRE - contribution structurante", cibles)
	if id != "mistral" || etq != "INTEGRE" || motif != "contribution structurante" {
		t.Fatalf("ETIQ conforme : reçu %q %q %q", id, etq, motif)
	}
	id, etq, _ = atelierParseEtiquette("ETIQ: openai : RESERVE - chiffre à éclaircir", cibles)
	if id != "openai" || etq != "RESERVE" {
		t.Fatalf("ETIQ reserve : reçu %q %q", id, etq)
	}
	// Casse et gras tolérés.
	id, etq, _ = atelierParseEtiquette("**ETIQ: Mistral : intégré - ok**", cibles)
	if id != "mistral" || etq != "INTEGRE" {
		t.Fatalf("casse/gras : reçu %q %q", id, etq)
	}
	// Ligne FIN et hors-grammaire : ignorées par le parseur.
	if id, _, _ = atelierParseEtiquette("FIN", cibles); id != "" {
		t.Fatalf("FIN doit être ignorée : reçu %q", id)
	}
	if id, _, _ = atelierParseEtiquette("commentaire libre hors dialecte", cibles); id != "" {
		t.Fatalf("hors grammaire doit être ignoré : reçu %q", id)
	}
	_ = lignes
}

// TestAtelierCoordLangEtqFlag : repli sans redéploiement via
// COORD_LANG_ETQ_OFF (recommandation Gemini 1).
func TestAtelierCoordLangEtqFlag(t *testing.T) {
	if !atelierCoordLangEtq() {
		t.Fatal("défaut : dialecte doit être actif")
	}
	t.Setenv("COORD_LANG_ETQ_OFF", "1")
	if atelierCoordLangEtq() {
		t.Fatal("COORD_LANG_ETQ_OFF=1 : le dialecte doit être désactivé")
	}
}
