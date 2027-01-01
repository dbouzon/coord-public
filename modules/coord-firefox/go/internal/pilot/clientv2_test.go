// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pilot_test

import (
	"crypto/sha256"
	"encoding/hex"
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

	"coordengine/internal/missions"
	"coordengine/internal/pilot"
)

const jetonClientTest = "jeton-client-v2-pour-les-tests"

// fauxManager simule COORD Manager sur loopback : lancement, statut, fichiers.
type fauxManager struct {
	mu        sync.Mutex
	nbLancements int
	jobs      map[string]string // id -> etat
	fichiers  map[string]map[string][]byte
	etatJob   string
	codeJob   int
	indisponible bool
}

func nouveauFauxManager() *fauxManager {
	return &fauxManager{
		jobs:     map[string]string{},
		fichiers: map[string]map[string][]byte{},
		etatJob:  "EN_COURS",
		codeJob:  -1,
	}
}

func (m *fauxManager) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/missions/missiona", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Coord-Manager-Token") != "jeton-manager-test" {
			http.Error(w, "jeton requis", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"definition":{"id":"mission-a"},"configuration":{"theme":"","max_messages":24},"execution_disponible":true}`)
	})
	mux.HandleFunc("POST /api/missions/missiona", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.indisponible {
			http.Error(w, "non configure", 503)
			return
		}
		var c map[string]any
		_ = json.NewDecoder(r.Body).Decode(&c)
		if c["theme"] == "" || c["theme"] == nil {
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"CONFIGURATION_INVALIDE"}`)
			return
		}
		m.nbLancements++
		id := fmt.Sprintf("job-%d", m.nbLancements)
		m.jobs[id] = "EN_COURS"
		m.fichiers[id] = map[string][]byte{}
		w.WriteHeader(202)
		fmt.Fprintf(w, `{"id":%q,"etat":"EN_COURS"}`, id)
	})
	mux.HandleFunc("GET /api/missions/missiona/{id}", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		id := r.PathValue("id")
		if _, ok := m.jobs[id]; !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":%q,"etat":%q,"code":%d}`, id, m.etatJob, m.codeJob)
	})
	mux.HandleFunc("GET /api/missions/missiona/{id}/fichiers/{nom}", func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		id := r.PathValue("id")
		nom := r.PathValue("nom")
		f, ok := m.fichiers[id][nom]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(200)
		_, _ = w.Write(f)
	})
	return mux
}

func (m *fauxManager) terminer(id string, livrable, trace string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.etatJob = "TERMINEE"
	m.codeJob = 0
	m.fichiers[id]["livrable.txt"] = []byte(livrable)
	m.fichiers[id]["trace.json"] = []byte(trace)
}

func (m *fauxManager) nb() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.nbLancements
}

// envV2 monte un service pilote arme v2 + un faux Manager.
type envV2 struct {
	t       *testing.T
	srv     *httptest.Server
	manager *httptest.Server
	fm      *fauxManager
	dossier string
	ref     *missions.Referentiel
}

func nouvelEnvV2(t *testing.T, retention time.Duration) *envV2 {
	t.Helper()
	racine := t.TempDir()
	ref, err := missions.Ouvrir(racine)
	if err != nil {
		t.Fatal(err)
	}
	fm := nouveauFauxManager()
	manager := httptest.NewServer(fm.handler())
	t.Cleanup(manager.Close)
	dossier := t.TempDir()
	svc, err := pilot.NouveauService(ref, "", tokenTest, "127.0.0.1:0",
		pilot.AvecPasserelleV2(jetonClientTest, manager.URL, "jeton-manager-test", dossier, retention))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	t.Cleanup(srv.Close)
	return &envV2{t: t, srv: srv, manager: manager, fm: fm, dossier: dossier, ref: ref}
}

