// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Passerelle client v1 (M-COORD-CLIENT-EXT-02, A0.2) : routes GET
// /.well-known/coord.json et /api/client/v1/* strictement en lecture seule,
// sans jeton au lot A : identité imposée par le serveur (lecteur-client),
// service en écoute loopback uniquement. Contrat figé en A0.1 :
// docs/contrats/client-v1.md. Source de vérité UNIQUE pour le budget : la
// voûte monétaire du service coord-pilot (décision D1, source déjà lue par
// les routes GET /api/budget de M-COORD-CLIENT-01) : aucun compteur parallèle
// (C8). Fail-closed partout : mission ou voûte illisible ⇒ refus explicite
// 503, jamais de zéro ni de liste partielle silencieuse. Le champ detail du
// journal n'est jamais exposé (invariant 9 : la donnée n'est pas une
// consigne). Isolation fail-closed (revue #228) : la passerelle ne sert
// qu'un référentiel portant le marqueur opt-in acces-client.opt-in à sa
// racine ; sans marqueur, 503 PASSERELLE_NON_AUTORISEE sur toutes les
// routes, avant toute lecture. Curseur du canal de flux : séquence
// ABSOLUE du flux, jamais une position dans la fenêtre tronquée.
package pilot

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"coordengine/internal/missions"
)

const (
	// versionContratClient : version du contrat passerelle (A0.1 figé).
	versionContratClient = "1"
	// roleClientLotA : identité imposée par le serveur au lot A (aucune
	// session ; aucune mutation n'existe par construction).
	roleClientLotA = "lecteur-client"
	// nbPreuvesMax borne les preuves exposées par mission (décision D6).
	nbPreuvesMax = 20
	// generationFluxA02 : génération du canal de flux, fixée à 1 en A0.2
	// (l'incrément au redémarrage est un incrément de contrat versionné).
	generationFluxA02 = 1
	// nomMarqueurClient : marqueur opt-in posé à la racine du référentiel
	// missions par le pilote. Isolation fail-closed (revue #228) : sans ce
	// marqueur la passerelle ne sert AUCUNE route — une instance pointée
	// sur un référentiel de missions réelles n'expose jamais celles-ci.
	nomMarqueurClient = "acces-client.opt-in"
)

// reponseJSONClient : comme reponseJSON, avec Cache-Control: no-store sur
// toutes les réponses dynamiques de la passerelle (contrat A0.1).
func reponseJSONClient(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Cache-Control", "no-store")
	reponseJSON(w, code, v)
}

// erreurClient : enveloppe d'erreur de la passerelle (annexe B, figée).
// Message lisible et expurgé : jamais de secret, jamais de detail de journal.
func (s *Service) erreurClient(w http.ResponseWriter, codeHTTP int, code, message string) {
	reponseJSONClient(w, codeHTTP, map[string]any{
		"error": map[string]any{
			"code":       code,
			"message":    message,
			"request_id": s.trace(),
		},
	})
}

// marqueurClient : contenu du marqueur opt-in acces-client.opt-in
// (revue #228, 2e tour) : liste EXPLICITE des missions autorisées. Le
// marqueur n'ouvre jamais le référentiel entier : seules les missions
// listées sont servies ; les autres missions du référentiel (réelles
// notamment) restent invisibles (404, listes, flux et totaux exclus).
type marqueurClient struct {
	Missions []string `json:"missions"`
}

// accesClient : garde d'isolation fail-closed (revue #228). Toutes les
// routes de la passerelle passent ici AVANT toute lecture : marqueur
// opt-in acces-client.opt-in absent ou illisible à la racine du
// référentiel ⇒ refus 503 PASSERELLE_NON_AUTORISEE, jamais de donnée de
// mission. Retourne la liste explicite des missions autorisées.
func (s *Service) accesClient(w http.ResponseWriter) (map[string]bool, bool) {
	brut, err := os.ReadFile(filepath.Join(s.ref.Racine(), nomMarqueurClient))
	if err != nil {
		s.journalService(entreeJournal{Type: "REFUS_CLIENT_ACCES",
			Detail: "référentiel sans marqueur acces-client.opt-in (isolation, fail closed)"})
		s.erreurClient(w, http.StatusServiceUnavailable, "PASSERELLE_NON_AUTORISEE",
			"passerelle non autorisée sur ce référentiel : marqueur acces-client.opt-in absent (fail closed)")
		return nil, false
	}
	var m marqueurClient
	if err := json.Unmarshal(brut, &m); err != nil {
		s.journalService(entreeJournal{Type: "REFUS_CLIENT_ACCES",
			Detail: "marqueur acces-client.opt-in illisible (isolation, fail closed)"})
		s.erreurClient(w, http.StatusServiceUnavailable, "PASSERELLE_NON_AUTORISEE",
			"marqueur acces-client.opt-in illisible (fail closed)")
		return nil, false
	}
	autorisees := map[string]bool{}
	for _, issue := range m.Missions {
		autorisees[issue] = true
	}
	return autorisees, true
}

