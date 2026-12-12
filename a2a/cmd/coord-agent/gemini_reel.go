// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// gemini_reel.go : mode REEL de l'agent A2A Gemini (mission
// M-COORD-A2A-GEMINI-01, issue #77). Débranchement du rail llmbridge :
// Gemini n'est plus atteint au travers d'un pont HTTP JSON intermédiaire,
// mais par le VRAI connecteur moteur (profil applicatif gemini renforcé :
// raisonnement borné, politique STOP-ONLY, vérification du modèle exact),
// servi par le socle A2A de coord-a2a et, si les options du bus sont
// données, annoncé dans l'annuaire live Coord Lang v0.7.
//
// AUCUNE réécriture de contrôle : ChargerConfig et NouveauHTTPEndPoint
// sont les instances du moteur, importées par le pont public
// coordengine/connecteursapi (règle R2). Fail closed intégral :
//   - configuration locale exigée, mode REEL exigé (SIMULE refusé ici) ;
//   - l'autorisation explicite du pilote (fournisseurs, plafonds, date)
//     est validée AU CHARGEMENT par le connecteur lui-même ;
//   - exactement UN fournisseur de profil "gemini" dans la configuration
//     (zéro ou doublon = refus, fail closed) ;
//   - la clé API n'est JAMAIS dans la configuration ni dans le dépôt :
//     elle est lue au moment de l'appel dans la variable d'environnement
//     déclarée par cle_env (triple verrou COORD_MODE_REEL opposé par le
//     connecteur avant tout octet émis) ;
//   - les tarifs et bornes déclarés bornent l'enveloppe conservatrice
//     avant chaque appel (voûte du connecteur, arrondis vers le haut).
//
// Ce fichier ne crée AUCUNE mission, ne déclenche AUCUN appel : la
// qualification réelle (premier appel facturable) reste un acte du
// pilote, par écrit (SEC-01).
package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/dbouzon/osnias-clearing/coord/a2a/agents"

	"coordengine/connecteursapi"
)

// enveloppeGeminiReel : enveloppe de jetons allouée à la voie inférence
// de l'agent REEL (même valeur que la qualification factice LLM-04 ;
// les bornes PAR TENTATIVE restent celles déclarées dans la config).
const enveloppeGeminiReel = 5000

// pointGeminiReel : charge la configuration locale et construit le point
// Gemini RÉEL (mode serveur -fournisseur gemini -reel -config <chemin>).
func pointGeminiReel(chemin string) (connecteursapi.ConnecteurReel, error) {
	if strings.TrimSpace(chemin) == "" {
		return nil, errors.New("gemini reel : -config <chemin> requis (fail closed, jamais de secret dans le fichier)")
	}
	cfg, err := connecteursapi.ChargerConfig(chemin)
	if err != nil {
		return nil, fmt.Errorf("gemini reel : %w", err)
	}
	if cfg.Mode != "REEL" {
		// Le mode SIMULE n'a pas de sens pour un agent qui se déclare RÉEL :
		// refus explicite, jamais de repli silencieux sur un factice.
		return nil, errors.New("gemini reel : mode REEL exigé dans la configuration (SIMULE refusé, fail closed)")
	}
	// Exactement UN fournisseur de profil gemini : l'identité de l'agent
	// doit être non ambiguë (zéro = rien à servir ; doublon = ambiguïté).
	id := ""
	n := 0
	for _, f := range cfg.Fournisseurs {
		if f.Profil == "gemini" {
			id = f.ID
			n++
		}
	}
	if n == 0 {
		return nil, errors.New("gemini reel : aucun fournisseur de profil \"gemini\" dans la configuration (fail closed)")
	}
	if n > 1 {
		return nil, errors.New("gemini reel : plusieurs fournisseurs de profil \"gemini\" (un seul admis, fail closed)")
	}
	f, err := cfg.Fournisseur(id)
	if err != nil {
		return nil, fmt.Errorf("gemini reel : %w", err)
	}
	if strings.TrimSpace(f.CleEnv) == "" {
		return nil, errors.New("gemini reel : cle_env requis pour " + id + " (la clé est lue dans l'environnement, jamais dans un fichier, fail closed)")
	}
	point, err := cfg.NouveauHTTPEndPoint(id)
	if err != nil {
		return nil, fmt.Errorf("gemini reel : %w", err)
	}
	fmt.Printf("GEMINI_REEL : fournisseur %s, modele %s, endpoint declares, cle dans %s (jamais affichee)\n",
		f.ID, f.Modele, f.CleEnv)
	return point, nil
}

// demarrerAgentGeminiReel : sert le point Gemini RÉEL sur le socle A2A
// (voie inférence seule, carte honnête, jeton du rail exigé). Aucun octet
// n'est émis vers le fournisseur au démarrage : seules les délégations
// reçues sur le rail déclenchent des appels, chacun sous triple verrou.
func demarrerAgentGeminiReel(chemin, jeton string, ecouter bool) error {
	if strings.TrimSpace(jeton) == "" {
		return errors.New("gemini reel : -jeton requis en mode serveur (fail closed, jamais vide)")
	}
	point, err := pointGeminiReel(chemin)
	if err != nil {
		return err
	}
	serv, err := agents.DemarrerServeur(agents.OptionsServeur{
		Nom: "coord-agent-gemini-reel", Jeton: jeton,
		Exec: &agents.ExecInférence{Nom: "recepteur", Point: point, Enveloppe: enveloppeGeminiReel},
	})
	if err != nil {
		return err
	}
	fmt.Println("AGENT_PRET :", serv.URL())
	if ecouter {
		select {}
	}
	serv.Fermer()
	return nil
}
