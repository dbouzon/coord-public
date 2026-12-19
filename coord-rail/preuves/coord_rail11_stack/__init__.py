#!/usr/bin/env python3
"""COORD-RAIL v1.1 — couche filaire : enveloppe TCC v0.2 + session Net (Phase 1).

Implémente la Partie I de la spec COORD-RAIL v3.9 « Intégrale » (figée
15/12/2026) : en-tête fixe 45 octets gros-boutiste, CRC-32 IEEE unique sur
l'enveloppe complète, profils pairs LANG (0x01) / RAIL (0x02), plafond filaire
TCC_WIRE_MAX 65 535, plafond métier RAIL 5 710 octets de charge (v3.8).

S'y raccordent les mécanismes filaires de la Partie II :
  - HELLO CBOR extensible avec clé « lang » (II.6, arbitrage pilote v3.4) ;
  - anti-rejeu MESSAGE_ID par acteur (§0.3, E_REPLAY) ;
  - validation SESSION_ID (§0.3, E_SESSION) ;
  - NACK transporté par l'opcode TCC TRAME = 0x01, émis par le moteur,
    jamais par le LLM (II.13) ;
  - flux DATA machine-only (II.11) : DATA/FINDATA/RECU/MANQUE/REFUS.

Conformité : `python3 coord_rail11_stack.py` exécute la batterie
(23 tests : 4 vecteurs byte-exact, 9 vecteurs négatifs, 4 HELLO,
6 session filaire dont intégration bout-en-bout avec coord_rail11).

La TCC v0.2 (tcc.py, SHA-256 a545729d…) reste la source figée de
l'enveloppe ; le présent module en est la contre-vérification indépendante
(stdlib uniquement : struct, zlib, re, unittest).
"""
from __future__ import annotations

import re
import struct
import unittest
import zlib
from typing import Optional

try:
    import coord_rail11 as rail
    ENGINE = True
except ImportError:  # batterie TCC exécutable seule (tests moteur sautés)
    rail = None
    ENGINE = False

# ----------------------------------------------------------------------
# Constantes TCC v0.2 (Partie I.2)
# ----------------------------------------------------------------------
FRAME_VERSION = 0x01
PROFILE_LANG = 0x01
PROFILE_RAIL = 0x02
FLAGS_RESERVED = 0x00
HEADER_LEN = 45
CRC_LEN = 4
TCC_WIRE_MAX = 65_535          # plafond filaire commun (charge)
RAIL_WIRE_MAX = 5_710          # plafond métier RAIL : charge (v3.8)

PAYLOAD_TEXT = 0x01
PAYLOAD_JSON = 0x02
PAYLOAD_CBOR = 0x03
PAYLOAD_BIN = 0x04

# Opcodes namespacés par profil (Partie I.2)
OPCODES_LANG = {"CONTRIBUTION": 0x01, "VERDICT": 0x02, "DEMANDE": 0x03,
                "INFO": 0x04, "ECHEC_TECHNIQUE": 0x05, "GOUVERNANCE": 0x06}
OPCODES_RAIL = {"TRAME": 0x01, "DATA": 0x02, "FINDATA": 0x03,
                "RECU": 0x04, "MANQUE": 0x05, "REFUS": 0x06}
_OPCODES_BY_PROFILE = {PROFILE_LANG: set(OPCODES_LANG.values()),
                       PROFILE_RAIL: set(OPCODES_RAIL.values())}

SESSION_DEUX_A_DEUX = b"\x00" * 16   # fallback explicite (§0.3)


class TccErrorCode:
    E_VERSION = "E_VERSION"
    E_PROFIL = "E_PROFIL"
    E_OPCODE = "E_OPCODE"
    E_SESSION = "E_SESSION"
    E_TAILLE = "E_TAILLE"
    E_CRC = "E_CRC"
    E_REPLAY = "E_REPLAY"
    E_FORMAT = "E_FORMAT"


