// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"coordengine/internal/maieutique"
)

// ordreTemoinChat : le même ordre témoin que main_test.go (fixture
// existante, réutilisée tel quel).
func ordreTemoinChat() map[string]any {
	return map[string]any{
		"identification":     map[string]string{"mission": "M-TEMOIN-01", "version": "v1", "protocole": "COORD v1.5"},
		"etat_des_lieux":     "Coord v1.5 opérationnelle.",
		"sources":            []map[string]string{{"ref": "issue dbouzon/osnias-clearing#42 version 1.4"}},
		"objectif":           "Qualifier la mission témoin de recette maïeutique",
		"etapes":             []map[string]string{{"nom": "T1", "controle_intermediaire": "inventaire vérifié"}, {"nom": "T2", "controle_intermediaire": ""}},
		"limites":            []string{"0 EUR"},
		"liberte_execution":  "Libre.",
		"livrable":           "Rapport de recette maïeutique complet et signé",
		"criteres_reception": []string{"scénarios vérifiés"},
		"application_coord":  "Protocole COORD v1.5.",
	}
}

// chatProjet : projet + sources déclarés, prêt pour le flux chat.
func chatProjet(t *testing.T, s *service, id string) {
	t.Helper()
	code, m := appel(t, s, "POST", "/projets", map[string]string{
		"id": id, "intention": "Je veux définir ma mission en chat avec le directeur"})
	if code != http.StatusCreated {
		t.Fatalf("création : %d %+v", code, m)
	}
	code, m = appel(t, s, "POST", "/projets/"+id+"/sources", map[string]any{
		"sources": []string{"issue dbouzon/osnias-clearing#42 version 1.4"}})
	if code != http.StatusOK {
		t.Fatalf("sources : %d %+v", code, m)
	}
}

