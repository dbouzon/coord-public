// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Moteurs IA via API (mission M-COORD-API-MISTRAL-01, spec v0.3) :
// appels serveur vers Mistral, Anthropic et OpenAI, grille de TROIS
// niveaux = itinéraires de cascade (cadrage → rédaction → critique →
// révision), chaque étape pointant un moteur/modèle DÉFINI EN
// CONFIGURATION (gateway.json, section "moteurs"), jamais en dur.
//
// Règles du pilote implémentées ici :
//   - fail-closed : activer:false par défaut, clé absente ou
//     A_RENSEIGNER_PAR_LE_PILOTE = moteur indisponible (503
//     MOTEUR_DESACTIVE) ; sans AUCUNE clé, repli sur le comportement
//     actuel (script déterministe du moteur démo) ;
//   - vigilance coût : plafond d'appels par mission (défaut 50, refus
//     propre PLAFOND_ATTEINT), alerte préventive à 80 %, journal JSON
//     atomique 0600 (date, mission, niveau, étape, moteur, modèle,
//     jetons, durée, résultat), purge 90 jours, JAMAIS de contenu de
//     mission ni de clé ;
//   - timeouts différenciés (cadrage 60 s, dialogue 30 s), au plus UN
//     nouvel essai en cas d'erreur réseau, essai journalisé ;
//   - relecture de gateway.json (mtime) à chaque création de mission
//     et à chaque appel moteur : la grille se change à chaud ;
//   - escalade Premium bornée à UNE par mission (étape "revision"),
//     comptée au journal ;
//   - stdlib uniquement, clés uniquement dans gateway.json (0640
//     root:coord), jamais dans le front, le dépôt ou les journaux.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"coordengine/internal/clients"
)

const (
	cleMoteurNonRenseignee    = "A_RENSEIGNER_PAR_LE_PILOTE"
	journalMoteurFichier      = "journal-moteurs.json"
	journalMoteurConservation = 90 * 24 * time.Hour
)

// Niveaux connus (spec §3.1) : le client en choisit UN à la création,
// il est stocké dans la définition de mission et ne change plus.
var niveauxMoteursConnus = map[string]bool{"essentiel": true, "avance": true, "premium": true}

// Étapes d'un itinéraire (spec §3.1) : cadrage → rédaction → critique
// → révision (la révision sert d'escalade Premium bornée).
var etapesMoteursConnues = map[string]bool{"cadrage": true, "redaction": true, "critique": true, "revision": true}

type fournisseurMoteurConf struct {
	Activer bool   `json:"activer"`
	CleAPI  string `json:"cle_api"`
	// URLAPI : endpoint de substitution (recette interne, serveurs
	// factices) ; vide = endpoint de production du fournisseur.
	URLAPI string `json:"url_api,omitempty"`
	// MaxTokens : plafond de sortie par appel (défaut 4096).
	// M-COORD-API-ERGO-01 : Ergo débite son raisonnement sur le
	// budget de sortie, défaut 8192 pour ergo_codage.
	MaxTokens int `json:"max_tokens,omitempty"`
	// TimeoutCadrageS / TimeoutDialogueS : overrides optionnels par
	// fournisseur (défaut : valeurs globales de la section moteurs).
	TimeoutCadrageS  int `json:"timeout_cadrage_s,omitempty"`
	TimeoutDialogueS int `json:"timeout_dialogue_s,omitempty"`
}

func (f fournisseurMoteurConf) pret() bool {
	return f.Activer && strings.TrimSpace(f.CleAPI) != "" &&
		strings.TrimSpace(f.CleAPI) != cleMoteurNonRenseignee
}

type etapeMoteurConf struct {
	Moteur string `json:"moteur"`
	Modele string `json:"modele"`
	// Repli (optionnel) : fournisseur de secours de l'étape si le
	// fournisseur principal est désactivé (spec §3.2).
	Repli string `json:"repli,omitempty"`
}

type niveauMoteurConf struct {
	Cadrage   etapeMoteurConf `json:"cadrage"`
	Redaction etapeMoteurConf `json:"redaction"`
	Critique  etapeMoteurConf `json:"critique"`
	Revision  etapeMoteurConf `json:"revision"`
}

func (n niveauMoteurConf) etape(nom string) (etapeMoteurConf, bool) {
	switch nom {
	case "cadrage":
		return n.Cadrage, true
	case "redaction":
		return n.Redaction, true
	case "critique":
		return n.Critique, true
	case "revision":
		return n.Revision, true
	}
	return etapeMoteurConf{}, false
}