// decouvrirClient répond à GET /.well-known/coord.json (contrat A0.1).
func (s *Service) decouvrirClient(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.accesClient(w); !ok {
		return
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"contract_version": versionContratClient,
		"name":             "coord-plugin",
		"operator":         "opérateur local",
		"mode":             "local",
		"api_base":         "/api/client/v1",
		"capabilities":     []string{"missions", "budget", "budget_flux"},
	})
}

// statutClient répond à GET /api/client/v1/status.
func (s *Service) statutClient(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.accesClient(w); !ok {
		return
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"contract_version": versionContratClient,
		"mode":             "local",
		"role":             roleClientLotA,
		"server_time":      time.Now().UTC().Format(time.RFC3339Nano),
		"capabilities":     []string{"missions", "budget", "budget_flux"},
	})
}

// missionsClient répond à GET /api/client/v1/missions. Fail-closed : une
// mission illisible rend la liste indisponible (503), jamais partielle.
func (s *Service) missionsClient(w http.ResponseWriter, r *http.Request) {
	autorisees, ok := s.accesClient(w)
	if !ok {
		return
	}
	items := []map[string]any{}
	for _, dir := range s.ref.Lister() {
		enr, err := s.ref.ParDossier(dir)
		if err != nil {
			s.journalService(entreeJournal{Type: "REFUS_CLIENT_LECTURE", Detail: "mission illisible pour la passerelle client"})
			s.erreurClient(w, http.StatusServiceUnavailable, "ERREUR_INTERNE",
				"missions indisponibles : mission illisible (fail closed)")
			return
		}
		if !autorisees[enr.Issue] {
			continue
		}
		items = append(items, map[string]any{
			"mission_id":   enr.Issue,
			"status":       enr.Mission.State,
			"arret":        enr.Arret.Actif,
			"type_mission": enr.TypeMission,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i]["mission_id"].(string) < items[j]["mission_id"].(string)
	})
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"items":       items,
		"next_cursor": nil,
	})
}

// missionClient répond à GET /api/client/v1/missions/{id}. Les preuves sont
// le journal de mission projeté en liste fermée (type uniquement, champ
// detail JAMAIS exposé), 20 dernières maximum (D6), champ truncated.
func (s *Service) missionClient(w http.ResponseWriter, r *http.Request) {
	autorisees, ok := s.accesClient(w)
	if !ok {
		return
	}
	issue := r.PathValue("id")
	enr, err := s.ref.Obtenir(issue)
	if err != nil {
		s.erreurClient(w, http.StatusNotFound, "NON_TROUVE",
			"mission inconnue : "+issue)
		return
	}
	if !autorisees[issue] {
		s.erreurClient(w, http.StatusNotFound, "NON_TROUVE",
			"mission inconnue : "+issue)
		return
	}
	fk, _ := missions.Empreinte(enr)
	preuves, tronque := s.preuvesClient(issue)
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"mission_id":   enr.Issue,
		"status":       enr.Mission.State,
		"arret":        enr.Arret.Actif,
		"type_mission": enr.TypeMission,
		"role":         roleClientLotA,
		"empreinte":    fk,
		"budget":       enr.Budget.ResumeCompteurs(),
		"preuves":      preuves,
		"truncated":    tronque,
	})
}

// preuvesClient projette le journal d'une mission en preuves (type
// uniquement, jamais le detail), 20 dernières (D6), ordre du journal.
func (s *Service) preuvesClient(issue string) ([]map[string]any, bool) {
	out := []map[string]any{}
	lignes := lireLignesJournalClient(s.cheminJournal(issue))
	for i := len(lignes) - 1; i >= 0 && len(out) < nbPreuvesMax; i-- {
		var e struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(lignes[i], &e); err != nil || e.Type == "" {
			continue
		}
		out = append(out, map[string]any{"type": e.Type})
	}
	// ordre chronologique du journal (plus récentes en dernier).
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, len(lignes) > nbPreuvesMax
}