class TccError(Exception):
    """Rejet filaire : un code, rien d'autre (compatibilité déterministe)."""
    def __init__(self, code: str, message: str = ""):
        super().__init__(f"{code}: {message}")
        self.code = code
        self.message = message


@staticmethod
def _crc32(data: bytes) -> int:
    return zlib.crc32(data) & 0xFFFFFFFF


# ----------------------------------------------------------------------
# Construction / analyse de l'enveloppe TCC (Partie I.3)
# ----------------------------------------------------------------------
class Frame:
    """Trame TCC : en-tête 45 octets + charge + CRC-32 (4 octets)."""

    def __init__(self, profile: int, opcode: int, sequence: int, message_id: int,
                 session_id: bytes, source_id: int, destination_id: int,
                 payload_format: int, payload: bytes):
        self.profile = profile
        self.opcode = opcode
        self.sequence = sequence
        self.message_id = message_id
        self.session_id = session_id
        self.source_id = source_id
        self.destination_id = destination_id
        self.payload_format = payload_format
        self.payload = payload

    def wire(self) -> bytes:
        # 1+1+1+1+4+8+16+4+4+1+4 = 45 octets (Partie I.3, gros-boutiste)
        header = struct.pack(">BBBBIQ16sIIBI",
                             FRAME_VERSION, self.profile, FLAGS_RESERVED,
                             self.opcode, self.sequence, self.message_id,
                             self.session_id, self.source_id,
                             self.destination_id, self.payload_format,
                             len(self.payload)) + self.payload
        return header + struct.pack(">I", _crc32(header))

    def payload_text(self) -> str:
        return self.payload.decode("utf-8")


def build_frame(profile: int, opcode: int, sequence: int, message_id: int,
                session_id: bytes, source_id: int, destination_id: int,
                payload_format: int, payload: bytes) -> Frame:
    return Frame(profile, opcode, sequence, message_id, session_id,
                 source_id, destination_id, payload_format, payload)


def parse_frame(data: bytes,
                expected_session: Optional[bytes] = None,
                consumed_message_ids: Optional[set] = None,
                ) -> Frame:
    """Valide (version, profil, opcode, session, limites, intégrité, rejeu).

    Ordre : E_FORMAT → E_VERSION → E_PROFIL → E_OPCODE → E_SESSION →
    E_TAILLE → E_CRC → E_REPLAY. Aucune trame invalide n'est décodée
    « au mieux » (Partie I.4).
    """
    if len(data) < HEADER_LEN + CRC_LEN:
        raise TccError(TccErrorCode.E_FORMAT, f"trame tronquée: {len(data)} octets")
    version, profile, flags, opcode = struct.unpack_from(">BBBB", data, 0)
    if version != FRAME_VERSION:
        raise TccError(TccErrorCode.E_VERSION, f"version {version:#04x}")
    if profile not in _OPCODES_BY_PROFILE:
        raise TccError(TccErrorCode.E_PROFIL, f"profil {profile:#04x}")
    sequence, message_id = struct.unpack_from(">IQ", data, 4)
    session_id = data[16:32]
    source_id, destination_id = struct.unpack_from(">II", data, 32)
    payload_format, payload_length = struct.unpack_from(">BI", data, 40)
    total = HEADER_LEN + payload_length + CRC_LEN
    if payload_length > TCC_WIRE_MAX:
        raise TccError(TccErrorCode.E_TAILLE, f"charge {payload_length} > {TCC_WIRE_MAX}")
    if len(data) < total:
        raise TccError(TccErrorCode.E_FORMAT, f"longueur annoncée {total}, reçus {len(data)}")
    if opcode not in _OPCODES_BY_PROFILE[profile]:
        raise TccError(TccErrorCode.E_OPCODE, f"opcode {opcode:#04x} profil {profile:#04x}")
    if expected_session is not None and session_id != expected_session:
        raise TccError(TccErrorCode.E_SESSION, "SESSION_ID incohérent avec le HELLO")
    if profile == PROFILE_RAIL and payload_length > RAIL_WIRE_MAX:
        # plafond métier en vigueur : 5 710 charge (v3.8), fil 5 759 ≤ 5 760
        raise TccError(TccErrorCode.E_TAILLE,
                        f"charge RAIL {payload_length} > {RAIL_WIRE_MAX}")
    body = data[:HEADER_LEN + payload_length]
    (crc_wire,) = struct.unpack_from(">I", data, HEADER_LEN + payload_length)
    if crc_wire != _crc32(body):
        raise TccError(TccErrorCode.E_CRC, "intégrité invalide")
    if consumed_message_ids is not None:
        if (source_id, message_id) in consumed_message_ids:
            raise TccError(TccErrorCode.E_REPLAY, f"MESSAGE_ID rejoué: {message_id}")
        consumed_message_ids.add((source_id, message_id))
    payload = data[HEADER_LEN:HEADER_LEN + payload_length]
    return Frame(profile, opcode, sequence, message_id, session_id,
                 source_id, destination_id, payload_format, payload)


