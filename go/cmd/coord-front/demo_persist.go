// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Persistance démo (directive pilote du 01/12/2026) : Coord se
// souvient des missions et des échanges du chat. Chaque projet est
// sauvegardé sur disque (état + fil du chat + journal) et rechargé
// après un redémarrage ou à l'ouverture d'une mission — plus d'écran
// vide quand on passe d'une mission à l'autre.
//
// Fix hermétique 01/12/2026 : le dossier de persistance vient de la
// gateway (dérivé du répertoire de config, surchargeable par
// "dossier_persist") au lieu d'une constante /srv/coord en dur — les
// tests n'écrivent plus dans le dossier de production, même lancés en
// root. Chaque fichier enregistre le compte qui l'a écrit ; au
// rechargement le compte doit correspondre. Les fichiers legacy sans
// champ compte restent lisibles à l'identique (vraies missions).
package main

import (
	"encoding/json"
	"os"
	"path/filepath"
)

type persistDemo struct {
	Sub     string           `json:"sub"`
	Compte  string           `json:"compte,omitempty"`
	Projet  *projetDemo      `json:"projet"`
	Fil     []chatMsgDemo    `json:"fil,omitempty"`
	Journal []map[string]any `json:"journal,omitempty"`
}

func idPersistValable(id string) bool {
	r := []rune(id)
	if len(r) == 0 || len(r) > 100 {
		return false
	}
	// Nom libre (directive pilote 01/12/2026) : tout sauf séparateur
	// de chemin et caractère de contrôle (sert de nom de fichier).
	for _, c := range r {
		if c == '/' || c == '\\' || c < 32 {
			return false
		}
	}
	return true
}

// sauverProjetPersist écrit l'état complet du projet (chat inclus).
// Fail-open : une erreur d'écriture n'interrompt jamais le parcours.
func (m *moteurDemo) sauverProjetPersist(p *projetDemo) {
	if p == nil || !idPersistValable(p.ID) {
		return
	}
	_ = os.MkdirAll(m.gw.dossierPersist, 0750)
	var b []byte
	var err error
	m.majEtat(func() {
		donnees := persistDemo{Sub: p.SubClient, Compte: m.nomCompte, Projet: p, Fil: p.chatFil, Journal: p.journal}
		b, err = json.Marshal(donnees)
	})
	if err != nil {
		return
	}
	tmp := filepath.Join(m.gw.dossierPersist, p.ID+".tmp")
	if err := os.WriteFile(tmp, b, 0640); err != nil {
		return
	}
	_ = os.Rename(tmp, filepath.Join(m.gw.dossierPersist, p.ID+".json"))
}

// supprimerProjetPersist (pilote 01/12/2026, tour 9) : retire la
// sauvegarde disque d'un projet supprimé. Fail-open silencieux.
func (m *moteurDemo) supprimerProjetPersist(id string) {
	if !idPersistValable(id) {
		return
	}
	_ = os.Remove(filepath.Join(m.gw.dossierPersist, id+".json"))
	_ = os.Remove(filepath.Join(m.gw.dossierPersist, id+".tmp"))
	// M-COORD-DEBAT-03 : le PDF source residuel part aussi.
	_ = os.Remove(filepath.Join(m.gw.dossierPersist, dossierSourcesPDF, id+".pdf"))
}

// chargerProjetPersist recharge un projet depuis le disque (nil si
// absent, appartenant à un autre client ou à un autre compte).
func (m *moteurDemo) chargerProjetPersist(id, sub string) *projetDemo {
	if !idPersistValable(id) {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(m.gw.dossierPersist, id+".json"))
	if err != nil {
		return nil
	}
	var d persistDemo
	if err := json.Unmarshal(b, &d); err != nil || d.Projet == nil || d.Sub != sub {
		return nil
	}
	if d.Compte != "" && d.Compte != m.nomCompte {
		return nil
	}
	p := d.Projet
	p.SubClient = d.Sub
	p.chatFil = d.Fil
	p.journal = d.Journal
	/* M-COORD-ATELIER-DIRECT-02 (pilote 06/12) : un débat rechargé du
	 * disque alors qu'AUCUN handler ne le joue dans CE process
	 * (redémarrage du serveur pendant un débat) est un orphelin : plus
	 * rien n'arrivera jamais et la mission resterait EN_COURS à vie,
	 * front figé dessus. L'instantané d'avancement fait foi : présent
	 * = débat réellement en jeu ; absent = orphelin. Fail-closed sur
	 * l'argent : aucune relance d'IA automatique — pour les types
	 * chat et atelier le débat passe INTERROMPU, reprisable d'un
	 * clic (mode reprise, M-COORD-DEBAT-REPRISE-01) ; pour les
	 * autres types il passe TERMINE. */
	if p.Chat != nil && p.Chat.Debat == debatEnCours && !m.occupe(p.SubClient, p.ID) {
		if p.Type == "chat" || p.Type == "atelier" {
			p.Chat.Debat = debatInterrompu
			if p.Atelier != nil && p.Atelier.Etat == "EN_COURS" {
				p.Atelier.Etat = "INTERROMPU"
			}
			m.appendChat(p, chatRoleSysteme, "",
				"Débat interrompu par un redémarrage du serveur : les posts déjà reçus sont conservés ; reprenez-le depuis la mission quand vous le voulez (aucun appel d'IA n'est relancé automatiquement).", "RECU")
		} else {
			p.Chat.Debat = debatTermine
			if p.Atelier != nil && p.Atelier.Etat == "EN_COURS" {
				p.Atelier.Etat = "TERMINE"
			}
			m.appendChat(p, chatRoleSysteme, "",
				"Débat interrompu par un redémarrage du serveur : les posts déjà reçus sont conservés ; relance éventuelle à la main du pilote, aucun appel d'IA n'est relancé automatiquement.", "RECU")
		}
	}
	return p
}
