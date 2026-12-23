# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Recette candidate 0.8. Qualification officielle sur VPS via MCP."""
import hashlib
import json
from pathlib import Path
import sys
import threading
import unittest
from concurrent.futures import ThreadPoolExecutor
from urllib.request import Request, urlopen
from urllib.error import HTTPError

sys.path.insert(0, str(Path(__file__).resolve().parent))
import coord_lang as c


def paquet(dest="bob@atelier", intention="INFO", tour=0, payload="bonjour", ident=None):
    return c.signer(dict(id=ident or c.nouvel_id(), lang_version=c.VERSION,
                         tour=tour, depart="alice@atelier", arrivee=dest,
                         intention=intention, horodatage="2026-12-20T12:00:00Z",
                         empreinte="", payload=payload))


class Recette(unittest.TestCase):
    def setUp(self):
        self.temps = 100.0
        self.b = c.Bus(capacite=50, max_livraisons=100,
                       horloge=lambda: self.temps)
        self.b.inscrire_process("atelier", ["alice@atelier", "bob@atelier", "carol@atelier"])
        self.b.inscrire_process("coord", [c.PILOTE])
        self.b.inscrire_process("systeme", [c.TOUR])
        self.b.emettre_jeton("alice-secret", ["alice@atelier"], 110)
        self.b.emettre_jeton("bob-secret", ["bob@atelier"])
        self.b.emettre_jeton("carol-secret", ["carol@atelier"])

    def tearDown(self):
        self.b.fermer()

    def rejet(self, code, http, fn, *args):
        with self.assertRaises(c.Rejet) as e:
            fn(*args)
        self.assertEqual((e.exception.code, e.exception.http), (code, http))

    def test_jcs_unicode_crlf(self):
        p = paquet(payload="é\r\n🦜", ident="00000000-0000-4000-8000-000000000001")
        canon = '["00000000-0000-4000-8000-000000000001",0,"alice@atelier","bob@atelier","INFO","é\\n🦜"]'.encode()
        self.assertEqual(p["empreinte"], "sha256-jcs:" + hashlib.sha256(canon).hexdigest())
        q = dict(p, payload="é\n🦜")
        self.assertEqual(c.empreinte(q), p["empreinte"])

    def test_auth_expiration_revocation(self):
        p = paquet()
        for secret in ("", "inconnu"):
            self.rejet("EMETTEUR_NON_AUTORISE", 401, self.b.deposer, p, secret, c.VERSION)
        self.rejet("EMETTEUR_NON_AUTORISE", 403, self.b.deposer, p, "bob-secret", c.VERSION)
        self.temps = 110
        self.rejet("EMETTEUR_NON_AUTORISE", 401, self.b.deposer, p, "alice-secret", c.VERSION)
        self.b.emettre_jeton("alice-secret", ["alice@atelier"])
        self.b.revoquer_jeton("alice-secret")
        self.rejet("EMETTEUR_NON_AUTORISE", 401, self.b.deposer, p, "alice-secret", c.VERSION)
        self.rejet("EMETTEUR_NON_AUTORISE", 403, self.b.boite, "bob@atelier", "")

    def test_depot_ack_rejeu_conflit(self):
        p = paquet()
        self.assertEqual(self.b.deposer(p, "alice-secret", c.VERSION), "NORMAL")
        self.rejet("DUPLICATE_ID", 409, self.b.deposer, p, "alice-secret", c.VERSION)
        q = c.signer(dict(p, payload="autre"))
        self.rejet("ID_CONFLIT", 409, self.b.deposer, q, "alice-secret", c.VERSION)
        self.assertEqual(self.b.alertes[-1]["code"], "ID_CONFLIT")
        self.assertEqual(self.b.empreinte_enregistree(p["id"]), p["empreinte"])
        self.assertEqual(self.b.boite("bob@atelier", "bob-secret")["paquet"], p)
        self.b.reproposer()
        self.assertEqual(self.b.boite("bob@atelier", "bob-secret")["paquet"], p)
        self.b.ack("bob@atelier", p["id"], "bob-secret")
        self.rejet("ACK_DEJA_FAIT", 409, self.b.ack, "bob@atelier", p["id"], "bob-secret")
        self.assertIsNone(self.b.boite("bob@atelier", "bob-secret"))

    def test_intentions_et_tours(self):
        for intention in ("INFO", "CONTRIBUTION", "VERDICT", "DEMANDE"):
            self.b.deposer(paquet(intention=intention), "alice-secret", c.VERSION)
        self.b.deposer(paquet(dest=c.PILOTE, intention="GOUVERNANCE"), "alice-secret", c.VERSION)
        self.b.deposer(paquet(dest=c.TOUR, intention="DEMANDE"), "alice-secret", c.VERSION)
        self.b.incrementer_tour("atelier")
        self.rejet("TOUR_INVALIDE", 409, self.b.deposer, paquet(), "alice-secret", c.VERSION)
        self.assertEqual(self.b.deposer(paquet(intention="ECHEC_TECHNIQUE"), "alice-secret", c.VERSION), "EN_RETARD")
        self.assertEqual(self.b.deposer(paquet(intention="GOUVERNANCE"), "alice-secret", c.VERSION), "EN_RETARD")
        self.b.incrementer_tour("atelier")
        self.b.incrementer_tour("atelier")
        self.b.incrementer_tour("atelier")
        self.rejet("DESTINATAIRE_ABSENT", 409, self.b.deposer,
                   paquet(tour=4), "alice-secret", c.VERSION)
        self.b.reactiver("bob@atelier")
        self.b.deposer(paquet(tour=4), "alice-secret", c.VERSION)

    def test_diffusion(self):
        p = paquet(dest="atelier")
        self.b.deposer(p, "alice-secret", c.VERSION)
        self.assertIsNone(self.b.boite("alice@atelier", "alice-secret"))
        self.assertEqual(self.b.boite("bob@atelier", "bob-secret")["paquet"]["id"], p["id"])
        self.assertEqual(self.b.boite("carol@atelier", "carol-secret")["paquet"]["id"], p["id"])
        self.rejet("DIFFUSION_LIMITEE", 429, self.b.deposer,
                   paquet(dest="atelier"), "alice-secret", c.VERSION)
        self.b.incrementer_tour("atelier")
        self.b.deposer(paquet(dest="atelier", tour=1), "alice-secret", c.VERSION)

    def test_rejets_frontieres(self):
        p = paquet()
        self.rejet("VERSION_LANG_INCONNUE", 400, self.b.deposer, p, "alice-secret", "0.6")
        self.rejet("EMPREINTE_INVALIDE", 400, self.b.deposer,
                   dict(p, payload="modifié"), "alice-secret", c.VERSION)
        self.rejet("EMPREINTE_ALGO_INCONNU", 400, self.b.deposer,
                   dict(p, empreinte="autre:0"), "alice-secret", c.VERSION)
        self.rejet("ADRESSE_INCONNUE", 404, self.b.deposer,
                   paquet(dest="x@inconnu"), "alice-secret", c.VERSION)
        for tour in (-1, c.MAX_TOUR+1, 1.5, True):
            self.rejet("FORMAT_INVALIDE", 400, self.b.deposer,
                       dict(p, tour=tour), "alice-secret", c.VERSION)
        self.assertIsInstance(c.empreinte(dict(p, tour=c.MAX_TOUR)), str)
        self.rejet("PAYLOAD_TROP_GROS", 413, self.b.deposer,
                   dict(p, payload="é" * (c.MAX_BYTES//2+1)), "alice-secret", c.VERSION)
        self.rejet("FORMAT_INVALIDE", 400, self.b.deposer,
                   dict(p, horodatage="2026-12-20T12:00Z"), "alice-secret", c.VERSION)

    def test_saturation_atomique(self):
        b = c.Bus(capacite=2, max_livraisons=2)
        b.inscrire_process("atelier", ["alice@atelier", "bob@atelier", "carol@atelier"])
        b.emettre_jeton("secret", ["alice@atelier"])
        p = paquet(dest="atelier")
        b.deposer(p, "secret", c.VERSION)
        q = paquet()
        self.rejet("REGISTRE_MEMOIRE_PLEIN", 503, b.deposer, q, "secret", c.VERSION)
        self.assertIsNone(b.empreinte_enregistree(q["id"]))
        self.rejet("DUPLICATE_ID", 409, b.deposer, p, "secret", c.VERSION)

    def test_concurrence(self):
        p = paquet()
        def deposer(_):
            try:
                self.b.deposer(p, "alice-secret", c.VERSION)
                return "OK"
            except c.Rejet as e:
                return e.code
        with ThreadPoolExecutor(max_workers=16) as pool:
            resultats = list(pool.map(deposer, range(16)))
        self.assertEqual(resultats.count("OK"), 1)
        self.assertEqual(resultats.count("DUPLICATE_ID"), 15)

    def test_redemarrage_volatile(self):
        p = paquet()
        self.b.deposer(p, "alice-secret", c.VERSION)
        nouveau = c.Bus()
        nouveau.inscrire_process("atelier", ["alice@atelier", "bob@atelier"])
        nouveau.emettre_jeton("nouveau-secret", ["alice@atelier"])
        self.assertIsNone(nouveau.empreinte_enregistree(p["id"]))
        self.rejet("EMETTEUR_NON_AUTORISE", 401, nouveau.deposer, p, "alice-secret", c.VERSION)
        self.assertEqual(nouveau.deposer(p, "nouveau-secret", c.VERSION), "NORMAL")
        nouveau.fermer()

    def test_redemarrage_processus_et_idempotence_application(self):
        # SQLite appartient uniquement à l'application témoin, jamais au bus.
        import sqlite3
        import subprocess
        import tempfile
        from urllib.error import HTTPError
        with tempfile.TemporaryDirectory() as d:
            dossier = Path(d)
            cfg = dossier / "config.json"
            cfg.write_text(json.dumps({
                "process": {"atelier": ["alice@atelier", "bob@atelier"]},
                "jetons": [{"nom": "alice", "departs": ["alice@atelier"]},
                           {"nom": "bob", "departs": ["bob@atelier"]}]}))
            cfg.chmod(0o600)
            def ouvrir(n):
                sessions = dossier / ("sessions-%d.json" % n)
                proc = subprocess.Popen(
                    [sys.executable, str(Path(c.__file__)), "--config", str(cfg),
                     "--sessions-file", str(sessions), "--port", "0"],
                    stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
                ligne = proc.stdout.readline().strip()
                if not ligne.startswith("COORD_LANG_READY "):
                    proc.kill()
                    self.fail(proc.communicate()[1])
                return proc, "http://127.0.0.1:" + ligne.split()[-1], json.loads(sessions.read_text())
            def fermer(proc):
                proc.terminate()
                proc.communicate(timeout=5)
            def appel(base, secret, p):
                req = Request(base + "/v1/paquets", json.dumps(p).encode(),
                              {"Authorization": "Bearer " + secret,
                               "X-Coord-Lang-Version": c.VERSION})
                try:
                    with urlopen(req, timeout=5) as r:
                        return r.status
                except HTTPError as e:
                    e.close()
                    return e.code
            p = paquet()
            proc, base, jetons = ouvrir(1)
            try:
                self.assertEqual(appel(base, jetons["alice"], p), 202)
                self.assertEqual(appel(base, jetons["alice"], p), 409)
            finally:
                fermer(proc)
            db = sqlite3.connect(dossier / "application.db")
            db.execute("CREATE TABLE effets(id TEXT PRIMARY KEY)")
            def effet(ident):
                with db:
                    cur = db.execute("INSERT OR IGNORE INTO effets VALUES (?)", (ident,))
                return cur.rowcount
            self.assertEqual(effet(p["id"]), 1)
            proc, base, nouveaux = ouvrir(2)
            try:
                self.assertNotEqual(jetons["alice"], nouveaux["alice"])
                self.assertEqual(appel(base, jetons["alice"], p), 401)
                self.assertEqual(appel(base, nouveaux["alice"], p), 202)
                self.assertEqual(effet(p["id"]), 0)
            finally:
                fermer(proc)
                db.close()

    def test_ordre_rejets_et_ordonnanceur(self):
        p = paquet()
        self.rejet("EMETTEUR_NON_AUTORISE", 401, self.b.deposer,
                   dict(p, payload="faux"), "", "inconnue")
        self.rejet("VERSION_LANG_INCONNUE", 400, self.b.deposer,
                   dict(p, payload="faux"), "alice-secret", "inconnue")
        self.rejet("FORMAT_INVALIDE", 400, self.b.deposer,
                   dict(p, horodatage="invalide", empreinte="faux"), "alice-secret", c.VERSION)
        self.b.deposer(p, "alice-secret", c.VERSION)
        self.b.boite("bob@atelier", "bob-secret")
        self.b.demarrer_ordonnanceur(0.01)
        import time
        limite = time.monotonic() + 2
        while time.monotonic() < limite:
            with self.b.lock:
                if self.b._membre("bob@atelier").file:
                    break
            time.sleep(0.005)
        self.assertEqual(self.b.boite("bob@atelier", "bob-secret")["paquet"]["id"], p["id"])
        self.b.fermer()

    def test_http(self):
        serveur = c.ServeurHTTP(("127.0.0.1", 0), self.b)
        fil = threading.Thread(target=serveur.serve_forever)
        fil.start()
        base = "http://127.0.0.1:%s" % serveur.server_address[1]
        try:
            p = paquet()
            req = Request(base + "/v1/paquets", json.dumps(p).encode(),
                          {"Authorization": "Bearer alice-secret", "X-Coord-Lang-Version": c.VERSION})
            with urlopen(req, timeout=5) as r:
                self.assertEqual(r.status, 202)
            with self.assertRaises(HTTPError) as e:
                urlopen(req, timeout=5)
            self.assertEqual(e.exception.code, 409)
            req = Request(base + "/v1/boite?adresse=bob%40atelier",
                          headers={"Authorization": "Bearer bob-secret"})
            with urlopen(req, timeout=5) as r:
                self.assertEqual(json.load(r)["paquet"]["id"], p["id"])
        finally:
            serveur.shutdown()
            fil.join()
            serveur.server_close()


if __name__ == "__main__":
    unittest.main()
