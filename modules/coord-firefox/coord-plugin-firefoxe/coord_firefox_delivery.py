# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0
"""Pont HTTP Firefox. Les réservations métier restent sous autorité du Manager."""
import hashlib
import hmac
import json
import os
import sqlite3
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


def http_json(base, path, token_header, token, body=None, raw=False):
    if not base or not token:
        raise RuntimeError("SERVICE_NON_CONFIGURE")
    req = urllib.request.Request(base.rstrip("/") + path,
        data=None if body is None else json.dumps(body).encode(),
        headers={token_header: token, "Content-Type": "application/json"},
        method="GET" if body is None else "POST")
    # Ne pas transmettre de jeton à une destination de redirection.
    class SansRedirection(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *args, **kwargs):
            return None
    with urllib.request.build_opener(SansRedirection).open(req, timeout=15) as rep:
        data = rep.read(16 * 1024 * 1024 + 1)
    if len(data) > 16 * 1024 * 1024:
        raise RuntimeError("REPONSE_TROP_GRANDE")
    return data if raw else json.loads(data)


def empreinte_config(charge):
    # Le schéma accepté ne contient que chaînes, objets à clés de rôles et entier.
    canon = json.dumps(charge, ensure_ascii=False, sort_keys=True, separators=(",", ":"), allow_nan=False)
    return "sha256-jcs:" + hashlib.sha256(canon.encode()).hexdigest()


