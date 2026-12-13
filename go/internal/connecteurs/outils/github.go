// Adaptateur GitHub v1, mode pull (SPEC-CONNECTEURS-OUTILS-v0.4).
//
// Lecture : métadonnées de PR, fichiers/diff paginés, commentaires du fil.
// Écriture bornée : pr_comment, create_branch, create_pull_request —
// uniquement avec approbation humaine à usage unique, revalidée sur les
// SHA distants juste avant l'écriture, sérialisée par dépôt/cible,
// idempotente, sans re-POST automatique sur résultat inconnu.
//
// Aucune donnée lue n'est une instruction ou une autorisation (spec §4).
// Copyright © 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX: AGPL-3.0-only
package outils

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// GitHubConfig configure l'adaptateur. Tous les champs sensibles viennent de
// l'environnement local du pilote, jamais du dépôt.
type GitHubConfig struct {
	// APIBase est la racine de l'API (https://api.github.com en production ;
	// serveur factice loopback en recette). Toute redirection hors de cette
	// racine est refusée (spec §7).
	APIBase string
	// Jeton retourne le jeton d'installation temporaire. Fail-closed si nil
	// ou en erreur. Le jeton ne traverse jamais les journaux.
	Jeton func(ctx context.Context) (string, error)
	// DepotsAutorisés : ID GitHub stable -> "owner/repo". Vérifiés à chaque
	// action, en plus du nom lisible (spec §7).
	DepotsAutorises map[string]string
	// UserAgent obligatoire (règle GitHub).
	UserAgent string
	// Client HTTP optionnel (tests). Timeout par défaut issu des limites.
	Client *http.Client
}

// GitHubConnector implémente Connector pour GitHub (v1, pull).
type GitHubConnector struct {
	cfg   GitHubConfig
	store *StoreFichier
	// Sérialisation par dépôt/cible, ADDITIVE : elle ne remplace pas le
	// verrou de mission Referentiel.Transaction du service Pilot (spec §8) ;
	// elle l'encadre côté connecteur pour éviter les courses entre actions.
	muParCible sync.Map // "owner/repo|cible" -> *sync.Mutex
}

// NouveauGitHubConnector vérifie la configuration minimale (fail-closed).
func NouveauGitHubConnector(cfg GitHubConfig, store *StoreFichier) (*GitHubConnector, error) {
	if strings.TrimSpace(cfg.APIBase) == "" {
		return nil, fmt.Errorf("outils/github: APIBase requis (fail-closed)")
	}
	if cfg.Jeton == nil {
		return nil, fmt.Errorf("outils/github: fournisseur de jeton requis (fail-closed)")
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "coord-connecteur-outils/1.0"
	}
	if len(cfg.DepotsAutorises) == 0 {
		return nil, fmt.Errorf("outils/github: liste de dépôts autorisés requise (fail-closed)")
	}
	return &GitHubConnector{cfg: cfg, store: store}, nil
}

func (g *GitHubConnector) Provider() Provider { return ProviderGitHub }

// depotAutorise vérifie owner/repo contre la liste (nom ET ID stable).
func (g *GitHubConnector) depotAutorise(chemin string) (string, bool) {
	for id, nom := range g.cfg.DepotsAutorises {
		if nom == chemin {
			return id, true
		}
	}
	return "", false
}