// missionBudgetClient : agrégats d'une mission pour la passerelle, avec le
// plafond global de centimes (totaux de la voûte, D1).
type missionBudgetClient struct {
	Mission missionBudget
	Plafond int
}

// tokensClientBlock : bloc tokens de la passerelle (M-COORD-TOKENS-01) :
// totaux par direction quand TOUT l'historique consomme est ventile ;
// sinon null + INDISPONIBLE (jamais de zero invente).
func tokensClientBlock(entrants, sortants int, disponible bool) map[string]any {
	if !disponible {
		return map[string]any{"entrants": nil, "sortants": nil, "etat": "INDISPONIBLE"}
	}
	return map[string]any{"entrants": entrants, "sortants": sortants, "etat": "DISPONIBLE"}
}

// budgetGlobalClient répond à GET /api/client/v1/budget : état GLOBAL de la
// voûte (annexe E, option 1 ratifiée), MÊME source que /api/budget (D1).
func (s *Service) budgetGlobalClient(w http.ResponseWriter, r *http.Request) {
	autorisees, ok := s.accesClient(w)
	if !ok {
		return
	}
	s.budgetClient(w, "", autorisees)
}

// budgetMissionClient répond à GET /api/client/v1/missions/{id}/budget.
func (s *Service) budgetMissionClient(w http.ResponseWriter, r *http.Request) {
	autorisees, ok := s.accesClient(w)
	if !ok {
		return
	}
	issue := r.PathValue("id")
	if _, err := s.ref.Obtenir(issue); err != nil {
		s.erreurClient(w, http.StatusNotFound, "NON_TROUVE",
			"mission inconnue : "+issue)
		return
	}
	if !autorisees[issue] {
		s.erreurClient(w, http.StatusNotFound, "NON_TROUVE",
			"mission inconnue : "+issue)
		return
	}
	s.budgetClient(w, issue, autorisees)
}

// budgetClient assemble l'état budget de la passerelle. issue vide =
// global (toutes missions AUTORISÉES uniquement, revue #228 : les totaux
// n'incluent jamais une mission non listée au marqueur) ; sinon périmètre
// de la mission. Fail-closed 503 ETAT_BUDGET_INDISPONIBLE : jamais de
// zéro silencieux.
func (s *Service) budgetClient(w http.ResponseWriter, issue string, autorisees map[string]bool) {
	items := []map[string]any{}
	appels, jetons, centimes, plafond := 0, 0, 0, 0
	tokensEntrants, tokensSortants := 0, 0
	tokensDispo := true
	for _, dir := range s.ref.Lister() {
		enr, err := s.ref.ParDossier(dir)
		if err != nil {
			s.journalService(entreeJournal{Type: "REFUS_BUDGET_LECTURE", Detail: "mission illisible pour la passerelle client"})
			s.erreurClient(w, http.StatusServiceUnavailable, "ETAT_BUDGET_INDISPONIBLE",
				"état budget indisponible : mission illisible (fail closed)")
			return
		}
		if !autorisees[enr.Issue] {
			continue
		}
		if issue != "" && enr.Issue != issue {
			continue
		}
		mb := missionBudget{Issue: enr.Issue, Etat: enr.Mission.State,
			Adaptateurs: map[string]adaptateurBudget{}}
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
			appels += ab.AppelsConsommes
			jetons += ab.JetonsConsommes
			centimes += ab.CentimesReserves
		}
		plafond += enr.Budget.Plafonds.Centimes
		e, s, dispo := enr.Budget.JetonsVentiles()
		if !dispo {
			tokensDispo = false
		} else {
			tokensEntrants += e
			tokensSortants += s
		}
		items = append(items, map[string]any{
			"issue": mb.Issue, "etat": mb.Etat, "adaptateurs": mb.Adaptateurs,
			"type_mission": enr.TypeMission,
			"tokens":       tokensClientBlock(e, s, dispo),
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i]["issue"].(string) < items[j]["issue"].(string)
	})
	missionID := any(nil)
	if issue != "" {
		missionID = issue
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"scope":                    ternaire(issue == "", "global", "mission"),
		"mission_id":               missionID,
		"timestamp":                time.Now().UTC().Format(time.RFC3339Nano),
		"vault_source":             "voûte coord-pilot (décision D1, source unique)",
		"missions":                 items,
		"totaux":                   map[string]int{"appels": appels, "jetons": jetons, "centimes_reserves": centimes},
		"tokens":                   tokensClientBlock(tokensEntrants, tokensSortants, tokensDispo),
		"centimes_plafond_global":  plafond,
		"depense_estimee_centimes": centimes,
		"note_depense":             "dépense estimée = centimes réservés ; estimation locale conservatrice, pas une garantie fournisseur (réservation ≠ dépense)",
	})
}