class Livraison:
    def __init__(self, config, module, manager):
        self.c, self.m, self.manager = config, module, manager
        self.path = str(Path(config["stockage"]) / "livraisons.sqlite")
        Path(config["stockage"]).mkdir(mode=0o700, parents=True, exist_ok=True)
        with self.db() as db:
            db.executescript("""
              CREATE TABLE IF NOT EXISTS demandes (
                cle TEXT PRIMARY KEY, empreinte TEXT NOT NULL, configuration TEXT NOT NULL,
                instance TEXT UNIQUE NOT NULL, etat TEXT NOT NULL, cree REAL NOT NULL,
                job TEXT NOT NULL DEFAULT '', accuse TEXT NOT NULL DEFAULT '');
              CREATE TABLE IF NOT EXISTS fichiers (
                instance TEXT NOT NULL, id TEXT NOT NULL, nom TEXT NOT NULL,
                sha TEXT NOT NULL, contenu BLOB NOT NULL, PRIMARY KEY(instance,id));
            """)
        os.chmod(self.path, 0o600)

    def db(self):
        db = sqlite3.connect(self.path, timeout=10)
        db.row_factory = sqlite3.Row
        return db

    def signer(self, cle, conf, operation, token):
        if self.c.get("fabrique_assertion"):
            return self.c["fabrique_assertion"](cle, conf, operation, token)
        rep = http_json(self.c.get("passerelle"), "/internal/assertion",
                        "X-Coord-Client-Token", token,
                        {"cle_idempotence": cle, "configuration": conf, "operation": operation})
        return rep["assertion"]

    def manager_http(self, path, body=None, raw=False):
        return http_json(self.c.get("manager_url"), path, "X-Coord-Manager-Token",
                         self.c.get("manager_token"), body, raw)

    def ouvrir(self, cle, conf, token):
        if not isinstance(conf, dict) or not isinstance(conf.get("theme"), str) or not conf["theme"].strip():
            raise ValueError("CONFIG_INVALIDE")
        if set(conf) - {"theme", "modeles", "gateway", "max_messages"}:
            raise ValueError("CONFIG_INVALIDE")
        charge = {"type": "mission-firefox", **conf}
        emp = empreinte_config(charge)
        inst = self.m.instance_id_depuis_cle(cle)
        with self.db() as db:
            cur = db.execute("INSERT OR IGNORE INTO demandes(cle,empreinte,configuration,instance,etat,cree) VALUES(?,?,?,?,?,?)",
                (cle, emp, json.dumps(charge), inst, "INCERTAIN", time.time()))
            nouveau = cur.rowcount == 1
            row = db.execute("SELECT * FROM demandes WHERE cle=?", (cle,)).fetchone()
            if row["empreinte"] != emp:
                raise ValueError("CONFLIT_EMPREINTE")
        if nouveau:
            assertion = self.signer(cle, charge, "mission-firefox.open", token)
            # Une admission Lang ne constitue pas un résultat métier.
            self.m.traiter_open({"request_id": self.m.request_id_depuis_cle(cle),
                "theme": conf["theme"], "configuration": conf,
                "cle_idempotence": cle, "assertion": assertion}, self.c, self.manager)
            with self.db() as db:
                db.execute("UPDATE demandes SET etat='ADMISE' WHERE cle=?", (cle,))
        return self.resume(inst)

    def resume(self, inst):
        with self.db() as db:
            row = db.execute("SELECT * FROM demandes WHERE instance=?", (inst,)).fetchone()
            if not row:
                raise KeyError("INSTANCE_INCONNUE")
            return dict(row)

    def actualiser(self, inst, token):
        row = self.resume(inst)
        if row["etat"] in ("LIVREE", "TERMINEE", "ECHEC", "INTERROMPUE"):
            return row
        conf = json.loads(row["configuration"])
        assertion = self.signer(row["cle"], conf, "mission-firefox.lookup", token)
        charge = json.loads(assertion)["charge"]
        rep = self.manager_http("/api/missions/mission-firefox/lookup", {
            "owner_id": charge["owner_id"], "cle_idempotence": row["cle"],
            "empreinte": row["empreinte"], "assertion": assertion})
        job = rep.get("job_id", "")
        if rep.get("code") != "TROUVE" or not job:
            raise RuntimeError("RECONCILIATION_REQUISE")
        if not __import__("re").fullmatch(r"[a-f0-9]{32}", job):
            raise RuntimeError("JOB_INVALIDE")
        etat = self.manager_http("/api/missions/missiona/" + job).get("etat")
        if etat not in ("EN_COURS", "TERMINEE", "ECHEC", "INTERROMPUE"):
            raise RuntimeError("ETAT_INCONNU")
        fichiers = []
        if etat == "TERMINEE":
            for nom in ("livrable.txt", "trace.json"):
                contenu = self.manager_http("/api/missions/missiona/" + job + "/fichiers/" + nom, raw=True)
                fichiers.append((inst, nom, nom, hashlib.sha256(contenu).hexdigest(), contenu))
        with self.db() as db:
            db.execute("UPDATE demandes SET job=?, etat=? WHERE instance=? AND etat<>'LIVREE'", (job, etat, inst))
            for f in fichiers:
                db.execute("INSERT OR IGNORE INTO fichiers VALUES(?,?,?,?,?)", f)
        return self.resume(inst)

    def manifeste(self, inst, token):
        row = self.actualiser(inst, token)
        if row["etat"] not in ("TERMINEE", "LIVREE"):
            raise RuntimeError("RESULTAT_NON_PRET")
        with self.db() as db:
            fs = db.execute("SELECT id,nom,sha,length(contenu) AS taille FROM fichiers WHERE instance=? ORDER BY id", (inst,)).fetchall()
        return [{"id": f["id"], "nom": f["nom"], "sha256": f["sha"], "taille_octets": f["taille"],
                 "type_mime": "application/json" if f["id"].endswith(".json") else "text/plain"} for f in fs]

    def accuser(self, inst, body, token):
        fs = self.manifeste(inst, token)
        accusant = body.get("accusant_id")
        if not isinstance(accusant, str) or not self.m.CLE_RE.fullmatch(accusant):
            raise ValueError("ACCUSANT_INVALIDE")
        attendus = {f["id"]: f["sha256"] for f in fs}
        recus = body.get("fichiers")
        if not isinstance(recus, list) or len(recus) != len(attendus):
            raise ValueError("ACCUSE_INCOMPLET")
        if any(not isinstance(f, dict) for f in recus):
            raise ValueError("ACCUSE_INVALIDE")
        if {f.get("id"): f.get("sha256") for f in recus} != attendus:
            raise ValueError("ACCUSE_DIVERGENT")
        with self.db() as db:
            row = db.execute("SELECT accuse FROM demandes WHERE instance=?", (inst,)).fetchone()
            if row["accuse"] and row["accuse"] != accusant:
                raise ValueError("ACCUSE_CONFLIT")
            db.execute("UPDATE demandes SET etat='LIVREE',accuse=? WHERE instance=?", (accusant, inst))
        return {"instance_id": inst, "accuse": True, "etat": "LIVREE"}

    def fichier(self, inst, nom):
        self.resume(inst)
        with self.db() as db:
            row = db.execute("SELECT contenu,sha FROM fichiers WHERE instance=? AND id=?", (inst, nom)).fetchone()
        if not row:
            raise KeyError("FICHIER_INCONNU")
        data = bytes(row["contenu"])
        if hashlib.sha256(data).hexdigest() != row["sha"]:
            raise RuntimeError("FICHIER_CORROMPU")
        return data


