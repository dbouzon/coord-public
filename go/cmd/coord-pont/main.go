// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

// coord-pont : CLI du noyau des ponts multi-IA multi-missions (M-COORD-BRIDGES-01 J1).
// Un échange : coord-pont -mission coord-bridges-01 -fournisseur openai -message "..."
// L'inférence passe par le rail coord.llm.v1 ; aucun secret n'est jamais
// passé en argument (jeton du rail : COORD_BRIDGE_JETON ; token GitHub :
// fichier de confiance 0600 déployé par -deployer-token).
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"coordengine/internal/pont"
)

func main() {
	var (
		mission       = flag.String("mission", "", "identité de mission (obligatoire, [a-z0-9-])")
		message       = flag.String("message", "", "message à envoyer (oustdin si vide)")
		rail          = flag.String("rail", "http://127.0.0.1:8788/v1/chat/completions", "endpoint du rail coord.llm.v1")
		fournisseur   = flag.String("fournisseur", "", "id du registre (affichage seul : le modèle porte le préfixe SDK)")
		modele        = flag.String("modele", "", "identité EXACTE du modèle, préfixe SDK du rail, ex. mistral/mistral-small-latest")
		racine        = flag.String("racine", "", "racine des sessions (défaut ~/.pont)")
		ghDepot       = flag.String("gh-depot", "", "dépôt de confiance du token GitHub (persistant)")
		ghCible       = flag.String("gh-cible", "", "fichier du token GitHub déployé (fs réel, 0600)")
		deployerToken = flag.Bool("deployer-token", false, "déployer le token GitHub du dépôt de confiance puis sortir")
	)
	flag.Parse()

	if *deployerToken {
		if *ghDepot == "" || *ghCible == "" {
			fatal("-gh-depot et -gh-cible requis avec -deployer-token")
		}
		if err := pont.DeployerTokenGitHub(*ghDepot, *ghCible); err != nil {
			fatal(err.Error())
		}
		fmt.Println("token GitHub déployé (0600)")
		return
	}

	if *mission == "" {
		fatal("-mission requis")
	}
	if *modele == "" {
		fatal("-modele requis (identité exacte, préfixe SDK du rail)")
	}
	if *racine == "" {
		*racine = pont.RacineDefaut()
	}
	jeton := os.Getenv("COORD_BRIDGE_JETON")
	if jeton == "" {
		fatal("COORD_BRIDGE_JETON requis (jamais en argument de ligne de commande)")
	}

	texte := *message
	if texte == "" {
		b, err := io.ReadAll(os.Stdin)
		if err != nil {
			fatal("lecture stdin : " + err.Error())
		}
		texte = strings.TrimSpace(string(b))
	}
	if texte == "" {
		fatal("message vide")
	}

	cfg := pont.Config{
		RailURL:   *rail,
		Jeton:     jeton,
		Modele:    *modele,
		Racine:    *racine,
		GHFichier: *ghCible,
	}
	noyau, err := pont.NouveauNoyau(cfg)
	if err != nil {
		fatal(err.Error())
	}
	sess, err := pont.NouvelleSession(*mission, *racine)
	if err != nil {
		fatal(err.Error())
	}
	outils := noyau.NomsOutils()
	fmt.Fprintf(os.Stderr, "(mission %s ; fournisseur %q ; tools : %s)\n", *mission, *fournisseur, strings.Join(outils, ", "))
	reponse, err := noyau.Echanger(sess, texte)
	if err != nil {
		fatal(err.Error())
	}
	fmt.Println(reponse)
}

func fatal(msg string) {
	fmt.Fprintln(os.Stderr, "ERREUR : "+msg)
	os.Exit(1)
}
