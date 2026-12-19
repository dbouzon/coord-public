// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Codec RAIL (profil 0x02) — capacité explicite et isolée (mission
// M-COORD-RAIL-NET-MIN-02, issue #174, travail D du plan v2 accepté).
// Même enveloppe TCC que LANG (45 octets d'en-tête + charge + CRC-32) :
// layout, champs et ordre gros-boutiste strictement identiques à
// EncoderTrameTCC/LireTrameTCC ; seul le profil (0x02), l'espace d'opcodes
// RAIL et le plafond métier de charge (5 710, spec II.2 v3.8) diffèrent.
//
// Isolation délibérée : les fonctions LANG de cnetv2.go ne sont ni modifiées
// ni appelées ici, et aucune connexion LANG n'accepte RAIL (réciproquement,
// LireTrameTCC rejette le profil 0x02, fail-closed, mission #170). Le
// raccordement opérationnel Python/Go n'est PAS démontré par ce codec seul.
package coordrail

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
	"net"
	"time"
)

// ProfilRail : profil RAIL de l'enveloppe TCC (Partie I.2).
const ProfilRail = 0x02

// RAILChargeMax : plafond métier RAIL, charge utile (spec II.2, v3.8) :
// 5 710 octets. Contrôlé à l'encodage ET avant allocation à la lecture.
const RAILChargeMax = 5_710

// Opcodes RAIL (Partie I.2) — machine-only sauf TRAME (texte LLM, II.11).
const (
	OpRailTrame   = 0x01
	OpRailData    = 0x02
	OpRailFindata = 0x03
	OpRailRecu    = 0x04
	OpRailManque  = 0x05
	OpRailRefus   = 0x06
)

// opcodesRailValides : espace d'opcodes fermé du profil RAIL (fail-closed).
func opcodesRailValides(op byte) bool {
	return op >= OpRailTrame && op <= OpRailRefus
}

// EncoderTrameTCCRail : sérialise une trame TCC de profil RAIL (0x02).
// Charge plafonnée à 5 710 octets ; session_id de 16 octets exigé ; opcode
// exigé dans l'espace RAIL fermé (verdict A_CORRIGER #175 : rejet à
// l'encodage, pas seulement à la lecture).
func EncoderTrameTCCRail(t TrameTCC) ([]byte, error) {
	if len(t.SessionID) != TailleSession {
		return nil, errors.New("trame TCC RAIL : session_id de 16 octets exigé")
	}
	if len(t.Payload) > RAILChargeMax {
		return nil, errors.New("trame TCC RAIL : charge > 5 710 octets (spec II.2)")
	}
	if !opcodesRailValides(t.Opcode) {
		return nil, errors.New("trame TCC RAIL : opcode hors espace RAIL à l'encodage")
	}
	out := make([]byte, 0, EntêteTCC+len(t.Payload)+CRC32Long)
	out = append(out, TCCVersion, ProfilRail, 0x00, t.Opcode)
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

// LireTrameTCCRail : lit exactement une trame TCC de profil RAIL dans le
// flux. Rejets fail-closed, ordre effectif : cadrage (io.ReadFull 45 octets),
// PAYLOAD_LENGTH > 5 710 refusé avant allocation, CRC-32 vérifié, puis
// version/flags, puis profil (0x02 exigé), puis opcode (espace RAIL fermé).
// Le parseur Python de référence (preuves/coord_rail11_stack, parse_frame)
// rejette E_FORMAT → E_VERSION → E_PROFIL → E_OPCODE → E_SESSION → E_TAILLE
// (5 710) → E_CRC : mêmes premiers rejets (troncation, taille avant
// allocation), contrôles d'intégrité équivalents. Toute trame invalide ou
// incomplète ferme la connexion. Retourne aussi les octets filaires complets.
//
// Fermeture sur erreur (verdict A_CORRIGER #175) : toute erreur retournee —
// troncature (io.ReadFull), PAYLOAD_LENGTH > 5 710, CRC-32, version/flags,
// profil, opcode — est definitive. Le lecteur ne consomme aucun etat et ne
// tient aucune reprise : l appelant DOIT fermer la connexion des l erreur
// (fail-closed, cohérent avec LireTrameTCC et le serveur : trame invalide ->
// coupure, aucun etat ne survit au rejet).
func LireTrameTCCRail(conn net.Conn) (TrameTCC, []byte, error) {
	var t TrameTCC
	_ = conn.SetReadDeadline(time.Now().Add(DélaiTrame))
	head := make([]byte, EntêteTCC)
	if _, err := io.ReadFull(conn, head); err != nil {
		return t, nil, err
	}
	n := binary.BigEndian.Uint32(head[41:45])
	if n > RAILChargeMax {
		return t, nil, errors.New("trame TCC RAIL : PAYLOAD_LENGTH > 5 710 avant allocation")
	}
	rest := make([]byte, int(n)+CRC32Long)
	if _, err := io.ReadFull(conn, rest); err != nil {
		return t, nil, err
	}
	raw := append(head, rest...)
	if crc32.ChecksumIEEE(raw[:len(raw)-CRC32Long]) != binary.BigEndian.Uint32(raw[len(raw)-CRC32Long:]) {
		return t, nil, errors.New("trame TCC RAIL : CRC-32 invalide")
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
		return t, nil, errors.New("trame TCC RAIL : version ou flags invalides")
	}
	if raw[1] != ProfilRail {
		return t, nil, errors.New("trame TCC RAIL : profil refuse (hors RAIL)")
	}
	if !opcodesRailValides(raw[3]) {
		return t, nil, errors.New("trame TCC RAIL : opcode hors espace RAIL")
	}
	return t, raw, nil
}