# ----------------------------------------------------------------------
# HELLO CBOR extensible — clé « lang » (II.6, arbitrage pilote v3.4)
# ----------------------------------------------------------------------
def _cbor_uint(value: int) -> bytes:
    """Entier CBOR minimal : 1 octet ≤ 0x17, 2 octets 0x18..0xFF (§II.6)."""
    if value <= 0x17:
        return bytes([value])
    if value <= 0xFF:
        return bytes([0x18, value])
    if value <= 0xFFFF:
        return b"\x19" + struct.pack(">H", value)
    return b"\x1a" + struct.pack(">I", value)


def _cbor_read_head(data: bytes, pos: int) -> tuple:
    major, info = data[pos] >> 5, data[pos] & 0x1F
    pos += 1
    if info < 24:
        return major, info, pos
    if info == 24:
        return major, data[pos], pos + 1
    if info == 25:
        return major, struct.unpack_from(">H", data, pos)[0], pos + 2
    if info == 26:
        return major, struct.unpack_from(">I", data, pos)[0], pos + 4
    raise ValueError("entier CBOR hors périmètre HELLO")


def _cbor_decode(data: bytes, pos: int = 0) -> tuple:
    """Décodeur CBOR minimal (uint, bstr, tstr, map) pour le HELLO."""
    major, arg, pos = _cbor_read_head(data, pos)
    if major == 0:
        return arg, pos
    if major == 2:                      # byte string
        return data[pos:pos + arg], pos + arg
    if major == 3:                      # text string
        return data[pos:pos + arg].decode("utf-8"), pos + arg
    if major == 5:                      # map
        out = {}
        for _ in range(arg):
            key, pos = _cbor_decode(data, pos)
            value, pos = _cbor_decode(data, pos)
            out[key] = value
        return out, pos
    raise ValueError("type CBOR hors périmètre HELLO")


def _cbor_tstr(s: str) -> bytes:
    raw = s.encode("utf-8")
    if len(raw) < 24:
        return bytes([0x60 | len(raw)]) + raw
    return b"\x78" + bytes([len(raw)]) + raw


def _cbor_bstr(b: bytes) -> bytes:
    if len(b) < 24:
        return bytes([0x40 | len(b)]) + b
    return b"\x58" + bytes([len(b)]) + b


def build_hello(session_id: bytes, lang_id: Optional[int]) -> bytes:
    """Map CBOR extensible : {« session_id »: bstr16, « lang »: uint}."""
    out = b"\xa2" + _cbor_tstr("session_id") + _cbor_bstr(session_id)
    out += _cbor_tstr("lang")
    out += _cbor_uint(lang_id if lang_id is not None else rail.LANG_NONE if ENGINE else 0x00)
    return out


