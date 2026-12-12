// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-LANG-V06-DEMO : intégration COORD Lang v0.6 aux chambres démo
// (chambre atelier + chambre discussion/chat). Chaque message du fil devient
// un paquet v0.6 réel (empreinte sha256-jcs, registre, livraison, ack) sur un
// bus embarqué par projet, strictement additif : la démo se comporte comme
// avant si le bus est indisponible. Démo uniquement : jeton interne en dur,
// jamais un vrai secret. Le front n'émet aucune empreinte pour les autres
// missions ; les traces sont exposées dans le projet (bus_v06).
package main

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
	"sync"
	"time"

	"coordengine/internal/coordlang"
)

// traceV06 : trace d'un échange v0.6, sérialisée avec le projet.
type traceV06 struct {
	ID         string `json:"id"`
	Empreinte  string `json:"empreinte"`
	Statut     string `json:"statut"`
	Code       string `json:"code,omitempty"`
	Intention  string `json:"intention"`
	Depart     string `json:"depart"`
	Arrivee    string `json:"arrivee"`
	Horodatage string `json:"horodatage"`
}

const (
	busV06Process  = "mission"
	busV06Secret   = "demo-bus-v06" // démo uniquement, pas un secret réel
	busV06MaxTrace = 200            // plafond mémoire des traces par projet
)

var (
	busV06Mu    sync.Mutex
	busV06ParID = map[string]*coordlang.Bus{}
)

// busV06Pour : bus embarqué par projet (registre persistant en /tmp).
func busV06Pour(id string) (*coordlang.Bus, error) {
	busV06Mu.Lock()
	defer busV06Mu.Unlock()
	if b, ok := busV06ParID[id]; ok {
		return b, nil
	}
	_ = id // traces persistées dans le projet ; registre mémoire suffisant.
	// Registre en mémoire : aucun accès disque requis (l'environnement de
	// recette du déploiement peut monter /tmp en lecture seule).
	chemin := ":memory:"
	b, err := coordlang.NouveauBus(coordlang.Config{DB: chemin})
	if err != nil {
		return nil, err
	}
	b.InscrireProcess(busV06Process, []string{
		"pilote@" + busV06Process,
		"directeur@" + busV06Process,
		"redacteur@" + busV06Process,
		"systeme@" + busV06Process,
		"coordinatrice@" + busV06Process,
	})
	b.EmettreJeton(busV06Secret, []string{
		"pilote@" + busV06Process, "directeur@" + busV06Process,
		"redacteur@" + busV06Process, "systeme@" + busV06Process,
		"coordinatrice@" + busV06Process,
	}, time.Time{})
	busV06ParID[id] = b
	return b, nil
}

// uuidV06Demo : identifiant v4 conforme à la forme §3.
func uuidV06Demo() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// adresseV06 : rôle du fil -> adresse role@process (§3).
func adresseV06(role string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	switch r {
	case "directeur":
		return "directeur@" + busV06Process
	case "redacteur":
		return "redacteur@" + busV06Process
	case "pilote":
		return "pilote@" + busV06Process
	case "systeme":
		return "systeme@" + busV06Process
	case "coordinatrice":
		return "coordinatrice@" + busV06Process
	default:
		if r == "" {
			return "systeme@" + busV06Process
		}
		// participantes nommées de l'atelier : role@mission tronqué sainement
		if len(r) > 30 {
			r = r[:30]
		}
		return r + "@" + busV06Process
	}
}

// busV06Tracer : chaque message d'une chambre démo (atelier, discussion)
// devient un paquet v0.6 : dépôt signé, livraison, ack, trace conservée.
// Fail-doux : si le bus embarqué est indisponible, la démo continue sans trace.
func (m *moteurDemo) busV06Tracer(p *projetDemo, msg chatMsgDemo) {
	b, err := busV06Pour(p.ID)
	if err != nil {
		return
	}
	depart := adresseV06(msg.Auteur)
	arrivee := adresseV06(msg.Destinataire)
	paquet := coordlang.Paquet{
		ID:          uuidV06Demo(),
		LangVersion: coordlang.LangVersion,
		Tour:        0,
		Depart:      depart,
		Arrivee:     arrivee,
		Intention:   coordlang.IntentionContribution,
		Horodatage:  time.Now().UTC().Format(time.RFC3339),
		Payload:     msg.Texte,
	}
	if paquet.ID == "" {
		return
	}
	empreinte, err := coordlang.EmpreinteJCS(paquet)
	if err != nil {
		return
	}
	paquet.Empreinte = empreinte
	trace := traceV06{
		ID: paquet.ID, Empreinte: empreinte,
		Intention: paquet.Intention, Depart: depart, Arrivee: arrivee,
		Horodatage: paquet.Horodatage,
	}
	statut, rejet := b.Deposer(paquet, busV06Secret, coordlang.LangVersion)
	if rejet != nil {
		trace.Statut = "REJET"
		trace.Code = rejet.Code
	} else {
		trace.Statut = statut
		// Livraison + ack immédiats : le fil démo consomme le paquet.
		if l, rj := b.Boite(arrivee, busV06Secret); rj == nil && l.Paquet.ID != "" {
			b.Ack(arrivee, l.Paquet.ID, busV06Secret)
		}
	}
	m.majEtat(func() {
		p.BusV06 = append(p.BusV06, trace)
		if len(p.BusV06) > busV06MaxTrace {
			p.BusV06 = p.BusV06[len(p.BusV06)-busV06MaxTrace:]
		}
	})
}