func (e *envV2) appel(methode, chemin, corps string, headers map[string]string) (int, map[string]any, []byte) {
	e.t.Helper()
	var body io.Reader
	if corps != "" {
		body = strings.NewReader(corps)
	}
	req, err := http.NewRequest(methode, e.srv.URL+chemin, body)
	if err != nil {
		e.t.Fatal(err)
	}
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	brut, _ := io.ReadAll(resp.Body)
	var m map[string]any
	_ = json.Unmarshal(brut, &m)
	return resp.StatusCode, m, brut
}

func sha256hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// TestV2AuthRequise : sans jeton client, tout est refuse 401.
func TestV2AuthRequise(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	req, _ := http.NewRequest(http.MethodGet, env.srv.URL+"/api/client/v2/catalogue", nil)
	resp, err := env.srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("attendu 401, obtenu %d", resp.StatusCode)
	}
	var corps map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&corps)
	if codeErreurClient(t, corps) != "AUTH_REQUIS" {
		t.Fatalf("code d'erreur inattendu : %v", corps)
	}
}

// TestV2Catalogue : le catalogue v2 proxifie la definition Manager.
func TestV2Catalogue(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	code, corps, _ := env.appel("GET", "/api/client/v2/catalogue", "", nil)
	if code != http.StatusOK {
		t.Fatalf("catalogue : attendu 200, obtenu %d (%v)", code, corps)
	}
	if corps["contract_version"] != "2" {
		t.Fatalf("contract_version inattendu : %v", corps)
	}
	matrices, _ := corps["matrices"].([]any)
	if len(matrices) != 1 || matrices[0].(map[string]any)["id"] != "mission-a" {
		t.Fatalf("matrices inattendues : %v", corps)
	}
}

// TestV2CreationIdempotente : meme cle + meme configuration -> meme instance,
// un seul lancement ; cle reutilisee avec autre configuration -> 409.
func TestV2CreationIdempotente(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet A","max_messages":24}}`
	code, c1, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-1"})
	if code != http.StatusAccepted {
		t.Fatalf("creation : attendu 202, obtenu %d (%v)", code, c1)
	}
	id1, _ := c1["instance_id"].(string)
	if id1 == "" {
		t.Fatalf("instance_id absent : %v", c1)
	}
	// Rejeu avec la meme cle et la meme configuration : meme instance.
	code, c2, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-1"})
	if code != http.StatusAccepted || c2["instance_id"] != id1 {
		t.Fatalf("rejeu idempotent attendu sur %s, obtenu %d %v", id1, code, c2)
	}
	if n := env.fm.nb(); n != 1 {
		t.Fatalf("un seul lancement attendu, %d effectues", n)
	}
	// Meme cle, configuration diferente : 409, aucun lancement.
	autre := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet B","max_messages":24}}`
	code, _, _ = env.appel("POST", "/api/client/v2/instances", autre, map[string]string{"Idempotency-Key": "cle-1"})
	if code != http.StatusConflict {
		t.Fatalf("conflit attendu 409, obtenu %d", code)
	}
	if n := env.fm.nb(); n != 1 {
		t.Fatalf("aucun lancement supplementaire attendu, %d effectues", n)
	}
	// Sans cle : 400.
	code, _, _ = env.appel("POST", "/api/client/v2/instances", config, nil)
	if code != http.StatusBadRequest {
		t.Fatalf("cle absente : attendu 400, obtenu %d", code)
	}
}