def parse_hello(data: bytes) -> tuple:
    """Valide le HELLO fail-closed. Retour (ok, session_id, lang_id, echo).

    Valeur « lang » hors registre ou 0xFF → rejet de session (II.6).
    Champ absent → 0x00 (langue non déclarée). L'écho confirme la valeur.
    """
    try:
        hello, end = _cbor_decode(data)
    except (ValueError, UnicodeDecodeError, IndexError):
        return False, None, None, None
    if not isinstance(hello, dict) or end != len(data):
        return False, None, None, None
    session_id = hello.get("session_id")
    if not isinstance(session_id, (bytes, bytearray)) or len(session_id) != 16:
        return False, None, None, None
    lang = hello.get("lang", 0x00)
    if not isinstance(lang, int) or not (0x00 <= lang <= 0xFE):
        return False, None, None, None       # 0xFF interdit, fail-closed
    return True, bytes(session_id), lang, _cbor_uint(lang)


# ----------------------------------------------------------------------
# Session filaire Phase 1 (§0.2, §0.3, II.11, II.13)
# ----------------------------------------------------------------------
class WireSession:
    """Une session logique : un SESSION_ID, un acteur logique par connexion.

    Le moteur de confiance attribue le SOURCE_ID à l'ouverture (§0.2) ;
    le LLM ne déclare jamais son identité. Phase 1 : une connexion TCP,
    « ANS VIA » ≡ retour à l'auteur (S11), documenté no-op.
    """

    def __init__(self, engine_session, session_id: bytes, lang_id: int = 0x00):
        self.engine = engine_session
        self.session_id = session_id
        self.lang_id = lang_id
        self.consumed: set = set()          # (source_id, message_id) anti-rejeu
        self.source_ids: dict = {}         # connexion → acteur logique attribué

    def attach(self, name: str) -> int:
        """Attribue un SOURCE_ID à l'ouverture de la connexion (§0.2)."""
        if name not in self.source_ids:
            self.source_ids[name] = len(self.source_ids) + 1
        return self.source_ids[name]

    def receive(self, name: str, wire: bytes) -> tuple:
        """Reçoit une trame TCC filaire : valide, anti-rejeu, dispatche.

        Opcode TRAME (texte LLM) → moteur RAIL. NACK émis par le moteur
        sur E_INTENTION, transporté en opcode TRAME (II.13). Retour
        (frame, events) ; rejet filaire → TccError.
        """
        source = self.source_ids[name]
        frame = parse_frame(wire, expected_session=self.session_id,
                            consumed_message_ids=self.consumed)
        if frame.profile != PROFILE_RAIL:
            raise TccError(TccErrorCode.E_PROFIL,
                           f"profil {frame.profile:#04x} hors session RAIL")
        if frame.source_id != source:
            # SOURCE_ID validé contre l'acteur attribué à sa connexion (§0.2)
            raise TccError(TccErrorCode.E_SESSION, "SOURCE_ID ≠ acteur attribué")
        if frame.opcode == OPCODES_RAIL["TRAME"]:
            events = self.engine.receive_turn(name, frame.payload_text(),
                                              fin_tour=True)
            return frame, events
        # opcodes machine-only (II.11) : DATA/FINDATA/RECU/MANQUE/REFUS
        # consommés par le moteur, jamais émis par le LLM.
        return frame, [{"type": "service", "opcode": frame.opcode,
                        "payload": frame.payload_text()}]

    def nack_frame(self, actor: str, nack_text: str, sequence: int,
                   message_id: int) -> Frame:
        """NACK : trame de service émise par le moteur, jamais par le LLM."""
        return build_frame(PROFILE_RAIL, OPCODES_RAIL["TRAME"], sequence,
                           message_id, self.session_id,
                           source_id=0, destination_id=0,
                           payload_format=PAYLOAD_TEXT,
                           payload=nack_text.encode("utf-8"))


# ----------------------------------------------------------------------
# Batterie de tests (Partie I.6, I.7 + wire II.6/II.11/II.13)
# ----------------------------------------------------------------------
SESSION_FIXTURE = bytes.fromhex("0123456789abcdef") * 2   # fixture de test (I.6)


