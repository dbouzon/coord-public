// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

// CNET v2 (patch SPEC-PATCH-COORD-NET-TCC-01, livraison v0.46) : négociation
// CBOR déterministe à deux fonctions (découverte sur 49152, données sur le
// port du connecteur), puis transport TCC v0.2 des paquets Lang.
// Fail-closed : version ou capacité incompatible, réponse tronquée, trame
// prématurée ou invalide ferment la connexion. Règles CBOR v2 : longueurs
// définies, clés comparées comme textes exacts, clés inconnues ou dupliquées
// rejetées, octets supplémentaires après l'objet rejetés ; les vecteurs
// émis utilisent l'encodage CBOR déterministe (entiers en représentation la
// plus courte, clés triées à l'octet).

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"net"
	"time"
	"unicode/utf8"

	"github.com/fxamacker/cbor/v2"
)

// Constantes CNET v2 / TCC v0.2.
const (
	CNETV2           = 2 // version unique de la négociation (arbitrage pilote 16/12/2026)
	CapDécouverte    = "coord.net.discovery.v1"
	CapAdmission     = "coord.lang.admission.v1"
	MaxCaps          = 8  // 1 à 8 capacités distinctes
	MaxCapUTF8       = 64 // octets UTF-8 par capacité
	WireTCC          = "tcc/0.2"
	TCCVersion       = 0x01 // version filaire de l'enveloppe
	ProfilLang       = 0x01 // profil LANG (premier jalon)
	OpContribution   = 0x01 // opcode LANG CONTRIBUTION
	OpDemande        = 0x03 // opcode LANG DEMANDE
	OpInfo           = 0x04 // opcode LANG INFO
	OpEchec          = 0x05 // opcode LANG ECHEC_TECHNIQUE
	FormatJSON       = 0x02 // format de charge JSON
	EntêteTCC        = 45   // en-tête fixe gros-boutiste
	CRC32Long        = 4
	TCCWireMax       = 65535                              // plafond filaire d'une trame TCC
	TCCChargeMax     = TCCWireMax - EntêteTCC - CRC32Long // 65 486, contrôlé avant allocation
	TailleSession    = 16                                 // session_id, bstr de 16 octets non tous nuls
	SourceInitiateur = 1                                  // SOURCE_ID de l'initiateur
	SourceConnecteur = 2                                  // SOURCE_ID du connecteur
	DestinationPair  = 0                                  // DESTINATION_ID dans les deux sens
	DélaiTrame       = 30 * time.Second                   // délais de données existants après la négociation
)

// Modes CBOR v2 : émission déterministe, réception stricte (fail-closed).
// Le plafond de 8 capacités est appliqué par capsValides (la bibliothèque
// exige MaxArrayElements >= 16).
var (
	encModeV2 = func() cbor.EncMode {
		m, err := cbor.CanonicalEncOptions().EncMode()
		if err != nil {
			panic(err) // fail-closed à l'initialisation
		}
		return m
	}()
	decModeV2 = func() cbor.DecMode {
		m, err := cbor.DecOptions{
			DupMapKey:         cbor.DupMapKeyEnforcedAPF, // clés dupliquées rejetées
			IndefLength:       cbor.IndefLengthForbidden, // longueurs définies exigées
			ExtraReturnErrors: cbor.ExtraDecErrorUnknownField,
			MaxArrayElements:  16,
			MaxMapPairs:       16,
		}.DecMode()
		if err != nil {
			panic(err) // fail-closed à l'initialisation
		}
		return m
	}()
)

// ---------------------------------------------------------------------------
// Préambule HELLO v2 : CNET + longueur u16 BE + corps CBOR de 1 à 1 024 octets.

// PreambuleV2 : champs CBOR du HELLO v2.
type PreambuleV2 struct {
	V       int      `cbor:"v"`
	Machine string   `cbor:"machine"`
	Jeton   []byte   `cbor:"jeton"`
	Cible   string   `cbor:"cible"`
	Caps    []string `cbor:"caps"`
}

