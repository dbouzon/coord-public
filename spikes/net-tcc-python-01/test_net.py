# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-or-later
"""Qualification CNET v2 (mission M-COORD-CI-NET-TCC-PY-01, issue #197).

Tests unitaires du rail Python contre les invariants de la référence Go
(go/internal/coordrail/cnetv2.go) : CBOR déterministe strict, préambule
HELLO, accords, secret dérivé HMAC-SHA256, échange TCC avec rejeu idempotent.
"""
import json
import socket
import struct
import threading
import unittest

import coord_net as net
from coord_tcc import (FORMAT_JSON, PROFIL_LANG, TrameTCC, encoder_trame,
                       lire_trame, valider_enveloppe)

JETON = bytes(range(32))
SESSION = bytes(range(1, 17))
ADRESSE = "coord://connecteur/demo"


class TestCBOR(unittest.TestCase):

    def test_aller_retour(self):
        echantillons = [0, 1, 23, 24, 255, 256, 65535, 65536, 2 ** 32 - 1,
                        2 ** 32, -1, -24, -25, -2 ** 32,
                        b"", b"octets", "", "texte-utf8-éà",
                        [], [1, "deux", b"trois"],
                        {}, {"v": 2, "caps": ["a", "b"]},
                        {"imbrication": {"liste": [1, [2, [3]]]}}]
        for valeur in echantillons:
            brut = net.cbor_encoder(valeur)
            self.assertEqual(net.cbor_decoder(brut), valeur)

    def test_entiers_courts(self):
        # Représentation la plus courte (CBOR déterministe).
        self.assertEqual(net.cbor_encoder(0), b"\x00")
        self.assertEqual(net.cbor_encoder(23), b"\x17")
        self.assertEqual(net.cbor_encoder(24), b"\x18\x18")
        self.assertEqual(net.cbor_encoder(-1), b"\x20")

    def test_cles_triees(self):
        brut = net.cbor_encoder({"aa": 1, "b": 2, "a": 3})
        # Ordre attendu : "a", "b" (1 octet), puis "aa" (2 octets).
        self.assertEqual(brut, b"\xa3\x61a\x03\x61b\x02\x62aa\x01")

    def test_cle_dupliquee_refusee(self):
        # {"v":1, "v":2} encodé à la main : clés dupliquées rejetées.
        with self.assertRaises(net.ErreurNet):
            net.cbor_decoder(b"\xa2av\x01av\x02")

    def test_octets_supplementaires(self):
        with self.assertRaises(net.ErreurNet):
            net.cbor_decoder(b"\x01\x00")

    def test_profondeur_limitee(self):
        valeur = 0
        for _ in range(12):
            valeur = [valeur]
        with self.assertRaises(net.ErreurNet):
            net.cbor_decoder(net.cbor_encoder(valeur))

    def test_collection_trop_grande(self):
        with self.assertRaises(net.ErreurNet):
            net.cbor_decoder(net.cbor_encoder(list(range(17))))

    def test_utf8_invalide(self):
        with self.assertRaises(net.ErreurNet):
            net.cbor_decoder(b"\x63\xff\xfe\xfd")

    def test_type_interdit(self):
        with self.assertRaises(net.ErreurNet):
            net.cbor_encoder(1.5)
        with self.assertRaises(net.ErreurNet):
            net.cbor_decoder(b"\xfb" + b"\x00" * 8)


