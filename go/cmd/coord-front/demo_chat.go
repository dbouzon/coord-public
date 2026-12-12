// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-CHAT-01 (T2, spec v0.4 + directives D1..D8 du pilote) :
// flux chat de DÉMONSTRATION — mêmes routes, mêmes codes d'erreur et
// mêmes formes JSON que le serveur réel (chat.go de coord-maieutique),
// pour dérouler le parcours complet en mode démo sans clé, 0 €.
// Le directeur factice suit un script déterministe : QUESTION, puis
// CLARIFICATION, puis SYNTHÈSE ; si des moteurs IA sont activés, les
// tours passent par appelRole (cadrage / redaction) comme le reste du
// moteur démo. Aucune limite d'échanges (D5) : le dialogue reprend
// autant de fois que le pilote le demande (POST /chat/continuer).
// Fail-closed SEC-01 : aucun message du directeur ne valide ni ne
// transmet ; seule l'action POST /chat/valider du pilote le fait.
package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const (
	chatDef = "EN_DEFINITION"
	chatExe = "EN_EXECUTION"
	chatClo = "CLOTUREE"

	chatRolePilote    = "PILOTE"
	chatRoleDirecteur = "DIRECTEUR"
	chatRoleRedacteur = "REDACTEUR"
	chatRoleSysteme   = "SYSTEME"
)

// chatEtatDemo : même forme JSON que chatEtat (serveur réel).
type chatEtatDemo struct {
	ID              string         `json:"id"`
	Etat            string         `json:"etat"`
	Directeur       string         `json:"directeur"`
	Redacteur       string         `json:"redacteur"`
	VersionSynthese int            `json:"version_synthese"`
	Synthese        map[string]any `json:"synthese,omitempty"`
	Validee         bool           `json:"validee"`
	VersionValidee  int            `json:"version_validee"`
	InstantUTC      string         `json:"instant_utc"`
	// Directive pilote du 01/12/2026 : dernier livrable du rédacteur,
	// affiché dans sa propre section sous le chat.
	Livrable string `json:"livrable,omitempty"`
	// Parcours débat (directive pilote 01/12/2026) : "" | EN_COURS | TERMINE.
	Debat string `json:"debat,omitempty"`

	// M-COORD-DEBAT-01 : journal de mission du débat convergent
	// (spec 9), annexe consultable : par post {prompt, reponse,
	// timestamp, modele, motif_arret, refus} + RESUME_SOURCE.
	JournalDebat []journalDebat `json:"journal_debat,omitempty"`

	tours int `json:"-"`
}

// chatMsgDemo : une entrée du fil (même forme que chatMessage réel).
type chatMsgDemo struct {
	ID           int    `json:"id"`
	Mission      string `json:"mission"`
	Auteur       string `json:"auteur"`
	Destinataire string `json:"destinataire,omitempty"`
	Texte        string `json:"texte"`
	InstantUTC   string `json:"instant_utc"`
	Statut       string `json:"statut"`
}

func (m *moteurDemo) appendChat(p *projetDemo, auteur, destinataire, texte, statut string) chatMsgDemo {
	msg := chatMsgDemo{
		ID:           len(p.chatFil) + 1,
		Mission:      p.ID,
		Auteur:       auteur,
		Destinataire: destinataire,
		Texte:        texte,
		InstantUTC:   maintenantDemo(),
		Statut:       statut,
	}
	m.majEtat(func() {
		p.chatFil = append(p.chatFil, msg)
	})
	// M-COORD-LANG-V06-DEMO : le message devient un paquet v0.6 tacet.
	m.busV06Tracer(p, msg)
	return msg
}

// M-COORD-DEBAT-FLUIDE-01 : méthode — datation du flux chat sous
// etatMu (le débat l'appelle hors du verrou moteur).
func (m *moteurDemo) chatSauverEtat(p *projetDemo) {
	if p.Chat != nil {
		m.majEtat(func() { p.Chat.InstantUTC = maintenantDemo() })
	}
}

// servirChat : répartit les routes /chat/* du moteur démo (additives ;
// les routes historiques de demo.go sont inchangées).
func (m *moteurDemo) servirChat(w http.ResponseWriter, r *http.Request, p *projetDemo, sub string) {
	switch {
	case sub == "ouvrir" && r.Method == http.MethodPost:
		m.chatOuvrir(w, r, p)
	case sub == "messages" && r.Method == http.MethodGet:
		m.chatMessages(w, r, p)
	case sub == "messages" && r.Method == http.MethodPost:
		m.chatMessage(w, r, p)
	case sub == "valider" && r.Method == http.MethodPost:
		m.chatValider(w, r, p)
	case sub == "debat" && r.Method == http.MethodPost:
		m.chatDebat(w, r, p)
	case sub == "synthese" && r.Method == http.MethodPost:
		m.chatSynthese(w, r, p)
	case sub == "fermer" && r.Method == http.MethodPost:
		m.chatFermer(w, r, p)
	default:
		repondreErreur(w, http.StatusNotFound, "ROUTE_INCONNUE", "/chat/"+sub)
	}
}

