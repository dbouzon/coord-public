// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

package pont

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
)

// ---------------------------------------------------------------------------
// lire_document : dépôt local de la mission (isolation stricte §2.5).
// ---------------------------------------------------------------------------

func (n *Noyau) lireDocument(s *Session, args json.RawMessage) (string, error) {
	var a struct {
		Nom string `json:"nom"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return "", fmt.Errorf("argument nom requis")
	}
	if a.Nom == "" {
		return "", fmt.Errorf("argument nom requis")
	}
	// Refus explicite de tout chemin : isolation inter-missions (T-isolation).
	if strings.Contains(a.Nom, "/") || strings.Contains(a.Nom, "\\") ||
		strings.Contains(a.Nom, "..") || path.IsAbs(a.Nom) {
		return "", fmt.Errorf("nom invalide : chemin interdit")
	}
	fiche := s.DepotDir() + "/" + a.Nom
	st, err := os.Lstat(fiche)
	if err != nil || !st.Mode().IsRegular() {
		return "", fmt.Errorf("document absent du dépôt ; demander à l'application de déposer « %s »", a.Nom)
	}
	if st.Size() > int64(n.cfg.MaxOctetsLecture) {
		return "", fmt.Errorf("PLAFOND_DEPASSE : %d octets > plafond %d ; demander une lecture ciblée", st.Size(), n.cfg.MaxOctetsLecture)
	}
	data, err := os.ReadFile(fiche)
	if err != nil {
		return "", fmt.Errorf("lecture impossible : %v", err)
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", fmt.Errorf("fichier binaire refusé (outil texte uniquement)")
	}
	return Expurger(string(data)), nil
}

// ---------------------------------------------------------------------------
// Tools GitHub (repo COORD) : lecture seule, token jamais renvoyé au modèle.
// ---------------------------------------------------------------------------

func (n *Noyau) enregistrerToolsGitHub() {
	n.outils["gh_lire_fichier"] = Outil{
		Nom: "gh_lire_fichier",
		Description: "Lit un fichier texte du repo " + n.cfg.GHRepo + " (GitHub). LECTURE SEULE. Exemple : {\"chemin\":\"front/js/ecrans/connexion.js\",\"ref\":\"<sha 40 hex>\"} ; ref optionnel (défaut : main). Limites : plafond " +
			fmt.Sprintf("%d Ko, fichier binaire ou trop grand = refus explicite, chemin inexistant = erreur explicite.", n.cfg.MaxOctetsLecture/1024),
		Parametres: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"chemin": map[string]any{"type": "string"},
				"ref":    map[string]any{"type": "string", "description": "SHA 40 hex ou branche, défaut main"},
			},
			"required": []string{"chemin"},
		},
		Fonction: n.ghLireFichier,
	}
	n.outils["gh_lister_dossier"] = Outil{
		Nom:         "gh_lister_dossier",
		Description: "Liste les entrées (nom, type fichier/dossier) d'un chemin du repo " + n.cfg.GHRepo + ". LECTURE SEULE. Exemple : {\"chemin\":\"front/js\"}.",
		Parametres: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"chemin": map[string]any{"type": "string"},
				"ref":    map[string]any{"type": "string", "description": "défaut main"},
			},
			"required": []string{"chemin"},
		},
		Fonction: n.ghListerDossier,
	}
	n.outils["gh_lire_issue"] = Outil{
		Nom:         "gh_lire_issue",
		Description: "Lit une issue du repo " + n.cfg.GHRepo + " : titre, état, corps complet. LECTURE SEULE. Exemple : {\"numero\":3}.",
		Parametres: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"numero": map[string]any{"type": "integer"},
			},
			"required": []string{"numero"},
		},
		Fonction: n.ghLireIssue,
	}
	n.outils["gh_lire_pr"] = Outil{
		Nom: "gh_lire_pr",
		Description: "Lit une pull request du repo " + n.cfg.GHRepo + " : titre, état, branche tête, description et fichiers touchés avec diff (tronqué à " +
			fmt.Sprintf("%d Ko par fichier, mention TRONQUE). LECTURE SEULE. Exemple : {\"numero\":1}.", DiffPRMaxOctets/1024),
		Parametres: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"numero": map[string]any{"type": "integer"},
			},
			"required": []string{"numero"},
		},
		Fonction: n.ghLirePR,
	}
	n.outils["gh_statut_ci"] = Outil{
		Nom:         "gh_statut_ci",
		Description: "Donne les conclusions des check runs CI d'un commit du repo " + n.cfg.GHRepo + ". LECTURE SEULE. Exemple : {\"sha\":\"<sha 40 hex>\"}.",
		Parametres: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"sha": map[string]any{"type": "string"},
			},
			"required": []string{"sha"},
		},
		Fonction: n.ghStatutCI,
	}
}

// ghGet : GET authentifié (token du fichier de confiance, jamais loggé),
// borné par le timeout outil, corps limité au plafond de lecture.
func (n *Noyau) ghGet(cheminAPI, tok string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), n.cfg.TimeoutOutil)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, n.cfg.GHAPI+cheminAPI, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "coord-pont-lecture")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("appel GitHub impossible : %v", err)
	}
	defer resp.Body.Close()
	limite := int64(n.cfg.MaxOctetsLecture) + 1
	data, err := io.ReadAll(io.LimitReader(resp.Body, limite))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	return data, resp.StatusCode, nil
}

func (n *Noyau) tokenGH() (string, error) {
	tok, err := TokenGitHubValide(n.cfg.GHFichier)
	if err != nil {
		return "", fmt.Errorf("token GitHub indisponible (fail-closed) : %v", err)
	}
	if tok == "" {
		return "", fmt.Errorf("token GitHub vide (fail-closed)")
	}
	return tok, nil
}

type ghContenu struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Encoding string `json:"encoding"`
	Content  string `json:"content"`
	Size     int    `json:"size"`
}

func (n *Noyau) ghLireFichier(s *Session, args json.RawMessage) (string, error) {
	var a struct {
		Chemin string `json:"chemin"`
		Ref    string `json:"ref"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Chemin == "" {
		return "", fmt.Errorf("argument chemin requis")
	}
	if a.Ref == "" {
		a.Ref = "main"
	}
	tok, err := n.tokenGH()
	if err != nil {
		return "", err
	}
	api := "/repos/" + n.cfg.GHRepo + "/contents/" + url.PathEscape(a.Chemin) + "?ref=" + url.QueryEscape(a.Ref)
	data, code, err := n.ghGet(api, tok)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("GitHub statut %d pour %s (ref %s)", code, a.Chemin, a.Ref)
	}
	var c ghContenu
	if err := json.Unmarshal(data, &c); err != nil {
		return "", fmt.Errorf("réponse GitHub inattendue")
	}
	if c.Type != "file" {
		return "", fmt.Errorf("« %s » n'est pas un fichier (type %s) ; utiliser gh_lister_dossier", a.Chemin, c.Type)
	}
	if c.Encoding != "base64" {
		return "", fmt.Errorf("encodage non supporté : %s", c.Encoding)
	}
	brut, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(c.Content, "\n", ""))
	if err != nil {
		return "", fmt.Errorf("décodage impossible")
	}
	if int64(len(brut)) > int64(n.cfg.MaxOctetsLecture) {
		return "", fmt.Errorf("PLAFOND_DEPASSE : %d octets > plafond %d", len(brut), n.cfg.MaxOctetsLecture)
	}
	if bytes.IndexByte(brut, 0) >= 0 {
		return "", fmt.Errorf("fichier binaire refusé")
	}
	return Expurger(string(brut)), nil
}

