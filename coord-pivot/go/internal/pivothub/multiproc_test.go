// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivothub

// Concurrence MULTI-PROCESSUS (P1b) : le binaire de test se re-execute en
// enfant (flock, rejeu unique). Serveurs factices sur 127.0.0.1 uniquement.

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coordengine/internal/pivot"
)

func TestMain(m *testing.M) {
	if os.Getenv("PIVOTHUB_ENFANT") == "1" {
		enfant()
		return
	}
	os.Exit(m.Run())
}

// enfant : un appel complet du hub depuis un PROCESSUS distinct.
func enfant() {
	dir := os.Getenv("PIVOTHUB_ENFANT_DIR")
	mode := os.Getenv("PIVOTHUB_ENFANT_MODE")
	endpoint := os.Getenv("PIVOTHUB_ENFANT_ENDPOINT")
	cle := os.Getenv("PIVOTHUB_ENFANT_CLE")
	echangeID := os.Getenv("PIVOTHUB_ENFANT_ID")
	if echangeID == "" {
		echangeID = "e-mp"
	}
	var srv *httptest.Server
	if mode == "lent" {
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(1500 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(reponseFactice))
		}))
		defer srv.Close()
		endpoint = srv.URL
	}
	conf := &pivot.ProfilConfiance{
		ID: "factice", Profil: "openai-chat-v1", Model: "factice-modele-1",
		ChampBorneSortie: "max_tokens", Endpoint: endpoint, Methode: "POST",
		HotesAutorises:     []string{"127.0.0.1"},
		BorneRequeteOctets: 1 << 18, BorneReponseOctets: 1 << 20, TimeoutMs: 10000,
		RapprochementMaxHeures: 72,
	}
	conf.Auth.Type = "bearer"
	conf.Auth.CheminCle = cle
	conf.Budget.Facturable = true
	conf.Budget.TarifEntreeMicroC = 1000
	conf.Budget.TarifSortieMicroC = 4000
	conf.Budget.BornesTokens = [2]int{4096, 1024}

	h, err := Ouvrir(Config{Repertoire: dir, PlafondCentimes: 1 << 24, AttenteVerrouMs: 10000})
	if err != nil {
		fmt.Println("ECHEC ouverture " + err.Error())
		os.Exit(0)
	}
	defer h.Fermer()
	req := pivot.Requete{
		Profil: "factice", Flux: "plan", EchangeID: echangeID,
		Canonique: pivot.RequeteCanonique{Messages: []pivot.MessageChat{{Role: "user", Content: "bonjour"}}},
	}
	pret := filepath.Join(dir, "enfant-pret")
	_ = os.WriteFile(pret, []byte(mode), 0o600)
	rep, rej := h.Appeler(conf, "enfant", req)
	if rej != nil {
		fmt.Println("REJET " + rej.Code)
		os.Exit(0)
	}
	fmt.Println("OK " + rep.Contenu)
	os.Exit(0)
}

func lancerEnfant(t *testing.T, dir, mode, endpoint, echangeID string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(),
		"PIVOTHUB_ENFANT=1",
		"PIVOTHUB_ENFANT_DIR="+dir,
		"PIVOTHUB_ENFANT_MODE="+mode,
		"PIVOTHUB_ENFANT_ENDPOINT="+endpoint,
		"PIVOTHUB_ENFANT_CLE="+filepath.Join(filepath.Dir(dir), "cle.key"),
		"PIVOTHUB_ENFANT_ID="+echangeID,
	)
	return cmd
}

func attendreFichier(t *testing.T, chemin string, delai time.Duration) bool {
	t.Helper()
	deadline := time.Now().Add(delai)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(chemin); err == nil {
			return true
		}
		time.Sleep(20 * time.Millisecond)
	}
	return false
}

// TestP1bMPVerrouOccupe : un enfant tient le verrou (appel lent) ; l'appel du
// parent est refuse E_EN_COURS (fail-closed), puis rejoue proprement.
func TestP1bMPVerrouOccupe(t *testing.T) {
	e := monter(t, nil)
	hubDir := filepath.Join(e.dir, "hub")
	cmd := lancerEnfant(t, hubDir, "lent", e.srv.URL, "e-mp")
	var sortie bytes.Buffer
	cmd.Stdout = &sortie
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if !attendreFichier(t, filepath.Join(hubDir, "enfant-pret"), 10*time.Second) {
		t.Fatal("enfant non demarre")
	}
	time.Sleep(200 * time.Millisecond) // l'enfant tient le verrou
	hImpatient, err := Ouvrir(Config{Repertoire: hubDir, PlafondCentimes: 1 << 24, AttenteVerrouMs: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer hImpatient.Fermer()
	_, rej := hImpatient.Appeler(e.conf, "exec-test", pivot.Requete{
		Profil: "factice", Flux: "plan", EchangeID: "e-autre",
		Canonique: pivot.RequeteCanonique{Messages: []pivot.MessageChat{{Role: "user", Content: "bonjour"}}},
	})
	if rej == nil || rej.Code != pivot.CodeEnCours {
		t.Fatalf("attendu E_EN_COURS: %+v", rej)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sortie.String(), "OK reponse deterministe") {
		t.Fatalf("sortie enfant: %q", sortie.String())
	}
	// Le parent REJOUE l'echange de l'enfant depuis le disque : reponse
	// identique, AUCUN appel reseau du cote du serveur du parent.
	h, err := Ouvrir(Config{Repertoire: hubDir, PlafondCentimes: 1 << 24})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Fermer()
	rep, rej := h.Appeler(e.conf, "enfant", pivot.Requete{
		Profil: "factice", Flux: "plan", EchangeID: "e-mp",
		Canonique: pivot.RequeteCanonique{Messages: []pivot.MessageChat{{Role: "user", Content: "bonjour"}}},
	})
	if rej != nil || rep == nil || rep.Contenu != "reponse deterministe" {
		t.Fatalf("rejeu parent: rep=%+v rej=%+v", rep, rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("le serveur du parent a servi %d appels, attendu 0 (rejeu)", e.compteur())
	}
}

// TestP1bMPRejeuUnique : deux processus distincts, meme echange ; exactement
// UN appel reseau au total, deux reponses identiques.
func TestP1bMPRejeuUnique(t *testing.T) {
	e := monter(t, nil)
	hubDir := filepath.Join(e.dir, "hub")
	cmd1 := lancerEnfant(t, hubDir, "appel", e.srv.URL, "e-commun")
	cmd2 := lancerEnfant(t, hubDir, "appel", e.srv.URL, "e-commun")
	var s1, s2 bytes.Buffer
	cmd1.Stdout = &s1
	cmd2.Stdout = &s2
	if err := cmd1.Start(); err != nil {
		t.Fatal(err)
	}
	if err := cmd2.Start(); err != nil {
		t.Fatal(err)
	}
	if err := cmd1.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := cmd2.Wait(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s1.String(), "OK reponse deterministe") || !strings.Contains(s2.String(), "OK reponse deterministe") {
		t.Fatalf("enfants: %q / %q", s1.String(), s2.String())
	}
	if e.compteur() != 1 {
		t.Fatalf("appels serveur = %d, attendu exactement 1", e.compteur())
	}
	h, err := Ouvrir(Config{Repertoire: hubDir, PlafondCentimes: 1 << 24})
	if err != nil {
		t.Fatal(err)
	}
	defer h.Fermer()
	etat, resolution, ok := h.Signal("e-commun")
	if !ok || etat != EtatCloture || resolution != "reglee" {
		t.Fatalf("etat = %s/%s ok=%v", etat, resolution, ok)
	}
}
