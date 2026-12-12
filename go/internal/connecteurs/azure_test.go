// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Recette du profil AZURE (mission M-COORD-AZURE-01, spec v0.3). SERVEURS
// FACTICES LOOPBACK UNIQUEMENT : qualification SIMULÉE, aucune clé réelle,
// aucun compte, 0 €. La qualification RÉELLE d'Azure AI Foundry est une
// recette DISTINCTE (NON_EXÉCUTÉE sans autorisation écrite du pilote).
// Cas d'identité A..D exigés par la spec v0.3 §3.4 :
//
//	A = déploiement émis conforme ET modèle répondant conforme ;
//	B = déploiement ÉMIS vérifié côté serveur factice (= déclaré) ;
//	C = modèle répondant != attendu -> MODELE_DIVERGENT ;
//	D = les deux côtés vérifiés dans la même exécution divergente.
package connecteurs

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"coordengine/internal/adaptateurs"
)

// ---- helpers du profil Azure ----

// vuAzure : requête reçue par le serveur factice (cas B et D).
type vuAzure struct {
	corps  requeteAPI
	apiKey string
	bearer string
	idem   string
	appels atomic.Int32
}

// serveurAzureFactice : loopback ; répond selon statut/corps imposés.
func serveurAzureFactice(t *testing.T, statut func(n int) int, corpsReponse func() []byte) (*httptest.Server, *vuAzure) {
	t.Helper()
	var vu vuAzure
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(vu.appels.Add(1))
		_ = json.NewDecoder(r.Body).Decode(&vu.corps)
		vu.apiKey = r.Header.Get("api-key")
		vu.bearer = r.Header.Get("Authorization")
		vu.idem = r.Header.Get("Idempotency-Key")
		code := http.StatusOK
		if statut != nil {
			code = statut(n)
		}
		if code != http.StatusOK {
			if corpsReponse != nil {
				w.WriteHeader(code)
				w.Write(corpsReponse())
				return
			}
			w.WriteHeader(code)
			return
		}
		w.Write(corpsReponse())
	}))
	t.Cleanup(srv.Close)
	return srv, &vu
}

// configAzureServeur : configuration SIMULEE pointant sur un factice loopback.
func configAzureServeur(url string) *Config {
	return &Config{Mode: ModeSimule, Fournisseurs: []ConfigFournisseur{{
		ID: "azure", Endpoint: url, Modele: "deploiement-test",
		ModeleSousJacentAttendu: "modele-sous-jacent-test",
		Format:                  "openai", Profil: ProfilAzure,
		TimeoutMS: 5000, TailleMaxReponse: 65536, RetraitsMax: 0,
	}}}
}

// pointAzure : connecteur azure depuis une configuration.
func pointAzure(t *testing.T, cfg *Config) *HTTPEndPoint {
	t.Helper()
	p, err := cfg.NouveauHTTPEndPoint("azure")
	if err != nil {
		t.Fatalf("connecteur azure : %v", err)
	}
	return p
}

// reponseAzure : réponse compatible OpenAI d'Azure.
func reponseAzure(content, modele string, jetons int, finish string) []byte {
	b, _ := json.Marshal(map[string]any{
		"model": modele,
		"choices": []any{map[string]any{
			"message":       map[string]any{"content": content},
			"finish_reason": finish,
		}},
		"usage": map[string]any{"total_tokens": jetons},
	})
	return b
}

// chargerAzure : ChargerConfig depuis un fichier temporaire.
func chargerAzure(t *testing.T, cfg Config) (*Config, error) {
	t.Helper()
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal : %v", err)
	}
	p := filepath.Join(t.TempDir(), "config-azure.json")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatalf("écriture config : %v", err)
	}
	return ChargerConfig(p)
}

// ---- A1 : succès conforme, en-têtes api-key, déploiement émis ----

func TestAzureA1SuccesConformeEntetes(t *testing.T) {
	cle := "az-key-8765432109876543210abcdef"
	t.Setenv("COORD_CLE_AZURE_TEST", cle)
	srv, vu := serveurAzureFactice(t, nil,
		func() []byte { return reponseAzure("SORTIE-AZURE", "modele-sous-jacent-test", 500, "stop") })
	cfg := configAzureServeur(srv.URL)
	cfg.Fournisseurs[0].CleEnv = "COORD_CLE_AZURE_TEST"
	p := pointAzure(t, cfg)

	res, err := p.ExecuterContexte(context.Background(), "executer", "tâche COORD", "cle-idem-1")
	if err != nil {
		t.Fatalf("exécution : %v", err)
	}
	if res.Sortie != "SORTIE-AZURE" || res.Jetons != 500 {
		t.Fatalf("résultat inattendu : %+v", res)
	}
	if vu.apiKey != cle {
		t.Fatalf("en-tête api-key absent/incorrect : %q", vu.apiKey)
	}
	if vu.bearer != "" {
		t.Fatalf("Authorization Bearer NE DOIT PAS être émis pour azure : %q", vu.bearer)
	}
	if vu.idem == "" {
		t.Fatalf("Idempotency-Key absent")
	}
	// Cas B (émission) : le champ model émis est le DÉPLOIEMENT, jamais le
	// modèle sous-jacent.
	if vu.corps.Model != "deploiement-test" {
		t.Fatalf("model émis %q != déploiement déclaré", vu.corps.Model)
	}
}