// chatOuvrir : crée le flux chat. En démo, le binôme désigné à la
// création peut déjà avoir ouvert DIALOGUE : l'ouverture est acceptée
// depuis INTENTION ou DIALOGUE (le serveur réel n'accepte que
// INTENTION ; l'écran front appelle toujours cette route).
func (m *moteurDemo) chatOuvrir(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		Directeur string `json:"directeur"`
		Redacteur string `json:"redacteur"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if p.Chat != nil {
		repondreErreur(w, http.StatusConflict, "OPERATION_DEJA_FAITE", "flux chat déjà ouvert pour ce projet")
		return
	}
	req.Directeur = strings.TrimSpace(req.Directeur)
	req.Redacteur = strings.TrimSpace(req.Redacteur)
	if req.Directeur == "" {
		req.Directeur = p.ControleurID
	}
	if req.Redacteur == "" {
		req.Redacteur = p.RedacteurID
	}
	if req.Directeur == "" || req.Redacteur == "" {
		repondreErreur(w, http.StatusBadRequest, "BINOME_IDENTIQUE", "binôme directeur/rédacteur requis")
		return
	}
	if req.Directeur == req.Redacteur {
		repondreErreur(w, http.StatusBadRequest, "BINOME_IDENTIQUE",
			"directeur et rédacteur doivent être DISTINCTS : "+req.Directeur)
		return
	}
	if p.Etat != etatIntention && p.Etat != etatDialogue && p.Etat != etatOrdrePropose {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"ouverture du flux chat requise depuis INTENTION, DIALOGUE ou ORDRE_PROPOSE, pas depuis "+p.Etat)
		return
	}
	p.DirecteurID = req.Directeur
	p.ExecutantID = req.Redacteur
	p.Chat = &chatEtatDemo{
		ID: p.ID, Etat: chatDef,
		Directeur: req.Directeur, Redacteur: req.Redacteur,
	}
	m.chatSauverEtat(p)
	// Directive pilote du 01/12/2026 : l'accueil du flux chat est le
	// message du directeur lui-même (texte exact du pilote).
	// Décision pilote du 03/12/2026 : PAS d'accueil pour une mission
	// document — le pilote y est spectateur du débat convergent, le
	// message du directeur n'a pas de sens dans ce fil.
	if p.Type != "document" && p.Type != "resolution" {
		m.appendChat(p, chatRoleDirecteur, "",
			"Bonjour, je suis votre directeur, je suis à votre service.", "RECU")
	}
	m.journaliser(p, map[string]any{"type": "CHAT_OUVERTURE", "directeur": req.Directeur, "redacteur": req.Redacteur})
	repondreJSON(w, http.StatusCreated, p.Chat)
}

// chatMessages : lecture du fil avec curseur stable (même réponse que
// le serveur réel : messages + curseur + etat).
func (m *moteurDemo) chatMessages(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT",
			"aucun flux chat ouvert pour ce projet : ouvrir par POST /chat/ouvrir")
		return
	}
	curseur := 0
	if c := strings.TrimSpace(r.URL.Query().Get("curseur")); c != "" {
		if _, err := fmt.Sscanf(c, "%d", &curseur); err != nil || curseur < 0 {
			repondreErreur(w, http.StatusBadRequest, "MESSAGE_VIDE", "curseur entier positif attendu")
			return
		}
	}
	sorties := []chatMsgDemo{}
	dernier := curseur
	m.majEtat(func() {
		for _, msg := range p.chatFil {
			if msg.ID > curseur {
				sorties = append(sorties, msg)
				dernier = msg.ID
			}
		}
	})
	repondreJSON(w, http.StatusOK, map[string]any{
		"messages": sorties, "curseur": dernier, "etat": p.Chat,
	})
}

// chatFilRecent : reconstitution textuelle du fil récent pour la
// charge des appels de rôle (même borne de fenêtre que le serveur).
// limiteMots tronque un texte a max mots (limite technique du livrable
// en chat, directive pilote du 01/12/2026 : 2000 mots, limite fixe).
// limiteMots tronque un texte a max mots (limite technique du chat :
// livrable 2000 mots, description de mission 200 mots — directive
// pilote du 01/12/2026, limites fixes).
// motsLivrable : limite de mots du livrable selon le niveau de la
// mission (directive pilote du 01/12/2026 : le niveau de la mission
// EST la taille du livrable — essai 1500 mots max, analyse 1500 mots
// max (directive pilote 04/12/2026), excellent 5000 mots max ; défaut 1500).
func motsLivrable(niveau string) int {
	switch niveau {
	case "essai", "essentiel":
		return 1500
	case "excellent", "premium":
		return 5000
	}
	return 1500 // directive pilote 04/12/2026
}

func limiteMots(s string, max int, libelle string) string {
	champs := strings.Fields(s)
	if len(champs) <= max {
		return s
	}
	return strings.Join(champs[:max], " ") +
		"\n\n(" + libelle + " tronque a " + fmt.Sprint(max) +
		" mots : limite technique du chat)"
}

// chatFilMaxOctetsEntree : plafond d une entree du fil reconstitue
// (aligne sur atelierMaxReponseOctets : une contribution du tour
// arrive donc ENTIÈRE a l etiquetage).
const chatFilMaxOctetsEntree = 2048

// chatFilRecent : reconstitution textuelle des borne DERNIERS messages
// du fil. Correction M-COORD-ATELIER-TRANS-01 (decision pilote 10/12) :
// borne est un NOMBRE DE MESSAGES (l implementation initiale le
// traitait comme un budget en caracteres, et les appels passaient 24
// ou 12 : le fil etait donc TOUJOURS vide dans les prompts, la
// coordinatrice etiquetait a l aveugle). Chaque entree est tronquee
// proprement a chatFilMaxOctetsEntree pour borner la charge.
func chatFilRecent(p *projetDemo, borne int) string {
	var sb strings.Builder
	debut := 0
	if n := len(p.chatFil); n > borne {
		debut = n - borne
	}
	for i := debut; i < len(p.chatFil); i++ {
		msg := p.chatFil[i]
		l := atelierLimiteOctets(fmt.Sprintf("%s: %s", msg.Auteur, msg.Texte), chatFilMaxOctetsEntree)
		sb.WriteString(l + "\n")
	}
	return sb.String()
}

// chatMessage : un message du pilote avec destinataire explicite.
// En définition, le directeur factice répond selon son script (ou par
// appelRole si des moteurs sont activés) ; au 3e tour il PROPOSE une
// synthèse versionnée, JAMAIS une autorisation (SEC-01). En exécution,
// rédacteur et directeur (à la demande) répondent dans le même fil.
func (m *moteurDemo) chatMessage(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT", "aucun flux chat ouvert pour ce projet")
		return
	}
	var req struct {
		Texte        string `json:"texte"`
		Destinataire string `json:"destinataire"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if strings.TrimSpace(req.Texte) == "" {
		repondreErreur(w, http.StatusBadRequest, "MESSAGE_VIDE", "message vide interdit")
		return
	}
	destinataire := strings.ToUpper(strings.TrimSpace(req.Destinataire))
	if destinataire == "" {
		destinataire = chatRoleDirecteur
	}
	switch p.Chat.Etat {
	case chatDef:
		if destinataire != chatRoleDirecteur && destinataire != chatRoleRedacteur {
			repondreErreur(w, http.StatusConflict, "DESTINATAIRE_REFUSE",
				"destinataire inconnu : DIRECTEUR ou REDACTEUR")
			return
		}
	case chatExe:
		// Directive pilote du 01/12/2026 (5e tour) : INTERVENTION = bandeau pilote.
		if destinataire != chatRoleDirecteur && destinataire != chatRoleRedacteur &&
			destinataire != "INTERVENTION" {
			repondreErreur(w, http.StatusConflict, "DESTINATAIRE_REFUSE",
				"destinataire inconnu : DIRECTEUR, REDACTEUR ou INTERVENTION")
			return
		}
	default:
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"mission "+p.Chat.Etat+" : plus aucun message possible")
		return
	}
	// Directive pilote du 01/12/2026 (5e tour) : le bandeau de saisie en
	// exécution n'est plus un sélecteur rédacteur/directeur, c'est une
	// INTERVENTION du pilote dans la discussion pour recadrer — son
	// message apparaît dans le fil, le directeur en prend acte et
	// recadre, puis le rédacteur répond en tenant compte du recadrage.
	// Fail-open : une étape qui échoue laisse un message SYSTÈME,
	// l'intervention reste acquise.
	if destinataire == "INTERVENTION" && p.Chat.Etat == chatExe {
		m.appendChat(p, chatRolePilote, "", req.Texte, "RECU")
		p.Appels++
		p.ContexteOctets += len(req.Texte)
		texteDirecteur := ""
		if m.gw != nil && m.gw.moteursActifs() {
			demande := "Tu es le directeur de mission. Le pilote vient d'INTERVENIR dans la discussion pour recadrer. Prends acte publiquement (2 a 4 phrases, en francais), arbitre si besoin, puis redonne au redacteur la consigne claire qui en decoule.\n" +
				"--- SYNTHESE VALIDEE ---\nintention : " + p.Intention + "\n" +
				"--- FIL RECENT ---\n" + chatFilRecent(p, 32<<10) +
				"--- INTERVENTION DU PILOTE ---\n" + req.Texte + "\n"
			res, err := m.appelRole(p, p.ControleurID, "critique", systemeDirecteur, demande)
			if err == nil && res.Texte != "" {
				texteDirecteur = res.Texte
			} else if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du directeur (recadrage) : "+err.Motif, "ERREUR")
			}
		}
		if texteDirecteur == "" {
			texteDirecteur = "Recadrage du pilote note, je l'applique : " + req.Texte
		}
		m.appendChat(p, chatRoleDirecteur, "", texteDirecteur, "RECU")
		texteRedac := ""
		if m.gw != nil && m.gw.moteursActifs() {
			demande := "Tu es le redacteur de la mission. Le pilote a recadre la discussion et le directeur vient de redonner la consigne. Reponds en tenant compte du recadrage : ajuste ton travail ou livre la version corrigee du livrable, dans la limite de " + strconv.Itoa(motsLivrable(p.Niveau)) + " mots.\n" +
				"--- SYNTHESE VALIDEE ---\nintention : " + p.Intention + "\n" +
				"--- FIL RECENT ---\n" + chatFilRecent(p, 32<<10) +
				"--- RECADRAGE DU DIRECTEUR ---\n" + texteDirecteur + "\n"
			res, err := m.appelRole(p, p.RedacteurID, "revision", systemeRedacteur, demande)
			if err == nil && res.Texte != "" {
				texteRedac = res.Texte
			} else if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du redacteur (recadrage) : "+err.Motif, "ERREUR")
			}
		}
		if texteRedac == "" {
			texteRedac = "Recadrage bien note, je reprends le travail en consequence."
		}
		texteRedac = limiteMots(texteRedac, motsLivrable(p.Niveau), "livrable")
		if p.Chat != nil {
			p.Chat.Livrable = texteRedac
		}
		m.appendChat(p, chatRoleRedacteur, "", texteRedac, "RECU")
		m.chatSauverEtat(p)
		m.journaliser(p, map[string]any{"type": "CHAT_INTERVENTION", "acteur": "pilote"})
		repondreJSON(w, http.StatusOK, map[string]any{"messages": p.chatFil, "etat": p.Chat})
		return
	}
	m.appendChat(p, chatRolePilote, destinataire, req.Texte, "RECU")
	p.Appels++
	p.ContexteOctets += len(req.Texte)

	if destinataire == chatRoleDirecteur && p.Chat.Etat == chatDef {
		// Directives pilote du 01/12/2026 : AUCUN arrêt automatique
		// du dialogue (c'est le pilote qui décide, D5). Un message
		// alors qu'une synthèse est proposée reprend le dialogue sans
		// condition ni erreur ; la synthèse n'est produite QUE sur
		// demande explicite du pilote (POST /chat/synthese).
		if p.Etat == etatOrdrePropose {
			p.Etat = etatDialogue
			p.Chat.tours = 0
			m.appendChat(p, chatRoleSysteme, "",
				"le pilote continue le chat : la synthèse reste dans l'historique et peut être reprise",
				"RECU")
			m.journaliser(p, map[string]any{"type": "CHAT_CONTINUER", "acteur": "pilote", "motif": "message"})
		}
		p.Chat.tours++
		action := "QUESTION"
		consigne := "Pose UNE seule question ouverte et brève sur le FOND du sujet (contexte, personnages, objectif du texte, angle à privilégier). "
		if p.Chat.tours%2 == 0 {
			action = "CLARIFICATION"
			consigne = "Demande UNE seule clarification courte sur le FOND du sujet (périmètre, faits, angle). "
		}
		var texte string
		if m.gw != nil && m.gw.moteursActifs() {
			demande := "Intention du client : " + p.Intention + "\n" + chatFilRecent(p, 32<<10) +
				"NE pose JAMAIS de question sur le livrable (format, type, longueur) : le livrable est déjà fixé par le pilote dans la définition de la mission — un texte livré dans le chat, " +
				strconv.Itoa(motsLivrable(p.Niveau)) + " mots maximum.\n" +
				consigne + " Réponds par le message du directeur uniquement, sans préambule."
			res, err := m.appelRole(p, p.ControleurID, "cadrage", systemeDirecteur, demande)
			if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du directeur : "+err.Motif, "ERREUR")
				repondreErreur(w, err.Statut, err.Code, err.Motif)
				return
			}
			texte = res.Texte
		} else if p.Chat.tours%2 == 0 {
			texte = "Précisez le périmètre : quel livrable concret suffira ?"
		} else {
			texte = "Quelle est la finalité précise attendue, et pour quand ?"
		}
		m.journaliser(p, map[string]any{"type": "CHAT_TOUR_DIRECTEUR", "reponse": action})
		m.appendChat(p, chatRoleDirecteur, "", texte, "RECU")
		m.chatSauverEtat(p)
		repondreJSON(w, http.StatusOK, map[string]any{"messages": p.chatFil, "etat": p.Chat})
		return
	}

	// Exécution : rédacteur, ou directeur à la demande.
	// (v0.6 : rédacteur aussi joignable en DÉFINITION — réponse de
	// discussion sans privilège, la mission n'est pas validée.)
	role := destinataire
	var texte string
	if m.gw != nil && m.gw.moteursActifs() {
		etape := "redaction"
		if destinataire == chatRoleDirecteur {
			etape = "cadrage"
		}
		sys := systemeRedacteur
		if destinataire == chatRoleDirecteur {
			sys = systemeDirecteur
		}
		demande := "Tu es le " + destinataire + " d'une mission COORD en exécution. Réponds en texte direct, complet.\n" +
			"--- SYNTHÈSE VALIDÉE ---\nintention : " + p.Intention + "\n" +
			"--- FIL RÉCENT ---\n" + chatFilRecent(p, 32<<10) +
			"--- MESSAGE DU PILOTE (ce tour) ---\n" + req.Texte + "\n"
		res, err := m.appelRole(p, p.RedacteurID, etape, sys, demande)
		if err != nil {
			m.appendChat(p, chatRoleSysteme, "", "erreur du "+role+" : "+err.Motif, "ERREUR")
			repondreErreur(w, err.Statut, err.Code, err.Motif)
			return
		}
		texte = res.Texte
	} else if destinataire == chatRoleRedacteur && p.Chat.Etat == chatDef {
		texte = "Réaction du rédacteur (mission EN DÉFINITION, pas encore validée) : " +
			"noté — il me manque encore le format attendu " +
			"et le volume ; je le signalerai au directeur pour la synthèse."
	} else if destinataire == chatRoleRedacteur {
		texte = "Réception bien notée. Je travaille selon la mission validée (v" +
			fmt.Sprint(p.Chat.VersionValidee) + ") et je reviens vers vous avec le livrable demandé."
	} else {
		texte = "Le directeur reste à votre disposition pendant l'exécution ; demandez une relecture ou un arbitrage à tout moment."
	}
	m.appendChat(p, role, "", texte, "RECU")
	m.chatSauverEtat(p)
	repondreJSON(w, http.StatusOK, map[string]any{"messages": p.chatFil, "etat": p.Chat})
}