class TestPreambule(unittest.TestCase):

    def test_encodage(self):
        brut = net.encoder_preambule("machine-a", JETON, "coordinatrice",
                                     [net.CAP_DECOUVERTE])
        self.assertTrue(brut.startswith(b"CNET"))
        n = int.from_bytes(brut[4:6], "big")
        self.assertEqual(len(brut), 6 + n)
        p = net.cbor_decoder(brut[6:])
        self.assertEqual(p, {"v": 2, "machine": "machine-a", "jeton": JETON,
                             "cible": "coordinatrice",
                             "caps": [net.CAP_DECOUVERTE]})

    def test_rejets(self):
        for machine, jeton, cible, caps in [
                ("", JETON, "coordinatrice", ["a"]),
                ("m", JETON[:31], "coordinatrice", ["a"]),
                ("m", JETON, "", ["a"]),
                ("m", JETON, "c", []),
                ("m", JETON, "c", ["a"] * 9),
                ("m", JETON, "c", ["a", "a"]),
                ("m", JETON, "c", ["x" * 65])]:
            with self.assertRaises(net.ErreurNet):
                net.encoder_preambule(machine, jeton, cible, caps)

    def test_lire_preambule(self):
        brut = net.encoder_preambule("machine-a", JETON, "coordinatrice",
                                     [net.CAP_DECOUVERTE])
        a, b = socket.socketpair()
        try:
            b.sendall(brut)
            p = net.lire_preambule(a)
            self.assertEqual(p["machine"], "machine-a")
        finally:
            a.close()
            b.close()

    def test_magie_invalide(self):
        a, b = socket.socketpair()
        try:
            b.sendall(b"XNET" + struct.pack("!H", 4) + b"\xa0")
            with self.assertRaises(net.ErreurNet):
                net.lire_preambule(a)
        finally:
            a.close()
            b.close()

    def test_champs_invalides(self):
        # Cadrage valide mais HELLO incomplet (jeton de 3 octets).
        corps = net.cbor_encoder({"v": 2, "machine": "m", "jeton": b"abc",
                                  "cible": "c", "caps": ["a"]})
        a, b = socket.socketpair()
        try:
            b.sendall(b"CNET" + struct.pack("!H", len(corps)) + corps)
            with self.assertRaises(net.ErreurNet):
                net.lire_preambule(a)
        finally:
            a.close()
            b.close()


class TestAccord(unittest.TestCase):

    def test_decouverte(self):
        brut = net.encoder_accord()
        self.assertEqual(brut[0], 6)
        n = int.from_bytes(brut[1:3], "big")
        self.assertEqual(net.cbor_decoder(brut[3:]),
                         {"v": 2, "cap": net.CAP_DECOUVERTE})
        a, b = socket.socketpair()
        try:
            b.sendall(brut)
            self.assertIsNone(net.lire_accord(a, decouverte=True))
        finally:
            a.close()
            b.close()

    def test_donnees(self):
        brut = net.encoder_accord(SESSION)
        a, b = socket.socketpair()
        try:
            b.sendall(brut)
            self.assertEqual(net.lire_accord(a), SESSION)
        finally:
            a.close()
            b.close()

    def test_session_invalide(self):
        with self.assertRaises(net.ErreurNet):
            net.encoder_accord(b"\x00" * 16)
        with self.assertRaises(net.ErreurNet):
            net.encoder_accord(SESSION[:15])

    def test_accord_invalide(self):
        corps = net.cbor_encoder({"v": 2, "cap": "cap.bidon"})
        a, b = socket.socketpair()
        try:
            b.sendall(b"\x06" + struct.pack("!H", len(corps)) + corps)
            with self.assertRaises(net.ErreurNet):
                net.lire_accord(a, decouverte=True)
        finally:
            a.close()
            b.close()


class TestSecret(unittest.TestCase):

    def test_vecteur_connu(self):
        # HMAC-SHA256(jeton=0x4a*32, message="adresse") : valeur de référence.
        self.assertEqual(
            net.secret_derive(b"J" * 32, "adresse").hex(),
            "b77852f1deead435ac061baff24e95cb4ac6f5531ee4c803abd2a46d9b23744a")

    def test_jeton_invalide(self):
        with self.assertRaises(net.ErreurNet):
            net.secret_derive(b"J" * 31, "adresse")


