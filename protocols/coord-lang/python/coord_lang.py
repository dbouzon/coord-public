# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""COORD Lang 0.8 candidate — bus autonome à état volatil borné."""
from __future__ import annotations

from collections import Counter, deque
from dataclasses import dataclass, field
from datetime import datetime, timezone
import hashlib
import hmac
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
import re
import socket
import threading
import time
from urllib.parse import parse_qs, urlsplit
import uuid

VERSION = "0.8"
MAX_TOUR = 2**53 - 1
MAX_BYTES = 1 << 20
PILOTE = "pilote@coord"
TOUR = "coordinatrice@systeme"
INTENTIONS = frozenset(("CONTRIBUTION", "VERDICT", "DEMANDE", "INFO",
                        "ECHEC_TECHNIQUE", "GOUVERNANCE"))
CHAMPS = frozenset(("id", "lang_version", "tour", "depart", "arrivee",
                    "intention", "horodatage", "empreinte", "payload"))
PROCESS = re.compile(r"[a-z0-9_-]{1,64}\Z")
ADRESSE = re.compile(r"[a-z0-9_-]{1,64}@[a-z0-9_-]{1,64}\Z")
UUID = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\Z")
DATE = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z\Z", re.ASCII)


class Rejet(Exception):
    def __init__(self, http: int, code: str):
        self.http, self.code = http, code
        super().__init__(code)


def rejeter(code="FORMAT_INVALIDE", http=400):
    raise Rejet(http, code)


def nouvel_id() -> str:
    return str(uuid.uuid4())


def normaliser_payload(payload: str) -> str:
    return payload.replace("\r\n", "\n")


def empreinte(p: dict) -> str:
    tour = p["tour"]
    if type(tour) is not int or not 0 <= tour <= MAX_TOUR:
        raise ValueError("tour hors domaine JCS")
    # Sous-ensemble JCS : tableau de chaînes Unicode et entier sûr.
    donnees = [p["id"], tour, p["depart"], p["arrivee"], p["intention"],
               normaliser_payload(p["payload"])]
    if not all(type(donnees[i]) is str for i in (0, 2, 3, 4, 5)):
        raise ValueError("champ JCS invalide")
    brut = json.dumps(donnees, ensure_ascii=False, separators=(",", ":"),
                      allow_nan=False).encode("utf-8")
    return "sha256-jcs:" + hashlib.sha256(brut).hexdigest()


def signer(p: dict) -> dict:
    q = dict(p)
    q["empreinte"] = empreinte(q)
    return q


def maintenant_utc() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z")


def json_strict(raw: bytes):
    """Lit du JSON UTF-8 sans clés répétées ni constantes non finies."""
    def paires(ps):
        objet = {}
        for cle, valeur in ps:
            if cle in objet:
                raise ValueError("clé dupliquée")
            objet[cle] = valeur
        return objet

    def interdit(_):
        raise ValueError("constante JSON non finie")

    try:
        return json.loads(raw.decode("utf-8"), object_pairs_hook=paires,
                          parse_constant=interdit)
    except (ValueError, UnicodeError, RecursionError):
        rejeter()


def _hash_secret(secret: str) -> bytes:
    return hashlib.sha256(secret.encode("utf-8")).digest()


def _date_valide(s: str) -> bool:
    if not DATE.fullmatch(s):
        return False
    try:
        # datetime valide le calendrier ; il accepte aussi la fraction longue.
        datetime.fromisoformat(s[:-1] + "+00:00")
        return True
    except ValueError:
        return False


@dataclass
class Membre:
    statut: str = "ACTIF"
    silence: int = 0
    file: deque = field(default_factory=deque)
    attente: dict = field(default_factory=dict)
    ack: set = field(default_factory=set)


@dataclass
class Process:
    tour: int = 0
    membres: dict = field(default_factory=dict)
    actifs: set = field(default_factory=set)


@dataclass
class Jeton:
    departs: frozenset
    expiration: float | None = None
    revoque: bool = False