// chatSynthese : propose une synthèse versionnée UNIQUEMENT sur demande
// explicite du pilote (directive du 01/12/2026 : le pilote décide du
// moment de la synthèse, aucun seuil automatique de tours). Fail-closed
// SEC-01 inchangé : la synthèse n'est jamais une autorisation.
func (m *moteurDemo) chatSynthese(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT", "aucun flux chat ouvert pour ce projet")
		return
	}
	if p.Chat.Etat != chatDef {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"synthèse demandable uniquement en EN_DEFINITION, pas en "+p.Chat.Etat)
		return
	}
	synthese := ordreFactice(p.ID, p.Intention)
	if m.gw != nil && m.gw.moteursActifs() {
		demande := "Mission : " + p.ID + "\nIntention du client : " + p.Intention + "\n" +
			chatFilRecent(p, 32<<10) +
			"\nProduis la synthèse de mission en JSON STRICT avec UNIQUEMENT les clés : " +
			"\"texte_redige\" (la mission RÉDIGÉE en texte courant : 200 MOTS MAXIMUM (limite technique), 3 à 5 courts paragraphes " +
			"en français, lisibles par un humain, sans jargon technique ni champ : " +
			"contexte, objectif, déroulé, livrable attendu, critères de réception), " +
			"\"etat_des_lieux\" (chaîne), \"objectif\" (chaîne), \"etapes\" (tableau de " +
			"{\"nom\", \"controle_intermediaire\"}), \"limites\" (tableau de chaînes), " +
			"\"livrable\" (chaîne), \"criteres_reception\" (tableau de chaînes). " +
			"Le livrable est TOUJOURS un TEXTE livré dans le chat, " + strconv.Itoa(motsLivrable(p.Niveau)) + " mots maximum : AUCUN autre format — " +
			"jamais de livre, PDF, document séparé, image, audio ou vidéo. La clé \"livrable\" décrit uniquement ce texte chat (note, synthèse, résumé, bref texte). " +
			"Aucun texte hors du JSON."
		res, err := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demande)
		if err != nil {
			m.appendChat(p, chatRoleSysteme, "", "erreur du directeur : "+err.Motif, "ERREUR")
			repondreErreur(w, err.Statut, err.Code, err.Motif)
			return
		}
		enrichirOrdre(synthese, res.Texte)
		// Directive pilote du 01/12/2026 : description de la mission
		// bornee a 200 mots (limite technique), troncature dure.
		if t, ok := synthese["texte_redige"].(string); ok {
			synthese["texte_redige"] = limiteMots(t, 200, "mission")
		}
	}
	p.Chat.VersionSynthese++
	p.Chat.Synthese = synthese
	// Directive pilote du 01/12/2026 (2e tour) : la génération PROPOSE
	// la mission en prose — l'envoi au rédacteur est un geste EXPLICITE
	// du pilote (bouton « Envoyer au rédacteur », POST /chat/valider).
	p.Etat = etatOrdrePropose
	m.chatSauverEtat(p)
	m.appendChat(p, chatRoleDirecteur, "",
		"mission générée (version "+fmt.Sprint(p.Chat.VersionSynthese)+
			") : vérifiez-la puis envoyez-la au rédacteur", "RECU")
	m.appendChat(p, chatRoleSysteme, "",
		"mission générée par le pilote (version "+fmt.Sprint(p.Chat.VersionSynthese)+
			") — en attente d'envoi au rédacteur", "RECU")
	m.journaliser(p, map[string]any{"type": "CHAT_GENERATION",
		"version": p.Chat.VersionSynthese, "acteur": "pilote"})
	repondreJSON(w, http.StatusOK, map[string]any{"messages": p.chatFil, "etat": p.Chat})
}

