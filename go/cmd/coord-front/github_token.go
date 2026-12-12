// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Partage du repo de travail GitHub via token fine-grained — mission
// M-COORD-AUTH-02 (spec v0.2 figée, issue #170, réception OpenAI
// PLAN_ACCEPTE tour 2) :
//
//   - GET    /api/github/partage  : état du partage (repo, login,
//     expiration, alertes J-7/J-1, branche, PR ; token MASQUÉ) ;
//   - POST   /api/github/partage  : saisie du token fine-grained,
//     validation fail-closed (TOKEN_INVALIDE, PERIMETRE_TROP_LARGE,
//     AUCUN_REPO, PERMISSIONS_INSUFFISANTES, EXPIRATION_REQUISE),
//     stockage CHIFFRÉ AES-256-GCM (clé dans gateway.json privé,
//     jamais dans le repo, jamais en clair sur disque) ;
//   - DELETE /api/github/partage  : purge immédiate du token (§5.1) ;
//   - POST   /api/github/mission  : répertoire PAR MISSION sous
//     coord/missions/<mission>/ (mission.md, knowledge/, rapports/)
//     sur une branche dédiée + pull request (fusion humaine) ;
//   - POST   /api/github/pousser  : écriture d'un fichier sur la
//     branche de mission : sous-arbre coord/ EXIGÉ (CHEMIN_HORS_COORD),
//     filtre anti-secrets (SECRET_DETECTE), JAMAIS de force push,
//     contrôle de divergence avant chaque push (branche de reprise
//   - commentaire sur la PR en cas de divergence, spec §3).
//
// Fail-closed : sans github.cle_chiffrement dans gateway.json, les
// routes répondent 503. Token expiré (date déclarée par le client,
// l'API GitHub ne la révèle pas) : 412 TOKEN_EXPIRE. Un token client
// ne donne AUCUN droit COORD (admin/pilotage réservés au pilote).
// Stdlib uniquement.
package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// githubAPIPartage : variable (et non constante) pour les tests sur
// serveur factice loopback. Production : https://api.github.com.
var githubAPIPartage = "https://api.github.com"

const (
	prefixTokenFine    = "github_pat_" // fine-grained uniquement (spec §2)
	longueurMaxContenu = 1 << 20       // refus > 1 Mo par fichier poussé
)

// ---------------------------------------------------------------------------
// Chiffrement du token au repos (AES-256-GCM, spec §5).
// ---------------------------------------------------------------------------

func clePartageValide(cle string) bool {
	brut, err := base64.StdEncoding.DecodeString(cle)
	return err == nil && len(brut) == 32
}

func chiffrerSecret(cle, secret string) (string, error) {
	brut, err := base64.StdEncoding.DecodeString(cle)
	if err != nil || len(brut) != 32 {
		return "", fmt.Errorf("clé de chiffrement invalide (32 octets base64 attendus)")
	}
	bloc, err := aes.NewCipher(brut)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(bloc)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(
		gcm.Seal(nonce, nonce, []byte(secret), nil)), nil
}

func dechiffrerSecret(cle, chiffre string) (string, error) {
	brut, err := base64.StdEncoding.DecodeString(cle)
	if err != nil || len(brut) != 32 {
		return "", fmt.Errorf("clé de chiffrement invalide")
	}
	brutChiffre, err := base64.StdEncoding.DecodeString(chiffre)
	if err != nil {
		return "", fmt.Errorf("secret illisible")
	}
	bloc, err := aes.NewCipher(brut)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(bloc)
	if err != nil {
		return "", err
	}
	if len(brutChiffre) < gcm.NonceSize() {
		return "", fmt.Errorf("secret tronqué")
	}
	clair, err := gcm.Open(nil, brutChiffre[:gcm.NonceSize()],
		brutChiffre[gcm.NonceSize():], nil)
	if err != nil {
		return "", fmt.Errorf("secret indéchiffrable")
	}
	return string(clair), nil
}

// ---------------------------------------------------------------------------
// Garde-fous serveur : sous-arbre coord/ et filtre anti-secrets
// (spec §3 : contrôle serveur, pas seulement convention).
// ---------------------------------------------------------------------------