// fluxBudgetGlobalClient répond à GET /api/client/v1/budget/flux ; la variante
// par mission est servie par fluxBudgetMissionClient.
func (s *Service) fluxBudgetGlobalClient(w http.ResponseWriter, r *http.Request) {
	autorisees, ok := s.accesClient(w)
	if !ok {
		return
	}
	s.fluxBudgetClient(w, r, autorisees, "")
}

// fluxBudgetMissionClient répond à GET /api/client/v1/missions/{id}/budget/flux.
func (s *Service) fluxBudgetMissionClient(w http.ResponseWriter, r *http.Request) {
	autorisees, ok := s.accesClient(w)
	if !ok {
		return
	}
	issue := r.PathValue("id")
	if _, err := s.ref.Obtenir(issue); err != nil {
		s.erreurClient(w, http.StatusNotFound, "NON_TROUVE",
			"mission inconnue : "+issue)
		return
	}
	if !autorisees[issue] {
		s.erreurClient(w, http.StatusNotFound, "NON_TROUVE",
			"mission inconnue : "+issue)
		return
	}
	s.fluxBudgetClient(w, r, autorisees, issue)
}

// fluxBudgetClient : canal d'événements budgétaires de la passerelle, en
// lecture seule, liste fermée de types, AUCUN payload (type + mission
// uniquement). Périmètre mission : curseur "gen:idx", idx = séquence
// absolue du flux DE CETTE mission (journal append-only : positions
// stables après redémarrage). Périmètre global (revue #228, 2e tour) :
// le flux global est la concaténation ordonnée (mission, index) des
// flux par mission et le curseur "gen:{marques}" porte, PAR MISSION, le
// prochain index non consommé : un nouvel événement dans une mission ne
// décale JAMAIS les positions des autres, ni après redémarrage (les
// positions dérivent des journaux, pas de l'instance).
func (s *Service) fluxBudgetClient(w http.ResponseWriter, r *http.Request, autorisees map[string]bool, issue string) {
	parMission := map[string][]map[string]any{}
	ordre := []string{}
	for _, dir := range s.ref.Lister() {
		enr, err := s.ref.ParDossier(dir)
		if err != nil {
			s.journalService(entreeJournal{Type: "REFUS_BUDGET_LECTURE", Detail: "mission illisible pour le flux client"})
			s.erreurClient(w, http.StatusServiceUnavailable, "ETAT_BUDGET_INDISPONIBLE",
				"flux budget indisponible : mission illisible (fail closed)")
			return
		}
		if !autorisees[enr.Issue] || (issue != "" && enr.Issue != issue) {
			continue
		}
		parMission[enr.Issue] = s.lireEvenementsBudgetClient(enr.Issue)
		ordre = append(ordre, enr.Issue)
	}
	sort.Strings(ordre)

	if issue != "" {
		s.fluxMissionClient(w, r, parMission[issue])
		return
	}
	s.fluxGlobalClient(w, r, ordre, parMission)
}

// fluxMissionClient sert le flux d'une mission : chaque événement porte
// sa séquence absolue dans le flux de sa mission ; le curseur encode le
// prochain index attendu. Curseur expurgé de la rétention : 410.
func (s *Service) fluxMissionClient(w http.ResponseWriter, r *http.Request, events []map[string]any) {
	total := len(events)
	debut := 0
	if total > nbFluxMax {
		debut = total - nbFluxMax
	}
	offset, ok := s.curseurMissionClient(w, r, total, debut)
	if !ok {
		return // refus déjà émis
	}
	suite := append([]map[string]any{}, events[offset:]...)
	for i := range suite {
		suite[i]["seq"] = offset + i + 1
	}
	suivant := ""
	if len(suite) > 0 {
		suivant = base64.StdEncoding.EncodeToString(
			[]byte(fmt.Sprintf("%d:%d", generationFluxA02, offset+len(suite))))
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"generation":  generationFluxA02,
		"cursor":      r.URL.Query().Get("curseur"),
		"next_cursor": suivant,
		"events":      suite,
		"retention":   map[string]int{"max_events": nbFluxMax},
		"note":        "canal en lecture seule : types fermés, agrégats uniquement, aucun payload ni secret",
	})
}

