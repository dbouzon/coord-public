// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

// Assertion signée mission-firefox (issue #299, docs/contrats/mission-firefox-assertion.md).
// Mécanisme tranché : Ed25519 (Go stdlib). Canonicalisation UNIQUE : JCS
// (coordengine/internal/jcs), identique à EmpreinteAppel. La passerelle seule
// émet et signe ; le client local (extension + Python de coord-plugin-firefoxe)
// relaie sans clé de signature ; le Manager vérifie avant TOUTE lecture ou
// action, et contrôle le propriétaire à chaque opération.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"coordengine/internal/jcs"
)

func sha256Sum(b []byte) []byte {
	s := sha256.Sum256(b)
	return s[:]
}

func hexEncode(b []byte) string { return hex.EncodeToString(b) }

// Codes figés de vérification d'assertion.
var (
	ErrAssertionMalformee   = errors.New("ASSERTION_MALFORMEE: assertion illisible")
	ErrAssertionSignature   = errors.New("ASSERTION_SIGNATURE_INVALIDE: signature Ed25519 refusée")
	ErrAssertionExpiree     = errors.New("ASSERTION_EXPIREE: expiration dépassée")
	ErrAssertionAudience    = errors.New("ASSERTION_AUDIENCE_INVALIDE: audience refusée")
	ErrAssertionOperation   = errors.New("ASSERTION_OPERATION_INVALIDE: opération refusée")
	ErrAssertionProprietaire = errors.New("ASSERTION_PROPRIETAIRE_INCONNU: propriétaire non reconnu")
)

// ChargeAssertion : contenu signé de l'assertion.
type ChargeAssertion struct {
	OwnerID       string `json:"owner_id"`
	Cle           string `json:"cle_idempotence"`
	Empreinte     string `json:"empreinte"`
	Audience      string `json:"audience"`
	Operation     string `json:"operation"`
	RequestID     string `json:"request_id"`
	ExpireLe      string `json:"expire_le"`
}

// Assertion : charge + signature Ed25519 (base64) sur la canonicalisation JCS
// de la charge.
type Assertion struct {
	Charge    ChargeAssertion `json:"charge"`
	Signature string          `json:"signature"`
}

// CanonicaliserCharge : JCS de la charge — seule forme signée acceptée.
// JCS ne s'applique qu'à des valeurs JSON décodées : la charge est d'abord
// sérialisée puis re-décodée en map[string]any avant canonicalisation.
func CanonicaliserCharge(c ChargeAssertion) ([]byte, error) {
	brut, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var v any
	if err := json.Unmarshal(brut, &v); err != nil {
		return nil, err
	}
	return jcs.Canonical(v)
}

// SignerAssertion : émission côté passerelle (clé privée réservée).
func SignerAssertion(clePrivee ed25519.PrivateKey, c ChargeAssertion) (string, error) {
	can, err := CanonicaliserCharge(c)
	if err != nil {
		return "", err
	}
	sig := ed25519.Sign(clePrivee, can)
	b, err := json.Marshal(Assertion{Charge: c, Signature: base64.StdEncoding.EncodeToString(sig)})
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// VerifierAssertion : vérification côté Manager AVANT toute opération.
// Contrôle cryptographique (Ed25519), expiration, audience, opération, et
// propriétaire attendu. Jamais de secret journalisé.
func VerifierAssertion(clePublique ed25519.PublicKey, brut, proprietaireAttendu, operationAttendue string, maintenant time.Time) error {
	var a Assertion
	if err := json.Unmarshal([]byte(brut), &a); err != nil {
		return ErrAssertionMalformee
	}
	sig, err := base64.StdEncoding.DecodeString(a.Signature)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return ErrAssertionMalformee
	}
	can, err := CanonicaliserCharge(a.Charge)
	if err != nil {
		return ErrAssertionMalformee
	}
	if !ed25519.Verify(clePublique, can, sig) {
		return ErrAssertionSignature
	}
	exp, err := time.Parse(time.RFC3339, a.Charge.ExpireLe)
	if err != nil || maintenant.After(exp) {
		return ErrAssertionExpiree
	}
	if a.Charge.Audience != "coordinatrice@systeme" {
		return ErrAssertionAudience
	}
	if a.Charge.Operation != operationAttendue {
		return ErrAssertionOperation
	}
	if a.Charge.OwnerID != proprietaireAttendu {
		return ErrAssertionProprietaire
	}
	return nil
}

// EmpreinteCanonique : empreinte JCS (sha256-jcs:) d'une valeur JSON décodée,
// même algorithme que EmpreinteAppel (appel.go).
func EmpreinteCanonique(v any) (string, error) {
	can, err := jcs.Canonical(v)
	if err != nil {
		return "", err
	}
	return "sha256-jcs:" + hexEncode(sha256Sum(can)), nil
}

// ClePubliqueDepuisHex : charge la clé publique Ed25519 (hex) fournie au Manager.
func ClePubliqueDepuisHex(hexKey string) (ed25519.PublicKey, error) {
	b, err := hexDecode(hexKey)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("ASSERTION_CLE_PUBLIQUE_INVALIDE: %d octets attendus", ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(b), nil
}

func hexDecode(s string) ([]byte, error) {
	if len(s)%2 != 0 {
		return nil, errors.New("hex impair")
	}
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		hi, ok1 := fromHex(s[2*i])
		lo, ok2 := fromHex(s[2*i+1])
		if !ok1 || !ok2 {
			return nil, errors.New("hex invalide")
		}
		out[i] = hi<<4 | lo
	}
	return out, nil
}

func fromHex(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
