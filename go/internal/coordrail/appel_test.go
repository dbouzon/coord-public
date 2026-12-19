// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes du contrat d'appel et reprise (SPEC-COORD-LANG-APPEL-01 §4) :
// parcours application -> application (lecture déterministe d'artefact) et
// application -> API LLM (substitut déterministe), perte de réponse après
// persistance, interruption entre effet et résultat (UNKNOWN), concurrence
// de même clé, conflit de paramètres, consultation d'état et régression INFO.
package coordrail

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"coordengine/internal/coordlang"
)

// bancAppel : coordinatrice + bus + registre d'appel + connecteur avec adaptateur d'appel.
func bancAppel(t *testing.T, secret string, svc ServiceAppel) (*Coordinatrice, map[string][]byte, *Enregistrement, *coordlang.Bus, *coordlang.RegistreAppels) {
	t.Helper()
	c, jeton, _ := banc(t, "demandeur@test")
	bus := busTest(t, secret)
	bus.InscrireProcess("coord", []string{"pilote@coord", "service@coord"})
	// un seul jeton pour les deux demandeurs (Emettre remplace la clé) :
	bus.EmettreJeton(secret, []string{"emetteur@test", "demandeur@test"}, time.Time{})
	reg, err := coordlang.OuvrirRegistreAppels(filepath.Join(t.TempDir(), "appels.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reg.Fermer() })
	e := enregistrerAvecBus(t, c, "svc-1", "api", bus, secret)
	e.Adaptateur = nil
	e.AdaptateurAppel = NouveauAdaptateurAppel(bus, reg, svc, secret)
	go func() { _ = ServirConnecteur(e) }()
	return c, jeton, e, bus, reg
}

// paquetDemande : paquet Lang DEMANDE portant la charge call.v1.
func paquetDemande(t *testing.T, demandeur, arrivee, requestID string, c coordlang.ChargeAppel) coordlang.Paquet {
	t.Helper()
	charge, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	p := coordlang.Paquet{
		ID: coordlang.NouvelID(), LangVersion: coordlang.LangVersion, Tour: 0,
		Depart: demandeur, Arrivee: arrivee, Intention: coordlang.IntentionDemande,
		Horodatage: time.Now().UTC().Format(time.RFC3339),
		Payload:    string(charge),
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Empreinte = emp
	_ = requestID
	return p
}

// appelV1 : charge call.v1 de test.
func appelV1(requestID, op string, params string) coordlang.ChargeAppel {
	return coordlang.ChargeAppel{
		Type: coordlang.TypeCallV1, RequestID: requestID, Operation: op,
		Params: json.RawMessage(params), DeadlineAt: time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
	}
}

// serviceLecture : parcours application -> application, lecture déterministe
// d'un artefact de recette.
func serviceLecture(compteur *atomic.Int64, artefacts map[string]string) ServiceAppel {
	return func(demandeur string, c coordlang.ChargeAppel) (json.RawMessage, string) {
		compteur.Add(1)
		var params struct {
			Artefact string `json:"artefact"`
		}
		if err := json.Unmarshal(c.Params, &params); err != nil || params.Artefact == "" {
			return nil, "PARAMS_INVALIDE"
		}
		contenu, ok := artefacts[params.Artefact]
		if !ok {
			return nil, "ARTEFACT_INCONNU"
		}
		return json.RawMessage(fmt.Sprintf(`{"contenu":%q}`, contenu)), ""
	}
}

// Parcours A : appel lecture, résultat SUCCEEDED, une seule exécution.
func TestAppelLectureArtefact(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, _ := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"recette-01": "contenu-fige"}))
	x := client(t, jeton["demandeur@test"], e)
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"recette-01"}`)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	reçu, rep, err := x.Appeler(p, c)
	if err != nil {
		t.Fatalf("appel : %v", err)
	}
	if reçu.Status != StatutAccepté || rep.Opcode != OpContribution {
		t.Fatalf("reçu %+v, retour opcode %#x", reçu, rep.Opcode)
	}
	var res coordlang.ChargeRésultatAppel
	if err := json.Unmarshal(rep.Payload, &res); err != nil ||
		res.Status != coordlang.AppelRéussi || res.RequestID != c.RequestID ||
		string(res.Result) != `{"contenu":"contenu-fige"}` {
		t.Fatalf("résultat inattendu : %s", rep.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("exécutions = %d, attendu 1", compteur.Load())
	}
}

// Perte de la réponse après persistance, reconnexion avec le même request_id :
// le résultat durable est restitué sans seconde exécution.
func TestAppelRepriseApresPerte(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, _ := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"recette-01": "contenu-fige"}))
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"recette-01"}`)
	// première connexion : demande envoyée, reçu lu, coupure avant le résultat
	conn, session := connecterBrut(t, jeton["demandeur@test"], e)
	p1 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	raw, err := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: session,
		SourceID: SourceInitiateur, DestID: DestinationPair, Opcode: OpDemande, Format: FormatJSON,
		Payload: mustJSON(t, p1)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	lireReçu(t, conn)                  // reçu d'admission lu
	time.Sleep(150 * time.Millisecond) // le résultat est persisté puis écrit
	conn.Close()                       // perte avant lecture du résultat
	if compteur.Load() != 1 {
		t.Fatalf("exécutions = %d après premier appel", compteur.Load())
	}
	// reconnexion, même request_id et mêmes paramètres : résultat restitué
	x := client(t, jeton["demandeur@test"], e)
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	_, rep, err := x.Appeler(p2, c)
	if err != nil {
		t.Fatalf("reprise : %v", err)
	}
	var res coordlang.ChargeRésultatAppel
	if json.Unmarshal(rep.Payload, &res) != nil || res.Status != coordlang.AppelRéussi ||
		string(res.Result) != `{"contenu":"contenu-fige"}` {
		t.Fatalf("résultat restitué inattendu : %s", rep.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("seconde exécution détectée : %d", compteur.Load())
	}
}