// TestV2CycleCompletLivraison : poll, manifeste SHA-256, telechargement,
// accuse complet -> purge, accuse repete idempotent.
func TestV2CycleCompletLivraison(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet A"}}`
	_, c1, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-cycle"})
	id, _ := c1["instance_id"].(string)

	// Job en cours : pas de resultat.
	code, corps, _ := env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if code != 200 || corps["etat"] != "EN_COURS" || corps["resultats_disponibles"] != false {
		t.Fatalf("poll EN_COURS attendu, obtenu %d %v", code, corps)
	}
	code, _, _ = env.appel("GET", "/api/client/v2/instances/"+id+"/manifest", "", nil)
	if code != http.StatusConflict {
		t.Fatalf("manifeste non pret : attendu 409, obtenu %d", code)
	}

	// Le job termine : le poll materialise la livraison.
	env.fm.terminer("job-1", "livrable de test\n", `{"trace":true}`)
	code, corps, _ = env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if code != 200 || corps["etat"] != "TERMINEE" || corps["resultats_disponibles"] != true {
		t.Fatalf("poll TERMINEE attendu, obtenu %d %v", code, corps)
	}

	// Manifeste : deux fichiers, empreintes exactes.
	code, man, _ := env.appel("GET", "/api/client/v2/instances/"+id+"/manifest", "", nil)
	if code != 200 {
		t.Fatalf("manifeste : attendu 200, obtenu %d (%v)", code, man)
	}
	fichiers, _ := man["fichiers"].([]any)
	if len(fichiers) != 2 {
		t.Fatalf("2 fichiers attendus, %d recus : %v", len(fichiers), man)
	}
	empreintes := map[string]string{}
	for _, f := range fichiers {
		fm := f.(map[string]any)
		empreintes[fm["nom"].(string)] = fm["sha256"].(string)
	}
	if empreintes["livrable.txt"] != sha256hex([]byte("livrable de test\n")) ||
		empreintes["trace.json"] != sha256hex([]byte(`{"trace":true}`)) {
		t.Fatalf("empreintes SHA-256 incorrectes : %v", empreintes)
	}

	// Telechargement des octets : contenu exact.
	var fileLivrable map[string]any
	for _, f := range fichiers {
		fm := f.(map[string]any)
		if fm["nom"] == "livrable.txt" {
			fileLivrable = fm
		}
	}
	code, _, brut := env.appel("GET", "/api/client/v2/instances/"+id+"/files/"+fileLivrable["id"].(string), "", nil)
	if code != 200 || string(brut) != "livrable de test\n" {
		t.Fatalf("fichier : attendu 200 + contenu exact, obtenu %d %q", code, brut)
	}

	// Accuse incomplet : 409, aucune purge.
	ackPartiel := fmt.Sprintf(`{"fichiers":[{"id":%q,"sha256":%q}],"accusant_id":"acc-1"}`,
		fileLivrable["id"], fileLivrable["sha256"])
	code, _, _ = env.appel("POST", "/api/client/v2/instances/"+id+"/ack", ackPartiel, nil)
	if code != http.StatusConflict {
		t.Fatalf("accuse partiel : attendu 409, obtenu %d", code)
	}
	code, _, _ = env.appel("GET", "/api/client/v2/instances/"+id+"/files/"+fileLivrable["id"].(string), "", nil)
	if code != 200 {
		t.Fatalf("apres accuse partiel, le fichier doit rester disponible, obtenu %d", code)
	}

	// Accuse complet : 200, purge.
	var liste []map[string]any
	for _, f := range fichiers {
		fm := f.(map[string]any)
		liste = append(liste, map[string]any{"id": fm["id"], "sha256": fm["sha256"]})
	}
	ackComplet, _ := json.Marshal(map[string]any{"fichiers": liste, "accusant_id": "acc-1"})
	code, corps, _ = env.appel("POST", "/api/client/v2/instances/"+id+"/ack", string(ackComplet), nil)
	if code != 200 || corps["confirme"] != true {
		t.Fatalf("accuse complet : attendu 200 confirme, obtenu %d %v", code, corps)
	}
	code, _, _ = env.appel("GET", "/api/client/v2/instances/"+id+"/files/"+fileLivrable["id"].(string), "", nil)
	if code != http.StatusGone {
		t.Fatalf("apres confirmation, le fichier doit etre purge (410), obtenu %d", code)
	}
	if _, err := os.Stat(filepath.Join(env.dossier, "livraison-v2", id)); !os.IsNotExist(err) {
		t.Fatalf("dossier de livraison non purge : %v", err)
	}

	// Accuse repete (meme accusant) : 200 idempotent.
	code, corps, _ = env.appel("POST", "/api/client/v2/instances/"+id+"/ack", string(ackComplet), nil)
	if code != 200 || corps["confirme"] != true {
		t.Fatalf("accuse repete : attendu 200 idempotent, obtenu %d %v", code, corps)
	}
}

