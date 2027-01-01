// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

// Codec CNET v3 et dispatch de version (SPEC-COORD-ANNUAIRE-01 §9, Lot D de la
// mission M-COORD-MANAGER-ANNUAIRE-01, issue #158). Annexe securite v1
// revue (reception A_CORRIGER de la PR #169, point 1) : le nonce n est
// PLUS genere cote client ; il est EMIS PAR LE SERVEUR pour une connexion
// donnee (machine + allocation_id + connexion TCP, usage unique) via AntiRejeuV3.EmettreNonce.
// La preuve d identite reste une liaison HMAC-SHA-256 du secret de machine
// sur le contexte CANONIQUE de negociation (v, machine, cible, caps,
// allocation_id, session_id, lang, nonce, ts) : aucun parametre du HELLO n est
// transporte sans etre couvert. Anti-rejeu : un nonce emis n est consommable
// qu une seule fois, par la machine, pour l allocation_id et sur la connexion TCP qui l ont recu ;
// rejeu, reordonnancement ou emprunt de nonce = refus (ErrRejeu /
// ErrNonceInconnu). Fail-closed : v3 INACTIVE tant que le pilote n a pas
// active (const ActivationV3) ; aucun repli v3 -> v2 ; les decodeurs v2
// stricts restent inchanges. Loopback uniquement.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/fxamacker/cbor/v2"
)

const (
	CNETV3 = 3
	// ActivationV3 : FAUX par defaut. Le pilot seul active l admission v3
	// (decision consignee dans la mission). Le codec est testable hors service.
	ActivationV3 = false
	// FenêtreHorlogeV3 : fenêtre de validite du timestamp de negociation.
	FenêtreHorlogeV3 = 300 * time.Second
	// TaillePreuveV3 : HMAC-SHA-256 tronque a 32 octets (pleine sortie).
	TaillePreuveV3 = 32
	CapRail        = "coord.rail.session.v1"
	AccordV3       = 0x06 // accord v2 = 0x05 ; v3 = 0x06 (§9)
)

// PreambuleV3 : champs CBOR du HELLO v3. Reception stricte : aucun champ
// inconnu, aucune cle dupliquee, longueurs definies. Le champ nonce porte le
// nonce EMIS PAR LE SERVEUR pour cette connexion (jamais genere localement).
type PreambuleV3 struct {
	V            int      `cbor:"v"`
	Machine      string   `cbor:"machine"`
	Jeton        []byte   `cbor:"jeton"`
	Cible        string   `cbor:"cible"`
	Caps         []string `cbor:"caps"`
	AllocationID string   `cbor:"allocation_id"`
	Nonce        uint64   `cbor:"nonce"`
	Ts           int64    `cbor:"ts"` // secondes Unix, horloge serveur
	// Profil Rail uniquement : session fournie par l initiateur.
	SessionID []byte `cbor:"session_id,omitempty"`
	Lang      *uint  `cbor:"lang,omitempty"`
}

// contexteCanonique : map CBOR deterministe des parametres couverts.
func (p PreambuleV3) contexteCanonique() map[string]any {
	m := map[string]any{
		"v": p.V, "machine": p.Machine, "cible": p.Cible, "caps": p.Caps,
		"allocation_id": p.AllocationID, "nonce": p.Nonce, "ts": p.Ts,
	}
	if len(p.SessionID) > 0 {
		m["session_id"] = p.SessionID
	}
	if p.Lang != nil {
		m["lang"] = *p.Lang
	}
	return m
}

// PreuveV3 : HMAC-SHA-256(secret, contexte canonique). Le jeton de 32 octets
// reste le justificatif de decouverte v2 ; la preuve couvre les parametres.
func PreuveV3(secret []byte, p PreambuleV3) []byte {
	corps, _ := encModeV2.Marshal(p.contexteCanonique())
	mac := hmac.New(sha256.New, secret)
	mac.Write(corps)
	return mac.Sum(nil)
}

// PreambuleV3Signe : preambule + preuve transportes dans le meme corps CBOR
// sous la cle "preuve" (bstr 32).
type PreambuleV3Signé struct {
	PreambuleV3
	Preuve []byte `cbor:"preuve"`
}

// SignerPreambuleV3 : emission cote client (tests et vecteurs). Le nonce du
// preambule DOIT provenir d une emission serveur (EmettreNonce) : le client
// signe, il ne tire jamais le nonce.
func SignerPreambuleV3(p PreambuleV3, secret []byte) PreambuleV3Signé {
	return PreambuleV3Signé{PreambuleV3: p, Preuve: PreuveV3(secret, p)}
}

// nonceEmis : nonce serveur en attente de consommation, lie a la connexion
// (machine + allocation_id + connexion TCP) et horodate pour purge.
type nonceEmis struct {
	ts           int64
	allocationID string
	connexionID  string
}