// ---- A2 : cas C — modèle répondant divergent -> MODELE_DIVERGENT ----

func TestAzureA2ModeleDivergent(t *testing.T) {
	srv, _ := serveurAzureFactice(t, nil,
		func() []byte { return reponseAzure("SORTIE", "autre-modele-hacker", 500, "stop") })
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-2")
	if err == nil || !strings.Contains(err.Error(), "MODELE_DIVERGENT") {
		t.Fatalf("MODELE_DIVERGENT attendu, eu : %v", err)
	}
}

// ---- A3 : identité répondante absente -> refus fail closed ----

func TestAzureA3IdentiteAbsente(t *testing.T) {
	srv, _ := serveurAzureFactice(t, nil,
		func() []byte { return reponseAzure("SORTIE", "", 500, "stop") })
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-3")
	if err == nil || !strings.Contains(err.Error(), "MODELE_DIVERGENT") {
		t.Fatalf("MODELE_DIVERGENT (absence) attendu, eu : %v", err)
	}
}

// ---- A4 : cas D — déploiement émis vérifié ET réponse divergente ----

func TestAzureA4DeploiementEmisEtDivergence(t *testing.T) {
	srv, vu := serveurAzureFactice(t, nil,
		func() []byte { return reponseAzure("SORTIE", " modele-eta", 100, "stop") })
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-4")
	if err == nil || !strings.Contains(err.Error(), "MODELE_DIVERGENT") {
		t.Fatalf("MODELE_DIVERGENT attendu, eu : %v", err)
	}
	if vu.corps.Model != "deploiement-test" {
		t.Fatalf("cas D : model émis %q != déploiement déclaré", vu.corps.Model)
	}
}

// ---- A5 : CHARGE_INCOMPLETE — paire déploiement/modèle exigée au chargement ----

func TestAzureA5ChargeIncomplete(t *testing.T) {
	cfg := *configAzureServeur("https://exemple.openai.azure.com")
	cfg.Fournisseurs[0].ModeleSousJacentAttendu = ""
	_, err := chargerAzure(t, cfg)
	if err == nil || !strings.Contains(err.Error(), "CHARGE_INCOMPLETE") {
		t.Fatalf("CHARGE_INCOMPLETE attendu, eu : %v", err)
	}
	cfg2 := *configAzureServeur("https://exemple.openai.azure.com")
	cfg2.Fournisseurs[0].Modele = ""
	_, err = chargerAzure(t, cfg2)
	if err == nil || !strings.Contains(err.Error(), "CHARGE_INCOMPLETE") {
		t.Fatalf("CHARGE_INCOMPLETE (déploiement) attendu, eu : %v", err)
	}
}

// ---- A6 : profil azure exigé au format openai ----

func TestAzureA6ProfilExigeFormatOpenai(t *testing.T) {
	cfg := *configAzureServeur("https://exemple.openai.azure.com")
	cfg.Fournisseurs[0].Format = "anthropic"
	_, err := chargerAzure(t, cfg)
	if err == nil || !strings.Contains(err.Error(), "profil azure") {
		t.Fatalf("refus format attendu, eu : %v", err)
	}
}

// ---- A7 : ERREUR_QUOTA — 429 code quota, retrait borné, libellé Annexe A ----

func TestAzureA7ErreurQuota(t *testing.T) {
	srv, _ := serveurAzureFactice(t,
		func(n int) int { return http.StatusTooManyRequests },
		func() []byte {
			b, _ := json.Marshal(map[string]any{
				"error": map[string]any{"code": "429", "message": "Quota exceeded for the deployment"}})
			return b
		})
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-7")
	if err == nil || !strings.Contains(err.Error(), "ERREUR_QUOTA") {
		t.Fatalf("ERREUR_QUOTA attendu, eu : %v", err)
	}
}

// ---- A8 : REFUS_FOURNISSEUR — 400 content_filter, sans exposition du contenu ----