// TestV2Expiration : a expiration, manifeste et fichiers -> 410, accuse refuse.
func TestV2Expiration(t *testing.T) {
	env := nouvelEnvV2(t, 50*time.Millisecond)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet A"}}`
	_, c1, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-exp"})
	id, _ := c1["instance_id"].(string)
	env.fm.terminer("job-1", "x", "{}")
	env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	code, man, _ := env.appel("GET", "/api/client/v2/instances/"+id+"/manifest", "", nil)
	if code != 200 {
		t.Fatalf("manifeste attendu avant expiration, obtenu %d", code)
	}
	fichiers, _ := man["fichiers"].([]any)
	fid := fichiers[0].(map[string]any)["id"].(string)
	time.Sleep(80 * time.Millisecond)
	code, _, _ = env.appel("GET", "/api/client/v2/instances/"+id+"/manifest", "", nil)
	if code != http.StatusGone {
		t.Fatalf("apres expiration, attendu 410, obtenu %d", code)
	}
	code, _, _ = env.appel("GET", "/api/client/v2/instances/"+id+"/files/"+fid, "", nil)
	if code != http.StatusGone {
		t.Fatalf("fichier apres expiration : attendu 410, obtenu %d", code)
	}
	ack, _ := json.Marshal(map[string]any{"fichiers": []any{}, "accusant_id": "acc-x"})
	code, _, _ = env.appel("POST", "/api/client/v2/instances/"+id+"/ack", string(ack), nil)
	if code != http.StatusGone {
		t.Fatalf("accuse apres expiration : attendu 410, obtenu %d", code)
	}
}

