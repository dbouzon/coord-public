// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette e2e de la migration du chemin Gemini vers LLMBridge
// (M-COORD-HUB-GEM-01, issue #86, écart bloquant §11.1 SPEC-ARCH-HUB-01).
//
// Le connecteur ProfilGemini pointe sur bridge.py --factice --registre
// (loopback, 0 €, registre T0 réel avec quotas/jetons de la spec §13.2) :
// c'est la preuve que le chemin migré (connecteur -> hub -> fournisseur)
// fonctionne SANS aucun appel fournisseur direct. La transmission du
// reasoning_effort à travers le hub est vérifiée par écho du backend
// factice ; la politique stop-only reste appliquée côté connecteur.
//
// Statut : REEL-sur-factice. La bascule de production (endpoint réel, clé
// fournisseur déplacée vers le hub, egress) est une action pilote.
package connecteurs

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"context"
)

const (
	envJetonT2E2E     = "COORD_T2_JETON_E2E"
	envJetonPiloteE2E = "COORD_PILOTE_JETON_E2E"
	jetonT2E2E        = "jeton-t2-e2e-0123456789abcdef"
	jetonPiloteE2E    = "jeton-pilote-e2e-0123456789"
	modeleGeminiE2E   = "gemini/flash-lite-e2e"
)

// demarrerPontRegistre : bridge.py --factice --registre (registre T0 réel,
// jetons et quotas de la spec §13.2/§13.4), sur port éphémère loopback.
func demarrerPontRegistre(t *testing.T) (adresse string, arreter func()) {
	t.Helper()
	py, ok := pythonDisponible()
	if !ok {
		t.Skip("NON_EXECUTE : python3/python absent (la CI l'exécute réellement)")
	}
	dir := t.TempDir()
	cheminPont := filepath.Join("..", "..", "..", "coord-bridge", "v1.0", "bridge.py")
	if _, err := os.Stat(cheminPont); err != nil {
		t.Fatalf("pont introuvable : %v", err)
	}
	// Config sans secret : chaque cle_env designe une variable. Les
	// destinations sont ECRASEES par --factice (factice/exec, factice/recep,
	// gemini/), dont gemini/ (M-COORD-HUB-GEM-01).
	cfg := `{
	  "version": "coord.llm.v1",
	  "bornes": {"corps_max_octets": 2097152, "delai_backend_s": 60},
	  "destinations": {
	    "gemini/": {"api_base": "https://generativelanguage.googleapis.com/v1beta", "cle_env": "COORD_BRIDGE_CLE_FACTICE"}
	  },
	  "jetons": {"t2": "COORD_T2_JETON_E2E"},
	  "quotas": {
	    "t2": {"gemini/": {"appels": 40, "entree": 200000, "sortie": 20000, "concurrence": 1}}
	  },
	  "agreges": {
	    "gemini/": {"appels": 50, "entree": 220000, "sortie": 30000, "indetermines": 5}
	  }
	}`
	cheminCfg := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cheminCfg, []byte(cfg), 0o600); err != nil {
		t.Fatalf("config e2e : %v", err)
	}
	cheminReg := filepath.Join(dir, "registre.db")
	cmd := exec.Command(py, cheminPont, "--factice", "--port", "0",
		"--jeton-env", envJetonT2E2E,
		"--registre", cheminReg,
		"--jeton-pilote-env", envJetonPiloteE2E,
		"--config", cheminCfg)
	cmd.Env = append(os.Environ(),
		envJetonT2E2E+"="+jetonT2E2E,
		envJetonPiloteE2E+"="+jetonPiloteE2E,
		"COORD_BRIDGE_CLE_FACTICE=factice-cle-e2e",
		// Cle du magasin chiffre des resultats (§6.5) : valeur de test.
		"COORD_MAGASIN_CLE=cle-magasin-e2e-0123456789abcdef")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout impossible : %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("pont non démarré : %v", err)
	}
	arreter = func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
	t.Cleanup(arreter)
	ligne, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || !strings.HasPrefix(strings.TrimSpace(ligne), "BRIDGE_PRET ") {
		arreter()
		t.Fatalf("marqueur BRIDGE_PRET absent : %q (err %v)", ligne, err)
	}
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(ligne),
		"BRIDGE_PRET ")), arreter
}

