// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Budget en lecture : routes additives GET /api/budget et GET /api/budget/flux
// (M-COORD-CLIENT-01, étape 1). Lecture seule stricte : authLecture (jeton de
// lecture OU token console), aucune mutation n'est possible par construction.
// Source de vérité UNIQUE : l'état de la voûte monétaire portée par chaque
// mission (missions.Enregistrement.Budget) ; aucun compteur parallèle (C8).
// Fail-closed : une mission illisible rend l'état budget INDISPONIBLE (503),
// jamais un zéro silencieux. Le canal de flux n'expose que des agrégats
// numériques (type d'événement + mission) : aucun détail, aucune trace, aucun
// secret, aucun texte de modèle (invariant 9 : la donnée n'est pas une consigne).
package pilot

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"sort"
	"time"
)

const (
	// nbFluxMax borne le nombre d'événements renvoyés par le canal de flux.
	nbFluxMax = 100
)

// typesFluxBudget : types de journal budgétaires exposés par le canal de flux.
// Liste fermée : tout autre type est ignoré (aucun payload ne fuit).
var typesFluxBudget = map[string]bool{
	"APPEL_SIMULE":  true,
	"APPEL_RESERVE": true,
	"APPEL_REUSSI":  true,
	"APPEL_ECHEC":   true,
	"REFUS_BUDGET":  true,
}

// adaptateurBudget : agrégats numériques d'un adaptateur pour une mission.
type adaptateurBudget struct {
	AppelsConsommes  int `json:"appels_consommes"`
	AppelsPlafond    int `json:"appels_plafond"`
	JetonsConsommes  int `json:"jetons_consommes"`
	JetonsPlafond    int `json:"jetons_plafond"`
	CentimesReserves int `json:"centimes_reserves"`
}

// missionBudget : agrégats d'une mission.
type missionBudget struct {
	Issue       string                      `json:"issue"`
	Etat        string                      `json:"etat"`
	Adaptateurs map[string]adaptateurBudget `json:"adaptateurs"`
}

// etatBudget répond à GET /api/budget : état courant de la voûte, horodaté,
// par mission et par adaptateur, avec totaux. La dépense affichée est la
// somme des centimes RÉSERVÉS : estimation locale conservatrice, étiquetée
// « estimée » (ce n'est pas une garantie fournisseur ; réservation ≠ dépense).
func (s *Service) etatBudget(w http.ResponseWriter, r *http.Request) {
	if code, motif := s.authLecture(r); code != 0 {
		s.refusAuth(w, code, motif)
		return
	}
	sorties := []missionBudget{}
	totaux := map[string]int{
		"appels":            0,
		"jetons":            0,
		"centimes_reserves": 0,
	}
	centimesPlafondGlobal := 0
	for _, dir := range s.ref.Lister() {
		enr, err := s.ref.ParDossier(dir)
		if err != nil {
			// Fail-closed : état budget INDISPONIBLE, jamais zéro ni liste
			// partielle silencieuse. Refus explicite 503.
			if jerr := s.journalService(entreeJournal{Type: "REFUS_BUDGET_LECTURE", Detail: "mission illisible pour l'etat budget"}); jerr != nil {
				s.refuser(w, http.StatusServiceUnavailable, "ETAT_BUDGET_INDISPONIBLE",
					"etat budget indisponible : mission illisible ; journal de service indisponible (fail closed)")
				return
			}
			s.refuser(w, http.StatusServiceUnavailable, "ETAT_BUDGET_INDISPONIBLE",
				"etat budget indisponible : mission illisible (fail closed)")
			return
		}
		mb := missionBudget{Issue: enr.Issue, Etat: enr.Mission.State, Adaptateurs: map[string]adaptateurBudget{}}
		noms := map[string]bool{}
		for nom := range enr.Budget.Plafonds.Appels {
			noms[nom] = true
		}
		for nom := range enr.Budget.Plafonds.Jetons {
			noms[nom] = true
		}
		for nom := range enr.Budget.Etat.AppelsConsommes {
			noms[nom] = true
		}
		for nom := range enr.Budget.Etat.JetonsConsommes {
			noms[nom] = true
		}
		for nom := range enr.Budget.Etat.CentimesReserves {
			noms[nom] = true
		}
		for nom := range noms {
			ab := adaptateurBudget{
				AppelsPlafond:    enr.Budget.Plafonds.Appels[nom],
				JetonsPlafond:    enr.Budget.Plafonds.Jetons[nom],
				AppelsConsommes:  enr.Budget.Etat.AppelsConsommes[nom],
				JetonsConsommes:  enr.Budget.Etat.JetonsConsommes[nom],
				CentimesReserves: enr.Budget.Etat.CentimesReserves[nom],
			}
			mb.Adaptateurs[nom] = ab
			totaux["appels"] += ab.AppelsConsommes
			totaux["jetons"] += ab.JetonsConsommes
			totaux["centimes_reserves"] += ab.CentimesReserves
		}
		centimesPlafondGlobal += enr.Budget.Plafonds.Centimes
		sorties = append(sorties, mb)
	}
	sort.Slice(sorties, func(i, j int) bool { return sorties[i].Issue < sorties[j].Issue })
	reponseJSON(w, http.StatusOK, map[string]any{
		"horodatage":               time.Now().UTC().Format(time.RFC3339Nano),
		"portee":                   "serveur",
		"source":                   "voûte monétaire (budget porté par chaque mission)",
		"note_depense":             "dépense estimée = centimes réservés ; estimation locale conservatrice, pas une garantie fournisseur (réservation ≠ dépense)",
		"missions":                 sorties,
		"totaux":                   totaux,
		"centimes_plafond_global":  centimesPlafondGlobal,
		"depense_estimee_centimes": totaux["centimes_reserves"],
	})
}

