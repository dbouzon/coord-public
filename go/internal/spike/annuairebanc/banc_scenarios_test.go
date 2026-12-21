// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package annuairebanc

import (
	"encoding/binary"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"coordengine/internal/annuaire"
	"coordengine/internal/coordrail"
)

// ---------------------------------------------------------------- cycles complets

// TestBancLangCycleComplet : HELLO/découverte, announce (effet registre),
// connection.request/release idempotente, ACK, le tout sur le listener
// HTTP réel du bus (TCP loopback), réponse corrélée par request_id.
func TestBancLangCycleComplet(t *testing.T) {
	a, _ := registreTémoin(t, nil)
	s := démarrerLang(t, a)

	rep := réponseLang(t, s, "lang-1", `{"extension":"coord.directory.v1","operation":"hello","request_id":"lang-1"}`)
	if rep["code"] != annuaire.CodeOK || rep["operation"] != "hello.result" {
		t.Fatalf("hello : %v", rep)
	}
	if !compteParticipants(t, a, 3) {
		t.Fatal("registre témoin : 3 participants attendus avant announce")
	}
	rep = réponseLang(t, s, "lang-2", `{"extension":"coord.directory.v1","operation":"announce","request_id":"lang-2","participant":{"participant_type":"application","display_name":"lang-ajout"}}`)
	if rep["code"] != annuaire.CodeOK {
		t.Fatalf("announce : %v", rep)
	}
	// announce met à jour la fiche du déposant (auto-inscription), pas un
	// nouveau participant : l'effet registre se lit sur display_name, via un
	// hello sur le fil (pas d'appel direct au registre).
	if nom := nomAffichéLang(t, s, "lang-2b", adrLang); nom != "lang-ajout" {
		t.Fatalf("effet registre attendu après announce : display_name=%q", nom)
	}
	rep = réponseLang(t, s, "lang-3", `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"lang-3","target":"`+adrService+`","profile":"lang","usage":"shared","requested_ttl_seconds":90}`)
	if rep["code"] != annuaire.CodeOK {
		t.Fatalf("connection.request : %v", rep)
	}
	if _, ok := rep["allocation_id"]; !ok {
		t.Fatalf("allocation_id absent : %v", rep)
	}
	alloc, _ := rep["allocation_id"].(string)
	for i, rid := range []string{"lang-4", "lang-5"} {
		rep = réponseLang(t, s, rid, `{"extension":"coord.directory.v1","operation":"connection.release","request_id":"`+rid+`","allocation_id":"`+alloc+`"}`)
		if rep["code"] != annuaire.CodeOK {
			t.Fatalf("connection.release #%d : %v", i, rep)
		}
	}
}