// TestChatParcoursComplet (recette R1..R5, R8) : ouverture, question du
// directeur, synthèse versionnée, validation pilote (chaîne réelle
// qualifier→valider→publier→transmettre), exécution bidirectionnelle
// avec le rédacteur, fil paginé, clôture.
func TestChatParcoursComplet(t *testing.T) {
	s, f := serviceTest(t)
	f.ajouter(
		`{"action":"QUESTION","contenu":"Quel livrable précis attendez-vous ?"}`,
	)
	chatProjet(t, s, "chat01")
	// Ouverture du flux chat (binôme réel, registre validé).
	code, m := appel(t, s, "POST", "/projets/chat01/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture chat : %d %+v", code, m)
	}
	if m["etat"] != chatEtatDefinition {
		t.Fatalf("état attendu EN_DEFINITION : %+v", m)
	}
	// Double ouverture : 409 OPERATION_DEJA_EFFECTUEE.
	code, m = appel(t, s, "POST", "/projets/chat01/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusConflict || m["code"] != maieutique.CodeOperationDejaFait {
		t.Fatalf("double ouverture : %d %+v", code, m)
	}
	// Message du pilote → le directeur QUESTIONNE (rail réel TourDirecteur).
	code, m = appel(t, s, "POST", "/projets/chat01/chat/messages", map[string]string{
		"texte": "Je veux un rapport de recette", "destinataire": "DIRECTEUR"})
	if code != http.StatusOK {
		t.Fatalf("message 1 : %d %+v", code, m)
	}
	msgs := m["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("le fil doit porter PILOTE + DIRECTEUR : %+v", msgs)
	}
	// Synthèse soumise (validation déterministe + critique sémantique
	// réelles) → version 1. Le factice enchaîne le VERDICT.
	f.ajouter(`{"action":"VERDICT","verdict":"PLAN_ACCEPTE","points_detail":[{"severite":"RESERVE_NON_BLOQUANTE","texte":"ok"}]}`)
	code, m = appel(t, s, "POST", "/projets/chat01/chat/synthese", ordreTemoinChat())
	if code != http.StatusOK {
		t.Fatalf("synthèse : %d %+v", code, m)
	}
	etat := m["etat"].(map[string]any)
	if etat["version_synthese"] != float64(1) {
		t.Fatalf("version synthèse attendue 1 : %+v", etat)
	}
	// Validation pilote ancrée à la version 1 → chaîne réelle complète
	// (qualifier, valider, publier, transmettre) → EN_EXECUTION.
	code, m = appel(t, s, "POST", "/projets/chat01/chat/valider", map[string]any{"version": 1})
	if code != http.StatusOK {
		t.Fatalf("validation : %d %+v", code, m)
	}
	etat = m["etat"].(map[string]any)
	if etat["etat"] != chatEtatExecution || etat["validee"] != true {
		t.Fatalf("EN_EXECUTION attendue : %+v", etat)
	}
	// La mission fille existe (transmission réelle).
	code, m = appel(t, s, "GET", "/projets/chat01/fille", nil)
	if code != http.StatusOK || m["issue"] != "MAIEUTIQUE-TEMOIN-01" {
		t.Fatalf("mission fille : %d %+v", code, m)
	}
	// Exécution bidirectionnelle : message au RÉDACTEUR (adaptateur réel,
	// réponses complètes, R5).
	code, m = appel(t, s, "POST", "/projets/chat01/chat/messages", map[string]string{
		"texte": "Où en êtes-vous ?", "destinataire": "REDACTEUR"})
	if code != http.StatusOK {
		t.Fatalf("message rédacteur : %d %+v", code, m)
	}
	msgs = m["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("pilote + rédacteur attendus : %+v", msgs)
	}
	rep := msgs[1].(map[string]any)
	if rep["auteur"] != "REDACTEUR" || rep["texte"] == "" {
		t.Fatalf("réponse du rédacteur attendue : %+v", rep)
	}
	// Question au directeur À LA DEMANDE en exécution (R5) : appel direct
	// par le même mécanisme d'adaptateur (réponse texte complète).
	f.ajouter("Avis du directeur : l'avancement est conforme, poursuivez.")
	code, m = appel(t, s, "POST", "/projets/chat01/chat/messages", map[string]string{
		"texte": "Un avis sur l'avancement ?", "destinataire": "DIRECTEUR"})
	if code != http.StatusOK {
		t.Fatalf("message directeur en exécution : %d %+v", code, m)
	}
	// Curseur stable : lecture du fil complet puis incrémentale (R8).
	code, m = appel(t, s, "GET", "/projets/chat01/chat/messages", nil)
	if code != http.StatusOK {
		t.Fatalf("lecture fil : %d", code)
	}
	fil := m["messages"].([]any)
	if len(fil) != 9 {
		t.Fatalf("9 entrées attendues dans le fil : %d %+v", len(fil), fil)
	}
	dernier := int(m["curseur"].(float64))
	code, m = appel(t, s, "GET", "/projets/chat01/chat/messages?curseur="+fmt.Sprint(dernier), nil)
	if code != http.StatusOK {
		t.Fatalf("lecture incrémentale : %d", code)
	}
	if restants := m["messages"].([]any); len(restants) != 0 {
		t.Fatalf("curseur au bout : aucune nouvelle entrée attendue : %+v", restants)
	}
	// Clôture : confirmation exigée, puis CLOTUREE, fil consultable.
	code, m = appel(t, s, "POST", "/projets/chat01/chat/fermer", map[string]any{"confirmation": false})
	if code != http.StatusBadRequest || m["code"] != maieutique.CodeJetonPiloteAbsent {
		t.Fatalf("clôture sans confirmation : %d %+v", code, m)
	}
	code, m = appel(t, s, "POST", "/projets/chat01/chat/fermer", map[string]any{"confirmation": true})
	if code != http.StatusOK || m["etat"].(map[string]any)["etat"] != chatEtatCloturee {
		t.Fatalf("clôture : %d %+v", code, m)
	}
	code, m = appel(t, s, "GET", "/projets/chat01/chat/messages", nil)
	if code != http.StatusOK {
		t.Fatalf("fil après clôture : %d", code)
	}
	code, m = appel(t, s, "POST", "/projets/chat01/chat/messages", map[string]string{"texte": "encore", "destinataire": "REDACTEUR"})
	if code != http.StatusConflict || m["code"] != maieutique.CodeActionInterdit {
		t.Fatalf("message après clôture : %d %+v", code, m)
	}
}

