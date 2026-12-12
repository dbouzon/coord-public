package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
)

// -------------------------------------------------------------------
// M-COORD-CONNECT-01 : catalogue des connecteurs, source unique côté
// serveur. Jusqu'ici le nom, le site, le type métier et les
// spécialités existaient en trois copies synchronisées à la main
// (console.js, langues ×5, seo.go). Désormais un seul fichier de
// confiance — connecteurs.json, à côté de gateway.json — fait foi :
//
//   - /api/console/etat enrichit chaque carte (nom, site, type,
//     specialites) et le front affiche ce qu'il reçoit ;
//   - la page rendue pour les lecteurs sans JavaScript (seo.go)
//     puise dans le même catalogue ;
//   - les clés de spécialité i18n par fournisseur disparaissent des
//     fichiers de langue.
//
// Fiabilité : relecture à chaud par mtime (même mécanisme que
// gateway.json), validation fail-closed — un catalogue invalide
// n'est JAMAIS activé, l'ancien (ou le repli intégré ci-dessous)
// continue de servir. Le repli intégré garantit que le site reste
// cohérent même si le fichier est absent.
// -------------------------------------------------------------------

// languesCatalogue : les 5 langues exigées par fiche.
var languesCatalogue = []string{"fr", "en", "de", "es", "zh"}

// typesConnecteur : types métiers du sélecteur (M-COORD-ENGINE-10).
var typesConnecteur = map[string]bool{
	"raisonnement": true,
	"codage":       true,
	"generaliste":  true,
}

// connecteurConf : une fiche du catalogue.
type connecteurConf struct {
	Cle         string            `json:"cle"`
	Nom         string            `json:"nom"`
	Site        string            `json:"site"`
	Type        string            `json:"type"`
	Specialites map[string]string `json:"specialites"`
	// M-COORD-LOGOS-05 : URL du logo SVG du fournisseur, servie dans
	// les JSON et utilisée par les rendus. Champ optionnel dans
	// connecteurs.json : vide = repli /assets/logo-<cle>.svg.
	Logo string `json:"logo,omitempty"`
}

// logoParDefaut : URL du logo SVG d une cle de connecteur (convention
// M-COORD-LOGOS-02 : /assets/logo-<cle>.svg, repli initiales côté
// rendu si le fichier est absent).
func logoParDefaut(cle string) string {
	return "/assets/logo-" + cle + ".svg"
}

// catalogueConf : racine de connecteurs.json.
type catalogueConf struct {
	Connecteurs []connecteurConf `json:"connecteurs"`
}

// validerCatalogue : fail-closed. Chaque fiche doit porter une clé
// unique, un nom, un site, un type métier connu et les 5 spécialités
// i18n complètes.
func validerCatalogue(c catalogueConf) error {
	if len(c.Connecteurs) == 0 {
		return errors.New("catalogue vide")
	}
	vus := map[string]bool{}
	for _, x := range c.Connecteurs {
		if strings.TrimSpace(x.Cle) == "" {
			return errors.New("connecteur sans cle")
		}
		if vus[x.Cle] {
			return fmt.Errorf("connecteur %s dupliqué", x.Cle)
		}
		vus[x.Cle] = true
		if strings.TrimSpace(x.Nom) == "" {
			return fmt.Errorf("connecteur %s : nom manquant", x.Cle)
		}
		if strings.TrimSpace(x.Site) == "" {
			return fmt.Errorf("connecteur %s : site manquant", x.Cle)
		}
		if !typesConnecteur[x.Type] {
			return fmt.Errorf("connecteur %s : type inconnu %q", x.Cle, x.Type)
		}
		if len(x.Specialites) != len(languesCatalogue) {
			return fmt.Errorf("connecteur %s : %d spécialités, %d attendues", x.Cle, len(x.Specialites), len(languesCatalogue))
		}
		for _, l := range languesCatalogue {
			if strings.TrimSpace(x.Specialites[l]) == "" {
				return fmt.Errorf("connecteur %s : spécialité %s manquante", x.Cle, l)
			}
		}
	}
	return nil
}

