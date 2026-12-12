// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0004-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Session navigateur v3 (M-COORD-AUTH-01 puis M-COORD-USERS-01) : cookie
// HttpOnly + Secure + SameSite=Strict, signé HMAC (secret par
// configuration, jamais dans le dépôt). Le cookie porte
// "compte|sub|horodatage" : les tokens pilote et les refresh tokens Drive
// restent côté serveur.
//
// M-COORD-USERS-01 (spec v0.2 FIGÉE, §5) : VERROU D'INACTIVITÉ de
// 10 minutes, évalué PAR LE SERVEUR à chaque requête (le front n'est
// qu'une commodité). Toute requête valide repousse l'échéance de
// 10 minutes (TTL glissant) ; le plafond de 7 jours du cookie est
// conservé. L'expiration par inactivité renvoie 401 SESSION_EXPIREE
// et se journalise (résultat EXPIRATION_INACTIVITE). Le gestionnaire
// est soumis à la même règle : aucune exception (arbitrage Q4).
package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	cookieSession = "coord_session"
	nomCookieHMAC = "coord-front-session-v3"
	// dureeInactiviteDef : 10 minutes sans action (spec §5, Q4).
	dureeInactiviteDef = 10
	dureeInactiviteMax = 120
)

// signerSession : "compte|sub|horodatage.mac". L'horodatage (secondes
// Unix, UTC) ancre le verrou d'inactivité : sans lui, un cookie copié
// ne pourrait jamais expirer par inactivité.
func signerSession(secret, nom, sub, horodatage string) string {
	charge := nom + "|" + sub + "|" + horodatage
	mac := hmac.New(sha256.New, []byte(secret+nomCookieHMAC))
	mac.Write([]byte(charge))
	return charge + "." + hex.EncodeToString(mac.Sum(nil))
}

// verifierSession : comparaison à temps constant sur la valeur
// complète. Renvoie le compte, le sub et l'horodatage de dernière
// activité ("" en connexion manuelle pour le sub).
func verifierSession(secret, valeur string) (nom, sub, horodatage string, ok bool) {
	i := strings.LastIndexByte(valeur, '.')
	if i <= 0 {
		return "", "", "", false
	}
	charge := valeur[:i]
	sep := strings.LastIndexByte(charge, '|')
	if sep < 0 {
		return "", "", "", false
	}
	sep2 := strings.LastIndexByte(charge[:sep], '|')
	if sep2 < 0 {
		return "", "", "", false
	}
	nom = charge[:sep2]
	sub = charge[sep2+1 : sep]
	horodatage = charge[sep+1:]
	if _, err := strconv.ParseInt(horodatage, 10, 64); err != nil {
		return "", "", "", false
	}
	attendu := signerSession(secret, nom, sub, horodatage)
	if subtle.ConstantTimeCompare([]byte(valeur), []byte(attendu)) != 1 {
		return "", "", "", false
	}
	return nom, sub, horodatage, true
}

// secretAleatoire : repli si la configuration n'en fournit pas (chaque
// démarrage invalide alors les sessions précédentes, ce qui reste sûr).
func secretAleatoire() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("source aléatoire indisponible : " + err.Error())
	}
	return hex.EncodeToString(b)
}

// dureeInactivite : fenêtre sans action avant expiration (secondes).
// Fail-closed : valeur absente ou absurde → 10 minutes (jamais 0,
// jamais au-delà de 120 minutes).
func (g *gateway) dureeInactivite() time.Duration {
	min := g.cfg.InactiviteMin
	if min <= 0 || min > dureeInactiviteMax {
		min = dureeInactiviteDef
	}
	return time.Duration(min) * time.Minute
}

// poserCookieSession : session glissante, inactivité 10 min (verrou
// court M-COORD-USERS-01) sous le plafond de 7 jours du cookie.
func (g *gateway) poserCookieSession(w http.ResponseWriter, nom, sub string) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieSession,
		Value:    signerSession(g.cfg.SecretSession, nom, sub, strconv.FormatInt(time.Now().Unix(), 10)),
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int((7 * 24 * time.Hour).Seconds()),
	})
}