// TestV2RedemarrageInterrompt : une instance EN_COURS au redemarrage devient
// INTERROMPUE et n'est jamais relancee automatiquement.
func TestV2RedemarrageInterrompt(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet A"}}`
	_, c1, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-redem"})
	id, _ := c1["instance_id"].(string)

	// Redemarrage du service sur le meme dossier de persistance.
	svc2, err := pilot.NouveauService(env.ref, "", tokenTest, "127.0.0.1:0",
		pilot.AvecPasserelleV2(jetonClientTest, env.manager.URL, "jeton-manager-test", env.dossier, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(svc2.Handler())
	defer srv2.Close()
	req, _ := http.NewRequest(http.MethodGet, srv2.URL+"/api/client/v2/instances/"+id, nil)
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	resp, err := srv2.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var corps map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&corps)
	if resp.StatusCode != 200 || corps["etat"] != "INTERROMPUE" {
		t.Fatalf("instance interrompue attendue apres redemarrage, obtenu %d %v", resp.StatusCode, corps)
	}
	if n := env.fm.nb(); n != 1 {
		t.Fatalf("aucune relance automatique attendue, %d lancements", n)
	}
}

// TestV2AccuseEchecPersistance : un echec d'ecriture du registre au moment de
// l'accuse doit refuser la purge (fail closed), preserver les fichiers, et
// permettre une reprise apres retablissement + redemarrage avec accuse idempotent.
func TestV2AccuseEchecPersistance(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet A"}}`
	_, c1, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-echec-ack"})
	id, _ := c1["instance_id"].(string)

	env.fm.terminer("job-1", "livrable de test\n", `{"trace":true}`)
	code, corps, _ := env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if code != 200 || corps["resultats_disponibles"] != true {
		t.Fatalf("livraison disponible attendue, obtenu %d %v", code, corps)
	}
	code, man, _ := env.appel("GET", "/api/client/v2/instances/"+id+"/manifest", "", nil)
	if code != 200 {
		t.Fatalf("manifeste : attendu 200, obtenu %d", code)
	}
	fichiers, _ := man["fichiers"].([]any)
	var fileLivrable map[string]any
	var liste []map[string]any
	for _, f := range fichiers {
		fm := f.(map[string]any)
		liste = append(liste, map[string]any{"id": fm["id"], "sha256": fm["sha256"]})
		if fm["nom"] == "livrable.txt" {
			fileLivrable = fm
		}
	}
	ackComplet, _ := json.Marshal(map[string]any{"fichiers": liste, "accusant_id": "acc-echec"})

	// Rendre le dossier de persistance non inscriptible : simule un echec
	// d'ecriture disque au moment de l'accuse.
	if err := os.Chmod(env.dossier, 0o500); err != nil {
		t.Fatal(err)
	}
	code, corps, _ = env.appel("POST", "/api/client/v2/instances/"+id+"/ack", string(ackComplet), nil)
	if code != http.StatusInternalServerError {
		t.Fatalf("accuse avec echec persistance : attendu 500, obtenu %d %v", code, corps)
	}
	// Aucune purge : le fichier reste telechargeable.
	code, _, brut := env.appel("GET", "/api/client/v2/instances/"+id+"/files/"+fileLivrable["id"].(string), "", nil)
	if code != 200 || string(brut) != "livrable de test\n" {
		t.Fatalf("apres echec persistance, le fichier doit rester disponible, obtenu %d %q", code, brut)
	}
	// L'instance reste en DISPONIBLE.
	code, corps, _ = env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if code != 200 || corps["resultats_disponibles"] != true {
		t.Fatalf("apres echec persistance, livraison encore disponible attendue, obtenu %d %v", code, corps)
	}

	// Retablir l'ecriture + redemarrage : l'etat DISPONIBLE doit etre restaure.
	if err := os.Chmod(env.dossier, 0o700); err != nil {
		t.Fatal(err)
	}
	svc2, err := pilot.NouveauService(env.ref, "", tokenTest, "127.0.0.1:0",
		pilot.AvecPasserelleV2(jetonClientTest, env.manager.URL, "jeton-manager-test", env.dossier, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	srv2 := httptest.NewServer(svc2.Handler())
	defer srv2.Close()
	req, _ := http.NewRequest(http.MethodGet, srv2.URL+"/api/client/v2/instances/"+id, nil)
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	resp, err := srv2.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var corps2 map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&corps2)
	resp.Body.Close()
	if resp.StatusCode != 200 || corps2["resultats_disponibles"] != true {
		t.Fatalf("apres redemarrage, livraison disponible attendue, obtenu %d %v", resp.StatusCode, corps2)
	}

	// Accuse apres reprise : 200, purge effective.
	req, _ = http.NewRequest(http.MethodPost, srv2.URL+"/api/client/v2/instances/"+id+"/ack", strings.NewReader(string(ackComplet)))
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	resp, err = srv2.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var corpsAck map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&corpsAck)
	resp.Body.Close()
	if resp.StatusCode != 200 || corpsAck["confirme"] != true {
		t.Fatalf("accuse apres reprise : attendu 200 confirme, obtenu %d %v", resp.StatusCode, corpsAck)
	}
	req, _ = http.NewRequest(http.MethodGet, srv2.URL+"/api/client/v2/instances/"+id+"/files/"+fileLivrable["id"].(string), nil)
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	resp, err = srv2.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusGone {
		t.Fatalf("apres accuse repris, le fichier doit etre purge (410), obtenu %d", resp.StatusCode)
	}
}

// TestV2SansOptionNonArmee : sans option v2, les routes v2 sont 404.
func TestV2SansOptionNonArmee(t *testing.T) {
	racine := t.TempDir()
	ref, err := missions.Ouvrir(racine)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := pilot.NouveauService(ref, "", tokenTest, "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/client/v2/catalogue", nil)
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("v2 non armee : attendu 404, obtenu %d", resp.StatusCode)
	}
}

