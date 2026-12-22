# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Experimental LANG 0.6 subset: INFO unicast, volatile registry."""
import hashlib
import hmac
import json
import re
import threading
import time
from datetime import datetime
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import parse_qs, urlsplit

VERSION = "0.6"
MAX_BYTES = 1 << 20
ADDRESS = re.compile(r"[a-z0-9_-]{1,64}@[a-z0-9_-]{1,64}\Z")
UUID = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\Z")
FIELDS = {"id", "lang_version", "tour", "depart", "arrivee", "intention",
          "horodatage", "empreinte", "payload"}


def empreinte(p):
    """JCS for the restricted array of strings and a safe nonnegative integer."""
    tour = p["tour"]
    if type(tour) is not int or not 0 <= tour <= 2**53 - 1:
        raise ValueError("tour hors domaine JCS pris en charge")
    payload = p["payload"].replace("\r\n", "\n")
    data = [p["id"], tour, p["depart"], p["arrivee"], p["intention"], payload]
    encoded = json.dumps(data, ensure_ascii=False, separators=(",", ":"), allow_nan=False).encode("utf-8")
    return "sha256-jcs:" + hashlib.sha256(encoded).hexdigest()


class Rejet(Exception):
    def __init__(self, http, code):
        self.http, self.code = http, code
        super().__init__(code)


def refuse(code="FORMAT_INVALIDE", http=400):
    raise Rejet(http, code)


class Bus:
    """Atomic within this process; all state is lost when the process stops."""
    def __init__(self, capacity=100_000):
        self.lock = threading.RLock()
        self.tokens = {}
        self.addresses = {}
        self.seen = {}
        self.queues = {}
        self.pending = {}
        self.acked = set()
        self.capacity = capacity

    def inscrire(self, adresse, secret):
        if not ADDRESS.fullmatch(adresse) or not secret:
            raise ValueError("adresse ou jeton vide")
        with self.lock:
            self.addresses[adresse] = 0
            key = hashlib.sha256(secret.encode()).digest()
            self.tokens.setdefault(key, set()).add(adresse)
            self.queues.setdefault(adresse, [])

    def _covers(self, secret, adresse):
        key = hashlib.sha256(secret.encode()).digest()
        return bool(secret) and adresse in self.tokens.get(key, ())

    def deposer(self, p, secret, version):
        with self.lock:
            if not isinstance(p, dict) or set(p) != FIELDS:
                refuse()
            if not self._covers(secret, p.get("depart", "")):
                refuse("EMETTEUR_NON_AUTORISE", 403 if secret else 401)
            if version != VERSION:
                refuse("VERSION_LANG_INCONNUE")
            if p["lang_version"] != version:
                refuse()
            if not all(isinstance(p[k], str) for k in FIELDS - {"tour"}):
                refuse()
            if not UUID.fullmatch(p["id"]) or not ADDRESS.fullmatch(p["depart"]) or not ADDRESS.fullmatch(p["arrivee"]):
                refuse()
            if type(p["tour"]) is not int or not 0 <= p["tour"] <= 2**53 - 1:
                refuse()
            if p["intention"] != "INFO":
                refuse("INTENTION_INCONNUE")
            try:
                dt = datetime.fromisoformat(p["horodatage"].replace("Z", "+00:00"))
                if not p["horodatage"].endswith("Z") or dt.tzinfo is None:
                    refuse()
                if len(p["payload"].encode("utf-8")) > MAX_BYTES:
                    refuse("PAYLOAD_TROP_GROS", 413)
                expected = empreinte(p)
            except (ValueError, UnicodeError, TypeError):
                refuse()
            if not p["empreinte"].startswith("sha256-jcs:"):
                refuse("EMPREINTE_ALGO_INCONNU")
            if not hmac.compare_digest(expected.encode(), p["empreinte"].encode()):
                refuse("EMPREINTE_INVALIDE")
            if p["id"] in self.seen:
                code = "DUPLICATE_ID" if self.seen[p["id"]] == p["empreinte"] else "ID_CONFLIT"
                refuse(code, 409)
            dest = p["arrivee"]
            if dest not in self.addresses:
                refuse("ADRESSE_INCONNUE", 404)
            if p["tour"] != self.addresses[dest]:
                refuse("TOUR_INVALIDE", 409)
            if len(self.seen) >= self.capacity:
                refuse("REGISTRE_MEMOIRE_PLEIN", 503)  # experimental local limit
            self.seen[p["id"]] = p["empreinte"]
            self.queues[dest].append({"paquet": dict(p), "statut": "NORMAL"})

    def boite(self, adresse, secret):
        with self.lock:
            if not self._covers(secret, adresse):
                refuse("EMETTEUR_NON_AUTORISE", 403)
            if not self.queues.get(adresse):
                return None
            livre = self.queues[adresse].pop(0)
            self.pending[(adresse, livre["paquet"]["id"])] = livre
            return livre

    def ack(self, adresse, ident, secret):
        with self.lock:
            if not self._covers(secret, adresse):
                refuse("EMETTEUR_NON_AUTORISE", 403)
            key = (adresse, ident)
            if key in self.acked:
                refuse("ACK_DEJA_FAIT", 409)
            if key not in self.pending:
                refuse("ACK_ID_INCONNU", 404)
            del self.pending[key]
            self.acked.add(key)


