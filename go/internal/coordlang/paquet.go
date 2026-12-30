// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordlang : bus COORD Lang v0.6 (spec "Coord Lang v0.6", 11/12/2026).
// Fail-closed : toute erreur de validation produit un rejet code, jamais de
// reprise au mieux. Aucun appel reseau dans ce package (le serveur HTTP vit
// dans serveur.go, en loopback). Aucune cle, aucun secret en clair.
package coordlang

import (
	"coordengine/internal/jcs"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// Version du langage (§14) et algorithme d'empreinte (§3.2).
const (
	LangVersion     = "0.6"
	LangVersion08   = "0.8" // Contrat Python 0.8, admis uniquement sur configuration explicite.
	LangVersion07   = "0.7" // Coord Lang v0.7 draft (annuaire live, SPEC v0.7 §0)
	AlgoEmpreinte   = "sha256-jcs"
	TailleMaxPaquet = 1 << 20 // 1 Mio, spec §3
)

// Intentions (vocabulaire ferme, §3.1).
const (
	IntentionContribution   = "CONTRIBUTION"
	IntentionVerdict        = "VERDICT"
	IntentionDemande        = "DEMANDE"
	IntentionInfo           = "INFO"
	IntentionEchecTechnique = "ECHEC_TECHNIQUE"
	IntentionGouvernance    = "GOUVERNANCE"
)

var intentionsConnues = map[string]bool{
	IntentionContribution: true, IntentionVerdict: true, IntentionDemande: true,
	IntentionInfo: true, IntentionEchecTechnique: true, IntentionGouvernance: true,
}

// Adresses spec §3 : role@process ; diffusion = process seul.
var (
	roleProcessRe = regexp.MustCompile(`^[a-z0-9_-]{1,64}@[a-z0-9_-]{1,64}$`)
	processRe     = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)
	uuidRe        = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

// Paquet v0.6 : tous les champs obligatoires, aucun autre admis (§3).
type Paquet struct {
	ID          string `json:"id"`
	LangVersion string `json:"lang_version"`
	Tour        int64  `json:"tour"`
	Depart      string `json:"depart"`
	Arrivee     string `json:"arrivee"`
	Intention   string `json:"intention"`
	Horodatage  string `json:"horodatage"`
	Empreinte   string `json:"empreinte"`
	Payload     string `json:"payload"`
}

// EstDiffusion : arrivee designe un process seul (§3).
func (p *Paquet) EstDiffusion() bool {
	return !strings.Contains(p.Arrivee, "@") && processRe.MatchString(p.Arrivee)
}

// ProcessArrivee retourne le process de destination.
func (p *Paquet) ProcessArrivee() string {
	if i := strings.IndexByte(p.Arrivee, '@'); i >= 0 {
		return p.Arrivee[i+1:]
	}
	return p.Arrivee
}

// NouvelID : UUID v4 alloue par la tour pour ses reponses (§3 : id = UUID).
func NouvelID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic("entropie indisponible") // fail-closed : jamais d'ID devine
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// NormaliserPayload : les CRLF deviennent LF avant hachage et a l'emission (§3.2).
func NormaliserPayload(s string) string {
	return strings.ReplaceAll(s, "\r\n", "\n")
}

// EmpreinteJCS calcule sha256-jcs du tableau [id,tour,depart,arrivee,intention,payload]
// serialise selon la RFC 8785, payload normalise LF, horodatage et lang_version exclus.
func EmpreinteJCS(p Paquet) (string, error) {
	arr := []any{p.ID, p.Tour, p.Depart, p.Arrivee, p.Intention, NormaliserPayload(p.Payload)}
	can, err := jcs.Canonical(arr)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(can)
	return AlgoEmpreinte + ":" + hex.EncodeToString(sum[:]), nil
}

// VerifierEmpreinte : algorithme inconnu -> EMPREINTE_ALGO_INCONNU ;
// empreinte d'algorithme annonce mais incorrecte -> EMPREINTE_INVALIDE (§6).
func (p *Paquet) VerifierEmpreinte() *Rejet {
	prefix := AlgoEmpreinte + ":"
	if !strings.HasPrefix(p.Empreinte, prefix) {
		return RejetAlgoInconnu()
	}
	calc, err := EmpreinteJCS(*p)
	if err != nil {
		return RejetEmpreinteInvalide()
	}
	if calc != p.Empreinte {
		return RejetEmpreinteInvalide()
	}
	return nil
}

// ValiderForme verifie forme et taille (§6, ligne "forme et taille").
// Le poids brut du paquet est verifie cote serveur (lecteur limite a 1 Mio).
func (p *Paquet) ValiderForme() *Rejet {
	if !uuidRe.MatchString(p.ID) {
		return RejetFormatInvalide()
	}
	if p.LangVersion != LangVersion && p.LangVersion != LangVersion07 && p.LangVersion != LangVersion08 {
		return RejetFormatInvalide()
	}
	if p.Tour < 0 {
		return RejetFormatInvalide()
	}
	if !roleProcessRe.MatchString(p.Depart) {
		return RejetFormatInvalide()
	}
	if !roleProcessRe.MatchString(p.Arrivee) && !p.EstDiffusion() {
		return RejetFormatInvalide()
	}
	if !intentionsConnues[p.Intention] {
		return RejetIntentionInconnue()
	}
	if _, err := time.Parse(time.RFC3339, p.Horodatage); err != nil || !strings.HasSuffix(p.Horodatage, "Z") {
		return RejetFormatInvalide()
	}
	if !utf8.ValidString(p.Payload) {
		return RejetFormatInvalide()
	}
	if len(p.Payload) > TailleMaxPaquet {
		return RejetPayloadTropGros()
	}
	return nil
}

// erreur interne : paquet indecodable.
var ErrIndecodable = errors.New("paquet indecodable")