class TestEchange(unittest.TestCase):
    """Cycle complet négociation + trames sur socketpair, côté serveur."""

    def serveur(self, traiter):
        a, b = socket.socketpair()
        erreurs = []

        def boucle():
            try:
                net.servir_echange(b, ADRESSE, {"machine-a": net.secret_derive(JETON, ADRESSE)}, traiter)
            except BaseException as exc:  # noqa: BLE001 - diagnostic de test
                erreurs.append(exc)
            finally:
                b.close()
        threading.Thread(target=boucle, daemon=True).start()
        return a, erreurs

    def connexion(self, a):
        secret = net.secret_derive(JETON, ADRESSE)
        a.sendall(net.encoder_preambule("machine-a", secret, ADRESSE,
                                        [net.CAP_ADMISSION]))
        session = net.lire_accord(a)
        return net.Connexion(a, session)

    def test_info(self):
        recu = json.dumps({"status": "ACCEPTED"},
                          separators=(",", ":")).encode()
        a, erreurs = self.serveur(lambda t: (recu, None))
        try:
            c = self.connexion(a)
            self.assertEqual(c.echanger(b"charge-info"), recu)
            c.fermer()
        finally:
            a.close()
        self.assertEqual([e for e in erreurs if not isinstance(e, EOFError)], [])

    def test_demande(self):
        recu = json.dumps({"status": "ACCEPTED"},
                          separators=(",", ":")).encode()
        charge = json.dumps({"request_id": "r1"},
                           separators=(",", ":")).encode()
        resultat = (net.OP_CONTRIBUTION,
                    json.dumps({"request_id": "r1", "etat": "ok"},
                               separators=(",", ":")).encode())

        def traiter(t):
            return recu, resultat
        a, erreurs = self.serveur(traiter)
        try:
            c = self.connexion(a)
            r, retour = c.appeler(charge)
            self.assertEqual(r, recu)
            self.assertEqual(retour, resultat)
            c.fermer()
        finally:
            a.close()
        self.assertEqual([e for e in erreurs if not isinstance(e, EOFError)], [])

    def test_retour_opcode_refuse(self):
        # Reproduction du verdict A_CORRIGER : un retour opcode 99 doit
        # couper la connexion (RemiseIncertaine, fail-closed).
        recu = json.dumps({"status": "ACCEPTED"},
                          separators=(",", ":")).encode()
        charge = json.dumps({"request_id": "r1"},
                           separators=(",", ":")).encode()
        a, erreurs = self.serveur(
            lambda t: (recu, (99, b'{"request_id":"r1"}')))
        try:
            c = self.connexion(a)
            with self.assertRaises(net.RemiseIncertaine):
                c.appeler(charge)
            self.assertTrue(c.closed)
        finally:
            a.close()

    def test_retour_request_id_incorrect(self):
        recu = json.dumps({"status": "ACCEPTED"},
                          separators=(",", ":")).encode()
        charge = json.dumps({"request_id": "r1"},
                           separators=(",", ":")).encode()
        a, erreurs = self.serveur(
            lambda t: (recu, (net.OP_INFO, b'{"request_id":"autre"}')))
        try:
            c = self.connexion(a)
            with self.assertRaises(net.RemiseIncertaine):
                c.appeler(charge)
            self.assertTrue(c.closed)
        finally:
            a.close()

    def test_retour_non_json(self):
        recu = json.dumps({"status": "ACCEPTED"},
                          separators=(",", ":")).encode()
        charge = json.dumps({"request_id": "r1"},
                           separators=(",", ":")).encode()
        a, erreurs = self.serveur(lambda t: (recu, (net.OP_INFO, b"pas-json")))
        try:
            c = self.connexion(a)
            with self.assertRaises(net.RemiseIncertaine):
                c.appeler(charge)
            self.assertTrue(c.closed)
        finally:
            a.close()

    def test_appel_charge_invalide(self):
        a, erreurs = self.serveur(lambda t: (b"{}", None))
        try:
            c = self.connexion(a)
            for charge_invalide in (b"{}", b'{"request_id":""}', b"pas-json"):
                with self.assertRaises(net.ErreurNet):
                    c.appeler(charge_invalide)
            self.assertFalse(c.closed)  # rejet avant emission : session intacte
        finally:
            a.close()

    def test_rejet(self):
        recu = json.dumps({"status": "REJECTED"},
                          separators=(",", ":")).encode()
        charge = json.dumps({"request_id": "r1"},
                           separators=(",", ":")).encode()
        a, erreurs = self.serveur(lambda t: (recu, None))
        try:
            c = self.connexion(a)
            r, retour = c.appeler(charge)
            self.assertEqual((r, retour), (recu, None))
            c.fermer()
        finally:
            a.close()
        self.assertEqual([e for e in erreurs if not isinstance(e, EOFError)], [])

    def test_rejeu_idempotent(self):
        recu = json.dumps({"status": "ACCEPTED"},
                          separators=(",", ":")).encode()
        a, erreurs = self.serveur(lambda t: (recu, None))
        try:
            c = self.connexion(a)
            brut = encoder_trame(TrameTCC(1, 1, c.session, 1, 0,
                                          net.OP_INFO, FORMAT_JSON, b"x"))
            a.sendall(brut)
            t1, cru1 = lire_trame(a)
            valider_enveloppe(t1, c.session, source=2)
            # Rejeu exact de la même trame : même réponse, aucune erreur.
            a.sendall(brut)
            t2, cru2 = lire_trame(a)
            self.assertEqual(cru1, cru2)
            c.fermer()
        finally:
            a.close()
        self.assertEqual([e for e in erreurs if not isinstance(e, EOFError)], [])

    def test_sequence_invalide(self):
        recu = b"{}"
        a, erreurs = self.serveur(lambda t: (recu, None))
        try:
            c = self.connexion(a)
            brut = encoder_trame(TrameTCC(7, 1, c.session, 1, 0,
                                          net.OP_INFO, FORMAT_JSON, b"x"))
            a.sendall(brut)
            reponse = a.recv(4096)
            self.assertEqual(reponse, b"")  # fail-closed : fermeture
        finally:
            a.close()
        self.assertTrue(erreurs and isinstance(erreurs[0], net.ErreurNet))

    def test_admission_refusee(self):
        a, erreurs = self.serveur(lambda t: (b"{}", None))
        try:
            # Jeton dérivé incorrect : refus avant tout accord.
            faux = net.secret_derive(b"X" * 32, ADRESSE)
            a.sendall(net.encoder_preambule("machine-a", faux, ADRESSE,
                                            [net.CAP_ADMISSION]))
            self.assertEqual(a.recv(4096), b"")
        finally:
            a.close()
        self.assertTrue(erreurs)

    def test_donnees_prematurees(self):
        a, erreurs = self.serveur(lambda t: (b"{}", None))
        try:
            secret = net.secret_derive(JETON, ADRESSE)
            hello = net.encoder_preambule("machine-a", secret, ADRESSE,
                                          [net.CAP_ADMISSION])
            a.sendall(hello + b"\x00\x00\x00\x00")  # trame avant l'accord
            try:
                self.assertEqual(a.recv(4096), b"")
            except ConnectionResetError:
                pass  # fail-closed : RST equivaut a la fermeture
        finally:
            a.close()
        self.assertTrue(erreurs)

    def test_opcode_refuse(self):
        a, erreurs = self.serveur(lambda t: (b"{}", None))
        try:
            c = self.connexion(a)
            brut = encoder_trame(TrameTCC(1, 1, c.session, 1, 0,
                                          0x02, FORMAT_JSON, b"x"))
            a.sendall(brut)
            self.assertEqual(a.recv(4096), b"")
        finally:
            a.close()
        self.assertTrue(erreurs and isinstance(erreurs[0], net.ErreurNet))



