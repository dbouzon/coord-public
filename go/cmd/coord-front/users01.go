// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0004-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-USERS-01 (spec v0.2 FIGÉE du 09/12/2026) : rôles, journal des
// connexions, quota démo, historique utilisateur et fermeture de la
// page Missions aux simples utilisateurs.
//
// Frontières (spec §2, §8) :
//   - gestionnaire unique : denis.bouzon@anhydra.fr, rôle en base
//     clients fixé par le pilote (console/root), jamais par une IA ;
//   - SEC-01 : aucune création de compte, promotion de rôle ou
//     réinitialisation de quota par une IA : les endpoints admin
//     exigent le rôle gestionnaire, fail-closed ;
//   - la page Missions (routes /api/projets hors compte démo) est
//     fermée au rôle utilisateur : 403 ROLE_INSUFFISANT ;
//   - le quota démo (20 essais, page Démo uniquement) est décompté
//     côté serveur, atomiquement, uniquement sur création démo.
package main

import (
	"net/http"
	"strings"
	"time"

	"coordengine/internal/clients"
)

// roleSub : rôle de la session, fail-closed sur utilisateur (jamais
// gestionnaire par défaut ; spec §2).
func (g *gateway) roleSub(sub string) string {
	if g.baseClients == nil || strings.TrimSpace(sub) == "" {
		return clients.RoleUtilisateur
	}
	role, err := g.baseClients.Role(sub)
	if err != nil {
		return clients.RoleUtilisateur
	}
	return role
}

// estGestionnaire : vrai uniquement pour le rôle gestionnaire en base.
func (g *gateway) estGestionnaire(sub string) bool {
	return g.roleSub(sub) == clients.RoleGestionnaire
}

// journaliserSucces : connexion réussie (lien magique, OAuth) ;
// debut = maintenant. L'email est masqué DANS le paquet clients.
func (g *gateway) journaliserSucces(sub, email, ip string) {
	if g.baseClients == nil || sub == "" {
		return
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)
	role, _ := g.baseClients.Role(sub)
	_ = g.baseClients.JournaliserConnexion(clients.EntreeConnexion{
		Moment: maintenant, Sub: sub, EmailMasque: email, Role: role,
		IP: ip, Resultat: "SUCCES", DebutSession: maintenant,
	})
	// Purge paresseuse (> 6 mois) à chaque connexion (spec §3, §4).
	_ = g.baseClients.PurgerUtilisateurs(183 * 24 * time.Hour)
}

// journaliserFin : déconnexion volontaire ou expiration par inactivité,
// avec heure de fin et durée calculée depuis la dernière ouverture
// journalisée de la session (spec §4, §5, point mineur Gemini : la
// distinction volontaire/expiration est explicite dans resultat).
func (g *gateway) journaliserFin(sub, resultat string) {
	if g.baseClients == nil || sub == "" {
		return
	}
	fin := time.Now().UTC()
	debut := ""
	if entrees, err := g.baseClients.JournalConnexions(1000); err == nil {
		for _, e := range entrees {
			if e.Sub == sub && e.Resultat == "SUCCES" {
				debut = e.DebutSession
				break
			}
		}
	}
	duree := int64(0)
	if t, err := time.Parse(time.RFC3339, debut); err == nil {
		duree = int64(fin.Sub(t).Seconds())
	}
	role, _ := g.baseClients.Role(sub)
	_ = g.baseClients.JournaliserConnexion(clients.EntreeConnexion{
		Moment: fin.Format(time.RFC3339), Sub: sub, Role: role,
		Resultat: resultat, FinSession: fin.Format(time.RFC3339),
		DureeSecondes: duree,
	})
}

func (g *gateway) journaliserDeconnexion(sub string) {
	g.journaliserFin(sub, "DECONNEXION")
}

func (g *gateway) journaliserExpiration(sub string) {
	g.journaliserFin(sub, "EXPIRATION_INACTIVITE")
}