type moteursConf struct {
	Mistral              fournisseurMoteurConf       `json:"mistral"`
	MistralCodage        fournisseurMoteurConf       `json:"mistral_codage"`
	Anthropic            fournisseurMoteurConf       `json:"anthropic"`
	Openai               fournisseurMoteurConf       `json:"openai"`
	Gemini               fournisseurMoteurConf       `json:"gemini"`
	Azure4o              fournisseurMoteurConf       `json:"azure-4o"`
	AzureMini            fournisseurMoteurConf       `json:"azure-mini"`
	Azure41              fournisseurMoteurConf       `json:"azure-41"`
	Deepseek             fournisseurMoteurConf       `json:"deepseek"`
	DeepseekRaisonnement fournisseurMoteurConf       `json:"deepseek_raisonnement"`
	DeepseekCodage       fournisseurMoteurConf       `json:"deepseek_codage"`
	Zai                  fournisseurMoteurConf       `json:"zai"`
	Moonshot             fournisseurMoteurConf       `json:"moonshot"`
	Groq                 fournisseurMoteurConf       `json:"groq"`
	GroqRaisonnement     fournisseurMoteurConf       `json:"groq_raisonnement"`
	OpenaiCodage         fournisseurMoteurConf       `json:"openai_codage"`
	Meta                 fournisseurMoteurConf       `json:"meta"`
	MetaCodage           fournisseurMoteurConf       `json:"meta_codage"`
	Xai                  fournisseurMoteurConf       `json:"xai"`
	OpenRouter           fournisseurMoteurConf       `json:"openrouter"`
	ErgoCodage           fournisseurMoteurConf       `json:"ergo_codage"`
	Together             fournisseurMoteurConf       `json:"together"`
	Fireworks            fournisseurMoteurConf       `json:"fireworks"`
	HuggingFace          fournisseurMoteurConf       `json:"huggingface"`
	Ollama               fournisseurMoteurConf       `json:"ollama"`
	Niveaux              map[string]niveauMoteurConf `json:"niveaux"`
	PlafondAppels        int                         `json:"plafond_appels"`
	TimeoutCadrage       int                         `json:"timeout_cadrage"`
	TimeoutDialogue      int                         `json:"timeout_dialogue"`
}

// validerMoteurs : fail-closed au démarrage (main) et à chaque
// relecture à chaud : une section invalide n'est JAMAIS activée.
func validerMoteurs(mc moteursConf) error {
	fournisseurs := mc.fournisseurs()
	for nom, f := range fournisseurs {
		if f.Activer {
			if strings.TrimSpace(f.CleAPI) == "" || strings.TrimSpace(f.CleAPI) == cleMoteurNonRenseignee {
				return fmt.Errorf("moteurs.%s.activer sans cle_api réelle", nom)
			}
			// M-COORD-AZURE-01 : Azure n'a PAS d'endpoint de production
			// fixe (l'host depend du nom de la ressource du pilote) :
			// url_api est OBLIGATOIRE pour ce fournisseur, fail closed.
			if azureMoteursCompatibles[nom] && strings.TrimSpace(f.URLAPI) == "" {
				return fmt.Errorf("moteurs.%s.activer sans url_api : endpoint de la ressource requis (ex. https://MA-RESSOURCE.openai.azure.com/openai/v1)", nom)
			}
		}
	}
	for niveau, niv := range mc.Niveaux {
		if !niveauxMoteursConnus[niveau] {
			return fmt.Errorf("niveau inconnu : %s", niveau)
		}
		for _, etape := range []string{"cadrage", "redaction", "critique", "revision"} {
			e, _ := niv.etape(etape)
			if !etapesMoteursConnues[etape] {
				return fmt.Errorf("etape inconnue") // garde statique
			}
			if _, ok := fournisseurs[e.Moteur]; !ok {
				return fmt.Errorf("niveau %s, étape %s : moteur inconnu : %s", niveau, etape, e.Moteur)
			}
			if strings.TrimSpace(e.Modele) == "" {
				return fmt.Errorf("niveau %s, étape %s : modele requis", niveau, etape)
			}
			if e.Repli != "" {
				if _, ok := fournisseurs[e.Repli]; !ok {
					return fmt.Errorf("niveau %s, étape %s : repli inconnu : %s", niveau, etape, e.Repli)
				}
				if e.Repli == e.Moteur {
					return fmt.Errorf("niveau %s, étape %s : repli identique au moteur", niveau, etape)
				}
			}
		}
	}
	return nil
}

func (mc moteursConf) fournisseurs() map[string]fournisseurMoteurConf {
	return map[string]fournisseurMoteurConf{
		"mistral":               mc.Mistral,
		"anthropic":             mc.Anthropic,
		"openai":                mc.Openai,
		"gemini":                mc.Gemini,
		"azure-4o":              mc.Azure4o,
		"azure-mini":            mc.AzureMini,
		"azure-41":              mc.Azure41,
		"deepseek":              mc.Deepseek,
		"deepseek_raisonnement": mc.DeepseekRaisonnement,
		"deepseek_codage":       mc.DeepseekCodage,
		"zai":                   mc.Zai,
		"moonshot":              mc.Moonshot,
		"groq":                  mc.Groq,
		"groq_raisonnement":     mc.GroqRaisonnement,
		"openai_codage":         mc.OpenaiCodage,
		"mistral_codage":        mc.MistralCodage,
		"meta":                  mc.Meta,
		"meta_codage":           mc.MetaCodage,
		"xai":                   mc.Xai,
		"openrouter":            mc.OpenRouter,
		"ergo_codage":           mc.ErgoCodage,
		"together":              mc.Together,
		"fireworks":             mc.Fireworks,
		"huggingface":           mc.HuggingFace,
		"ollama":                mc.Ollama,
	}
}

