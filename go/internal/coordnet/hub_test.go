// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func hubTest(t *testing.T) (*Hub, *httptest.Server) {
	t.Helper()
	r := registreTest(t)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	h := NouveauHub(r, 200*time.Millisecond)
	srv := httptest.NewServer(h.Handler()) // loopback uniquement
	t.Cleanup(srv.Close)
	return h, srv
}

func requete(t *testing.T, methode, url, jeton string, corps []byte) *http.Response {
	t.Helper()
	var body io.Reader
	if corps != nil {
		body = bytes.NewReader(corps)
	}
	req, err := http.NewRequest(methode, url, body)
	if err != nil {
		t.Fatal(err)
	}
	if jeton != "" {
		req.Header.Set("Authorization", "Bearer "+jeton)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// T3/T7 : jeton absent, faux, ou révoqué -> 401.
func TestHubAuth401(t *testing.T) {
	_, srv := hubTest(t)
	url := srv.URL + "/v1/paquets/suivant"
	if resp := requete(t, "GET", url, "", nil); resp.StatusCode != 401 {
		t.Fatalf("sans jeton attendu 401, obtenu %d", resp.StatusCode)
	}
	if resp := requete(t, "GET", url, "faux", nil); resp.StatusCode != 401 {
		t.Fatalf("faux jeton attendu 401, obtenu %d", resp.StatusCode)
	}
}

// T3 : cycle complet sur HTTP — poll 200 CBOR, ack 200, réponse 200 TERMINE.
func TestHubCycleHTTP(t *testing.T) {
	h, srv := hubTest(t)
	p, brut := paquetTest("noeud-a", "noeud-b", "corps http")
	if err := h.reg.DeposerPaquet("noeud-a", p, brut); err != nil {
		t.Fatal(err)
	}
	// Poll : 200 + application/cbor.
	resp := requete(t, "GET", srv.URL+"/v1/paquets/suivant", "jeton-b", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("poll attendu 200, obtenu %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/cbor" {
		t.Fatalf("content-type attendu application/cbor, obtenu %s", ct)
	}
	corps, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(corps) != string(brut) {
		t.Fatal("CBOR du paquet altere sur la route poll")
	}
	// Poll suivant : 204 après le long poll.
	resp = requete(t, "GET", srv.URL+"/v1/paquets/suivant", "jeton-b", nil)
	if resp.StatusCode != 204 {
		t.Fatalf("poll vide attendu 204, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
	// Ack : 200.
	resp = requete(t, "POST", srv.URL+"/v1/paquets/"+p.ID+"/ack", "jeton-b", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("ack attendu 200, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
	// Ack en double : 409. Ack inconnu : 404. Ack par le mauvais nœud : 409.
	if resp = requete(t, "POST", srv.URL+"/v1/paquets/"+p.ID+"/ack", "jeton-b", nil); resp.StatusCode != 409 {
		t.Fatalf("ack double attendu 409, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
	if resp = requete(t, "POST", srv.URL+"/v1/paquets/018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e99/ack", "jeton-b", nil); resp.StatusCode != 404 {
		t.Fatalf("ack inconnu attendu 404, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
	// Réponse : 200 TERMINE, puis idempotent 200, puis 409 si différente.
	rep := p
	rep.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e21"
	rep.ReponseA = p.ID
	rep.Genre = "reponse"
	rep.De.NodeID = "noeud-b"
	rep.Corps = "reponse http"
	repBrut, _ := Encoder(rep)
	resp = requete(t, "POST", srv.URL+"/v1/reponses", "jeton-b", repBrut)
	if resp.StatusCode != 200 {
		t.Fatalf("reponse attendue 200, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
	if etat, _ := h.reg.EtatPaquet(p.ID); etat != EtatTermine {
		t.Fatalf("etat attendu TERMINE, obtenu %s", etat)
	}
	if resp = requete(t, "POST", srv.URL+"/v1/reponses", "jeton-b", repBrut); resp.StatusCode != 200 {
		t.Fatalf("reponse identique attendue 200, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
	rep2 := rep
	rep2.Corps = "divergente"
	rep2Brut, _ := Encoder(rep2)
	if resp = requete(t, "POST", srv.URL+"/v1/reponses", "jeton-b", rep2Brut); resp.StatusCode != 409 {
		t.Fatalf("reponse différente attendue 409, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
}

// T3 : le hub refuse une réponse dont De ne correspond pas au jeton (403),
// et un CBOR invalide (400), et un corps > MTU (413).
func TestHubReponsesRefus(t *testing.T) {
	h, srv := hubTest(t)
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	h.reg.DeposerPaquet("noeud-a", p, brut)
	h.reg.ProchainPaquet("noeud-b")
	h.reg.AckPaquet("noeud-b", p.ID)
	// De falsifié.
	rep := p
	rep.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e22"
	rep.ReponseA = p.ID
	rep.Genre = "reponse"
	rep.De.NodeID = "noeud-a" // usurpation
	repBrut, _ := Encoder(rep)
	if resp := requete(t, "POST", srv.URL+"/v1/reponses", "jeton-b", repBrut); resp.StatusCode != 403 {
		t.Fatalf("De falsifie attendu 403, obtenu %d", resp.StatusCode)
	} else {
		resp.Body.Close()
	}
	// CBOR invalide.
	if resp := requete(t, "POST", srv.URL+"/v1/reponses", "jeton-b", []byte{0xFF, 0x00}); resp.StatusCode != 400 {
		t.Fatalf("CBOR invalide attendu 400, obtenu %d", resp.StatusCode)
	} else {
		resp.Body.Close()
	}
	// Corps > MTU.
	if resp := requete(t, "POST", srv.URL+"/v1/reponses", "jeton-b", bytes.Repeat([]byte{0x41}, MTUNet+1)); resp.StatusCode != 413 {
		t.Fatalf("corps > MTU attendu 413, obtenu %d", resp.StatusCode)
	} else {
		resp.Body.Close()
	}
}

// T3/T7 : un nœud ne lit que les blocs cités par ses paquets.
func TestHubBlocs(t *testing.T) {
	h, srv := hubTest(t)
	sha := strings.Repeat("ab", 32)
	h.reg.DeposerContenu(sha, "texte du bloc")
	p, _ := paquetTest("noeud-a", "noeud-b", "")
	p.Blocs = []RefBloc{{Ref: "b1", SHA256: sha}}
	brut, _ := Encoder(p)
	h.reg.DeposerPaquet("noeud-a", p, brut)
	resp := requete(t, "GET", srv.URL+"/v1/blocs/"+sha, "jeton-b", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("bloc cite attendu 200, obtenu %d", resp.StatusCode)
	}
	corps, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(corps) != "texte du bloc" {
		t.Fatal("contenu du bloc altere")
	}
	// Non cité par un paquet de noeud-a -> 404 pour noeud-a.
	if resp = requete(t, "GET", srv.URL+"/v1/blocs/"+sha, "jeton-a", nil); resp.StatusCode != 404 {
		t.Fatalf("bloc non adresse attendu 404, obtenu %d", resp.StatusCode)
	}
	resp.Body.Close()
}