// Interruption entre l'effet externe et l'écriture du résultat : l'appel
// reste RUNNING, la reprise restitue UNKNOWN sans relance automatique.
func TestAppelInterruptionInconnue(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, reg := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"recette-01": "contenu-fige"}))
	e.AdaptateurAppel.ApresEffet = func() error { return errors.New("panne injectée") }
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"recette-01"}`)
	x := client(t, jeton["demandeur@test"], e)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	reçu, _, err := x.Appeler(p, c)
	if err == nil {
		t.Fatal("appel interrompu : aucune erreur côté client")
	}
	var rm *ErrRemise
	if !errors.As(err, &rm) || rm.État != RemisIncertain {
		t.Fatalf("issue attendue indéterminée, obtenu %v", err)
	}
	if reçu.Status != StatutAccepté {
		t.Fatalf("reçu d'admission attendu ACCEPTED, obtenu %+v", reçu)
	}
	if compteur.Load() != 1 {
		t.Fatalf("exécutions = %d", compteur.Load())
	}
	if ap, connu, _ := reg.Consulter("demandeur@test", c.RequestID); !connu || ap.Statut != coordlang.AppelRunning {
		t.Fatalf("registre : statut attendu RUNNING, obtenu %+v", ap)
	}
	// reprise : UNKNOWN, aucune relance
	e.AdaptateurAppel.ApresEffet = nil
	x2 := client(t, jeton["demandeur@test"], e)
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	_, rep, err := x2.Appeler(p2, c)
	if err != nil {
		t.Fatalf("reprise : %v", err)
	}
	var res coordlang.ChargeRésultatAppel
	if json.Unmarshal(rep.Payload, &res) != nil || res.Status != coordlang.AppelInconnu {
		t.Fatalf("reprise : UNKNOWN attendu, obtenu %s", rep.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("relance automatique détectée : %d exécutions", compteur.Load())
	}
}

// Deux demandes concurrentes de même clé : une seule exécution.
func TestAppelConcurrentMêmeClé(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, _ := bancAppel(t, "secret-test", func(demandeur string, c coordlang.ChargeAppel) (json.RawMessage, string) {
		compteur.Add(1)
		time.Sleep(300 * time.Millisecond) // la seconde demande arrive pendant l'exécution
		return json.RawMessage(`{"contenu":"x"}`), ""
	})
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	var wg sync.WaitGroup
	resultats := make([]coordlang.ChargeRésultatAppel, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			x, err := Connecter("127.0.0.1", "demandeur@test", jeton["demandeur@test"], ConnecteurCarte{
				Nom: e.Nom, Adresse: e.Adresse, Type: e.Type, Octet: e.Octet, Port: e.Port})
			if err != nil {
				errs[i] = err
				return
			}
			defer x.Fermer()
			p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
			_, rep, err := x.Appeler(p, c)
			errs[i] = err
			if err == nil {
				_ = json.Unmarshal(rep.Payload, &resultats[i])
			}
		}(i)
	}
	wg.Wait()
	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("demande %d : %v", i, errs[i])
		}
	}
	if compteur.Load() != 1 {
		t.Fatalf("double exécution : %d", compteur.Load())
	}
	// le gagnant a le résultat ; le perdant a l'état enregistré (SUCCEEDED ou UNKNOWN)
	vu := map[string]bool{}
	for _, r := range resultats {
		vu[r.Status] = true
	}
	if !vu[coordlang.AppelRéussi] {
		t.Fatalf("aucune demande n'a reçu le résultat : %v", vu)
	}
}

// Même clé, paramètres différents -> REQUEST_CONFLICT, sans nouvel appel.
func TestAppelConflitParamètres(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, _ := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"a": "1", "b": "2"}))
	c1 := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	x := client(t, jeton["demandeur@test"], e)
	p1 := paquetDemande(t, "demandeur@test", "service@coord", c1.RequestID, c1)
	if _, rep, err := x.Appeler(p1, c1); err != nil || rep.Opcode != OpContribution {
		t.Fatalf("premier appel : %v %#x", err, rep.Opcode)
	}
	c2 := appelV1(c1.RequestID, "lire.artefact", `{"artefact":"b"}`) // même clé, autres params
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c2.RequestID, c2)
	_, rep, err := x.Appeler(p2, c2)
	if err != nil {
		t.Fatalf("conflit : %v", err)
	}
	if rep.Opcode != OpEchec {
		t.Fatalf("REQUEST_CONFLICT attendu en ECHEC_TECHNIQUE, opcode %#x", rep.Opcode)
	}
	var echec coordlang.ChargeErreurAppel
	if json.Unmarshal(rep.Payload, &echec) != nil || echec.Code != coordlang.CodeConflitAppel ||
		echec.RequestID != c1.RequestID {
		t.Fatalf("erreur inattendue : %s", rep.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("nouvel appel exécuté malgré le conflit : %d", compteur.Load())
	}
}

// Parcours B : application -> API LLM avec substitut déterministe ; la
// reprise après perte ne réémet aucune requête vers le fournisseur.
func TestAppelParcoursLLM(t *testing.T) {
	var requêtesLLM atomic.Int64
	svc := func(demandeur string, c coordlang.ChargeAppel) (json.RawMessage, string) {
		requêtesLLM.Add(1) // une requête effectivement émise vers le fournisseur
		return json.RawMessage(`{"generation":"réponse-déterministe"}`), ""
	}
	_, jeton, e, _, _ := bancAppel(t, "secret-test", svc)
	c := appelV1(coordlang.NouvelID(), "llm.generer", `{"prompt":"bonjour"}`)
	// perte de la réponse après persistance
	conn, session := connecterBrut(t, jeton["demandeur@test"], e)
	p1 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	raw, _ := EncoderTrameTCC(TrameTCC{Sequence: 1, MessageID: 1, SessionID: session,
		SourceID: SourceInitiateur, DestID: DestinationPair, Opcode: OpDemande, Format: FormatJSON,
		Payload: mustJSON(t, p1)})
	if _, err := conn.Write(raw); err != nil {
		t.Fatal(err)
	}
	lireReçu(t, conn)
	time.Sleep(150 * time.Millisecond)
	conn.Close()
	if requêtesLLM.Load() != 1 {
		t.Fatalf("requêtes LLM = %d", requêtesLLM.Load())
	}
	// reconnexion : résultat restitué, aucune nouvelle requête
	x := client(t, jeton["demandeur@test"], e)
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	_, rep, err := x.Appeler(p2, c)
	if err != nil {
		t.Fatalf("reprise LLM : %v", err)
	}
	var res coordlang.ChargeRésultatAppel
	if json.Unmarshal(rep.Payload, &res) != nil || res.Status != coordlang.AppelRéussi ||
		string(res.Result) != `{"generation":"réponse-déterministe"}` {
		t.Fatalf("résultat LLM inattendu : %s", rep.Payload)
	}
	if requêtesLLM.Load() != 1 {
		t.Fatalf("requête LLM réémise : %d", requêtesLLM.Load())
	}
}

// Consultation d'état (INFO + call.state.v1) dans le sens retour, et
// régression du jalon 1 (INFO -> reçu d'admission seul).
func TestAppelConsultationEtRegressionInfo(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, _ := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"a": "1"}))
	x := client(t, jeton["demandeur@test"], e)
	// régression jalon 1 : paquet INFO simple -> reçu d'admission
	pInfo := paquetInfo(t, coordlang.NouvelID(), "regression")
	pInfo.Intention = coordlang.IntentionInfo
	remp, _ := coordlang.EmpreinteJCS(pInfo)
	pInfo.Empreinte = remp
	r, err := x.EnvoyerInfo(pInfo)
	if err != nil || r.Status != StatutAccepté || r.Type != TypeAdmission {
		t.Fatalf("régression INFO : %v %+v", err, r)
	}
	// appel de référence
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	if _, _, err := x.Appeler(p, c); err != nil {
		t.Fatal(err)
	}
	// consultation d'état par INFO (empreinte calculée sur la charge finale)
	pq := paquetInfo(t, coordlang.NouvelID(), "")
	pq.Depart, pq.Arrivee = "demandeur@test", "service@coord"
	pq.Intention = coordlang.IntentionInfo
	chargeEtat, _ := json.Marshal(coordlang.ChargeÉtatAppel{Type: coordlang.TypeCallStateV1, RequestID: c.RequestID})
	pq.Payload = string(chargeEtat)
	emp, _ := coordlang.EmpreinteJCS(pq)
	pq.Empreinte = emp
	_, etat, err := x.ConsulterÉtat(pq, c.RequestID)
	if err != nil {
		t.Fatalf("consultation : %v", err)
	}
	if etat.Status != coordlang.AppelRéussi || etat.RequestID != c.RequestID {
		t.Fatalf("état inattendu : %+v", etat)
	}
}

// Écart 1 : un paquet rejeté par l'admission ne déclenche aucune exécution.
func TestAppelRejetéSansExécution(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, reg := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"a": "1"}))
	x := client(t, jeton["demandeur@test"], e)
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	p.Empreinte = "sha256-jcs:fausse" // paquet identifiable mais rejeté (empreinte invalide)
	reçu, _, err := x.Appeler(p, c)
	if err != nil {
		t.Fatalf("appel rejeté : %v", err)
	}
	if reçu.Status != StatutRejeté || reçu.Code == "" {
		t.Fatalf("reçu attendu REJECTED avec code, obtenu %+v", reçu)
	}
	if compteur.Load() != 0 {
		t.Fatalf("exécution déclenchée malgré le rejet : %d", compteur.Load())
	}
	if ap, connu, _ := reg.Consulter("demandeur@test", c.RequestID); connu {
		t.Fatalf("appel rejeté inscrit au registre : %+v", ap)
	}
}

// Écart 2 : panne de persistance du résultat terminal -> aucune trame retour,
// issue indéterminée côté client, et UNKNOWN à la reprise sans relance.
func TestAppelPannePersistance(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, reg := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"a": "1"}))
	reg.PanneTerminer = true // panne SQLite injectée sur Terminer
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	x := client(t, jeton["demandeur@test"], e)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	reçu, _, err := x.Appeler(p, c)
	if err == nil {
		t.Fatal("panne de persistance : un résultat a été envoyé sans persistance")
	}
	var rm *ErrRemise
	if !errors.As(err, &rm) || rm.État != RemisIncertain {
		t.Fatalf("issue attendue indéterminée, obtenu %v", err)
	}
	if reçu.Status != StatutAccepté {
		t.Fatalf("admission attendue ACCEPTED, obtenu %+v", reçu)
	}
	if compteur.Load() != 1 {
		t.Fatalf("exécutions = %d", compteur.Load())
	}
	// reprise après panne : UNKNOWN, aucune relance automatique
	reg.PanneTerminer = false
	x2 := client(t, jeton["demandeur@test"], e)
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	_, rep, err := x2.Appeler(p2, c)
	if err != nil {
		t.Fatalf("reprise : %v", err)
	}
	var res coordlang.ChargeRésultatAppel
	if json.Unmarshal(rep.Payload, &res) != nil || res.Status != coordlang.AppelInconnu {
		t.Fatalf("reprise : UNKNOWN attendu, obtenu %s", rep.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("relance après panne de persistance : %d exécutions", compteur.Load())
	}
}

// Écart 3 : deux appels concurrents sur la MÊME Connexion ne se mélangent pas.
func TestAppelConcurrentMêmeConnexion(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, _ := bancAppel(t, "secret-test", func(demandeur string, c coordlang.ChargeAppel) (json.RawMessage, string) {
		compteur.Add(1)
		time.Sleep(100 * time.Millisecond)
		var params struct {
			Artefact string `json:"artefact"`
		}
		_ = json.Unmarshal(c.Params, &params)
		return json.RawMessage(fmt.Sprintf(`{"contenu":%q}`, params.Artefact)), ""
	})
	x := client(t, jeton["demandeur@test"], e)
	cles := []string{coordlang.NouvelID(), coordlang.NouvelID()}
	var wg sync.WaitGroup
	resultats := make([]coordlang.ChargeRésultatAppel, 2)
	errs := make([]error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := appelV1(cles[i], "lire.artefact", fmt.Sprintf(`{"artefact":"a%d"}`, i))
			p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
			_, rep, err := x.Appeler(p, c)
			errs[i] = err
			if err == nil {
				if json.Unmarshal(rep.Payload, &resultats[i]) != nil {
					errs[i] = errors.New("payload illisible")
				}
			}
		}(i)
	}
	wg.Wait()
	for i := range errs {
		if errs[i] != nil {
			t.Fatalf("appel %d : %v", i, errs[i])
		}
		if resultats[i].RequestID != cles[i] {
			t.Fatalf("mélange de réponses : appel %s a reçu request_id %s", cles[i], resultats[i].RequestID)
		}
		if resultats[i].Status != coordlang.AppelRéussi ||
			string(resultats[i].Result) != fmt.Sprintf(`{"contenu":"a%d"}`, i) {
			t.Fatalf("résultat %d inattendu : %s", i, resultats[i].Result)
		}
	}
	if compteur.Load() != 2 {
		t.Fatalf("exécutions = %d, attendu 2", compteur.Load())
	}
}

// Écart 4 : après purge d'une clé, une nouvelle DEMANDE portant le même
// request_id ne recrée pas la ligne et ne réexécute rien (UNKNOWN).
func TestAppelPurgePasDeRéexécution(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, reg := bancAppel(t, "secret-test",
		serviceLecture(&compteur, map[string]string{"a": "1", "b": "2"}))
	reg.Retention = time.Second
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	x := client(t, jeton["demandeur@test"], e)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	if _, _, err := x.Appeler(p, c); err != nil {
		t.Fatal(err)
	}
	if compteur.Load() != 1 {
		t.Fatalf("exécutions = %d", compteur.Load())
	}
	time.Sleep(1600 * time.Millisecond) // dépassement de la rétention
	n, err := reg.Purger(time.Now())
	if err != nil || n != 1 {
		t.Fatalf("purge : n=%d err=%v", n, err)
	}
	if _, connu, _ := reg.Consulter("demandeur@test", c.RequestID); connu {
		t.Fatal("clé encore active après purge")
	}
	// reconnexion avec la même clé et la même empreinte -> UNKNOWN, pas d'exécution
	x2 := client(t, jeton["demandeur@test"], e)
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	_, rep, err := x2.Appeler(p2, c)
	if err != nil {
		t.Fatalf("reprise après purge : %v", err)
	}
	var res coordlang.ChargeRésultatAppel
	if json.Unmarshal(rep.Payload, &res) != nil || res.Status != coordlang.AppelInconnu {
		t.Fatalf("clé purgée : UNKNOWN attendu, obtenu %s", rep.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("réexécution après purge : %d", compteur.Load())
	}
	// même clé purgée, paramètres différents -> REQUEST_CONFLICT, toujours pas d'exécution
	c3 := appelV1(c.RequestID, "lire.artefact", `{"artefact":"b"}`)
	p3 := paquetDemande(t, "demandeur@test", "service@coord", c3.RequestID, c3)
	_, rep3, err := x2.Appeler(p3, c3)
	if err != nil {
		t.Fatalf("conflit après purge : %v", err)
	}
	var echec coordlang.ChargeErreurAppel
	if rep3.Opcode != OpEchec || json.Unmarshal(rep3.Payload, &echec) != nil || echec.Code != coordlang.CodeConflitAppel {
		t.Fatalf("conflit après purge : opcode %#x payload %s", rep3.Opcode, rep3.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("exécution après purge+conflit : %d", compteur.Load())
	}
}

// Écart 2 (niveau adaptateur) : une purge pendant l'effet externe ne touche
// pas l'appel en cours (RUNNING protégé) — le résultat est persisté puis
// restitué à la reconnexion, sans seconde exécution.
func TestAppelPurgePendantExecution(t *testing.T) {
	var compteur atomic.Int64
	_, jeton, e, _, reg := bancAppel(t, "secret-test", func(demandeur string, c coordlang.ChargeAppel) (json.RawMessage, string) {
		compteur.Add(1)
		time.Sleep(600 * time.Millisecond) // effet externe en cours pendant la purge
		return json.RawMessage(`{"contenu":"x"}`), ""
	})
	reg.Retention = 300 * time.Millisecond
	c := appelV1(coordlang.NouvelID(), "lire.artefact", `{"artefact":"a"}`)
	x := client(t, jeton["demandeur@test"], e)
	p := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	go func() {
		time.Sleep(400 * time.Millisecond) // pendant l'exécution
		_, _ = reg.Purger(time.Now())
	}()
	_, rep, err := x.Appeler(p, c)
	if err != nil {
		t.Fatalf("appel : %v", err)
	}
	var res coordlang.ChargeRésultatAppel
	if rep.Opcode != OpContribution || json.Unmarshal(rep.Payload, &res) != nil || res.Status != coordlang.AppelRéussi {
		t.Fatalf("résultat attendu SUCCEEDED malgré la purge concurrente : opcode %#x payload %s", rep.Opcode, rep.Payload)
	}
	// reconnexion : le résultat terminal est récupérable (ligne non purgée)
	x2 := client(t, jeton["demandeur@test"], e)
	p2 := paquetDemande(t, "demandeur@test", "service@coord", c.RequestID, c)
	_, rep2, err := x2.Appeler(p2, c)
	if err != nil {
		t.Fatalf("reprise : %v", err)
	}
	var res2 coordlang.ChargeRésultatAppel
	if json.Unmarshal(rep2.Payload, &res2) != nil || res2.Status != coordlang.AppelRéussi {
		t.Fatalf("reprise : SUCCEEDED persisté attendu, obtenu %s", rep2.Payload)
	}
	if compteur.Load() != 1 {
		t.Fatalf("exécutions = %d", compteur.Load())
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

var _ = net.JoinHostPort // net importé pour connecteurs bruts si besoin

// Non-régression A_CORRIGER (#171) : un retour d'appel à l'enveloppe valide
// mais à la charge JSON invalide ne consomme pas la séquence et ferme la
// connexion (fail-closed, aucun état ne survit au rejet).
func TestRetourJSONInvalideFermeEtNeConsommePas(t *testing.T) {
	cSrv, cCli := net.Pipe()
	session := bytes.Repeat([]byte{0x01}, 16)
	x := &Connexion{conn: cCli, session: session, seq: 2, seqReçu: 2, msgID: 2}
	raw, err := EncoderTrameTCC(TrameTCC{
		Sequence: 2, MessageID: 1, SessionID: session,
		SourceID: SourceConnecteur, DestID: DestinationPair,
		Opcode: OpContribution, Format: FormatJSON,
		Payload: []byte(`pas-du-json`),
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = cSrv.Write(raw)
		_ = cSrv.Close()
	}()
	if _, err := x.lireRetourAppelVerrouillé("req-1"); err == nil {
		t.Fatal("retour JSON invalide accepté à tort")
	}
	if x.seqReçu != 2 {
		t.Fatalf("séquence consommée après rejet : %d", x.seqReçu)
	}
	// connexion fermée par le rejet : tout échange ultérieur échoue
	if _, _, err := LireTrameTCC(x.conn); err == nil {
		t.Fatal("connexion encore ouverte après rejet")
	}
}
