// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Banc isolé #290 : qualification croisée du connecteur coord-linear Python
// (#286, PR #289) contre le bus Go mission-linear (#288, PR #287), via
// Coord Net/TCC/Lang uniquement. Le connecteur Go s'enregistre sous
// mission-linear@coord et sert le contrat C d'actions (deposer_lot /
// boite_lot / ack) grâce à AdaptateurActions. La compatibilité Lang 0.8 est
// activée explicitement en atelier (Versions: 0.8=draft, hors production).
// Boucle mission factice : lit mission-linear@coord, dépose une réponse
// conforme reponse-lang.schema.json, ACK la demande. Jamais de publication.
package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"coordengine/internal/coordlang"
	"coordengine/internal/coordrail"
)

const (
	adresseMission    = "mission-linear@coord"
	adresseConnecteur = "coord-linear@connecteur"
)

func main() {
	dir := flag.String("dir", "", "répertoire persistant du banc (SQLite)")
	api := flag.String("api", "127.0.0.1:8791", "adresse HTTP loopback de l'API bus")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "banc-290 : -dir requis")
		os.Exit(2)
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		log.Fatal(err)
	}
	log.SetFlags(log.LUTC | log.Ltime)

	machine := "coord-linear-client"
	chemin := filepath.Join(*dir, "jetons.json")
	jetonsB64 := map[string]string{}
	if raw, err := os.ReadFile(chemin); err == nil {
		if err := json.Unmarshal(raw, &jetonsB64); err != nil {
			log.Fatal("jetons.json illisible: ", err)
		}
	}
	jetonB64, ok := jetonsB64[machine]
	if !ok {
		jetonB64 = coordrail.NouveauJeton()
		jetonsB64[machine] = jetonB64
		fic, _ := json.Marshal(jetonsB64)
		if err := os.WriteFile(chemin, fic, 0o600); err != nil {
			log.Fatal(err)
		}
	}
	jetonRaw, err := base64.StdEncoding.DecodeString(jetonB64)
	if err != nil || len(jetonRaw) != 32 {
		log.Fatal("jeton invalide")
	}
	charges, err := coordrail.ChargerJetons(chemin)
	if err != nil {
		log.Fatal(err)
	}
	c := coordrail.NouvelleCoordinatrice("atelier-290", charges)
	go func() { _ = c.Servir(nil) }()

	bus, err := coordlang.NouveauBus(coordlang.Config{
		DB:         filepath.Join(*dir, "bus.sqlite"),
		Production: false, // atelier
		Versions:   map[string]string{coordlang.LangVersion08: "draft"}, // 0.8 explicite
	})
	if err != nil {
		log.Fatal(err)
	}
	defer bus.Fermer()
	bus.InscrireProcess("coord", []string{adresseMission})
	bus.InscrireProcess("connecteur", []string{adresseConnecteur})
	bus.EmettreJeton(jetonB64, []string{adresseConnecteur, adresseMission}, time.Time{})
	jetonMission := coordrail.NouveauJeton()
	bus.EmettreJeton(jetonMission, []string{adresseMission}, time.Time{})

	e, err := c.Enregistrer("mission-linear", adresseMission, "coord-connect", "")
	if err != nil {
		log.Fatal(err)
	}
	// Contrat C d'actions servi par le rail standard, sans pont.
	e.AdaptateurActions = coordrail.NouveauAdaptateurActions(bus, func(m string) (string, bool) {
		j, ok := jetonsB64[m]
		return j, ok
	})
	go func() { _ = coordrail.ServirConnecteur(e) }()

	srv := coordlang.NouveauServeur(bus)
	ln, err := net.Listen("tcp", *api)
	if err != nil {
		log.Fatal(err)
	}
	go func() { _ = http.Serve(ln, srv) }()

	go boucleMission(bus, jetonMission)

	fmt.Printf("{\"machine\":%q,\"jeton_b64\":%q,\"jeton_hex\":%q,\"port_coordinatrice\":49152,\"port_connecteur\":%d,\"adresse_connecteur\":%q,\"api\":\"http://%s\"}\n",
		machine, jetonB64, hex.EncodeToString(jetonRaw), e.Port, e.Adresse, *api)
	select {}
}

// boucleMission : mission-linear factice — lit la boîte durable de
// mission-linear@coord, dépose une réponse 0.8 conforme
// reponse-lang.schema.json vers l'émetteur de la demande, puis ACK la demande.
func boucleMission(bus *coordlang.Bus, secret string) {
	vus := map[string]bool{}
	for {
		l, rj := bus.Boite(adresseMission, secret)
		if rj != nil {
			time.Sleep(300 * time.Millisecond)
			continue
		}
		if l.Paquet.ID == "" {
			time.Sleep(150 * time.Millisecond)
			continue
		}
		if vus[l.Paquet.ID] {
			time.Sleep(150 * time.Millisecond)
			continue
		}
		vus[l.Paquet.ID] = true
		var d map[string]any
		if err := json.Unmarshal([]byte(l.Paquet.Payload), &d); err != nil {
			time.Sleep(150 * time.Millisecond)
			continue
		}
		ident, _ := d["identifiant"].(string)
		rep := map[string]any{
			"identifiant": ident,
			"etat":        "ok",
			"texte":       "réponse factice mission-linear (banc #290) pour " + ident,
		}
		corps, _ := json.Marshal(rep)
		p := coordlang.Paquet{
			ID:          coordlang.NouvelID(),
			LangVersion: coordlang.LangVersion08,
			Tour:        l.Paquet.Tour,
			Depart:      adresseMission,
			Arrivee:     l.Paquet.Depart,
			Intention:   coordlang.IntentionInfo,
			Horodatage:  time.Now().UTC().Format("2006-01-02T15:04:05Z"),
			Payload:     string(corps),
		}
		emp, err := coordlang.EmpreinteJCS(p)
		if err != nil {
			continue
		}
		p.Empreinte = emp
		statut, rj := bus.Deposer(p, secret, coordlang.LangVersion08)
		if rj != nil {
			log.Printf("[MISSION] dépôt réponse rejeté id=%s : %v", p.ID, rj)
			continue
		}
		if rj := bus.Ack(adresseMission, l.Paquet.ID, secret); rj != nil {
			log.Printf("[MISSION] ack demande id=%s rejeté : %v", l.Paquet.ID, rj)
			continue
		}
		log.Printf("[MISSION] demande id=%s identifiant=%s -> reponse id=%s statut=%s vers %s (demande ackée)",
			l.Paquet.ID, ident, p.ID, statut, p.Arrivee)
	}
}
