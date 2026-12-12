// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Parcours « débat » (directive pilote du 01/12/2026) : pour une
// mission de type chat, le cadrage par questions est remplacé par un
// DÉBAT AUTOMATIQUE entre le directeur et le rédacteur. Le pilote
// donne le sujet à la création ; puis, sans autre clic :
//  1. le directeur donne son avis sur le sujet en moins de 200
//     CARACTÈRES ;
//  2. le rédacteur répond avec son avis en moins de 200 MOTS ;
//  3. le directeur AFFINE la discussion (moins de 200 mots par tour)
//     et décide SEUL, en terminant sa réponse par le marqueur
//     RAPPORT_PRET, quand le débat est suffisamment approfondi
//     (au plus debatToursMax tours, puis le rapport est forcé) ;
//  4. le directeur rédige le RAPPORT DE DISCUSSION en moins de 1500
//     mots, exposé comme livrable du chat ; la mission passe en
//     EN_EXECUTION (interventions du pilote et clôture inchangées).
//
// Fail-open comme le reste du chat (chatValider) : une étape en échec
// laisse un message SYSTÈME et le débat continue sur un texte de
// repli ; le débat aboutit toujours.
package main

import (
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	debatEnCours          = "EN_COURS"
	debatTermine          = "TERMINE"
	debatInterrompu       = "INTERROMPU" // M-COORD-DEBAT-REPRISE-01 : orphelin reprisable.
	debatModeReprise      = "reprise"
	debatModeProlongation = "prolongation"
	debatToursMax         = 3
	marqueurRapportPret   = "RAPPORT_PRET"
)

// limiteCaracteres tronque un texte à max caractères (limite
// technique de l'avis initial du directeur, annoncé en dur).
func limiteCaracteres(s string, max int, libelle string) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	tronc := string(runes[:max])
	if libelle != "" {
		return tronc + " (" + libelle + " tronqué à " + strconv.Itoa(max) + " caractères)"
	}
	return tronc
}

// contientMarqueur : le directeur termine sa réponse par la ligne
// RAPPORT_PRET (tolérant à la casse et aux espaces).
func contientMarqueur(s string) bool {
	return strings.Contains(strings.ToUpper(strings.TrimSpace(s)), marqueurRapportPret)
}

// retirerMarqueur : le marqueur est une consigne, pas un propos : il
// n'apparaît pas dans le message affiché.
func retirerMarqueur(s string) string {
	s = strings.TrimSpace(s)
	haut := strings.ToUpper(s)
	if strings.HasSuffix(haut, marqueurRapportPret) {
		s = strings.TrimSpace(s[:len(s)-len(marqueurRapportPret)])
	}
	return s
}