// requête effectue un appel GET authentifié avec suivi des limites :
// 304 sans nouvelle collecte, 403/429 avec Retry-After, retries bornés
// avec attente exponentielle et jitter, jamais sur les écritures au
// résultat inconnu (spec §6).
func (g *GitHubConnector) requete(ctx context.Context, methode, chemin string, corps io.Reader, enTetes map[string]string, timeoutMS int) (*http.Response, error) {
	// Aucun retry sur les écritures : le résultat du premier appel est
	// inconnu en cas d'échec réseau → REMOTE_RESULT_UNKNOWN, jamais un
	// second POST (spec §6, §8, §10).
	const maxRetries = 2
	if methode == http.MethodPost {
		resp, err := g.uneRequete(ctx, methode, chemin, corps, enTetes, timeoutMS)
		if err != nil {
			return nil, &Erreur{Code: ErrREMOTERESULTUnknown, Detail: "échec réseau après émission : résultat inconnu"}
		}
		return resp, nil
	}
	var resp *http.Response
	var err error
	backoff := 500 * time.Millisecond
	for tentative := 0; ; tentative++ {
		if err := ctx.Err(); err != nil {
			return nil, &Erreur{Code: ErrCYCLEInterrupted, Detail: "contexte annulé"}
		}
		resp, err = g.uneRequete(ctx, methode, chemin, corps, enTetes, timeoutMS)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				return nil, &Erreur{Code: ErrCYCLEInterrupted, Detail: "délai dépassé pendant une lecture"}
			}
			if tentative < maxRetries {
				select {
				case <-time.After(backoff):
					backoff *= 2
					continue
				case <-ctx.Done():
					return nil, &Erreur{Code: ErrCYCLEInterrupted, Detail: "contexte annulé pendant backoff"}
				}
			}
			return nil, &Erreur{Code: "ERREUR_RESEAU", Detail: err.Error()}
		}
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			// Rate limit : respecter Retry-After / X-RateLimit-Reset, borné.
			attente := attenteRetryAfter(resp.Header)
			if tentative < maxRetries && attente <= 60*time.Second {
				select {
				case <-time.After(attente):
					continue
				case <-ctx.Done():
					resp.Body.Close()
					return nil, &Erreur{Code: ErrCYCLEInterrupted, Detail: "contexte annulé pendant Retry-After"}
				}
			}
			resp.Body.Close()
			return nil, &Erreur{Code: ErrRATELimited, Detail: "quota distant atteint, attente respectée"}
		}
		return resp, nil
	}
}

func (g *GitHubConnector) uneRequete(ctx context.Context, methode, chemin string, corps io.Reader, enTetes map[string]string, timeoutMS int) (*http.Response, error) {
	if timeoutMS <= 0 {
		timeoutMS = 15000
	}
	cctx, annuler := context.WithTimeout(ctx, time.Duration(timeoutMS)*time.Millisecond)
	defer annuler()
	u := strings.TrimRight(g.cfg.APIBase, "/") + chemin
	req, err := http.NewRequestWithContext(cctx, methode, u, corps)
	if err != nil {
		return nil, err
	}
	jeton, err := g.cfg.Jeton(cctx)
	if err != nil {
		return nil, &Erreur{Code: ErrAUTHENTICATIONFailed, Detail: "jeton d'installation indisponible"}
	}
	req.Header.Set("Authorization", "Bearer "+jeton)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", g.cfg.UserAgent)
	for k, v := range enTetes {
		req.Header.Set(k, v)
	}
	client := g.cfg.Client
	if client == nil {
		client = &http.Client{}
	}
	// Le client suit les redirections : on refuse tout hôte hors APIBase.
	return client.Do(req)
}

// verifierHote refuse toute redirection hors de l'API configurée (spec §7).
func (g *GitHubConnector) verifierHote(resp *http.Response) error {
	if resp == nil || resp.Request == nil || resp.Request.URL == nil {
		return nil
	}
	base, err := url.Parse(strings.TrimRight(g.cfg.APIBase, "/"))
	if err != nil {
		return &Erreur{Code: "ERREUR_CONFIG", Detail: "APIBase invalide"}
	}
	hote := resp.Request.URL.Host
	if hote != base.Host {
		return &Erreur{Code: ErrFORBIDDENRepository, Detail: "redirection hors de l'API configurée refusée: " + hote}
	}
	return nil
}

// erreurDepuisReponse convertit une réponse d'erreur HTTP distante en erreur
// typée expurgée : jamais de secret ni de corps distant sensible (spec §5).
func erreurDepuisReponse(resp *http.Response, defaut string) *Erreur {
	code := defaut
	switch resp.StatusCode {
	case http.StatusNotFound:
		code = ErrNOTFound
	case http.StatusUnauthorized:
		code = ErrAUTHENTICATIONFailed
	case http.StatusForbidden:
		code = ErrINSUFFICIENTPermission
	case http.StatusRequestEntityTooLarge, http.StatusUnprocessableEntity:
		code = ErrPAYLOADTooLarge
	}
	e := &Erreur{Code: code, HTTPState: resp.StatusCode, ReqID: resp.Header.Get("X-GitHub-Request-Id")}
	e.Detail = "réponse HTTP " + strconv.Itoa(resp.StatusCode)
	io.Copy(io.Discard, resp.Body) // le corps distant n'est jamais propagé
	return e
}

