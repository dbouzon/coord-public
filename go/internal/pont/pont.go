// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

// Package pont : noyau des ponts multi-IA multi-missions (M-COORD-BRIDGES-01,
// J1 ; amendement v0.2-bis : l'inférence passe par le rail coord.llm.v1, le
// noyau ne contient AUCUN adaptateur fournisseur).
//
// Principes (hérités de M-COORD-PONT-TOOLS-01, réception PLAN_CONFORME) :
//   - le modèle est aveugle ; l'application est les yeux : clés et connexions
//     côté application, jamais vers le modèle ;
//   - LECTURE SEULE stricte : aucun tool n'écrit, sur GitHub, Drive ou sandbox ;
//   - fail-closed : sans token GitHub valide, les tools concernés sont
//     ABSENTS avec un message explicite, jamais de lecture du secret en cas
//     de doute ;
//   - journal de chaque appel avec empreinte sha256 (règle de réception :
//     une IA cite ce qu'elle a réellement lu, sinon NON_VERIFIABLE) ;
//   - isolation inter-missions : tout accès est résolu par l'identité de
//     mission exclusivement (test T-isolation) ; aucune API ne prend un chemin.
package pont

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Plafonds et constantes de configuration (spec v0.2 §2.1 : valeurs
// justifiées, ajustables sans refonte).
const (
	MaxOctetsLectureDefaut = 200 * 1024 // 200 Ko ≈ 50 k jetons
	MaxAppelsParTourDefaut = 20         // ≈ une revue de PR complète, avec marge
	TimeoutOutilDefaut     = 15 * time.Second
	DiffPRMaxOctets        = 20 * 1024 // diff par fichier, mention TRONQUE au-delà
	RepoGitHub             = "dbouzon/coord"
	NbEchecsDesactivation  = 3 // 3 échecs consécutifs identiques = tool désactivé pour le tour
)

// MissionRe : identité de mission validée (isolation §2.5 : le mission-id est
// la SEULE entrée de résolution des répertoires).
var missionRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// SecretRE : séquences de clé à expurger de toute sortie (familles étendues
// par M-COORD-PONT-TOOLS-01 : sk-, AIza, ghp_, github_pat_).
var secretRE = regexp.MustCompile(`(sk-[A-Za-z0-9_\-]{8,}|AIza[0-9A-Za-z_\-]{35}|ghp_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{20,})`)

// Expurger masque tout secret avant journalisation ou envoi au modèle.
func Expurger(s string) string { return secretRE.ReplaceAllString(s, "[EXPURGE]") }

// SHA256Texte : empreinte d'un contenu (journal et règle de réception).
func SHA256Texte(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// DecoderArguments normalise les arguments d'un tool_call (leçon T6b,
// M-COORD-PONT-TOOLS-01 : l'API OpenAI renvoie les arguments en CHAÎNE JSON ;
// le décodage vit dans le NOYAU, une fois pour tous les fournisseurs).
// Accepte : chaîne JSON (décodée), objet (laissé tel quel), vide/null ("{}").
// Refuse : JSON invalide (erreur explicite, jamais de silence).
func DecoderArguments(brut json.RawMessage) (json.RawMessage, error) {
	b := strings.TrimSpace(string(brut))
	if b == "" || b == "null" {
		return json.RawMessage("{}"), nil
	}
	var s string
	if err := json.Unmarshal([]byte(b), &s); err == nil {
		if !json.Valid([]byte(s)) {
			return nil, fmt.Errorf("arguments : chaîne JSON invalide")
		}
		return json.RawMessage(s), nil
	}
	if !json.Valid([]byte(b)) {
		return nil, fmt.Errorf("arguments : JSON invalide")
	}
	return json.RawMessage(b), nil
}

// Config du noyau. Aucune clé en dur : le jeton du rail vient de
// COORD_BRIDGE_JETON, le token GitHub d'un fichier de confiance 0600.
type Config struct {
	RailURL   string // ex. http://127.0.0.1:8788/v1/chat/completions
	Jeton     string // COORD_BRIDGE_JETON
	Modele    string // identité EXACTE, préfixe SDK du rail ex. mistral/mistral-small-latest
	Racine    string // racine des sessions : <Racine>/<mission-id>/{depot,historique.jsonl,tools.jsonl}
	GHFichier string // token GitHub déployé (fs réel, permissions 0600)
	GHAPI     string // défaut https://api.github.com (surchargeable pour tests factices)
	GHRepo    string // défaut dbouzon/coord

	MaxOctetsLecture int
	MaxAppelsParTour int
	TimeoutOutil     time.Duration
	TimeoutRail      time.Duration
}

// AvecDefauts arme les plafonds de la spec.
func (c Config) AvecDefauts() Config {
	if c.MaxOctetsLecture <= 0 {
		c.MaxOctetsLecture = MaxOctetsLectureDefaut
	}
	if c.MaxAppelsParTour <= 0 {
		c.MaxAppelsParTour = MaxAppelsParTourDefaut
	}
	if c.TimeoutOutil <= 0 {
		c.TimeoutOutil = TimeoutOutilDefaut
	}
	if c.TimeoutRail <= 0 {
		c.TimeoutRail = 120 * time.Second
	}
	if c.GHAPI == "" {
		c.GHAPI = "https://api.github.com"
	}
	if c.GHRepo == "" {
		c.GHRepo = RepoGitHub
	}
	return c
}

// Session : une mission = un dossier de dépôt, un historique, un journal.
// Isolation §2.5 : le répertoire est résolu depuis l'ID de mission validé ;
// AUCUN tool ne manipule de chemin.
type Session struct {
	ID       string
	Dir      string
	messages []map[string]any
}

// DepotDir : dossier de documents de la mission (téléposé par l'application
// à chaque échange : jetable, zéro cache, empreintes vérifiables).
func (s *Session) DepotDir() string { return filepath.Join(s.Dir, "depot") }

// JournalTools : journal des appels de tools de la mission.
func (s *Session) JournalTools() string { return filepath.Join(s.Dir, "tools.jsonl") }

// HistoriqueFichier : historique conversationnel de la mission.
func (s *Session) HistoriqueFichier() string { return filepath.Join(s.Dir, "historique.jsonl") }

// Messages : historique conversationnel (sérialisé vers le rail).
func (s *Session) Messages() []map[string]any { return s.messages }

// NouvelleSession valide l'identité de mission (fail-closed : ID non conforme
// = refus) et prépare la structure sur disque.
func NouvelleSession(id, racine string) (*Session, error) {
	if !missionRe.MatchString(id) {
		return nil, fmt.Errorf("identité de mission invalide : %q (attendu [a-z0-9-])", id)
	}
	s := &Session{ID: id, Dir: filepath.Join(racine, id)}
	if err := os.MkdirAll(s.DepotDir(), 0o700); err != nil {
		return nil, fmt.Errorf("session : %w", err)
	}
	return s, nil
}

// Outil : déclaration + implémentation d'un tool LECTURE SEULE.
type Outil struct {
	Nom         string
	Description string
	Parametres  map[string]any
	Fonction    func(s *Session, args json.RawMessage) (string, error)
}

// Noyau : orchestration d'une mission (paires par rotation : chaque échange
// désigne son fournisseur via le registre ; le noyau est indifférent).
type Noyau struct {
	cfg    Config
	outils map[string]Outil
}

// NouveauNoyau enregistre les tools. Fail-closed : sans token GitHub valide
// (fichier absent, vide ou permissions non conformes), les tools gh_* sont
// ABSENTS ; lire_document est toujours proposé (aucune connexion requise).
func NouveauNoyau(cfg Config) (*Noyau, error) {
	c := cfg.AvecDefauts()
	if c.RailURL == "" {
		return nil, fmt.Errorf("rail coord.llm.v1 requis (endpoint /v1/chat/completions)")
	}
	if c.Modele == "" {
		return nil, fmt.Errorf("modèle requis (identité exacte, préfixe SDK du rail)")
	}
	n := &Noyau{cfg: c, outils: map[string]Outil{}}
	n.outils["lire_document"] = Outil{
		Nom: "lire_document",
		Description: "Lit un document du dépôt local de la mission (documents téléposés par l'application ; la liste avec empreintes sha256 est fournie dans le contexte). LECTURE SEULE. Exemple : {\"nom\":\"spec.md\"}. Limites : nom exact requis (aucun chemin), " +
			fmt.Sprintf("plafond %d Ko, document absent = erreur explicite (demander à l'application de le déposer).", c.MaxOctetsLecture/1024),
		Parametres: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"nom": map[string]any{"type": "string", "description": "nom exact du fichier dans le dépôt"},
			},
			"required": []string{"nom"},
		},
		Fonction: n.lireDocument,
	}
	if tok, err := TokenGitHubValide(c.GHFichier); err == nil && tok != "" {
		n.enregistrerToolsGitHub()
	}
	return n, nil
}

// OutilPresent : introspection (tests et affichage fail-closed).
func (n *Noyau) OutilPresent(nom string) bool { _, ok := n.outils[nom]; return ok }

// NomsOutils : liste ordonnée des tools disponibles.
func (n *Noyau) NomsOutils() []string {
	sorted := []string{"lire_document", "gh_lire_fichier", "gh_lister_dossier", "gh_lire_issue", "gh_lire_pr", "gh_statut_ci"}
	out := []string{}
	for _, s := range sorted {
		if _, ok := n.outils[s]; ok {
			out = append(out, s)
		}
	}
	for k := range n.outils {
		found := false
		for _, s := range out {
			if s == k {
				found = true
				break
			}
		}
		if !found {
			out = append(out, k)
		}
	}
	return out
}