// chatDebat : POST /chat/debat — joue le débat complet du projet.
// M-COORD-DEBAT-FLUIDE-01 (pilote 06/12) : joué HORS du verrou moteur
// (minutes d'appels IA) — un drapeau occupé (avMu) interdit le double
// lancement ; le fil est renvoyé complet en réponse.
func (m *moteurDemo) chatDebat(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	// M-COORD-DEBAT-01 : mission document -> débat convergent (spec v0.3).
	// Le parcours historique (type chat) est inchangé.
	if p.Type == "resolution" {
		m.chatResolution(w, r, p)
		return
	}
	if p.Type == "document" {
		m.chatDebatConvergent(w, r, p)
		return
	}
	// M-COORD-ATELIER-01 : mission atelier -> atelier d'idées.
	if p.Type == "atelier" {
		m.chatDebatAtelier(w, r, p)
		return
	}
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT", "aucun flux chat ouvert pour ce projet")
		return
	}
	/* M-COORD-DEBAT-REPRISE-01 (pilote 07/12/2026) : trois modes —
	 * vide (lancement normal), reprise (débat INTERROMPU par un
	 * redémarrage : le fil déjà reçu fait foi, les phases déjà jouées
	 * ne sont pas rejouées) et prolongation (débat TERMINE : un tour
	 * d'échange supplémentaire puis rapport régénéré). */
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	switch mode {
	case "", debatModeReprise, debatModeProlongation:
	default:
		repondreErreur(w, http.StatusBadRequest, "MODE_INCONNU",
			"mode attendu : vide, reprise ou prolongation")
		return
	}
	switch mode {
	case debatModeReprise:
		if p.Chat.Debat != debatInterrompu {
			repondreErreur(w, http.StatusConflict, "REPRISE_IMPOSSIBLE",
				"reprise possible uniquement sur un débat interrompu, pas en "+p.Chat.Debat)
			return
		}
	case debatModeProlongation:
		if p.Chat.Debat != debatTermine {
			repondreErreur(w, http.StatusConflict, "PROLONGATION_IMPOSSIBLE",
				"prolongation possible uniquement sur un débat terminé, pas en "+p.Chat.Debat)
			return
		}
	default:
		if p.Chat.Etat != chatDef {
			repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
				"débat possible uniquement en EN_DEFINITION, pas en "+p.Chat.Etat)
			return
		}
		if p.Chat.Debat == debatTermine {
			repondreErreur(w, http.StatusConflict, "OPERATION_DEJA_FAITE",
				"débat déjà joué pour ce projet")
			return
		}
		if p.Chat.Debat == debatInterrompu {
			repondreErreur(w, http.StatusConflict, "DEBAT_INTERROMPU",
				"débat interrompu par un redémarrage : reprenez-le (mode reprise)")
			return
		}
	}
	reprise := mode == debatModeReprise
	prolongation := mode == debatModeProlongation
	sujet := strings.TrimSpace(p.Intention)
	if sujet == "" {
		sujet = p.ID
	}
	// Directive pilote 01/12/2026 (tour 4) : chaque retour de
	// connecteur est publié EN DIRECT pendant le débat (instantané
	// du fil sous verrou dédié, lu sans le verrou moteur par
	// GET /chat/debat/avancement).
	ajouter := func(auteur, destinataire, texte, statut string) {
		m.appendChat(p, auteur, destinataire, texte, statut)
		m.publierAvancement(p)
	}
	defer m.purgerAvancement(p)
	m.majEtat(func() { p.Chat.Debat = debatEnCours })
	m.chatSauverEtat(p)
	if prolongation {
		ajouter(chatRoleSysteme, "",
			"Débat prolongé d'un tour par le pilote. Sujet : "+sujet, "RECU")
	} else if reprise {
		ajouter(chatRoleSysteme, "",
			"Débat repris par le pilote après interruption. Sujet : "+sujet, "RECU")
	} else {
		ajouter(chatRoleSysteme, "",
			"Débat lancé par le pilote. Sujet : "+sujet, "RECU")
	}
	m.journaliser(p, map[string]any{"type": "CHAT_DEBUT_DEBAT", "acteur": "pilote", "sujet": sujet, "mode": mode})
	moteurs := m.gw != nil && m.gw.moteursActifs()

	// Directive pilote 01/12/2026 (tour 5) : mission DOCUMENT — l'URL
	// d'un PDF en ligne est le SUPPORT de la discussion ; les deux
	// parties en tiennent compte (avis ≤200 MOTS chacun, puis le
	// rapport). Le cycle chat (affinage) est inchangé.
	support := strings.TrimSpace(p.PdfURL)
	supportDemande := ""
	// M-COORD-DOC-01 (pilote 06/12) : le PDF DEPOSE depuis la machine
	// du pilote (POST /source) est la voie normale ; l URL reste le
	// second recours. Avant, le PDF local etait IGNORE par le debat
	// divergent (seule l URL etait lue).
	texteSupport := ""
	if p.PdfFichier != "" {
		if texte, ok := dcExtrairePDFLocal(filepath.Join(m.gw.dossierPersist,
			dossierSourcesPDF, p.PdfFichier)); ok {
			texteSupport = texte
			ajouter(chatRoleSysteme, "",
				"Support de discussion : PDF deposé ("+p.PdfFichier+") lu par COORD, texte extrait et transmis aux IA.", "RECU")
		} else {
			ajouter(chatRoleSysteme, "",
				"Support déposé illisible (format ou taille) : les IA ne voient que le sujet.", "RECU")
		}
	}
	// M-COORD-ANALYSE-01 (pilote 06/12) : le support PDF optionnel sert
	// AUSSI au debat divergent du binome (type chat), pas uniquement
	// aux missions document.
	if texteSupport == "" && support != "" {
		ajouter(chatRoleSysteme, "", "Support de discussion (PDF) : "+support, "RECU")
		supportDemande = "\nSupport de discussion (PDF à prendre en compte) : " + support
		// Directive pilote 01/12/2026 (tour 10) : lecture RÉELLE du
		// PDF — COORD le télécharge, en extrait le texte (pdftotext)
		// et transmet ce contenu aux IA ; en cas d échec le débat
		// continue sur l URL seule (fail-closed, annoncé dans le fil).
		if texte, ok := extraireTextePDF(support); ok {
			ajouter(chatRoleSysteme, "",
				"Contenu du PDF lu par COORD : texte extrait et transmis aux IA.", "RECU")
			texteSupport = texte
		} else {
			ajouter(chatRoleSysteme, "",
				"Contenu du PDF non lisible (accès ou format) : les IA ne voient que l adresse.", "RECU")
		}
	}
	// M-COORD-DOC-01 (pilote 06/12) : DIFFUSION — le texte extrait du
	// document est transmis à CHAQUE appel d IA du debat (avis,
	// tours d affinage, rapport), pas seulement aux deux premiers.
	if texteSupport != "" {
		supportDemande += "\nContenu du support (texte extrait) :\n" + tronquerTextePDF(texteSupport)
	}

	// 1. Avis initial du directeur (moins de 200 caractères ; mission
	// document : moins de 200 MOTS, sur le sujet ET le document).
	// M-COORD-DEBAT-REPRISE-01 : en reprise/prolongation les avis
	// initiaux sont déjà dans le fil — on ne les rejoue pas.
	if !reprise && !prolongation {
		opinion := ""
		if moteurs {
			demande := "Sujet du débat : " + sujet + supportDemande
			if p.Type == "document" {
				demande += "\nDonne ton avis initial sur ce sujet et le document en MOINS DE 200 MOTS, en français, sans préambule. " +
					"Ne pose AUCUNE question au pilote : il ne participe pas au débat (personne ne répondra). " +
					"Tranche toi-même sur les questions que le document soulève. " +
					"Commence par identifier la THÈSE CENTRALE du document (ce qu il soutient, " +
					"et par rapport à quoi il se positionne), puis discute-la, sans te limiter " +
					"à la chasse aux erreurs factuelles. Appuie chaque point sur un passage " +
					"PRÉCIS du document cité entre guillemets (courte citation), et signale " +
					"explicitement ce que le document NE dit PAS."
			} else {
				demande += "\nDonne ton avis initial sur ce sujet en MOINS DE 200 CARACTÈRES (deux ou trois phrases), en français, sans préambule, sans aucune question au pilote (il ne participe pas au débat)."
			}
			res, err := m.appelRole(p, p.ControleurID, "cadrage", systemeDirecteur, demande)
			if err == nil && res.Texte != "" {
				opinion = res.Texte
			} else if err != nil {
				ajouter(chatRoleSysteme, "", "erreur du directeur (avis initial) : "+err.Motif, "ERREUR")
			}
		}
		if opinion == "" {
			opinion = "Sujet intéressant : je propose d'examiner les enjeux principaux, puis de trancher."
		}
		if p.Type == "document" {
			opinion = limiteMots(opinion, 200, "avis")
		} else {
			opinion = limiteCaracteres(opinion, 200, "avis")
		}
		ajouter(chatRoleDirecteur, chatRoleRedacteur, opinion, "RECU")

		// 2. Réponse du rédacteur (moins de 200 mots).
		avis := ""
		if moteurs {
			demande := "Sujet du débat : " + sujet + supportDemande +
				"\nLe directeur ouvre le débat avec son avis :\n" + opinion +
				"\nDonne ton avis en retour, en MOINS DE 200 MOTS, en français, sans préambule, " +
				"en t'adressant directement au directeur (pas de question au pilote : il ne participe pas)."
			res, err := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demande)
			if err == nil && res.Texte != "" {
				avis = res.Texte
			} else if err != nil {
				ajouter(chatRoleSysteme, "", "erreur du rédacteur (avis) : "+err.Motif, "ERREUR")
			}
		}
		if avis == "" {
			avis = "Je rejoins le directeur sur l'essentiel et propose de débattre des points que le rapport devra trancher."
		}
		avis = limiteMots(avis, 200, "avis")
		ajouter(chatRoleRedacteur, chatRoleDirecteur, avis, "RECU")
	}

	// 3. Boucle d'affinage : le directeur décide seul (RAPPORT_PRET).
	rapportPret := false
	toursMax := debatToursMax
	if p.Type == "document" {
		toursMax = 0 // document : deux avis puis le rapport (pilote tour 5)
	}
	if prolongation {
		toursMax = 1 // M-COORD-DEBAT-REPRISE-01 : prolongation = un tour.
	}
	for tour := 1; tour <= toursMax && !rapportPret; tour++ {
		affine := ""
		if moteurs {
			demande := "Sujet du débat : " + sujet + supportDemande + "\n" + chatFilRecent(p, 8) +
				"\nAffine la discussion : réponds au rédacteur en MOINS DE 200 MOTS, en français, sans préambule. " +
				"Le pilote ne participe pas au débat : ne lui pose AUCUNE question (personne ne répondra). " +
				"Conteste, nuance ou valide directement les points du rédacteur, puis tranche toi-même. " +
				"Si tu estimes le débat suffisamment approfondi pour que le rapport de discussion soit rédigé, " +
				"termine ta réponse par une dernière ligne contenant uniquement : " + marqueurRapportPret
			res, err := m.appelRole(p, p.ControleurID, "cadrage", systemeDirecteur, demande)
			if err == nil && res.Texte != "" {
				affine = res.Texte
			} else if err != nil {
				ajouter(chatRoleSysteme, "", "erreur du directeur (affinage) : "+err.Motif, "ERREUR")
			}
		}
		if affine == "" {
			// Fail-open : sans moteur, le débat se termine au premier tour.
			affine = "Le débat a fixé les positions ; je propose de conclure et de rédiger le rapport."
			rapportPret = true
		}
		if contientMarqueur(affine) {
			affine = retirerMarqueur(affine)
			rapportPret = true
		}
		affine = limiteMots(affine, 200, "affinage")
		ajouter(chatRoleDirecteur, chatRoleRedacteur, affine, "RECU")
		if rapportPret {
			break
		}
		reponse := ""
		if moteurs {
			demande := "Sujet du débat : " + sujet + supportDemande + "\n" + chatFilRecent(p, 8) +
				"\nRéponds au directeur en MOINS DE 200 MOTS, en français, sans préambule. " +
				"S’il te pose une ou des questions, tu es TENU d’y répondre ; ne renvoie jamais " +
				"une question au pilote (il ne participe pas au débat)."
			res, err := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demande)
			if err == nil && res.Texte != "" {
				reponse = res.Texte
			} else if err != nil {
				ajouter(chatRoleSysteme, "", "erreur du rédacteur (réponse) : "+err.Motif, "ERREUR")
			}
		}
		if reponse == "" {
			reponse = "Je réponds point par point et me tiens prêt pour le rapport."
		}
		reponse = limiteMots(reponse, 200, "réponse")
		ajouter(chatRoleRedacteur, chatRoleDirecteur, reponse, "RECU")
	}

	// 4. Rapport de mission (moins de 1500 mots). M-COORD-ANALYSE-02
	// (pilote 06/12) : l'IA de SYNTHÈSE désignée à la création rédige
	// le rapport ; vide = directeur (comportement historique).
	rapportAuteur := p.ControleurID
	if p.SyntheseID != "" {
		rapportAuteur = p.SyntheseID
		ajouter(chatRoleSysteme, "",
			"Rapport confié à l'IA de synthèse : "+rapportAuteur, "RECU")
	}
	rapport := ""
	if moteurs {
		demande := "Sujet du débat : " + sujet + supportDemande + "\n" + chatFilRecent(p, 12) +
			"\nLe débat est terminé. Rédige maintenant le RAPPORT DE DISCUSSION en français : synthèse structurée du débat " +
			"(positions du directeur et du rédacteur, points d'accord et de désaccord), conclusions et recommandations. " +
			"MOINS DE 1500 MOTS, sans préambule. Aère le texte : paragraphes courts séparés par des sauts de ligne, titres avec #, listes à puces."
		res, err := m.appelRole(p, rapportAuteur, "redaction", systemeDirecteur, demande)
		if err == nil && res.Texte != "" {
			rapport = res.Texte
		} else {
			// Directive pilote 01/12/2026 (tour 11) : un fournisseur
			// renvoie parfois une réponse SANS contenu textuel — le
			// rapport ne doit pas tomber en factice pour un simple
			// raté : UNE deuxième tentative avant le repli.
			res2, err2 := m.appelRole(p, rapportAuteur, "redaction", systemeDirecteur, demande)
			if err2 == nil && res2.Texte != "" {
				rapport = res2.Texte
			} else {
				// Directive pilote 01/12/2026 (tour 12) : le directeur
				// a échoué deux fois (fournisseur en erreur ou réponse
				// vide — constaté sur mistral-large en rédaction).
				// Dernier filet : le RÉDACTEUR rédige le rapport, la
				// substitution est annoncée dans le fil. Un vrai rapport
				// vaut mieux qu un rapport factice.
				res3, err3 := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demande)
				if err3 == nil && res3.Texte != "" {
					rapport = res3.Texte
					ajouter(chatRoleSysteme, "",
						"Le directeur n a pas pu rédiger le rapport (fournisseur indisponible) : il a été rédigé par le rédacteur.", "RECU")
				} else if err != nil {
					ajouter(chatRoleSysteme, "", "erreur du directeur (rapport) : "+err.Motif, "ERREUR")
				} else if err2 != nil {
					ajouter(chatRoleSysteme, "", "erreur du directeur (rapport, 2e tentative) : "+err2.Motif, "ERREUR")
				} else if err3 != nil {
					ajouter(chatRoleSysteme, "", "erreur du rédacteur (rapport de remplacement) : "+err3.Motif, "ERREUR")
				} else {
					ajouter(chatRoleSysteme, "", "erreur du rapport : les fournisseurs ont répondu sans contenu textuel", "ERREUR")
				}
			}
		}
	}
	if rapport == "" {
		rapport = "(rapport factice) Le débat a porté sur : " + sujet
	}
	rapport = limiteMots(rapport, 1500, "rapport")
	m.majEtat(func() {
		p.Chat.Livrable = rapport
		p.Chat.Debat = debatTermine
		p.Chat.Etat = chatExe
		p.Etat = etatTransmis
	})
	m.chatSauverEtat(p)
	// Tour 12 : annonce honnête — le message « rapport rédigé »
	// n est plus affiché quand le livrable est le repli factice.
	annonce := "Le rapport de discussion est rédigé (moins de 1500 mots) : il figure dans la section Livrable."
	if prolongation {
		annonce = "Prolongation terminée : le rapport de discussion mis à jour figure dans la section Livrable."
	}
	if strings.HasPrefix(rapport, "(rapport factice)") {
		annonce = "Le rapport n a pas pu être rédigé (fournisseurs en erreur) : un rapport de repli figure dans la section Livrable."
	}
	ajouter(chatRoleDirecteur, chatRolePilote, annonce, "RECU")
	m.journaliser(p, map[string]any{"type": "CHAT_DEBAT_TERMINE", "acteur": "pilote", "sujet": sujet})
	repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "messages": p.chatFil})
}