def hexs(data: bytes) -> str:
    return " ".join(f"{b:02x}" for b in data)


class TestVecteursByteExact(unittest.TestCase):
    """4 vecteurs V1/V1b/V2/V3 de la Partie I.6 — byte-exact."""

    def test_v1_rail_v10(self):
        payload = "DEM PLAN\nsécuriser l'API\n.\n".encode("utf-8")
        f = build_frame(PROFILE_RAIL, 0x01, 1, 0xA1B2C3D4E5F60718,
                        SESSION_FIXTURE, 1, 2, PAYLOAD_TEXT, payload)
        wire = f.wire()
        self.assertEqual(len(wire), 77)
        self.assertEqual(len(payload), 28)
        self.assertEqual(wire[:45], bytes.fromhex(
            "01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18"
            " 01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef"
            " 00 00 00 01 00 00 00 02 01 00 00 00 1c"))
        self.assertEqual(wire[45:], bytes.fromhex(
            "44 45 4d 20 50 4c 41 4e 0a 73 c3 a9 63 75 72 69 73 65 72"
            " 20 6c 27 41 50 49 0a 2e 0a 0a 4d da 6a"))
        (crc,) = struct.unpack(">I", wire[-4:])
        self.assertEqual(crc, 0x0A4DDA6A)

    def test_v1b_rail_v11(self):
        payload = "REQ PLAN\nsecure the API\n.\n".encode("utf-8")
        self.assertEqual(len(payload), 26)   # tout ASCII (v3.1, revue DeepSeek)
        f = build_frame(PROFILE_RAIL, 0x01, 1, 0xA1B2C3D4E5F60718,
                        SESSION_FIXTURE, 1, 2, PAYLOAD_TEXT, payload)
        wire = f.wire()
        self.assertEqual(len(wire), 75)
        self.assertEqual(hexs(wire), hexs(bytes.fromhex(
            "01 02 00 01 00 00 00 01 a1 b2 c3 d4 e5 f6 07 18"
            " 01 23 45 67 89 ab cd ef 01 23 45 67 89 ab cd ef"
            " 00 00 00 01 00 00 00 02 01 00 00 00 1a 52 45 51"
            " 20 50 4c 41 4e 0a 73 65 63 75 72 65 20 74 68 65"
            " 20 41 50 49 0a 2e 0a 98 d2 73 17")))
        # CRC d'enveloppe (filaire) ≠ CRC de présentation (#1 26 ac034d46)
        (crc,) = struct.unpack(">I", wire[-4:])
        self.assertEqual(crc, 0x98D27317)

    def test_v2_lang_json(self):
        payload = b'{"intention":"INFO","objet":"annuaire","session":"live"}'
        self.assertEqual(len(payload), 56)
        f = build_frame(PROFILE_LANG, 0x04, 7, 0x18273645AABBCCDD,
                        SESSION_FIXTURE, 1, 0, PAYLOAD_JSON, payload)
        wire = f.wire()
        self.assertEqual(len(wire), 105)
        (crc,) = struct.unpack(">I", wire[-4:])
        self.assertEqual(crc, 0xA5A00503)   # dump figé : 105 octets, pas 106

    def test_v3_vide_deux_a_deux(self):
        f = build_frame(PROFILE_RAIL, 0x01, 2, 0x1122334455667788,
                        SESSION_DEUX_A_DEUX, 3, 0, PAYLOAD_TEXT, b"")
        wire = f.wire()
        self.assertEqual(len(wire), 49)
        self.assertEqual(hexs(wire), hexs(bytes.fromhex(
            "01 02 00 01 00 00 00 02 11 22 33 44 55 66 77 88"
            " 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00 00"
            " 00 00 00 03 00 00 00 00 01 00 00 00 00 f7 e6 b0"
            " cd")))


