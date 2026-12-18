// Package coordcommun : services communs COORD — lot T2 (raccordements).
//
// Ce module porte les contrats minimaux partagés par les modules COORD
// (Connect, Bridge, A2A). Il ne modifie aucun protocole figé et n'impose
// aucun codec, format filaire ou mécanisme d'authentification : ces
// éléments restent propres à chaque protocole.
//
// Décisions d'architecture : SPEC-COORD-COMMUN-01 v0.2, arbitrages
// A2/B2/C2/D2 actés par le pilote le 17/12/2026 (issue #146).
//
// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).
package coordcommun

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ---------------------------------------------------------------------------
// Identités et profils (admission)
// ---------------------------------------------------------------------------

// Tailles maximales des identités (garde-fou commun, fail-closed).
const (
	tailleMaxNom     = 64
	tailleMaxDomaine = 64
)

// Identite désigne un participant du bus COORD (demandeur ou service).
type Identite struct {
	Nom     string `json:"nom"`
	Domaine string `json:"domaine"`
}

// Valide vérifie que l'identité est utilisable en admission :
// nom et domaine non vides, bornés, sans espace ni séparateur de chemin.
func (i Identite) Valide() bool {
	if !utf8.ValidString(i.Nom) || !utf8.ValidString(i.Domaine) {
		return false
	}
	if i.Nom == "" || i.Domaine == "" {
		return false
	}
	if len(i.Nom) > tailleMaxNom || len(i.Domaine) > tailleMaxDomaine {
		return false
	}
	return identifiantAcceptable(i.Nom) && identifiantAcceptable(i.Domaine)
}

func identifiantAcceptable(s string) bool {
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
		case r == '-' || r == '_' || r == '.':
		default:
			return false
		}
	}
	return true
}

// Profil décrit un raccordement admis. JetonRef est une RÉFÉRENCE de jeton
// (chemin de fichier de confiance ou identifiant de secret), jamais le
// secret lui-même : les jetons ne transitent jamais par ce module.
type Profil struct {
	Identite Identite `json:"identite"`
	JetonRef string   `json:"jeton_ref"`
}

// Valide vérifie que le profil est admisible (identité valide et
// référence de jeton présente).
func (p Profil) Valide() bool {
	return p.Identite.Valide() && strings.TrimSpace(p.JetonRef) != ""
}

// Limites bornant une demande au moment de l'admission.
type Limites struct {
	TailleMaxDemande int64         `json:"taille_max_demande"` // octets, > 0 obligatoire
	DelaiMax         time.Duration `json:"delai_max"`          // délai d'exécution, 0 = illimité
}

// Valides vérifie que les limites sont armées (fail-closed : une limite
// de taille absente ou nulle est invalide).
func (l Limites) Valides() bool {
	return l.TailleMaxDemande > 0 && l.DelaiMax >= 0
}

// AdmettreProfil refuse un profil non admisible. Fail-closed.
func AdmettreProfil(p Profil) error {
	if !p.Identite.Valide() {
		return ErrProfilInvalide
	}
	if strings.TrimSpace(p.JetonRef) == "" {
		return ErrJetonInvalide
	}
	return nil
}

// ---------------------------------------------------------------------------
// Demandes et corrélation (admission, exécution, résultat = étapes distinctes)
// ---------------------------------------------------------------------------

// Demande admise, corrélée par un identifiant et l'empreinte de sa charge.
type Demande struct {
	Identifiant string `json:"identifiant"` // clé de corrélation, jamais vide
	Empreinte   string `json:"empreinte"`   // Empreinte256(charge), jamais vide
	Charge      []byte `json:"charge"`      // opaque, bornée par Limites
}

// Empreinte256 rend l'empreinte SHA-256 hexadécimale d'une charge.
func Empreinte256(charge []byte) string {
	s := sha256.Sum256(charge)
	return hex.EncodeToString(s[:])
}

// AdmettreDemande vérifie une demande au regard des limites : identifiant
// et empreinte présents, taille dans la borne. Fail-closed.
func AdmettreDemande(l Limites, d Demande) error {
	if !l.Valides() {
		return ErrProfilInvalide
	}
	if strings.TrimSpace(d.Identifiant) == "" {
		return ErrIdentifiantVide
	}
	if strings.TrimSpace(d.Empreinte) == "" {
		return ErrEmpreinteVide
	}
	if int64(len(d.Charge)) > l.TailleMaxDemande {
		return ErrLimiteTaille
	}
	return nil
}

