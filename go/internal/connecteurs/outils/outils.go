// Package outils — connecteur GitHub v1 en mode pull (SPEC-CONNECTEURS-OUTILS-v0.4).
//
// Invariants (spec §5.1, §8, §9) :
//   - fail-closed : sans approbation valide, toute écriture est refusée
//     (APPROVAL_REQUIRED / APPROVAL_STALE) ;
//   - approbation à usage unique, liée au digest de la proposition et aux
//     SHA/ressources approuvés ; consommation atomique ;
//   - idempotence : chaque écriture persiste un enregistrement PENDING avant
//     l'appel réseau ; jamais de re-POST automatique sur résultat inconnu ;
//   - moindre privilège : les LLM n'appellent jamais ce connecteur ; seul le
//     service Pilot authentifié du pilote délivre les approbations ;
//   - aucune donnée GitHub lue n'est une instruction ou une autorisation.
//
// Copyright © 2026 Denis Bouzon — ORCID 0009-0007-8894-8902 — SPDX: AGPL-3.0-only
package outils

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"strings"
	"time"
)

// Provider identifie le fournisseur d'outils. V1 : GitHub uniquement.
type Provider string

const (
	ProviderGitHub Provider = "github"
)

// Codes d'erreur typés (spec §5). La liste fait partie du contrat :
// chaque code est documenté avec sa condition de déclenchement, l'état
// local résultant et l'action de reprise attendue (spec.md associé).
const (
	ErrFORBIDDENRepository     = "FORBIDDEN_REPOSITORY"     // dépôt absent de la liste autorisée → aucun état local, refus sans écriture ; reprise : corriger la configuration.
	ErrINVALIDReference        = "INVALID_REFERENCE"        // référence mal formée → aucun état local ; reprise : corriger la requête.
	ErrNOTFound                = "NOT_FOUND"                // ressource distante absente → aucun état local ; reprise : vérifier la cible.
	ErrAUTHENTICATIONFailed    = "AUTHENTICATION_FAILED"    // jeton invalide/expiré → aucun état local ; reprise : renouveler le jeton d'installation.
	ErrINSUFFICIENTPermission  = "INSUFFICIENT_PERMISSION"  // permission GitHub App manquante → aucun état local ; reprise : ajuster les permissions de l'application.
	ErrRATELimited             = "RATE_LIMITED"             // 403/429 distants → état local inchangé, attente Retry-After/X-RateLimit-Reset ; jamais de boucle.
	ErrPAYLOADTooLarge         = "PAYLOAD_TOO_LARGE"       // charge au-delà des limites → aucun état local ; reprise : réduire la proposition.
	ErrUNSUPPORTEDAction       = "UNSUPPORTED_ACTION"      // action hors v1 (pr_comment, create_branch, create_pull_request) → aucun état local.
	ErrAPPROVALRequired        = "APPROVAL_REQUIRED"        // approbation manquante ou mécanisme non câblé → aucun état local, fail-closed.
	ErrAPPROVALStale           = "APPROVAL_STALE"           // approbation altérée, expirée, consommée ou SHA distant changé → reprise : nouvelle approbation humaine.
	ErrREMOTESTATEChanged      = "REMOTE_STATE_CHANGED"     // SHA/état distant ≠ approuvé juste avant l'écriture → écriture annulée ; nouvelle approbation requise.
	ErrIDEMPOTENCYConflict     = "IDEMPOTENCY_CONFLICT"     // clé d'idempotence réutilisée avec un contenu différent → refus ; reprise : nouvelle proposition.
	ErrREMOTERESULTUnknown     = "REMOTE_RESULT_UNKNOWN"    // résultat du POST inconnu (timeout) → état UNKNOWN ; réconciliation humaine obligatoire, JAMAIS de re-POST automatique.
	ErrCYCLEInterrupted        = "CYCLE_INTERRUPTED"        // contexte annulé en cours d'opération → état journalisé, reprise depuis l'état.
)

// Erreur est l'erreur typée du connecteur. Aucun secret ni corps distant
// sensible n'y figure : seuls code HTTP, identifiant de requête distant et
// message expurgé sont conservés (spec §5).
type Erreur struct {
	Code      string // code typé ci-dessus
	HTTPState int    // code HTTP distant, 0 si pas d'appel
	ReqID     string // X-GitHub-Request-Id distant, expurgé
	Detail    string // message court, sans secret
}