// TestGeminiCheminMigreHub : le profil Gemini passe par le hub coord.llm.v1
// (registre T0), avec reasoning_effort transmis, max_tokens explicite,
// X-Coord-Mission et rejeu idempotent ; aucun appel fournisseur direct.
func TestGeminiCheminMigreHub(t *testing.T) {
	t.Setenv(envJetonT2E2E, jetonT2E2E) // la clé du connecteur EST le jeton
	// consommateur t2 du hub (§13.2), jamais une clé fournisseur.
	adresse, _ := demarrerPontRegistre(t)
	endpoint := "http://" + adresse + "/v1/chat/completions"

	cfg := &Config{Mode: ModeSimule, Fournisseurs: []ConfigFournisseur{{
		ID: "gemini-hub", Endpoint: endpoint, Modele: modeleGeminiE2E,
		Format: "openai", Profil: ProfilGemini, Raisonnement: "low",
		CleEnv: envJetonT2E2E, TimeoutMS: 15000, TailleMaxReponse: 65536,
		RetraitsMax: 0, JetonsSortieMaxParTentative: 1000,
	}}}
	p, err := cfg.NouveauHTTPEndPoint("gemini-hub")
	if err != nil {
		t.Fatalf("connecteur gemini-hub : %v", err)
	}
	ctx, annuler := context.WithTimeout(context.Background(), 30*time.Second)
	defer annuler()

	cle := "e2e-gemini-cle-0001"
	res, err := p.ExecuterContexte(ctx, "executer",
		"Résumer la migration du chemin Gemini en une ligne.", cle)
	if err != nil {
		t.Fatalf("exécution à travers le hub : %v", err)
	}
	if !strings.Contains(res.Sortie, "EFFORT=low") {
		t.Fatalf("reasoning_effort non transmis à travers le hub : %q", res.Sortie)
	}
	if res.Jetons <= 0 {
		t.Fatalf("usage absent (fail closed) : %+v", res)
	}

	// Rejeu de la MÊME cle : idempotence du registre T0 (aucun nouvel appel
	// amont, résultat conservé), même verdict côté connecteur.
	res2, err := p.ExecuterContexte(ctx, "executer",
		"Résumer la migration du chemin Gemini en une ligne.", cle)
	if err != nil {
		t.Fatalf("rejeu idempotent : %v", err)
	}
	if res2.Sortie != res.Sortie {
		t.Fatalf("le rejeu doit rendre le même résultat : %q vs %q",
			res2.Sortie, res.Sortie)
	}

	// Cle différente : nouvel appel, compté par le registre (quotas §13.2).
	if _, err := p.ExecuterContexte(ctx, "executer",
		"Autre charge, autre cle.", "e2e-gemini-cle-0002"); err != nil {
		t.Fatalf("second appel : %v", err)
	}
}

// TestGeminiHubRefusMaxTokensImplicite : le chargement échoue si le plafond
// de sortie n'est pas explicite (hub : jamais de défaut implicite, §13.3).
func TestGeminiHubRefusMaxTokensImplicite(t *testing.T) {
	cfg := &Config{Mode: ModeSimule, Fournisseurs: []ConfigFournisseur{{
		ID: "gemini-hub", Endpoint: "http://127.0.0.1:1/v1/chat/completions",
		Modele: modeleGeminiE2E, Format: "openai", Profil: ProfilGemini,
		TimeoutMS: 5000, TailleMaxReponse: 65536, RetraitsMax: 0,
	}}}
	if _, err := cfg.NouveauHTTPEndPoint("gemini-hub"); err == nil {
		t.Fatal("jetons_sortie_max_par_tentative absent doit être refusé (fail closed)")
	}
}
