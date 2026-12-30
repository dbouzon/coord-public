#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""coord-linear — connecteur Linear léger (lot 1, issue #286, branche vibe/coord-linear-01-99e931).

Périmètre Python stdlib : réception webhook Linear (HMAC, Linear-Delivery,
ordre strict de validation), machine à états SQLite WAL, dépôt Lang via
Coord Net/TCC (modules existants coord_net / coord_lang_c), client GraphQL
OAuth Linear (429/Retry-After, retries 1/4/16 s, relecture du marqueur avant
publication). La logique métier et la mission simulée restent côté serveur
COORD (#288) : ce connecteur ne sélectionne aucune mission depuis les textes.

Aucun appel réseau réel sans configuration valide ; écoute 127.0.0.1
uniquement ; secrets en fichiers 0600 hors Git et hors logs.
"""
from __future__ import annotations

import argparse
import hashlib
import hmac
import json
import os
import random
import re
import signal
import socket
import sqlite3
import stat
import sys
import threading
import time
import urllib.error
import urllib.request
import uuid
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlsplit

# Réutilisation des modules existants au SHA de départ (plan PLAN_ACCEPTE #8194959484).
_REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
sys.path.insert(0, os.path.join(_REPO, "protocols", "coord-lang", "python", "coord-lang-c"))
import coord_lang_c  # noqa: E402
import coord_net  # noqa: E402

VERSION = "0.1.0"
MAX_CORPS = 1 << 20  # 1 Mo, jamais tronqué
FENETRE_TAMPON_MS = 60_000  # ±60 s
ATTENTE_S = 60
ERREUR_S = 180
RETRYS_S = (1.0, 4.0, 16.0)
MARQUEUR = "[coord:{req}:{role}]"
ROLES = ("thought:accuse", "thought:attente", "thought:tour", "response", "error")
ETATS_TERMINAUX = ("repondue", "close", "echec")
TRANSITIONS = {
    "enregistree": ("annoncee", "echec"),
    "annoncee": ("transmise", "echec"),
    "transmise": ("reponse_recue", "echec"),
    "reponse_recue": ("repondue", "echec"),
    "repondue": ("close", "echec"),
    "close": (),
    "echec": (),
}
HEX64 = re.compile(r"[0-9a-f]{64}\Z")
DATE = re.compile(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z\Z", re.ASCII)


class ConfigInvalide(Exception):
    pass


class Refus(Exception):
    def __init__(self, http: int, code: str):
        self.http, self.code = http, code
        super().__init__(code)


def maintenant() -> float:
    return time.time()


def horodatage() -> str:
    return datetime.now(timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z")


def _json_strict(raw: bytes):
    def paires(ps):
        obj = {}
        for k, v in ps:
            if k in obj:
                raise ValueError("clé dupliquée")
            obj[k] = v
        return obj
    try:
        return json.loads(raw.decode("utf-8"), object_pairs_hook=paires,
                          parse_constant=lambda _: (_ for _ in ()).throw(ValueError("constante")))
    except (ValueError, UnicodeError, RecursionError):
        raise Refus(400, "JSON_INVALIDE")


def redacter(texte: str) -> str:
    """Journalisation sans fuite : jamais de corps, secrets ni URL."""
    return re.sub(r"https?://\S+", "<url-redactee>", str(texte))[:200]


class Journal:
    """Logs JSON : identifiants, état, motif ; jamais de texte ni de secret."""
    def __init__(self, fichier=None):
        self._f = fichier
        self._lock = threading.Lock()

    def log(self, **champs):
        champs["ts"] = horodatage()
        ligne = json.dumps(champs, ensure_ascii=False, separators=(",", ":"))
        with self._lock:
            if self._f is not None:
                self._f.write(ligne + "\n")
                self._f.flush()


class Stockage:
    """SQLite WAL synchronous=FULL : une transaction par transition, clé unique delivery."""
    def __init__(self, chemin: str):
        self.chemin = chemin
        self._lock = threading.RLock()
        self._db = sqlite3.connect(chemin, isolation_level=None, timeout=30, check_same_thread=False)
        self._db.row_factory = sqlite3.Row
        with self._lock:
            if chemin != ":memory:":
                os.chmod(chemin, 0o600)
            self._db.execute("PRAGMA journal_mode=WAL")
            self._db.execute("PRAGMA synchronous=FULL")
            self._db.execute("""CREATE TABLE IF NOT EXISTS evenements(
                delivery TEXT PRIMARY KEY, request_id TEXT NOT NULL, session_id TEXT,
                action TEXT, type_ TEXT, organisation TEXT, etat TEXT NOT NULL,
                annoncee_at REAL, recu_at REAL, ack_boite_at REAL, updated_at TEXT)""")
            self._db.execute("""CREATE TABLE IF NOT EXISTS transitions(
                request_id TEXT NOT NULL, etat TEXT NOT NULL, horodatage TEXT NOT NULL,
                PRIMARY KEY(request_id, etat))""")
            self._db.execute("""CREATE TABLE IF NOT EXISTS travaux(
                request_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, issue TEXT NOT NULL,
                demande TEXT NOT NULL, reponse TEXT, paquet_id TEXT, ack_at REAL, ack_confirme INTEGER NOT NULL DEFAULT 0)""")
            if "ack_confirme" not in {r["name"] for r in self._db.execute("PRAGMA table_info(travaux)")}:
                self._db.execute("ALTER TABLE travaux ADD COLUMN ack_confirme INTEGER NOT NULL DEFAULT 0")
            self._db.execute("""CREATE TABLE IF NOT EXISTS meta(
                cle TEXT PRIMARY KEY, valeur TEXT)""")
            self._db.execute("""CREATE TABLE IF NOT EXISTS echecs(
                request_id TEXT PRIMARY KEY, motif TEXT NOT NULL)""")
            self._db.execute("""CREATE TABLE IF NOT EXISTS tentatives_depot(
                request_id TEXT PRIMARY KEY, nombre INTEGER NOT NULL, prochain_at REAL NOT NULL)""")
            self._db.execute("INSERT OR IGNORE INTO meta(cle, valeur) VALUES('derniere_ecriture_ok','')")
        self.derniere_ecriture_ok = self._meta("derniere_ecriture_ok")

    def _meta(self, cle):
        with self._lock:
            row = self._db.execute("SELECT valeur FROM meta WHERE cle=?", (cle,)).fetchone()
            return row["valeur"] if row else ""

    def _marquer_ecriture_ok(self):
        with self._lock:
            self._db.execute("BEGIN IMMEDIATE")
            self._db.execute("UPDATE meta SET valeur=? WHERE cle='derniere_ecriture_ok'",
                             (horodatage(),))
            self._db.execute("COMMIT")
        self.derniere_ecriture_ok = horodatage()

    def delivery_connue(self, delivery: str):
        with self._lock:
            return self._db.execute("SELECT request_id, etat FROM evenements WHERE delivery=?",
                                    (delivery,)).fetchone()

    def persister_evenement(self, delivery, request_id, session_id, action, type_, organisation, travail=None):
        """Persistance avant le 200 ; une seule écriture transactionnelle."""
        with self._lock:
            self._db.execute("BEGIN IMMEDIATE")
            try:
                if self._db.execute("SELECT 1 FROM evenements WHERE session_id=? AND action=? AND organisation=?",
                                    (session_id, action, organisation)).fetchone():
                    self._db.execute("ROLLBACK")
                    raise Refus(200, "DOUBLON_IGNORE")
                self._db.execute(
                    "INSERT INTO evenements(delivery, request_id, session_id, action, type_, organisation, etat, recu_at, updated_at)"
                    " VALUES(?,?,?,?,?,?, 'enregistree', ?, ?)",
                    (delivery, request_id, session_id, action, type_, organisation,
                     maintenant(), horodatage()))
                self._db.execute(
                    "INSERT INTO transitions(request_id, etat, horodatage) VALUES(?, 'enregistree', ?)",
                    (request_id, horodatage()))
                if travail is not None:
                    self._db.execute("INSERT INTO travaux(request_id,session_id,issue,demande) VALUES(?,?,?,?)",
                                     (request_id, session_id, travail["issue"], json.dumps(travail, ensure_ascii=False)))
                self._db.execute("COMMIT")
            except sqlite3.IntegrityError:
                self._db.execute("ROLLBACK")
                raise Refus(200, "DOUBLON_IGNORE")
            self._marquer_ecriture_ok()

    def transition(self, request_id, vers, motif=None):
        with self._lock:
            self._db.execute("BEGIN IMMEDIATE")
            try:
                row = self._db.execute("SELECT etat FROM evenements WHERE request_id=?", (request_id,)).fetchone()
                if row is None:
                    raise Refus(500, "ETAT_INCONNU")
                courant = row["etat"]
                if vers not in TRANSITIONS.get(courant, ()):
                    raise Refus(409, "TRANSITION_REFUSEE")
                self._db.execute("INSERT INTO transitions(request_id, etat, horodatage) VALUES(?,?,?)",
                                 (request_id, vers, horodatage()))
                cols, params = ["etat=?", "updated_at=?"], [vers, horodatage()]
                if vers == "annoncee":
                    cols.append("annoncee_at=?")
                    params.append(maintenant())
                if vers == "reponse_recue":
                    cols.append("recu_at=?")
                    params.append(maintenant())
                self._db.execute("UPDATE evenements SET " + ",".join(cols) + " WHERE request_id=?",
                                 params + [request_id])
                if vers == "echec" and motif:
                    self._db.execute("INSERT OR REPLACE INTO echecs VALUES(?,?)", (request_id, motif))
                self._db.execute("COMMIT")
            except Exception:
                self._db.execute("ROLLBACK")
                raise
        self._marquer_ecriture_ok()

    def travail(self, ident):
        with self._lock:
            row = self._db.execute("SELECT * FROM travaux WHERE request_id=?", (ident,)).fetchone()
            return dict(row) if row else None

    def actifs(self):
        with self._lock:
            return [r["request_id"] for r in self._db.execute(
                "SELECT request_id FROM evenements WHERE etat NOT IN ('close','echec')")]

    def memoriser_reponse(self, ident, paquet_id, rep, date):
        with self._lock:
            self._db.execute("BEGIN IMMEDIATE")
            try:
                row = self._db.execute("SELECT reponse FROM travaux WHERE request_id=?", (ident,)).fetchone()
                if row is None:
                    raise Refus(404, "DEMANDE_INCONNUE")
                if row["reponse"] and row["reponse"] != json.dumps(rep, sort_keys=True):
                    raise Refus(409, "REPONSE_CONFLICTUELLE")
                self._db.execute("UPDATE travaux SET reponse=?,paquet_id=?,ack_at=COALESCE(ack_at,?) WHERE request_id=?",
                                 (json.dumps(rep, sort_keys=True), paquet_id, date, ident))
                self._db.execute("COMMIT")
            except Exception:
                self._db.execute("ROLLBACK")
                raise

    def etat(self, request_id):
        with self._lock:
            row = self._db.execute(
                "SELECT e.*, (SELECT t.etat FROM transitions t WHERE t.request_id=e.request_id"
                " ORDER BY t.rowid DESC LIMIT 1) AS courant FROM evenements e WHERE e.request_id=?",
                (request_id,)).fetchone()
            return dict(row) if row else None

    def en_attente(self):
        with self._lock:
            return [dict(r) for r in self._db.execute(
                "SELECT e.request_id, e.annoncee_at FROM evenements e WHERE e.etat NOT IN"
                " ('repondue','close','echec') AND e.annoncee_at IS NOT NULL")]

    def fermer(self):
        with self._lock:
            self._db.close()


class ClientLinear:
    """GraphQL OAuth actor=app : 429/Retry-After, retries 1/4/16 s + gigue,
    renouvellement atomique des jetons (fsync fichier + répertoire), relecture
    du marqueur avant toute publication."""

    def __init__(self, journal: Journal, jeton_file: str, client_id: str, client_secret_file: str,
                 api_url="https://api.linear.app/graphql", horloge=maintenant, poster=None):
        self.journal = journal
        self.jeton_file = jeton_file
        self.client_id = client_id
        self._client_secret_file = client_secret_file
        self.api_url = api_url
        self.horloge = horloge
        self._poster = poster or self._poster_reel
        self._lock = threading.Lock()
        self.compteur_retries = 0

    def _poster_reel(self, url, data: bytes, headers: dict, timeout=30):
        req = urllib.request.Request(url, data=data, headers=headers, method="POST")
        try:
            with urllib.request.urlopen(req, timeout=timeout) as resp:
                return resp.status, dict(resp.headers), resp.read()
        except urllib.error.HTTPError as exc:
            return exc.code, dict(exc.headers), exc.read()

    def _lire_secret(self, path):
        with open(path, "rb") as f:
            mode = os.fstat(f.fileno()).st_mode
            if not stat.S_ISREG(mode) or mode & 0o077:
                raise ConfigInvalide("fichier secret non privé (0600 requis)")
            return f.read().decode("utf-8").strip()

    def _charger_jetons(self):
        with self._lock:
            with open(self.jeton_file, "rb") as f:
                mode = os.fstat(f.fileno()).st_mode
                if not stat.S_ISREG(mode) or mode & 0o077:
                    raise ConfigInvalide("fichier de jetons non privé (0600 requis)")
                return json.load(f)

    def _remplacer_jetons_atomique(self, donnees):
        """refresh + access remplacés ensemble, fsync fichier et répertoire."""
        with self._lock:
            tmp = self.jeton_file + ".tmp"
            fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
            with os.fdopen(fd, "w", encoding="utf-8") as f:
                json.dump(donnees, f)
                f.flush()
                os.fsync(f.fileno())
            os.replace(tmp, self.jeton_file)
            dirfd = os.open(os.path.dirname(os.path.abspath(self.jeton_file)) or ".", os.O_RDONLY)
            try:
                os.fsync(dirfd)
            finally:
                os.close(dirfd)

    def _renouveler(self):
        secret = self._lire_secret(self._client_secret_file)
        corps = json.dumps({"grant_type": "refresh_token",
                            "client_id": self.client_id, "client_secret": secret,
                            "refresh_token": self._charger_jetons()["refresh_token"]}).encode()
        statut, _, body = self._poster("https://api.linear.app/oauth/token", corps,
                                        {"Content-Type": "application/json"})
        if statut != 200:
            raise Refus(502, "RENOUVELLEMENT_REFUSE")
        obj = json.loads(body.decode("utf-8"))
        if not obj.get("access_token") or not obj.get("refresh_token"):
            raise Refus(502, "RENOUVELLEMENT_INVALIDE")
        self._remplacer_jetons_atomique({
            "access_token": obj["access_token"], "refresh_token": obj["refresh_token"],
            "expires_at": self.horloge() + int(obj.get("expires_in", 3600))})
        self.journal.log(evenement="jeton_renouvele", motif="ok")
        return obj["access_token"]

    def graphql(self, query: str, variables: dict):
        """Un seul appel ; 401 -> renouvellement puis nouvel essai ; 429/5xx -> retries."""
        for tentative in range(4):
            jetons = self._charger_jetons()
            if jetons.get("expires_at", 0) <= self.horloge():
                self._renouveler()
                jetons = self._charger_jetons()
            corps = json.dumps({"query": query, "variables": variables}).encode()
            try:
                statut, headers, body = self._poster(
                    self.api_url, corps,
                    {"Content-Type": "application/json",
                     "Authorization": "Bearer " + jetons["access_token"]})
            except (OSError, urllib.error.URLError):
                statut, headers, body = 503, {}, b""
            obj = None
            if statut == 200:
                obj = json.loads(body.decode("utf-8"))
                if any((e.get("extensions") or {}).get("code") == "RATELIMITED"
                       for e in (obj.get("errors") or []) if isinstance(e, dict)):
                    statut = 429
            if statut == 401 and tentative == 0:
                self._renouveler()
                continue
            if statut == 429 or statut >= 500:
                if tentative == 3:
                    break
                retry_after = headers.get("Retry-After")
                delai = float(retry_after) if retry_after and retry_after.isdigit() else RETRYS_S[min(tentative, 2)]
                delai += random.uniform(0, 0.5)
                self.compteur_retries += 1
                self.journal.log(evenement="retry_graphql", motif=f"http={statut}",
                                 tentative=tentative + 1, delai_s=round(delai, 3))
                time.sleep(delai)
                continue
            if statut != 200:
                raise Refus(502, "LINEAR_HTTP")
            if obj.get("errors") or obj.get("success") is False:
                raise Refus(502, "LINEAR_ERREURS")
            return obj.get("data", {})
        raise Refus(502, "LINEAR_EPUISE")

    def relire_marqueur(self, session_id: str, req: str, role: str) -> bool:
        """Relire les activités de la session ; une réponse invalide bloque l'envoi."""
        marqueur = MARQUEUR.format(req=req, role=role)
        apres, vus = None, set()
        query = """query($id: String!, $after: String) {
          agentSession(id: $id) {
            activities(after: $after, first: 50) {
              edges { node { content {
                ... on AgentActivityThoughtContent { body }
                ... on AgentActivityResponseContent { body }
                ... on AgentActivityErrorContent { body }
              } } }
              pageInfo { hasNextPage endCursor }
            }
          }
        }"""
        while True:
            data = self.graphql(query, {"id": session_id, "after": apres})
            try:
                bloc = data["agentSession"]["activities"]
                edges, info = bloc["edges"], bloc["pageInfo"]
                if not isinstance(edges, list) or type(info["hasNextPage"]) is not bool:
                    raise ValueError()
                for edge in edges:
                    body = (edge["node"].get("content") or {}).get("body", "")
                    if isinstance(body, str) and marqueur in body:
                        return True
                if not info["hasNextPage"]:
                    return False
                apres = info["endCursor"]
                if not apres or apres in vus:
                    raise ValueError()
                vus.add(apres)
            except (KeyError, TypeError, ValueError, AttributeError):
                raise Refus(502, "RELECTURE_INVALIDE")

    def publier_activite(self, session_id: str, req: str, role: str, contenu: str) -> bool:
        try:
            deja_publiee = self.relire_marqueur(session_id, req, role)
        except Exception as exc:
            raise Refus(502, "RELECTURE_ECHEC") from exc
        if deja_publiee:
            self.journal.log(evenement="marqueur_trouve", request_id=req, role=role)
            return False
        marqueur = MARQUEUR.format(req=req, role=role)
        type_ = "thought" if role.startswith("thought:") else role
        if type_ not in ("thought", "response", "error"):
            raise Refus(400, "ROLE_INVALIDE")
        texte = f"{marqueur} {contenu}"
        data = self.graphql(
            "mutation($input: AgentActivityCreateInput!){ agentActivityCreate(input: $input)"
            "{ success } }",
            {"input": {"agentSessionId": session_id, "content": {"type": type_, "body": texte}}})
        if (data.get("agentActivityCreate") or {}).get("success") is not True:
            raise Refus(502, "PUBLICATION_REFUSEE")
        self.journal.log(evenement="activite_publiee", request_id=req, role=role)
        return True


class ClientLangNet:
    """Dépôt Lang vers la mission serveur (#288) via Coord Net/TCC (modules existants)."""

    def __init__(self, journal: Journal, host: str, machine: str, jeton_file: str,
                 connecteur: str, port_decouverte=coord_net.PORT_COORDINATRICE,
                 adresse_depart="coord-linear@connecteur"):
        self.journal = journal
        self.host, self.machine, self.connecteur = host, machine, connecteur
        self.port_decouverte = port_decouverte
        self.adresse_depart = adresse_depart
        with open(jeton_file, "rb") as f:
            mode = os.fstat(f.fileno()).st_mode
            if not stat.S_ISREG(mode) or mode & 0o077:
                raise ConfigInvalide("fichier de jeton Net non privé (0600 requis)")
            jeton = bytes.fromhex(f.read().decode("ascii").strip())
        if len(jeton) != 32:
            raise ConfigInvalide("jeton machine de 32 octets requis")
        self.jeton = jeton
        self._client = None

    def _connecter(self):
        carte = coord_lang_c.decouvrir(self.host, self.machine, self.jeton, self.port_decouverte)
        cible = [c for c in carte["connecteurs"] if c["adresse"] == self.connecteur]
        if len(cible) != 1:
            raise Refus(502, "CONNECTEUR_NET_INCONNU")
        return coord_lang_c.connecter(self.host, self.machine, self.jeton, cible[0])

    def _appeler(self, operation, *args):
        if self._client is None:
            self._client = self._connecter()
        try:
            return getattr(self._client, operation)(*args)
        except (OSError, EOFError):
            # La remise peut avoir réussi côté serveur. Le prochain passage
            # reconnecte et rejoue uniquement l'opération métier idempotente.
            ancien, self._client = self._client, None
            try:
                ancien.fermer()
            except OSError:
                pass
            raise

    def deposer_demande(self, demande: dict, horodatage=None) -> str:
        """Dépôt idempotent : identifiant stable = request_id (rejeu sans doublon)."""
        paquet = coord_lang_c.creer(
            self.adresse_depart, self.connecteur, "DEMANDE",
            json.dumps(demande, ensure_ascii=False, separators=(",", ":")),
            ident=demande["identifiant"], horodatage=horodatage)
        statuts = self._appeler("deposer_lot", [paquet])
        self.journal.log(evenement="depot_lang", identifiant=demande["identifiant"],
                         statuts=statuts)
        return statuts[0]

    def livraisons(self, adresse_boite):
        return self._appeler("boite_lot", adresse_boite, 8)

    def acquitter(self, adresse_boite, ident):
        return self._appeler("ack_date", adresse_boite, ident)



class Config:
    """Configuration validée au démarrage, sans repli silencieux."""
    def __init__(self, chemin: str):
        fd = os.open(chemin, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
        with os.fdopen(fd, encoding="utf-8") as f:
            mode = os.fstat(f.fileno()).st_mode
            if not stat.S_ISREG(mode) or mode & 0o077:
                raise ConfigInvalide("configuration régulière privée requise (0600)")
            brut = json.load(f)
        if type(brut) is not dict:
            raise ConfigInvalide("objet requis")
        try:
            self.ecoute = brut["ecoute"]
            if self.ecoute["host"] not in ("127.0.0.1", "::1", "localhost"):
                raise ConfigInvalide("écoute loopback requise")
            self.port = int(self.ecoute["port"])
            if not 1 <= self.port <= 65535:
                raise ConfigInvalide("port invalide")
            self.webhook_secret_file = brut["webhook_secret_file"]
            self.db = brut["db"]
            self.organisations = list(brut["organisations"])
            if not self.organisations or not all(isinstance(o, str) and o for o in self.organisations):
                raise ConfigInvalide("organisations requises")
            lin = brut["linear"]
            self.linear_api = lin["api_url"]
            if not self.linear_api.startswith("https://"):
                raise ConfigInvalide("api_url https requis")
            self.linear_jeton_file = lin["jeton_file"]
            self.linear_client_id = lin["client_id"]
            self.linear_client_secret_file = lin["client_secret_file"]
            net = brut["net"]
            self.net_host = net["host"]
            self.net_machine = net["machine"]
            self.net_jeton_file = net["jeton_file"]
            self.net_connecteur = net["connecteur"]
            self.net_port = int(net.get("port_decouverte", 49152))
            self.mission_adresse = brut["mission_adresse"]
            self.attente_s = int(brut.get("attente_s", ATTENTE_S))
            self.erreur_s = int(brut.get("erreur_s", ERREUR_S))
            if self.attente_s <= 0 or self.erreur_s <= self.attente_s:
                raise ConfigInvalide("delais invalides")
        except KeyError as exc:
            raise ConfigInvalide(f"champ absent: {exc}")
        except (TypeError, ValueError) as exc:
            raise ConfigInvalide(f"champ invalide: {redacter(exc)}")


class Connecteur:
    """Traitement séquentiel des travaux persistés, repris à chaque démarrage."""
    def __init__(self, cfg, journal, stockage, linear, lang, horloge=maintenant):
        self.cfg, self.journal, self.stockage = cfg, journal, stockage
        self.linear, self.lang, self.horloge = linear, lang, horloge
        self._stop = threading.Event()
        self._wake = threading.Event()
        self._worker = None
        with stockage._lock:
            stockage._db.execute("""CREATE TABLE IF NOT EXISTS signaux(
                session_id TEXT PRIMARY KEY, stop INTEGER NOT NULL DEFAULT 0,
                tour INTEGER NOT NULL DEFAULT 0)""")

    def traiter_webhook(self, headers, raw):
        if len(raw) > MAX_CORPS:
            return 413, "CORPS_TROP_GRAND"
        fd = os.open(self.cfg.webhook_secret_file, os.O_RDONLY | getattr(os, "O_NOFOLLOW", 0))
        with os.fdopen(fd, "rb") as f:
            mode = os.fstat(f.fileno()).st_mode
            if not stat.S_ISREG(mode) or mode & 0o077:
                raise ConfigInvalide("secret webhook non privé")
            secret = f.read()
        sig = headers.get("linear-signature", "")
        if not HEX64.fullmatch(sig) or not hmac.compare_digest(hmac.new(secret, raw, hashlib.sha256).hexdigest(), sig):
            return 401, "SIGNATURE_INVALIDE"
        delivery = headers.get("linear-delivery", "")
        if not delivery:
            return 401, "DELIVERY_ABSENTE"
        try:
            if self.stockage.delivery_connue(delivery):
                return 200, "DOUBLON"
            if headers.get("content-type", "").split(";")[0].strip().lower() != "application/json":
                return 415, "TYPE_NON_JSON"
            event = _json_strict(raw)
            if not isinstance(event, dict):
                return 400, "JSON_INVALIDE"
            ts = event.get("webhookTimestamp")
            if type(ts) is not int or abs(self.horloge()*1000-ts) > FENETRE_TAMPON_MS:
                return 401, "TIMESTAMP_HORS_FENETRE"
            org, action = event.get("organizationId"), event.get("action")
            if org not in self.cfg.organisations or event.get("type") != "AgentSessionEvent" or action not in ("created", "prompted"):
                self.journal.log(evenement="webhook", motif="ignore")
                return 200, "IGNORE"
            session = event.get("agentSession") or {}
            sid = session.get("id")
            issue = (session.get("issue") or {}).get("id")
            if not isinstance(sid, str) or not sid:
                return 400, "SESSION_INVALIDE"
            if action == "prompted":
                with self.stockage._lock:
                    row = self.stockage._db.execute(
                        "SELECT etat FROM evenements WHERE session_id=? AND organisation=? AND action='created'",
                        (sid, org)).fetchone()
                    if row and row["etat"] not in ("close", "echec", "repondue"):
                        stop = (event.get("agentActivity") or {}).get("signal") == "stop"
                        self.stockage._db.execute(
                            "INSERT INTO signaux(session_id,stop,tour) VALUES(?,?,?) ON CONFLICT(session_id)"
                            " DO UPDATE SET stop=MAX(stop,excluded.stop),tour=MAX(tour,excluded.tour)",
                            (sid, int(stop), int(not stop)))
                self._wake.set()
                return 200, "PROMPT_TRAITE"
            if not isinstance(issue, str) or not issue:
                return 400, "ISSUE_INVALIDE"
            ident = str(uuid.uuid5(uuid.NAMESPACE_URL, f"coord-linear:{org}:{sid}:created"))
            demande = {"identifiant": ident, "espace": org, "session": sid, "issue": issue,
                       "titre": str(session["issue"].get("title", "")),
                       "texte": str(event.get("promptContext") or "")}
            travail = {"issue": issue, "demande": demande}
            self.stockage.persister_evenement(delivery, ident, sid, action, "AgentSessionEvent", org, travail)
            self._wake.set()
            return 200, "PERSISTE"
        except Refus as exc:
            return exc.http, exc.code
        except (sqlite3.Error, TypeError, AttributeError, KeyError):
            return 500, "PERSISTANCE_ECHEC"

    def _stop_session(self, sid):
        with self.stockage._lock:
            row = self.stockage._db.execute("SELECT stop FROM signaux WHERE session_id=?", (sid,)).fetchone()
            return bool(row and row["stop"])

    def _echouer(self, ident, sid, motif, publier=True):
        # Une relecture incertaine interdit toute nouvelle publication.
        if publier:
            try:
                self.linear.publier_activite(sid, ident, "error", motif)
            except Exception:
                self.journal.log(request_id=ident, evenement="error_non_publiee")
                if motif == "accuse_echec":
                    motif = "error_non_publiee"
        self.stockage.transition(ident, "echec", motif)
        self.journal.log(request_id=ident, evenement="echec", motif=motif)

    def _publier(self, sid, ident, role, contenu):
        try:
            self.linear.publier_activite(sid, ident, role, contenu)
            return True
        except Refus as exc:
            if exc.code == "RELECTURE_ECHEC":
                self._echouer(ident, sid, "relecture_echec", publier=False)
            else:
                self._echouer(ident, sid, "accuse_echec" if role == "thought:accuse" else "publie_echec")
        except Exception:
            self._echouer(ident, sid, "accuse_echec" if role == "thought:accuse" else "publie_echec")
        return False

    def _deposer(self, ident, demande, stamp):
        # Une tentative par passage, avec échéance persistée après un échec.
        with self.stockage._lock:
            row = self.stockage._db.execute(
                "SELECT nombre, prochain_at FROM tentatives_depot WHERE request_id=?", (ident,)).fetchone()
        nombre = row["nombre"] if row else 0
        if row and self.horloge() < row["prochain_at"]:
            return None
        try:
            statut = self.lang.deposer_demande(demande, horodatage=stamp)
        except (OSError, TimeoutError, Refus):
            statut = "REFUS"
        if statut in ("DEPOSE", "DOUBLON"):
            return True
        if statut == "CONFLIT" or nombre >= len(RETRYS_S):
            return False
        delai = RETRYS_S[nombre]
        with self.stockage._lock:
            self.stockage._db.execute(
                "INSERT OR REPLACE INTO tentatives_depot VALUES(?,?,?)",
                (ident, nombre + 1, self.horloge() + delai))
        self.journal.log(evenement="retry_depot", request_id=ident, tentative=nombre + 1, delai_s=delai)
        return None

    def _traiter(self, ident):
        travail = self.stockage.travail(ident)
        etat = self.stockage.etat(ident)
        if not travail or not etat or etat["courant"] in ("close", "echec"):
            return
        sid = etat["session_id"]
        courant = etat["courant"]
        if self._stop_session(sid):
            self.stockage.transition(ident, "echec", "stop")
            self.journal.log(request_id=ident, motif="stop")
            return
        with self.stockage._lock:
            signal = self.stockage._db.execute("SELECT tour FROM signaux WHERE session_id=?", (sid,)).fetchone()
        if signal and signal["tour"] == 1:
            if not self._publier(sid, ident, "thought:tour", "Le lot 1 ne gère qu’un seul tour"):
                return
            with self.stockage._lock:
                self.stockage._db.execute("UPDATE signaux SET tour=2 WHERE session_id=?", (sid,))
        demande = json.loads(travail["demande"])["demande"]
        if courant == "enregistree":
            if not self._publier(sid, ident, "thought:accuse", "accusé de réception"):
                return
            self.stockage.transition(ident, "annoncee")
            courant = "annoncee"
        annoncee = self.stockage.etat(ident)["annoncee_at"]
        if courant == "annoncee":
            demande["echeance"] = datetime.fromtimestamp(annoncee + self.cfg.erreur_s, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
            stamp = datetime.fromtimestamp(annoncee, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")
            admise = self._deposer(ident, demande, stamp)
            if admise is None:
                return
            if not admise:
                self._echouer(ident, sid, "depot_refuse")
                return
            self.stockage.transition(ident, "transmise")
            courant = "transmise"
        if courant == "transmise":
            travail = self.stockage.travail(ident)
            if travail["reponse"] and travail["ack_confirme"] and travail["ack_at"] < annoncee + self.cfg.erreur_s:
                self.stockage.transition(ident, "reponse_recue")
                courant = "reponse_recue"
            elif self.horloge() >= annoncee + self.cfg.erreur_s:
                self._echouer(ident, sid, "delai_180")
                return
            elif self.horloge() >= annoncee + self.cfg.attente_s:
                try:
                    self.linear.publier_activite(sid, ident, "thought:attente", "attente réponse mission")
                except Exception:
                    self.journal.log(request_id=ident, evenement="attente_non_publiee")
        if courant == "reponse_recue":
            rep = json.loads(self.stockage.travail(ident)["reponse"])
            if rep["etat"] == "erreur":
                self._echouer(ident, sid, "reponse_erreur")
            elif self._publier(sid, ident, "response", rep["texte"]):
                self.stockage.transition(ident, "repondue")
                self.stockage.transition(ident, "close")
        elif courant == "repondue":
            self.stockage.transition(ident, "close")

    @staticmethod
    def _date_ack(date):
        # La date serveur reste la même si le premier retour ACK a été perdu.
        if not isinstance(date, str):
            raise Refus(502, "DATE_ACK_INVALIDE")
        try:
            valeur = datetime.fromisoformat(date.replace("Z", "+00:00"))
            if not date.endswith("Z") or valeur.tzinfo is None:
                raise ValueError()
            return valeur.timestamp()
        except (ValueError, OverflowError) as exc:
            raise Refus(502, "DATE_ACK_INVALIDE") from exc

    def _recevoir(self):
        # Reprendre les ACK préparés durablement avant toute nouvelle lecture.
        with self.stockage._lock:
            attente = list(self.stockage._db.execute(
                "SELECT request_id,paquet_id FROM travaux WHERE reponse IS NOT NULL AND ack_confirme=0"))
        for ligne in attente:
            date_ack = self._date_ack(self.lang.acquitter(self.lang.adresse_depart, ligne["paquet_id"]))
            with self.stockage._lock:
                self.stockage._db.execute("UPDATE travaux SET ack_confirme=1,ack_at=? WHERE request_id=?",
                                          (date_ack, ligne["request_id"]))
        for livre in self.lang.livraisons(self.lang.adresse_depart):
            paquet = livre["paquet"]
            if (paquet["intention"] != "INFO"
                    or paquet.get("depart") != self.cfg.net_connecteur
                    or paquet.get("arrivee") != self.lang.adresse_depart):
                continue
            rep = _json_strict(paquet["payload"].encode())
            if not isinstance(rep, dict) or set(rep) != {"identifiant", "etat", "texte"} or rep["etat"] not in ("ok", "erreur") or not isinstance(rep["texte"], str):
                continue
            ident = rep["identifiant"]
            etat = self.stockage.etat(ident)
            if etat is None:
                continue
            travail = self.stockage.travail(ident)
            if not travail:
                continue
            # Stockage durable avant ACK ; ne jamais acquitter une autre demande inconnue.
            date = self.horloge()
            self.stockage.memoriser_reponse(ident, paquet["id"], rep, date)
            date_ack = self._date_ack(self.lang.acquitter(self.lang.adresse_depart, paquet["id"]))
            with self.stockage._lock:
                self.stockage._db.execute("UPDATE travaux SET ack_confirme=1,ack_at=? WHERE request_id=?",
                                          (date_ack, ident))
            self.journal.log(request_id=ident, evenement="ack_metier")

    def planifier_timers(self):
        if self._worker and self._worker.is_alive():
            return
        def boucle():
            while not self._stop.is_set():
                try:
                    self._recevoir()
                except Exception:
                    self.journal.log(evenement="lecture_lang", motif="echec")
                for ident in self.stockage.actifs():
                    if self._stop.is_set():
                        break
                    try:
                        self._traiter(ident)
                    except Exception:
                        self.journal.log(request_id=ident, evenement="transition", motif="reessai")
                self._wake.wait(1)
                self._wake.clear()
        self._worker = threading.Thread(target=boucle, daemon=True)
        self._worker.start()

    def arreter(self, delai_max=10.0):
        self._stop.set()
        self._wake.set()
        if self._worker:
            self._worker.join(timeout=delai_max)


def fabriquer_serveur(cfg: Config, connecteur: Connecteur, journal: Journal):
    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"
        disable_nagle_algorithm = True

        def log_message(self, fmt, *args):
            pass

        def _repondre(self, statut, obj=None):
            data = json.dumps(obj, ensure_ascii=False, separators=(",", ":")).encode() if obj is not None else b""
            self.send_response(statut)
            if obj is not None:
                self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            if data:
                self.wfile.write(data)

        def do_GET(self):
            if urlsplit(self.path).path == "/healthz":
                ok = connecteur.stockage.derniere_ecriture_ok
                self._repondre(200 if ok else 503,
                                {"derniere_ecriture_sqlite_ok": ok, "version": VERSION})
                return
            self._repondre(404)

        def do_POST(self):
            if urlsplit(self.path).path != "/webhook":
                self._repondre(404)
                return
            try:
                n = int(self.headers.get("Content-Length", "0"))
            except ValueError:
                self._repondre(400, {"code": "FORMAT_INVALIDE"})
                return
            if n > MAX_CORPS:
                self._repondre(413, {"code": "CORPS_TROP_GRAND"})
                return
            raw = self.rfile.read(n) if n else b""
            headers = {k.lower(): v for k, v in self.headers.items()}
            try:
                statut, code = connecteur.traiter_webhook(headers, raw)
            except ConfigInvalide:
                self._repondre(500, {"code": "CONFIG_INVALIDE"})
                return
            self._repondre(statut, {"code": code})

    class Serveur(ThreadingHTTPServer):
        daemon_threads = True
        def __init__(self):
            host = cfg.ecoute["host"]
            if host == "::1":
                self.address_family = socket.AF_INET6
            super().__init__((host, cfg.port), Handler)

    return Serveur()


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--config", required=True, help="fichier JSON privé (0600)")
    args = parser.parse_args(argv)
    try:
        cfg = Config(args.config)
    except (ConfigInvalide, OSError, json.JSONDecodeError) as exc:
        print(f"config invalide: {redacter(exc)}", file=sys.stderr)
        return 2
    journal = Journal(sys.stdout)
    stockage = Stockage(cfg.db)
    linear = ClientLinear(journal, cfg.linear_jeton_file, cfg.linear_client_id,
                          cfg.linear_client_secret_file, cfg.linear_api)
    lang = ClientLangNet(journal, cfg.net_host, cfg.net_machine, cfg.net_jeton_file,
                        cfg.net_connecteur, cfg.net_port, cfg.mission_adresse)
    connecteur = Connecteur(cfg, journal, stockage, linear, lang)
    serveur = fabriquer_serveur(cfg, connecteur, journal)

    def _sigterm(signum, frame):
        connecteur.arreter(10.0)
        threading.Thread(target=serveur.shutdown, daemon=True).start()

    signal.signal(signal.SIGTERM, _sigterm)
    connecteur.planifier_timers()
    journal.log(evenement="demarrage", port=cfg.port, version=VERSION)
    try:
        serveur.serve_forever(poll_interval=0.5)
    finally:
        serveur.server_close()
        stockage.fermer()
    return 0


if __name__ == "__main__":
    sys.exit(main())