// actifs : au moins un fournisseur réellement activé. Sinon, repli
// global sur le comportement actuel (script déterministe, 0 €).
func (mc moteursConf) actifs() bool {
	for _, f := range mc.fournisseurs() {
		if f.pret() {
			return true
		}
	}
	return false
}

// plafond : plafond d'appels par mission, clampé (défaut 50).
func (mc moteursConf) plafond() int {
	p := mc.PlafondAppels
	if p <= 0 {
		p = 50
	}
	if p > 1000 {
		p = 1000
	}
	return p
}

// timeout : cadrage plus long que le dialogue, clampés (60/30 s).
func (mc moteursConf) timeout(etape string) time.Duration {
	defaut := 30
	if etape == "cadrage" {
		defaut = 60
	}
	t := defaut
	if etape == "cadrage" && mc.TimeoutCadrage > 0 {
		t = mc.TimeoutCadrage
	}
	if etape != "cadrage" && mc.TimeoutDialogue > 0 {
		t = mc.TimeoutDialogue
	}
	if t < 5 {
		t = 5
	}
	if t > 300 {
		t = 300
	}
	return time.Duration(t) * time.Second
}

// ---- Régime : relecture à chaud de gateway.json (mtime) ------------

// regimeMoteurs : section moteurs courante. Recharge gateway.json si
// son mtime a changé (spec §3.2 : configuration modifiable sans
// redéploiement). Échec de relecture = on garde l'ancien régime
// (fail-closed), l'erreur est journalisée côté serveur.
func (g *gateway) regimeMoteurs() moteursConf {
	g.muMoteurs.Lock()
	defer g.muMoteurs.Unlock()
	if g.cheminConfig == "" {
		return g.moteurs
	}
	fi, err := os.Stat(g.cheminConfig)
	if err != nil || !fi.ModTime().After(g.mtimeMoteurs) {
		return g.moteurs
	}
	raw, err := os.ReadFile(g.cheminConfig)
	if err != nil {
		log.Printf("coord-front : relecture moteurs impossible : %v", err)
		return g.moteurs
	}
	var partiel struct {
		Moteurs moteursConf `json:"moteurs"`
		Metrics metricsConf `json:"metrics"`
		Console consoleConf `json:"console"`
	}
	if err := json.Unmarshal(raw, &partiel); err != nil {
		log.Printf("coord-front : relecture moteurs : json invalide : %v", err)
		return g.moteurs
	}
	if err := validerMoteurs(partiel.Moteurs); err != nil {
		log.Printf("coord-front : relecture moteurs refusée (fail-closed) : %v", err)
		return g.moteurs
	}
	// M-COORD-ORPHEUS-01 : la section metrics suit le même rechargement
	// à chaud ; activer sans token = ancien régime conservé (fail-closed).
	if !partiel.Metrics.Activer || strings.TrimSpace(partiel.Metrics.Token) != "" {
		g.metrics = partiel.Metrics
	}
	// M-COORD-API-STATUS-01 : la section console suit le même
	// rechargement (un seul point de relecture, un seul mtime).
	g.moteurs = partiel.Moteurs
	g.console = partiel.Console
	g.mtimeMoteurs = fi.ModTime()
	return g.moteurs
}

func (g *gateway) moteursActifs() bool {
	return g.regimeMoteurs().actifs()
}

// ---- Journal de coût (spec §3.3) ------------------------------------

type entreeJournalMoteur struct {
	Instant      string `json:"instant_utc"`
	Mission      string `json:"mission"`
	Niveau       string `json:"niveau"`
	Etape        string `json:"etape"`
	Moteur       string `json:"moteur"`
	Modele       string `json:"modele"`
	JetonsEntree int    `json:"jetons_entree"`
	JetonsSortie int    `json:"jetons_sortie"`
	DureeMs      int64  `json:"duree_ms"`
	Resultat     string `json:"resultat"`
	Essai        int    `json:"essai"`
	Erreur       string `json:"erreur,omitempty"`
	// M-COORD-CLIENT-01 : client facturé (vide pour les tests console).
	SubClient string `json:"sub_client,omitempty"`
}