func capsValides(caps []string) bool {
	if len(caps) < 1 || len(caps) > MaxCaps {
		return false
	}
	vus := map[string]bool{}
	for _, c := range caps {
		if !utf8.ValidString(c) || len(c) > MaxCapUTF8 || vus[c] {
			return false
		}
		vus[c] = true
	}
	return true
}

// EncoderPreambuleV2 : CNET + longueur u16 gros-boutiste + CBOR déterministe.
func EncoderPreambuleV2(p PreambuleV2) ([]byte, error) {
	if p.V != CNETV2 {
		return nil, errors.New("préambule v2 : v != 2")
	}
	if !utf8.ValidString(p.Machine) || p.Machine == "" || len(p.Machine) > 255 {
		return nil, errors.New("préambule v2 : machine vide ou invalide")
	}
	if len(p.Jeton) != 32 {
		return nil, errors.New("préambule v2 : jeton/secret de 32 octets exigé")
	}
	if !utf8.ValidString(p.Cible) || p.Cible == "" {
		return nil, errors.New("préambule v2 : cible vide ou invalide")
	}
	if !capsValides(p.Caps) {
		return nil, errors.New("préambule v2 : caps invalides (1 à 8 textes distincts de 64 octets max)")
	}
	corps, err := encModeV2.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(corps) < 1 || len(corps) > MaxPreambule {
		return nil, errors.New("préambule v2 : CBOR hors 1..1024 octets")
	}
	out := make([]byte, 0, 6+len(corps))
	out = append(out, Magie...)
	out = binary.BigEndian.AppendUint16(out, uint16(len(corps)))
	return append(out, corps...), nil
}

// LirePreambuleV2 : lecture bornée avec délai de négociation (5 s). Toute
// erreur (magie, longueur, CBOR strict, champs) est définitive.
func LirePreambuleV2(conn net.Conn) (PreambuleV2, error) {
	var p PreambuleV2
	_ = conn.SetReadDeadline(time.Now().Add(DelaiHello))
	head := make([]byte, 6)
	if _, err := io.ReadFull(conn, head); err != nil {
		return p, err
	}
	if string(head[:4]) != Magie {
		return p, errors.New("préambule v2 : magie != CNET")
	}
	n := binary.BigEndian.Uint16(head[4:6])
	if n == 0 || int(n) > MaxPreambule {
		return p, errors.New("préambule v2 : longueur hors limites")
	}
	corps := make([]byte, n)
	if _, err := io.ReadFull(conn, corps); err != nil {
		return p, err
	}
	if err := decModeV2.Unmarshal(corps, &p); err != nil {
		return p, err // clés inconnues/dupliquées, mauvais type, octets en trop
	}
	if p.V != CNETV2 || len(p.Jeton) != 32 || p.Machine == "" || p.Cible == "" || !capsValides(p.Caps) {
		return p, errors.New("préambule v2 : champs invalides")
	}
	return p, nil
}

// ---------------------------------------------------------------------------
// Accord v2 : 0x06 + longueur u16 BE + objet CBOR de 1 à 1 024 octets.

// AccordDécouverte : réponse v2 de la coordinatrice {v, cap}.
type AccordDécouverte struct {
	V   int    `cbor:"v"`
	Cap string `cbor:"cap"`
}

// AccordDonnées : réponse v2 du connecteur {v, wire, profile, cap, session_id}.
type AccordDonnées struct {
	V         int    `cbor:"v"`
	Wire      string `cbor:"wire"`
	Profile   int    `cbor:"profile"`
	Cap       string `cbor:"cap"`
	SessionID []byte `cbor:"session_id"`
}

func accordBytes(corps []byte, err error) ([]byte, error) {
	if err != nil {
		return nil, err
	}
	if len(corps) < 1 || len(corps) > MaxPreambule {
		return nil, errors.New("accord v2 : CBOR hors 1..1024 octets")
	}
	out := make([]byte, 0, 3+len(corps))
	out = append(out, Accord)
	out = binary.BigEndian.AppendUint16(out, uint16(len(corps)))
	return append(out, corps...), nil
}

