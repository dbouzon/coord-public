// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import (
	"encoding/json"
	"fmt"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordlang"
	rail "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordrail"
)

// Session (T3) : raccord journalisé. Chaque appel passe par le journal
// d'appels (RESERVE fsync AVANT émission), ce qui rend la reprise sûre :
// rejouer la même clé (depart, request_id) ne provoque JAMAIS de seconde
// exécution côté service (contrat SPEC-COORD-LANG-APPEL-01, réponse
// enregistrée). Le verrou flock interdit deux sessions sur le même journal.
type Session struct {
	*Raccord
	journal *journalAppels
	verrou  *verrou
}

// OuvrirSession : ouvre le raccord, le journal d'appels (fail-closed) et
// le verrou d'instance. La reprise des entrées non terminales est
// explicite : Reprendre.
func OuvrirSession(cfg Config, c Carte, depart, journalChemin string) (*Session, error) {
	r, err := Ouvrir(cfg, c, depart)
	if err != nil {
		return nil, err
	}
	j, err := ouvrirJournalAppels(journalChemin, 4096, 24*time.Hour)
	if err != nil {
		r.Fermer()
		return nil, err
	}
	v, err := acquerirVerrou(journalChemin, depart, cfg.Host)
	if err != nil {
		j.fermer()
		r.Fermer()
		return nil, err
	}
	return &Session{Raccord: r, journal: j, verrou: v}, nil
}

// Appel : dépose une DEMANDE journalisée. Le RequestID (UUID) est généré,
// la charge est réservée (fsync) AVANT émission. En cas d'interruption du
// transport, l'erreur est ErreurIncertaine (request_id + charge) : la
// reprise rejouera la même clé sans double effet.
func (s *Session) Appel(arrivee, operation string, params json.RawMessage, delai time.Duration) (RésultatAppel, error) {
	requestID := nouveauID()
	charge := lang.ChargeAppel{
		Type:       lang.TypeCallV1,
		RequestID:  requestID,
		Operation:  operation,
		Params:     params,
		DeadlineAt: time.Now().UTC().Add(delai).Format(time.RFC3339),
	}
	raw, err := json.Marshal(charge)
	if err != nil {
		return RésultatAppel{}, err
	}
	if err := s.journal.reserver(requestID, arrivee, raw, charge.DeadlineAt); err != nil {
		return RésultatAppel{}, err
	}
	e := s.journal.lire(requestID)
	return s.émettre(e, charge)
}

// émettre : dépose la DEMANDE (paquet neuf, même charge exacte) et traite
// la trame retour selon le contrat. Ne modifie jamais le journal sans
// fsync ; tout état intermédiaire reste rejouable.
func (s *Session) émettre(e *entreeAppel, charge lang.ChargeAppel) (RésultatAppel, error) {
	// Rejeu : les octets exacts du journal garantissent la même empreinte
	// d'appel (operation, params) pour la même clé (depart, request_id).
	p, err := paquet(e.Arrivee, lang.IntentionDemande, string(e.Charge))
	if err != nil {
		return RésultatAppel{}, err
	}
	p.Depart = s.depart
	if p.Empreinte, err = lang.EmpreinteJCS(p); err != nil {
		return RésultatAppel{}, err
	}
	rec, rep, terr := s.conn.Appeler(p, charge)
	if terr != nil {
		// Issue inconnue : RESERVE/EMIS reste en place, jamais ré-exécuté
		// aveuglément ici ; la reprise rejouera la même clé (sans double
		// effet côté service).
		return RésultatAppel{RequestID: e.RequestID, Status: lang.AppelInconnu},
			&ErreurIncertaine{RequestID: e.RequestID, Charge: e.Charge}
	}
	if rec.Status != rail.StatutAccepté {
		// Admission refusée : rien n'est inscrit côté service, l'appel
		// est définitivement échoué (terminal, code conservé).
		e.Etat = etatÉchec
		e.Detail = "admission refusée : " + rec.Code
		return RésultatAppel{RequestID: e.RequestID, Status: lang.AppelÉchoué, Code: rec.Code},
			s.journal.transition(e)
	}
	// Admission acquise : EMIS (fsync) AVANT lecture de la trame retour.
	e.Etat = etatEmis
	if err := s.journal.transition(e); err != nil {
		return RésultatAppel{}, err
	}
	return s.traiterRetour(e, rep)
}

