# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-or-later
"""TCC v0.2 : cadrage binaire, sans stockage persistant."""
from dataclasses import dataclass
import socket
import struct
import zlib

VERSION = 1
PROFIL_LANG = 1
PROFIL_RAIL = 2
FORMAT_JSON = 2
HEADER = struct.Struct("!BBBBIQ16sIIBI")
HEADER_SIZE = HEADER.size
WIRE_MAX = 65535
CHARGE_MAX = WIRE_MAX - HEADER_SIZE - 4
RAIL_CHARGE_MAX = 5710


class ErreurTCC(ValueError):
    pass


def lire_exactement(conn: socket.socket, taille: int) -> bytes:
    if taille < 0:
        raise ValueError("taille négative")
    resultat = bytearray()
    while len(resultat) < taille:
        bloc = conn.recv(taille - len(resultat))
        if not bloc:
            raise EOFError("flux tronqué")
        resultat.extend(bloc)
    return bytes(resultat)


@dataclass(frozen=True)
class TrameTCC:
    sequence: int
    message_id: int
    session_id: bytes
    source_id: int
    destination_id: int
    opcode: int
    format: int
    payload: bytes


def _limite(profil: int) -> int:
    if profil == PROFIL_LANG:
        return CHARGE_MAX
    if profil == PROFIL_RAIL:
        return RAIL_CHARGE_MAX
    raise ErreurTCC("profil refusé")


def encoder_trame(t: TrameTCC, profil: int = PROFIL_LANG) -> bytes:
    if len(t.session_id) != 16:
        raise ErreurTCC("session_id : 16 octets exigés")
    if len(t.payload) > _limite(profil):
        raise ErreurTCC("charge hors limite")
    try:
        entete = HEADER.pack(VERSION, profil, 0, t.opcode, t.sequence,
                             t.message_id, t.session_id, t.source_id,
                             t.destination_id, t.format, len(t.payload))
    except struct.error as exc:
        raise ErreurTCC("champ hors plage") from exc
    brut = entete + t.payload
    return brut + struct.pack("!I", zlib.crc32(brut) & 0xffffffff)


def decoder_trame(brut: bytes, profil: int = PROFIL_LANG) -> TrameTCC:
    if len(brut) < HEADER_SIZE + 4:
        raise ErreurTCC("trame tronquée")
    version, profil_fil, flags, op, seq, mid, session, src, dst, fmt, n = HEADER.unpack_from(brut)
    if n > _limite(profil):
        raise ErreurTCC("charge hors limite")
    if len(brut) != HEADER_SIZE + n + 4:
        raise ErreurTCC("longueur incohérente")
    if zlib.crc32(brut[:-4]) & 0xffffffff != struct.unpack("!I", brut[-4:])[0]:
        raise ErreurTCC("CRC-32 invalide")
    if version != VERSION or flags != 0 or profil_fil != profil:
        raise ErreurTCC("version, flags ou profil refusé")
    return TrameTCC(seq, mid, session, src, dst, op, fmt,
                    brut[HEADER_SIZE:-4])


def lire_trame(conn: socket.socket, profil: int = PROFIL_LANG) -> tuple[TrameTCC, bytes]:
    entete = lire_exactement(conn, HEADER_SIZE)
    n = HEADER.unpack(entete)[-1]
    if n > _limite(profil):
        raise ErreurTCC("charge hors limite avant allocation")
    brut = entete + lire_exactement(conn, n + 4)
    return decoder_trame(brut, profil), brut


def valider_enveloppe(t: TrameTCC, session: bytes, source: int = 1,
                      destination: int = 0) -> None:
    if t.session_id != session or t.source_id != source or t.destination_id != destination:
        raise ErreurTCC("session ou identifiants de pair invalides")