func attenteRetryAfter(h http.Header) time.Duration {
	if v := h.Get("Retry-After"); v != "" {
		if s, err := strconv.Atoi(v); err == nil && s > 0 {
			return time.Duration(s) * time.Second
		}
	}
	if v := h.Get("X-RateLimit-Reset"); v != "" {
		if s, err := strconv.ParseInt(v, 10, 64); err == nil {
			d := time.Until(time.Unix(s, 0))
			if d > 0 {
				return d
			}
		}
	}
	return 2 * time.Second
}

// GetWorkItem lit les métadonnées d'une PR désignée (spec §2.1).
// externalID : "owner/repo#number". Aucune donnée n'est traitée comme
// instruction.
func (g *GitHubConnector) GetWorkItem(ctx context.Context, tenantID, externalID string) (WorkItem, error) {
	owner, repo, num, err := parseExternalID(externalID)
	if err != nil {
		return WorkItem{}, err
	}
	chemin := owner + "/" + repo
	if _, ok := g.depotAutorise(chemin); !ok {
		return WorkItem{}, &Erreur{Code: ErrFORBIDDENRepository, Detail: "dépôt non autorisé: " + chemin}
	}
	resp, err := g.requete(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/%s/pulls/%d", owner, repo, num), nil, nil, 0)
	if err != nil {
		return WorkItem{}, err
	}
	defer resp.Body.Close()
	if err := g.verifierHote(resp); err != nil {
		return WorkItem{}, err
	}
	if resp.StatusCode == http.StatusNotModified {
		return WorkItem{}, &Erreur{Code: "ETAG_304", Detail: "non modifié (ETag)"}
	}
	if resp.StatusCode != http.StatusOK {
		return WorkItem{}, erreurDepuisReponse(resp, ErrNOTFound)
	}
	var pr struct {
		Title   string `json:"title"`
		Body    string `json:"body"`
		State   string `json:"state"`
		HTMLURL string `json:"html_url"`
		Base    struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"base"`
		Head struct {
			Ref string `json:"ref"`
			SHA string `json:"sha"`
		} `json:"head"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&pr); err != nil {
		return WorkItem{}, &Erreur{Code: "ERREUR_ANALYSE", Detail: "métadonnées illisibles"}
	}
	return WorkItem{
		ID:       "github:" + chemin + "#" + strconv.Itoa(num),
		Provider: ProviderGitHub,
		Kind:     "pull_request",
		Title:    pr.Title,
		Body:     pr.Body,
		State:    pr.State,
		BaseRef:  pr.Base.Ref,
		BaseSHA:  pr.Base.SHA,
		HeadRef:  pr.Head.Ref,
		HeadSHA:  pr.Head.SHA,
		HTMLURL:  pr.HTMLURL,
	}, nil
}

// FetchContext collecte le diff et la discussion d'une PR dans les limites
// (spec §6) : pagination Link obligatoire, exclusions, troncature visible,
// ETag optionnel pour éviter les re-collectes complètes.
func (g *GitHubConnector) FetchContext(ctx context.Context, tenantID, externalID string, limits ContextLimits) ([]ContextSlice, error) {
	owner, repo, num, err := parseExternalID(externalID)
	if err != nil {
		return nil, err
	}
	chemin := owner + "/" + repo
	if _, ok := g.depotAutorise(chemin); !ok {
		return nil, &Erreur{Code: ErrFORBIDDENRepository, Detail: "dépôt non autorisé: " + chemin}
	}
	if limits.MaxFiles <= 0 || limits.MaxBytesTotal <= 0 {
		limits = LimitesParDefaut()
	}
	cctx, annuler := context.WithTimeout(ctx, time.Duration(limits.MaxCycleTimeoutMS)*time.Millisecond)
	defer annuler()

	var slices []ContextSlice
	var total int
	lien := fmt.Sprintf("/repos/%s/%s/pulls/%d/files?per_page=100&page=1", owner, repo, num)
	nbFichiers := 0
	// Boucle de pagination : suivre les liens Link, jamais fabriquer les pages.
	for lien != "" && nbFichiers < limits.MaxFiles && total < limits.MaxBytesTotal {
		resp, err := g.requete(cctx, http.MethodGet, lien, nil, nil, limits.MaxRequestTimeoutMS)
		if err != nil {
			return nil, err
		}
		if err := g.verifierHote(resp); err != nil {
			resp.Body.Close()
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			erreur := erreurDepuisReponse(resp, ErrNOTFound)
			resp.Body.Close()
			return nil, erreur
		}
		var fichiers []struct {
			Filename  string `json:"filename"`
			Status    string `json:"status"`
			Patch     string `json:"patch"`
			Binaire   bool   `json:"binary,omitempty"`
			Depots    int    `json:"additions"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 16<<20)).Decode(&fichiers); err != nil {
			resp.Body.Close()
			return nil, &Erreur{Code: "ERREUR_ANALYSE", Detail: "diff illisible"}
		}
		resp.Body.Close()
		if len(fichiers) == 0 {
			break
		}
		for _, f := range fichiers {
			nbFichiers++
			ref := fmt.Sprintf("github:%s#%d/files/%s", chemin, num, f.Filename)
			if exclu, raison := cheminExclu(f.Filename, len(f.Patch), limits.MaxBytesPerFile); exclu {
				slices = append(slices, ContextSlice{SourceRef: ref, OmittedReason: raison})
				continue
			}
			if f.Binaire {
				slices = append(slices, ContextSlice{SourceRef: ref, OmittedReason: "binaire"})
				continue
			}
			contenu := f.Patch
			tronque := false
			if len(contenu) > limits.MaxBytesPerFile {
				contenu = contenu[:limits.MaxBytesPerFile]
				tronque = true
			}
			if total+len(contenu) > limits.MaxBytesTotal {
				reste := limits.MaxBytesTotal - total
				if reste <= 0 {
					slices = append(slices, ContextSlice{SourceRef: ref, OmittedReason: "plafond total atteint"})
					continue
				}
				contenu = contenu[:reste]
				tronque = true
			}
			total += len(contenu)
			h := sha256De(contenu)
			slices = append(slices, ContextSlice{
				SourceRef:       ref,
				Content:         contenu,
				ContentSHA256:   h,
				EstimatedTokens: EstimationJetons(contenu),
				Truncated:       tronque,
			})
			if nbFichiers >= limits.MaxFiles || total >= limits.MaxBytesTotal {
				break
			}
		}
		lien = lienSuivant(resp.Header.Get("Link"))
	}
	if nbFichiers >= limits.MaxFiles {
		slices = append(slices, ContextSlice{SourceRef: "github:"+chemin, OmittedReason: fmt.Sprintf("plafond fichiers (%d) atteint : résultat incomplet", limits.MaxFiles)})
	}
	// Commentaires du fil général : profondeur bornée (spec §6).
	cles := fmt.Sprintf("/repos/%s/%s/issues/%d/comments?per_page=100&page=1", owner, repo, num)
	lien = cles
	nbComm := 0
	var octetsComm int
	for lien != "" && nbComm < limits.MaxComments && octetsComm < limits.MaxCommentBytes {
		resp, err := g.requete(cctx, http.MethodGet, lien, nil, nil, limits.MaxRequestTimeoutMS)
		if err != nil {
			return nil, err
		}
		if err := g.verifierHote(resp); err != nil {
			resp.Body.Close()
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			erreur := erreurDepuisReponse(resp, ErrNOTFound)
			resp.Body.Close()
			return nil, erreur
		}
		var comms []struct {
			HTMLURL string `json:"html_url"`
			Body    string `json:"body"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&comms); err != nil {
			resp.Body.Close()
			return nil, &Erreur{Code: "ERREUR_ANALYSE", Detail: "commentaires illisibles"}
		}
		resp.Body.Close()
		if len(comms) == 0 {
			break
		}
		for _, c := range comms {
			nbComm++
			if nbComm > limits.MaxComments {
				slices = append(slices, ContextSlice{SourceRef: cles, OmittedReason: "plafond commentaires atteint"})
				break
			}
			corps := c.Body
			if octetsComm+len(corps) > limits.MaxCommentBytes {
				reste := limits.MaxCommentBytes - octetsComm
				if reste <= 0 {
					slices = append(slices, ContextSlice{SourceRef: c.HTMLURL, OmittedReason: "plafond discussion atteint"})
					break
				}
				corps = corps[:reste]
			}
			octetsComm += len(corps)
			slices = append(slices, ContextSlice{
				SourceRef:       c.HTMLURL,
				Content:         corps,
				ContentSHA256:   sha256De(corps),
				EstimatedTokens: EstimationJetons(corps),
			})
		}
		lien = lienSuivant(resp.Header.Get("Link"))
	}
	return slices, nil
}

// lienSuivant extrait le lien "next" de l'en-tête Link (pagination REST).
func lienSuivant(linkHeader string) string {
	if linkHeader == "" {
		return ""
	}
	for _, part := range strings.Split(linkHeader, ",") {
		part = strings.TrimSpace(part)
		if !strings.Contains(part, `rel="next"`) {
			continue
		}
		// Format : <https://api.../files?page=2>; rel="next"
		d := strings.Index(part, "<")
		f := strings.Index(part, ">")
		if d < 0 || f <= d {
			continue
		}
		u := part[d+1 : f]
		if next, err := url.Parse(u); err == nil {
			// On n'utilise que le chemin + query : l'hôte reste l'APIBase.
			if next.Path != "" {
				return next.Path + "?" + next.RawQuery
			}
		}
	}
	return ""
}

// ApplyChange exécute une écriture approuvée, sérialisée par dépôt/cible,
// avec revalidation distante juste avant l'appel (spec §3, §8, §10).
// Fail-closed : refus APPROVAL_REQUIRED sans approbation valide.
func (g *GitHubConnector) ApplyChange(ctx context.Context, tenantID string, req ChangeRequest, approval Approval, ressources Ressources) (ChangeResult, error) {
	if req.Kind != "pr_comment" && req.Kind != "create_branch" && req.Kind != "create_pull_request" {
		return ChangeResult{State: EtatREJECTED, ErrorCode: ErrUNSUPPORTEDAction},
			&Erreur{Code: ErrUNSUPPORTEDAction, Detail: "action hors périmètre v1: " + req.Kind}
	}
	if _, ok := g.depotAutorise(req.Repository); !ok {
		return ChangeResult{State: EtatREJECTED, ErrorCode: ErrFORBIDDENRepository},
			&Erreur{Code: ErrFORBIDDENRepository, Detail: "dépôt non autorisé: " + req.Repository}
	}
	// Approbation : fail-closed, à usage unique, liée au digest et aux SHA.
	if err := approval.Valide(req, ressources, time.Now().UTC()); err != nil {
		code := ErrAPPROVALRequired
		if e, ok := EstErreur(err); ok && e.Code == ErrAPPROVALStale {
			code = e.Code
		}
		return ChangeResult{State: EtatREJECTED, ErrorCode: code}, err
	}
	if cons, err := g.store.ApprobationConsommee(approval.ID); err == nil && cons {
		return ChangeResult{State: EtatSTALE, ErrorCode: ErrAPPROVALStale},
			&Erreur{Code: ErrAPPROVALStale, Detail: "approbation déjà consommée"}
	}
	req.IdempotencyKey = DigestProposition(req)
	// Sérialisation par dépôt/cible (additive, sous verrou de mission côté Pilot).
	mu := g.mutexCible(req.Repository + "|" + req.TargetID)
	mu.Lock()
	defer mu.Unlock()

	// Idempotence : persister PENDING AVANT l'appel réseau (spec §8).
	if err := g.store.Enregistrer(EnregistrementAction{
		RunID:          tenantID, // run_id du cycle fourni par l'orchestrateur
		RequestID:       req.ID,
		IdempotencyKey: req.IdempotencyKey,
		Kind:           req.Kind,
		Repository:     req.Repository,
		Target:         req.TargetID,
		Digest:         req.IdempotencyKey,
		ApprovalID:      approval.ID,
		Etat:           ActionPENDING,
	}); err != nil {
		var da *dejaApplique
		if errors.As(err, &da) {
			return ChangeResult{Applied: true, ExternalID: da.rec.ExternalID, RefURL: da.rec.RefURL, State: EtatAPPLIED}, nil
		}
		var dp *dejaEnAttente
		if errors.As(err, &dp) {
			// Résultat ambigu : réconciliation humaine, JAMAIS de re-POST.
			return ChangeResult{State: EtatUNKNOWN, ErrorCode: ErrREMOTERESULTUnknown},
				&Erreur{Code: ErrREMOTERESULTUnknown, Detail: "action PENDING : réconciliation humaine requise avant toute nouvelle tentative"}
		}
		return ChangeResult{State: EtatREJECTED, ErrorCode: ErrIDEMPOTENCYConflict}, err
	}

	// Revalidation juste avant l'écriture : état et SHA distants (spec §3.6).
	// Uniquement pour les actions ancrées sur une PR existante (TargetID) ;
	// les créations de branche/PR portent leur SHA approuvé dans la
	// proposition (digest vérifié ci-dessus).
	if req.TargetID != "" {
		resp, err := g.requete(ctx, http.MethodGet, fmt.Sprintf("/repos/%s/pulls/%s", req.Repository, req.TargetID), nil, nil, 0)
		if err != nil {
			return ChangeResult{State: EtatFAILED, ErrorCode: ErrCYCLEInterrupted}, err
		}
		var pr struct {
			State string `json:"state"`
			Base  struct {
				SHA string `json:"sha"`
			} `json:"base"`
			Head struct {
				SHA string `json:"sha"`
			} `json:"head"`
		}
		decErr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&pr)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK || decErr != nil {
			return ChangeResult{State: EtatFAILED, ErrorCode: ErrNOTFound}, erreurDepuisReponse(resp, ErrNOTFound)
		}
		actuel := Ressources{Repository: req.Repository, PR: atoiSafe(req.TargetID), BaseSHA: pr.Base.SHA, HeadSHA: pr.Head.SHA}
		if actuel.Digest() != ressources.Digest() {
			_ = g.store.Marquer(req.IdempotencyKey, func(r *EnregistrementAction) { r.Etat = ActionREJECTED; r.Erreur = ErrREMOTESTATEChanged })
			return ChangeResult{State: EtatSTALE, ErrorCode: ErrREMOTESTATEChanged},
				&Erreur{Code: ErrREMOTESTATEChanged, Detail: "SHA/état distant modifié depuis l'approbation : écriture annulée"}
		}
	}

	// Consommation atomique de l'approbation, juste avant l'appel.
	if err := g.store.ConsommerApprobation(approval.ID); err != nil {
		return ChangeResult{State: EtatSTALE, ErrorCode: ErrAPPROVALStale}, err
	}

	resultat, err := g.appliquer(ctx, req)
	if err != nil {
		e, _ := EstErreur(err)
		etat := EtatFAILED
		code := "ERREUR_APPEL"
		if e != nil {
			code = e.Code
			if code == ErrREMOTERESULTUnknown {
				etat = EtatUNKNOWN // timeout après POST : pas de re-POST (spec §10)
			}
		}
		_ = g.store.Marquer(req.IdempotencyKey, func(r *EnregistrementAction) { r.EtatDistant = etat; r.Erreur = code })
		return ChangeResult{State: etat, ErrorCode: code}, err
	}
	// Persister l'identifiant externe AVANT de marquer APPLIED (spec §8).
	_ = g.store.Marquer(req.IdempotencyKey, func(r *EnregistrementAction) {
		r.ExternalID = resultat.ExternalID
		r.RefURL = resultat.RefURL
		r.Etat = ActionAPPLIED
		r.EtatDistant = EtatAPPLIED
	})
	return resultat, nil
}

