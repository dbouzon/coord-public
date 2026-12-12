// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

package pont

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

func maintenantISO() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// Boucle function calling (amendement v0.2-bis) : le noyau poste au rail
// coord.llm.v1 {model, messages, tools} ; la réponse peut contenir des
// tool_calls ; le noyau les exécute (LECTURE SEULE), journalise, renvoie les
// résultats et boucle jusqu'à la réponse finale. Garde-fous par échange :
//   - plafond global d'appels de tools (erreurs comprises) ; atteint = tour
//     final SANS tools pour forcer la conclusion ;
//   - anti-boucle : 3 échecs consécutifs identiques (outil + arguments) =
//     outil désactivé pour le reste de l'échange ;
//   - un seul essai par demande : aucune relance automatique.

type toolCallAPI struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type reponseRail struct {
	Choices []struct {
		Message struct {
			Role      string        `json:"role"`
			Content   string        `json:"content"`
			ToolCalls []toolCallAPI `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Error struct {
		Message string `json:"message"`
	} `json:"error"`
}

// Echanger : un tour utilisateur complet (message -> réponse finale).
// Retourne le texte final du modèle et journalise chaque appel de tool.
func (n *Noyau) Echanger(s *Session, texte string) (string, error) {
	s.messages = append(s.messages, map[string]any{"role": "user", "content": Expurger(texte)})

	appels := 0
	sansTools := false // plafond atteint : dernier tour sans tools
	desactives := map[string]bool{}
	echecs := map[string]int{}

	for tour := 0; tour < n.cfg.MaxAppelsParTour+3; tour++ { // garde dure anti-boucle
		corps, err := n.construireCorps(s, sansTools)
		if err != nil {
			return "", err
		}
		rep, err := n.appelerRail(corps)
		if err != nil {
			return "", err
		}
		if len(rep.Choices) == 0 {
			if rep.Error.Message != "" {
				return "", fmt.Errorf("rail : %s", rep.Error.Message)
			}
			return "", fmt.Errorf("rail : réponse sans choix")
		}
		msg := rep.Choices[0].Message
		tcs := msg.ToolCalls
		if sansTools {
			tcs = nil // le modèle ne peut plus demander de tools
		}
		if len(tcs) == 0 {
			contenu := msg.Content
			if strings.TrimSpace(contenu) == "" {
				// Rail non conforme (réponse vide) : conclusion de repli
				// plutôt qu'un échec brutal, l'échange reste vérifiable
				// par le journal (plafond/erreurs y sont tracés).
				contenu = "(le modèle n'a pas fourni de conclusion exploitable ; consulter le journal de la mission)"
			}
			s.messages = append(s.messages, map[string]any{
				"role":    "assistant",
				"content": contenu,
			})
			n.journaliserEchange(s, texte, contenu)
			return contenu, nil
		}

		// message assistant avec tool_calls (rejouable tel quel vers le rail)
		assistant := map[string]any{"role": "assistant", "content": msg.Content}
		var tcsAPI []map[string]any
		for _, tc := range tcs {
			tcsAPI = append(tcsAPI, map[string]any{
				"id":   tc.ID,
				"type": "function",
				"function": map[string]any{
					"name":      tc.Function.Name,
					"arguments": string(tc.Function.Arguments),
				},
			})
		}
		assistant["tool_calls"] = tcsAPI
		s.messages = append(s.messages, assistant)

		for _, tc := range tcs {
			appels++
			if appels > n.cfg.MaxAppelsParTour {
				s.Journaliser(EntreeJournal{Outil: tc.Function.Name, Arguments: tc.Function.Arguments, Statut: "PLAFOND"})
				sansTools = true
				continue
			}
			nom := tc.Function.Name
			outil, ok := n.outils[nom]
			if !ok {
				s.messages = append(s.messages, map[string]any{
					"role": "tool", "tool_call_id": tc.ID,
					"content": "ERREUR : outil inconnu " + nom + ".",
				})
				continue
			}
			if desactives[nom] {
				s.messages = append(s.messages, map[string]any{
					"role": "tool", "tool_call_id": tc.ID,
					"content": "ERREUR : outil " + nom + " désactivé pour le reste du tour (échecs répétés). Poursuis sans cet accès ou conclus NON_VERIFIABLE sur ce point.",
				})
				s.Journaliser(EntreeJournal{Outil: nom, Arguments: tc.Function.Arguments, Statut: "DESACTIVE"})
				continue
			}
			args, err := DecoderArguments(tc.Function.Arguments)
			if err != nil {
				s.messages = append(s.messages, map[string]any{
					"role": "tool", "tool_call_id": tc.ID,
					"content": "ERREUR : " + err.Error(),
				})
				continue
			}
			resultat, err := outil.Fonction(s, args)
			if err != nil {
				resultat = "ERREUR : " + err.Error()
				cle := nom + "|" + string(args)
				echecs[cle]++
				if echecs[cle] >= NbEchecsDesactivation {
					desactives[nom] = true
					resultat += "\n(note : outil " + nom + " désactivé pour le reste du tour après 3 échecs consécutifs)"
				}
				s.Journaliser(EntreeJournal{Outil: nom, Arguments: args, SHA256: SHA256Texte(resultat), Octets: len(resultat), Statut: "ERREUR"})
			} else {
				s.Journaliser(EntreeJournal{Outil: nom, Arguments: args, SHA256: SHA256Texte(resultat), Octets: len(resultat), Statut: "OK"})
			}
			s.messages = append(s.messages, map[string]any{
				"role": "tool", "tool_call_id": tc.ID,
				"content": resultat,
			})
		}
	}
	return "", fmt.Errorf("échange anormal : boucle interrompue par la garde dure (%d tours)", n.cfg.MaxAppelsParTour+3)
}

// construireCorps : {model, messages, tools} pour le rail. Historique sérialisé
// tel quel (les messages tool/tool_calls rejoués fidèlement).
func (n *Noyau) construireCorps(s *Session, sansTools bool) ([]byte, error) {
	corps := map[string]any{
		"model":    n.cfg.Modele,
		"messages": s.messages,
	}
	if !sansTools {
		var tools []map[string]any
		for _, nom := range n.NomsOutils() {
			o := n.outils[nom]
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        o.Nom,
					"description": o.Description,
					"parameters":  o.Parametres,
				},
			})
		}
		if len(tools) > 0 {
			corps["tools"] = tools
		}
	}
	b, err := json.Marshal(corps)
	if err != nil {
		return nil, err
	}
	return b, nil
}

func (n *Noyau) appelerRail(corps []byte) (reponseRail, error) {
	ctx, cancel := context.WithTimeout(context.Background(), n.cfg.TimeoutRail)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.cfg.RailURL, bytes.NewReader(corps))
	if err != nil {
		return reponseRail{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+n.cfg.Jeton)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return reponseRail{}, fmt.Errorf("rail injoignable : %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return reponseRail{}, err
	}
	var r reponseRail
	if err := json.Unmarshal(data, &r); err != nil {
		return reponseRail{}, fmt.Errorf("réponse rail non JSON (statut %d)", resp.StatusCode)
	}
	return r, nil
}

// journaliserEchange : trace conversationnelle (mission, question, réponse).
func (n *Noyau) journaliserEchange(s *Session, question, reponse string) {
	type echange struct {
		Horodatage string `json:"horodatage"`
		Mission    string `json:"mission"`
		Role       string `json:"role"`
		Contenu    string `json:"contenu"`
	}
	f, err := os.OpenFile(s.HistoriqueFichier(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return // best-effort
	}
	defer f.Close()
	for _, e := range []echange{
		{Horodatage: maintenantISO(), Mission: s.ID, Role: "user", Contenu: Expurger(question)},
		{Horodatage: maintenantISO(), Mission: s.ID, Role: "assistant", Contenu: Expurger(reponse)},
	} {
		ligne, err := json.Marshal(e)
		if err != nil {
			continue
		}
		f.Write(append(ligne, '\n'))
	}
}
