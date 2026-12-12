// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-RESOLUTION-01 : COORD-C, chambre de RÉSOLUTION CONVERGENTE
// (SPEC-RESOLUTION-01 v0.3, figée par le pilote le 04/12/2026). Deux
// IA cherchent ensemble une solution technique convergente pour
// atteindre un OBJECTIF obligatoire, avec ou sans documents annexés
// (PDF déposé ou URL, optionnels). Cycle imposé P/C/A/S à rôles
// alternés par cycle : Proposition structurée, Critique étiquetée
// (BLOQUANT/NON_BLOQUANT), Arbitrage point par point (TRAITÉ/REJETÉ),
// Synthèse (liste des bloquants restants → VALIDEE si vide).
// Budget 20 appels LLM avec remboursement des échecs techniques,
// timeout global 12 min, max 6 cycles, escalade pilote ATTENTE_PILOTE
// au cycle 4 si des bloquants restent ouverts, livrable = fiche
// solution en 7 sections (critique rédige, propositrice relit
// l'exactitude factuelle).
//
// Comme COORD-D, le moteur ne valide QUE LA FORME, jamais le fond :
// les étiquettes BLOQUANT/TRAITÉ/VALIDEE sont des proxys de forme
// imparfaits, documentés comme tels (spec §1).
package main

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ccBudgetAppels  = 20                // coupe dure (spec budget, C9 du débat).
	ccMaxCycles     = 6                 // max de cycles P/C/A/S.
	ccCycleEscalade = 4                 // escalade ATTENTE_PILOTE si bloquants ouverts.
	ccTimeoutGlobal = 12 * time.Minute  // timeout global de la chambre.
	ccPhaseDelai    = 120 * time.Second // délai par appel LLM.
)

// Statuts de la chambre (note front v0.2 : jamais de bandeau
// « INCOMPLET — CRASH » ; INCOMPLET couvre timeout/budget/cycles).
const (
	ccStatutValidee       = "VALIDEE"
	ccStatutIncomplet     = "INCOMPLET"
	ccStatutAttentePilote = "ATTENTE_PILOTE"
)

// ccEtatResolution : machine de la chambre COORD-C.
type ccEtatResolution struct {
	m         *moteurDemo
	p         *projetDemo
	cycle     int      // cycle courant (1..ccMaxCycles)
	budget    int      // appels LLM consommés (coupe dure à ccBudgetAppels)
	bloquants []string // points BLOQUANTS ouverts (arbitrage non traité)
	source    string   // documents annexés (texte extrait), "" si aucun
	brut      string   // texte brut extrait (anti-injection verbatim)
	resume    bool     // source tronquée : résumée
	journal   []journalDebat
	deadline  time.Time // timeout global
	reprise   bool      // reprise après escalade ATTENTE_PILOTE
	decisions string    // décisions du pilote depuis l'escalade
}

// ccNombre : entier relu depuis p.Critique persisté en JSON
// (les nombres y reviennent en float64).
func ccNombre(v any) int {
	switch n := v.(type) {
	case int:
		return n
	case float64:
		return int(n)
	}
	return 0
}

// ccListe : []string relu depuis p.Critique persisté en JSON.
func ccListe(v any) []string {
	switch l := v.(type) {
	case []string:
		return l
	case []any:
		out := make([]string, 0, len(l))
		for _, e := range l {
			if t, ok := e.(string); ok {
				out = append(out, t)
			}
		}
		return out
	}
	return nil
}