// evenementBudget : événement de flux, agrégats uniquement : type + mission.
// Aucun détail, aucune trace, aucun secret (invariant 9, 0 payload).
type evenementBudget struct {
	Type  string `json:"type"`
	Issue string `json:"issue"`
}

// fluxBudget répond à GET /api/budget/flux : canal d'événements de flux
// budgétaires, dérivé des journaux de mission, en liste fermée de types
// (typesFluxBudget), borné aux nbFluxMax plus récents, sans AUCUN payload.
// Le canal est en LECTURE SEULE par construction (route GET uniquement) :
// aucune mutation n'est exposée, ni directement, ni via ce canal.
func (s *Service) fluxBudget(w http.ResponseWriter, r *http.Request) {
	if code, motif := s.authLecture(r); code != 0 {
		s.refusAuth(w, code, motif)
		return
	}
	evenements := []evenementBudget{}
	for _, dir := range s.ref.Lister() {
		enr, err := s.ref.ParDossier(dir)
		if err != nil {
			// Fail-closed identique à l'état courant : jamais de liste
			// partiellement silencieuse.
			s.journalService(entreeJournal{Type: "REFUS_BUDGET_LECTURE", Detail: "mission illisible pour le flux budget"})
			s.refuser(w, http.StatusServiceUnavailable, "ETAT_BUDGET_INDISPONIBLE",
				"flux budget indisponible : mission illisible (fail closed)")
			return
		}
		evenements = append(evenements, s.lireEvenementsBudget(enr.Issue)...)
	}
	if len(evenements) > nbFluxMax {
		evenements = evenements[len(evenements)-nbFluxMax:]
	}
	reponseJSON(w, http.StatusOK, map[string]any{
		"horodatage": time.Now().UTC().Format(time.RFC3339Nano),
		"portee":     "serveur",
		"note":       "canal en lecture seule : types fermés, agrégats numériques uniquement, aucun payload ni secret",
		"evenements": evenements,
	})
}

// lireEvenementsBudget lit le journal d'une mission et projette les entrées
// budgétaires (liste fermée) en agrégats {type, issue}. Toute ligne illisible
// est ignorée : le canal ne peut pas échouer sur une ligne isolée, et il ne
// peut pas non plus exposer un contenu hors liste fermée.
func (s *Service) lireEvenementsBudget(issue string) []evenementBudget {
	f, err := os.Open(s.cheminJournal(issue))
	if err != nil {
		return nil
	}
	defer f.Close()
	out := []evenementBudget{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		ligne := bytes.TrimSpace(scanner.Bytes())
		if len(ligne) == 0 {
			continue
		}
		var e struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(ligne, &e); err != nil {
			continue
		}
		if typesFluxBudget[e.Type] {
			out = append(out, evenementBudget{Type: e.Type, Issue: issue})
		}
	}
	return out
}