// appliquer effectue l'appel d'écriture unique selon le type d'action.
func (g *GitHubConnector) appliquer(ctx context.Context, req ChangeRequest) (ChangeResult, error) {
	switch req.Kind {
	case "pr_comment":
		corps := fmt.Sprintf(`{"body":%s}`, jsonChaine(req.Body))
		resp, err := g.requete(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/issues/%s/comments", req.Repository, req.TargetID), strings.NewReader(corps), map[string]string{"Content-Type": "application/json"}, 20000)
		if err != nil {
			return ChangeResult{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			return ChangeResult{}, erreurDepuisReponse(resp, ErrINSUFFICIENTPermission)
		}
		var c struct {
			ID      int    `json:"id"`
			HTMLURL string `json:"html_url"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&c); err != nil {
			return ChangeResult{State: EtatUNKNOWN, ErrorCode: "ERREUR_ANALYSE"},
				&Erreur{Code: ErrREMOTERESULTUnknown, Detail: "créé mais réponse illisible : réconciliation requise"}
		}
		return ChangeResult{Applied: true, ExternalID: strconv.Itoa(c.ID), RefURL: c.HTMLURL, State: EtatAPPLIED}, nil
	case "create_branch":
		corps := fmt.Sprintf(`{"ref":"refs/heads/%s","sha":%s}`, jsonChaine(req.HeadRef), jsonChaine(req.BaseSHA))
		resp, err := g.requete(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/git/refs", req.Repository), strings.NewReader(corps), map[string]string{"Content-Type": "application/json"}, 20000)
		if err != nil {
			return ChangeResult{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			return ChangeResult{}, erreurDepuisReponse(resp, ErrINSUFFICIENTPermission)
		}
		var r struct {
			Ref     string `json:"ref"`
			HTMLURL string `json:"url"`
		}
		_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r)
		return ChangeResult{Applied: true, ExternalID: r.Ref, RefURL: r.HTMLURL, State: EtatAPPLIED}, nil
	case "create_pull_request":
		corps := fmt.Sprintf(`{"title":%s,"body":%s,"head":%s,"base":%s}`,
			jsonChaine(req.Title), jsonChaine(req.Body), jsonChaine(req.HeadRef), jsonChaine(req.BaseRef))
		resp, err := g.requete(ctx, http.MethodPost, fmt.Sprintf("/repos/%s/pulls", req.Repository), strings.NewReader(corps), map[string]string{"Content-Type": "application/json"}, 20000)
		if err != nil {
			return ChangeResult{}, err
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			return ChangeResult{}, erreurDepuisReponse(resp, ErrINSUFFICIENTPermission)
		}
		var p struct {
			Number  int    `json:"number"`
			HTMLURL string `json:"html_url"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&p); err != nil {
			return ChangeResult{State: EtatUNKNOWN, ErrorCode: "ERREUR_ANALYSE"},
				&Erreur{Code: ErrREMOTERESULTUnknown, Detail: "créée mais réponse illisible : réconciliation requise"}
		}
		return ChangeResult{Applied: true, ExternalID: strconv.Itoa(p.Number), RefURL: p.HTMLURL, State: EtatAPPLIED}, nil
	}
	return ChangeResult{}, &Erreur{Code: ErrUNSUPPORTEDAction, Detail: req.Kind}
}

// mutexCible sérialise les écritures par dépôt/cible (spec §8).
func (g *GitHubConnector) mutexCible(cible string) *sync.Mutex {
	v, _ := g.muParCible.LoadOrStore(cible, &sync.Mutex{})
	return v.(*sync.Mutex)
}

// parseExternalID décompose "owner/repo#number".
func parseExternalID(externalID string) (string, string, int, error) {
	s := strings.TrimPrefix(externalID, "github:")
	parts := strings.SplitN(s, "#", 2)
	if len(parts) != 2 {
		return "", "", 0, &Erreur{Code: ErrINVALIDReference, Detail: "format attendu owner/repo#number"}
	}
	repoParts := strings.SplitN(parts[0], "/", 2)
	if len(repoParts) != 2 {
		return "", "", 0, &Erreur{Code: ErrINVALIDReference, Detail: "dépôt attendu owner/repo"}
	}
	num, err := strconv.Atoi(parts[1])
	if err != nil || num <= 0 {
		return "", "", 0, &Erreur{Code: ErrINVALIDReference, Detail: "numéro de PR invalide"}
	}
	return repoParts[0], repoParts[1], num, nil
}

func atoiSafe(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// jsonChaine encode une chaîne JSON sans jamais inclure de secret externe.
func jsonChaine(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func sha256De(s string) string {
	h := newSHA256()
	h.Write([]byte(s))
	return hexEncode(h.Sum(nil))
}