// ccDecisionsPilote : messages du PILOTE postérieurs à l'escalade —
// la reprise exige une décision explicite (spec v0.3, escalade).
func ccDecisionsPilote(fil []chatMsgDemo, apresID int) []string {
	var out []string
	for _, msg := range fil {
		if msg.ID > apresID && msg.Auteur == chatRolePilote {
			if t := strings.TrimSpace(msg.Texte); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// ccConsommer : budget ; faux = coupe dure.
func (c *ccEtatResolution) ccConsommer() bool {
	if c.budget >= ccBudgetAppels {
		return false
	}
	c.budget++
	return true
}

// ccRembourser : échec TECHNIQUE sans réponse ne consomme pas.
func (c *ccEtatResolution) ccRembourser() {
	if c.budget > 0 {
		c.budget--
	}
}

// ccJournaliser : entrée du journal de mission.
func (c *ccEtatResolution) ccJournaliser(prompt, reponse, modele, motif string) {
	c.journal = append(c.journal, journalDebat{
		Prompt: prompt, Reponse: reponse, Timestamp: maintenantDemo(),
		Modele: modele, MotifArret: motif,
	})
}

// ccSourceEncapsulee : documents annexés balisés <source>, ou
// mention explicite « aucune documentation fournie » (spec : les
// documents sont OPTIONNELS, l'objectif est obligatoire).
func (c *ccEtatResolution) ccSourceEncapsulee() string {
	if c.source == "" {
		return "Aucune documentation annexée : travaille depuis l'objectif " +
			"et tes connaissances techniques."
	}
	mention := ""
	if c.resume {
		mention = "\nSOURCE TRONQUÉE : résumé des documents transmis ; ne prétends " +
			"pas avoir lu l'intégralité."
	}
	return "<source>\n" + c.source + "\n</source>" + mention
}

// ccAppel : appel LLM d'une IA du binôme avec délai réduit au
// temps restant du timeout global (12 min).
func (m *moteurDemo) ccAppel(p *projetDemo, role, etape, systeme, demande string,
	restant time.Duration) dcResultat {
	delai := ccPhaseDelai
	if restant < delai {
		delai = restant
	}
	if delai <= 0 {
		return dcResultat{retarde: true}
	}
	return m.dcAppel(p, role, etape, systeme, demande, delai)
}

// ---- Parsing de forme (étiquettes, proxys documentés spec §1) --------

// ccEtiquetteLigne : étiquette en TÊTE de ligne (après trim), en
// majuscules tolérantes. "BLOQUANT: x" → ("BLOQUANT", "x").
func ccEtiquetteLigne(ligne string) (etiquette, corps string) {
	t := strings.TrimSpace(ligne)
	i := strings.Index(t, ":")
	if i <= 0 {
		return "", ""
	}
	cand := strings.ToUpper(strings.TrimSpace(t[:i]))
	switch cand {
	case "BLOQUANT", "NON_BLOQUANT", "TRAITÉ", "TRAITE", "REJETÉ", "REJETE":
		if cand == "TRAITE" {
			cand = "TRAITÉ"
		}
		if cand == "REJETE" {
			cand = "REJETÉ"
		}
		return cand, strings.TrimSpace(t[i+1:])
	}
	return "", ""
}

// ccPointsCritique : points d'une critique. Chaque point étiqueté
// BLOQUANT ou NON_BLOQUANT en tête de ligne ; un point peut tenir
// sur plusieurs lignes (le corps absorbe les lignes non étiquetées
// qui suivent). Retourne (bloquants, nonBloquants).
func ccPointsCritique(texte string) (bloquants, nonBloquants []string) {
	var cour string
	var estBloquant bool
	flush := func() {
		cour = strings.TrimSpace(cour)
		if cour != "" {
			if estBloquant {
				bloquants = append(bloquants, cour)
			} else {
				nonBloquants = append(nonBloquants, cour)
			}
		}
		cour, estBloquant = "", false
	}
	for _, ligne := range strings.Split(texte, "\n") {
		if e, corps := ccEtiquetteLigne(ligne); e != "" {
			flush()
			cour, estBloquant = corps, e == "BLOQUANT"
			continue
		}
		if cour != "" {
			cour += " " + strings.TrimSpace(ligne)
		}
	}
	flush()
	return bloquants, nonBloquants
}

// ccArbitrage : verdicts TRAITÉ/REJETÉ. Retourne le nombre de points
// TRAITÉS ; un point bloquant est réputé résolu si le nombre de
// TRAITÉ atteint le nombre de bloquants soumis (proxy de forme,
// spec §1).
func ccArbitrage(texte string, nbBloquants int) int {
	traites := 0
	for _, ligne := range strings.Split(texte, "\n") {
		if e, _ := ccEtiquetteLigne(ligne); e == "TRAITÉ" {
			traites++
		}
	}
	return traites
}

// ccSyntheseRestants : bloquants listés dans la synthèse (étiquette
// BLOQUANT en tête de ligne). Vide = solution VALIDEE (spec).
func ccSyntheseRestants(texte string) []string {
	bloquants, _ := ccPointsCritique(texte)
	return bloquants
}

// ccRoles : alternance par cycle (spec : rôles alternés). Cycle
// impair : contrôleur propose, rédacteur critique ; pair inverse.
// Retourne (idProposante, idCritique, etapeProposante, etapeCritique).
func ccRoles(p *projetDemo, cycle int) (string, string, string, string) {
	if cycle%2 == 1 {
		return p.ControleurID, p.RedacteurID, "cadrage", "redaction"
	}
	return p.RedacteurID, p.ControleurID, "redaction", "cadrage"
}

// ---- Chambre ---------------------------------------------------------

// ccDocuments : extraction des documents annexés OPTIONNELS. Aucun
// document → pas d'échec (différence clé avec COORD-D). Document
// fourni mais illisible → faux (mission close, ÉCHEC).
func (m *moteurDemo) ccDocuments(w http.ResponseWriter, p *projetDemo,
	c *ccEtatResolution, ajouter func(auteur, destinataire, texte, statut string)) bool {
	var texte string
	var ok bool
	switch {
	case p.PdfFichier != "":
		texte, ok = dcExtrairePDFLocal(filepath.Join(m.gw.dossierPersist,
			dossierSourcesPDF, p.PdfFichier))
	case p.PdfURL != "":
		texte, ok = dcExtraireSource(p.PdfURL)
	default:
		ajouter(chatRoleSysteme, "", "Chambre COORD-C ouverte — objectif : « "+
			strings.TrimSpace(p.Intention)+" ». Aucun document annexé : la "+
			"résolution part de l'objectif seul.", "RECU")
		return true
	}
	if !ok {
		ajouter(chatRoleSysteme, "", "ÉCHEC — DOCUMENT INEXPLOITABLE : le document "+
			"annexé n'a pas pu être lu (accès, format ou taille). Aucune "+
			"résolution n'est jouée.", "RECU")
		p.Chat.Debat = debatTermine
		p.Etat = dcEtatEchec
		m.chatSauverEtat(p)
		m.journaliser(p, map[string]any{"type": "RESOLUTION_ECHEC",
			"motif": "DOCUMENT_INEXPLOITABLE"})
		repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "messages": p.chatFil})
		return false
	}
	c.brut = texte
	c.source = texte
	runes := []rune(texte)
	if len(runes) > dcSeuilResume {
		c.resume = true
		corpus, _, _ := dcPrioriserPages(texte, dcMotcleTheme(p.Intention))
		demande := "Résume les documents suivants en te centrant sur l'objectif : « " +
			p.Intention + " ». Réponds par un résumé dense suivi des extraits les " +
			"plus pertinents, sans préambule.\n\n<source>\n" + corpus + "\n</source>"
		if c.ccConsommer() && m.gw != nil {
			res, err := m.gw.appelEtape(p, "redaction",
				"Tu es un analyste documentaire neutre. "+dcConsigneAntiInjection, demande)
			if err == nil && res.Texte != "" {
				c.source = res.Texte
				c.ccJournaliser(demande, res.Texte, "RESUME_SOURCE", "")
			} else {
				c.source = string(runes[:dcSeuilResume]) +
					"\n[SOURCE TRONQUÉE : seuls les premiers caractères sont transmis.]"
				c.ccJournaliser(demande, "", "RESUME_SOURCE", "REPLI_TRONCATURE")
			}
		} else {
			c.source = string(runes[:dcSeuilResume]) +
				"\n[SOURCE TRONQUÉE : seuls les premiers caractères sont transmis.]"
		}
	}
	ajouter(chatRoleSysteme, "", "Documents annexés lus par COORD ("+
		strconv.Itoa(len(runes))+" caractères"+dcMarqueResume(c.resume)+
		"). Objectif : « "+strings.TrimSpace(p.Intention)+" ».", "RECU")
	return true
}

// ccCloture : statut final de la chambre, persisté dans p.Critique
// (reprise front : statut, cycle, bloquants, fiche).
func (m *moteurDemo) ccCloture(p *projetDemo, cycle int, statut, motif string, fiche string) {
	if p.Critique == nil {
		p.Critique = map[string]any{}
	}
	var bloquants []string
	if res, ok := p.Critique["resolution"].(map[string]any); ok {
		bloquants = ccListe(res["bloquants"])
	}
	p.Critique["resolution"] = map[string]any{
		"statut": statut, "cycle": cycle, "bloquants": bloquants,
		"fiche": fiche,
	}
	p.Chat.Debat = debatTermine
	m.chatSauverEtat(p)
	m.journaliser(p, map[string]any{"type": "RESOLUTION_STATUT",
		"statut": statut, "motif": motif})
}

// chatResolution : POST /chat/debat pour une mission resolution —
// joue la chambre COORD-C complète (spec v0.3) et répond comme
// chatDebat. Le pilote est spectateur jusqu'à l'escalade.
func (m *moteurDemo) chatResolution(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT",
			"aucun flux chat ouvert pour ce projet")
		return
	}
	if p.Chat.Etat != chatDef {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"résolution possible uniquement en EN_DEFINITION, pas en "+p.Chat.Etat)
		return
	}
	if p.Chat.Debat == debatTermine {
		// Reprise après escalade : seul le statut ATTENTE_PILOTE
		// rouvre la chambre, et uniquement si le pilote a tranché
		// dans le chat depuis le message d'escalade.
		attente := false
		if res, ok := p.Critique["resolution"].(map[string]any); ok {
			if st, _ := res["statut"].(string); st == ccStatutAttentePilote {
				attente = true
			}
		}
		if !attente {
			repondreErreur(w, http.StatusConflict, "OPERATION_DEJA_FAITE",
				"résolution déjà jouée pour ce projet")
			return
		}
	}
	if p.ControleurID == "" || p.RedacteurID == "" {
		repondreErreur(w, http.StatusConflict, "BINOME_ABSENT",
			"la chambre COORD-C exige un binôme de deux IA désignées à la création")
		return
	}
	objectif := strings.TrimSpace(p.Intention)
	if objectif == "" {
		repondreErreur(w, http.StatusBadRequest, "OBJECTIF_ABSENT",
			"la chambre COORD-C exige un objectif (intention du projet)")
		return
	}

	ajouter := func(auteur, destinataire, texte, statut string) {
		m.appendChat(p, auteur, destinataire, texte, statut)
		m.publierAvancement(p)
		m.sauverProjetPersist(p)
	}
	defer m.purgerAvancement(p)

	c := &ccEtatResolution{m: m, p: p, deadline: time.Now().Add(ccTimeoutGlobal)}
	if p.Chat.Debat == debatTermine {
		// Reprise après escalade (attente garanti par le garde ci-dessus).
		res, _ := p.Critique["resolution"].(map[string]any)
		escID := ccNombre(res["escalade_id"])
		decisions := ccDecisionsPilote(p.chatFil, escID)
		if len(decisions) == 0 {
			repondreErreur(w, http.StatusConflict, "ARBITRAGE_PILOTE_ABSENT",
				"la reprise exige d'abord la décision du pilote dans le chat "+
					"(message posté depuis l'escalade ATTENTE_PILOTE)")
			return
		}
		c.reprise = true
		c.cycle = ccNombre(res["cycle"])
		c.budget = ccNombre(res["budget"])
		c.bloquants = ccListe(res["bloquants"])
		c.decisions = strings.Join(decisions, "\n")
	}

	if m.gw == nil || !m.gw.moteursActifs() {
		ajouter(chatRoleSysteme, "", "Aucun moteur actif : la chambre COORD-C "+
			"exige deux IA réelles. Mission en échec.", "RECU")
		m.ccCloture(p, c.cycle, ccStatutIncomplet, "AUCUN_MOTEUR", "")
		repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "messages": p.chatFil})
		return
	}

	if !m.ccDocuments(w, p, c, ajouter) {
		return
	}
	p.Chat.Debat = debatEnCours
	m.chatSauverEtat(p)
	m.journaliser(p, map[string]any{"type": "RESOLUTION_DEBUT", "acteur": "pilote",
		"objectif": objectif})

	incomplet := func(motif, bandeau string) {
		ajouter(chatRoleSysteme, "", bandeau, "RECU")
		m.ccCloture(p, c.cycle, ccStatutIncomplet, motif, "")
		repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "messages": p.chatFil})
	}

	// ---- Cycles P/C/A/S ------------------------------------------------
	debut := 1
	if c.reprise {
		debut = c.cycle + 1
		ajouter(chatRoleSysteme, "", "REPRISE — le pilote a arbitré :\n"+
			c.decisions+"\nLa résolution reprend au cycle "+strconv.Itoa(debut)+
			".", "RECU")
	}
	for c.cycle = debut; c.cycle <= ccMaxCycles; c.cycle++ {
		restant := time.Until(c.deadline)
		if restant <= 0 {
			incomplet("TIMEOUT_GLOBAL", "INCOMPLET — temps global (12 min) "+
				"épuisé. La résolution est arrêtée : aucun résultat inventé.")
			return
		}
		idProp, idCrit, etapeProp, etapeCrit := ccRoles(p, c.cycle)

		// P : proposition structurée de la propositrice.
		demandeP := "Objectif : " + objectif + ".\n" + c.ccSourceEncapsulee() + "\n" +
			dcConsigneAntiInjection
		if c.reprise {
			demandeP += "\nDÉCISION DU PILOTE (à respecter) :\n" + c.decisions + "\n"
		}
		demandeP += "\nPropose UNE solution technique pour " +
			"atteindre cet objectif. Réponds en 3 sections obligatoires, " +
			"étiquetées en tête : APPROCHE: (principe retenu), ETAPES: " +
			"(étapes numérotées), INCERTITUDES: (points que tu ne sais pas " +
			"trancher). Pas de questions au pilote."
		if !c.ccConsommer() {
			incomplet("BUDGET_EPUISE", "INCOMPLET — budget d'appels épuisé.")
			return
		}
		ajouter(chatRoleSysteme, "", "— CYCLE "+strconv.Itoa(c.cycle)+" — "+
			"Proposition ("+idProp+") —", "RECU")
		rP := m.ccAppel(p, idProp, etapeProp, systemeDirecteur, demandeP, restant)
		if rP.err != nil || rP.res.Texte == "" {
			c.ccRembourser()
			c.ccJournaliser(demandeP, "", idProp, "ERREUR_TECHNIQUE")
			incomplet("ERREUR_TECHNIQUE_P", "INCOMPLET — la propositrice n'a pas "+
				"répondu (erreur technique).")
			return
		}
		c.ccJournaliser(demandeP, rP.res.Texte, idProp, "")
		ajouter(idProp, "", rP.res.Texte, "RECU")

		// C : critique étiquetée.
		demandeC := "Objectif : " + objectif + ".\nVoici la proposition à critiquer :\n" +
			"<proposition>\n" + rP.res.Texte + "\n</proposition>\n" +
			c.ccSourceEncapsulee() + "\n" + dcConsigneAntiInjection +
			"\nCritique cette proposition de façon constructive. Chaque point " +
			"de critique DOIT être étiqueté en tête de ligne : BLOQUANT: si le " +
			"point empêche d'atteindre l'objectif, NON_BLOQUANT: sinon. " +
			"Au moins un point. Pas de questions au pilote."
		if !c.ccConsommer() {
			incomplet("BUDGET_EPUISE", "INCOMPLET — budget d'appels épuisé.")
			return
		}
		rC := m.ccAppel(p, idCrit, etapeCrit, systemeDirecteur, demandeC,
			time.Until(c.deadline))
		if rC.err != nil || rC.res.Texte == "" {
			c.ccRembourser()
			c.ccJournaliser(demandeC, "", idCrit, "ERREUR_TECHNIQUE")
			incomplet("ERREUR_TECHNIQUE_C", "INCOMPLET — la critiqueuse n'a pas "+
				"répondu (erreur technique).")
			return
		}
		c.ccJournaliser(demandeC, rC.res.Texte, idCrit, "")
		ajouter(idCrit, "", rC.res.Texte, "RECU")
		bloquants, _ := ccPointsCritique(rC.res.Texte)
		if len(bloquants) == 0 && !strings.Contains(strings.ToUpper(rC.res.Texte),
			"NON_BLOQUANT") {
			incomplet("CRITIQUE_SANS_ETIQUETTE", "INCOMPLET — la critique n'a "+
				"étiqueté aucun point (BLOQUANT/NON_BLOQUANT). La résolution ne "+
				"peut pas continuer sans étiquettes vérifiables.")
			return
		}
		c.bloquants = bloquants

		if len(bloquants) == 0 {
			// Aucun bloquant : la propositrice consolide, puis synthèse.
			ajouter(chatRoleSysteme, "", "Aucun point BLOQUANT au cycle "+
				strconv.Itoa(c.cycle)+" : la solution est retenue. Passage à la "+
				"synthèse.", "RECU")
			c.cycle = ccMaxCycles + 1 // sortie de boucle après synthèse
		} else {
			// A : arbitrage point par point par la propositrice.
			demandeA := "Objectif : " + objectif + ".\nTa proposition a reçu ces " +
				"points BLOQUANTS :\n" + c.listeBloquants() +
				"\nRéponds IMPÉRATIVEMENT pour CHAQUE point, étiqueté en tête : " +
				"TRAITÉ: <numéro> et la correction adoptée, ou REJETÉ: <numéro> " +
				"et le motif. Pas de questions au pilote."
			if !c.ccConsommer() {
				incomplet("BUDGET_EPUISE", "INCOMPLET — budget d'appels épuisé.")
				return
			}
			rA := m.ccAppel(p, idProp, etapeProp, systemeDirecteur, demandeA,
				time.Until(c.deadline))
			if rA.err != nil || rA.res.Texte == "" {
				c.ccRembourser()
				c.ccJournaliser(demandeA, "", idProp, "ERREUR_TECHNIQUE")
				incomplet("ERREUR_TECHNIQUE_A", "INCOMPLET — l'arbitrage n'a pas "+
					"répondu (erreur technique).")
				return
			}
			c.ccJournaliser(demandeA, rA.res.Texte, idProp, "")
			ajouter(idProp, "", rA.res.Texte, "RECU")
			traites := ccArbitrage(rA.res.Texte, len(bloquants))
			if traites >= len(bloquants) {
				c.bloquants = nil
			}
		}

		// S : synthèse par la critiqueuse.
		demandeS := "Objectif : " + objectif + ".\nBilan du cycle " +
			strconv.Itoa(c.cycle) + " : proposition, critique, arbitrage ci-dessus." +
			"\nRédige une synthèse : SOLUTION RETENUE: (2-3 phrases), puis " +
			"liste les points encore ouverts, chacun étiqueté BLOQUANT: en tête " +
			"de ligne. S'il n'y en a plus, écris uniquement : PLUS AUCUN " +
			"BLOQUANT."
		if !c.ccConsommer() {
			incomplet("BUDGET_EPUISE", "INCOMPLET — budget d'appels épuisé.")
			return
		}
		rS := m.ccAppel(p, idCrit, etapeCrit, systemeDirecteur, demandeS,
			time.Until(c.deadline))
		if rS.err != nil || rS.res.Texte == "" {
			c.ccRembourser()
			c.ccJournaliser(demandeS, "", idCrit, "ERREUR_TECHNIQUE")
			incomplet("ERREUR_TECHNIQUE_S", "INCOMPLET — la synthèse n'a pas "+
				"répondu (erreur technique).")
			return
		}
		c.ccJournaliser(demandeS, rS.res.Texte, idCrit, "")
		ajouter(idCrit, "", rS.res.Texte, "RECU")
		restants := ccSyntheseRestants(rS.res.Texte)
		if len(restants) == 0 {
			// VALIDEE : fiche solution collaborative.
			m.ccFiche(w, p, c, ajouter, objectif, idProp, idCrit, etapeProp, etapeCrit)
			return
		}
		c.bloquants = restants

		// Escalade pilote (cycle 4, spec).
		if !c.reprise && c.cycle >= ccCycleEscalade && len(c.bloquants) > 0 {
			ajouter(chatRoleSysteme, "", "ATTENTE_PILOTE — "+strconv.Itoa(len(
				c.bloquants))+" point(s) BLOQUANT encore ouvert(s) au cycle "+
				strconv.Itoa(c.cycle)+" :\n"+c.listeBloquants()+
				"\nLe pilote doit trancher dans le chat, puis relancer la "+
				"résolution.", "RECU")
			escID := 0
			if n := len(p.chatFil); n > 0 {
				escID = p.chatFil[n-1].ID
			}
			if p.Critique == nil {
				p.Critique = map[string]any{}
			}
			p.Critique["resolution"] = map[string]any{
				"statut": ccStatutAttentePilote, "cycle": c.cycle,
				"budget": c.budget, "bloquants": c.bloquants,
				"escalade_id": escID, "fiche": "",
			}
			p.Chat.Debat = debatTermine
			m.chatSauverEtat(p)
			m.journaliser(p, map[string]any{"type": "RESOLUTION_STATUT",
				"statut": ccStatutAttentePilote, "motif": "BLOQUANTS_OUVERTS",
				"cycle": c.cycle, "budget": c.budget, "escalade_id": escID})
			repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat,
				"messages": p.chatFil})
			return
		}
	}
	incomplet("CYCLES_EPUISES", "INCOMPLET — "+strconv.Itoa(ccMaxCycles)+
		" cycles atteints sans convergence totale.")
}