func (n *Noyau) ghListerDossier(s *Session, args json.RawMessage) (string, error) {
	var a struct {
		Chemin string `json:"chemin"`
		Ref    string `json:"ref"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Chemin == "" {
		return "", fmt.Errorf("argument chemin requis")
	}
	if a.Ref == "" {
		a.Ref = "main"
	}
	tok, err := n.tokenGH()
	if err != nil {
		return "", err
	}
	api := "/repos/" + n.cfg.GHRepo + "/contents/" + url.PathEscape(a.Chemin) + "?ref=" + url.QueryEscape(a.Ref)
	data, code, err := n.ghGet(api, tok)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("GitHub statut %d pour %s", code, a.Chemin)
	}
	var entrees []ghContenu
	if err := json.Unmarshal(data, &entrees); err != nil {
		return "", fmt.Errorf("« %s » n'est pas un dossier ; utiliser gh_lire_fichier", a.Chemin)
	}
	var sb strings.Builder
	for _, e := range entrees {
		sb.WriteString(e.Name + " : " + e.Type + "\n")
	}
	return sb.String(), nil
}

func (n *Noyau) ghLireIssue(s *Session, args json.RawMessage) (string, error) {
	var a struct {
		Numero int `json:"numero"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Numero <= 0 {
		return "", fmt.Errorf("argument numero requis (entier positif)")
	}
	tok, err := n.tokenGH()
	if err != nil {
		return "", err
	}
	api := fmt.Sprintf("/repos/%s/issues/%d", n.cfg.GHRepo, a.Numero)
	data, code, err := n.ghGet(api, tok)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("GitHub statut %d pour l'issue %d", code, a.Numero)
	}
	var iss struct {
		Title string `json:"title"`
		State string `json:"state"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal(data, &iss); err != nil {
		return "", fmt.Errorf("réponse GitHub inattendue")
	}
	return Expurger(fmt.Sprintf("#%d [%s] %s\n\n%s", a.Numero, iss.State, iss.Title, iss.Body)), nil
}

func (n *Noyau) ghLirePR(s *Session, args json.RawMessage) (string, error) {
	var a struct {
		Numero int `json:"numero"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.Numero <= 0 {
		return "", fmt.Errorf("argument numero requis (entier positif)")
	}
	tok, err := n.tokenGH()
	if err != nil {
		return "", err
	}
	api := fmt.Sprintf("/repos/%s/pulls/%d", n.cfg.GHRepo, a.Numero)
	data, code, err := n.ghGet(api, tok)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("GitHub statut %d pour la PR %d", code, a.Numero)
	}
	var pr struct {
		Title string `json:"title"`
		State string `json:"state"`
		Body  string `json:"body"`
		Head  struct {
			Ref string `json:"ref"`
		} `json:"head"`
	}
	if err := json.Unmarshal(data, &pr); err != nil {
		return "", fmt.Errorf("réponse GitHub inattendue")
	}
	apiF := fmt.Sprintf("/repos/%s/pulls/%d/files", n.cfg.GHRepo, a.Numero)
	dataF, codeF, err := n.ghGet(apiF, tok)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	sb.WriteString(Expurger(fmt.Sprintf("PR #%d [%s] %s (tête : %s)\n\n%s\n\n--- Fichiers ---\n", a.Numero, pr.State, pr.Title, pr.Head.Ref, pr.Body)))
	if codeF == http.StatusOK {
		var fichiers []struct {
			Filename string `json:"filename"`
			Patch    string `json:"patch"`
		}
		if err := json.Unmarshal(dataF, &fichiers); err == nil {
			for _, f := range fichiers {
				p := f.Patch
				if len(p) > DiffPRMaxOctets {
					p = p[:DiffPRMaxOctets] + "\n[...TRONQUE]"
				}
				sb.WriteString(f.Filename + "\n" + Expurger(p) + "\n\n")
			}
		}
	} else {
		sb.WriteString(fmt.Sprintf("(fichiers indisponibles : statut %d)", codeF))
	}
	return sb.String(), nil
}