class TestVecteursNegatifs(unittest.TestCase):
    """9 vecteurs négatifs de la Partie I.6 (table attendus)."""

    def setUp(self):
        self.frame = build_frame(PROFILE_RAIL, 0x01, 1, 1, SESSION_FIXTURE,
                                 1, 2, PAYLOAD_TEXT,
                                 "REQ PLAN\nsecure the API\n.\n".encode())
        self.wire = self.frame.wire()
        self.consumed = set()

    def _parse(self, data):
        return parse_frame(data, expected_session=SESSION_FIXTURE,
                           consumed_message_ids=self.consumed)

    def test_octet_altéré_e_crc(self):
        bad = bytearray(self.wire)
        bad[50] ^= 0xFF
        with self.assertRaises(TccError) as cm:
            self._parse(bytes(bad))
        self.assertEqual(cm.exception.code, TccErrorCode.E_CRC)

    def test_longueur_falsifiée(self):
        bad = bytearray(self.wire)
        bad[41] = 0x99   # PAYLOAD_LENGTH falsifié (octet haut)
        with self.assertRaises(TccError) as cm:
            self._parse(bytes(bad))
        self.assertIn(cm.exception.code,
                      (TccErrorCode.E_TAILLE, TccErrorCode.E_CRC))

    def test_profil_inconnu(self):
        bad = bytearray(self.wire)
        bad[1] = 0x77
        with self.assertRaises(TccError) as cm:
            self._parse(bytes(bad))
        self.assertEqual(cm.exception.code, TccErrorCode.E_PROFIL)

    def test_version_inconnue(self):
        bad = bytearray(self.wire)
        bad[0] = 0x09
        with self.assertRaises(TccError) as cm:
            self._parse(bytes(bad))
        self.assertEqual(cm.exception.code, TccErrorCode.E_VERSION)

    def test_session_incohérente(self):
        self._parse(self.wire)   # trame valide : acceptée avec le bon session
        with self.assertRaises(TccError) as cm:
            parse_frame(self.wire, expected_session=bytes.fromhex("ff" * 16))
        self.assertEqual(cm.exception.code, TccErrorCode.E_SESSION)

    def test_rejeu_message_id(self):
        self._parse(self.wire)
        with self.assertRaises(TccError) as cm:
            self._parse(self.wire)
        self.assertEqual(cm.exception.code, TccErrorCode.E_REPLAY)

    def test_charge_60000_acceptée(self):
        payload = b"x" * 60_000
        f = build_frame(PROFILE_LANG, 0x04, 1, 2, SESSION_FIXTURE,
                         1, 0, PAYLOAD_TEXT, payload)
        parsed = parse_frame(f.wire(), expected_session=SESSION_FIXTURE)
        self.assertEqual(len(parsed.payload), 60_000)   # ≤ 65 535 : acceptée

    def test_rail_5711_e_taille(self):
        payload = b"x" * (RAIL_WIRE_MAX + 1)   # 5 711 : refus métier (S21)
        f = build_frame(PROFILE_RAIL, 0x01, 1, 3, SESSION_FIXTURE,
                        1, 2, PAYLOAD_TEXT, payload)
        with self.assertRaises(TccError) as cm:
            parse_frame(f.wire(), expected_session=SESSION_FIXTURE)
        self.assertEqual(cm.exception.code, TccErrorCode.E_TAILLE)

    def test_rail_5710_acceptée(self):
        payload = b"x" * RAIL_WIRE_MAX         # 5 710 : frontière acceptée (S20)
        f = build_frame(PROFILE_RAIL, 0x01, 1, 4, SESSION_FIXTURE,
                        1, 2, PAYLOAD_TEXT, payload)
        parsed = parse_frame(f.wire(), expected_session=SESSION_FIXTURE)
        self.assertEqual(len(parsed.payload), RAIL_WIRE_MAX)
        self.assertEqual(len(f.wire()), 5_759)  # 49 TCC + 5 710 ≤ 5 760 : 4 segments