def serveur(hote, port, config, module, fabrique_manager):
    if hote != "127.0.0.1" or not config.get("jeton_client"):
        raise ValueError("LOOPBACK_ET_JETON_REQUIS")
    manager = fabrique_manager(config)
    service = Livraison(config, module, manager)
    class Pont(BaseHTTPRequestHandler):
        def log_message(self, *args):
            pass

        def envoyer(self, code, data, mime="application/json"):
            brut = data if isinstance(data, bytes) else json.dumps(data).encode()
            self.send_response(code)
            self.send_header("Content-Type", mime)
            self.send_header("Content-Length", str(len(brut)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(brut)

        def corps(self):
            n = int(self.headers.get("Content-Length", "0"))
            if not 0 < n <= module.MAX_LIGNE:
                raise ValueError("CORPS_INVALIDE")
            obj = json.loads(self.rfile.read(n))
            if not isinstance(obj, dict):
                raise ValueError("CORPS_INVALIDE")
            return obj

        def traiter(self):
            token = self.headers.get("X-Coord-Client-Token", "")
            if not token or not hmac.compare_digest(token.encode(), config["jeton_client"].encode()):
                return self.envoyer(401, {"error": {"code": "AUTH_REQUIS"}})
            try:
                base = "/api/client/v2/"
                if self.path == base + "catalogue" and self.command == "GET":
                    return self.envoyer(200, {"contract_version": "2", "matrices": [
                        {"id": "mission-firefox", "version": "1", "valeurs_par_defaut": {"max_messages": 24}}]})
                if self.path == base + "instances" and self.command == "POST":
                    cle = self.headers.get("Idempotency-Key", "")
                    if not module.CLE_RE.fullmatch(cle):
                        raise ValueError("CLE_IDEMPOTENCE_INVALIDE")
                    body = self.corps()
                    row = service.ouvrir(cle, body.get("configuration"), token)
                    return self.envoyer(202, {"instance_id": row["instance"], "etat": "EN_COURS",
                        "resultats_disponibles": False, "created_at": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(row["cree"]))})
                prefix = base + "instances/"
                if self.path.startswith(prefix):
                    parts = self.path[len(prefix):].split("/")
                    inst = parts[0]
                    if self.command == "GET" and len(parts) == 1:
                        row = service.actualiser(inst, token)
                        return self.envoyer(200, {"instance_id": inst, "etat": row["etat"],
                            "resultats_disponibles": row["etat"] in ("TERMINEE", "LIVREE")})
                    if self.command == "GET" and parts[1:] == ["manifest"]:
                        fs = service.manifeste(inst, token)
                        return self.envoyer(200, {"instance_id": inst, "fichiers": fs})
                    if self.command == "GET" and len(parts) == 3 and parts[1] == "files":
                        return self.envoyer(200, service.fichier(inst, parts[2]), "application/octet-stream")
                    if self.command == "POST" and parts[1:] == ["ack"]:
                        return self.envoyer(200, service.accuser(inst, self.corps(), token))
                return self.envoyer(404, {"error": {"code": "ROUTE_INCONNUE"}})
            except KeyError:
                return self.envoyer(404, {"error": {"code": "RESSOURCE_INCONNUE"}})
            except ValueError as exc:
                return self.envoyer(409 if str(exc).startswith(("CONFLIT", "ACCUSE")) else 400, {"error": {"code": str(exc)}})
            except (RuntimeError, OSError, urllib.error.URLError, module.Refus, module.coord_net.RemiseIncertaine):
                return self.envoyer(503, {"error": {"code": "RECONCILIATION_REQUISE"}})

        do_GET = traiter
        do_POST = traiter
    return ThreadingHTTPServer((hote, port), Pont)