func jsonInt(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// TestChatPropositionOrdreTour (R1) : la synthèse peut venir du tour du
// directeur lui-même (PROPOSITION_ORDRE) : versionnée automatiquement.
func TestChatPropositionOrdreTour(t *testing.T) {
	s, f := serviceTest(t)
	ordre, _ := json.Marshal(ordreTemoinChat())
	f.ajouter(
		`{"action":"QUESTION","contenu":"Précisez le livrable."}`,
		`{"action":"PROPOSITION_ORDRE","ordre":`+string(ordre)+`}`,
		`{"action":"VERDICT","verdict":"PLAN_ACCEPTE","points_detail":[{"severite":"RESERVE_NON_BLOQUANTE","texte":"ok"}]}`,
	)
	chatProjet(t, s, "chat02")
	code, m := appel(t, s, "POST", "/projets/chat02/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d %+v", code, m)
	}
	code, _ = appel(t, s, "POST", "/projets/chat02/chat/messages", map[string]string{"texte": "bonjour", "destinataire": "DIRECTEUR"})
	if code != http.StatusOK {
		t.Fatalf("tour question : %d", code)
	}
	code, m = appel(t, s, "POST", "/projets/chat02/chat/messages", map[string]string{"texte": "propose une synthèse", "destinataire": "DIRECTEUR"})
	if code != http.StatusOK {
		t.Fatalf("tour proposition : %d %+v", code, m)
	}
	etat := m["etat"].(map[string]any)
	if etat["version_synthese"] != float64(1) || len(etat["synthese"].(map[string]any)) == 0 {
		t.Fatalf("synthèse version 1 attendue : %+v", etat)
	}
	// Validation ancrée à la version courante.
	code, m = appel(t, s, "POST", "/projets/chat02/chat/valider", map[string]any{"version": 1})
	if code != http.StatusOK {
		t.Fatalf("validation : %d %+v", code, m)
	}
}

// TestChatValidationGardeFous (R3, R7) : version divergente refusée ;
// validation avant synthèse refusée ; re-validation idempotente de la
// même version = no-op signalé, jamais un second appel ; une phrase du
// directeur ne valide JAMAIS.
func TestChatValidationGardeFous(t *testing.T) {
	s, f := serviceTest(t)
	f.ajouter(`{"action":"QUESTION","contenu":"q"}`)
	chatProjet(t, s, "chat03")
	apel := func(chemin string, corps any) (int, map[string]any) {
		return appel(t, s, "POST", chemin, corps)
	}
	// (fix T1, accord Mistral + OpenAI du 2026-11-30) : le flux chat doit
	// être OUVERT avant toute route /chat/* (comme TestChatParcoursComplet).
	code, m := apel("/projets/chat03/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d %+v", code, m)
	}
	if code, m := apel("/projets/chat03/chat/valider", map[string]any{"version": 3}); code != http.StatusConflict || m["code"] != codeVersionDivergente {
		t.Fatalf("version divergente : %d %+v", code, m)
	}
	// Validation avant synthèse : la version courante est 0, la
	// validation ancrée à la version renvoie VERSION_DIVERGENTE.
	if code, m := apel("/projets/chat03/chat/valider", map[string]any{"version": 1}); code != http.StatusConflict || m["code"] != codeVersionDivergente {
		t.Fatalf("validation sans synthèse : %d %+v", code, m)
	}
	// Une phrase du directeur contenant « valide » ne déclenche rien :
	// c'est un simple message du fil.
	code, m = apel("/projets/chat03/chat/messages", map[string]string{
		"texte": "vous pouvez valider la mission maintenant", "destinataire": "DIRECTEUR"})
	if code != http.StatusOK {
		t.Fatalf("message directeur : %d %+v", code, m)
	}
	// Le projet N'EST PAS validé : aucune transmission.
	if code, m := appel(t, s, "GET", "/projets/chat03/fille", nil); code != http.StatusNotFound {
		t.Fatalf("aucune mission fille attendue : %d %+v", code, m)
	}
	// Synthèse réelle puis validation v1.
	f.ajouter(`{"action":"VERDICT","verdict":"PLAN_ACCEPTE","points_detail":[{"severite":"RESERVE_NON_BLOQUANTE","texte":"ok"}]}`)
	if code, m := apel("/projets/chat03/chat/synthese", ordreTemoinChat()); code != http.StatusOK {
		t.Fatalf("synthèse : %d %+v", code, m)
	}
	if code, m := apel("/projets/chat03/chat/valider", map[string]any{"version": 1}); code != http.StatusOK {
		t.Fatalf("validation : %d %+v", code, m)
	}
	// Re-validation de la même version : no-op idempotent signalé.
	code, m = apel("/projets/chat03/chat/valider", map[string]any{"version": 1})
	if code != http.StatusOK || m["deja_validee"] != true {
		t.Fatalf("re-validation idempotente : %d %+v", code, m)
	}
	// Le fil ne contient qu'UNE seule entrée de transmission.
	code, m = appel(t, s, "GET", "/projets/chat03/chat/messages", nil)
	if code != http.StatusOK {
		t.Fatalf("fil : %d", code)
	}
	transmissions := 0
	for _, e := range m["messages"].([]any) {
		msg := e.(map[string]any)
		if msg["auteur"] == "SYSTEME" && strings.Contains(msg["texte"].(string), "transmise au rédacteur") {
			transmissions++
		}
	}
	if transmissions != 1 {
		t.Fatalf("exactement une transmission attendue : %d", transmissions)
	}
}