func TestAzureA8ContentFilter(t *testing.T) {
	corpsFiltre := "le contenu filtré ne doit jamais être exposé"
	srv, _ := serveurAzureFactice(t,
		func(n int) int { return http.StatusBadRequest },
		func() []byte {
			b, _ := json.Marshal(map[string]any{
				"error": map[string]any{"code": "content_filter", "message": corpsFiltre}})
			return b
		})
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-8")
	if err == nil || !strings.Contains(err.Error(), "REFUS_FOURNISSEUR") {
		t.Fatalf("REFUS_FOURNISSEUR attendu, eu : %v", err)
	}
	if err != nil && strings.Contains(err.Error(), corpsFiltre) {
		t.Fatalf("le contenu filtré a été exposé dans l'erreur : %v", err)
	}
}

// ---- A9 : CLE_REFUSEE — 401 ----

func TestAzureA9CleRefusee(t *testing.T) {
	srv, _ := serveurAzureFactice(t, func(n int) int { return http.StatusUnauthorized }, nil)
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-9")
	if err == nil || !strings.Contains(err.Error(), "CLE_REFUSEE") {
		t.Fatalf("CLE_REFUSEE attendu, eu : %v", err)
	}
}

// ---- A10 : APPEL_REEL_REFUSE — 404 deployment not found ----

func TestAzureA10DeploymentAbsent(t *testing.T) {
	srv, _ := serveurAzureFactice(t, func(n int) int { return http.StatusNotFound }, nil)
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-10")
	if err == nil || !strings.Contains(err.Error(), "APPEL_REEL_REFUSE") {
		t.Fatalf("APPEL_REEL_REFUSE attendu, eu : %v", err)
	}
}

// ---- A11 : FIN_NON_NOMINAL — stop-only ----

func TestAzureA11FinNonNominale(t *testing.T) {
	srv, _ := serveurAzureFactice(t, nil,
		func() []byte { return reponseAzure("SORTIE", "modele-sous-jacent-test", 500, "length") })
	p := pointAzure(t, configAzureServeur(srv.URL))
	_, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-11")
	if err == nil || !strings.Contains(err.Error(), "FIN_NON_NOMINAL") {
		t.Fatalf("FIN_NON_NOMINAL attendu, eu : %v", err)
	}
}

// ---- A12 : usage total absent -> repli prompt+completion du fournisseur ----

func TestAzureA12UsageRepli(t *testing.T) {
	corps, _ := json.Marshal(map[string]any{
		"model": "modele-sous-jacent-test",
		"choices": []any{map[string]any{
			"message":       map[string]any{"content": "SORTIE"},
			"finish_reason": "stop",
		}},
		"usage": map[string]any{"prompt_tokens": 120, "completion_tokens": 80},
	})
	srv, _ := serveurAzureFactice(t, nil, func() []byte { return corps })
	p := pointAzure(t, configAzureServeur(srv.URL))
	res, err := p.ExecuterContexte(context.Background(), "executer", "tâche", "cle-12")
	if err != nil {
		t.Fatalf("exécution : %v", err)
	}
	if res.Jetons != 200 {
		t.Fatalf("jetons repli attendus 200, eu %d", res.Jetons)
	}
}

// ---- A13 : estimation monétaire partagée (TARIF_INCONNU fail closed) ----

func TestAzureA13EnveloppeTARIF_INCONNU(t *testing.T) {
	srv, _ := serveurAzureFactice(t, nil,
		func() []byte { return reponseAzure("S", "modele-sous-jacent-test", 1, "stop") })
	cfg := configAzureServeur(srv.URL)
	cfg.Fournisseurs[0].TarifEntreeCentimesParMillion = 0
	p := pointAzure(t, cfg)
	_, err := p.EstimationCentimesSur()
	if err == nil || !strings.Contains(err.Error(), "TARIF_INCONNU") {
		t.Fatalf("TARIF_INCONNU attendu, eu : %v", err)
	}
	cfg.Fournisseurs[0].TarifEntreeCentimesParMillion = 100
	cfg.Fournisseurs[0].TarifSortieCentimesParMillion = 300
	cfg.Fournisseurs[0].TarifRequeteCentimes = 1
	cfg.Fournisseurs[0].JetonsEntreeMaxParTentative = 1000
	cfg.Fournisseurs[0].JetonsSortieMaxParTentative = 1000
	p2 := pointAzure(t, cfg)
	env, err := p2.EstimationCentimesSur()
	if err != nil {
		t.Fatalf("enveloppe : %v", err)
	}
	if env != 3 {
		t.Fatalf("enveloppe attendue = 3 centimes (ceil entree 1 + ceil sortie 1 + requete 1), eu %d", env)
	}
	_ = adaptateurs.Resultat{}
}