// publierAvancement : instantané du fil publié sous un verrou DÉDIÉ
// (chatDebat joue hors du verrou moteur ; GET /chat/debat/avancement
// le lit sans jamais bloquer).
func (m *moteurDemo) publierAvancement(p *projetDemo) {
	m.avMu.Lock()
	m.avancement[p.SubClient+"/"+p.ID] = append([]chatMsgDemo{}, p.chatFil...)
	m.avMu.Unlock()
}

// purgerAvancement : le débat est terminé, plus aucun instantané servi.
func (m *moteurDemo) purgerAvancement(p *projetDemo) {
	m.avMu.Lock()
	delete(m.avancement, p.SubClient+"/"+p.ID)
	m.avMu.Unlock()
}

// servirAvancementDebat : GET /chat/debat/avancement?curseur=N —
// messages du débat reçus des connecteurs jusqu'ici. Lu SANS le
// verrou moteur (directive pilote 01/12/2026, tour 4 : retours
// affichés en direct pendant le débat). Isolation par sous-client
// (clé sub+"/"+id), fail-closed (absent = en_cours faux, fil vide).
func (m *moteurDemo) servirAvancementDebat(w http.ResponseWriter, r *http.Request, sub, id string) {
	curseur := 0
	if c := strings.TrimSpace(r.URL.Query().Get("curseur")); c != "" {
		v, err := strconv.Atoi(c)
		if err != nil || v < 0 {
			repondreErreur(w, http.StatusBadRequest, "MESSAGE_VIDE", "curseur entier positif attendu")
			return
		}
		curseur = v
	}
	m.avMu.Lock()
	fil, enCours := m.avancement[sub+"/"+id], false
	if fil != nil {
		enCours = true
	}
	sorties := []chatMsgDemo{}
	dernier := curseur
	for _, msg := range fil {
		if msg.ID > curseur {
			sorties = append(sorties, msg)
			dernier = msg.ID
		}
	}
	m.avMu.Unlock()
	repondreJSON(w, http.StatusOK, map[string]any{
		"messages": sorties, "curseur": dernier, "en_cours": enCours,
	})
}
