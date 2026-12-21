# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-or-later
"""Qualification TCC v0.2 (mission M-COORD-CI-NET-TCC-PY-01, issue #197).

Tests unitaires du codec Python contre les invariants de la référence Go
(go/internal/coordrail/cnetv2.go) : en-tête 45 octets gros-boutiste, CRC-32
IEEE en queue, bornes LANG/RAIL contrôlées avant allocation, rejets
fail-closed (version, flags, profil, longueur, CRC), enveloppe.
"""
import socket
import struct
import unittest
import zlib

from coord_tcc import (CHARGE_MAX, ErreurTCC, HEADER_SIZE, PROFIL_LANG,
                       PROFIL_RAIL, RAIL_CHARGE_MAX, TrameTCC, decoder_trame,
                       encoder_trame, lire_trame, valider_enveloppe)

SESSION = bytes(range(16))


def trame(payload=b"bonjour", sequence=1, message_id=1, opcode=4,
          session=SESSION, source_id=1, destination_id=0, fmt=2):
    return TrameTCC(sequence, message_id, session, source_id,
                    destination_id, opcode, fmt, payload)


class TestEncodage(unittest.TestCase):

    def test_aller_retour(self):
        echantillons = [b"", b"bonjour", bytes(range(256)) * 40,
                        bytes((i * 7) & 0xFF for i in range(1000))]
        for payload in echantillons:
            brut = encoder_trame(trame(payload))
            self.assertEqual(len(brut), HEADER_SIZE + len(payload) + 4)
            t = decoder_trame(brut)
            self.assertEqual(t.payload, payload)
            self.assertEqual((t.sequence, t.message_id, t.session_id,
                             t.source_id, t.destination_id, t.opcode,
                             t.format), (1, 1, SESSION, 1, 0, 4, 2))
            # Rejeu du décodeur : même octets, même résultat.
            self.assertEqual(decoder_trame(brut).payload, payload)

    def test_en_tete_reference(self):
        # Octet 0 version, 1 profil, 2 flags, 3 opcode, 41..45 longueur, CRC en queue.
        brut = encoder_trame(trame(b"abc"))
        self.assertEqual(brut[0], 1)
        self.assertEqual(brut[1], PROFIL_LANG)
        self.assertEqual(brut[2], 0)
        self.assertEqual(struct.unpack("!I", brut[41:45])[0], 3)
        self.assertEqual(struct.unpack("!I", brut[-4:])[0],
                         zlib.crc32(brut[:-4]) & 0xFFFFFFFF)

    def test_session_invalide(self):
        for session in (b"", SESSION[:15], SESSION + b"x"):
            with self.assertRaises(ErreurTCC):
                encoder_trame(trame(session=session))

    def test_champ_hors_plage(self):
        with self.assertRaises(ErreurTCC):
            encoder_trame(trame(sequence=2 ** 32))
        with self.assertRaises(ErreurTCC):
            encoder_trame(trame(message_id=2 ** 64))

    def test_profil_inconnu(self):
        with self.assertRaises(ErreurTCC):
            encoder_trame(trame(), profil=7)


class TestBornes(unittest.TestCase):

    def test_lang(self):
        encoder_trame(trame(b"x" * CHARGE_MAX))
        with self.assertRaises(ErreurTCC):
            encoder_trame(trame(b"x" * (CHARGE_MAX + 1)))

    def test_rail(self):
        encoder_trame(trame(b"x" * RAIL_CHARGE_MAX), profil=PROFIL_RAIL)
        with self.assertRaises(ErreurTCC):
            encoder_trame(trame(b"x" * (RAIL_CHARGE_MAX + 1)),
                          profil=PROFIL_RAIL)


class TestRejets(unittest.TestCase):

    def test_crc(self):
        brut = bytearray(encoder_trame(trame(b"abc")))
        brut[50] ^= 0xFF
        with self.assertRaises(ErreurTCC):
            decoder_trame(bytes(brut))

    def test_version_flags_profil(self):
        base = encoder_trame(trame(b"abc"))
        for indice in (0, 2):
            brut = bytearray(base)
            brut[indice] += 1
            with self.assertRaises(ErreurTCC):
                decoder_trame(bytes(brut))
        brut = bytearray(base)
        brut[1] = PROFIL_RAIL
        with self.assertRaises(ErreurTCC):
            decoder_trame(bytes(brut))

    def test_longueur_incoherente(self):
        brut = encoder_trame(trame(b"abc"))
        with self.assertRaises(ErreurTCC):
            decoder_trame(brut[:-1])
        with self.assertRaises(ErreurTCC):
            decoder_trame(brut + b"\x00")
        # PAYLOAD_LENGTH mensonger dans l'en-tête.
        faux = bytearray(brut)
        faux[41:45] = struct.pack("!I", 99)
        with self.assertRaises(ErreurTCC):
            decoder_trame(bytes(faux))

    def test_charge_avant_allocation(self):
        # En-tête annonçant une charge hors borne : refus avant lecture.
        entete = bytearray(HEADER_SIZE)
        struct.pack_into("!BBBBIQ16sIIBI", entete, 0, 1, PROFIL_LANG, 0, 4,
                         1, 1, SESSION, 1, 0, 2, CHARGE_MAX + 1)
        a, b = socket.socketpair()
        try:
            b.sendall(bytes(entete))
            with self.assertRaises(ErreurTCC):
                lire_trame(a)
        finally:
            a.close()
            b.close()


class TestLecture(unittest.TestCase):

    def test_deux_trames_consecutives(self):
        brut1 = encoder_trame(trame(b"un", sequence=1))
        brut2 = encoder_trame(trame(b"deux", sequence=2), profil=PROFIL_LANG)
        a, b = socket.socketpair()
        try:
            b.sendall(brut1 + brut2)
            t1, cru1 = lire_trame(a)
            t2, cru2 = lire_trame(a)
            self.assertEqual((t1.payload, cru1), (b"un", brut1))
            self.assertEqual((t2.payload, cru2), (b"deux", brut2))
        finally:
            a.close()
            b.close()

    def test_flux_tronque(self):
        brut = encoder_trame(trame(b"abc"))
        a, b = socket.socketpair()
        try:
            b.sendall(brut[:20])
            b.close()
            with self.assertRaises(EOFError):
                lire_trame(a)
        finally:
            a.close()


class TestEnveloppe(unittest.TestCase):

    def test_valide(self):
        valider_enveloppe(trame(), SESSION)

    def test_invalide(self):
        with self.assertRaises(ErreurTCC):
            valider_enveloppe(trame(session=b"\x02" * 16), SESSION)
        with self.assertRaises(ErreurTCC):
            valider_enveloppe(trame(source_id=2), SESSION)
        with self.assertRaises(ErreurTCC):
            valider_enveloppe(trame(destination_id=1), SESSION)


if __name__ == "__main__":
    unittest.main(verbosity=2)