// compteSession : middleware. Renvoie le compte authentifié ou écrit
// le 401. LE SERVEUR EST JUGE : plus de 10 minutes (configurable) sans
// requête valide → 401 SESSION_EXPIREE, journalisé
// EXPIRATION_INACTIVITE ; sinon le cookie est repoussé (TTL glissant).
func (g *gateway) compteSession(w http.ResponseWriter, r *http.Request) (compteConf, bool) {
	cookie, err := r.Cookie(cookieSession)
	if err != nil || cookie.Value == "" {
		repondreErreur(w, http.StatusUnauthorized, "AUTH_REFUSEE",
			"session absente : connectez-vous")
		return compteConf{}, false
	}
	nom, sub, horodatage, ok := verifierSession(g.cfg.SecretSession, cookie.Value)
	if !ok {
		repondreErreur(w, http.StatusUnauthorized, "AUTH_REFUSEE", "session invalide")
		return compteConf{}, false
	}
	// Verrou d'inactivité : l'horodatage est signé, donc non falsifiable.
	if derniere, err := strconv.ParseInt(horodatage, 10, 64); err == nil {
		if time.Since(time.Unix(derniere, 0)) > g.dureeInactivite() {
			g.journaliserExpiration(sub)
			repondreErreur(w, http.StatusUnauthorized, "SESSION_EXPIREE",
				"session expirée après inactivité : reconnectez-vous")
			return compteConf{}, false
		}
	}
	for _, c := range g.cfg.Comptes {
		if c.Nom == nom {
			// Expiration glissante : nouveau cookie à horodatage frais.
			g.poserCookieSession(w, nom, sub)
			return c, true
		}
	}
	repondreErreur(w, http.StatusUnauthorized, "AUTH_REFUSEE", "compte inconnu : "+nom)
	return compteConf{}, false
}

// utilisateurSession : utilisateur Google de la session. Le 401 est
// écrit ici (via compteSession) : aucun handler ne répond en double.
func (g *gateway) utilisateurSession(w http.ResponseWriter, r *http.Request) (*utilisateur, bool) {
	if _, ok := g.compteSession(w, r); !ok {
		return nil, false
	}
	u, ok := g.utilisateurRequete(r)
	if !ok {
		repondreErreur(w, http.StatusUnauthorized, "AUTH_REFUSEE",
			"connexion Google requise pour cette action")
		return nil, false
	}
	return u, true
}

func (g *gateway) utilisateurRequete(r *http.Request) (*utilisateur, bool) {
	cookie, err := r.Cookie(cookieSession)
	if err != nil || cookie.Value == "" {
		return nil, false
	}
	nom, sub, _, ok := verifierSession(g.cfg.SecretSession, cookie.Value)
	if !ok || sub == "" {
		return nil, false
	}
	c := g.compteParNom(nom)
	if (c == compteConf{}) {
		return nil, false
	}
	u, ok := g.users.parSub(sub)
	if !ok || u.Compte != nom {
		return nil, false
	}
	return u, true
}

func (g *gateway) connexion(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Compte string `json:"compte"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	for _, c := range g.cfg.Comptes {
		if c.Nom == req.Compte {
			// Connexion manuelle (maintenance) : sans sub Google.
			g.poserCookieSession(w, c.Nom, "")
			repondreJSON(w, http.StatusOK, g.infoPublique(c))
			return
		}
	}
	repondreErreur(w, http.StatusUnauthorized, "AUTH_REFUSEE", "compte inconnu : "+req.Compte)
}

func (g *gateway) deconnexion(w http.ResponseWriter, r *http.Request) {
	// M-COORD-USERS-01 : la fermeture volontaire se journalise avec
	// l'heure de fin et la durée de la session (spec §4, §5).
	if cookie, err := r.Cookie(cookieSession); err == nil && cookie.Value != "" {
		if _, sub, _, ok := verifierSession(g.cfg.SecretSession, cookie.Value); ok {
			g.journaliserDeconnexion(sub)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: cookieSession, Value: "", Path: "/", HttpOnly: true,
		Secure: true, SameSite: http.SameSiteStrictMode, MaxAge: -1,
	})
	repondreJSON(w, http.StatusOK, map[string]any{"deconnecte": true})
}

// infoSession : le front déduit la bannière DÉMO, l'état Drive, le
// rôle et le quota démo (M-COORD-USERS-01) de cette réponse.
func (g *gateway) infoSession(w http.ResponseWriter, r *http.Request) {
	c, ok := g.compteSession(w, r)
	if !ok {
		return
	}
	rep := g.infoPublique(c)
	if sub := g.subSession(r); sub != "" && g.baseClients != nil {
		if role, err := g.baseClients.Role(sub); err == nil {
			rep["role"] = role
		} else {
			rep["role"] = "utilisateur" // fail-closed
		}
		if n, cible, err := g.baseClients.EtatQuotaDemo(sub); err == nil {
			rep["quota_demo"] = map[string]any{"consomme": n, "cible": cible}
		} else {
			rep["quota_demo"] = map[string]any{"consomme": 0, "cible": 0}
		}
	}
	repondreJSON(w, http.StatusOK, rep)
}

func (g *gateway) infoPublique(c compteConf) map[string]any {
	return map[string]any{
		"compte":        c.Nom,
		"demo":          c.Demo,
		"dossier_drive": c.DossierDrive,
	}
}