// EncoderAccordDécouverte : accord de la fonction découverte.
func EncoderAccordDécouverte() ([]byte, error) {
	return accordBytes(encModeV2.Marshal(AccordDécouverte{V: CNETV2, Cap: CapDécouverte}))
}

// EncoderAccordDonnées : accord de la fonction données, session attribuée à
// l'ouverture (16 octets non tous nuls).
func EncoderAccordDonnées(session []byte) ([]byte, error) {
	if len(session) != TailleSession || bytes.Equal(session, make([]byte, TailleSession)) {
		return nil, errors.New("accord v2 : session_id de 16 octets non tous nuls exigé")
	}
	return accordBytes(encModeV2.Marshal(AccordDonnées{
		V: CNETV2, Wire: WireTCC, Profile: ProfilLang, Cap: CapAdmission, SessionID: session,
	}))
}

// LireAccordV2 : lit 0x06 + longueur + corps CBOR borné, délai de négociation.
// Le client valide la réponse entière avant sa première trame.
func LireAccordV2(conn net.Conn) ([]byte, error) {
	_ = conn.SetReadDeadline(time.Now().Add(DelaiHello))
	head := make([]byte, 3)
	if _, err := io.ReadFull(conn, head); err != nil {
		return nil, err
	}
	if head[0] != Accord {
		return nil, errors.New("accord v2 : premier octet != 0x06")
	}
	n := binary.BigEndian.Uint16(head[1:3])
	if n == 0 || int(n) > MaxPreambule {
		return nil, errors.New("accord v2 : longueur hors limites")
	}
	corps := make([]byte, n)
	if _, err := io.ReadFull(conn, corps); err != nil {
		return nil, err
	}
	return corps, nil
}

// DécoderAccordDécouverte : valide {v=2, cap=coord.net.discovery.v1}.
func DécoderAccordDécouverte(corps []byte) error {
	var a AccordDécouverte
	if err := decModeV2.Unmarshal(corps, &a); err != nil {
		return err
	}
	if a.V != CNETV2 || a.Cap != CapDécouverte {
		return errors.New("accord découverte : champs invalides")
	}
	return nil
}

// DécoderAccordDonnées : valide {v=2, wire=tcc/0.2, profile=1, cap, session_id}.
func DécoderAccordDonnées(corps []byte) (session []byte, err error) {
	var a AccordDonnées
	if err := decModeV2.Unmarshal(corps, &a); err != nil {
		return nil, err
	}
	if a.V != CNETV2 || a.Wire != WireTCC || a.Profile != ProfilLang || a.Cap != CapAdmission {
		return nil, errors.New("accord données : champs invalides")
	}
	if len(a.SessionID) != TailleSession || bytes.Equal(a.SessionID, make([]byte, TailleSession)) {
		return nil, errors.New("accord données : session_id invalide")
	}
	return a.SessionID, nil
}

// ---------------------------------------------------------------------------
// Trame TCC v0.2 : en-tête fixe 45 octets gros-boutiste + charge + CRC-32 IEEE.
//
//   0  version (0x01)   1 profil   2 flags (réservé 0)   3 opcode
//   4  séquence u32      8 message_id u64        16 session_id 16 octets
//  32 source_id u32     36 destination_id u32   40 format de charge
//  41 longueur de charge u32                    puis charge, puis CRC-32 BE

// TrameTCC : trame TCC du premier jalon (profil LANG).
type TrameTCC struct {
	Sequence  uint32
	MessageID uint64
	SessionID []byte
	SourceID  uint32
	DestID    uint32
	Opcode    byte
	Format    byte
	Payload   []byte
}