// AntiRejeuV3 : emission serveur et consommation a usage unique des nonces,
// lies a la connexion TCP (machine + allocation_id + identifiant de connexion), plus cache des nonces
// consommes (rejeu). Fail-closed : nonce non emis, deja consomme ou emis
// pour une autre connexion = refus.
type AntiRejeuV3 struct {
	mu     sync.Mutex
	emis   map[string]map[uint64]nonceEmis // machine -> nonce -> {ts, allocationID}
	vus    map[string]map[uint64]int64     // machine -> nonce consomme -> ts
	horlge func() time.Time
}

func NouvelAntiRejeuV3() *AntiRejeuV3 {
	return &AntiRejeuV3{
		emis:   map[string]map[uint64]nonceEmis{},
		vus:    map[string]map[uint64]int64{},
		horlge: time.Now,
	}
}

var ErrRejeu = errors.New("v3 : rejeu ou nonce deja consomme")
var ErrHorloge = errors.New("v3 : timestamp hors fenetre")
var ErrPreuve = errors.New("v3 : preuve invalide")
var ErrV3Inactive = errors.New("v3 : admission inactive (decision pilote requise)")
var ErrNonceInconnu = errors.New("v3 : nonce non emis par le serveur ou lie a une autre connexion")

// EmettreNonce : emission SERVEUR d un nonce d usage unique, liee a la
// connexion TCP (machine, allocation_id, identifiant de connexion opaque attribue par le serveur a l acceptation). Le client n en genere jamais : il
// signe le preambule avec le nonce recu. Fail-closed : machine ou
// allocation_id ou connexion vides, ou echec du tirage crypto = erreur, jamais de repli.
func (r *AntiRejeuV3) EmettreNonce(machine, allocationID, connexionID string) (uint64, error) {
	if machine == "" || allocationID == "" || connexionID == "" {
		return 0, fmt.Errorf("v3 : emission de nonce exige machine et allocation_id")
	}
	now := r.horlge()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.emis[machine] == nil {
		r.emis[machine] = map[uint64]nonceEmis{}
	}
	r.purger(now, machine)
	var nonce uint64
	for i := 0; ; i++ {
		n, err := tirageNonceV3()
		if err != nil {
			return 0, fmt.Errorf("v3 : tirage du nonce : %w", err)
		}
		if _, pris := r.emis[machine][n]; !pris {
			nonce = n
			break
		}
		if i >= 8 {
			return 0, fmt.Errorf("v3 : collision de nonce improbable, emission refusee")
		}
	}
	r.emis[machine][nonce] = nonceEmis{ts: now.Unix(), allocationID: allocationID, connexionID: connexionID}
	return nonce, nil
}

// purger : retire les nonces emis et consommes expires de la machine.
// Verrou mu deja detenu par l appelant.
func (r *AntiRejeuV3) purger(now time.Time, machine string) {
	for n, e := range r.emis[machine] {
		if now.Sub(time.Unix(e.ts, 0)) > 2*FenêtreHorlogeV3 {
			delete(r.emis[machine], n)
		}
	}
	for n, ts := range r.vus[machine] {
		if now.Sub(time.Unix(ts, 0)) > 2*FenêtreHorlogeV3 {
			delete(r.vus[machine], n)
		}
	}
}

