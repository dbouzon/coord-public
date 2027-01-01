// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Harnais de release v0.7 : recettes §11 restantes avant immatriculation —
// n°7 (révocation), n°8 (séparation rail/amont), n°12 (confidentialité),
// n°13 (défi non facturable), n°17 (observabilité), n°23 (erreurs sans
// fuite). Vérification seule : aucun comportement nouveau attendu.
// Horloge contrôlée, aucun réseau, aucun LLM, 0 €.
// nouvelAnnuaireHorloge préinscrit app@atelier et svc@atelier.

package annuaire

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Recette 7 : un heartbeat reçu après révocation ne réactive pas la fiche ;
// le participant révoqué est omis de l'instantané hello. La révocation est
// un geste administrateur (§3.4), simulée ici par affectation directe comme
// en incrément 5.
func TestRecette7RevocationNeReactivePas(t *testing.T) {
	base := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier", "autre@atelier")
	if err := a.Inscrire("application", "autre@atelier", "Autre"); err != nil {
		t.Fatal(err)
	}
	p, _ := a.TraiterDemande(heartbeatPayload("r1"), "r1", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK {
		t.Fatal(p)
	}
	a.mu.Lock()
	a.part["app@atelier"].railStatus = "revoked"
	a.mu.Unlock()
	nbJournal := len(a.Evenements())
	p2, _ := a.TraiterDemande(heartbeatPayload("r2"), "r2", "app@atelier")
	e := statutErreur(t, p2)
	if e.Code != CodeNotAuthorized || !strings.Contains(e.Motif, "revoked") {
		t.Fatalf("heartbeat après révocation doit être refusé : %+v", e)
	}
	if len(a.Evenements()) != nbJournal {
		t.Fatalf("aucun événement de présence après révocation : %+v", a.Evenements()[nbJournal:])
	}
	a.mu.Lock()
	st := a.part["app@atelier"].railStatus
	a.mu.Unlock()
	if st != "revoked" {
		t.Fatalf("la fiche ne doit pas être réactivée : %s", st)
	}
	// Le révoqué est omis de l'instantané servi à un autre participant.
	p3, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"r3","page_size":10,"include":{"access_for_requester":true}}`, "r3", "autre@atelier")
	var hr Reponse
	if json.Unmarshal([]byte(p3), &hr) != nil {
		t.Fatal(p3)
	}
	for _, v := range hr.Participants {
		if v.CoordAddress == "app@atelier" {
			t.Fatalf("le participant révoqué doit être omis de hello : %+v", v)
		}
	}
}

// Recette 8 : rail_status "connected" et upstream_status "unavailable"
// sont simultanément possibles et correctement renvoyés (§3.4).
func TestRecette8RailConnecteEtAmontIndisponible(t *testing.T) {
	base := time.Date(2026, 12, 11, 13, 10, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier")
	hb := `{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"h1","upstream_status":"unavailable"}`
	p, _ := a.TraiterDemande(hb, "h1", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK {
		t.Fatal(p)
	}
	v := statutViaHello(t, a, "h2")
	if v.Presence.RailStatus != "connected" || v.Presence.UpstreamStatus != "unavailable" {
		t.Fatalf("connected et unavailable doivent coexister : %+v", v.Presence)
	}
}

// Recette 12 : vérification automatisée qu'aucun jeton, clé, prompt,
// payload, cookie ou chemin privé ne figure dans les réponses et les
// événements ; les motifs du journal sont des codes génériques fermés.
func TestRecette12AucunSecretDansReponsesEtJournal(t *testing.T) {
	base := time.Date(2026, 12, 11, 13, 20, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier", "conn@atelier")
	if err := a.Inscrire("ai_connector", "conn@atelier", "Connecteur"); err != nil {
		t.Fatal(err)
	}
	scenario := []struct{ payload, rid, requester string }{
		{heartbeatPayload("c1"), "c1", "app@atelier"},
		{`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"c2","upstream_status":"degraded"}`, "c2", "conn@atelier"},
		{`{"extension":"coord.directory.v1","operation":"hello","request_id":"c3","page_size":50,"include":{"capabilities":true,"versions":true,"history_summary":true,"access_for_requester":true}}`, "c3", "app@atelier"},
		{`{"extension":"coord.directory.v1","operation":"history","request_id":"c4","page_size":50}`, "c4", "app@atelier"},
		{`{"extension":"coord.directory.v1","operation":"operation.inconnue","request_id":"c5"}`, "c5", "app@atelier"},
	}
	interdits := []string{
		"sk-", "AIza", "Bearer", "secret", "jeton", "password",
		"mot de passe", "cookie", "prompt", "/tmp/", ".sqlite", "goroutine",
	}
	for _, s := range scenario {
		p, _ := a.TraiterDemande(s.payload, s.rid, s.requester)
		bas := strings.ToLower(p)
		for _, mot := range interdits {
			if strings.Contains(bas, strings.ToLower(mot)) {
				t.Fatalf("fuite %q dans la réponse %s : %s", mot, s.rid, p)
			}
		}
	}
	raw, err := json.Marshal(a.Evenements())
	if err != nil {
		t.Fatal(err)
	}
	bas := strings.ToLower(string(raw))
	for _, mot := range interdits {
		if strings.Contains(bas, strings.ToLower(mot)) {
			t.Fatalf("fuite %q dans le journal : %s", mot, raw)
		}
	}
	// Les motifs du journal sont des codes génériques fermés (§6, §7).
	codeFerme := regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
	for _, e := range a.Evenements() {
		if e.Raison != "" && !codeFerme.MatchString(e.Raison) {
			t.Fatalf("motif de journal non générique : %+v", e)
		}
	}
}

// recetteInterditsSources : motifs interdits dans les sources de production
// du paquet (recettes 13 et 17), même méthode de scan que la recette 22.
func recetteInterditsSources(t *testing.T, interdits []string, minuscules bool) {
	t.Helper()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range ents {
		nom := ent.Name()
		if !strings.HasSuffix(nom, ".go") || strings.HasSuffix(nom, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", nom))
		if err != nil {
			t.Fatal(err)
		}
		corps := string(raw)
		if minuscules {
			corps = strings.ToLower(corps)
		}
		for _, mot := range interdits {
			if strings.Contains(corps, mot) {
				t.Fatalf("%s contient %q (interdit)", nom, mot)
			}
		}
	}
}

// Recette 13 : le défi de présence n'appelle aucun endpoint de génération
// ni d'action métier — preuve par scan : le paquet de production ne contient
// aucun accès réseau ni exécution externe.
func TestRecette13DefisSansEndpointFacturable(t *testing.T) {
	recetteInterditsSources(t, []string{
		`"net/http"`, `"os/exec"`, "http.Post", "http.Get",
		"chat/completions", "api.openai", "api.mistral", "generativelanguage",
	}, false)
}

// Recette 17 : compteurs sans labels à cardinalité non bornée — le paquet
// n'expose aucune métrique ; les compteurs internes (quotas, défis,
// instantanés, curseurs) ne deviennent jamais des labels portant adresses
// ou identifiants de paquets.
func TestRecette17PasDeLabelsNonBornes(t *testing.T) {
	recetteInterditsSources(t, []string{
		"prometheus", "expvar", "/metrics", "metrics_addr",
	}, true)
}

// Recette 23 : pour chaque code d'erreur, aucune adresse d'un autre
// participant, fiche masquée, chemin interne ou texte système n'apparaît
// dans le payload d'erreur. Les valeurs échoées sont celles du demandeur.
func TestRecette23ErreursSansFuite(t *testing.T) {
	base := time.Date(2026, 12, 11, 13, 30, 0, 0, time.UTC)
	a, _ := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier", "autre@atelier")
	if err := a.Inscrire("application", "autre@atelier", "Autre"); err != nil {
		t.Fatal(err)
	}
	demandes := []struct{ payload, rid string }{
		{`{"extension":"coord.directory.v1","operation":"operation.inconnue","request_id":"e1"}`, "e1"},
		{`{"extension":"coord.directory.v1","operation":"hello","request_id":"e2","filters":{"participant_type":["robot"]}}`, "e2"},
		{`{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"e3","upstream_status":"zombie"}`, "e3"},
		{`{"extension":"coord.directory.v1","operation":"history","request_id":"e4","event_types":["spam"]}`, "e4"},
		{`{"extension":"coord.directory.v1","operation":"hello","request_id":"e5","page_size":999}`, "e5"},
		{`{"extension":"coord.directory.v1","operation":"presence.response","request_id":"e6","challenge_id":"ch-00000001"}`, "e6"},
	}
	fuites := []string{
		"autre@atelier", "Autre", "sqlite", "sql:", "database",
		"goroutine", "panic", ".go:", "/home/",
	}
	for _, d := range demandes {
		p, _ := a.TraiterDemande(d.payload, d.rid, "app@atelier")
		e := statutErreur(t, p)
		if e.Code == CodeOK {
			t.Fatalf("la demande %s devait échouer : %s", d.rid, p)
		}
		for _, fuite := range fuites {
			if strings.Contains(e.Motif, fuite) {
				t.Fatalf("fuite %q dans le motif de %s : %s", fuite, d.rid, e.Motif)
			}
		}
	}
}