class TestStrictNet(unittest.TestCase):
    def test_constantes_json_interdites(self):
        for valeur in (b"NaN", b"Infinity", b"-Infinity"):
            with self.subTest(valeur=valeur):
                with self.assertRaises(net.ErreurNet):
                    net._json_strict(b'{"x":' + valeur + b'}')
        self.assertEqual(net._json_strict(b'{"x":1}'), {"x": 1})

    def test_carte_stricte(self):
        class Flux:
            def __init__(self, data):
                self.data = data
            def recv(self, n):
                b, self.data = self.data[:n], self.data[n:]
                return b
        def lire(brut):
            return net.lire_carte(Flux(struct.pack("!I", len(brut)) + brut))
        for brut in (b'{"a":1,"a":2}', b'{"a":{"b":1,"b":2}}', b'{"x":NaN}'):
            with self.subTest(brut=brut):
                with self.assertRaises(net.ErreurNet):
                    lire(brut)
        self.assertEqual(lire(b'{"a":1}'), {"a": 1})

    def test_bornes_cbor_symetriques(self):
        for v in (list(range(16)), {str(i): i for i in range(16)}):
            self.assertEqual(net.cbor_decoder(net.cbor_encoder(v)), v)
        for v in (list(range(17)), {str(i): i for i in range(17)}):
            with self.assertRaises(net.ErreurNet):
                net.cbor_encoder(v)
        imbrique = 0
        for _ in range(9):
            imbrique = [imbrique]
        with self.assertRaises(net.ErreurNet):
            net.cbor_encoder(imbrique)
        with self.assertRaises(net.ErreurNet):
            net.cbor_encoder(b"x" * 1024)

if __name__ == "__main__":
    unittest.main(verbosity=2)