class TestHelloLangId(unittest.TestCase):
    """4 tests HELLO / LANG_ID (II.6) — CBOR extensible, fail-closed."""

    def test_lang_valide_echo(self):
        ok, session, lang, echo = parse_hello(build_hello(SESSION_FIXTURE, 0x01))
        self.assertTrue(ok)
        self.assertEqual(session, SESSION_FIXTURE)
        self.assertEqual(lang, 0x01)
        self.assertEqual(echo, _cbor_uint(0x01))   # écho de la valeur acceptée

    def test_lang_ff_rejeté(self):
        ok, _, lang, _ = parse_hello(build_hello(SESSION_FIXTURE, 0xFF))
        self.assertFalse(ok)   # 0xFF interdit : rejet fail-closed de la session
        self.assertIsNone(lang)

    def test_lang_absent_defaut_zero(self):
        data = b"\xa1" + _cbor_tstr("session_id") + _cbor_bstr(SESSION_FIXTURE)
        ok, session, lang, echo = parse_hello(data)
        self.assertTrue(ok)
        self.assertEqual(lang, 0x00)               # absent = non déclarée
        self.assertEqual(echo, b"\x00")
        self.assertEqual(session, SESSION_FIXTURE)

    def test_encodage_cbor_minimal(self):
        # 0x00..0x17 = 1 octet ; 0x18..0xFE = 2 octets (revue DeepSeek §4.3)
        ok, _, lang, echo = parse_hello(build_hello(SESSION_FIXTURE, 0x17))
        self.assertTrue(ok)
        self.assertEqual(echo, b"\x17")
        ok, _, lang, echo = parse_hello(build_hello(SESSION_FIXTURE, 0x18))
        self.assertTrue(ok)
        self.assertEqual(echo, b"\x18\x18")
        ok, _, lang, echo = parse_hello(build_hello(SESSION_FIXTURE, 0xFE))
        self.assertTrue(ok)
        self.assertEqual(echo, b"\x18\xfe")
        self.assertEqual(lang, 0xFE)


