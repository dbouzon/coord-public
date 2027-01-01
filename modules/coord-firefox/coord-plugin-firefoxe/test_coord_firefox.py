#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Tests du connecteur coord-firefox (issue #299) : contrat stdio, persistance
avant envoi, relais d'assertion sans clé de signature, lookup lecture seule."""
import base64
import io
import json
import os
import sys
import tempfile
import uuid

sys.path.insert(0, os.path.dirname(__file__))
import coord_firefox as cf

JETON = base64.b64encode(b"0" * 32).decode()


def hello(**extra):
    msg = {"op": "hello", "lang_version": "0.6", "token_b64": JETON,
           "host": "127.0.0.1", "port": 49152, "machine": "coord-firefox",
           "stockage": tempfile.mkdtemp(), "cible": "coordinatrice@systeme"}
    msg.update(extra)
    return msg


class FauxManager:
    def __init__(self, config):
        self.config = config
        self.appels = []

    def appeler(self, operation, params, request_id):
        self.appels.append((operation, params, request_id))
        return {"request_id": request_id, "statut": "envoye", "empreinte": "sha256-jcs:abc"}

    def etat_distant(self, request_id):
        return {"request_id": request_id, "statut": "SUCCEEDED"}

    def fermer(self):
        pass


def run(lines, manager_cls=FauxManager):
    entree = io.StringIO("".join(json.dumps(l) + "\n" for l in lines))
    sortie = io.StringIO()
    code = cf.boucle(entree, sortie, fabrique_manager=manager_cls)
    reponses = [json.loads(l) for l in sortie.getvalue().splitlines() if l]
    return code, reponses


def test_hello_puis_open():
    rid = str(uuid.uuid4())
    code, reps = run([hello(),
                      {"op": "open", "request_id": rid, "theme": "synthese", "cle_idempotence": "cle-1", "assertion": "sig-passerelle"}])
    assert code == 0
    assert reps[0]["op"] == "hello_ok" and reps[0]["lang_version"] == "0.6"
    assert reps[1]["op"] == "open_recu" and reps[1]["request_id"] == rid


def test_open_sans_assertion_refuse():
    rid = str(uuid.uuid4())
    _, reps = run([hello(), {"op": "open", "request_id": rid, "theme": "x", "cle_idempotence": "cle-1"}])
    assert reps[1]["op"] == "error" and reps[1]["code"] == "ASSERTION_REQUISE"


def test_lookup_lecture_seule():
    rid = str(uuid.uuid4())
    _, reps = run([hello(),
                   {"op": "lookup", "request_id": rid, "owner_id": "owner-1",
                    "cle_idempotence": "cle-1", "empreinte": "sha256-jcs:zz", "assertion": "sig"}])
    assert reps[1]["op"] == "lookup_recu"


def test_double_open_meme_cle_refuse():
    rid = str(uuid.uuid4())
    msg = {"op": "open", "request_id": rid, "theme": "t", "cle_idempotence": "cle-1", "assertion": "sig"}
    _, reps = run([hello(), msg, msg])
    assert reps[2]["op"] == "error" and reps[2]["code"] == "DEMANDE_EXISTANTE"


def test_lang_version_inconnue_refuse():
    _, reps = run([hello(lang_version="9.9")])
    assert reps[0]["op"] == "error" and reps[0]["code"] == "VERSION_LANG_INCONNUE"


def test_empreinte_operation_stable():
    a = cf.empreinte_operation("mission-firefox.lookup", {"b": 1, "a": 2})
    b = cf.empreinte_operation("mission-firefox.lookup", {"a": 2, "b": 1})
    assert a == b and a.startswith("sha256-jcs:")


def test_livraison_verifiee_et_reprise():
    import hashlib
    import coord_firefox_delivery as livraison
    from unittest.mock import patch
    conf = {"theme": "test", "max_messages": 5}
    with tempfile.TemporaryDirectory() as dossier:
        config = {"stockage": dossier, "host": "127.0.0.1", "port": 49152, "machine": "coord-firefox", "cible": "coordinatrice@systeme", "jeton": b"0"*32, "fabrique_assertion":
                  lambda cle, conf, op, token: json.dumps({"charge": {"owner_id": "owner"}})}
        manager = FauxManager({"stockage": dossier})
        service = livraison.Livraison(config, cf, manager)
        row = service.ouvrir("cle-1", conf, "token")
        assert len(manager.appels) == 1
        assert "configuration" not in manager.appels[0][1]
        assert service.ouvrir("cle-1", conf, "token")["instance"] == row["instance"]
        assert len(manager.appels) == 1
        try:
            service.ouvrir("cle-1", {"theme": "autre"}, "token")
            assert False
        except ValueError:
            pass
        def manager_http(path, body=None, raw=False):
            if path.endswith("/lookup"):
                return {"code": "TROUVE", "job_id": "a" * 32}
            if "/fichiers/" in path:
                return b"contenu " + path.rsplit("/", 1)[-1].encode()
            return {"etat": "TERMINEE"}
        with patch.object(service, "manager_http", side_effect=manager_http):
            inst = row["instance"]
            fichiers = service.manifeste(inst, "token")
            assert len(fichiers) == 2
            for f in fichiers:
                assert hashlib.sha256(service.fichier(inst, f["id"])).hexdigest() == f["sha256"]
            try:
                service.accuser(inst, {"accusant_id": "ack", "fichiers": []}, "token")
                assert False
            except ValueError:
                pass
            accuse = {"accusant_id": "ack", "fichiers": [
                {"id": f["id"], "sha256": f["sha256"]} for f in fichiers]}
            assert service.accuser(inst, accuse, "token")["accuse"]
            assert service.accuser(inst, accuse, "token")["accuse"]


def test_signature_transmet_configuration_et_jeton():
    import coord_firefox_delivery as livraison
    from unittest.mock import patch
    with tempfile.TemporaryDirectory() as dossier:
        service = livraison.Livraison({"stockage": dossier, "passerelle": "http://127.0.0.1:1234"}, cf, FauxManager({}))
        with patch.object(livraison, "http_json", return_value={"assertion": "sig"}) as appel:
            conf = {"type": "mission-firefox", "theme": "test"}
            assert service.signer("cle", conf, "mission-firefox.open", "token") == "sig"
            args = appel.call_args.args
            assert args[1:4] == ("/internal/assertion", "X-Coord-Client-Token", "token")
            assert args[4]["configuration"] == conf


def test_http_refuse_jeton_absent():
    import http.client
    import threading
    with tempfile.TemporaryDirectory() as dossier:
        config = {"stockage": dossier, "jeton_client": "test"}
        serveur = cf.boucle_http("127.0.0.1", 0, config, fabrique_manager=FauxManager)
        thread = threading.Thread(target=serveur.serve_forever, daemon=True)
        thread.start()
        try:
            conn = http.client.HTTPConnection("127.0.0.1", serveur.server_address[1], timeout=5)
            conn.request("GET", "/api/client/v2/catalogue")
            rep = conn.getresponse()
            assert rep.status == 401
            rep.read()
            conn.request("GET", "/api/client/v2/catalogue", headers={"X-Coord-Client-Token": "test"})
            rep = conn.getresponse()
            assert rep.status == 200 and json.loads(rep.read())["contract_version"] == "2"
            conn.close()
        finally:
            serveur.shutdown()
            serveur.server_close()
            thread.join()


if __name__ == "__main__":
    for nom, f in sorted(list(globals().items())):
        if nom.startswith("test_") and callable(f):
            f()
            print("OK", nom)
    print("TOUS LES TESTS PASSENT")