func cheminCoordValide(chemin string) bool {
	if !strings.HasPrefix(chemin, "coord/") || chemin == "coord/" {
		return false
	}
	if strings.Contains(chemin, "..") || strings.Contains(chemin, "//") {
		return false
	}
	if len(chemin) > 512 {
		return false
	}
	for _, r := range chemin {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '-', r == '.', r == '_', r == '/':
		default:
			return false
		}
	}
	return true
}

var motifsSecrets = []*regexp.Regexp{
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
	regexp.MustCompile(`ghp_[A-Za-z0-9]{30,}`),
	regexp.MustCompile(`gho_[A-Za-z0-9]{30,}`),
	regexp.MustCompile(`ghs_[A-Za-z0-9]{30,}`),
	regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`),
	regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`),
	regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
}

// secretDetecte : rejet du fichier ENTIER si un motif matche (spec §3).
func secretDetecte(contenu string) bool {
	for _, re := range motifsSecrets {
		if re.MatchString(contenu) {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Appels GitHub authentifiés par le token de partage (jeton relu à
// chaque opération, jamais mis en cache au-delà de la requête, spec §5).
// ---------------------------------------------------------------------------

func appelPartage(token, methode, chemin string, corps io.Reader) (*http.Response, error) {
	req, err := http.NewRequest(methode, githubAPIPartage+chemin, corps)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", githubAccept)
	req.Header.Set("User-Agent", githubUserAgent)
	req.Header.Set("Content-Type", "application/json")
	return http.DefaultClient.Do(req)
}

// ---------------------------------------------------------------------------
// État du partage (token masqué : 4 derniers caractères seulement).
// ---------------------------------------------------------------------------

func (g *gateway) partageActif() bool {
	return clePartageValide(g.cfg.GitHub.Cle)
}

func (g *gateway) githubPartageEtat(w http.ResponseWriter, r *http.Request) {
	if !g.partageActif() {
		repondreJSON(w, http.StatusOK, map[string]any{"activer": false})
		return
	}
	rep := map[string]any{"activer": true, "partage": nil}
	if u, ok := g.utilisateurRequete(r); ok && u.GitHubPartRepo != "" {
		masque := ""
		if u.GitHubPartChiffre != "" {
			clair, err := dechiffrerSecret(g.cfg.GitHub.Cle, u.GitHubPartChiffre)
			if err != nil {
				// Fail-closed : secret indéchiffrable = refus d'état.
				repondreErreur(w, http.StatusInternalServerError, "SECRET_ILLISIBLE",
					"token de partage illisible : resaisissez-le")
				return
			}
			if len(clair) >= 4 {
				masque = "••••" + clair[len(clair)-4:]
			} else {
				masque = "••••"
			}
		}
		alerte := ""
		jours := -1
		if exp, err := time.Parse("2006-01-02", u.GitHubPartExpire); err == nil {
			jours = int(time.Until(exp.AddDate(0, 0, 1)).Hours() / 24)
			switch {
			case jours < 0:
				alerte = "EXPIRE"
			case jours <= 1:
				alerte = "J-1"
			case jours <= 7:
				alerte = "J-7"
			}
		}
		rep["partage"] = map[string]any{
			"repo":           u.GitHubPartRepo,
			"login":          u.GitHubPartLogin,
			"masque":         masque,
			"expiration":     u.GitHubPartExpire,
			"jours_restants": jours,
			"alerte":         alerte,
			"branche":        u.GitHubPartBranche,
			"pr":             u.GitHubPartPR,
		}
	}
	repondreJSON(w, http.StatusOK, rep)
}

// ---------------------------------------------------------------------------
// Saisie du token : validation fail-closed AVANT tout enregistrement
// (spec §2.2). Rien n'est stocké si une étape échoue.
// ---------------------------------------------------------------------------

type partageReqT struct {
	Token      string `json:"token"`
	Expiration string `json:"expiration"` // YYYY-MM-DD, choisi par le client sur GitHub
}

func (g *gateway) githubPartagePoser(w http.ResponseWriter, r *http.Request) {
	if !rythmeAutorise(r) {
		repondreErreur(w, http.StatusTooManyRequests, "RYTME_DEPASSE",
			"trop de tentatives, réessayez dans une minute")
		return
	}
	if !g.partageActif() {
		repondreErreur(w, http.StatusServiceUnavailable, "PARTAGE_DESACTIVE",
			"partage GitHub non configuré (gateway.json : github.cle_chiffrement)")
		return
	}
	u, ok := g.utilisateurSession(w, r)
	if !ok {
		return
	}
	var req partageReqT
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	token := strings.TrimSpace(req.Token)
	if token == "" {
		repondreErreur(w, http.StatusBadRequest, "TOKEN_ABSENT", "token requis")
		return
	}
	if !strings.HasPrefix(token, prefixTokenFine) {
		repondreErreur(w, http.StatusBadRequest, "TOKEN_INVALIDE",
			"jeton fine-grained requis (github_pat_…, PAS un jeton classic)")
		return
	}
	exp, err := time.Parse("2006-01-02", strings.TrimSpace(req.Expiration))
	if err != nil {
		repondreErreur(w, http.StatusBadRequest, "EXPIRATION_REQUISE",
			"date d'expiration (YYYY-MM-DD) requise : l'API GitHub ne la révèle pas")
		return
	}
	now := time.Now()
	if !exp.After(now) {
		repondreErreur(w, http.StatusBadRequest, "EXPIRATION_INVALIDE",
			"expiration déjà passée")
		return
	}
	if exp.After(now.AddDate(1, 0, 0)) {
		repondreErreur(w, http.StatusBadRequest, "EXPIRATION_TROP_LONGUE",
			"expiration au-delà d'un an refusée (30 à 90 jours recommandés)")
		return
	}

	// 1. Identité (le même token identifie le client, spec §2).
	rep, err := appelPartage(token, http.MethodGet, "/user", nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	if rep.StatusCode != http.StatusOK {
		rep.Body.Close()
		repondreErreur(w, http.StatusUnauthorized, "TOKEN_INVALIDE",
			fmt.Sprintf("token refusé par GitHub (statut %d)", rep.StatusCode))
		return
	}
	var ident struct {
		ID    int64  `json:"id"`
		Login string `json:"login"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&ident)
	rep.Body.Close()
	if ident.ID == 0 || ident.Login == "" {
		repondreErreur(w, http.StatusUnauthorized, "TOKEN_INVALIDE", "identité GitHub incomplète")
		return
	}

	// 2. Périmètre : STRICTEMENT un repo accessible, sinon rejet.
	rep, err = appelPartage(token, http.MethodGet,
		"/user/repos?per_page=100&sort=updated", nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	if rep.StatusCode != http.StatusOK {
		rep.Body.Close()
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS",
			fmt.Sprintf("GitHub : statut %d", rep.StatusCode))
		return
	}
	var repos []struct {
		FullName string `json:"full_name"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 8<<20)).Decode(&repos)
	rep.Body.Close()
	if len(repos) == 0 {
		repondreErreur(w, http.StatusBadRequest, "AUCUN_REPO",
			"le token ne donne accès à aucun repo : régénérez-le en sélectionnant votre repo de travail")
		return
	}
	if len(repos) > 1 {
		repondreErreur(w, http.StatusBadRequest, "PERIMETRE_TROP_LARGE",
			fmt.Sprintf("le token touche %d repos : un seul repo de travail accepté", len(repos)))
		return
	}
	repo := repos[0].FullName

	// 3. Permissions effectives : Contents write (push) exigé.
	rep, err = appelPartage(token, http.MethodGet, "/repos/"+repo, nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	if rep.StatusCode != http.StatusOK {
		rep.Body.Close()
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS", "repo inaccessible : "+repo)
		return
	}
	var detail struct {
		DefaultBranch string `json:"default_branch"`
		Permissions   struct {
			Push bool `json:"push"`
		} `json:"permissions"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&detail)
	rep.Body.Close()
	if !detail.Permissions.Push {
		repondreErreur(w, http.StatusBadRequest, "PERMISSIONS_INSUFFISANTES",
			"permission Contents: Read and write requise sur le repo")
		return
	}

	// 4. Pull requests : lecture vérifiée à la saisie ; l'écriture ne
	// peut pas être testée sans créer une PR réelle : elle est
	// vérifiée à l'ouverture de la mission (fail-closed, spec §2.2).
	rep, err = appelPartage(token, http.MethodGet,
		"/repos/"+repo+"/pulls?per_page=1", nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		repondreErreur(w, http.StatusBadRequest, "PERMISSIONS_INSUFFISANTES",
			"permission Pull requests: Read and write requise sur le repo")
		return
	}

	// 5. Stockage chiffré (seulement ici, toutes validations passées).
	chiffre, err := chiffrerSecret(g.cfg.GitHub.Cle, token)
	if err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	if err := g.users.maj(func(m map[string]*utilisateur) error {
		if m[u.Sub] == nil {
			return fmt.Errorf("utilisateur disparu")
		}
		m[u.Sub].GitHubPartChiffre = chiffre
		m[u.Sub].GitHubPartRepo = repo
		m[u.Sub].GitHubPartLogin = ident.Login
		m[u.Sub].GitHubPartExpire = strings.TrimSpace(req.Expiration)
		m[u.Sub].GitHubPartBranche = ""
		m[u.Sub].GitHubPartSHA = ""
		m[u.Sub].GitHubPartPR = 0
		m[u.Sub].GitHubPartReprises = 0
		return nil
	}); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	// Journal : jamais le token (spec §5).
	log.Printf("coord partage-github sub=%s op=poser repo=%s login=%s expiration=%s",
		u.Sub, repo, ident.Login, req.Expiration)
	repondreJSON(w, http.StatusOK, map[string]any{
		"repo":       repo,
		"login":      ident.Login,
		"expiration": strings.TrimSpace(req.Expiration),
	})
}

// ---------------------------------------------------------------------------
// Purge du partage (§5.1 : révocation/purge immédiate, sans délai).
// ---------------------------------------------------------------------------

func (g *gateway) githubPartageSupprimer(w http.ResponseWriter, r *http.Request) {
	u, ok := g.utilisateurSession(w, r)
	if !ok {
		return
	}
	if err := g.users.maj(func(m map[string]*utilisateur) error {
		if m[u.Sub] == nil {
			return fmt.Errorf("utilisateur disparu")
		}
		m[u.Sub].GitHubPartChiffre = ""
		m[u.Sub].GitHubPartRepo = ""
		m[u.Sub].GitHubPartLogin = ""
		m[u.Sub].GitHubPartExpire = ""
		m[u.Sub].GitHubPartBranche = ""
		m[u.Sub].GitHubPartSHA = ""
		m[u.Sub].GitHubPartPR = 0
		m[u.Sub].GitHubPartReprises = 0
		return nil
	}); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	log.Printf("coord partage-github sub=%s op=supprimer", u.Sub)
	repondreJSON(w, http.StatusOK, map[string]any{"supprime": true})
}

// ---------------------------------------------------------------------------
// Missions : un répertoire par mission sous coord/, sur une branche
// dédiée, livré en pull request (spec §3-4). Fusion TOUJOURS humaine.
// ---------------------------------------------------------------------------

// tokenPartageValide : fail-closed (session, partage présent, clé,
// déchiffrement, expiration non passée). Le token est relu à chaque
// opération, jamais mis en cache (spec §5).
func (g *gateway) tokenPartageValide(w http.ResponseWriter, u *utilisateur) (string, bool) {
	if !g.partageActif() {
		repondreErreur(w, http.StatusServiceUnavailable, "PARTAGE_DESACTIVE",
			"partage GitHub non configuré")
		return "", false
	}
	if u.GitHubPartRepo == "" || u.GitHubPartChiffre == "" {
		repondreErreur(w, http.StatusPreconditionRequired, "GITHUB_NON_PARTAGE",
			"connectez d'abord votre repo de travail (token fine-grained)")
		return "", false
	}
	if exp, err := time.Parse("2006-01-02", u.GitHubPartExpire); err == nil {
		if !time.Now().Before(exp.AddDate(0, 0, 1)) {
			repondreErreur(w, http.StatusPreconditionFailed, "TOKEN_EXPIRE",
				"token GitHub expiré : régénérez-le (github.com/settings/tokens?type=beta) et resaisissez-le")
			return "", false
		}
	}
	token, err := dechiffrerSecret(g.cfg.GitHub.Cle, u.GitHubPartChiffre)
	if err != nil {
		repondreErreur(w, http.StatusInternalServerError, "SECRET_ILLISIBLE",
			"token de partage illisible : resaisissez-le")
		return "", false
	}
	return token, true
}

// brancheDernierSHA : SHA de tête d'une branche ("" si introuvable).
func brancheDernierSHA(token, repo, branche string) (string, error) {
	rep, err := appelPartage(token, http.MethodGet,
		"/repos/"+repo+"/git/ref/heads/"+branche, nil)
	if err != nil {
		return "", err
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return "", fmt.Errorf("branche %s introuvable (statut %d)", branche, rep.StatusCode)
	}
	var ref struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&ref)
	return ref.Object.SHA, nil
}

// pousserFichierGitHub : PUT Contents sur une branche. Get préalable
// pour le SHA d'existence (mise à jour propre, JAMAIS de force push).
func pousserFichierGitHub(token, repo, branche, chemin, message, contenu string) (string, error) {
	if !cheminCoordValide(chemin) {
		return "", fmt.Errorf("chemin hors sous-arbre coord/ : %s", chemin)
	}
	if secretDetecte(contenu) {
		return "", fmt.Errorf("secret détecté dans %s : contenu refusé", chemin)
	}
	if len(contenu) > longueurMaxContenu {
		return "", fmt.Errorf("contenu trop volumineux (max 1 Mo)")
	}
	shaExistant := ""
	rep, err := appelPartage(token, http.MethodGet,
		"/repos/"+repo+"/contents/"+url.PathEscape(chemin)+"?ref="+branche, nil)
	if err != nil {
		return "", err
	}
	if rep.StatusCode == http.StatusOK {
		var f struct {
			SHA string `json:"sha"`
		}
		json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&f)
		shaExistant = f.SHA
	}
	rep.Body.Close()

	corps := map[string]any{
		"message": message,
		"content": base64.StdEncoding.EncodeToString([]byte(contenu)),
		"branch":  branche,
	}
	if shaExistant != "" {
		corps["sha"] = shaExistant
	}
	brut, _ := json.Marshal(corps)
	rep, err = appelPartage(token, http.MethodPut,
		"/repos/"+repo+"/contents/"+url.PathEscape(chemin),
		strings.NewReader(string(brut)))
	if err != nil {
		return "", err
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusCreated && rep.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub : statut %d pour %s", rep.StatusCode, chemin)
	}
	var res struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&res)
	return res.Commit.SHA, nil
}

func (g *gateway) githubMissionCreer(w http.ResponseWriter, r *http.Request) {
	u, ok := g.utilisateurSession(w, r)
	if !ok {
		return
	}
	token, ok := g.tokenPartageValide(w, u)
	if !ok {
		return
	}
	var req struct {
		Mission string `json:"mission"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	mission := strings.TrimSpace(req.Mission)
	if mission == "" || len(mission) > 120 || !nomMissionValide(mission) {
		repondreErreur(w, http.StatusBadRequest, "NOM_INVALIDE",
			"nom de mission invalide (lettres, chiffres, tirets, points)")
		return
	}
	repo := u.GitHubPartRepo
	branche := "coord/missions/" + mission

	// Branche principale du repo.
	rep, err := appelPartage(token, http.MethodGet, "/repos/"+repo, nil)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	var det struct {
		DefaultBranch string `json:"default_branch"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&det)
	rep.Body.Close()
	if det.DefaultBranch == "" {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS", "branche principale introuvable")
		return
	}
	shaBase, err := brancheDernierSHA(token, repo, det.DefaultBranch)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}

	// Branche de mission depuis la tête réelle (jamais de force).
	corpsRef, _ := json.Marshal(map[string]string{
		"ref": "refs/heads/" + branche,
		"sha": shaBase,
	})
	rep, err = appelPartage(token, http.MethodPost,
		"/repos/"+repo+"/git/refs", strings.NewReader(string(corpsRef)))
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	rep.Body.Close()
	if rep.StatusCode != http.StatusCreated {
		// Branche déjà existante : reprise idempotente sur la même branche.
		if sha, errBranche := brancheDernierSHA(token, repo, branche); errBranche != nil || sha == "" {
			repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS",
				fmt.Sprintf("création de branche refusée (statut %d)", rep.StatusCode))
			return
		}
	}

	// Fichiers de mission : un répertoire PAR MISSION (spec §3).
	missionMd := "# " + mission + "\n\nOrdre de mission COORD.\n\n- Objet : \n- Limites : \n- Budget : \n- Critères : \n"
	dernierSHA := ""
	for _, p := range []struct{ chemin, message, contenu string }{
		{"coord/README.md", "COORD : présentation de l'espace COORD",
			"# Espace COORD\n\nCe répertoire est géré par COORD (missions, knowledge, rapports).\n"},
		{"coord/missions/" + mission + "/mission.md",
			"COORD : mission " + mission, missionMd},
		{"coord/missions/" + mission + "/knowledge/.gitkeep",
			"COORD : knowledge " + mission, "coord\n"},
		{"coord/missions/" + mission + "/rapports/.gitkeep",
			"COORD : rapports " + mission, "coord\n"},
	} {
		sha, err := pousserFichierGitHub(token, repo, branche, p.chemin, p.message, p.contenu)
		if err != nil {
			repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS", err.Error())
			return
		}
		if sha != "" {
			dernierSHA = sha
		}
	}

	// Pull request : la fusion reste un acte humain (spec §3).
	corpsPR, _ := json.Marshal(map[string]string{
		"title": "[COORD] " + mission + " — mission",
		"head":  branche,
		"base":  det.DefaultBranch,
	})
	rep, err = appelPartage(token, http.MethodPost,
		"/repos/"+repo+"/pulls", strings.NewReader(string(corpsPR)))
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusCreated && rep.StatusCode != http.StatusOK {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS",
			fmt.Sprintf("ouverture de PR refusée (statut %d) : vérifiez la permission Pull requests: Read and write", rep.StatusCode))
		return
	}
	var pr struct {
		Number  int    `json:"number"`
		HTMLURL string `json:"html_url"`
	}
	json.NewDecoder(io.LimitReader(rep.Body, 1<<20)).Decode(&pr)

	if err := g.users.maj(func(m map[string]*utilisateur) error {
		if m[u.Sub] == nil {
			return fmt.Errorf("utilisateur disparu")
		}
		m[u.Sub].GitHubPartBranche = branche
		m[u.Sub].GitHubPartSHA = dernierSHA
		m[u.Sub].GitHubPartPR = pr.Number
		return nil
	}); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	log.Printf("coord partage-github sub=%s op=mission repo=%s branche=%s pr=%d",
		u.Sub, repo, branche, pr.Number)
	repondreJSON(w, http.StatusOK, map[string]any{
		"branche": branche,
		"pr":      pr.Number,
		"url_pr":  pr.HTMLURL,
		"repo":    repo,
	})
}

// ---------------------------------------------------------------------------
// Écriture sur la branche de mission : divergence contrôlée, branche
// de reprise + commentaire PR, JAMAIS de force push (spec §3).
// ---------------------------------------------------------------------------

func (g *gateway) githubPousser(w http.ResponseWriter, r *http.Request) {
	u, ok := g.utilisateurSession(w, r)
	if !ok {
		return
	}
	token, ok := g.tokenPartageValide(w, u)
	if !ok {
		return
	}
	var req struct {
		Mission string `json:"mission"`
		Chemin  string `json:"chemin"`
		Contenu string `json:"contenu"`
		Message string `json:"message"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	mission := strings.TrimSpace(req.Mission)
	if mission == "" || !nomMissionValide(mission) {
		repondreErreur(w, http.StatusBadRequest, "NOM_INVALIDE", "nom de mission invalide")
		return
	}
	chemin := strings.TrimSpace(req.Chemin)
	if !cheminCoordValide(chemin) {
		repondreErreur(w, http.StatusBadRequest, "CHEMIN_HORS_COORD",
			"seul le sous-arbre coord/ du repo peut être écrit")
		return
	}
	if !strings.HasPrefix(chemin, "coord/missions/"+mission+"/") &&
		chemin != "coord/README.md" {
		repondreErreur(w, http.StatusBadRequest, "CHEMIN_HORS_MISSION",
			"chemin hors du répertoire de mission coord/missions/"+mission+"/")
		return
	}
	if req.Message == "" {
		req.Message = "COORD : " + mission
	}
	if len(req.Message) > 200 {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", "message trop long")
		return
	}
	repo := u.GitHubPartRepo
	branche := u.GitHubPartBranche
	if branche == "" {
		repondreErreur(w, http.StatusPreconditionRequired, "MISSION_INEXISTANTE",
			"créez d'abord la mission (POST /api/github/mission)")
		return
	}

	// Contrôle de divergence AVANT chaque push (spec §3).
	shaReel, err := brancheDernierSHA(token, repo, branche)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", err.Error())
		return
	}
	divergence := u.GitHubPartSHA != "" && shaReel != "" && shaReel != u.GitHubPartSHA
	brancheCible := branche
	statut := "POUSSE"
	if divergence {
		// Jamais de force push : branche de reprise depuis l'état réel.
		n := u.GitHubPartReprises + 1
		brancheCible = fmt.Sprintf("%s-reprise-%d", branche, n)
		corpsRef, _ := json.Marshal(map[string]string{
			"ref": "refs/heads/" + brancheCible,
			"sha": shaReel,
		})
		rep, errC := appelPartage(token, http.MethodPost,
			"/repos/"+repo+"/git/refs", strings.NewReader(string(corpsRef)))
		if errC != nil {
			repondreErreur(w, http.StatusBadGateway, "GITHUB_INJOIGNABLE", errC.Error())
			return
		}
		rep.Body.Close()
		if rep.StatusCode != http.StatusCreated {
			if sha, errB := brancheDernierSHA(token, repo, brancheCible); errB != nil || sha == "" {
				repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS",
					fmt.Sprintf("branche de reprise refusée (statut %d)", rep.StatusCode))
				return
			}
		}
		statut = "REPRISE"
	}

	sha, err := pousserFichierGitHub(token, repo, brancheCible, chemin, req.Message, req.Contenu)
	if err != nil {
		repondreErreur(w, http.StatusBadGateway, "GITHUB_REFUS", err.Error())
		return
	}
	if sha == "" {
		sha = shaReel
	}

	// En cas de reprise : l'indiquer sur la PR (spec §3).
	if divergence && u.GitHubPartPR > 0 {
		corpsCom, _ := json.Marshal(map[string]string{
			"body": "COORD : divergence détectée sur " + branche +
				" — écriture reportée sur la branche de reprise " + brancheCible +
				" (aucun force push). Fusion : arbitrage humain.",
		})
		rep, errC := appelPartage(token, http.MethodPost,
			fmt.Sprintf("/repos/%s/issues/%d/comments", repo, u.GitHubPartPR),
			strings.NewReader(string(corpsCom)))
		if errC == nil {
			rep.Body.Close()
		}
	}

	if err := g.users.maj(func(m map[string]*utilisateur) error {
		if m[u.Sub] == nil {
			return fmt.Errorf("utilisateur disparu")
		}
		m[u.Sub].GitHubPartBranche = brancheCible
		m[u.Sub].GitHubPartSHA = sha
		if divergence {
			m[u.Sub].GitHubPartReprises++
		}
		return nil
	}); err != nil {
		repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
		return
	}
	log.Printf("coord partage-github sub=%s op=pousser repo=%s branche=%s chemin=%s statut=%s",
		u.Sub, repo, brancheCible, chemin, statut)
	repondreJSON(w, http.StatusOK, map[string]any{
		"branche": brancheCible,
		"statut":  statut,
		"chemin":  chemin,
	})
}
