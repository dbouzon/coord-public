// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Flux « chat » de M-COORD-CHAT-01 (issue #40, spec v0.4, plan v2
// PLAN_ACCEPTE) : la mission est définie en conversation avec le
// directeur, puis validée par le SEUL pilote et transmise au rédacteur.
//
// STRICTEMENT ADDITIF par rapport au moteur maïeutique existant :
//   - le rail HTTP/JSON réel est réutilisé tel quel (OuvrirDialogue,
//     TourDirecteur, ProposerOrdre, Qualifier, ValiderPilote, Publier,
//     Transmettre) : aucun mécanisme parallèle, aucune clé au front ;
//   - les états du flux chat (EN_DEFINITION, EN_EXECUTION, CLOTUREE)
//     vivent dans <racine>/<id>/chat.json, le fil dans
//     <racine>/<id>/chat-messages.jsonl (append-only) ;
//   - les missions OUVERTES en flux chat refusent les routes
//     historiques de transition (409 FLUX_INCOHERENT) et réciproquement
//     (les missions historiques n'ont pas de flux chat) ;
//   - la validation pilote est ancrée à la VERSION de la synthèse et
//     idempotente : re-valider la même version ne déclenche JAMAIS un
//     second appel (plan v2 §3/§5) ;
//   - fail-closed SEC-01 : aucun message du directeur ne valide ni ne
//     transmet ; seule l'action authentifiée du pilote le fait.
package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"coordengine/internal/maieutique"
)

// Codes STABLES propres au flux chat (mapping HTTP dans statutDe).
const (
	codeFluxIncoherent     = "FLUX_INCOHERENT"
	codeChatAbsent         = "CHAT_ABSENT"
	codeDestinataireRefuse = "DESTINATAIRE_REFUSE"
	codeVersionDivergente  = "VERSION_DIVERGENTE"
	codeMessageVide        = "MESSAGE_VIDE"
)

// États du flux chat (spec v0.4 §5) et rôles du fil (§5).
const (
	chatEtatDefinition = "EN_DEFINITION"
	chatEtatExecution  = "EN_EXECUTION"
	chatEtatCloturee   = "CLOTUREE"

	rolePilote    = "PILOTE"
	roleDirecteur = "DIRECTEUR"
	roleRedacteur = "REDACTEUR"
	roleSysteme   = "SYSTEME"
)

// chatEtat : l'état durable du flux chat d'un projet.
type chatEtat struct {
	ID              string          `json:"id"`
	Etat            string          `json:"etat"`
	Directeur       string          `json:"directeur"`
	Redacteur       string          `json:"redacteur"`
	VersionSynthese int             `json:"version_synthese"`
	Synthese        json.RawMessage `json:"synthese,omitempty"`
	Validee         bool            `json:"validee"`
	VersionValidee  int             `json:"version_validee"`
	InstantUTC      string          `json:"instant_utc"`
}

// chatMessage : une entrée du fil (spec v0.4 §6).
type chatMessage struct {
	ID           int    `json:"id"`
	Mission      string `json:"mission"`
	Auteur       string `json:"auteur"`
	Destinataire string `json:"destinataire,omitempty"`
	Texte        string `json:"texte"`
	InstantUTC   string `json:"instant_utc"`
	Statut       string `json:"statut"`
}

// maintenantChat : horodatage serveur UTC du fil.
func maintenantChat() string { return time.Now().UTC().Format(time.RFC3339) }

// erreurStable : erreur structurée du flux chat (code STABLE + motif).
func erreurStable(code, motif string) error {
	return maieutique.Erreur{Code: code, Motif: motif}
}

// ---- chemins et persistance ----

func (s *service) chatDir(id string) string {
	return filepath.Join(s.store.Config().Racine, id)
}

func (s *service) chatCheminEtat(id string) string {
	return filepath.Join(s.chatDir(id), "chat.json")
}

func (s *service) chatCheminFil(id string) string {
	return filepath.Join(s.chatDir(id), "chat-messages.jsonl")
}

