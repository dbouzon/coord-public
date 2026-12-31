// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Harnais d'interopérabilité coord-vscode (additif) : démarre en loopback une
// coordinatrice CNET v2 sur 49152 et un connecteur Lang avec adaptateur
// d'appel (SPEC-COORD-LANG-APPEL-01), à partir des paquets de référence
// go/internal/coordrail. Le service hôte expose l'opération « mission.open »
// (création de mission) ; le jeton de test de la machine « coord-vscode » est
// affiché sur stdout en JSON ; aucun secret n'est consigné dans le dépôt.
// Utilisé par interfaces/coord-vscode/demo/interop.cjs.
package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"coordengine/internal/coordlang"
	"coordengine/internal/coordrail"
	"coordengine/internal/manager/mission"
)

// svcMission route les opérations Lang natives exposées par le harnais.
// « mission-vscode.open » est validé contre la définition scellée mission-vscode
// (issue #274) : contrat réel du serveur, pas un mock.
func svcMission(appel coordlang.ChargeAppel) (json.RawMessage, string) {
	switch appel.Operation {
	case "mission.open":
		var p map[string]any
		if err := json.Unmarshal(appel.Params, &p); err != nil {
			return nil, "PARAMS_INVALIDES"
		}
		titre, _ := p["title"].(string)
		objectif, _ := p["objective"].(string)
		if titre == "" || objectif == "" {
			return nil, "PARAMS_INVALIDES"
		}
		id := "M-VSCODE-" + appel.RequestID[:8]
		return json.RawMessage(`{"mission_id":` + strconv.Quote(id) + `,"titre":` + strconv.Quote(titre) + `}`), ""
	case "mission-vscode.open":
		d, err := mission.DefinitionMissionVscode()
		if err != nil {
			return nil, "DEFINITION_INVALIDE"
		}
		var p map[string]any
		if err := json.Unmarshal(appel.Params, &p); err != nil {
			return nil, "PARAMS_INVALIDES"
		}
		if err := mission.ValiderEntree(d, p); err != nil {
			return nil, "PARAMS_INVALIDES"
		}
		if p["type"] != "mission-vscode" {
			return nil, "PARAMS_INVALIDES"
		}
		tache, _ := p["tache"].(string)
		if strings.TrimSpace(tache) == "" {
			return nil, "PARAMS_INVALIDES"
		}
		id := "M-VSCODE-" + appel.RequestID[:8]
		return json.RawMessage(`{"mission_id":` + strconv.Quote(id) + `,"type_mission":"mission-vscode","tache":` + strconv.Quote(tache) + `}`), ""
	default:
		return nil, "OPERATION_INCONNUE"
	}
}

func main() {
	dir, err := os.MkdirTemp("", "coord-vscode-ref")
	if err != nil {
		panic(err)
	}
	machine := "coord-vscode"
	jetonB64 := coordrail.NouveauJeton()
	if _, err := base64.StdEncoding.DecodeString(jetonB64); err != nil {
		panic(err)
	}
	fic, _ := json.Marshal(map[string]string{machine: jetonB64})
	chemin := filepath.Join(dir, "jetons.json")
	if err := os.WriteFile(chemin, fic, 0o600); err != nil {
		panic(err)
	}
	charges, err := coordrail.ChargerJetons(chemin)
	if err != nil {
		panic(err)
	}
	c := coordrail.NouvelleCoordinatrice("atelier-test", charges)

	secret := jetonB64
	bus, err := coordlang.NouveauBus(coordlang.Config{DB: filepath.Join(dir, "bus.sqlite")})
	if err != nil {
		panic(err)
	}
	bus.InscrireProcess("coord", []string{"pilote@coord", "coordinatrice@systeme"})
	bus.EmettreJeton(secret, []string{"coord-vscode@vscode"}, time.Time{})
	reg, err := coordlang.OuvrirRegistreAppels(filepath.Join(dir, "appels.sqlite"))
	if err != nil {
		panic(err)
	}
	svc := func(demandeur string, appel coordlang.ChargeAppel) (json.RawMessage, string) {
		// Audit facultatif de qualification : une ligne par exécution du service.
		// Aucun contenu de tâche ni jeton n'est enregistré.
		if cheminAudit := os.Getenv("COORD_VSCODE_HARNAIS_AUDIT"); cheminAudit != "" {
			f, err := os.OpenFile(cheminAudit, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err != nil {
				return nil, "AUDIT_INDISPONIBLE"
			}
			_, err = fmt.Fprintln(f, appel.RequestID)
			fermeture := f.Close()
			if err != nil || fermeture != nil {
				return nil, "AUDIT_INDISPONIBLE"
			}
		}
		return svcMission(appel)
	}
	e, err := c.Enregistrer("coordinatrice", "coordinatrice@systeme", "coordinatrice", "")
	if err != nil {
		panic(err)
	}
	e.AdaptateurAppel = coordrail.NouveauAdaptateurAppel(bus, reg, svc, secret)

	go func() { _ = c.Servir(nil) }()
	go func() { _ = coordrail.ServirConnecteur(e) }()

	fmt.Printf("{\"machine\":%q,\"jeton_base64\":%q,\"port_coordinatrice\":49152,\"port_connecteur\":%d,\"adresse_connecteur\":%q}\n",
		machine, jetonB64, e.Port, e.Adresse)
	select {}
}