// consignerMoteur : journal JSON atomique (tmp + rename), 0600, purgé
// au-delà de 90 jours. JAMAIS de contenu de mission ni de clé ici.
func (g *gateway) consignerMoteur(e entreeJournalMoteur) {
	g.muJournal.Lock()
	defer g.muJournal.Unlock()
	type fichier struct {
		Entrees []entreeJournalMoteur `json:"entrees"`
	}
	f := fichier{}
	if raw, err := os.ReadFile(g.cheminJournal); err == nil {
		_ = json.Unmarshal(raw, &f)
	}
	f.Entrees = append(f.Entrees, e)
	limite := time.Now().Add(-journalMoteurConservation)
	purgees := []entreeJournalMoteur{}
	for _, ent := range f.Entrees {
		if t, err := time.Parse(time.RFC3339, ent.Instant); err == nil && t.After(limite) {
			purgees = append(purgees, ent)
		}
	}
	f.Entrees = purgees
	raw, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		log.Printf("coord-front : journal moteurs : marshal : %v", err)
		return
	}
	tmp := g.cheminJournal + ".tmp"
	if err := os.WriteFile(tmp, raw, 0600); err != nil {
		log.Printf("coord-front : journal moteurs : écriture : %v", err)
		return
	}
	if err := os.Rename(tmp, g.cheminJournal); err != nil {
		log.Printf("coord-front : journal moteurs : renommage : %v", err)
		return
	}
	// M-COORD-CLIENT-01 : solde du client, incrémental à la clôture de
	// l'appel, arrondi au centime supérieur (spec §4). Les tests
	// console n'ont pas de SubClient : jamais facturés.
	if g.baseClients != nil && e.SubClient != "" {
		cout := clients.CoutCentimes(e.JetonsEntree, e.JetonsSortie,
			g.cfg.Clients.TarifEntree, g.cfg.Clients.TarifSortie,
			g.cfg.Clients.TarifRequete)
		if cout <= 0 {
			return
		}
		if err := g.baseClients.AjouterSolde(e.SubClient, cout); err != nil &&
			!errors.Is(err, clients.ErrClientInconnu) {
			log.Printf("coord-front : solde client %s : %v", e.Mission, err)
		}
	}
}

// ---- Appel unifié d'une étape ---------------------------------------

type messageMoteur struct {
	Role    string `json:"role"`
	Contenu string `json:"content"`
}

type resultatMoteur struct {
	Texte        string
	JetonsEntree int
	JetonsSortie int
}

type erreurMoteur struct {
	Statut int
	Code   string
	Motif  string
}

func (e *erreurMoteur) Error() string { return e.Code + " : " + e.Motif }

// appelEtape : résout étape du niveau → moteur/modèle en
// configuration, applique plafond et timeouts, passe AU PLUS UN nouvel
// essai sur erreur réseau, journalise chaque appel (succès comme échec).
// system/demande : le prompt serveur de l'étape (contexte de mission
// fourni par l'appelant ; jamais de secret dedans). Le verrou du moteur
// démo peut être tenu par l'appelant : cette fonction ne prend que les
// verrous du gateway (indépendants).
func (g *gateway) appelEtape(p *projetDemo, etape, system, demande string) (resultatMoteur, *erreurMoteur) {
	regime := g.regimeMoteurs()
	if !etapesMoteursConnues[etape] {
		return resultatMoteur{}, &erreurMoteur{http.StatusServiceUnavailable, "MOTEUR_DESACTIVE", "étape inconnue : " + etape}
	}
	niveau := p.Niveau
	if niveau == "" {
		niveau = "avance"
	}
	niv, ok := regime.Niveaux[niveau]
	if !ok {
		return resultatMoteur{}, &erreurMoteur{http.StatusServiceUnavailable, "MOTEUR_DESACTIVE",
			"niveau sans itinéraire : " + niveau}
	}
	e, _ := niv.etape(etape)
	fournisseurs := regime.fournisseurs()

	// Résolution : fournisseur principal, puis repli configuré.
	moteur := ""
	var conf fournisseurMoteurConf
	candidats := []string{e.Moteur}
	if e.Repli != "" {
		candidats = append(candidats, e.Repli)
	}
	for _, c := range candidats {
		if f, ok := fournisseurs[c]; ok && f.pret() {
			moteur = c
			conf = f
			break
		}
	}
	if moteur == "" {
		g.compterAppelMoteur(e.Moteur, e.Modele, niveau, etape, "refuse")
		return resultatMoteur{}, &erreurMoteur{http.StatusServiceUnavailable, "MOTEUR_DESACTIVE",
			"fournisseur inactif pour " + niveau + "/" + etape}
	}
	return g.appelMoteur(p, moteur, conf, e.Modele, etape, system, demande)
}