class Bus:
    """Bus volatil. Les méthodes publiques sont atomiques sous un verrou."""
    def __init__(self, capacite=100_000, max_livraisons=200_000,
                 max_membres=10_000, max_jetons=10_000, seuil_silence=3,
                 horloge=time.time):
        if min(capacite, max_livraisons, max_membres, max_jetons, seuil_silence) < 1:
            raise ValueError("bornes strictement positives exigées")
        self.lock = threading.RLock()
        self.capacite = capacite
        self.max_livraisons = max_livraisons
        self.max_membres = max_membres
        self.max_jetons = max_jetons
        self.seuil_silence = seuil_silence
        self.horloge = horloge
        self.process = {}
        self.adresses = {}
        self._jetons = {}
        self._vus = {}
        self._diffusions = set()
        self._livraisons = 0
        self.compteurs = Counter()
        self.alertes = deque(maxlen=256)
        self._stop = threading.Event()
        self._ordonnanceur = None

    def inscrire_process(self, nom, adresses):
        if not PROCESS.fullmatch(nom):
            raise ValueError("process invalide")
        adresses = list(adresses)
        if not adresses:
            raise ValueError("au moins une adresse requise")
        if any(not ADRESSE.fullmatch(a) or a.split("@", 1)[1] != nom for a in adresses):
            raise ValueError("adresse incompatible avec le process")
        with self.lock:
            nouvelles = set(adresses) - self.adresses.keys()
            if len(self.adresses) + len(nouvelles) > self.max_membres:
                raise ValueError("limite membres")
            pr = self.process.setdefault(nom, Process())
            for a in adresses:
                pr.membres.setdefault(a, Membre())
                self.adresses[a] = nom

    def emettre_jeton(self, secret, departs, expiration=None):
        if not secret:
            raise ValueError("secret vide")
        departs = frozenset(departs)
        if not departs or len(departs) > self.max_membres:
            raise ValueError("périmètre jeton invalide")
        cle = _hash_secret(secret)
        with self.lock:
            if cle not in self._jetons and len(self._jetons) >= self.max_jetons:
                raise ValueError("limite jetons")
            self._jetons[cle] = Jeton(frozenset(departs), expiration)

    def revoquer_jeton(self, secret):
        with self.lock:
            j = self._jetons.get(_hash_secret(secret))
            if j:
                j.revoque = True

    def _jeton(self, secret):
        j = self._jetons.get(_hash_secret(secret)) if secret else None
        if not j or j.revoque or (j.expiration is not None and self.horloge() >= j.expiration):
            return None
        return j

    def jeton_valide(self, secret):
        with self.lock:
            return self._jeton(secret) is not None

    def _auth_depot(self, secret, depart):
        j = self._jeton(secret)
        if j is None:
            rejeter("EMETTEUR_NON_AUTORISE", 401)
        if depart not in j.departs:
            rejeter("EMETTEUR_NON_AUTORISE", 403)

    def _auth_boite(self, secret, adresse):
        j = self._jeton(secret)
        if j is None or adresse not in j.departs:
            rejeter("EMETTEUR_NON_AUTORISE", 403)

    def incrementer_tour(self, process):
        """À appeler par la tour hôte autorisée, jamais via une route publique."""
        with self.lock:
            pr = self.process.get(process)
            if pr is None:
                return
            if pr.tour >= MAX_TOUR:
                raise ValueError("tour maximal atteint")
            pr.tour += 1
            for a, m in pr.membres.items():
                if a in pr.actifs:
                    m.silence = 0
                else:
                    m.silence += 1
                    if m.silence >= self.seuil_silence:
                        m.statut = "ABSENTE"
            pr.actifs.clear()
            # Une clé de diffusion n'est utile que jusqu'à l'avancement du tour.
            self._diffusions = {k for k in self._diffusions if k[0] != process}

    def reactiver(self, adresse):
        """Acte réservé au pilote hôte autorisé."""
        with self.lock:
            nom = self.adresses.get(adresse)
            if nom is not None:
                m = self.process[nom].membres[adresse]
                m.statut, m.silence = "ACTIF", 0

    def _forme(self, p):
        if not UUID.fullmatch(p["id"]) or p["lang_version"] != VERSION:
            rejeter()
        if type(p["tour"]) is not int or not 0 <= p["tour"] <= MAX_TOUR:
            rejeter()
        if not ADRESSE.fullmatch(p["depart"]):
            rejeter()
        if not ADRESSE.fullmatch(p["arrivee"]) and not PROCESS.fullmatch(p["arrivee"]):
            rejeter()
        if p["intention"] not in INTENTIONS:
            rejeter("INTENTION_INCONNUE")
        if not _date_valide(p["horodatage"]):
            rejeter()
        try:
            taille = len(p["payload"].encode("utf-8"))
        except UnicodeError:
            rejeter()
        if taille > MAX_BYTES:
            rejeter("PAYLOAD_TROP_GROS", 413)

    def _membre(self, a):
        nom = self.adresses.get(a)
        return self.process[nom].membres[a] if nom is not None else None

    def _tour_et_destinations(self, p):
        dest, dep, intention, tour = (p[k] for k in ("arrivee", "depart", "intention", "tour"))
        diffusion = "@" not in dest
        cle = (dest, dep, tour) if diffusion else None
        if cle is not None and cle in self._diffusions:
            rejeter("DIFFUSION_LIMITEE", 429)
        nom = dest if diffusion else self.adresses.get(dest)
        pr = self.process.get(nom)
        if intention != "GOUVERNANCE" and pr is None:
            rejeter("ADRESSE_INCONNUE", 404)
        courant = pr.tour if pr is not None else 0
        if intention == "ECHEC_TECHNIQUE":
            if tour > courant:
                rejeter("TOUR_INVALIDE", 409)
            statut = "EN_RETARD" if tour < courant else "NORMAL"
        elif intention == "GOUVERNANCE" and dep == PILOTE:
            statut = "NORMAL"
        elif intention == "GOUVERNANCE":
            if tour > courant:
                rejeter("TOUR_INVALIDE", 409)
            statut = "EN_RETARD" if tour < courant else "NORMAL"
        elif intention == "DEMANDE" and dest == TOUR:
            statut = "NORMAL"
        else:
            if tour != courant:
                rejeter("TOUR_INVALIDE", 409)
            m = self._membre(dest)
            if not diffusion and m is not None and m.statut == "ABSENTE":
                rejeter("DESTINATAIRE_ABSENT", 409)
            statut = "NORMAL"
        if intention == "GOUVERNANCE":
            destinations = [PILOTE] if self._membre(PILOTE) is not None else []
        elif intention == "DEMANDE" and dest == TOUR:
            destinations = [TOUR] if self._membre(TOUR) is not None else []
        elif diffusion:
            destinations = ([a for a, m in pr.membres.items()
                             if m.statut != "ABSENTE" and a != dep] if pr else [])
        else:
            destinations = [dest] if self._membre(dest) is not None else []
        return statut, destinations, cle

    def deposer(self, p, secret, version):
        with self.lock:
            if type(p) is not dict:
                rejeter()
            self._auth_depot(secret, p.get("depart", "") if type(p.get("depart", "")) is str else "")
            if version != VERSION:
                rejeter("VERSION_LANG_INCONNUE")
            if p.get("lang_version") != version or set(p) != CHAMPS:
                rejeter()
            if any(type(p[k]) is not str for k in CHAMPS - {"tour"}):
                rejeter()
            self._forme(p)
            if not p["empreinte"].startswith("sha256-jcs:"):
                rejeter("EMPREINTE_ALGO_INCONNU")
            try:
                expected = empreinte(p)
                valide = hmac.compare_digest(expected.encode(), p["empreinte"].encode("utf-8"))
            except (ValueError, UnicodeError):
                rejeter()
            if not valide:
                rejeter("EMPREINTE_INVALIDE")
            ident = p["id"]
            if ident in self._vus:
                if self._vus[ident] == p["empreinte"]:
                    rejeter("DUPLICATE_ID", 409)
                self.alertes.append({"code": "ID_CONFLIT", "id": ident,
                                     "depart": p["depart"], "intention": p["intention"]})
                rejeter("ID_CONFLIT", 409)
            statut, destinations, cle = self._tour_et_destinations(p)
            if len(self._vus) >= self.capacite or self._livraisons + len(destinations) > self.max_livraisons:
                rejeter("REGISTRE_MEMOIRE_PLEIN", 503)
            # Réserver toute la diffusion avant de rendre un effet visible.
            paquet = dict(p)
            livre = {"paquet": paquet, "statut": statut}
            self._vus[ident] = p["empreinte"]
            if cle is not None:
                self._diffusions.add(cle)
            for a in destinations:
                self._membre(a).file.append(dict(livre))
            self._livraisons += len(destinations)
            nom = self.adresses.get(p["depart"])
            if nom is not None:
                self.process[nom].actifs.add(p["depart"])
            self.compteurs["depots"] += 1
            if statut == "EN_RETARD":
                self.compteurs["en_retard"] += 1
            return statut

    def boite(self, adresse, secret):
        with self.lock:
            self._auth_boite(secret, adresse)
            m = self._membre(adresse)
            if m is None or not m.file:
                return None
            livre = m.file.popleft()
            m.attente[livre["paquet"]["id"]] = livre
            self.process[self.adresses[adresse]].actifs.add(adresse)
            return {"paquet": dict(livre["paquet"]), "statut": livre["statut"]}

    def ack(self, adresse, ident, secret):
        with self.lock:
            self._auth_boite(secret, adresse)
            m = self._membre(adresse)
            if m is None:
                rejeter("ADRESSE_INCONNUE", 404)
            if ident in m.attente:
                del m.attente[ident]
                m.ack.add(ident)
                self._livraisons -= 1
                self.process[self.adresses[adresse]].actifs.add(adresse)
                return
            if ident in m.ack:
                rejeter("ACK_DEJA_FAIT", 409)
            rejeter("ACK_ID_INCONNU", 404)

    def reproposer(self):
        with self.lock:
            for pr in self.process.values():
                for m in pr.membres.values():
                    if m.attente:
                        # Les identifiants en attente gardent leur réservation.
                        m.file.extendleft(reversed(list(m.attente.values())))
                        m.attente.clear()

    def demarrer_ordonnanceur(self, intervalle=30.0):
        """La reproposition est périodique ; les tours restent commandés par l'hôte."""
        if intervalle <= 0:
            raise ValueError("intervalle invalide")
        with self.lock:
            if self._ordonnanceur is not None:
                raise RuntimeError("ordonnanceur déjà démarré")
            self._stop.clear()
            def boucle():
                while not self._stop.wait(intervalle):
                    self.reproposer()
            self._ordonnanceur = threading.Thread(target=boucle, daemon=True)
            self._ordonnanceur.start()

    def fermer(self):
        with self.lock:
            t = self._ordonnanceur
            self._stop.set()
        if t is not None:
            t.join()
        with self.lock:
            self._ordonnanceur = None

    def empreinte_enregistree(self, ident):
        with self.lock:
            return self._vus.get(ident)