// TestBancRailCycleComplet : négociation CNET v2, TCC RAIL, hello, announce
// (effet registre), connection.request/release ; UNE seule négociation pour
// toutes les demandes (aucune consultation par message au transport).
func TestBancRailCycleComplet(t *testing.T) {
	a, _ := registreTémoin(t, nil)
	s := démarrerRail(t, a)
	c := s.connecter(t)

	ans, err := c.demander(corpsDirectory("rail-1", "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK || !strings.Contains(ans, "participants") {
		t.Fatalf("hello rail : %s", ans)
	}
	if !compteParticipants(t, a, 3) {
		t.Fatal("registre témoin : 3 participants attendus")
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"rail-2","operation":"announce","participant":{"participant_type":"application","display_name":"rail-ajout"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("announce rail : %s", ans)
	}
	// Effet registre lu sur le fil : hello puis display_name mis à jour.
	ans, err = c.demander(corpsDirectory("rail-2b", "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ans, `"display_name":"rail-ajout"`) {
		t.Fatalf("effet registre attendu après announce rail : %s", ans)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"rail-3","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"shared","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK || !strings.Contains(ans, "allocation_id") {
		t.Fatalf("connection.request rail : %s", ans)
	}
	var rep map[string]any
	json.Unmarshal([]byte(ans), &rep)
	alloc, _ := rep["allocation_id"].(string)
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"rail-4","operation":"connection.release","allocation_id":"` + alloc + `"}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("connection.release rail : %s", ans)
	}
	s.mu.Lock()
	pré, tr := s.préambules, s.trames
	s.mu.Unlock()
	if pré != 1 {
		t.Fatalf("une seule négociation attendue, pas une par message : %d", pré)
	}
	if tr < 4 {
		t.Fatalf("trames traitées : %d", tr)
	}
}

// TestBancÉquivalenceDécisions : même registre, mêmes droits, état initial
// équivalent : chaque opération doit prendre la même décision (autorisée
// ou refusée) en Lang et en Rail (correction 2, R3 étendu).
func TestBancÉquivalenceDécisions(t *testing.T) {
	a, _ := registreTémoin(t, nil)
	sl := démarrerLang(t, a)
	sr := démarrerRail(t, a)
	c := sr.connecter(t)

	cas := []struct {
		nom     string
		lang    string
		rail    string
		attendu string
	}{
		{"hello",
			`{"extension":"coord.directory.v1","operation":"hello","request_id":"e1"}`,
			corpsDirectory("e1", "hello"), annuaire.CodeOK},
		{"announce",
			`{"extension":"coord.directory.v1","operation":"announce","request_id":"e2","participant":{"participant_type":"application","display_name":"equi"}}`,
			`{"extension":"coord.directory.rail.v1","request_id":"e2b","operation":"announce","participant":{"participant_type":"application","display_name":"equi"}}`,
			annuaire.CodeOK},
		{"connection.incomplet",
			`{"extension":"coord.directory.v1","operation":"connection.request","request_id":"e3"}`,
			`{"extension":"coord.directory.rail.v1","request_id":"e3","operation":"connection.request"}`,
			annuaire.CodeInvalidRequest},
		{"operation inconnue",
			`{"extension":"coord.directory.v1","operation":"frobnicate","request_id":"e4"}`,
			corpsDirectory("e4", "frobnicate"), annuaire.CodeInvalidRequest},
	}
	for i, op := range cas {
		rid := "eq" + string(rune('a'+i))
		rl := réponseLang(t, sl, rid, op.lang)
		ans, err := c.demander(op.rail)
		if err != nil {
			t.Fatalf("%s : rail : %v", op.nom, err)
		}
		cl, cr := codeJSON(rl), codeDe(ans)
		if cl != cr {
			t.Fatalf("équivalence rompue sur %s : lang=%s rail=%s", op.nom, cl, cr)
		}
		if op.attendu != "" && cl != op.attendu {
			t.Fatalf("%s : code attendu %s, obtenu %s", op.nom, op.attendu, cl)
		}
	}
}

// ---------------------------------------------------------------- négatifs

// TestBancNégatifsRefusEtEffet : chaque refus doit être prouvé ET laisser
// le registre intact (témoin sain vérifié avant le défaut suivant).
func TestBancNégatifsRefusEtEffet(t *testing.T) {
	a, allo := registreTémoin(t, nil)
	sl := démarrerLang(t, a)
	sr := démarrerRail(t, a)

	sain := func(t *testing.T) {
		t.Helper()
		rep := réponseLang(t, sl, "sain-"+strings.ReplaceAll(time.Now().Format("150405.000000000"), ".", ""), `{"extension":"coord.directory.v1","operation":"hello","request_id":"sain"}`)
		if rep["code"] != annuaire.CodeOK {
			t.Fatalf("témoin sain KO : %v", rep)
		}
		if !compteParticipants(t, a, 3) {
			t.Fatal("témoin sain : 3 participants attendus")
		}
	}

	// (a) extension incorrecte : les deux profils, aucun effet.
	sain(t)
	// Extension inconnue côté Lang : le paquet n'est pas un paquet annuaire,
	// le dépôt est accepté mais la tour ne répond pas (silence). Différence
	// d'enveloppe avec le Rail, qui renvoie INVALID_REQUEST dans la trame.
	p1 := paquetLang(t, "n1", `{"extension":"coord.directory.v9","operation":"hello","request_id":"n1"}`)
	statut, corps := sl.déposer(t, "secret-critique", p1)
	if statut != http.StatusAccepted {
		t.Fatalf("dépôt extension incorrecte : %d %s", statut, corps)
	}
	time.Sleep(200 * time.Millisecond)
	if _, l := sl.boîte(t, "secret-critique", adrLang); l.Paquet.ID != "" {
		t.Fatalf("réponse inattendue pour extension incorrecte : %+v", l.Paquet)
	}
	sain(t)
	c := sr.connecter(t)
	ans, err := c.demander(`{"extension":"coord.directory.rail.v9","request_id":"n1","operation":"hello"}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeInvalidRequest {
		t.Fatalf("extension incorrecte rail : %s", ans)
	}

	// (b) droit absent : hello et connection.request refusés, aucun effet
	// (aucune allocation). Le droit Lecture (PeutLire) est désormais branché
	// sur hello (constat n°1 corrigé, issue #220) : sans-droits reçoit
	// NOT_AUTHORIZED ; le témoin de lecture adrLang garde le droit Lecture
	// pour que le comptage du registre reste possible.
	sain(t)
	pol := annuaire.NouvellePolitique()
	pol.Definir("sans-droits@process", &annuaire.Droits{})
	pol.Definir(adrLang, &annuaire.Droits{Lecture: true})
	a.DefinirPolitique(pol)
	ansHello, errH := c.demander(`{"extension":"coord.directory.rail.v1","request_id":"n1b","operation":"hello"}`)
	if errH != nil {
		t.Fatal(errH)
	}
	if codeDe(ansHello) != annuaire.CodeNotAuthorized {
		t.Fatalf("hello sans droit Lecture doit être refusé : %s", ansHello)
	}
	rep := réponseLang(t, sl, "n2", `{"extension":"coord.directory.v1","operation":"connection.request","request_id":"n2","target":"`+adrService+`","profile":"lang","usage":"shared","requested_ttl_seconds":90}`)
	if codeJSON(rep) != annuaire.CodeNotAuthorized {
		t.Fatalf("connection.request sans droits : %v", rep)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"n2","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"shared","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeNotAuthorized {
		t.Fatalf("connection.request sans droits (rail) : %s", ans)
	}
	allo.mu.Lock()
	alloués := allo.alloues
	allo.mu.Unlock()
	if alloués != 0 {
		t.Fatalf("effet indésirable : %d allocations malgré le refus", alloués)
	}
	if !compteParticipants(t, a, 3) {
		t.Fatal("effet indésirable : le refus a modifié le registre")
	}
	// restauration des droits témoins avant la suite.
	polSain := annuaire.NouvellePolitique()
	polSain.Definir(adrAgent, droitsTémoins())
	polSain.Definir(adrLang, droitsTémoins())
	polSain.Definir("sans-droits@process", &annuaire.Droits{})
	a.DefinirPolitique(polSain)
	sain(t)

	// (c) rejeu : announce met à jour la propre fiche du demandeur ; le
	// rejeu identique (même request_id, même contenu) rend la même réponse
	// sans nouvelle révision ni événement, et un request_id réutilisé avec
	// un contenu différent est refusé CONFLICT (constat n°2 corrigé,
	// issue #220). La garantie équivalente sur les baux est testée en (d).
	corpsAn := `{"extension":"coord.directory.rail.v1","request_id":"rj-1","operation":"announce","participant":{"participant_type":"application","display_name":"rejeu"}}`
	ans1, err := c.demander(corpsAn)
	if err != nil {
		t.Fatal(err)
	}
	ans2, err := c.demander(corpsAn)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans1) != annuaire.CodeOK || codeDe(ans2) != annuaire.CodeOK {
		t.Fatalf("rejeu announce : %s puis %s", ans1, ans2)
	}
	if !compteParticipants(t, a, 3) {
		t.Fatal("rejeu : double effet détecté")
	}
	rev1 := revisionDe(t, ans1)
	rev2 := revisionDe(t, ans2)
	if rev1 == 0 || rev2 != rev1 {
		t.Fatalf("le rejeu identique ne doit pas incrémenter la révision : %d puis %d", rev1, rev2)
	}
	corpsConflit := `{"extension":"coord.directory.rail.v1","request_id":"rj-1","operation":"announce","participant":{"participant_type":"application","display_name":"autre"}}`
	ansC, err := c.demander(corpsConflit)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ansC) != annuaire.CodeConflict {
		t.Fatalf("request_id announce réutilisé avec un contenu différent : CONFLICT attendu : %s", ansC)
	}

	// (d) conflit d'identifiant sur les baux : même request_id, contenu
	// différent -> CONFLICT sans effet ; le rejeu identique redonne la même
	// décision (même allocation, un seul bail), puis libération saine.
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"cf-1","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"shared","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("connection.request : %s", ans)
	}
	var repc map[string]any
	json.Unmarshal([]byte(ans), &repc)
	alloc1, _ := repc["allocation_id"].(string)
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"cf-1","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"shared","requested_ttl_seconds":60}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeConflict {
		t.Fatalf("conflit attendu : %s", ans)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"cf-1","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"shared","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("rejeu identique : %s", ans)
	}
	var repr map[string]any
	json.Unmarshal([]byte(ans), &repr)
	alloc2, _ := repr["allocation_id"].(string)
	if alloc2 != alloc1 {
		t.Fatalf("rejeu : allocation différente (%s != %s)", alloc2, alloc1)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"cf-2","operation":"connection.release","allocation_id":"` + alloc1 + `"}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("libération après conflit : %s", ans)
	}

	// (e) retrait volontaire : withdraw passe la fiche du demandeur en
	// disabled (visible mais retirée : seule la révocation Manager omet la
	// fiche du hello) ; toute annonce ultérieure est refusée, sans effet.
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"rv-1","operation":"announce","participant":{"participant_type":"application","display_name":"ephemere"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("announce avant retrait : %s", ans)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"rv-2","operation":"withdraw"}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("withdraw : %s", ans)
	}
	ans, err = c.demander(corpsDirectory("rv-3", "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(ans, `"display_name":"ephemere"`) {
		t.Fatalf("fiche retirée invisible : %s", ans)
	}
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"rv-4","operation":"announce","participant":{"participant_type":"application","display_name":"resurrection"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) == annuaire.CodeOK {
		t.Fatalf("annonce après retrait acceptée : %s", ans)
	}
	if !compteParticipants(t, a, 3) {
		t.Fatal("retrait : effet non conforme sur le registre")
	}
}

// TestBancNégatifsFiltrage : le cadrage et le CRC sont refusés par la
// couche qui les détecte (TCC), la troncature et la taille par le serveur
// HTTP réel, fail-closed, sans état consommé.
func TestBancNégatifsFiltrage(t *testing.T) {
	a, _ := registreTémoin(t, nil)
	sl := démarrerLang(t, a)
	sr := démarrerRail(t, a)

	statut, corps := sl.déposerBrut(t, "secret-critique", `{"id":"t1","lang_version":"0.7"`)
	if statut == http.StatusAccepted || !strings.Contains(corps, "code") {
		t.Fatalf("JSON tronqué accepté (%d) : %s", statut, corps)
	}
	gros := strings.Repeat("x", 2<<20)
	statut, corps = sl.déposerBrut(t, "secret-critique", gros)
	if statut == http.StatusAccepted {
		t.Fatalf("corps de 2 Mio accepté (%d)", statut)
	}
	statut, _ = sl.déposerBrut(t, "mauvais-secret", "{}")
	if statut == http.StatusAccepted {
		t.Fatal("jeton invalide accepté")
	}

	grosse := strings.Repeat("y", 5711)
	if _, err := coordrail.EncoderTrameTCCRail(coordrail.TrameTCC{SessionID: make([]byte, 16), Opcode: coordrail.OpRailTrame, Payload: []byte(grosse)}); err == nil {
		t.Fatal("charge > 5 710 acceptée à l'encodage")
	}

	conn, err := net.Dial("tcp", sr.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	jeton := make([]byte, 32)
	for i := range jeton {
		jeton[i] = byte(i + 1)
	}
	pre := coordrail.PreambuleV2{V: coordrail.CNETV2, Machine: "banc-cli", Jeton: jeton, Cible: adrService, Caps: []string{"directory"}}
	if _, err := conn.Write(must(coordrail.EncoderPreambuleV2(pre))); err != nil {
		t.Fatal(err)
	}
	if err := coordrail.DécoderAccordDécouverte(must(coordrail.LireAccordV2(conn))); err != nil {
		t.Fatal(err)
	}
	session, err := coordrail.DécoderAccordDonnées(must(coordrail.LireAccordV2(conn)))
	if err != nil {
		t.Fatal(err)
	}
	trame := must(coordrail.EncoderTrameTCCRail(coordrail.TrameTCC{Sequence: 1, MessageID: 1, SessionID: session, Opcode: coordrail.OpRailTrame, Payload: []byte(corpsDirectory("crc-1", "hello"))}))
	trame[len(trame)-1] ^= 0xFF
	if _, err := conn.Write(trame); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 16)
	if n, err := conn.Read(buf); n > 0 || err == nil {
		t.Fatalf("une réponse est arrivée malgré le CRC falsifié (n=%d err=%v)", n, err)
	}

	conn2, err := net.Dial("tcp", sr.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn2.Close()
	_ = conn2.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn2.Write(must(coordrail.EncoderPreambuleV2(pre))); err != nil {
		t.Fatal(err)
	}
	if err := coordrail.DécoderAccordDécouverte(must(coordrail.LireAccordV2(conn2))); err != nil {
		t.Fatal(err)
	}
	if _, err := coordrail.DécoderAccordDonnées(must(coordrail.LireAccordV2(conn2))); err != nil {
		t.Fatal(err)
	}
	factice := make([]byte, 45+4)
	factice[0], factice[1], factice[2], factice[3] = 0x54, 0x43, 0x43, 0x02
	factice[4] = coordrail.OpRailTrame
	binary.BigEndian.PutUint32(factice[38:], 6000)
	if _, err := conn2.Write(factice); err != nil {
		t.Fatal(err)
	}
	if n, err := conn2.Read(buf); n > 0 || err == nil {
		t.Fatalf("réponse malgré un cadrage invalide (n=%d err=%v)", n, err)
	}
}

// TestBancCNETv3RefuséSansActivation : un préambule v3 adressé au serveur
// v2 est refusé : pas de session, pas d'accord, connexion fermée.
func TestBancCNETv3RefuséSansActivation(t *testing.T) {
	a, _ := registreTémoin(t, nil)
	sr := démarrerRail(t, a)
	conn, err := net.Dial("tcp", sr.addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	b3 := []byte{0x43, 0x4E, 0x45, 0x54, 0x00, 0x08}
	b3 = append(b3, []byte(`{"v":3,"m":"x"}`)...)
	if _, err := conn.Write(b3); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	if n, err := conn.Read(buf); n > 0 || err == nil {
		t.Fatalf("le serveur v2 a répondu à un préambule v3 (n=%d err=%v)", n, err)
	}
	select {
	case err := <-sr.erreurs:
		if err == nil {
			t.Fatal("erreur attendue sur préambule v3")
		}
	default:
	}
}

// TestBancExpirationBailHorlogeContrôlée : frontière temporelle à horloge
// contrôlée ; le bail expiré ne se libère plus, l'allocation est rendue.
func TestBancExpirationBailHorlogeContrôlée(t *testing.T) {
	h := &heure{t: time.Date(2026, 12, 20, 23, 0, 0, 0, time.UTC)}
	a, allo := registreTémoin(t, h.maintenant)
	sr := démarrerRail(t, a)
	c := sr.connecter(t)
	ans, err := c.demander(`{"extension":"coord.directory.rail.v1","request_id":"exp-1","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"dedicated","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("connection.request : %s", ans)
	}
	var rep map[string]any
	json.Unmarshal([]byte(ans), &rep)
	alloc, _ := rep["allocation_id"].(string)
	h.avancer(91 * time.Second)
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"exp-2","operation":"connection.release","allocation_id":"` + alloc + `"}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) == annuaire.CodeOK {
		t.Fatalf("libération d'un bail expiré acceptée : %s", ans)
	}
	// Le refus de libération déclenche l'évaluation des baux : le listener
	// dédié est rendu à l'allocateur (un listener partagé ne l'est jamais).
	// Une nouvelle allocation doit ensuite réussir sur le quota rendu.
	ans, err = c.demander(`{"extension":"coord.directory.rail.v1","request_id":"exp-3","operation":"connection.request","target":"` + adrService + `","profile":"rail","usage":"dedicated","requested_ttl_seconds":90}`)
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("nouvelle allocation refusée après expiration : %s", ans)
	}
	allo.mu.Lock()
	enCours, liberes := allo.enCours, allo.liberes
	allo.mu.Unlock()
	if enCours != 1 || liberes < 1 {
		t.Fatalf("bail expiré non rendu à l'allocateur : enCours=%d liberes=%d", enCours, liberes)
	}
}

type heure struct {
	mu sync.Mutex
	t  time.Time
}

func (h *heure) maintenant() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.t
}