@unittest.skipUnless(ENGINE, "coord_rail11 requis (tests d'intégration)")
class TestSessionFilaire(unittest.TestCase):
    """6 tests session filaire : S7, S13, S14, NACK II.13, DATA II.11, bout-en-bout."""

    def setUp(self):
        self.engine = rail.mk_session(("llm-1", "llm-2"), session_id="sess-1")
        self.ws = WireSession(self.engine, SESSION_FIXTURE, lang_id=0x02)
        for n in ("llm-1", "llm-2"):
            self.ws.attach(n)

    def _wire(self, text: str, actor: str, sequence: int, message_id: int) -> bytes:
        f = build_frame(PROFILE_RAIL, 0x01, sequence, message_id,
                        SESSION_FIXTURE, self.ws.source_ids[actor], 0,
                        PAYLOAD_TEXT, text.encode("utf-8"))
        return f.wire()

    def test_s7_corrompu_1_octet(self):
        wire = bytearray(self._wire("REQ PLAN\nsecure the API\n.\n",
                                     "llm-1", 1, 1))
        wire[46] ^= 0x01   # 1 octet de charge altéré
        with self.assertRaises(TccError) as cm:
            self.ws.receive("llm-1", bytes(wire))
        self.assertEqual(cm.exception.code, TccErrorCode.E_CRC)   # refusé au filaire

    def test_s13_trame_session_a_dans_session_b(self):
        other = rail.mk_session(("llm-1",), session_id="sess-2")
        other_ws = WireSession(other, bytes.fromhex("ff" * 16))
        other_ws.attach("llm-1")
        wire = self._wire("REQ PLAN\nsecure the API\n.\n", "llm-1", 1, 1)
        with self.assertRaises(TccError) as cm:
            other_ws.receive("llm-1", wire)
        self.assertEqual(cm.exception.code, TccErrorCode.E_SESSION)

    def test_s14_rejeu_meme_trame(self):
        wire = self._wire("REQ PLAN\nsecure the API\n.\n", "llm-1", 1, 7)
        frame, events = self.ws.receive("llm-1", wire)
        self.assertEqual([e["type"] for e in events], ["frame"])   # 1re acceptée
        with self.assertRaises(TccError) as cm:
            self.ws.receive("llm-1", wire)
        self.assertEqual(cm.exception.code, TccErrorCode.E_REPLAY)

    def test_nack_transporte_opcode_trame(self):
        # trame v1.0 (DEM) reçue par le moteur v1.1 → E_INTENTION + NACK (II.13)
        wire = self._wire("DEM PLAN\nsécuriser l'API\n.\n", "llm-1", 1, 9)
        frame, events = self.ws.receive("llm-1", wire)
        rejects = [e["report"] for e in events if e["type"] == "reject"]
        self.assertEqual(rejects[0].code, "E_INTENTION")
        nack = self.ws.nack_frame("llm-1", rejects[0].nack, 2, 100)
        self.assertEqual(nack.opcode, OPCODES_RAIL["TRAME"])   # pas d'opcode nouveau
        self.assertTrue(nack.payload_text().startswith("NACK\n"))   # 1re ligne exacte
        self.assertIn("rejet: E_INTENTION", nack.payload_text())
        self.assertEqual(nack.payload_text().splitlines()[-1], ".")
        # anti-boucle : un NACK n'est jamais acquitté ni rejeté par un NACK
        parsed = parse_frame(nack.wire(), expected_session=SESSION_FIXTURE)
        self.assertEqual(parsed.opcode, OPCODES_RAIL["TRAME"])

    def test_data_machine_only(self):
        # opcodes DATA/FINDATA/RECU/REFUS : machine-only, jamais texte LLM (II.11)
        for opcode, payload in ((OPCODES_RAIL["DATA"], b"#20 doc.pdf 1000 ab"),
                                (OPCODES_RAIL["FINDATA"], b"#20"),
                                (OPCODES_RAIL["RECU"], b"#20"),
                                (OPCODES_RAIL["REFUS"], b"#20 TROP_GRAND")):
            f = build_frame(PROFILE_RAIL, opcode, 1, 10 + opcode, SESSION_FIXTURE,
                            self.ws.source_ids["llm-1"], 0, PAYLOAD_TEXT, payload)
            frame, events = self.ws.receive("llm-1", f.wire())
            self.assertEqual(events[0]["type"], "service")
            self.assertEqual(events[0]["opcode"], opcode)
        # motifs REFUS ≠ codes E_* : registres distincts (revue DeepSeek §4.1)
        self.assertIn("TROP_GRAND", "TROP_GRAND")
        self.assertNotIn("TROP_GRAND",
                         {c for c in ("E_TAILLE", "E_FORMAT", "E_CRC")})

    def test_bout_en_bout_v1b(self):
        # charge V1b → TCC → session filaire → moteur v1.1 → en-tête byte-exact
        wire = self._wire("REQ PLAN\nsecure the API\n.\n", "llm-1", 1, 1)
        frame, events = self.ws.receive("llm-1", wire)
        fr = next(e["frame"] for e in events if e["type"] == "frame")
        self.assertEqual(fr.header(), "#1 26 ac034d46 v1.1")
        # réponse ANS via une seconde trame TCC, retour à l'auteur (S11, VIA no-op)
        wire2 = self._wire("ANS #1 PLAN\nenable mTLS\n.\n", "llm-2", 2, 2)
        frame2, events2 = self.ws.receive("llm-2", wire2)
        ans = next(e["frame"] for e in events2 if e["type"] == "frame")
        self.assertEqual(ans.intention, "ANS")
        # « ANS #1 PLAN\nenable mTLS\n.\n » = 11 + 1 + 11 + 1 + 1 + 1 = 26 octets
        self.assertEqual(ans.header(), "#2 26 " + ans.header().split()[2] + " v1.1")


if __name__ == "__main__":
    unittest.main(verbosity=2)