def handler_for(bus):
    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        disable_nagle_algorithm = True

        def log_message(self, fmt, *args):
            pass

        def secret(self):
            s = self.headers.get("Authorization", "")
            return s[7:].strip() if s.startswith("Bearer ") else ""

        def repondre(self, statut, obj=None, headers=None):
            data = (json.dumps(obj, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
                    if obj is not None else b"")
            self.send_response(statut)
            if obj is not None:
                self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            for k, v in (headers or {}).items():
                self.send_header(k, v)
            self.end_headers()
            if data:
                self.wfile.write(data)

        def rejet(self, exc):
            with bus.lock:
                bus.compteurs["rejets:" + exc.code] += 1
            self.repondre(exc.http, {"code": exc.code})

        def do_POST(self):
            u = urlsplit(self.path)
            try:
                if u.path == "/v1/paquets":
                    if self.headers.get("Transfer-Encoding"):
                        self.close_connection = True
                        rejeter()
                    if not bus.jeton_valide(self.secret()):
                        self.close_connection = True
                        rejeter("EMETTEUR_NON_AUTORISE", 401)
                    longueurs = self.headers.get_all("Content-Length", [])
                    valeur = longueurs[0] if len(longueurs) == 1 else ""
                    significatifs = valeur.lstrip("0") or "0"
                    if not valeur.isascii() or not valeur.isdigit():
                        n = -1
                    elif len(significatifs) > len(str(MAX_BYTES)):
                        n = MAX_BYTES + 1
                    else:
                        n = int(significatifs)
                    if n < 0 or n > MAX_BYTES:
                        self.close_connection = True
                        rejeter("PAYLOAD_TROP_GROS" if n > MAX_BYTES else "FORMAT_INVALIDE",
                                413 if n > MAX_BYTES else 400)
                    self.connection.settimeout(30)
                    raw = self.rfile.read(n)
                    if len(raw) != n:
                        self.close_connection = True
                        rejeter()
                    p = json_strict(raw)
                    statut = bus.deposer(p, self.secret(), self.headers.get("X-Coord-Lang-Version", ""))
                    self.repondre(202, headers={"X-Coord-Statut": statut})
                    return
                parties = u.path.split("/")
                if len(parties) == 5 and parties[1:3] == ["v1", "paquets"] and parties[4] == "ack":
                    adresse = parse_qs(u.query).get("adresse", [""])[0]
                    bus.ack(adresse, parties[3], self.secret())
                    self.repondre(200)
                    return
                self.repondre(404)
            except Rejet as exc:
                self.rejet(exc)

        def do_GET(self):
            u = urlsplit(self.path)
            try:
                if u.path != "/v1/boite":
                    self.repondre(404)
                    return
                adresse = parse_qs(u.query).get("adresse", [""])[0]
                livre = bus.boite(adresse, self.secret())
                self.repondre(200, livre) if livre is not None else self.repondre(204)
            except Rejet as exc:
                self.rejet(exc)

    return Handler


class ServeurHTTP(ThreadingHTTPServer):
    """Nombre de connexions HTTP simultanées borné."""
    daemon_threads = True

    def __init__(self, address, bus, max_connexions=64, intervalle_reproposition=30):
        if address[0] not in ("127.0.0.1", "::1", "localhost"):
            raise ValueError("écoute loopback requise")
        if address[0] == "::1":
            self.address_family = socket.AF_INET6
        if max_connexions < 1:
            raise ValueError("borne de connexions invalide")
        if intervalle_reproposition <= 0:
            raise ValueError("intervalle invalide")
        self.bus = bus
        self.intervalle_reproposition = intervalle_reproposition
        self._slots = threading.BoundedSemaphore(max_connexions)
        super().__init__(address, handler_for(bus))

    def serve_forever(self, poll_interval=0.5):
        self.bus.demarrer_ordonnanceur(self.intervalle_reproposition)
        try:
            super().serve_forever(poll_interval)
        finally:
            self.bus.fermer()

    def process_request(self, request, client_address):
        if not self._slots.acquire(blocking=False):
            self.shutdown_request(request)
            return
        try:
            request.settimeout(30)
            super().process_request(request, client_address)
        except BaseException:
            self._slots.release()
            raise

    def process_request_thread(self, request, client_address):
        try:
            super().process_request_thread(request, client_address)
        finally:
            self._slots.release()


def main():
    """Démarrage local. Le fichier de configuration doit être privé (0600)."""
    import argparse
    import os
    import stat
    import secrets
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True, help="fichier JSON privé de configuration")
    parser.add_argument("--port", type=int, default=8791)
    parser.add_argument("--sessions-file", required=True, help="nouveau fichier privé des jetons de cette session")
    args = parser.parse_args()
    fd = os.open(args.config, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
    with os.fdopen(fd, encoding="utf-8") as f:
        mode = os.fstat(f.fileno()).st_mode
        if not stat.S_ISREG(mode) or mode & 0o077:
            parser.error("configuration régulière privée requise (0600)")
        cfg = json.load(f)
    bus = Bus(**cfg.get("bornes", {}))
    for nom, adresses in cfg.get("process", {}).items():
        bus.inscrire_process(nom, adresses)
    sessions = {}
    for jeton in cfg.get("jetons", []):
        nom = jeton["nom"]
        if not isinstance(nom, str) or not PROCESS.fullmatch(nom) or nom in sessions:
            parser.error("nom de jeton invalide ou dupliqué")
        secret = secrets.token_urlsafe(32)
        bus.emettre_jeton(secret, jeton["departs"], jeton.get("expiration"))
        sessions[nom] = secret
    with ServeurHTTP(("127.0.0.1", args.port), bus) as serveur:
        # Création exclusive : ne jamais écraser un fichier ou publier de secret sur stdout.
        fd = os.open(args.sessions_file, os.O_WRONLY | os.O_CREAT | os.O_EXCL |
                     getattr(os, "O_NOFOLLOW", 0), 0o600)
        with os.fdopen(fd, "w", encoding="utf-8") as f:
            json.dump(sessions, f)
        print("COORD_LANG_READY " + str(serveur.server_address[1]), flush=True)
        try:
            serveur.serve_forever()
        except KeyboardInterrupt:
            pass


if __name__ == "__main__":
    main()