// appelFournisseur (M-COORD-CREATION-01, D7) : appel du connecteur
// désigné pour un RÔLE de mission (Contrôleur, Rédacteur), indépendam-
// ment de la grille des niveaux. Refus fail-closed si le fournisseur
// est inconnu, inactif ou si le modèle est vide (l'appelant décide du
// repli via appelRole dans le moteur démo).
func (g *gateway) appelFournisseur(p *projetDemo, nom, modele, etape, systeme, demande string) (resultatMoteur, *erreurMoteur) {
	regime := g.regimeMoteurs()
	f, ok := regime.fournisseurs()[nom]
	if !ok || !f.pret() || strings.TrimSpace(modele) == "" {
		g.compterAppelMoteur(nom, modele, p.Niveau, etape, "refuse")
		return resultatMoteur{}, &erreurMoteur{http.StatusServiceUnavailable, "MOTEUR_DESACTIVE",
			"fournisseur inactif pour le rôle : " + nom}
	}
	return g.appelMoteur(p, nom, f, modele, etape, systeme, demande)
}

// appelMoteur : corps commun d'un appel (plafond, timeouts, adaptateurs,
// journal, compteurs), partagé par l'itinéraire de l'étape (appelEtape)
// et par le connecteur d'un rôle (appelFournisseur, D7).
func (g *gateway) appelMoteur(p *projetDemo, moteur string, conf fournisseurMoteurConf, modele, etape, systeme, demande string) (resultatMoteur, *erreurMoteur) {
	regime := g.regimeMoteurs()
	niveau := p.Niveau
	if niveau == "" {
		niveau = "avance"
	}

	// Plafond par mission : refus propre AVANT tout appel réseau.
	if plafondAtteint(p, regime.plafond()) {
		g.compterAppelMoteur(moteur, modele, niveau, etape, "refuse")
		return resultatMoteur{}, &erreurMoteur{http.StatusTooManyRequests, "PLAFOND_ATTEINT",
			fmt.Sprintf("plafond d'appels atteint : %d", regime.plafond())}
	}

	base := conf.URLAPI
	if base == "" {
		switch moteur {
		case "mistral":
			base = "https://api.mistral.ai"
		case "openai":
			base = "https://api.openai.com"
		case "gemini":
			// M-COORD-API-GEMINI-01 : surface OpenAI-compatible de
			// l'API Gemini (AI Studio), authentifiee par Bearer.
			base = "https://generativelanguage.googleapis.com/v1beta/openai"
		case "deepseek":
			// M-COORD-API-DEEPSEEK-01 : API nativement OpenAI-compatible
			// (l'adaptateur commun ajoute /v1/chat/completions, Bearer).
			base = "https://api.deepseek.com"
		case "deepseek_raisonnement":
			// M-COORD-API-DEEPSEEK-02 : même API DeepSeek que "deepseek",
			// entrée dédiée au raisonnement (deepseek-v4-pro).
			base = "https://api.deepseek.com"
		case "deepseek_codage":
			// M-COORD-API-DEEPSEEK-02 : même API DeepSeek que "deepseek",
			// entrée dédiée au codage (deepseek-flash), étiquette métier.
			base = "https://api.deepseek.com"
		case "zai":
			// M-COORD-API-ZAI-01 : API OpenAI-compatible de Z.AI (GLM),
			// racine /api/paas/v4, chemins /chat/completions et /models
			// (l'adaptateur commun ajoute /v1/... et ne convient pas).
			base = "https://api.z.ai/api/paas/v4"
		case "moonshot":
			// M-COORD-API-KIMI-01 : API Moonshot (Kimi) nativement
			// OpenAI-compatible sous /v1 (l'adaptateur commun ajoute
			// /v1/chat/completions, Bearer).
			base = "https://api.moonshot.ai"
		case "groq":
			// M-COORD-API-GROQ-01 : API Groq OpenAI-compatible sous
			// /openai/v1 (l'adaptateur commun ajoute /v1/..., d'où la
			// base tronquée à /openai).
			base = "https://api.groq.com/openai"
		case "groq_raisonnement":
			// M-COORD-API-GROQ-02 : même API Groq que "groq", entrée
			// distincte pour la fonction raisonnement (gpt-oss-120b).
			base = "https://api.groq.com/openai"
		case "openai_codage":
			// M-COORD-API-OPENAI-02 : même API OpenAI que "openai",
			// entrée distincte pour la fonction codage (gpt-5.3-codex).
			base = "https://api.openai.com"
		case "mistral_codage":
			// M-COORD-API-MISTRAL-02 : même API Mistral que "mistral",
			// entrée distincte pour la fonction codage (codestral-latest).
			base = "https://api.mistral.ai"
		case "meta":
			// M-COORD-API-META-01 : Meta Model API (anciennement Llama
			// API), nativement OpenAI-compatible (l'adaptateur commun
			// ajoute /v1/chat/completions, Bearer). Entrée dédiée au
			// raisonnement textuel (muse-spark-1.3).
			base = "https://api.meta.ai"
		case "meta_codage":
			// M-COORD-API-META-01 : même API Meta que "meta", entrée
			// distincte pour la fonction codage (muse-ember-1.0).
			base = "https://api.meta.ai"
		case "xai":
			// M-COORD-API-XAI-01 : API Grok de xAI, nativement
			// OpenAI-compatible (l'adaptateur commun ajoute
			// /v1/chat/completions, Bearer). Généraliste grok-4.7.
			base = "https://api.x.ai"
		case "openrouter":
			// M-COORD-API-OPENROUTER-01 : agrégateur OpenRouter,
			// nativement OpenAI-compatible (l'adaptateur commun
			// ajoute /v1/chat/completions, Bearer). +100 modèles.
			base = "https://openrouter.ai/api"
		case "ergo_codage":
			// M-COORD-API-ERGO-01 : modèle Amazon Ergo-1.0 servi par
			// l'agrégateur OpenRouter (même base que "openrouter"),
			// fonction codage ; raisonnement débité sur max_tokens.
			base = "https://openrouter.ai/api"
		case "together":
			// M-COORD-API-TOGETHER-01 : API Together AI, nativement
			// OpenAI-compatible (l'adaptateur commun ajoute
			// /v1/chat/completions, Bearer). Modèles ouverts.
			base = "https://api.together.xyz"
		case "fireworks":
			// M-COORD-API-FIREWORKS-01 : API Fireworks AI, racine
			// /inference (l'adaptateur commun ajoute /v1/chat/
			// completions, Bearer). Inférence de modèles ouverts.
			base = "https://api.fireworks.ai/inference"
		case "huggingface":
			// M-COORD-API-HUGGINGFACE-01 : routeur Hugging Face,
			// nativement OpenAI-compatible (l'adaptateur commun
			// ajoute /v1/chat/completions, Bearer).
			base = "https://router.huggingface.co"
		case "ollama":
			// M-COORD-API-OLLAMA-01 : serveur local Ollama,
			// OpenAI-compatible (l'adaptateur commun ajoute
			// /v1/chat/completions, Bearer). Loopback uniquement.
			base = "http://127.0.0.1:11434"
		case "azure-4o", "azure-mini", "azure-41":
			// M-COORD-AZURE-01 : Azure AI Foundry / Azure OpenAI,
			// surface compatible OpenAI (route /chat/completions de la
			// v1). Aucun endpoint fixe : base = url_api de la ressource
			// (OBLIGATOIRE, verifie par validerMoteurs, fail closed).
			// Auth par en-tete api-key (jamais Bearer, spec v0.3).
			base = conf.URLAPI
		}
	}
	// M-COORD-API-ERGO-01 : plafond de sortie configurable par
	// fournisseur (défaut 4096 inchangé pour les moteurs existants).
	plafondTokens := 4096
	if conf.MaxTokens > 0 {
		plafondTokens = conf.MaxTokens
	}
	timeout := regime.timeout(etape)
	// M-COORD-API-ERGO-01 : timeouts optionnels par fournisseur,
	// défaut les valeurs globales de la section moteurs.
	if etape == "cadrage" && conf.TimeoutCadrageS > 0 {
		timeout = time.Duration(conf.TimeoutCadrageS) * time.Second
	}
	if etape != "cadrage" && conf.TimeoutDialogueS > 0 {
		timeout = time.Duration(conf.TimeoutDialogueS) * time.Second
	}
	debut := time.Now()
	// M-COORD-RETRY-01 (pilote 06/12) : FORCER une réponse — tout
	// fournisseur est rappelé jusqu'à TROIS fois (pause 1 s puis 2 s)
	/// si l'appel échoue (réseau, HTTP 429/5xx, timeout) OU si la
	/// réponse est VIDE (contenu absent). Avant : un seul réessai,
	/// uniquement sur erreur réseau.
	appel := func() (resultatMoteur, error) {
		if moteur == "anthropic" {
			urlAnthropic := conf.URLAPI
			if urlAnthropic == "" {
				urlAnthropic = "https://api.anthropic.com"
			}
			return appelAnthropic(urlAnthropic, conf.CleAPI, modele, systeme, demande, timeout)
		}
		if moteur == "gemini" || moteur == "zai" {
			return appelGeminiCompatible(base, conf.CleAPI, modele, systeme, demande, timeout)
		}
		if azureMoteursCompatibles[moteur] {
			return appelAzureCompatible(base, conf.CleAPI, modele, systeme, demande, plafondTokens, timeout)
		}
		return appelOpenAICompatible(base, conf.CleAPI, modele, systeme, demande, plafondTokens, timeout)
	}
	var res resultatMoteur
	var errReseau error
	res, errReseau = appel()
	essais := 1
	for essais < 3 && (errReseau != nil || strings.TrimSpace(res.Texte) == "") {
		essais++
		time.Sleep(time.Duration(essais-1) * time.Second)
		res, errReseau = appel()
	}
	duree := time.Since(debut).Milliseconds()
	entree := entreeJournalMoteur{
		Instant: time.Now().UTC().Format(time.RFC3339), Mission: p.ID,
		Niveau: niveau, Etape: etape, Moteur: moteur, Modele: modele,
		DureeMs: duree, Essai: essais, SubClient: p.SubClient,
	}
	if errReseau != nil {
		entree.Resultat = "erreur"
		entree.Erreur = errReseau.Error()
		g.consignerMoteur(entree)
		g.compterAppelMoteur(moteur, modele, niveau, etape, "erreur")
		g.observerDureeMoteur(moteur, etape, time.Since(debut))
		return resultatMoteur{}, &erreurMoteur{http.StatusBadGateway, "ERREUR_MOTEUR",
			"fournisseur " + moteur + " : " + errReseau.Error()}
	}
	entree.Resultat = "ok"
	entree.JetonsEntree = res.JetonsEntree
	entree.JetonsSortie = res.JetonsSortie
	g.consignerMoteur(entree)
	// M-COORD-ORPHEUS-01 : compteur et journal partagent la même source
	// (cette fonction) — cohérence par construction.
	g.compterAppelMoteur(moteur, modele, niveau, etape, "ok")
	g.compterJetonsMoteurs(moteur, modele, res.JetonsEntree, res.JetonsSortie)
	g.observerDureeMoteur(moteur, etape, time.Since(debut))
	incrementerAppels(p)
	p.PlafondAppels = regime.plafond()
	return res, nil
}