// TestChatFluxIncoherent (matrice §3.6) : mission chat → route historique
// 409 FLUX_INCOHERENT ; mission historique → route chat 404 CHAT_ABSENT.
func TestChatFluxIncoherent(t *testing.T) {
	s, f := serviceTest(t)
	f.ajouter(`{"action":"QUESTION","contenu":"q"}`)
	chatProjet(t, s, "chat04")
	code, _ := appel(t, s, "POST", "/projets/chat04/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d", code)
	}
	for _, route := range []string{
		"/projets/chat04/dialogue", "/projets/chat04/tour", "/projets/chat04/ordre",
		"/projets/chat04/qualifier", "/projets/chat04/valider", "/projets/chat04/publier",
		"/projets/chat04/transmettre", "/projets/chat04/relancer", "/projets/chat04/rectifier",
		"/projets/chat04/abandonner", "/projets/chat04/invalider", "/projets/chat04/retour-dialogue",
		"/projets/chat04/devis", "/projets/chat04/accord-devis",
	} {
		code, m := appel(t, s, "POST", route, map[string]string{"directeur": "directeur-factice", "executant": "exec-factice"})
		if code != http.StatusConflict || m["code"] != codeFluxIncoherent {
			t.Fatalf("%s : 409 FLUX_INCOHERENT attendu : %d %+v", route, code, m)
		}
	}
	// Mission HISTORIQUE : routes chat refusées (404 CHAT_ABSENT), la
	// chaîne historique reste intacte.
	chatProjet(t, s, "hist04")
	code, m := appel(t, s, "POST", "/projets/hist04/chat/messages", map[string]string{"texte": "x", "destinataire": "DIRECTEUR"})
	if code != http.StatusNotFound || m["code"] != codeChatAbsent {
		t.Fatalf("mission historique : 404 CHAT_ABSENT attendu : %d %+v", code, m)
	}
	code, m = appel(t, s, "POST", "/projets/hist04/dialogue", map[string]string{
		"directeur": "directeur-factice", "executant": "exec-factice"})
	if code != http.StatusOK {
		t.Fatalf("chaîne historique intacte : %d %+v", code, m)
	}
}