// catalogueParDefaut : repli intégré, aligné sur le catalogue de
// production. Utilisé UNIQUEMENT si connecteurs.json est absent ou
// invalide — le fichier de confiance reste la référence.
func catalogueParDefaut() catalogueConf {
	f := func(cle, nom, site, typ, fr, en, de, es, zh string) connecteurConf {
		return connecteurConf{Cle: cle, Nom: nom, Site: site, Type: typ,
			Logo:        logoParDefaut(cle),
			Specialites: map[string]string{"fr": fr, "en": en, "de": de, "es": es, "zh": zh}}
	}
	return catalogueConf{Connecteurs: []connecteurConf{
		f("mistral", "Mistral Raisonnement Textuel", "mistral.ai", "raisonnement",
			"raisonnement textuel (Mistral Large)", "textual reasoning (Mistral Large)",
			"sprachliches Denken (Mistral Large)", "razonamiento textual (Mistral Large)", "文本推理（Mistral Large）"),
		f("mistral_codage", "Mistral Codage", "mistral.ai", "codage",
			"codage (Codestral)", "coding (Codestral)", "Codieren (Codestral)",
			"codificación (Codestral)", "代码（Codestral）"),
		f("anthropic", "Anthropic", "PBC · anthropic.com", "generaliste",
			"rédaction, raisonnement long, sûreté", "writing, long reasoning, safety",
			"Textarbeit, langes Denken, Sicherheit", "redacción, razonamiento largo, seguridad",
			"写作、长程推理、安全"),
		f("openai", "OpenAI Raisonnement", "openai.com", "raisonnement",
			"raisonnement de pointe (famille Sol)", "frontier reasoning (Sol family)",
			"Spitzendenken (Sol-Familie)", "razonamiento de vanguardia (familia Sol)", "前沿推理（Sol 系列）"),
		f("openai_codage", "OpenAI Codage", "openai.com", "codage",
			"codage (GPT-5.3 Codex)", "coding (GPT-5.3 Codex)", "Codieren (GPT-5.3 Codex)",
			"codificación (GPT-5.3 Codex)", "代码（GPT-5.3 Codex）"),
		f("gemini", "Google Gemini", "AI Studio · google.com", "generaliste",
			"contexte très long, multimodal", "very long context, multimodal",
			"sehr langer Kontext, multimodal", "contexto muy largo, multimodal", "超长上下文、多模态"),
		// M-COORD-AZURE-02 : trois fiches Azure, une par ressource du
		// pilote (gpt-4o, gpt-4o mini, gpt-4.1), cle et endpoint dedies.
		f("azure-4o", "Azure GPT-4o", "Azure AI Foundry · openai.azure.com", "generaliste",
			"Azure GPT-4o : raisonnement généraliste via Azure AI Foundry, jetons prépayés",
			"Azure GPT-4o: general-purpose reasoning via Azure AI Foundry, prepaid tokens",
			"Azure GPT-4o: Allzweck-Reasoning über Azure AI Foundry, Prepaid-Tokens",
			"Azure GPT-4o: razonamiento generalista vía Azure AI Foundry, tokens prepagos",
			"Azure GPT-4o：通过 Azure AI Foundry 的通用推理，预付令牌"),
		f("azure-mini", "Azure GPT-4o mini", "Azure AI Foundry · openai.azure.com", "generaliste",
			"Azure GPT-4o mini : traitements légers et rapides via Azure AI Foundry, jetons prépayés",
			"Azure GPT-4o mini: fast lightweight tasks via Azure AI Foundry, prepaid tokens",
			"Azure GPT-4o mini: schnelle, leichte Aufgaben über Azure AI Foundry, Prepaid-Tokens",
			"Azure GPT-4o mini: tareas ligeras y rápidas vía Azure AI Foundry, tokens prepagos",
			"Azure GPT-4o mini：通过 Azure AI Foundry 的轻量快速处理，预付令牌"),
		f("azure-41", "Azure GPT-4.1", "Azure AI Foundry · openai.azure.com", "generaliste",
			"Azure GPT-4.1 : génération et dialogue via Azure AI Foundry, jetons prépayés",
			"Azure GPT-4.1: generation and dialogue via Azure AI Foundry, prepaid tokens",
			"Azure GPT-4.1: Erzeugung und Dialog über Azure AI Foundry, Prepaid-Tokens",
			"Azure GPT-4.1: generación y diálogo vía Azure AI Foundry, tokens prepagos",
			"Azure GPT-4.1：通过 Azure AI Foundry 的生成与对话，预付令牌"),
		f("deepseek", "DeepSeek Flash", "deepseek.com", "generaliste",
			"rapide, coût minimal (Flash)", "fast, minimal cost (Flash)",
			"schnell, minimale Kosten (Flash)", "rápido, coste mínimo (Flash)", "快速、低成本（Flash）"),
		f("deepseek_raisonnement", "DeepSeek Raisonnement", "deepseek.com", "raisonnement",
			"raisonnement et mathématiques (V4 Pro)", "reasoning and mathematics (V4 Pro)",
			"Denken und Mathematik (V4 Pro)", "razonamiento y matemáticas (V4 Pro)", "推理与数学（V4 Pro）"),
		f("deepseek_codage", "DeepSeek Codage", "deepseek.com", "codage",
			"codage (Flash)", "coding (Flash)", "Codieren (Flash)", "codificación (Flash)", "代码（Flash）"),
		f("zai", "Z.AI", "z.ai", "codage",
			"agents et code, coût minimal", "agents and code, minimal cost",
			"Agenten und Code, minimale Kosten", "agentes y código, coste mínimo", "智能体与代码、低成本"),
		f("moonshot", "Moonshot Kimi", "moonshot.ai", "generaliste",
			"agents de code, raisonnement, contexte long", "code agents, reasoning, long context",
			"Code-Agenten, Denken, langer Kontext", "agentes de código, razonamiento, contexto largo", "代码智能体、推理、长上下文"),
		f("groq", "Groq Codage", "groq.com", "codage",
			"codage (Qwen), prix bas", "coding (Qwen), low pricing",
			"Codieren (Qwen), niedrige Preise", "codificación (Qwen), precio bajo", "代码（Qwen）、低价"),
		f("groq_raisonnement", "Groq Raisonnement", "groq.com", "raisonnement",
			"raisonnement profond (GPT-OSS 120B)", "deep reasoning (GPT-OSS 120B)",
			"tiefes Denken (GPT-OSS 120B)", "razonamiento profundo (GPT-OSS 120B)", "深度推理（GPT-OSS 120B）"),
		f("meta", "Meta Raisonnement Textuel", "dev.meta.ai", "raisonnement",
			"raisonnement textuel et codage agentique (Muse Spark)", "textual reasoning and agentic coding (Muse Spark)",
			"sprachliches Denken und agentives Codieren (Muse Spark)", "razonamiento textual y codificación agéntica (Muse Spark)", "文本推理与智能体编码（Muse Spark）"),
		f("meta_codage", "Meta Codage", "dev.meta.ai", "codage",
			"codage à volume élevé (Muse Ember)", "high-volume coding (Muse Ember)",
			"Codieren in hohem Umfang (Muse Ember)", "codificación de alto volumen (Muse Ember)", "大批量编码（Muse Ember）"),
		f("xai", "Grok", "x.ai", "generaliste",
			"raisonnement et code, hallucinations minimales (Grok 4.7)", "reasoning and code, minimal hallucinations (Grok 4.7)",
			"Denken und Code, minimale Halluzinationen (Grok 4.7)", "razonamiento y código, alucinaciones mínimas (Grok 4.7)", "推理与代码、极少幻觉（Grok 4.7）"),
		f("openrouter", "OpenRouter", "openrouter.ai", "generaliste",
			"agrégateur : tous les modèles via une seule API", "aggregator: every model through one API",
			"Aggregator: alle Modelle über eine API", "agregador: todos los modelos por una sola API", "聚合器：单一 API 调用所有模型"),
		f("ergo_codage", "Amazon Ergo Codage", "openrouter.ai", "codage",
			"codage agentique, raisonnement long (Ergo-1.0)", "agentic coding, long reasoning (Ergo-1.0)",
			"agentives Codieren, langes Reasoning (Ergo-1.0)", "codificación agéntica, razonamiento largo (Ergo-1.0)", "智能体编码，长推理（Ergo-1.0）"),
		f("together", "Together AI", "together.ai", "generaliste",
			"modèles ouverts hébergés (Llama, Qwen, DeepSeek)", "hosted open-weight models (Llama, Qwen, DeepSeek)",
			"gehostete offene Modelle (Llama, Qwen, DeepSeek)", "modelos abiertos alojados (Llama, Qwen, DeepSeek)", "托管开源模型（Llama、Qwen、DeepSeek）"),
		f("fireworks", "Fireworks AI", "fireworks.ai", "codage",
			"inférence rapide de modèles ouverts", "fast open-model inference",
			"schnelle Inferenz offener Modelle", "inferencia rápida de modelos abiertos", "开源模型高速推理"),
		f("huggingface", "Hugging Face Router", "huggingface.co", "generaliste",
			"routeur d'inférence HF", "HF inference router",
			"HF-Inferenz-Router", "enrutador de inferencia HF", "HF 推理路由"),
		f("ollama", "Ollama Local", "ollama.com", "generaliste",
			"exécution locale, aucune donnée externe", "local execution, no external data",
			"lokale Ausführung, keine externen Daten", "ejecución local, sin datos externos", "本地运行，数据不出户"),
	}}
}