// chatVerrou : un verrou par projet pour le fil (nil-map safe).
func (s *service) chatVerrou(id string) *sync.Mutex {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	if s.chatVerrous == nil {
		s.chatVerrous = map[string]*sync.Mutex{}
	}
	v, ok := s.chatVerrous[id]
	if !ok {
		v = &sync.Mutex{}
		s.chatVerrous[id] = v
	}
	return v
}

// chatExiste dit si le projet est en flux chat.
func (s *service) chatExiste(id string) bool {
	_, err := os.Stat(s.chatCheminEtat(id))
	return err == nil
}

// refuserSiChat : garde FLUX_INCOHERENT pour les routes historiques de
// transition (plan v2 §3.6) : une mission ouverte en flux chat ne peut
// pas être pilotée par la chaîne d'états historique.
func (s *service) refuserSiChat(id string) error {
	if s.chatExiste(id) {
		return maieutiqueErreur(codeFluxIncoherent, "mission en flux chat : utiliser les routes /chat/* (plan M-COORD-CHAT-01 §3.6)")
	}
	return nil
}

// refuserSiHistorique : garde symétrique pour les routes chat.
func (s *service) refuserSiHistorique(id string) error {
	if !s.chatExiste(id) {
		return maieutiqueErreur(codeChatAbsent, "mission en flux historique : aucune conversation chat ouverte pour ce projet")
	}
	return nil
}

func maieutiqueErreur(code, motif string) error {
	return erreurStable(code, motif)
}

// gardeChat : enveloppe des routes historiques de transition : 409
// FLUX_INCOHERENT sur toute mission ouverte en flux chat, sinon la
// route historique se comporte à l'identique (lectures non concernées).
func (s *service) gardeChat(fn func(w http.ResponseWriter, r *http.Request) error) func(w http.ResponseWriter, r *http.Request) error {
	return func(w http.ResponseWriter, r *http.Request) error {
		if err := s.refuserSiChat(r.PathValue("id")); err != nil {
			return err
		}
		return fn(w, r)
	}
}

// chargerChat relit l'état du flux chat (409 CHAT_ABSENT sinon).
func (s *service) chargerChat(id string) (*chatEtat, error) {
	raw, err := os.ReadFile(s.chatCheminEtat(id))
	if err != nil {
		return nil, erreurStable(codeChatAbsent, "aucun flux chat ouvert pour ce projet : ouvrir par POST /projets/{id}/chat/ouvrir")
	}
	var ce chatEtat
	if err := json.Unmarshal(raw, &ce); err != nil {
		return nil, erreurStable("CHAT_ILLISIBLE", "état chat non JSON : "+id)
	}
	return &ce, nil
}

// sauverChat écrit l'état chat de façon atomique (tmp + rename).
func (s *service) sauverChat(ce *chatEtat) error {
	if err := os.MkdirAll(s.chatDir(ce.ID), 0o755); err != nil {
		return err
	}
	b, err := json.Marshal(ce)
	if err != nil {
		return err
	}
	ce.InstantUTC = maintenantChat()
	tmp := s.chatCheminEtat(ce.ID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.chatCheminEtat(ce.ID))
}

// lireFil : les messages persistés (append-only, ordre d'écriture).
func (s *service) lireFil(id string) ([]chatMessage, error) {
	raw, err := os.ReadFile(s.chatCheminFil(id))
	if err != nil {
		if os.IsNotExist(err) {
			return []chatMessage{}, nil
		}
		return nil, err
	}
	out := []chatMessage{}
	for _, l := range strings.Split(strings.TrimRight(string(raw), "\n"), "\n") {
		if strings.TrimSpace(l) == "" {
			continue
		}
		var m chatMessage
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			return nil, erreurStable("CHAT_ILLISIBLE", "fil chat non JSON : "+id)
		}
		out = append(out, m)
	}
	return out, nil
}