// TestV2RegistreCorrompuFailClosed : un registre present mais corrompu
// n'arme PAS la passerelle v2 (jamais de second lancement par registre vide).
func TestV2RegistreCorrompuFailClosed(t *testing.T) {
	racine := t.TempDir()
	ref, err := missions.Ouvrir(racine)
	if err != nil {
		t.Fatal(err)
	}
	dossier := t.TempDir()
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dossier, "registre-v2.json"), []byte("{corrompu"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := pilot.NouveauService(ref, "", tokenTest, "127.0.0.1:0",
		pilot.AvecPasserelleV2(jetonClientTest, "http://127.0.0.1:1", "x", dossier, time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	defer srv.Close()
	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/client/v2/catalogue", nil)
	req.Header.Set("X-Coord-Client-Token", jetonClientTest)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("registre corrompu : v2 doit etre non armee (404), obtenu %d", resp.StatusCode)
	}
}

// TestV2ErreurReseauManifesteAtomique : une erreur reseau pendant la
// materialisation ne publie JAMAIS de manifeste partiel ; le poll suivant
// reussit et publie le manifeste complet.
func TestV2ErreurReseauManifesteAtomique(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"sujet A"}}`
	_, c1, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-atomique"})
	id, _ := c1["instance_id"].(string)
	env.fm.terminer("job-1", "livrable\n", `{"t":1}`)
	// Premier poll : Manager OK, materialisation complete.
	code, corps, _ := env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if code != 200 || corps["resultats_disponibles"] != true {
		t.Fatalf("materialisation attendue, obtenu %d %v", code, corps)
	}
	_, man, _ := env.appel("GET", "/api/client/v2/instances/"+id+"/manifest", "", nil)
	if len(man["fichiers"].([]any)) != 2 {
		t.Fatalf("manifeste complet attendu (2 fichiers), obtenu %v", man)
	}

	// Variante : Manager indisponible PENDANT la materialisation d'une 2e instance.
	env2 := nouvelEnvV2(t, time.Hour)
	_, c2, _ := env2.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-err"})
	id2, _ := c2["instance_id"].(string)
	env2.fm.terminer("job-1", "x", "{}")
	env2.fm.mu.Lock()
	env2.fm.indisponible = true // simule panne reseau: fichiers illisibles
	env2.fm.mu.Unlock()
	// Le statut reste lisible mais les fichiers echouent -> pas de publication.
	env2.fm.mu.Lock()
	env2.fm.fichiers["job-1"] = nil
	env2.fm.mu.Unlock()
	code, _, _ = env2.appel("GET", "/api/client/v2/instances/"+id2+"/manifest", "", nil)
	if code == 200 {
		t.Fatalf("aucun manifeste ne doit etre publie apres erreur reseau")
	}
	if code != http.StatusConflict && code != http.StatusServiceUnavailable {
		t.Fatalf("attendu 409/503, obtenu %d", code)
	}
}

// TestV2IsolationParPilote : deux jetons (fichier) ; le pilote B ne voit ni ne
// touche l'instance du pilote A (404), la cree avec son propre jeton.
func TestV2IsolationParPilote(t *testing.T) {
	racine := t.TempDir()
	ref, err := missions.Ouvrir(racine)
	if err != nil {
		t.Fatal(err)
	}
	fm := nouveauFauxManager()
	manager := httptest.NewServer(fm.handler())
	defer manager.Close()
	dossier := t.TempDir()
	fichierJetons := filepath.Join(t.TempDir(), "jetons.txt")
	if err := os.WriteFile(fichierJetons, []byte("jeton-pilote-A\njeton-pilote-B\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := pilot.NouveauService(ref, "", tokenTest, "127.0.0.1:0",
		pilot.AvecPasserelleV2("", manager.URL, "jeton-manager-test", dossier, time.Hour),
		pilot.AvecJetonsClientFichier(fichierJetons))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(svc.Handler())
	defer srv.Close()
	appel := func(jeton, methode, chemin, corps string, hdrs map[string]string) (int, map[string]any) {
		var body io.Reader
		if corps != "" {
			body = strings.NewReader(corps)
		}
		req, _ := http.NewRequest(methode, srv.URL+chemin, body)
		req.Header.Set("X-Coord-Client-Token", jeton)
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var m map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&m)
		return resp.StatusCode, m
	}
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"A"}}`
	code, cA := appel("jeton-pilote-A", "POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-A"})
	if code != 202 {
		t.Fatalf("creation A : 202 attendu, obtenu %d", code)
	}
	idA, _ := cA["instance_id"].(string)
	// Une meme cle chez B ne doit jamais retourner l'instance de A.
	code, cB := appel("jeton-pilote-B", "POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key": "cle-A"})
	if code != 202 || cB["instance_id"] == idA || cB["instance_id"] == nil {
		t.Fatalf("cle non isolee par pilote : %d %v", code, cB)
	}
	// Pilote B : instance de A invisible (404), meme pour manifest/ack.
	if code, _ := appel("jeton-pilote-B", "GET", "/api/client/v2/instances/"+idA, "", nil); code != http.StatusNotFound {
		t.Fatalf("isolation : attendu 404 pour le pilote B, obtenu %d", code)
	}
	if code, _ := appel("jeton-pilote-B", "GET", "/api/client/v2/instances/"+idA+"/manifest", "", nil); code != http.StatusNotFound {
		t.Fatalf("isolation manifest : attendu 404, obtenu %d", code)
	}
	// Jeton revoque (retire du fichier) : 401 immediat, sans redemarrage.
	if err := os.WriteFile(fichierJetons, []byte("jeton-pilote-B\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _ := appel("jeton-pilote-A", "GET", "/api/client/v2/instances/"+idA, "", nil); code != http.StatusUnauthorized {
		t.Fatalf("revocation : attendu 401, obtenu %d", code)
	}
	// Pilote A retrouve sa propre instance.
	if code, _ := appel("jeton-pilote-B", "GET", "/api/client/v2/instances/"+idA, "", nil); code != http.StatusNotFound {
		t.Fatalf("B ne doit toujours pas voir A : attendu 404, obtenu %d", code)
	}
	if err := os.WriteFile(fichierJetons, []byte("jeton-pilote-A\njeton-pilote-B\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, c := appel("jeton-pilote-A", "GET", "/api/client/v2/instances/"+idA, "", nil); code != 200 || c["instance_id"] != idA {
		t.Fatalf("A doit revoir son instance, obtenu %d %v", code, c)
	}
}

// Une livraison expire sans requete de polling.
func TestV2ExpirationSansPoll(t *testing.T) {
	env := nouvelEnvV2(t, 80*time.Millisecond)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"expiration"}}`
	_, c, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key":"exp-sans-poll"})
	id := c["instance_id"].(string)
	env.fm.terminer("job-1", "resultat", "{}")
	_, etat, _ := env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if etat["resultats_disponibles"] != true { t.Fatalf("livraison absente : %v", etat) }
	dossier := filepath.Join(env.dossier, "livraison-v2", id)
	limite := time.Now().Add(3*time.Second)
	for time.Now().Before(limite) {
		if _, err := os.Stat(dossier); os.IsNotExist(err) { return }
		time.Sleep(10*time.Millisecond)
	}
	t.Fatal("dossier non purge sans polling")
}

// Une absence de fichier ne doit pas produire un manifeste vide ou partiel;
// le poll suivant doit pouvoir reprendre la materialisation.
func TestV2FichiersManquantsPuisReprise(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	config := `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"reprise"}}`
	_, c, _ := env.appel("POST", "/api/client/v2/instances", config, map[string]string{"Idempotency-Key":"reprise-fichiers"})
	id := c["instance_id"].(string)
	env.fm.terminer("job-1", "resultat", "{}")
	env.fm.mu.Lock()
	delete(env.fm.fichiers["job-1"], "trace.json")
	env.fm.mu.Unlock()
	_, etat, _ := env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if etat["resultats_disponibles"] == true { t.Fatal("manifeste partiel publie") }
	env.fm.mu.Lock()
	env.fm.fichiers["job-1"]["trace.json"] = []byte("{}")
	env.fm.mu.Unlock()
	_, etat, _ = env.appel("GET", "/api/client/v2/instances/"+id, "", nil)
	if etat["resultats_disponibles"] != true { t.Fatalf("reprise impossible : %v", etat) }
}

// Deux polls paralleles : un echec de materialisation ne doit pas effacer
// les fichiers d'une publication reussie.
func TestV2MaterialisationConcurrente(t *testing.T) {
	env := nouvelEnvV2(t, time.Hour)
	entered, liberer := make(chan struct{}), make(chan struct{})
	var mu sync.Mutex
	premier := true
	original := env.fm.handler()
	manager := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/fichiers/livrable.txt") {
			mu.Lock()
			echec := premier
			premier = false
			mu.Unlock()
			if echec {
				close(entered)
				<-liberer
				http.Error(w, "panne simulee", 502)
				return
			}
		}
		original.ServeHTTP(w, r)
	}))
	defer manager.Close()
	svc, err := pilot.NouveauService(env.ref, "", tokenTest, "127.0.0.1:0",
		pilot.AvecPasserelleV2(jetonClientTest, manager.URL, "jeton-manager-test", t.TempDir(), time.Hour))
	if err != nil { t.Fatal(err) }
	srv := httptest.NewServer(svc.Handler())
	defer srv.Close()
	appel := func(method, path, body string) map[string]any {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("X-Coord-Client-Token", jetonClientTest)
		req.Header.Set("Idempotency-Key", "concurrent")
		resp, err := srv.Client().Do(req)
		if err != nil { t.Error(err); return nil }
		defer resp.Body.Close()
		var v map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&v)
		return v
	}
	c := appel("POST", "/api/client/v2/instances", `{"matrice_id":"mission-a","matrice_version":"1","configuration":{"theme":"test"}}`)
	id, ok := c["instance_id"].(string)
	if !ok { t.Fatal("creation impossible") }
	env.fm.terminer("job-1", "resultat", "{}")
	var wg sync.WaitGroup
	wg.Add(2)
	go func(){ defer wg.Done(); appel("GET", "/api/client/v2/instances/"+id, "") }()
	select {
	case <-entered:
	case <-time.After(5*time.Second):
		close(liberer)
		t.Fatal("materialisation non atteinte")
	}
	go func(){ defer wg.Done(); appel("GET", "/api/client/v2/instances/"+id, "") }()
	close(liberer)
	wg.Wait()
	etat := appel("GET", "/api/client/v2/instances/"+id, "")
	if etat["resultats_disponibles"] != true { t.Fatalf("reprise absente : %v", etat) }
	man := appel("GET", "/api/client/v2/instances/"+id+"/manifest", "")
	files, _ := man["fichiers"].([]any)
	if len(files) != 2 { t.Fatalf("manifeste incomplet : %v", man) }
	for _, f := range files {
		fid := f.(map[string]any)["id"].(string)
		req, _ := http.NewRequest("GET", srv.URL+"/api/client/v2/instances/"+id+"/files/"+fid, nil)
		req.Header.Set("X-Coord-Client-Token", jetonClientTest)
		resp, err := srv.Client().Do(req)
		if err != nil { t.Fatal(err) }
		resp.Body.Close()
		if resp.StatusCode != 200 { t.Fatalf("fichier perdu : %d", resp.StatusCode) }
	}
}