// chatValider : action EXPLICITE du pilote, ancrée à la version de la
// synthèse. Idempotente par version. Fail-closed SEC-01.
func (m *moteurDemo) chatValider(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT", "aucun flux chat ouvert pour ce projet")
		return
	}
	var req struct {
		Version int `json:"version"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	// Idempotence (testée avant le garde d'état) : même version déjà
	// validée = no-op signalé, JAMAIS un second appel, quel que soit
	// l'état courant du flux (EN_DEFINITION ou EN_EXECUTION).
	if p.Chat.Validee && req.Version == p.Chat.VersionValidee {
		repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "deja_validee": true})
		return
	}
	if p.Chat.Etat != chatDef {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"validation possible uniquement en EN_DEFINITION, pas en "+p.Chat.Etat)
		return
	}
	if req.Version != p.Chat.VersionSynthese {
		repondreErreur(w, http.StatusConflict, "VERSION_DIVERGENTE", fmt.Sprintf(
			"version présentée %d != version courante %d : la validation est ancrée à la synthèse courante",
			req.Version, p.Chat.VersionSynthese))
		return
	}
	if len(p.Chat.Synthese) == 0 {
		repondreErreur(w, http.StatusUnprocessableEntity, "ORDRE_ABSENT", "aucune synthèse à valider")
		return
	}
	// Chaîne de qualification démo : version + empreinte + transmission.
	p.Version++
	if idn, ok := p.Chat.Synthese["identification"].(map[string]any); ok {
		idn["version"] = fmt.Sprintf("v%d", p.Version)
	}
	p.EmpreinteOrdre = empreinteOrdreFactice(p.Chat.Synthese)
	p.Ordre = p.Chat.Synthese
	p.Etat = etatTransmis
	p.Chat.Validee = true
	p.Chat.VersionValidee = req.Version
	p.Chat.Etat = chatExe
	m.chatSauverEtat(p)
	m.appendChat(p, chatRoleSysteme, "", "mission validée par le pilote (version "+
		fmt.Sprint(req.Version)+") et transmise au rédacteur : EN_EXECUTION", "RECU")
	m.journaliser(p, map[string]any{"type": "CHAT_VALIDATION", "acteur": "pilote",
		"version": req.Version, "empreinte": p.EmpreinteOrdre})
	// Directive pilote du 01/12/2026 (2e tour) : le RETOUR du rédacteur
	// va dans le chat dès l'envoi — il confirme sa prise en main.
	missionTxt := ""
	if t, ok := p.Chat.Synthese["texte_redige"].(string); ok {
		missionTxt = t
	}
	if missionTxt == "" {
		missionTxt = p.Intention
	}
	texteRetour := ""
	if m.gw != nil && m.gw.moteursActifs() {
		demande := "La mission suivante vient de t'être transmise par le pilote. " +
			"Réponds par une prise en main BRÈVE (2 à 3 phrases maximum, en français) : " +
			"ce que tu as compris de la mission et que tu commences le travail. " +
			"Réponds par le message du rédacteur uniquement, sans préambule.\n" +
			"--- MISSION (version " + fmt.Sprint(req.Version) + ") ---\n" + missionTxt + "\n"
		res, err := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demande)
		if err == nil && res.Texte != "" {
			texteRetour = res.Texte
		}
	}
	if texteRetour == "" {
		texteRetour = "Bonjour, je suis votre rédacteur. J'ai bien reçu la mission (version " +
			fmt.Sprint(req.Version) + "), je prends en charge et je reviens vers vous."
	}
	m.appendChat(p, chatRoleRedacteur, "", texteRetour, "RECU")

	// Directive pilote du 01/12/2026 (3e tour) : le cycle complet se
	// joue dans le chat — le rédacteur livre son LIVRABLE, puis le
	// directeur le CRITIQUE. Fail-open : une étape qui échoue laisse un
	// message d'erreur SYSTÈME, l'envoi lui-même reste acquis.
	texteLivrable := ""
	if m.gw != nil && m.gw.moteursActifs() {
		demandeLivrable := "Produis maintenant le LIVRABLE final et complet de la mission, rédigé en français, sans préambule. Le livrable est limité à " + strconv.Itoa(motsLivrable(p.Niveau)) + " mots maximum (limite technique) : sois complet mais concis.\n" +
			"--- MISSION (version " + fmt.Sprint(req.Version) + ") ---\n" + missionTxt
		res, err := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demandeLivrable)
		if err == nil && res.Texte != "" {
			texteLivrable = res.Texte
		} else if err != nil {
			m.appendChat(p, chatRoleSysteme, "", "erreur du rédacteur (livrable) : "+err.Motif, "ERREUR")
		}
	}
	if texteLivrable == "" {
		texteLivrable = "(livrable factice) " + p.Intention
	}
	texteLivrable = limiteMots(texteLivrable, motsLivrable(p.Niveau), "livrable")
	if p.Chat != nil {
		p.Chat.Livrable = texteLivrable
	}
	m.appendChat(p, chatRoleRedacteur, "", texteLivrable, "RECU")
	// Directive pilote du 01/12/2026 (4e tour) : la critique porte un
	// verdict explicite (VERDICT: CONFORME ou A_REVOIR). Si le rédacteur
	// n'a pas livré conforme (contestation, refus, hors-sujet...), le
	// directeur RELANCE le rédacteur, qui livre alors la version finale :
	// la mission ne s'arrête pas sans livrable. Fail-open : une étape qui
	// échoue laisse un message d'erreur SYSTÈME, l'envoi reste acquis.
	texteCritique := ""
	if m.gw != nil && m.gw.moteursActifs() {
		demandeCritique := "Tu es le directeur de mission. Le rédacteur vient de répondre à la mission (livrable ou réaction). Rédige une critique BRÈVE (3 à 5 phrases). Commence IMPÉRATIVEMENT par une première ligne VERDICT: CONFORME si le livrable est complet et conforme à la mission, sinon VERDICT: A_REVOIR (contestation, refus, hors-sujet, livrable incomplet). Réponds ensuite par le message du directeur uniquement, sans préambule.\n" +
			"--- MISSION (version " + fmt.Sprint(req.Version) + ") ---\n" + missionTxt +
			"\n--- RÉPONSE DU RÉDACTEUR ---\n" + texteLivrable
		res, err := m.appelRole(p, p.ControleurID, "critique", systemeDirecteur, demandeCritique)
		if err == nil && res.Texte != "" {
			texteCritique = res.Texte
		} else if err != nil {
			m.appendChat(p, chatRoleSysteme, "", "erreur du directeur (critique) : "+err.Motif, "ERREUR")
		}
	}
	if texteCritique == "" {
		texteCritique = "VERDICT: CONFORME\nLe livrable couvre l'intention demandée ; je reste disponible pour un arbitrage du pilote."
	}
	m.appendChat(p, chatRoleDirecteur, "", texteCritique, "RECU")
	if strings.Contains(strings.ToUpper(texteCritique), "A_REVOIR") {
		texteRelance := ""
		if m.gw != nil && m.gw.moteursActifs() {
			demandeRelance := "Le rédacteur n'a pas livré conforme. Rédige une RELANCE bref (3 à 4 phrases, en français) : tranche toute contestation ou question, puis exige le LIVRABLE final et complet de la mission, sans autre commentaire de sa part. Réponds par le message du directeur uniquement, sans préambule.\n" +
				"--- MISSION (version " + fmt.Sprint(req.Version) + ") ---\n" + missionTxt +
				"\n--- RÉPONSE DU RÉDACTEUR ---\n" + texteLivrable +
				"\n--- TA CRITIQUE ---\n" + texteCritique
			res, err := m.appelRole(p, p.ControleurID, "critique", systemeDirecteur, demandeRelance)
			if err == nil && res.Texte != "" {
				texteRelance = res.Texte
			} else if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du directeur (relance) : "+err.Motif, "ERREUR")
			}
		}
		if texteRelance == "" {
			texteRelance = "Merci de ta réaction. La mission reste inchangée : produis maintenant le LIVRABLE final et complet, sans autre commentaire."
		}
		m.appendChat(p, chatRoleDirecteur, "", texteRelance, "RECU")
		texteFinal := ""
		if m.gw != nil && m.gw.moteursActifs() {
			demandeFinal := "Le directeur t'a relancé. Produis maintenant le LIVRABLE final et complet de la mission, rédigé en français, sans préambule, sans contester la mission ni poser de question, dans la limite de " + strconv.Itoa(motsLivrable(p.Niveau)) + " mots.\n" +
				"--- MISSION (version " + fmt.Sprint(req.Version) + ") ---\n" + missionTxt +
				"\n--- RELANCE DU DIRECTEUR ---\n" + texteRelance
			res, err := m.appelRole(p, p.RedacteurID, "revision", systemeRedacteur, demandeFinal)
			if err == nil && res.Texte != "" {
				texteFinal = res.Texte
			} else if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du rédacteur (livrable final) : "+err.Motif, "ERREUR")
			}
		}
		if texteFinal == "" {
			texteFinal = "(livrable final factice) " + p.Intention
		}
		texteFinal = limiteMots(texteFinal, motsLivrable(p.Niveau), "livrable")
		if p.Chat != nil {
			p.Chat.Livrable = texteFinal
		}
		m.appendChat(p, chatRoleRedacteur, "", texteFinal, "RECU")
	} else {
		// Directive pilote du 01/12/2026 (6e tour) : apres une critique
		// FAVORABLE, la discussion directeur/redacteur continue — le
		// redacteur remet officiellement le livrable, le directeur
		// felicite et clot le cycle. Plus d'arret sec apres « super ».
		texteRemise := ""
		if m.gw != nil && m.gw.moteursActifs() {
			demande := "Le directeur vient de valider ton livrable. Reponds-lui brievement (2 a 3 phrases, en francais) : remise officielle du livrable au directeur, disponibilite pour tout ajustement.\n" +
				"--- FIL RECENT ---\n" + chatFilRecent(p, 32<<10) +
				"--- VERDICT DU DIRECTEUR ---\n" + texteCritique + "\n"
			res, err := m.appelRole(p, p.RedacteurID, "revision", systemeRedacteur, demande)
			if err == nil && res.Texte != "" {
				texteRemise = res.Texte
			} else if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du redacteur (remise) : "+err.Motif, "ERREUR")
			}
		}
		if texteRemise == "" {
			texteRemise = "Livrable remis : complet et conforme a la mission validee. Je reste disponible pour tout ajustement."
		}
		m.appendChat(p, chatRoleRedacteur, "", texteRemise, "RECU")
		texteCloture := ""
		if m.gw != nil && m.gw.moteursActifs() {
			demande := "Le redacteur vient de te remettre officiellement le livrable que tu as valide. Felicite-le brievement (2 a 3 phrases, en francais, ton joyeux et enthousiaste) et clot l'echange : la mission est accomplie.\n" +
				"--- FIL RECENT ---\n" + chatFilRecent(p, 32<<10) +
				"--- REMISE DU REDACTEUR ---\n" + texteRemise + "\n"
			res, err := m.appelRole(p, p.ControleurID, "critique", systemeDirecteur, demande)
			if err == nil && res.Texte != "" {
				texteCloture = res.Texte
			} else if err != nil {
				m.appendChat(p, chatRoleSysteme, "", "erreur du directeur (cloture) : "+err.Motif, "ERREUR")
			}
		}
		if texteCloture == "" {
			texteCloture = "Superbe travail — mission accomplie ! Bravo au redacteur, le fil reste ouvert si le pilote souhaite intervenir."
		}
		m.appendChat(p, chatRoleDirecteur, "", texteCloture, "RECU")
	}
	repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "messages": p.chatFil})
}

// chatFermer : clôture par le pilote seul, confirmation explicite ; le
// fil reste consultable (spec v0.4 §4.4).
func (m *moteurDemo) chatFermer(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Chat == nil {
		repondreErreur(w, http.StatusConflict, "CHAT_ABSENT", "aucun flux chat ouvert pour ce projet")
		return
	}
	var req struct {
		Confirmation bool `json:"confirmation"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if !req.Confirmation {
		repondreErreur(w, http.StatusBadRequest, "CONFIRMATION_REQUISE",
			"confirmation explicite requise pour clôturer la mission")
		return
	}
	if p.Chat.Etat != chatExe {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"clôture possible uniquement en EN_EXECUTION, pas en "+p.Chat.Etat)
		return
	}
	p.Chat.Etat = chatClo
	m.chatSauverEtat(p)
	m.appendChat(p, chatRoleSysteme, "", "mission clôturée par le pilote : CLOTUREE (le fil reste consultable)", "RECU")
	m.journaliser(p, map[string]any{"type": "CHAT_CLOTURE", "acteur": "pilote"})
	repondreJSON(w, http.StatusOK, map[string]any{"etat": p.Chat, "messages": p.chatFil})
}