// apiUtilisateurHistorique : « Mon historique » — lecture limitée à
// SON PROPRE sub, jamais celui d'autrui (spec §3).
func (g *gateway) apiUtilisateurHistorique(w http.ResponseWriter, r *http.Request) {
	if _, ok := g.compteSession(w, r); !ok {
		return
	}
	sub := g.subSession(r)
	if g.baseClients == nil || sub == "" {
		repondreErreur(w, http.StatusForbidden, "HISTORIQUE_INDISPONIBLE",
			"historique requis : connexion utilisateur")
		return
	}
	sessions, essais, err := g.baseClients.HistoriqueUtilisateur(sub, 100)
	if err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	repondreJSON(w, http.StatusOK, map[string]any{
		"sessions":    sessions,
		"essais_demo": essais,
	})
}

// apiConsoleJournal : consultation du journal des connexions —
// gestionnaire uniquement (spec §4, arbitrage Q2 : gestionnaire, root
// et MCP ; root/MCP lisent la base directement sur le VPS).
func (g *gateway) apiConsoleJournal(w http.ResponseWriter, r *http.Request) {
	c, ok := g.compteSession(w, r)
	if !ok {
		return
	}
	sub := g.subSession(r)
	if !g.estGestionnaire(sub) {
		repondreErreur(w, http.StatusForbidden, "ROLE_INSUFFISANT",
			"journal des connexions : rôle gestionnaire requis")
		return
	}
	_ = c
	if g.baseClients == nil {
		repondreErreur(w, http.StatusServiceUnavailable, "BASE_ABSENTE",
			"base clients non configurée")
		return
	}
	entries, err := g.baseClients.JournalConnexions(200)
	if err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	repondreJSON(w, http.StatusOK, map[string]any{"journal": entries})
}

// apiConsoleQuotaDemo : provision/réinitialisation du quota démo —
// gestionnaire uniquement (spec §6, arbitrage Q3). Aucune IA n'appelle
// cet endpoint : l'action vient du pilote authentifié gestionnaire.
func (g *gateway) apiConsoleQuotaDemo(w http.ResponseWriter, r *http.Request) {
	if _, ok := g.compteSession(w, r); !ok {
		return
	}
	if !g.estGestionnaire(g.subSession(r)) {
		repondreErreur(w, http.StatusForbidden, "ROLE_INSUFFISANT",
			"quota démo : rôle gestionnaire requis")
		return
	}
	if g.baseClients == nil {
		repondreErreur(w, http.StatusServiceUnavailable, "BASE_ABSENTE",
			"base clients non configurée")
		return
	}
	var req struct {
		Sub    string `json:"sub"`
		Action string `json:"action"` // provisionner | reinitialiser
		Cible  int    `json:"cible"`  // 0..20 (provisionner)
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	req.Sub = strings.TrimSpace(req.Sub)
	if req.Sub == "" {
		repondreErreur(w, http.StatusBadRequest, "SUB_INVALIDE", "sub requis")
		return
	}
	switch req.Action {
	case "provisionner":
		if req.Cible <= 0 {
			req.Cible = clients.CibleQuotaDemoDef
		}
		if err := g.baseClients.ProvisionnerQuotaDemo(req.Sub, req.Cible); err != nil {
			repondreErreur(w, http.StatusBadRequest, "CIBLE_REFUSEE", err.Error())
			return
		}
	case "reinitialiser":
		if err := g.baseClients.ReinitialiserQuotaDemo(req.Sub); err != nil {
			repondreErreur(w, http.StatusConflict, "QUOTA_ABSENT", err.Error())
			return
		}
	default:
		repondreErreur(w, http.StatusBadRequest, "ACTION_INCONNUE",
			"action requise : provisionner | reinitialiser")
		return
	}
	n, cible, _ := g.baseClients.EtatQuotaDemo(req.Sub)
	repondreJSON(w, http.StatusOK, map[string]any{
		"sub": req.Sub, "consomme": n, "cible": cible,
	})
}