// consommer : preuve, fenetre horloge, provenance serveur du nonce (lie a la
// connexion machine + allocation_id + TCP effective) et unicite d usage. Le nonce consomme
// quitte les emis et entre dans les vus (rejeu detectable).
func (r *AntiRejeuV3) consommer(secret []byte, ps PreambuleV3Signé, connexionID string) error {
	if len(ps.Preuve) != TaillePreuveV3 {
		return ErrPreuve
	}
	if !hmac.Equal(ps.Preuve, PreuveV3(secret, ps.PreambuleV3)) {
		return ErrPreuve
	}
	now := r.horlge()
	if d := time.Duration(now.Unix()-ps.Ts) * time.Second; d > FenêtreHorlogeV3 || d < -FenêtreHorlogeV3 {
		return ErrHorloge
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.vus[ps.Machine] == nil {
		r.vus[ps.Machine] = map[uint64]int64{}
	}
	if r.emis[ps.Machine] == nil {
		r.emis[ps.Machine] = map[uint64]nonceEmis{}
	}
	r.purger(now, ps.Machine)
	if connexionID == "" {
		return fmt.Errorf("v3 : consommation exige un identifiant de connexion")
	}
	if _, vu := r.vus[ps.Machine][ps.Nonce]; vu {
		return ErrRejeu
	}
	e, ok := r.emis[ps.Machine][ps.Nonce]
	if !ok || e.allocationID != ps.AllocationID || e.connexionID != connexionID {
		return ErrNonceInconnu
	}
	delete(r.emis[ps.Machine], ps.Nonce)
	r.vus[ps.Machine][ps.Nonce] = ps.Ts
	return nil
}

// Vérifier : admission fail-closed PUIS consommation du nonce serveur.
func (r *AntiRejeuV3) Vérifier(secret []byte, ps PreambuleV3Signé, connexionID string) error {
	if !ActivationV3 {
		return ErrV3Inactive // fail-closed : codec present, admission fermee
	}
	return r.consommer(secret, ps, connexionID)
}

// EncoderPreambuleV3 : CNET + longueur u16 gros-boutiste + CBOR deterministe.
func EncoderPreambuleV3(ps PreambuleV3Signé) ([]byte, error) {
	corps, err := encModeV2.Marshal(ps)
	if err != nil {
		return nil, err
	}
	if len(corps) > 1024 {
		return nil, fmt.Errorf("preambule v3 hors bornes")
	}
	trame := make([]byte, 6, 6+len(corps))
	copy(trame, "CNET")
	binary.BigEndian.PutUint16(trame[4:6], uint16(len(corps)))
	return append(trame, corps...), nil
}

// DécoderPreambuleV3 : reception stricte du corps (fail-closed complet).
func DécoderPreambuleV3(corps []byte) (PreambuleV3Signé, error) {
	var ps PreambuleV3Signé
	if err := decModeV2.Unmarshal(corps, &ps); err != nil {
		return PreambuleV3Signé{}, err
	}
	if ps.V != CNETV3 || ps.Machine == "" || len(ps.Jeton) != 32 || ps.Cible == "" ||
		!capsValides(ps.Caps) || ps.AllocationID == "" || ps.Nonce == 0 || ps.Ts == 0 {
		return PreambuleV3Signé{}, fmt.Errorf("preambule v3 invalide")
	}
	if ps.SessionID != nil && len(ps.SessionID) != TailleSession {
		return PreambuleV3Signé{}, fmt.Errorf("session_id doit faire 16 octets")
	}
	return ps, nil
}

// decModeSonde : decodage du seul champ v sans exiger la connaissance des
// autres champs (le decodage STRICT de la version precede le decodage strict
// du preambule, §5).
var decModeSonde = func() cbor.DecMode {
	m, err := cbor.DecOptions{
		DupMapKey:        cbor.DupMapKeyEnforcedAPF,
		IndefLength:      cbor.IndefLengthForbidden,
		MaxArrayElements: 16,
		MaxMapPairs:      16,
	}.DecMode()
	if err != nil {
		panic(err)
	}
	return m
}()

// DispatchVersion : lit le corps CBOR de la longueur annoncee et distingue v2
// et v3 apres decodage STRICT de la version (§5). Aucun repli v3 -> v2.
func DispatchVersion(corps []byte) (int, error) {
	var sonde struct {
		V int `cbor:"v"`
	}
	if err := decModeSonde.Unmarshal(corps, &sonde); err != nil {
		return 0, fmt.Errorf("version illisible")
	}
	switch sonde.V {
	case CNETV2:
		return CNETV2, nil
	case CNETV3:
		return CNETV3, nil
	}
	return 0, fmt.Errorf("version inconnue : %d", sonde.V)
}

// AccordV3Données : accord 0x06 + longueur u16 + map CBOR {v, wire, profile,
// cap, session_id, source_id} (§9).
type AccordV3Données struct {
	V         int    `cbor:"v"`
	Wire      string `cbor:"wire"`
	Profile   int    `cbor:"profile"`
	Cap       string `cbor:"cap"`
	SessionID []byte `cbor:"session_id"`
	SourceID  uint32 `cbor:"source_id"`
	Lang      *uint  `cbor:"lang,omitempty"` // echo Rail uniquement
}

func EncoderAccordV3(a AccordV3Données) ([]byte, error) {
	corps, err := encModeV2.Marshal(a)
	if err != nil {
		return nil, err
	}
	if len(corps) > 1024 {
		return nil, fmt.Errorf("accord v3 hors bornes")
	}
	trame := []byte{AccordV3, byte(len(corps) >> 8), byte(len(corps))}
	return append(trame, corps...), nil
}

// tirageNonceV3 : tirage crypto reserve au SERVEUR (EmettreNonce). Le client
// ne genere jamais de nonce (annexe securite v1 revisee, PR #169).
func tirageNonceV3() (uint64, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(b[:]), nil
}

// verifierSansVerrou : qualifie la mecanique crypto en tests MAIS ne retire
// jamais le verrou d activation en service (le verrou vit dans Verifier et
// est la premiere ligne ; ce pont de test est la seule deviation, bornee aux
// tests du Lot D).
func vérifierSansVerrou(r *AntiRejeuV3, secret []byte, ps PreambuleV3Signé, connexionID string) error {
	return r.consommer(secret, ps, connexionID)
}