func (n *Noyau) ghStatutCI(s *Session, args json.RawMessage) (string, error) {
	var a struct {
		SHA string `json:"sha"`
	}
	if err := json.Unmarshal(args, &a); err != nil || a.SHA == "" {
		return "", fmt.Errorf("argument sha requis")
	}
	tok, err := n.tokenGH()
	if err != nil {
		return "", err
	}
	api := "/repos/" + n.cfg.GHRepo + "/commits/" + url.PathEscape(a.SHA) + "/check-runs"
	data, code, err := n.ghGet(api, tok)
	if err != nil {
		return "", err
	}
	if code != http.StatusOK {
		return "", fmt.Errorf("GitHub statut %d pour les check runs de %s", code, a.SHA)
	}
	var rep struct {
		CheckRuns []struct {
			Name       string `json:"name"`
			Status     string `json:"status"`
			Conclusion string `json:"conclusion"`
		} `json:"check_runs"`
	}
	if err := json.Unmarshal(data, &rep); err != nil {
		return "", fmt.Errorf("réponse GitHub inattendue")
	}
	var sb strings.Builder
	for _, cr := range rep.CheckRuns {
		sb.WriteString(fmt.Sprintf("%s : %s %s\n", cr.Name, cr.Status, cr.Conclusion))
	}
	return sb.String(), nil
}