// traiterRetour : classe la trame retour applicative (CONTRIBUTION /
// ECHEC) et journalise l'état terminal correspondant.
func (s *Session) traiterRetour(e *entreeAppel, rep rail.RéponseAppel) (RésultatAppel, error) {
	res := RésultatAppel{RequestID: e.RequestID}
	switch rep.Opcode {
	case rail.OpContribution:
		var c lang.ChargeRésultatAppel
		if err := json.Unmarshal(rep.Payload, &c); err != nil {
			return res, fmt.Errorf("trame CONTRIBUTION illisible : %w", err)
		}
		res.Status = c.Status
		res.Result = c.Result
		switch c.Status {
		case lang.AppelRéussi:
			e.Etat = etatRésolu
		case lang.AppelInconnu:
			e.Statut = lang.AppelInconnu
			return res, nil // issue non terminale : reste EMIS, à reprendre
		default:
			e.Etat = etatÉchec
			e.Detail = "statut " + c.Status
		}
		return res, s.journal.transition(e)
	case rail.OpEchec:
		var c lang.ChargeErreurAppel
		if err := json.Unmarshal(rep.Payload, &c); err != nil {
			return res, fmt.Errorf("trame ECHEC illisible : %w", err)
		}
		res.Status = lang.AppelÉchoué
		res.Code = c.Code
		e.Etat = etatÉchec
		e.Detail = "code " + c.Code
		return res, s.journal.transition(e)
	default:
		return res, fmt.Errorf("opcode retour inattendu %d", rep.Opcode)
	}
}

// Reprendre : rejoue les entrées non terminales (RESERVE ou EMIS) au
// démarrage ou à la demande. Chaque rejeu porte la même charge exacte
// (même clé, même empreinte) : le service ne ré-exécute jamais, il rend
// l'état enregistré. UNKNOWN au-delà de l'échéance -> INCERTAIN (terminal
// explicite, l'arbitrage appartient à l'application, jamais au SDK).
func (s *Session) Reprendre() ([]RésultatAppel, error) {
	issues := []RésultatAppel{}
	for _, e := range s.journal.toutes() {
		if e.terminal() {
			continue
		}
		var charge lang.ChargeAppel
		if len(e.Charge) == 0 {
			return issues, fmt.Errorf("%w : entrée %s sans charge conservée", ErrJournalInvalide, e.RequestID)
		}
		if err := json.Unmarshal(e.Charge, &charge); err != nil {
			return issues, fmt.Errorf("%w : charge illisible pour %s : %v", ErrJournalInvalide, e.RequestID, err)
		}
		res, err := s.émettre(e, charge)
		if err != nil {
			if _, ok := err.(*ErreurIncertaine); ok {
				// Transport coupé : différé, l'entrée reste en place.
				continue
			}
			return issues, err
		}
		if res.Status == lang.AppelInconnu && s.échéanceDépassée(e) {
			e.Etat = etatIncertain
			e.Statut = lang.AppelInconnu
			if err := s.journal.transition(e); err != nil {
				return issues, err
			}
			res.Status = etatIncertain
		}
		issues = append(issues, res)
	}
	if err := s.journal.purger(); err != nil {
		return issues, err
	}
	return issues, nil
}

// échéanceDépassée : deadline locale de la charge contre l'horloge locale.
func (s *Session) échéanceDépassée(e *entreeAppel) bool {
	if e.DeadlineAt == "" {
		return false
	}
	d, err := time.Parse(time.RFC3339, e.DeadlineAt)
	if err != nil {
		return true // échéance illisible : traitée comme dépassée (fail-closed)
	}
	return time.Now().UTC().After(d)
}

// EnAttente : request_id des entrées non terminales.
func (s *Session) EnAttente() []string {
	var ids []string
	for _, e := range s.journal.toutes() {
		if !e.terminal() {
			ids = append(ids, e.RequestID)
		}
	}
	return ids
}

// Fermer : ferme le raccord, le journal, libère le verrou.
func (s *Session) Fermer() {
	s.Raccord.Fermer()
	s.journal.fermer()
	s.verrou.liberer()
}