// listeBloquants : points bloquants numérotés pour les prompts.
func (c *ccEtatResolution) listeBloquants() string {
	var b strings.Builder
	for i, pt := range c.bloquants {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". ")
		b.WriteString(pt)
		b.WriteString("\n")
	}
	return b.String()
}

// ccFiche : livrable final (spec). La critiqueuse rédige la fiche en
// 7 sections ; la propositrice relit l'exactitude factuelle ; la
// critiqueuse intègre les corrections. Publication + persistance.
func (m *moteurDemo) ccFiche(w http.ResponseWriter, p *projetDemo,
	c *ccEtatResolution, ajouter func(auteur, destinataire, texte, statut string),
	objectif, idProp, idCrit, etapeProp, etapeCrit string) {
	demandeF := "Objectif : " + objectif + ".\nConcertation ci-dessus (proposition, " +
		"critique, arbitrage, synthèse VALIDEE).\nRédige la FICHE SOLUTION en " +
		"7 sections étiquetées en tête : 1. CONTEXTE: 2. OBJECTIF: 3. " +
		"SOLUTION_RETENUE: 4. ETAPES: 5. RISQUES: 6. INCERTITUDES: 7. " +
		"PROCHAINES_ACTIONS:. Texte continu, pas de questions au pilote."
	if !c.ccConsommer() {
		ajouter(chatRoleSysteme, "", "INCOMPLET — budget épuisé avant la fiche "+
			"solution.", "RECU")
		m.ccCloture(p, c.cycle, ccStatutIncomplet, "BUDGET_EPUISE", "")
		repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat,
			"messages": p.chatFil})
		return
	}
	rF := m.ccAppel(p, idCrit, etapeCrit, systemeDirecteur, demandeF,
		time.Until(c.deadline))
	if rF.err != nil || rF.res.Texte == "" {
		c.ccRembourser()
		ajouter(chatRoleSysteme, "", "INCOMPLET — la fiche solution n'a pas pu "+
			"être rédigée (erreur technique).", "RECU")
		m.ccCloture(p, c.cycle, ccStatutIncomplet, "ERREUR_TECHNIQUE_FICHE", "")
		repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat,
			"messages": p.chatFil})
		return
	}
	c.ccJournaliser(demandeF, rF.res.Texte, idCrit, "")
	fiche := rF.res.Texte

	// Relecture factuelle par la propositrice (une seule passe).
	demandeR := "Voici la fiche solution de la résolution :\n<fiche>\n" + fiche +
		"\n</fiche>\nRelis UNIQUEMENT l'exactitude factuelle par rapport à la " +
		"concertation. Réponds soit RELECTURE_OK, soit CORRECTIONS: suivi des " +
		"erreurs factuelles à corriger."
	if c.ccConsommer() {
		rR := m.ccAppel(p, idProp, etapeProp, systemeDirecteur, demandeR,
			time.Until(c.deadline))
		if rR.err != nil || rR.res.Texte == "" {
			c.ccRembourser()
			c.ccJournaliser(demandeR, "", idProp, "ERREUR_TECHNIQUE_RELECTURE")
		} else {
			c.ccJournaliser(demandeR, rR.res.Texte, idProp, "")
			ajouter(idProp, "", "Relecture factuelle de la fiche : "+
				rR.res.Texte, "RECU")
			if strings.Contains(strings.ToUpper(rR.res.Texte), "CORRECTIONS") &&
				c.ccConsommer() {
				demandeI := "Intègre ces corrections factuelles dans la fiche " +
					"solution et renvoie la fiche complète :\n" + rR.res.Texte +
					"\n<fiche>\n" + fiche + "\n</fiche>"
				rI := m.ccAppel(p, idCrit, etapeCrit, systemeDirecteur, demandeI,
					time.Until(c.deadline))
				if rI.err == nil && rI.res.Texte != "" {
					c.ccJournaliser(demandeI, rI.res.Texte, idCrit, "")
					fiche = rI.res.Texte
				} else {
					c.ccRembourser()
				}
			}
		}
	}

	ajouter(chatRoleSysteme, "", "FICHE SOLUTION VALIDEE :\n"+fiche, "RECU")
	if p.Critique == nil {
		p.Critique = map[string]any{}
	}
	p.Critique["resolution"] = map[string]any{
		"statut": ccStatutValidee, "cycle": c.cycle,
		"bloquants": []string{}, "fiche": fiche,
	}
	p.Chat.Debat = debatTermine
	m.chatSauverEtat(p)
	m.journaliser(p, map[string]any{"type": "RESOLUTION_VALIDEE",
		"cycles": c.cycle, "budget": c.budget})
	repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat,
		"messages": p.chatFil})
}
