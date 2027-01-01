# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Régressions du compteur de livraison et de la lecture HTTP."""
import http.client
import json
import threading
import unittest

import coord_lang as lang


class Correctifs(unittest.TestCase):
    def setUp(self):
        self.bus = lang.Bus(capacite=2, max_livraisons=2)
        self.bus.inscrire_process("p", ["a@p", "b@p", "c@p"])
        self.bus.emettre_jeton("s", ["a@p", "b@p", "c@p"])

    def tearDown(self):
        self.bus.fermer()

    def paquet(self, dest="b@p"):
        return lang.signer(dict(id=lang.nouvel_id(), lang_version=lang.VERSION,
            tour=0, depart="a@p", arrivee=dest, intention="INFO",
            horodatage="2026-12-20T10:00:00Z", empreinte="", payload="test"))

    def test_ack_libere_une_livraison_sans_oublier_id(self):
        p = self.paquet("p")
        self.bus.deposer(p, "s", lang.VERSION)
        for adresse in ("b@p", "c@p"):
            self.assertEqual(self.bus.boite(adresse, "s")["paquet"], p)
            self.bus.ack(adresse, p["id"], "s")
        self.assertEqual(self.bus._livraisons, 0)
        q = self.paquet()
        self.bus.deposer(q, "s", lang.VERSION)
        with self.assertRaises(lang.Rejet) as e:
            self.bus.deposer(p, "s", lang.VERSION)
        self.assertEqual(e.exception.code, "DUPLICATE_ID")
        self.bus.ack("b@p", self.bus.boite("b@p", "s")["paquet"]["id"], "s")
        with self.assertRaises(lang.Rejet) as e:
            self.bus.deposer(self.paquet(), "s", lang.VERSION)
        self.assertEqual((e.exception.http, e.exception.code), (503, "REGISTRE_MEMOIRE_PLEIN"))

    def test_json_strict(self):
        for brut in (b'{"x":NaN}', b'{"x":Infinity}', b'{"x":-Infinity}',
                     b'{"x":1,"x":2}', b'\xff', b'[' * 200000 + b']' * 200000):
            with self.assertRaises(lang.Rejet) as e:
                lang.json_strict(brut)
            self.assertEqual(e.exception.http, 400)
        self.assertEqual(lang.json_strict(b'{"x":1}'), {"x": 1})

    def test_http_refus_avant_corps(self):
        serveur = lang.ServeurHTTP(("127.0.0.1", 0), self.bus)
        fil = threading.Thread(target=serveur.serve_forever)
        fil.start()
        try:
            for secret, corps, statut in (("faux", b"{", 401),
                                           ("s", b'{"a":1,"a":2}', 400),
                                           ("s", b'{"a":NaN}', 400),
                                           ("s", json.dumps(self.paquet()).encode(), 202)):
                c = http.client.HTTPConnection(*serveur.server_address[:2], timeout=3)
                try:
                    c.request("POST", "/v1/paquets", corps,
                              {"Authorization": "Bearer " + secret,
                               "X-Coord-Lang-Version": lang.VERSION})
                    r = c.getresponse()
                    self.assertEqual(r.status, statut)
                    r.read()
                finally:
                    c.close()
        finally:
            serveur.shutdown()
            serveur.server_close()
            fil.join()


if __name__ == "__main__":
    unittest.main()