// fluxGlobalClient sert le flux global (revue #228, 2e tour) : événements
// ordonnés (mission, index) ; le curseur porte par mission le prochain
// index non consommé ("gen:{marques}", base64). Les positions étant
// propres à chaque mission, un événement ajouté à une mission ne décale
// aucune autre position, et un redémarrage ne change aucune position :
// curseurs valides sans doublon ni trou. Revue #228, 3e tour : au-delà
// de la fenêtre de réponse, les plus anciens sont livrés d'abord et les
// marques n'avancent QUE pour les événements livrés. Revue #228, 4e
// tour : PREMIÈRE lecture = chaque mission démarre à sa première
// position encore retenue (fenêtre de rétention) ; les événements
// antérieurs sont indisponibles, signalés par truncated:true (jamais
// servis). Pagination : une mission non encore servie CONSERVE cette
// position, les marques n'avancent QUE sur le livré ; une marque
// explicite sortie de la fenêtre entre deux lectures : 410
// CURSEUR_EXPIRE (curseurGlobalClient). Aucune perte silencieuse.
func (s *Service) fluxGlobalClient(w http.ResponseWriter, r *http.Request, ordre []string, parMission map[string][]map[string]any) {
	marques, ok := s.curseurGlobalClient(w, r, parMission)
	if !ok {
		return // refus déjà émis
	}
	// Revue #228, 4e tour : départ de chaque mission = max(marque,
	// première position encore retenue). Première lecture : les
	// événements antérieurs à la fenêtre sont INDISPONIBLES, jamais
	// livrés, signalés par truncated:true. Pagination : une mission non
	// encore servie conserve ce départ, les marques n'avancent QUE pour
	// les événements livrés (aucune perte silencieuse ; une marque
	// explicite sortie de la fenêtre a été refusée 410 en amont).
	eligibles := []map[string]any{}
	departs := map[string]int{}
	tronque := false
	for _, m := range ordre {
		total := len(parMission[m])
		debut := 0
		if total > nbFluxMax {
			debut = total - nbFluxMax
		}
		depuis := 0
		if wm, present := marques[m]; present && wm >= 0 {
			depuis = wm
		}
		if depuis < debut {
			depuis = debut
			tronque = true // événements antérieurs indisponibles (rétention)
		}
		departs[m] = depuis
		for i := depuis; i < total; i++ {
			eligibles = append(eligibles, map[string]any{
				"type": parMission[m][i]["type"], "mission_id": m, "seq": i + 1,
			})
		}
	}
	if len(eligibles) > nbFluxMax {
		eligibles = eligibles[:nbFluxMax]
		tronque = true // il reste des événements à paginer (next_cursor)
	}
	// Marques suivantes : départ retenu (jamais sous la fenêtre),
	// avancé uniquement par les événements EFFECTIVEMENT livrés.
	suivantes := map[string]int{}
	for _, m := range ordre {
		suivantes[m] = departs[m]
	}
	for _, e := range eligibles {
		m := e["mission_id"].(string)
		if idx := e["seq"].(int); idx > suivantes[m] {
			suivantes[m] = idx
		}
	}
	suivant := ""
	if len(eligibles) > 0 {
		brut, _ := json.Marshal(suivantes)
		suivant = base64.StdEncoding.EncodeToString(
			[]byte(fmt.Sprintf("%d:%s", generationFluxA02, brut)))
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"generation":  generationFluxA02,
		"cursor":      r.URL.Query().Get("curseur"),
		"next_cursor": suivant,
		"events":      eligibles,
		"truncated":   tronque,
		"retention":   map[string]int{"max_events": nbFluxMax},
		"note":        "canal en lecture seule : types fermés, agrégats uniquement, aucun payload ni secret",
	})
}