def handler_for(bus):
    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        disable_nagle_algorithm = True

        def log_message(self, fmt, *args):
            pass

        def reply(self, status, obj=None):
            data = b"" if obj is None else json.dumps(obj, ensure_ascii=False, separators=(",", ":")).encode()
            self.send_response(status)
            if obj is not None:
                self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            if data:
                self.wfile.write(data)

        def secret(self):
            value = self.headers.get("Authorization", "")
            return value[7:] if value.startswith("Bearer ") else ""

        def do_POST(self):
            url = urlsplit(self.path)
            if url.path == "/v1/paquets":
                try:
                    size = int(self.headers.get("Content-Length", "-1"))
                    if size < 0 or size > MAX_BYTES:
                        self.close_connection = True
                        refuse("PAYLOAD_TROP_GROS" if size > MAX_BYTES else "FORMAT_INVALIDE",
                               413 if size > MAX_BYTES else 400)
                    raw = self.rfile.read(size)
                    if len(raw) != size:
                        refuse()
                    p = json.loads(raw.decode("utf-8"))
                    bus.deposer(p, self.secret(), self.headers.get("X-Coord-Lang-Version", ""))
                    self.send_response(202)
                    self.send_header("X-Coord-Statut", "NORMAL")
                    self.send_header("Content-Length", "0")
                    self.end_headers()
                except Rejet as e:
                    self.reply(e.http, {"code": e.code})
                except (ValueError, UnicodeError, TypeError, KeyError):
                    self.reply(400, {"code": "FORMAT_INVALIDE"})
                return
            parts = url.path.split("/")
            if len(parts) == 5 and parts[1:3] == ["v1", "paquets"] and parts[4] == "ack":
                try:
                    bus.ack(parse_qs(url.query).get("adresse", [""])[0], parts[3], self.secret())
                    self.reply(200)
                except Rejet as e:
                    self.reply(e.http, {"code": e.code})
                return
            self.close_connection = True
            self.reply(404)

        def do_GET(self):
            url = urlsplit(self.path)
            if url.path != "/v1/boite":
                self.reply(404)
                return
            try:
                livre = bus.boite(parse_qs(url.query).get("adresse", [""])[0], self.secret())
                self.reply(204 if livre is None else 200, livre)
            except Rejet as e:
                self.reply(e.http, {"code": e.code})
    return Handler


def serve(bus, port=0):
    """Create a loopback-only server; caller owns serve_forever/shutdown."""
    class LocalServer(ThreadingHTTPServer):
        request_queue_size = 128
    return LocalServer(("127.0.0.1", port), handler_for(bus))


if __name__ == "__main__":
    bus = Bus()
    bus.inscrire("demo@local", "demo-local-only")
    server = serve(bus, 8791)
    print("Prototype local sur http://127.0.0.1:8791", flush=True)
    try:
        server.serve_forever()
    finally:
        server.server_close()