func (h *heure) avancer(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.t = h.t.Add(d)
}

// ---------------------------------------------------------------- aides

func codeJSON(rep map[string]any) string {
	if c, ok := rep["code"].(string); ok && c != "" {
		return c
	}
	return annuaire.CodeOK
}

func compteParticipantsN(t *testing.T, a *annuaire.Annuaire) int {
	t.Helper()
	corps, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"compte"}`, "compte", adrLang)
	var rep struct {
		Participants []map[string]any `json:"participants"`
	}
	if err := json.Unmarshal([]byte(corps), &rep); err != nil {
		t.Fatalf("hello illisible : %v (%s)", err, corps)
	}
	return len(rep.Participants)
}

// nomAffichéLang : display_name de la fiche d'une adresse, lu sur le fil
// Lang (hello via le serveur HTTP réel du bus).
func nomAffichéLang(t *testing.T, s *serveurLang, id, adresse string) string {
	t.Helper()
	rep := réponseLang(t, s, id, `{"extension":"coord.directory.v1","operation":"hello","request_id":"`+id+`"}`)
	ps, _ := rep["participants"].([]any)
	for _, p := range ps {
		m, _ := p.(map[string]any)
		if m["coord_address"] == adresse {
			n, _ := m["display_name"].(string)
			return n
		}
	}
	return ""
}

func compteParticipants(t *testing.T, a *annuaire.Annuaire, attendu int) bool {
	t.Helper()
	for i := 0; i < 20; i++ {
		if compteParticipantsN(t, a) == attendu {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return compteParticipantsN(t, a) == attendu
}

// TestBancRailCorrélationRéponse : témoin de corrélation stricte — une
// réponse mal corrélée (mauvais message_id, mauvaise session, mauvais
// opcode, mauvais destinataire) est REJETÉE par le client avant lecture du
// contenu ; une réponse saine est acceptée. Complète la simulation
// documentée du harnais (identité et session de test fixées).
func TestBancRailCorrélationRéponse(t *testing.T) {
	a, _ := registreTémoin(t, nil)
	sr := démarrerRail(t, a)
	c := sr.connecter(t)
	sessionSaine := c.session
	ans, err := c.demander(corpsDirectory("cx-1", "hello"))
	if err != nil {
		t.Fatal(err)
	}
	if codeDe(ans) != annuaire.CodeOK {
		t.Fatalf("témoin sain : %s", ans)
	}

	// client de test isolé pour fabriquer des réponses mal corrélées.
	faux := &clientRail{session: append([]byte(nil), sessionSaine...), srcID: 1, dstID: 2, mid: 42}
	saine := coordrail.TrameTCC{Sequence: 2, MessageID: 42, SessionID: append([]byte(nil), sessionSaine...), SourceID: 2, DestID: 1, Opcode: coordrail.OpRailRecu, Format: 0x01, Payload: []byte("{}")}
	if err := faux.validerRéponse(saine); err != nil {
		t.Fatalf("réponse saine rejetée : %v", err)
	}
	mauvaisID := saine
	mauvaisID.MessageID = 43
	if err := faux.validerRéponse(mauvaisID); err == nil {
		t.Fatal("message_id mal corrélé accepté")
	}
	mauvaiseSession := saine
	mauvaiseSession.SessionID = make([]byte, coordrail.TailleSession)
	if err := faux.validerRéponse(mauvaiseSession); err == nil {
		t.Fatal("session mal corrélée acceptée")
	}
	mauvaisOpcode := saine
	mauvaisOpcode.Opcode = coordrail.OpRailTrame
	if err := faux.validerRéponse(mauvaisOpcode); err == nil {
		t.Fatal("opcode inattendu accepté")
	}
	mauvaisDest := saine
	mauvaisDest.DestID = 9
	if err := faux.validerRéponse(mauvaisDest); err == nil {
		t.Fatal("destinataire mal corrélé accepté")
	}
}

// ---------------------------------------------------------------- verdict 7897140039

// TestBancEnveloppeRéponseInvalide : témoins négatifs de la validation
// d'enveloppe. Une réponse vide, illisible, sans code, d'extension
// inattendue, non corrélée au request_id émis ou d'opération inattendue ne
// peut JAMAIS être comptée comme un succès ni comme un refus de quota :
// vérifierRéponse la rejette, codeDe ne renvoie pas OK, et un code hors
// contrat n'est pas un refus autorisé (erreur de protocole -> banc KO).
func TestBancEnveloppeRéponseInvalide(t *testing.T) {
	bonne := "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"hello.result\",\"request_id\":\"e-1\",\"code\":\"OK\"}"
	if _, err := vérifierRéponse(bonne, "e-1", "hello", coordrail.ExtensionRail); err != nil {
		t.Fatalf("réponse saine rejetée à tort : %v", err)
	}
	refus := "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"error\",\"request_id\":\"e-1\",\"code\":\"RATE_LIMITED\",\"motif\":\"quota\"}"
	if code, err := vérifierRéponse(refus, "e-1", "hello", coordrail.ExtensionRail); err != nil || code != annuaire.CodeRateLimited {
		t.Fatalf("refus fonctionnel rejeté à tort (%v, %q)", err, code)
	}
	invalides := map[string]string{
		"vide":         "",
		"null":         "null",
		"objet vide":   "{}",
		"illisible":    "{\"code\":",
		"sans code":    "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"hello.result\",\"request_id\":\"e-1\"}",
		"extension":    "{\"extension\":\"coord.directory.v1\",\"operation\":\"hello.result\",\"request_id\":\"e-1\",\"code\":\"OK\"}",
		"opération":    "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"bye.result\",\"request_id\":\"e-1\",\"code\":\"OK\"}",
		"non corrélée": "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"hello.result\",\"request_id\":\"autre\",\"code\":\"OK\"}", "error avec OK": "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"error\",\"request_id\":\"e-1\",\"code\":\"OK\"}",
		"r\u00e9sultat avec refus": "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"hello.result\",\"request_id\":\"e-1\",\"code\":\"RATE_LIMITED\"}",
		"hello op vide":            "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"\",\"request_id\":\"e-1\",\"code\":\"OK\"}",
		"r\u00e9sultat inattendu":  "{\"extension\":\"coord.directory.rail.v1\",\"operation\":\"connection.request.result\",\"request_id\":\"e-1\",\"code\":\"OK\"}",
	}
	for nom, r := range invalides {
		if _, err := vérifierRéponse(r, "e-1", "hello", coordrail.ExtensionRail); err == nil {
			t.Errorf("%s : réponse invalide acceptée : %s", nom, r)
		}
	}
	// codeDe fail-closed : "{}" et "null" ne sont plus des succès.
	for _, r := range []string{"{}", "null", "", "{\"code\":"} {
		if codeDe(r) == annuaire.CodeOK {
			t.Errorf("codeDe(%q) == OK : un payload sans code lisible n'est pas un succès", r)
		}
	}
	// Code hors contrat : erreur de protocole, pas un refus autorisé.
	if refusAutorisés["CODE_HORS_CONTRAT"] {
		t.Error("un code hors contrat ne doit pas être un refus autorisé")
	}
	if !refusAutorisés[annuaire.CodeRateLimited] {
		t.Error("RATE_LIMITED doit rester un refus autorisé")
	}
}