// alerteAppels : vrai dès 80 % du plafond consommé (spec §3.3).
func (p *projetDemo) alerteAppels() bool {
	if p.PlafondAppels <= 0 {
		return false
	}
	return alerteAppelsVerrouillee(p)
}

// ---- Adaptateur OpenAI-compatible (Mistral, OpenAI) ------------------

func appelOpenAICompatible(base, cle, modele, system, demande string, plafond int, timeout time.Duration) (resultatMoteur, error) {
	// M-COORD-API-ERGO-01 : plafond de sortie transmis par appelMoteur
	// (configurable par fournisseur, défaut 4096).
	corps := map[string]any{
		"model": modele,
		"messages": []messageMoteur{
			{Role: "system", Contenu: system},
			{Role: "user", Contenu: demande},
		},
		"max_tokens": plafond,
	}
	return postMoteur(base+"/v1/chat/completions", "Bearer "+cle, corps, timeout)
}

// ---- Adaptateur Gemini (surface OpenAI-compatible, M-COORD-API-GEMINI-01) ----

// appelGeminiCompatible : meme corps et reponse que l'OpenAI-compatible,
// chemin /chat/completions de la surface v1beta/openai de Gemini. Toute
// erreur HTTP (quota 429 compris) remonte comme erreur fournisseur
// generique (spec v0.2 §3.3), sans traitement dedie.
func appelGeminiCompatible(base, cle, modele, system, demande string, timeout time.Duration) (resultatMoteur, error) {
	corps := map[string]any{
		"model": modele,
		"messages": []messageMoteur{
			{Role: "system", Contenu: system},
			{Role: "user", Contenu: demande},
		},
		"max_tokens": 4096,
	}
	return postMoteur(strings.TrimSuffix(base, "/")+"/chat/completions", "Bearer "+cle, corps, timeout)
}

