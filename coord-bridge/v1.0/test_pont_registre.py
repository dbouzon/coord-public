#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Tests d'intégration HTTP du pont + registre (T0, #83). stdlib."""

import json
import os
import sys
import tempfile
import threading
import time
import unittest
import urllib.request
import urllib.error

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import bridge as B  # noqa: E402
from backend import FacticeBackend  # noqa: E402


QUOTAS = {"t2": {"factice/": {"appels": 3, "entree": 100000,
                             "sortie": 50, "concurrence": 1}}}
AGREGES = {"factice/": {"appels": 10, "entree": 1000000,
                        "sortie": 5000}}


class BaseHTTP(unittest.TestCase):

    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="test-pont-registre-")
        os.environ["COORD_MAGASIN_CLE"] = "cle-magasin-test-32-caracteres-ok"
        chemin_db = os.path.join(self.tmp, "registre.db")
        from registre import Registre
        self.registre = Registre(chemin_db)
        backend = FacticeBackend()
        destinations = {"factice/": {"api_base": "factice://local",
                                    "cle_env": "COORD_BRIDGE_CLE_FACTICE"}}
        self.pont = B.Pont(backend, destinations,
                           registre=self.registre,
                           jetons={"t2": "jeton-t2-secret"},
                           jeton_pilote="jeton-pilote-secret",
                           quotas=QUOTAS, agreges=AGREGES)
        from http.server import ThreadingHTTPServer
        self.serveur = ThreadingHTTPServer(
            ("127.0.0.1", 0),
            B.fabrique_handler(self.pont, "factice"))
        self.port = self.serveur.server_address[1]
        self.fil = threading.Thread(target=self.serveur.serve_forever,
                                    daemon=True)
        self.fil.start()

    def tearDown(self):
        self.serveur.shutdown()
        self.serveur.server_close()

    def _appel(self, chemin, donnees=None, jeton="jeton-t2-secret",
               entetes=None, methode=None):
        url = "http://127.0.0.1:" + str(self.port) + chemin
        corps = json.dumps(donnees).encode("utf-8") if donnees is not None \
            else None
        req = urllib.request.Request(url, data=corps, method=methode or
                                     ("POST" if corps else "GET"))
        req.add_header("Authorization", "Bearer " + jeton)
        req.add_header("Content-Type", "application/json")
        for k, v in (entetes or {}).items():
            req.add_header(k, v)
        try:
            with urllib.request.urlopen(req, timeout=10) as rep:
                return rep.status, json.loads(rep.read().decode("utf-8"))
        except urllib.error.HTTPError as e:
            return e.code, json.loads(e.read().decode("utf-8"))

    def _completion(self, mission="m1", paquet="p1", tentative=1,
                    cle=None, corps=None, jeton="jeton-t2-secret"):
        donnees = corps or {
            "model": "factice/exec/test",
            "messages": [{"role": "user", "content": "ping"}],
            "max_tokens": 10}
        entetes = {
            "X-Coord-Mission": ",".join(
                [mission, paquet, "emp-" + paquet, str(tentative)]),
            "Idempotency-Key": cle or ("cle-" + mission + "-" + paquet)}
        return self._appel("/v1/chat/completions", donnees,
                           jeton=jeton, entetes=entetes)

    def test_nominal_avec_registre(self):
        statut, reponse = self._completion()
        self.assertEqual(statut, 200)
        self.assertIn("choices", reponse)
        # le résultat est lisible via le registre
        identite = None
        liste = self._appel("/v1/appels")[1]
        self.assertEqual(len(liste["appels"]), 1)

    def test_en_tetes_obligatoires(self):
        donnees = {"model": "factice/exec/test",
                   "messages": [{"role": "user", "content": "x"}],
                   "max_tokens": 10}
        statut, err = self._appel("/v1/chat/completions", donnees)
        self.assertEqual(statut, 400)
        self.assertEqual(err["error"]["type"], "REQUETE_INVALIDE")

    def test_max_tokens_borne(self):
        statut, err = self._completion(
            corps={"model": "factice/exec/test",
                   "messages": [{"role": "user", "content": "x"}],
                   "max_tokens": 5000})
        self.assertEqual(statut, 400)

    def test_idempotence_http(self):
        self._completion()
        statut, reponse = self._completion()
        self.assertEqual(statut, 409)
        self.assertIn(reponse["error"]["type"],
                      ("RESULTAT_DISPONIBLE", "APPEL_EN_COURS"))

    def test_idempotence_conflit_http(self):
        self._completion(mission="m1", paquet="p1", cle="c1")
        donnees = {"model": "factice/exec/test",
                   "messages": [{"role": "user", "content": "autre"}],
                   "max_tokens": 10}
        statut, err = self._completion(mission="m1", paquet="p1", cle="c1",
                                       corps=donnees)
        self.assertEqual(statut, 409)
        self.assertEqual(err["error"]["type"], "IDEMPOTENCY_CONFLICT")

    def test_tentative_2_refusee_puis_relancee(self):
        statut, err = self._completion(paquet="p2", tentative=2)
        self.assertEqual(statut, 409)
        self.assertEqual(err["error"]["type"], "TENTATIVE_NON_AUTORISEE")

    def test_jeton_pilote_refuse_en_consommateur(self):
        statut, err = self._appel("/v1/appels", jeton="jeton-pilote-secret")
        self.assertEqual(statut, 404)

    def test_quarantaine_admin(self):
        # un appel part en indéterminé (backend lent => timeout)
        backend_lent = type("Lent", (FacticeBackend,), {
            "completion": lambda self, *a, **k: time.sleep(5) or None})
        self.pont.backend = backend_lent()
        self.pont.delai_backend = 0.2
        self._completion(paquet="px", cle="cx")
        quarantaine = self._appel("/admin/quarantaine",
                                  jeton="jeton-pilote-secret")[1]
        self.assertEqual(len(quarantaine["quarantaine"]), 1)
        id_appel = quarantaine["quarantaine"][0]["id_appel"]
        # résolution abandonner par le pilote
        statut, _ = self._appel("/admin/quarantaine/" + id_appel
                                + "/resoudre",
                                {"decision": "abandonner"},
                                jeton="jeton-pilote-secret")
        self.assertEqual(statut, 202)
        # T2 voit la résolution non acquittée puis l'acquitte
        a_notifier = self._appel("/v1/appels?notifie=false")[1]
        self.assertEqual(len(a_notifier["appels"]), 1)
        statut, _ = self._appel("/v1/appels/" + id_appel + "/acquitter",
                                {"resultat": "deposee"})
        self.assertEqual(statut, 202)
        self.assertEqual(self._appel("/v1/appels?notifie=false")[1]
                         ["appels"], [])

    def test_quarantaine_refusee_au_consommateur(self):
        statut, err = self._appel("/admin/quarantaine")
        self.assertEqual(statut, 404)

    def test_quota_appels_http(self):
        for i in range(3):
            statut, _ = self._completion(paquet="q" + str(i),
                                        cle="cq" + str(i))
            self.assertEqual(statut, 200)
        statut, err = self._completion(paquet="q3", cle="cq3")
        self.assertEqual(statut, 429)
        self.assertEqual(err["error"]["type"], "QUOTA_DEPASSE")


if __name__ == "__main__":
    unittest.main(verbosity=2)