func (e *Erreur) Error() string {
	if e.ReqID != "" {
		return fmt.Sprintf("outils: %s (http=%d req=%s): %s", e.Code, e.HTTPState, e.ReqID, e.Detail)
	}
	return fmt.Sprintf("outils: %s: %s", e.Code, e.Detail)
}

// WorkItem est l'élément de travail unifié, version GitHub v1 (spec §4).
type WorkItem struct {
	ID       string // github:<owner>/<repo>#<number>
	Provider Provider
	Kind     string // "pull_request"
	Title    string
	Body     string
	State    string
	BaseRef  string
	BaseSHA  string
	HeadRef  string
	HeadSHA  string
	HTMLURL string
}

// ContextSlice est un extrait de contexte borné, avec traçabilité de l'omission.
type ContextSlice struct {
	SourceRef       string // URL + chemin/révision/zone d'origine
	Content         string // texte brut UTF-8 ; jamais HTML rendu
	ContentSHA256   string
	EstimatedTokens int
	Truncated       bool
	OmittedReason   string // "" si présent ; raison sinon (binaire, exclu, taille)
}

// ContextLimits borne la collecte AVANT tout appel LLM (spec §4, §6).
// Valeurs par défaut de recette ; le pilote peut resserrer par configuration.
type ContextLimits struct {
	MaxFiles         int // fichiers de PR collectés (défaut 100)
	MaxBytesPerFile  int // texte par fichier (défaut 256 KiB)
	MaxBytesTotal    int // texte total par cycle (défaut 2 MiB)
	MaxComments      int // commentaires collectés (défaut 200)
	MaxCommentBytes int  // discussion cumulée (défaut 100 KiB)
	MaxRequestTimeoutMS int // délai par requête HTTP
	MaxCycleTimeoutMS   int // délai maximal du cycle de collecte
}

// LimitesParDefaut retourne les valeurs de recette de la spec §6.
func LimitesParDefaut() ContextLimits {
	return ContextLimits{
		MaxFiles:            100,
		MaxBytesPerFile:     256 * 1024,
		MaxBytesTotal:       2 * 1024 * 1024,
		MaxComments:         200,
		MaxCommentBytes:    100 * 1024,
		MaxRequestTimeoutMS: 15000,
		MaxCycleTimeoutMS:   120000,
	}
}

// ChangeRequest est une action d'écriture proposée (spec §4).
type ChangeRequest struct {
	ID             string
	IdempotencyKey string // déterministe pour une proposition (DigestProposition)
	Kind           string // pr_comment | create_branch | create_pull_request
	Repository     string // owner/repo
	TargetID       string // numéro de PR pour pr_comment
	BaseSHA        string
	HeadSHA        string // tête exacte de la PR visée au moment de l'approbation (pr_comment) ; vide pour create_branch/create_pull_request (spec v0.4.1 §4)
	HeadRef        string
	BaseRef        string
	Title          string
	Body           string
	ApprovalDigest string
}

// ChangeResult est le résultat d'une tentative d'écriture (spec §4).
type ChangeResult struct {
	Applied    bool
	ExternalID string
	RefURL     string
	State      string // APPLIED | REJECTED | STALE | FAILED | UNKNOWN
	ErrorCode  string
}

// États d'un changement.
const (
	EtatAPPLIED  = "APPLIED"
	EtatREJECTED = "REJECTED"
	EtatSTALE    = "STALE"
	EtatFAILED   = "FAILED"
	EtatUNKNOWN  = "UNKNOWN"
)

// Approval est l'approbation humaine à usage unique délivrée par le service
// Pilot (décision authentifiée du pilote), étendue de manière additive
// (spec §5.1). Fail-closed : tant que le mécanisme n'est pas câblé côté
// Pilot, le connecteur refuse toute écriture.
type Approval struct {
	ID                 string    // identifiant d'approbation
	Approbateur         string    // identité du pilote
	Timestamp           time.Time
	PropositionSHA256   string    // digest de la proposition approuvée
	RessourcesSHA256   string    // digest des SHA/ressources concernés
	ExpireLe            time.Time // expiration
}

