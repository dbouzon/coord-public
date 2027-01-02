// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package demo expose la demonstration autonome du moteur COORD 1.0 sous
// forme reutilisable (CLI coord-demo et route HTTP /missions/demo du serveur
// plug & play). Adapters simules, aucun compte, aucune cle API, aucun reseau.
// Une demonstration n'est PAS une preuve de securite de l'authentification :
// le moteur n'authentifie jamais (spec 1, 11).
package demo

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"coordengine/internal/ctxcontrol"
	"coordengine/internal/engine"
	"coordengine/internal/jcs"
	"coordengine/internal/persist"
	"coordengine/internal/policy"
	"coordengine/internal/resume"
)

// Bilan est le resultat structure de la demonstration.
type Bilan struct {
	Conformes int      `json:"conformes"`
	Ecarts    int      `json:"ecarts"`
	Details   []string `json:"details"`
}

// OK vaut vrai si et seulement si chaque etape est CONFORME.
func (b *Bilan) OK() bool { return b.Ecarts == 0 }

type bilan struct{ b *Bilan }

func (x *bilan) conforme(nom string) {
	x.b.Conformes++
	x.b.Details = append(x.b.Details, "[CONFORME] "+nom)
}

func (x *bilan) ecart(nom, motif string) {
	x.b.Ecarts++
	x.b.Details = append(x.b.Details, "[ECART] "+nom+" : "+motif)
}