// curseurMissionClient décode le curseur du flux d'une mission (annexe D)
// et retourne l'index absolu de départ ; refus REQUETE_INVALIDE /
// GENERATION_CHANGE / CURSEUR_EXPIRE émis par la fonction. Curseur
// absent : 0. offset = séquence absolue du prochain événement attendu ;
// total = nombre d'événements du flux ; debut = index du plus ancien
// encore retenu.
func (s *Service) curseurMissionClient(w http.ResponseWriter, r *http.Request, total, debut int) (int, bool) {
	c := r.URL.Query().Get("curseur")
	if c == "" {
		return 0, true
	}
	brut, err := base64.StdEncoding.DecodeString(c)
	if err != nil {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur illisible")
		return 0, false
	}
	parts := strings.SplitN(string(brut), ":", 2)
	if len(parts) != 2 {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur mal formé")
		return 0, false
	}
	gen, err1 := strconv.Atoi(parts[0])
	off, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || off < 0 {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur mal formé")
		return 0, false
	}
	if gen != generationFluxA02 {
		s.erreurClient(w, http.StatusConflict, "GENERATION_CHANGE",
			"rupture de continuité du flux : recharger l'état horodaté")
		return 0, false
	}
	if off > total {
		s.erreurClient(w, http.StatusGone, "CURSEUR_EXPIRE",
			"curseur au-delà du flux : recharger l'état horodaté")
		return 0, false
	}
	if off < debut {
		s.erreurClient(w, http.StatusGone, "CURSEUR_EXPIRE",
			"curseur expurgé de la rétention : recharger l'état horodaté")
		return 0, false
	}
	return off, true
}

// curseurGlobalClient décode le curseur du flux global (revue #228,
// 2e tour) : base64 "gen:{marques JSON}", marques = par mission le
// prochain index non consommé. Curseur absent : nil (tout consommer).
// Marque au-delà du flux, ou antérieure à la fenêtre de rétention, de
// sa mission : 410 CURSEUR_EXPIRE (les positions dérivent des journaux :
// elles survivent au redémarrage ; la rétention seule peut imposer une
// perte, jamais silencieusement).
func (s *Service) curseurGlobalClient(w http.ResponseWriter, r *http.Request, parMission map[string][]map[string]any) (map[string]int, bool) {
	c := r.URL.Query().Get("curseur")
	if c == "" {
		return nil, true
	}
	brut, err := base64.StdEncoding.DecodeString(c)
	if err != nil {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur illisible")
		return nil, false
	}
	parts := strings.SplitN(string(brut), ":", 2)
	if len(parts) != 2 {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur mal formé")
		return nil, false
	}
	gen, err1 := strconv.Atoi(parts[0])
	if err1 != nil {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur mal formé")
		return nil, false
	}
	if gen != generationFluxA02 {
		s.erreurClient(w, http.StatusConflict, "GENERATION_CHANGE",
			"rupture de continuité du flux : recharger l'état horodaté")
		return nil, false
	}
	var marques map[string]int
	if err := json.Unmarshal([]byte(parts[1]), &marques); err != nil {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "curseur mal formé")
		return nil, false
	}
	for m, wm := range marques {
		total := len(parMission[m])
		debut := 0
		if total > nbFluxMax {
			debut = total - nbFluxMax
		}
		if wm < 0 || wm > total {
			s.erreurClient(w, http.StatusGone, "CURSEUR_EXPIRE",
				"curseur au-delà du flux d'une mission : recharger l'état horodaté")
			return nil, false
		}
		if wm < debut {
			s.erreurClient(w, http.StatusGone, "CURSEUR_EXPIRE",
				"curseur expurgé de la rétention d'une mission : recharger l'état horodaté")
			return nil, false
		}
	}
	return marques, true
}

// lireEvenementsBudgetClient lit le journal d'une mission et projette les
// entrées budgétaires (liste fermée typesFluxBudget) en {type}. Toute ligne
// illisible est ignorée ; aucun payload ne peut fuiter par construction.
func (s *Service) lireEvenementsBudgetClient(issue string) []map[string]any {
	out := []map[string]any{}
	for _, ligne := range lireLignesJournalClient(s.cheminJournal(issue)) {
		var e struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(ligne, &e); err != nil {
			continue
		}
		if typesFluxBudget[e.Type] {
			out = append(out, map[string]any{"type": e.Type})
		}
	}
	return out
}

// lireLignesJournalClient lit les lignes non vides d'un journal (octets
// bruts, aucune interprétation) ; fichier absent : liste vide.
func lireLignesJournalClient(chemin string) [][]byte {
	f, err := os.Open(chemin)
	if err != nil {
		return nil
	}
	defer f.Close()
	out := [][]byte{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		ligne := bytes.TrimSpace(scanner.Bytes())
		if len(ligne) > 0 {
			out = append(out, append([]byte{}, ligne...))
		}
	}
	return out
}

// ternaire : utilitaire local (le module ne dépend pas de generics superflus).
func ternaire(cond bool, a, b string) string {
	if cond {
		return a
	}
	return b
}