// appendFil : ajoute des entrées au fil (id séquentiel = position).
func (s *service) appendFil(id string, msgs []chatMessage) ([]chatMessage, error) {
	existant, err := s.lireFil(id)
	if err != nil {
		return nil, err
	}
	suivant := len(existant) + 1
	for i := range msgs {
		msgs[i].ID = suivant + i
		msgs[i].Mission = id
		if msgs[i].InstantUTC == "" {
			msgs[i].InstantUTC = maintenantChat()
		}
	}
	f, err := os.OpenFile(s.chatCheminFil(id), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	for _, m := range msgs {
		b, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		if _, err := f.Write(append(b, '\n')); err != nil {
			return nil, err
		}
	}
	return msgs, nil
}

// ---- routes (toutes additives, préfixe /projets/{id}/chat/) ----

// chatOuvrir : crée le flux chat d'un projet INTENTION et choisit le
// binôme directeur/rédacteur via le mécanisme RÉEL OuvrirDialogue
// (validation registre, binôme distinct, transition journalisée).
func (s *service) chatOuvrir(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	var req struct {
		Directeur string `json:"directeur"`
		Redacteur string `json:"redacteur"`
	}
	if err := lireCorps(r, &req); err != nil {
		return err
	}
	if s.chatExiste(id) {
		return erreurStable(maieutique.CodeOperationDejaFait, "flux chat déjà ouvert pour ce projet")
	}
	p, err := s.store.Obtenir(id)
	if err != nil {
		return err
	}
	if p.Etat != maieutique.EtatIntention {
		return erreurStable(maieutique.CodeActionInterdit,
			"ouverture du flux chat requise depuis INTENTION, pas depuis "+p.Etat)
	}
	// Binôme par le mécanisme réel (registre, distincts, journalisé).
	if _, err := s.store.OuvrirDialogue(id, req.Directeur, req.Redacteur); err != nil {
		return err
	}
	ce := &chatEtat{
		ID: id, Etat: chatEtatDefinition,
		Directeur: strings.TrimSpace(req.Directeur),
		Redacteur: strings.TrimSpace(req.Redacteur),
	}
	if err := s.sauverChat(ce); err != nil {
		return err
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	if _, err := s.appendFil(id, []chatMessage{{
		Auteur: roleSysteme, Texte: "mission ouverte en flux chat (EN_DEFINITION) : directeur " +
			ce.Directeur + ", rédacteur " + ce.Redacteur, Statut: "RECU",
	}}); err != nil {
		return err
	}
	repondre(w, http.StatusCreated, ce)
	return nil
}

// chatMessage : un message du pilote avec destinataire explicite. En
// définition, le directeur est appelé par le rail réel TourDirecteur
// (fenêtre bornée, journal, borne ATTENTE_PILOTE) ; sa réponse est
// persistée dans le fil. Une PROPOSITION_ORDRE du directeur devient une
// synthèse VERSIONNÉE (jamais une autorisation). Depuis la spec v0.6
// (chat commun à trois rôles), le RÉDACTEUR est aussi joignable en
// EN_DEFINITION : il participe à la discussion commune mais ne peut ni
// valider ni transmettre (fail-closed SEC-01 inchangé). En exécution, le
// directeur (à la demande) et le rédacteur sont appelés par le même
// mécanisme d'adaptateur que celui du directeur maïeutique.
func (s *service) chatMessage(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if err := s.refuserSiHistorique(id); err != nil {
		return err
	}
	var req struct {
		Texte        string `json:"texte"`
		Destinataire string `json:"destinataire"`
	}
	if err := lireCorps(r, &req); err != nil {
		return err
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	ce, err := s.chargerChat(id)
	if err != nil {
		return err
	}
	if strings.TrimSpace(req.Texte) == "" {
		return erreurStable(codeMessageVide, "message vide interdit")
	}
	destinataire := strings.ToUpper(strings.TrimSpace(req.Destinataire))
	if destinataire == "" {
		destinataire = roleDirecteur // défaut : le destinataire de définition
	}
	// Règles de destinataire par état (plan v2 §6.1 ; v0.6 : le rédacteur
	// est joignable dès la définition, sans privilège nouveau).
	switch ce.Etat {
	case chatEtatDefinition:
		if destinataire != roleDirecteur && destinataire != roleRedacteur {
			return erreurStable(codeDestinataireRefuse,
				"destinataire inconnu : DIRECTEUR ou REDACTEUR")
		}
	case chatEtatExecution:
		if destinataire != roleDirecteur && destinataire != roleRedacteur {
			return erreurStable(codeDestinataireRefuse,
				"destinataire inconnu : DIRECTEUR ou REDACTEUR")
		}
	default:
		return erreurStable(maieutique.CodeActionInterdit,
			"mission "+ce.Etat+" : plus aucun message possible")
	}
	ecrits := []chatMessage{{
		Auteur: rolePilote, Destinataire: destinataire, Texte: req.Texte, Statut: "RECU",
	}}
	if destinataire == roleDirecteur && ce.Etat == chatEtatDefinition {
		// Le projet doit être en DIALOGUE ; s'il est en ORDRE_PROPOSE le
		// pilote choisit : valider la synthèse, ou continuer (retour au
		// dialogue explicite). Jamais de retour silencieux.
		p, err := s.store.Obtenir(id)
		if err != nil {
			return err
		}
		if p.Etat != maieutique.EtatDialogue {
			return erreurStable(maieutique.CodeActionInterdit,
				"projet "+p.Etat+" : valider la synthèse courante (POST /chat/valider) ou reprendre le dialogue (POST /chat/continuer)")
		}
		p2, rep, err := s.store.TourDirecteur(r.Context(), id, req.Texte)
		if err != nil {
			ecrits = append(ecrits, chatMessage{Auteur: roleSysteme,
				Texte: "erreur du directeur : " + err.Error(), Statut: "ERREUR"})
			if _, errA := s.appendFil(id, ecrits); errA != nil {
				return errA
			}
			return err
		}
		texte := rep.Contenu
		if rep.Action == maieutique.ReponsePropositionOrdre {
			ce.VersionSynthese++
			ce.Synthese = rep.Ordre
			texte = "synthèse proposée (version " + fmt.Sprint(ce.VersionSynthese) + ")"
			if err := s.sauverChat(ce); err != nil {
				return err
			}
		}
		ecrits = append(ecrits, chatMessage{Auteur: roleDirecteur,
			Texte: texte, Statut: "RECU"})
		_ = p2
	} else {
		// Rédacteur en DÉFINITION (v0.6 : participation à la discussion
		// commune, sans aucun privilège) ou rôles en exécution : appel
		// par le MÊME mécanisme d'adaptateur que le directeur maïeutique
		// (appelerDirecteur, actions.go) — aucune clé au front, fail-closed
		// borné côté endpoint. Charge : extrait borné du fil + contexte.
		cfg := s.store.Config()
		cible := ce.Redacteur
		role := roleRedacteur
		if destinataire == roleDirecteur {
			cible = ce.Directeur
			role = roleDirecteur
		}
		ad, ok := cfg.Adaptateurs[cible]
		if !ok {
			ecrits = append(ecrits, chatMessage{Auteur: roleSysteme,
				Texte: "connecteur inconnu du registre : " + cible, Statut: "ERREUR"})
			if _, errA := s.appendFil(id, ecrits); errA != nil {
				return errA
			}
			return erreurStable(maieutique.CodeExecutantInconnu, "connecteur inconnu du registre : "+cible)
		}
		charge := s.chatChargeExecution(ce, destinataire, req.Texte)
		if ce.Etat == chatEtatDefinition && destinataire == roleRedacteur {
			// Charge de définition : la mission n'est PAS encore validée,
			// aucune synthèse n'est engagée — le rédacteur contribue à la
			// discussion, il ne réalise rien.
			charge = s.chatChargeDefinition(ce, req.Texte)
		}
		res, err := ad.Executer(charge)
		if err != nil {
			ecrits = append(ecrits, chatMessage{Auteur: roleSysteme,
				Texte: "erreur du " + role + " : " + err.Error(), Statut: "ERREUR"})
			if _, errA := s.appendFil(id, ecrits); errA != nil {
				return errA
			}
			return erreurStable(maieutique.CodeIndisponibilite, "appel du "+role+" échoué : "+err.Error())
		}
		ecrits = append(ecrits, chatMessage{Auteur: role,
			Texte: res.Sortie, Statut: "RECU"})
	}
	msgs, err := s.appendFil(id, ecrits)
	if err != nil {
		return err
	}
	repondre(w, http.StatusOK, map[string]any{"messages": msgs, "etat": ce})
	return nil
}

// chatChargeExecution : charge bornée d'un appel de rôle en exécution —
// le fil récent (fenêtre 32 Ko) + la synthèse validée + le message.
func (s *service) chatChargeExecution(ce *chatEtat, destinataire, texte string) string {
	fil, _ := s.lireFil(ce.ID)
	hist := []string{}
	total := 0
	for i := len(fil) - 1; i >= 0; i-- {
		l := fmt.Sprintf("%s: %s", fil[i].Auteur, fil[i].Texte)
		if total+len(l) > 32<<10 {
			break
		}
		hist = append([]string{l}, hist...)
		total += len(l)
	}
	var b strings.Builder
	b.WriteString("Tu es le " + destinataire + " d'une mission COORD en exécution. Réponds en texte direct, complet.\n")
	b.WriteString("--- INTENTION ET SYNTHÈSE VALIDÉE ---\n")
	b.WriteString("intention : voir le projet " + ce.ID + "\n")
	if len(ce.Synthese) > 0 {
		b.WriteString("synthèse validée (version " + fmt.Sprint(ce.VersionValidee) + ") : ")
		b.Write(ce.Synthese)
		b.WriteString("\n")
	}
	b.WriteString("--- FIL RÉCENT (fenêtre bornée) ---\n")
	for _, h := range hist {
		b.WriteString(h + "\n")
	}
	b.WriteString("--- MESSAGE DU PILOTE (ce tour) ---\n")
	b.WriteString(texte + "\n")
	return b.String()
}

// chatChargeDefinition : charge bornée d'un appel du RÉDACTEUR sollicité
// en EN_DEFINITION (spec v0.6 : discussion commune à trois rôles). Il
// reçoit le fil récent et le contexte du projet, avec l'indication
// explicite que la mission n'est PAS validée : il commente et signale
// les informations manquantes, il ne réalise rien et ne décide rien.
func (s *service) chatChargeDefinition(ce *chatEtat, texte string) string {
	fil, _ := s.lireFil(ce.ID)
	hist := []string{}
	total := 0
	for i := len(fil) - 1; i >= 0; i-- {
		l := fmt.Sprintf("%s: %s", fil[i].Auteur, fil[i].Texte)
		if total+len(l) > 32<<10 {
			break
		}
		hist = append([]string{l}, hist...)
		total += len(l)
	}
	var b strings.Builder
	b.WriteString("Tu es le REDACTEUR d'une mission COORD en cours de DÉFINITION (pas encore validée). ")
	b.WriteString("Tu participes à la discussion commune avec le pilote et le directeur : réagis au contexte, signale les informations manquantes. Ne réalise aucun travail, ne valide rien, la décision appartient au pilote. Réponds en texte direct, complet.\n")
	b.WriteString("--- FIL RÉCENT (fenêtre bornée) ---\n")
	for _, h := range hist {
		b.WriteString(h + "\n")
	}
	b.WriteString("--- MESSAGE DU PILOTE (ce tour) ---\n")
	b.WriteString(texte + "\n")
	return b.String()
}

// chatSynthese : soumet une synthèse (ordre) à la validation
// déterministe + critique sémantique RÉELLES du moteur (ProposerOrdre) ;
// en cas de succès elle devient la synthèse courante versionnée.
func (s *service) chatSynthese(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if err := s.refuserSiHistorique(id); err != nil {
		return err
	}
	var ordre json.RawMessage
	if err := lireCorps(r, &ordre); err != nil {
		return err
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	ce, err := s.chargerChat(id)
	if err != nil {
		return err
	}
	if ce.Etat != chatEtatDefinition {
		return erreurStable(maieutique.CodeActionInterdit,
			"synthèse proposable uniquement en EN_DEFINITION, pas en "+ce.Etat)
	}
	if _, err := s.store.ProposerOrdre(r.Context(), id, ordre); err != nil {
		return err
	}
	ce.VersionSynthese++
	ce.Synthese = ordre
	if err := s.sauverChat(ce); err != nil {
		return err
	}
	msgs, err := s.appendFil(id, []chatMessage{{
		Auteur: roleDirecteur, Texte: "synthèse proposée (version " +
			fmt.Sprint(ce.VersionSynthese) + ")", Statut: "RECU",
	}})
	if err != nil {
		return err
	}
	repondre(w, http.StatusOK, map[string]any{"etat": ce, "messages": msgs})
	return nil
}

// chatContinuer : décision explicite du pilote — la synthèse courante
// reste dans l'historique et le dialogue reprend (RetourDialogue réel).
func (s *service) chatContinuer(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if err := s.refuserSiHistorique(id); err != nil {
		return err
	}
	var req struct {
		Motif string `json:"motif"`
	}
	if err := lireCorps(r, &req); err != nil {
		return err
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	ce, err := s.chargerChat(id)
	if err != nil {
		return err
	}
	if ce.Etat != chatEtatDefinition {
		return erreurStable(maieutique.CodeActionInterdit,
			"reprise du dialogue possible uniquement en EN_DEFINITION, pas en "+ce.Etat)
	}
	if _, err := s.store.RetourDialogue(id, req.Motif); err != nil {
		return err
	}
	msgs, err := s.appendFil(id, []chatMessage{{
		Auteur: roleSysteme, Texte: "le pilote continue le chat" +
			trimMotif(req.Motif) + " : la synthèse reste dans l'historique et peut être reprise", Statut: "RECU",
	}})
	if err != nil {
		return err
	}
	repondre(w, http.StatusOK, map[string]any{"etat": ce, "messages": msgs})
	return nil
}

func trimMotif(m string) string {
	m = strings.TrimSpace(m)
	if m == "" {
		return ""
	}
	return " (" + m + ")"
}

// chatValider : action EXPLICITE du pilote, ancrée à la version de la
// synthèse présentée. Déclenche la chaîne RÉELLE Qualifier → ValiderPilote
// → Publier → Transmettre (mission fille au rédacteur). Idempotente par
// version : re-valider la même version est un no-op signalé, JAMAIS un
// second appel. Fail-closed : tout échec laisse la mission non validée,
// récupérable, avec l'erreur motivée dans le fil.
func (s *service) chatValider(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if err := s.refuserSiHistorique(id); err != nil {
		return err
	}
	var req struct {
		Version int `json:"version"`
	}
	if err := lireCorps(r, &req); err != nil {
		return err
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	ce, err := s.chargerChat(id)
	if err != nil {
		return err
	}
	// Idempotence (plan v2 §3/§5, testée AVANT le garde d'état,
	// décision conjointe Mistral + OpenAI du 2026-11-30) : même
	// version déjà validée = no-op signalé, JAMAIS un second appel,
	// quel que soit l'état courant du flux.
	if ce.Validee && req.Version == ce.VersionValidee {
		repondre(w, http.StatusOK, map[string]any{"etat": ce, "deja_validee": true})
		return nil
	}
	if ce.Etat != chatEtatDefinition {
		return erreurStable(maieutique.CodeActionInterdit,
			"validation possible uniquement en EN_DEFINITION, pas en "+ce.Etat)
	}
	if req.Version != ce.VersionSynthese {
		return erreurStable(codeVersionDivergente, fmt.Sprintf(
			"version présentée %d != version courante %d : la validation est ancrée à la synthèse courante",
			req.Version, ce.VersionSynthese))
	}
	if len(ce.Synthese) == 0 {
		return erreurStable(maieutique.CodeOrdreAbsent, "aucune synthèse à valider")
	}
	// Chaîne réelle, fail-closed : le moindre échec interrompt sans
	// aucune exécution partielle silencieuse (l'erreur part au fil).
	etapes := []struct {
		nom string
		fn  func() error
	}{
		{"qualification déterministe de la synthèse", func() error {
			_, err := s.store.Qualifier(r.Context(), id)
			return err
		}},
		{"validation pilote", func() error {
			_, err := s.store.ValiderPilote(id, "chat:v"+fmt.Sprint(req.Version))
			return err
		}},
		{"publication", func() error {
			_, err := s.store.Publier(id)
			return err
		}},
		{"transmission au rédacteur", func() error {
			_, err := s.store.Transmettre(id)
			return err
		}},
	}
	for _, etape := range etapes {
		if err := etape.fn(); err != nil {
			if _, errA := s.appendFil(id, []chatMessage{{
				Auteur: roleSysteme,
				Texte:  "échec (" + etape.nom + ") : " + err.Error(), Statut: "ERREUR",
			}}); errA != nil {
				return errA
			}
			return err
		}
	}
	ce.Validee = true
	ce.VersionValidee = req.Version
	ce.Etat = chatEtatExecution
	if err := s.sauverChat(ce); err != nil {
		return err
	}
	msgs, err := s.appendFil(id, []chatMessage{{
		Auteur: roleSysteme, Texte: "mission validée par le pilote (version " +
			fmt.Sprint(req.Version) + ") et transmise au rédacteur : EN_EXECUTION", Statut: "RECU",
	}})
	if err != nil {
		return err
	}
	repondre(w, http.StatusOK, map[string]any{"etat": ce, "messages": msgs})
	return nil
}

// chatFermer : clôture par le pilote SEUL, avec confirmation explicite.
// Le fil reste consultable après clôture (spec v0.4 §4.4).
func (s *service) chatFermer(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if err := s.refuserSiHistorique(id); err != nil {
		return err
	}
	var req struct {
		Confirmation bool `json:"confirmation"`
	}
	if err := lireCorps(r, &req); err != nil {
		return err
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	ce, err := s.chargerChat(id)
	if err != nil {
		return err
	}
	if !req.Confirmation {
		return erreurStable(maieutique.CodeJetonPiloteAbsent,
			"confirmation explicite requise pour clôturer la mission")
	}
	if ce.Etat != chatEtatExecution {
		return erreurStable(maieutique.CodeActionInterdit,
			"clôture possible uniquement en EN_EXECUTION, pas en "+ce.Etat)
	}
	ce.Etat = chatEtatCloturee
	if err := s.sauverChat(ce); err != nil {
		return err
	}
	msgs, err := s.appendFil(id, []chatMessage{{
		Auteur: roleSysteme, Texte: "mission clôturée par le pilote : CLOTUREE (le fil reste consultable)", Statut: "RECU",
	}})
	if err != nil {
		return err
	}
	repondre(w, http.StatusOK, map[string]any{"etat": ce, "messages": msgs})
	return nil
}

// chatMessages : lecture du fil avec curseur stable (spéc v0.4 §6 :
// pagination ; spec §10.8 : ordre persistant, consultable).
func (s *service) chatMessages(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if err := s.refuserSiHistorique(id); err != nil {
		return err
	}
	curseur := 0
	if c := strings.TrimSpace(r.URL.Query().Get("curseur")); c != "" {
		if _, err := fmt.Sscanf(c, "%d", &curseur); err != nil || curseur < 0 {
			return erreurStable(codeMessageVide, "curseur entier positif attendu")
		}
	}
	v := s.chatVerrou(id)
	v.Lock()
	defer v.Unlock()
	ce, err := s.chargerChat(id)
	if err != nil {
		return err
	}
	fil, err := s.lireFil(id)
	if err != nil {
		return err
	}
	out := []chatMessage{}
	dernier := curseur
	for _, m := range fil {
		if m.ID > curseur {
			out = append(out, m)
			dernier = m.ID
		}
	}
	repondre(w, http.StatusOK, map[string]any{
		"messages": out, "curseur": dernier, "etat": ce,
	})
	return nil
}