// TestChatContinuerDialogue (§4.2) : après une synthèse, le pilote peut
// continuer le chat (retour au dialogue explicite), la proposition
// reste dans l'historique et une nouvelle proposition incrémente la
// version ; un message directeur direct depuis ORDRE_PROPOSE est refusé
// avec la consigne (valider ou continuer), jamais un retour silencieux.
func TestChatContinuerDialogue(t *testing.T) {
	s, f := serviceTest(t)
	// (fix T1, accord Mistral + OpenAI du 2026-11-30) : aucune QUESTION
	// initiale : le premier consommateur du factice est /chat/synthese,
	// qui exige un VERDICT.
	chatProjet(t, s, "chat05")
	code, _ := appel(t, s, "POST", "/projets/chat05/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d", code)
	}
	f.ajouter(`{"action":"VERDICT","verdict":"PLAN_ACCEPTE","points_detail":[{"severite":"RESERVE_NON_BLOQUANTE","texte":"ok"}]}`)
	code, m := appel(t, s, "POST", "/projets/chat05/chat/synthese", ordreTemoinChat())
	if code != http.StatusOK {
		t.Fatalf("synthèse v1 : %d %+v", code, m)
	}
	// Projet en ORDRE_PROPOSE : un message directeur direct est refusé
	// avec la consigne explicite.
	code, m = appel(t, s, "POST", "/projets/chat05/chat/messages", map[string]string{"texte": "encore", "destinataire": "DIRECTEUR"})
	if code != http.StatusConflict || m["code"] != maieutique.CodeActionInterdit {
		t.Fatalf("message depuis ORDRE_PROPOSE : %d %+v", code, m)
	}
	// Continuer : RetourDialogue réel → le dialogue reprend.
	code, m = appel(t, s, "POST", "/projets/chat05/chat/continuer", map[string]string{"motif": "à préciser"})
	if code != http.StatusOK {
		t.Fatalf("continuer : %d %+v", code, m)
	}
	// Nouvelle proposition → version 2, la v1 reste dans l'historique.
	f.ajouter(`{"action":"VERDICT","verdict":"PLAN_ACCEPTE","points_detail":[{"severite":"RESERVE_NON_BLOQUANTE","texte":"ok"}]}`)
	code, m = appel(t, s, "POST", "/projets/chat05/chat/synthese", ordreTemoinChat())
	if code != http.StatusOK {
		t.Fatalf("synthèse v2 : %d %+v", code, m)
	}
	if m["etat"].(map[string]any)["version_synthese"] != float64(2) {
		t.Fatalf("version 2 attendue : %+v", m["etat"])
	}
	// La validation exige la version COURANTE (2), pas l'ancienne (1).
	code, m = appel(t, s, "POST", "/projets/chat05/chat/valider", map[string]any{"version": 1})
	if code != http.StatusConflict || m["code"] != codeVersionDivergente {
		t.Fatalf("ancienne version refusée : %d %+v", code, m)
	}
	code, m = appel(t, s, "POST", "/projets/chat05/chat/valider", map[string]any{"version": 2})
	if code != http.StatusOK {
		t.Fatalf("validation v2 : %d %+v", code, m)
	}
}

// TestChatDestinataireRefuse (§5 ; v0.6 T-A/T-B) : en EN_DEFINITION le
// directeur répond par défaut ET le rédacteur est joignable sur
// sollicitation explicite (discussion commune à trois rôles, sans
// privilège : sa réponse est une entrée du fil, jamais un état).
// Les destinataires inconnus restent refusés, le message vide aussi.
func TestChatDestinataireRefuse(t *testing.T) {
	s, f := serviceTest(t)
	f.ajouter(`{"action":"QUESTION","contenu":"q"}`)
	chatProjet(t, s, "chat06")
	code, _ := appel(t, s, "POST", "/projets/chat06/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d", code)
	}
	// T-A : rédacteur sollicité en définition → réponse dans le fil.
	code, m := appel(t, s, "POST", "/projets/chat06/chat/messages", map[string]string{"texte": "salut", "destinataire": "REDACTEUR"})
	if code != http.StatusOK {
		t.Fatalf("rédacteur en définition (v0.6 T-A) : %d %+v", code, m)
	}
	fil := m["messages"].([]any)
	if len(fil) != 2 {
		t.Fatalf("T-A : PILOTE + REDACTEUR attendus : %+v", fil)
	}
	rep := fil[1].(map[string]any)
	if rep["auteur"] != "REDACTEUR" || rep["statut"] != "RECU" || rep["texte"] == "" {
		t.Fatalf("T-A : réponse du rédacteur attendue : %+v", rep)
	}
	// La sollicitation du rédacteur ne change AUCUN état : toujours en
	// définition, aucune synthèse, aucune validation.
	if et := m["etat"].(map[string]any); et["etat"] != chatEtatDefinition || fmt.Sprint(et["version_synthese"]) != "0" || et["validee"] != false {
		t.Fatalf("T-A : aucun état ne doit bouger : %+v", et)
	}
	// Destinataire inconnu : refusé (garde inchangée).
	code, m = appel(t, s, "POST", "/projets/chat06/chat/messages", map[string]string{"texte": "salut", "destinataire": "INCONNU"})
	if code != http.StatusConflict || m["code"] != codeDestinataireRefuse {
		t.Fatalf("destinataire inconnu : %d %+v", code, m)
	}
	code, m = appel(t, s, "POST", "/projets/chat06/chat/messages", map[string]string{"texte": ""})
	if code != http.StatusBadRequest || m["code"] != codeMessageVide {
		t.Fatalf("message vide : %d %+v", code, m)
	}
}