// Correler vérifie qu'une réponse ou un accusé correspond bien à la
// demande attendue. Toute divergence (identifiant ou empreinte) est un
// conflit : la corrélation ne devine jamais.
func Correler(identifiant, empreinte, identifiantAttendu, empreinteAttendue string) error {
	if identifiant != identifiantAttendu || empreinte != empreinteAttendue {
		return ErrConflitIdentifiant
	}
	return nil
}

// ---------------------------------------------------------------------------
// Erreurs
// ---------------------------------------------------------------------------

var (
	// ErrProfilInvalide : profil de raccordement refusé à l'admission.
	ErrProfilInvalide = errors.New("coordcommun: profil invalide")
	// ErrJetonInvalide : référence de jeton absente ou vide.
	ErrJetonInvalide = errors.New("coordcommun: jeton invalide")
	// ErrIdentifiantVide : identifiant de corrélation absent.
	ErrIdentifiantVide = errors.New("coordcommun: identifiant vide")
	// ErrEmpreinteVide : empreinte de charge absente.
	ErrEmpreinteVide = errors.New("coordcommun: empreinte vide")
	// ErrLimiteTaille : charge hors des limites admises.
	ErrLimiteTaille = errors.New("coordcommun: limite de taille dépassée")
	// ErrReponsePerdue : le résultat n'est pas récupérable (le protocole
	// ou le distant l'a perdu) ; aucun renvoi automatique n'est décidé ici.
	ErrReponsePerdue = errors.New("coordcommun: réponse perdue")
	// ErrConflitIdentifiant : corrélation divergente ou identifiant déjà émis.
	ErrConflitIdentifiant = errors.New("coordcommun: conflit d'identifiant")
	// ErrDemandeurVide : mode service appelé sans demandeur.
	ErrDemandeurVide = errors.New("coordcommun: demandeur vide")
)

// ErreurTransport : erreur de transport propre au protocole. Le code est
// libre (codes CNET, codes HTTP, codes A2A...) : ce module ne les normalise pas.
type ErreurTransport struct {
	Protocole string // nom du protocole (ex. "cnet", "http-json", "a2a")
	Code      string // code d'erreur propre au protocole
	Cause     error  // cause sous-jacente, éventuellement nil
}

func (e *ErreurTransport) Error() string {
	if e.Cause != nil {
		return "coordcommun: transport " + e.Protocole + " (" + e.Code + ") : " + e.Cause.Error()
	}
	return "coordcommun: transport " + e.Protocole + " (" + e.Code + ")"
}

func (e *ErreurTransport) Unwrap() error { return e.Cause }

// Perdue indique si l'erreur de transport traduit une réponse perdue.
func (e *ErreurTransport) Perdue() bool { return errors.Is(e, ErrReponsePerdue) }

// ---------------------------------------------------------------------------
// Contrat de raccordement (T2)
// ---------------------------------------------------------------------------

// Recu accuse une demande émise.
type Recu struct {
	Identifiant string `json:"identifiant"`
}

// Reponse est le résultat consulté pour un identifiant.
type Reponse struct {
	Identifiant string `json:"identifiant"`
	Empreinte   string `json:"empreinte"`
	Charge      []byte `json:"charge"`
}

// Raccord est le contrat minimal commun de raccordement. Admission,
// exécution et résultat sont des étapes DISTINCTES :
//
//   - Admettre refuse profils et jetons invalides, demandes vides ou hors
//     limites ; elle n'émet jamais rien.
//   - Envoyer émet une demande DÉJÀ admise ; les échecs sont des
//     *ErreurTransport, jamais une décision de renvoi.
//   - Recevoir CONSULTE le résultat d'un envoi ; elle ne ré-exécute jamais
//     implicitement une demande, même après une reconnexion : la reprise
//     d'un effet incertain relève du contrat T3 et du pilote.
type Raccord interface {
	Admettre(ctx context.Context, profil Profil, demande Demande) error
	Envoyer(ctx context.Context, demande Demande) (Recu, error)
	Recevoir(ctx context.Context, identifiant string) (Reponse, error)
	Fermer() error
}

// ServiceAppel est la sémantique du mode service (option 1 du CR T1,
// éprouvée par la façade coord-connectd) : le service répond au nom d'un
// demandeur identifié. La charge et la réponse sont opaques ; le code est
// propre au protocole applicatif. Un demandeur vide est refusé.
type ServiceAppel func(ctx context.Context, demandeur string, charge []byte) (reponse []byte, code string, err error)