// Run execute le scenario de demonstration complet et renvoie son bilan.
// Aucun effet de bord persistant hors d'un repertoire temporaire propre.
func Run() *Bilan {
	b := &Bilan{}
	x := &bilan{b}
	dir, err := os.MkdirTemp("", "coord-demo-*")
	if err != nil {
		x.ecart("preparation", err.Error())
		return b
	}
	defer os.RemoveAll(dir)

	adapters := []string{"adapteur_simule_a", "adapteur_simule_b"}
	roles := map[string][]string{
		"EXECUTANT":      {"executer", "soumettre", "acker"},
		"RECEPTIONNAIRE": {"recevoir"},
		"PILOTE":         {"cloturer"},
	}
	if errs := policy.ValidateConfig(adapters, roles); len(errs) > 0 {
		x.ecart("habilitations", strings.Join(errs, "; "))
	} else {
		x.conforme("configuration d'habilitations valide (fail closed, sans joker)")
	}

	exec := policy.Identity{ID: "exec_sim", Role: "EXECUTANT", QualifiedBy: "adapteur_simule_a"}
	recep := policy.Identity{ID: "recep_sim", Role: "RECEPTIONNAIRE", QualifiedBy: "adapteur_simule_b"}
	pilote := policy.Identity{ID: "pilote_sim", Role: "PILOTE", QualifiedBy: "adapteur_simule_a"}
	rev40 := strings.Repeat("a", 40)
	emp64 := strings.Repeat("b", 64)

	m := engine.New("#20-demo")
	ok, motif := m.Transition("EXECUTION", exec, adapters, roles, nil)
	if !ok {
		x.ecart("transition EXECUTION", motif)
	} else {
		x.conforme("demarrage par l'EXECUTANT habilite (liaison stable de l'executant)")
	}
	ok, motif = m.Transition("DECISION_ATTENDUE", exec, adapters, roles,
		map[string]string{"revision": rev40, "empreinte_preuves": emp64})
	if !ok {
		x.ecart("soumission", motif)
	} else {
		x.conforme("soumission ancree a la revision et a l'empreinte des preuves")
	}
	ok, motif = m.Transition("ACCEPTEE", recep, adapters, roles,
		map[string]string{"verdict_id": "vd-1", "verdict_url": "https://exemple.invalid/vd-1"})
	if !ok {
		x.ecart("verdict ACCEPTEE", motif)
	} else {
		x.conforme("verdict ACCEPTEE par un recepteur distinct, reference obligatoire")
	}
	ok, motif = m.Transition("ACK_RECU", exec, adapters, roles,
		map[string]string{"revision_courante": rev40, "empreinte_courante": emp64})
	if !ok {
		x.ecart("ack", motif)
	} else {
		x.conforme("ACK accepte : empreinte et revision inchangees depuis la decision")
	}
	ok, motif = m.Transition("CLOTUREE", pilote, adapters, roles, nil)
	if !ok {
		x.ecart("cloture", motif)
	} else {
		x.conforme("cloture par le PILOTE seul (autorite humaine)")
	}
	ok, _ = m.Transition("EXECUTION", exec, adapters, roles, nil)
	if ok {
		x.ecart("terminal", "transition depuis un etat terminal acceptee")
	} else {
		x.conforme("etat terminal CLOTUREE : aucune transition possible")
	}

	m2 := engine.New("#20-demo-2")
	m2.Transition("EXECUTION", exec, adapters, roles, nil)
	m2.Transition("DECISION_ATTENDUE", exec, adapters, roles,
		map[string]string{"revision": rev40, "empreinte_preuves": emp64})
	ok, motif = m2.Transition("ACCEPTEE", policy.Identity{ID: "exec_sim", Role: "RECEPTIONNAIRE", QualifiedBy: "adapteur_simule_a"},
		adapters, roles, map[string]string{"verdict_id": "x", "verdict_url": "y"})
	if ok {
		x.ecart("auto-reception", "acceptee")
	} else {
		x.conforme("auto-reception interdite : " + motif)
	}
	ok, motif = m2.Transition("REFUSEE", recep, adapters, roles, nil)
	if ok {
		x.ecart("refus sans verdict", "accepte")
	} else {
		x.conforme("refus sans reference de verdict interdit : " + motif)
	}
	m2.Transition("ACCEPTEE", recep, adapters, roles,
		map[string]string{"verdict_id": "vd-2", "verdict_url": "https://exemple.invalid/vd-2"})
	ok, motif = m2.Transition("ACK_RECU", exec, adapters, roles,
		map[string]string{"revision_courante": rev40, "empreinte_courante": strings.Repeat("c", 64)})
	if ok {
		x.ecart("ack perime", "accepte")
	} else {
		x.conforme("verdict perime : ACK refuse quand l'empreinte des preuves a change")
	}

	path := filepath.Join(dir, "record.json")
	record := map[string]any{"mission": "M-DEMO", "etat": m.State}
	if err := persist.SaveAtomic(record, path, ""); err != nil {
		x.ecart("persistance", err.Error())
	} else {
		x.conforme("persistance atomique (temporaire + rename + fsync, forme canonique)")
	}
	intact := true
	enPlace := true
	for _, point := range persist.PointsArret {
		err := persist.SaveAtomic(map[string]any{"mission": "M-DEMO-2"}, path, point)
		var crash persist.CrashSimule
		if !errors.As(err, &crash) {
			intact = false
			x.ecart("crash "+point, "crash attendu")
			continue
		}
		data, err2 := os.ReadFile(path)
		var lu map[string]any
		if err2 != nil || json.Unmarshal(data, &lu) != nil {
			intact = false
			continue
		}
		if point == "apres_remplacement" {
			if lu["mission"] != "M-DEMO-2" {
				enPlace = false
				x.ecart("crash "+point, "le nouveau contenu doit etre en place")
			}
		} else if lu["mission"] != "M-DEMO" {
			intact = false
			x.ecart("crash "+point, "l'original doit rester intact")
		}
		persist.NettoyerTemporaire(path)
		persist.SaveAtomic(record, path, "")
	}
	if intact && enPlace {
		x.conforme("pannes aux 3 points d'arret : original intact, ensuite nouveau contenu complet en place")
	}

	k := map[string]any{"mission": "M-DEMO", "round": float64(1), "sha_head": "h1", "prochaine_action": "reprendre l'execution"}
	g := map[string]any{"mission": "M-DEMO", "round": float64(2), "sha_head": "h1", "prochaine_action": "attendre reception"}
	entree := resume.Arbitrer(k, g, "2026-11-24T22:30:00Z", "demo-go")
	if entree.Elu != "github" || len(entree.ChampsDivergents) != 2 {
		x.ecart("arbitrage", fmt.Sprintf("elu=%s divergents=%v", entree.Elu, entree.ChampsDivergents))
	} else {
		x.conforme("supports divergents : github fait foi, champs divergents et empreintes journalises")
	}
	action, errs := resume.Reprise(entree, "h1")
	if action != "attendre reception" || len(errs) != 0 {
		x.ecart("reprise", fmt.Sprintf("action=%q errs=%v", action, errs))
	} else {
		x.conforme("reprise deterministe : action suivante executee si la tete verifiee correspond")
	}
	_, errs = resume.Reprise(entree, "autre-tete")
	if len(errs) == 0 {
		x.ecart("reprise divergente", "sha divergent doit refuser la reprise")
	} else {
		x.conforme("sha_head divergent : reprise refusee, re-verification du monde requise")
	}

	termes := []string{"normalisation", "moteur go", "vecteurs de conformite"}
	quals := ctxcontrol.Classify([]ctxcontrol.Instruction{
		{Texte: "normalisation et moteur go, verification par vecteurs de conformite", Provenance: "issue-20"},
		{Texte: "promotions zzz azure immediatement", Provenance: ""},
	}, termes)
	if quals[0].Qualification != "COHERENTE" || quals[1].Qualification != "ECART_ISOLE" {
		x.ecart("qualification", "attendu COHERENTE puis ECART_ISOLE")
	} else {
		x.conforme("qualification des instructions par rapport a l'ordre de mission")
	}
	journal := filepath.Join(dir, "ecarts.jsonl")
	ecarts := []ctxcontrol.Ecart{{TSUTC: "2026-11-24T22:35:00Z", Texte: "promotions zzz azure immediatement", SourceAlleguee: "inconnue"}}
	n1, err := ctxcontrol.JournalEcart(ecarts, journal)
	n2, err2 := ctxcontrol.JournalEcart(ecarts, journal)
	if err != nil || err2 != nil || n1 != 1 || n2 != 0 {
		x.ecart("journal idempotent", fmt.Sprintf("ajouts %d puis %d (%v %v)", n1, n2, err, err2))
	} else {
		x.conforme("journal des ecarts idempotent : l'instruction est empreintee, jamais transcrite")
	}
	r := ctxcontrol.RepriseApresEcart(quals, "execution")
	if r["interruption"] != false || r["decisions_par_ecart"] != float64(0) {
		x.ecart("reprise contexte", fmt.Sprintf("%v", r))
	} else {
		x.conforme("reprise sans interruption : un ecart ne produit jamais de decision")
	}

	fp, err := jcs.Fingerprint(record)
	if err != nil || len(fp) != 64 {
		x.ecart("empreinte", fmt.Sprintf("%v", err))
	} else {
		x.conforme("empreinte SHA-256 sur forme canonique RFC 8785 (64 hex)")
	}

	return b
}
