# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
import collections
import socket
import threading
import unittest

import coord_lang_c as c
import coord_net as net


class Grammaire(unittest.TestCase):
    def test_vecteur_reference(self):
        p = c.creer("alice@atelier", "bob@atelier", "INFO", "été\r\n🦜",
                    ident="12345678-1234-4234-8234-123456789abc",
                    horodatage="2026-12-20T12:00:00Z")
        # Vecteur calculé avec le moteur de référence LANG 0.8.
        self.assertEqual(p["empreinte"], "sha256-jcs:053e68be046adaaab89ceac68de051b161a1a9edad23da9440993af558f628d8")
        self.assertEqual(c.decoder_paquet(c.encoder_paquet(p)), p)

    def test_alteration(self):
        p = c.creer("alice@atelier", "bob@atelier", "INFO", "abc")
        p["payload"] = "autre"
        with self.assertRaises(c.ErreurLang):
            c.verifier(p)

    def test_json_strict(self):
        for brut in (b'{"x":1,"x":2}', b'{"x":NaN}', b'{"x":Infinity}', b'{'):
            with self.subTest(brut=brut), self.assertRaises(c.ErreurLang):
                c.decoder_json(brut)

    def test_limites(self):
        c.creer("a@b", "c@d", "INFO", "x" * c.MAX_PAYLOAD)
        with self.assertRaises(c.ErreurLang):
            c.creer("a@b", "c@d", "INFO", "é" * (c.MAX_PAYLOAD // 2 + 1))
        for kw in ({"tour": -1}, {"tour": True}, {"tour": c.MAX_TOUR + 1}):
            with self.assertRaises(c.ErreurLang):
                c.creer("a@b", "c@d", "INFO", "", **kw)

    def test_annuaire(self):
        p = c.hello_annuaire("a@b", "annuaire@coord")
        self.assertEqual(p["intention"], "DEMANDE")
        req = c.decoder_json(p["payload"])
        self.assertEqual(req["extension"], "coord.directory.v1")
        self.assertEqual(req["operation"], "hello")
        q = c.annoncer_annuaire("a@b", "annuaire@coord",
                                 {"participant_type": "application"})
        self.assertEqual(c.decoder_json(q["payload"])["operation"], "announce")

    def test_enregistrement_delegue(self):
        class Net:
            def enregistrer(self, *args):
                return args
        self.assertEqual(c.enregistrer_connecteur(Net(), "nom", "a@b", "app", None),
                         ("nom", "a@b", "app", None))


class SocketC(unittest.TestCase):
    def test_cycle_reel(self):
        jeton = bytes(range(32))
        adresse = "bob@atelier"
        file, vus, attente = collections.deque(), set(), set()
        erreurs = []
        ecoute = socket.socket()
        ecoute.bind(("127.0.0.1", 0))
        ecoute.listen(1)
        ecoute.settimeout(5)

        def deposer_lot(paquets):
            statuts = []
            for p in paquets:
                if p["id"] in vus:
                    statuts.append("REJET_DUPLICATE_ID")
                else:
                    vus.add(p["id"])
                    file.append(p)
                    statuts.append("NORMAL")
            return statuts

        def boite_lot(dest, n):
            self.assertEqual(dest, adresse)
            livres = []
            for _ in range(min(n, len(file))):
                p = file.popleft()
                attente.add(p["id"])
                livres.append({"paquet": p, "statut": "NORMAL"})
            return livres

        def ack(dest, ident):
            self.assertEqual(dest, adresse)
            attente.remove(ident)
            return "ACQUITTE"

        def traiter(trame):
            return c.traiter_demande(trame, deposer_lot=deposer_lot,
                                     boite_lot=boite_lot, ack=ack)

        def servir():
            try:
                conn, _ = ecoute.accept()
                with conn:
                    net.servir_echange(conn, adresse,
                                        {"machine": net.secret_derive(jeton, adresse)},
                                        traiter)
            except (EOFError, OSError):
                pass  # fermeture du client en fin de test
            except Exception as exc:
                erreurs.append(exc)

        fil = threading.Thread(target=servir, daemon=True)
        fil.start()
        client = None
        try:
            client = c.connecter("127.0.0.1", "machine", jeton,
                                 {"adresse": adresse, "port": ecoute.getsockname()[1]})
            ps = [c.creer("alice@atelier", adresse, "INFO", str(i)) for i in range(8)]
            self.assertEqual(client.deposer_lot(ps), ["NORMAL"] * 8)
            self.assertEqual(client.deposer_lot(ps), ["REJET_DUPLICATE_ID"] * 8)
            livres = client.boite_lot(adresse, 8, attendus=ps)
            for livre in livres:
                self.assertEqual(client.ack(adresse, livre["paquet"]["id"]), "ACQUITTE")
            self.assertEqual(client.boite_lot(adresse, 8), [])
            self.assertFalse(attente)
        finally:
            if client:
                client.fermer()
            ecoute.close()
            fil.join(5)
        self.assertFalse(fil.is_alive())
        self.assertFalse(erreurs)

    def test_lot_trop_grand_avant_envoi(self):
        client = c.ClientC(None)
        p = c.creer("a@b", "c@d", "INFO", "x" * c.CHARGE_MAX)
        with self.assertRaises(c.ErreurTCC):
            client.deposer_lot([p])


if __name__ == "__main__":
    unittest.main()