// EncoderTrameTCC : sérialise une trame (45 + charge + 4 octets au plus 65 535).
func EncoderTrameTCC(t TrameTCC) ([]byte, error) {
	if len(t.SessionID) != TailleSession {
		return nil, errors.New("trame TCC : session_id de 16 octets exigé")
	}
	if len(t.Payload) > TCCChargeMax {
		return nil, errors.New("trame TCC : charge > 65 486 octets")
	}
	out := make([]byte, 0, EntêteTCC+len(t.Payload)+CRC32Long)
	out = append(out, TCCVersion, ProfilLang, 0x00, t.Opcode)
	out = binary.BigEndian.AppendUint32(out, t.Sequence)
	out = binary.BigEndian.AppendUint64(out, t.MessageID)
	out = append(out, t.SessionID...)
	out = binary.BigEndian.AppendUint32(out, t.SourceID)
	out = binary.BigEndian.AppendUint32(out, t.DestID)
	out = append(out, t.Format)
	out = binary.BigEndian.AppendUint32(out, uint32(len(t.Payload)))
	out = append(out, t.Payload...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(out))
	return out, nil
}

// LireTrameTCC : lit exactement une trame TCC dans le flux (aucun balayage
// pour retrouver un en-tête). PAYLOAD_LENGTH > 65 486 est refusé avant
// allocation. Retourne aussi les octets filaires complets (retransmission
// exacte §9.1). Toute trame invalide ou incomplète ferme la connexion.
func LireTrameTCC(conn net.Conn) (TrameTCC, []byte, error) {
	var t TrameTCC
	_ = conn.SetReadDeadline(time.Now().Add(DélaiTrame))
	head := make([]byte, EntêteTCC)
	if _, err := io.ReadFull(conn, head); err != nil {
		return t, nil, err
	}
	n := binary.BigEndian.Uint32(head[41:45])
	if n > TCCChargeMax {
		return t, nil, errors.New("trame TCC : PAYLOAD_LENGTH > 65 486 avant allocation")
	}
	rest := make([]byte, int(n)+CRC32Long)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return t, nil, err
	}
	raw := append(head, rest...)
	if crc32.ChecksumIEEE(raw[:len(raw)-CRC32Long]) != binary.BigEndian.Uint32(raw[len(raw)-CRC32Long:]) {
		return t, nil, errors.New("trame TCC : CRC-32 invalide")
	}
	t = TrameTCC{
		Sequence:  binary.BigEndian.Uint32(raw[4:8]),
		MessageID: binary.BigEndian.Uint64(raw[8:16]),
		SessionID: append([]byte(nil), raw[16:32]...),
		SourceID:  binary.BigEndian.Uint32(raw[32:36]),
		DestID:    binary.BigEndian.Uint32(raw[36:40]),
		Opcode:    raw[3],
		Format:    raw[40],
		Payload:   append([]byte(nil), raw[EntêteTCC:EntêteTCC+int(n)]...),
	}
	if raw[0] != TCCVersion || raw[2] != 0x00 {
		return t, nil, errors.New("trame TCC : version ou flags invalides")
	}
	// Ordre effectif des rejets (documente, mission #170) : cadrage (io.ReadFull
	// de l entete 45 octets), PAYLOAD_LENGTH controle avant allocation, puis CRC-32
	// verifie, puis version/flags, puis profil LANG. Le parseur Python de
	// reference (preuves/coord_rail11_stack) rejete E_FORMAT, E_TAILLE, E_CRC,
	// E_SESSION/E_REPLAY : memes premiers rejets (troncation, taille), ordre
	// des controles d integrite equivalent, codes d erreur nommes.
	// Mission #170 : Net couvre le profil LANG (premier jalon). Tout profil
	// different, notamment RAIL 0x02, est rejete fail-closed sans generalisation.
	if raw[1] != ProfilLang {
		return t, nil, errors.New(`trame TCC : profil refuse (hors LANG)`)
	}
	return t, raw, nil
}

// ValiderEnveloppeTCC : session, côté émetteur, destination et profil LANG.
func ValiderEnveloppeTCC(t TrameTCC, session []byte) error {
	if !bytes.Equal(t.SessionID, session) {
		return errors.New("trame TCC : session incohérente")
	}
	if t.SourceID != SourceInitiateur || t.DestID != DestinationPair {
		return errors.New("trame TCC : SOURCE_ID/DESTINATION_ID invalides")
	}
	return nil
}