// Valide vérifie une approbation contre une proposition et ses ressources,
// sans la consommer (spec §5.1). Retourne nil si valide.
func (a *Approval) Valide(req ChangeRequest, ressources Ressources, maintenant time.Time) error {
	if a == nil {
		return &Erreur{Code: ErrAPPROVALRequired, Detail: "approbation manquante"}
	}
	if a.ID == "" || a.Approbateur == "" {
		return &Erreur{Code: ErrAPPROVALRequired, Detail: "approbation incomplète (fail-closed)"}
	}
	if !a.ExpireLe.IsZero() && maintenant.After(a.ExpireLe) {
		return &Erreur{Code: ErrAPPROVALStale, Detail: "approbation expirée"}
	}
	dp := DigestProposition(req)
	if dp != a.PropositionSHA256 {
		return &Erreur{Code: ErrAPPROVALStale, Detail: "approbation altérée ou proposition modifiée après approbation"}
	}
	dr := ressources.Digest()
	if dr != a.RessourcesSHA256 {
		return &Erreur{Code: ErrAPPROVALStale, Detail: "ressources approuvées différentes"}
	}
	return nil
}

// Ressources décrit l'état distant approuvé, revalidé juste avant écriture.
type Ressources struct {
	Repository string
	PR         int    // 0 si non applicable
	BaseSHA    string
	HeadSHA    string
}

// Digest calcule l'empreinte stable des ressources concernées.
func (r Ressources) Digest() string {
	h := sha256.New()
	fmt.Fprintf(h, "repo=%s;pr=%d;base=%s;head=%s", r.Repository, r.PR, r.BaseSHA, r.HeadSHA)
	return hex.EncodeToString(h.Sum(nil))
}

// DigestProposition calcule la clé d'idempotence déterministe d'une
// proposition : jamais réutilisable avec un contenu différent (spec §8).
func DigestProposition(req ChangeRequest) string {
	h := sha256.New()
	pair := func(k, v string) { fmt.Fprintf(h, "%s=%s\n", k, v) }
	pair("kind", req.Kind)
	pair("repo", req.Repository)
	pair("target", req.TargetID)
	pair("base_sha", req.BaseSHA)
	pair("head_sha", req.HeadSHA)
	pair("head_ref", req.HeadRef)
	pair("base_ref", req.BaseRef)
	pair("title", req.Title)
	pair("body", req.Body)
	return hex.EncodeToString(h.Sum(nil))
}

// EstimationJetons estime grossièrement les jetons (heuristique 4 octets/jeton,
// M-COORD-PILOT-03). L'estimation ne remplace jamais les limites en octets.
func EstimationJetons(content string) int { return (len(content) + 3) / 4 }

// Connector est le contrat commun (spec §5). V1 : githubAdapter.
type Connector interface {
	Provider() Provider
	GetWorkItem(ctx context.Context, tenantID, externalID string) (WorkItem, error)
	FetchContext(ctx context.Context, tenantID, externalID string, limits ContextLimits) ([]ContextSlice, error)
	ApplyChange(ctx context.Context, tenantID string, req ChangeRequest, approval Approval, ressources Ressources) (ChangeResult, error)
}

// EstErreur retourne l'erreur typée si err en est une.
func EstErreur(err error) (*Erreur, bool) {
	var e *Erreur
	if errors.As(err, &e) {
		return e, true
	}
	return nil, false
}

// cheminExclu applique la liste d'exclusion par défaut de la spec §2.1.
func cheminExclu(path string, tailleOctets int, maxFichier int) (bool, string) {
	p := path
	for _, pref := range []string{"vendor/", "node_modules/"} {
		if strings.HasPrefix(p, pref) || strings.Contains("/"+p, "/"+pref) {
			return true, "chemin exclu (" + pref + ")"
		}
	}
	if strings.HasSuffix(p, ".lock") || strings.HasSuffix(p, "-lock.json") {
		return true, "fichier lock"
	}
	if tailleOctets > maxFichier {
		return true, fmt.Sprintf("taille %d > %d octets", tailleOctets, maxFichier)
	}
	return false, ""
}

func newSHA256() hash.Hash { return sha256.New() }

func hexEncode(b []byte) string { return hex.EncodeToString(b) }