// TestChatRedacteurDefinitionSansPrivilege (v0.6 T-E) : après une
// sollicitation du rédacteur en définition, aucune validation n'existe ;
// un rédacteur qui « valide » dans son texte n'a aucun effet : POST
// /chat/valider sans version de synthèse reste refusé (fail-closed
// SEC-01 : seule l'action pilote ancrée à une version valide).
func TestChatRedacteurDefinitionSansPrivilege(t *testing.T) {
	s, f := serviceTest(t)
	f.ajouter(`{"action":"QUESTION","contenu":"q"}`)
	chatProjet(t, s, "chat08")
	code, _ := appel(t, s, "POST", "/projets/chat08/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d", code)
	}
	code, _ = appel(t, s, "POST", "/projets/chat08/chat/messages", map[string]string{"texte": "je valide la mission", "destinataire": "REDACTEUR"})
	if code != http.StatusOK {
		t.Fatalf("sollicitation rédacteur : %d", code)
	}
	// Aucune synthèse n'a été proposée : la validation pilote est
	// refusée (aucune version à ancrer), la mission n'est pas validée.
	code, m := appel(t, s, "POST", "/projets/chat08/chat/valider", map[string]any{"version": 1})
	if code == http.StatusOK {
		t.Fatalf("T-E : une validation sans synthèse proposée ne doit jamais passer : %+v", m)
	}
	code, m = appel(t, s, "GET", "/projets/chat08/chat/messages", nil)
	et := m["etat"].(map[string]any)
	if et["validee"] != false || et["etat"] != chatEtatDefinition {
		t.Fatalf("T-E : la mission doit rester non validée en définition : %+v", et)
	}
}

// TestChatErreurVisible (R6) : indisponibilité du directeur → entrée
// SYSTEME statut ERREUR dans le fil, échec structuré, aucune exécution
// partielle silencieuse.
func TestChatErreurVisible(t *testing.T) {
	s, f := serviceTest(t)
	f.ajouter() // file vide : le factice répond 500 → indisponibilité
	chatProjet(t, s, "chat07")
	code, _ := appel(t, s, "POST", "/projets/chat07/chat/ouvrir", map[string]string{
		"directeur": "directeur-factice", "redacteur": "exec-factice"})
	if code != http.StatusCreated {
		t.Fatalf("ouverture : %d", code)
	}
	code, m := appel(t, s, "POST", "/projets/chat07/chat/messages", map[string]string{"texte": "bonjour", "destinataire": "DIRECTEUR"})
	if code != http.StatusBadGateway {
		t.Fatalf("échec directeur attendu : %d %+v", code, m)
	}
	code, m = appel(t, s, "GET", "/projets/chat07/chat/messages", nil)
	if code != http.StatusOK {
		t.Fatalf("fil : %d", code)
	}
	fil := m["messages"].([]any)
	// (fix T1, accord Mistral + OpenAI du 2026-11-30) : le fil contient
	// l'entrée SYSTEME d'ouverture en plus de PILOTE + SYSTEME/ERREUR.
	if len(fil) != 3 {
		t.Fatalf("OUVERTURE + PILOTE + SYSTEME attendus : %+v", fil)
	}
	sys := fil[2].(map[string]any)
	if sys["auteur"] != "SYSTEME" || sys["statut"] != "ERREUR" || sys["texte"] == "" {
		t.Fatalf("entrée d'erreur motivée attendue : %+v", sys)
	}
}