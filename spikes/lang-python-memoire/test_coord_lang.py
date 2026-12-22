# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
import concurrent.futures
import http.client
import json
import threading
import unittest
import uuid
from urllib.parse import quote

from coord_lang import Bus, Rejet, empreinte, serve


def packet(payload="bonjour"):
    p = dict(id=str(uuid.uuid4()), lang_version="0.6", tour=0,
             depart="w0@local", arrivee="w0@local", intention="INFO",
             horodatage="2026-12-20T00:00:00Z", payload=payload)
    p["empreinte"] = empreinte(p)
    return p


class TestLang(unittest.TestCase):
    def setUp(self):
        self.bus = Bus()
        self.bus.inscrire("w0@local", "secret")
        self.server = serve(self.bus)
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.client = http.client.HTTPConnection(*self.server.server_address, timeout=5)

    def tearDown(self):
        self.client.close()
        self.server.shutdown()
        self.server.server_close()
        self.thread.join()

    def request(self, method, path, body=None, secret="secret"):
        headers = {"Authorization": "Bearer " + secret, "X-Coord-Lang-Version": "0.6",
                   "Content-Type": "application/json"}
        self.client.request(method, path, None if body is None else json.dumps(body).encode(), headers)
        response = self.client.getresponse()
        data = response.read()
        return response.status, json.loads(data) if data else None

    def test_roundtrip(self):
        p = packet("é\r\nbonjour 🌍")
        self.assertEqual(self.request("POST", "/v1/paquets", p)[0], 202)
        code, livre = self.request("GET", "/v1/boite?adresse=w0%40local")
        self.assertEqual(code, 200)
        self.assertEqual(livre, {"paquet": p, "statut": "NORMAL"})
        ack = "/v1/paquets/" + p["id"] + "/ack?adresse=w0%40local"
        self.assertEqual(self.request("POST", ack)[0], 200)
        self.assertEqual(self.request("POST", ack), (409, {"code": "ACK_DEJA_FAIT"}))
        self.assertEqual(self.request("GET", "/v1/boite?adresse=w0%40local")[0], 204)

    def test_replay_conflict(self):
        p = packet()
        self.assertEqual(self.request("POST", "/v1/paquets", p)[0], 202)
        self.assertEqual(self.request("POST", "/v1/paquets", p), (409, {"code": "DUPLICATE_ID"}))
        q = dict(p, payload="autre")
        q["empreinte"] = empreinte(q)
        self.assertEqual(self.request("POST", "/v1/paquets", q), (409, {"code": "ID_CONFLIT"}))

    def test_reject_invalid(self):
        p = packet()
        self.assertEqual(self.request("POST", "/v1/paquets", p, "bad")[0], 403)
        p["empreinte"] = "sha256-jcs:bad"
        self.assertEqual(self.request("POST", "/v1/paquets", p)[1]["code"], "EMPREINTE_INVALIDE")
        self.assertEqual(self.request("GET", "/v1/boite?adresse=w0%40local", secret="bad")[0], 403)

    def test_concurrent_same_id(self):
        p = packet()
        def submit(_):
            conn = http.client.HTTPConnection(*self.server.server_address, timeout=5)
            try:
                conn.request("POST", "/v1/paquets", json.dumps(p),
                             {"Authorization": "Bearer secret", "X-Coord-Lang-Version": "0.6"})
                r = conn.getresponse()
                r.read()
                return r.status
            finally:
                conn.close()
        with concurrent.futures.ThreadPoolExecutor(max_workers=8) as pool:
            codes = list(pool.map(submit, range(16)))
        self.assertEqual(codes.count(202), 1)
        self.assertEqual(codes.count(409), 15)

    def test_restart_volatile(self):
        p = packet()
        self.bus.deposer(p, "secret", "0.6")
        restarted = Bus()
        restarted.inscrire("w0@local", "secret")
        self.assertIsNone(restarted.boite("w0@local", "secret"))
        restarted.deposer(p, "secret", "0.6")  # replay accepted after restart

    def test_memory_bound(self):
        b = Bus(capacity=1)
        b.inscrire("w0@local", "secret")
        b.deposer(packet(), "secret", "0.6")
        with self.assertRaises(Rejet) as e:
            b.deposer(packet(), "secret", "0.6")
        self.assertEqual(e.exception.http, 503)

    def test_canonical_crlf(self):
        p = packet("é\r\nx")
        self.assertEqual(empreinte(p), empreinte(dict(p, payload="é\nx")))
        p["tour"] = 2**53
        with self.assertRaises(ValueError):
            empreinte(p)


if __name__ == "__main__":
    unittest.main()