// azureMoteursCompatibles : les trois moteurs Azure (M-COORD-AZURE-02),
// un par ressource Azure du pilote, chacun avec sa cle et son endpoint.
var azureMoteursCompatibles = map[string]bool{
	"azure-4o":   true,
	"azure-mini": true,
	"azure-41":   true,
}

// ---- Adaptateur Azure (surface OpenAI-compatible, M-COORD-AZURE-01) ----

// appelAzureCompatible : meme corps que l'OpenAI-compatible, chemin
// /chat/completions (base = url_api de la ressource, ex.
// https://MA-RESSOURCE.openai.azure.com/openai/v1), authentification
// par en-tete api-key (jamais Bearer). Erreurs HTTP (quota 429 inclus)
// remontent comme erreur fournisseur generique, sans traitement dedie.
func appelAzureCompatible(base, cle, modele, system, demande string, plafond int, timeout time.Duration) (resultatMoteur, error) {
	corps := map[string]any{
		"model": modele,
		"messages": []messageMoteur{
			{Role: "system", Contenu: system},
			{Role: "user", Contenu: demande},
		},
		"max_tokens": plafond,
	}
	return postMoteur(strings.TrimSuffix(base, "/")+"/chat/completions", "api-key "+cle, corps, timeout)
}

// ---- Adaptateur Anthropic Messages (/v1/messages) --------------------