// enMap : accès par clé fournisseur (console.go, seo.go).
func (c catalogueConf) enMap() map[string]connecteurConf {
	m := make(map[string]connecteurConf, len(c.Connecteurs))
	for _, x := range c.Connecteurs {
		m[x.Cle] = x
	}
	return m
}

// regimeCatalogue : catalogue courant. Relecture à chaud par mtime de
// connecteurs.json (répertoire du -config). Fichier absent ou
// invalide : l'ancien catalogue (ou le repli intégré) continue de
// servir — fail-closed, jamais de page cassée.
func (g *gateway) regimeCatalogue() catalogueConf {
	g.muCatalogue.Lock()
	defer g.muCatalogue.Unlock()
	if g.cheminConfig == "" {
		if len(g.catalogue.Connecteurs) == 0 {
			g.catalogue = catalogueParDefaut()
		}
		return g.catalogue
	}
	chemin := filepath.Join(filepath.Dir(g.cheminConfig), "connecteurs.json")
	fi, err := os.Stat(chemin)
	if err != nil || !fi.ModTime().After(g.mtimeCatalogue) {
		if len(g.catalogue.Connecteurs) == 0 {
			g.catalogue = catalogueParDefaut()
		}
		return g.catalogue
	}
	raw, err := os.ReadFile(chemin)
	if err != nil {
		log.Printf("coord-front : relecture catalogue impossible : %v", err)
		if len(g.catalogue.Connecteurs) == 0 {
			g.catalogue = catalogueParDefaut()
		}
		return g.catalogue
	}
	var c catalogueConf
	if err := json.Unmarshal(raw, &c); err != nil {
		log.Printf("coord-front : relecture catalogue : json invalide : %v", err)
		if len(g.catalogue.Connecteurs) == 0 {
			g.catalogue = catalogueParDefaut()
		}
		return g.catalogue
	}
	if err := validerCatalogue(c); err != nil {
		log.Printf("coord-front : relecture catalogue refusée (fail-closed) : %v", err)
		if len(g.catalogue.Connecteurs) == 0 {
			g.catalogue = catalogueParDefaut()
		}
		return g.catalogue
	}
	// M-COORD-LOGOS-05 : champ logo optionnel — vide = convention
	// /assets/logo-<cle>.svg, le fichier de confiance n a pas
	// besoin de porter l URL pour rester valide.
	for i := range c.Connecteurs {
		if strings.TrimSpace(c.Connecteurs[i].Logo) == "" {
			c.Connecteurs[i].Logo = logoParDefaut(c.Connecteurs[i].Cle)
		}
	}
	g.catalogue = c
	g.mtimeCatalogue = fi.ModTime()
	log.Printf("coord-front : catalogue connecteurs rechargé (%d fiches)", len(c.Connecteurs))
	return g.catalogue
}

// logoFiche : URL de logo d'une fiche : champ logo explicite, sinon
// convention /assets/logo-<cle>.svg (M-COORD-LOGOS-05).
func logoFiche(c connecteurConf) string {
	if strings.TrimSpace(c.Logo) != "" {
		return c.Logo
	}
	return logoParDefaut(c.Cle)
}