func appelAnthropic(base, cle, modele, system, demande string, timeout time.Duration) (resultatMoteur, error) {
	corps := map[string]any{
		"model":      modele,
		"max_tokens": 4096,
		"system":     system,
		"messages": []messageMoteur{
			{Role: "user", Contenu: demande},
		},
	}
	return postMoteur(strings.TrimSuffix(base, "/")+"/v1/messages", "x-api-key "+cle, corps, timeout)
}

// contenuMoteur accepte "content" soit en chaîne (format usuel
// OpenAI-compatible), soit en tableau de fragments (retourné par
// Mistral selon les réponses : [{"type":"text","text":...}]).
type contenuMoteur []byte

func (c *contenuMoteur) UnmarshalJSON(b []byte) error {
	t := strings.TrimSpace(string(b))
	if t == "null" {
		*c = nil
		return nil
	}
	if strings.HasPrefix(t, "\"") { // chaîne simple
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*c = []byte(s)
		return nil
	}
	*c = contenuMoteur(t)
	return nil
}

func (c contenuMoteur) texte() string {
	if c == nil {
		return ""
	}
	if t := string(c); strings.HasPrefix(t, "[") {
		var fragments []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		// M-COORD-DEBAT-01 : un contenu commençant par « [ » n'est PAS
		// nécessairement un tableau de fragments — les marqueurs du débat
		// convergent ([ACCORD], [CONCESSION]) commencent aussi par « [ ».
		// Seul un tableau JSON VALIDE est décodé en fragments ; toute autre
		// chaîne est retournée telle quelle (jamais vidée).
		if err := json.Unmarshal(c, &fragments); err != nil {
			return string(c)
		}
		var sb strings.Builder
		for _, f := range fragments {
			if f.Type == "text" || f.Type == "" {
				sb.WriteString(f.Text)
			}
		}
		return sb.String()
	}
	return string(c)
}

// postMoteur : HTTP commun aux deux formats. auth non vide est soit
// "Bearer <clé>" (OpenAI-compatible) soit "x-api-key <clé>"
// (Anthropic, avec anthropic-version). Réponse plafonnée à 1 Mo. Les
// erreurs transport/dépendance sont renvoyées en erreur (l'appelant
// décide de l'essai unique).
func postMoteur(url, auth string, corps any, timeout time.Duration) (resultatMoteur, error) {
	brut, err := json.Marshal(corps)
	if err != nil {
		return resultatMoteur{}, err
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(brut))
	if err != nil {
		return resultatMoteur{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if strings.HasPrefix(auth, "Bearer ") {
		req.Header.Set("Authorization", auth)
	} else if strings.HasPrefix(auth, "x-api-key ") {
		req.Header.Set("x-api-key", strings.TrimPrefix(auth, "x-api-key "))
		req.Header.Set("anthropic-version", "2023-06-01")
	} else if strings.HasPrefix(auth, "api-key ") {
		// M-COORD-AZURE-01 : Azure exige l'en-tete api-key, jamais Bearer.
		req.Header.Set("api-key", strings.TrimPrefix(auth, "api-key "))
	}
	client := &http.Client{Timeout: timeout}
	rep, err := client.Do(req)
	if err != nil {
		return resultatMoteur{}, err
	}
	defer rep.Body.Close()
	lu, err := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
	if err != nil {
		return resultatMoteur{}, err
	}
	if rep.StatusCode != http.StatusOK {
		motif := strings.TrimSpace(string(lu))
		if len(motif) > 200 {
			motif = motif[:200]
		}
		return resultatMoteur{}, fmt.Errorf("HTTP %d : %s", rep.StatusCode, motif)
	}
	var reponse struct {
		Choices []struct {
			Message struct {
				Content contenuMoteur `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
			InputTokens      int `json:"input_tokens"`
			OutputTokens     int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(lu, &reponse); err != nil {
		return resultatMoteur{}, err
	}
	res := resultatMoteur{
		JetonsEntree: reponse.Usage.PromptTokens + reponse.Usage.InputTokens,
		JetonsSortie: reponse.Usage.CompletionTokens + reponse.Usage.OutputTokens,
	}
	if len(reponse.Choices) > 0 {
		res.Texte = reponse.Choices[0].Message.Content.texte()
	}
	for _, b := range reponse.Content {
		if b.Type == "text" {
			res.Texte += b.Text
		}
	}
	if strings.TrimSpace(res.Texte) == "" {
		// Tour 12 : finish_reason conservé dans le motif —
		// distinction immédiate entre troncature, filtre de
		// contenu et vraie réponse vide.
		motif := "réponse du fournisseur sans contenu textuel"
		if len(reponse.Choices) > 0 && reponse.Choices[0].FinishReason != "" {
			motif += " (finish_reason=" + reponse.Choices[0].FinishReason + ")"
		}
		return resultatMoteur{}, fmt.Errorf("%s", motif)
	}
	return res, nil
}
