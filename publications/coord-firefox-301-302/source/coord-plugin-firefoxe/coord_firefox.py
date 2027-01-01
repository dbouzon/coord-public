#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""coord-firefox — Python léger local du module client `coord-plugin-firefoxe` (issue #299).

Architecture à deux modules : (1) `coord-plugin-firefoxe` = module client
unique (extension Firefox + ce Python local, stdlib uniquement) ; (2)
`mission-firefox` = mission serveur Go + SQLite. Aucun module séparé
`connecteur/coord-firefox`.

Rôle : reçoit le HTTP v1/v2 de l'extension en 127.0.0.1, traduit en Coord Lang
(Net/TCC) vers le Manager, relaie demande, suivi et livraison. AUCUNE clé de
signature côté client : un composant local ne signe pas au nom du serveur ;
l'assertion est émise et signée par la passerelle seule, relayée telle quelle.
Aucune vérité métier durable côté client : perte du registre local = aucun
second lancement. Aucun Python dans l'extension elle-même, aucun MCP.

Contrat stdio : NDJSON, un objet JSON par ligne sur stdout, taille max 64 Kio ;
stderr réservé aux journaux expurgés. Commandes « open » / « state » /
« lookup » avec request_id UUID. Persistance atomique AVANT tout envoi.
L'opération métier « mission-firefox.lookup » (transportée par
coord.lang.call.v1) est distincte de la consultation d'état
coord.lang.call.state.v1 : recherche par (owner_id, clé métier), lecture
seule, aucun lancement, aucun appel LLM.
"""
from __future__ import annotations

import base64
import hashlib
import json
import os
import re
import signal
import sqlite3
import sys
import time
import uuid

_REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), ".."))
sys.path.insert(0, os.path.join(_REPO, "protocols", "coord-lang", "python", "coord-lang-c"))
import coord_lang_c  # noqa: E402
import coord_net  # noqa: E402

VERSION = "0.1.0"
LANG_VERSION = "0.6"  # enveloppe 0.6 (comme coord-vscode) ; 0.8 admis seulement sur configuration explicite
MAX_LIGNE = 64 * 1024
TAILLE_JETON = 32
DELAI_APPEL_S = 30
MAX_TENTATIVES = 3

UUID_RE = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\Z")
B64_JETON = re.compile(r"[A-Za-z0-9+/]{43}=\Z")
MASQUE = re.compile(r"[A-Za-z0-9+/]{20,}={0,2}|[0-9a-f]{32,}")

ADRESSE_DEPART = "coord-firefox@firefox"
DESTINATION = "coordinatrice@systeme"
OP_OPEN = "mission-firefox.open"
OP_LOOKUP = "mission-firefox.lookup"


class ErreurProtocole(Exception):
    """Ligne illisible ou contrat stdio violé."""


class Refus(Exception):
    """Refus explicite et journalisable (code + message sans secret)."""

    def __init__(self, code: str, message: str):
        self.code, self.message = code, message
        super().__init__(code)


def expurger(texte: str) -> str:
    """Masque les valeurs ressemblant à des secrets dans un journal."""
    return MASQUE.sub("***", texte)


def empreinte_operation(operation: str, params: dict) -> str:
    """Empreinte JCS de [operation, params] (contrat serveur, appel.go)."""
    canon = json.dumps([operation, params], ensure_ascii=False,
                       separators=(",", ":"), sort_keys=True, allow_nan=False)
    return "sha256-jcs:" + hashlib.sha256(canon.encode("utf-8")).hexdigest()


def ecrire_ligne(flux, obj: dict) -> None:
    ligne = json.dumps(obj, ensure_ascii=False, separators=(",", ":"))
    if len(ligne.encode("utf-8")) > MAX_LIGNE:
        raise ErreurProtocole("reponse > MAX_LIGNE")
    flux.write(ligne + "\n")
    flux.flush()


def lire_ligne(flux) -> dict:
    ligne = flux.readline()
    if ligne == "":
        raise EOFError
    if len(ligne.encode("utf-8")) > MAX_LIGNE:
        raise ErreurProtocole("ligne > MAX_LIGNE")
    try:
        obj = json.loads(ligne)
    except json.JSONDecodeError:
        raise ErreurProtocole("ligne non JSON")
    if not isinstance(obj, dict):
        raise ErreurProtocole("objet attendu")
    return obj


def valider_request_id(valeur) -> str:
    if not isinstance(valeur, str) or not UUID_RE.match(valeur):
        raise Refus("REQUEST_ID_INVALIDE", "request_id : UUID v4 exigé")
    try:
        if uuid.UUID(valeur).version != 4:
            raise ValueError
    except ValueError:
        raise Refus("REQUEST_ID_INVALIDE", "request_id : UUID v4 exigé")
    return valeur


def jeton_depuis_b64(secret: str) -> bytes:
    if not isinstance(secret, str) or not B64_JETON.match(secret):
        raise Refus("JETON_INVALIDE", "jeton machine : 32 octets base64 exigés")
    jeton = base64.b64decode(secret, validate=True)
    if len(jeton) != TAILLE_JETON:
        raise Refus("JETON_INVALIDE", "jeton machine : 32 octets exigés")
    return jeton


def ouvrir_registre(repertoire: str):
    os.makedirs(repertoire, mode=0o700, exist_ok=True)
    chemin = os.path.join(repertoire, "registre.sqlite3")
    db = sqlite3.connect(chemin, timeout=5)
    os.chmod(chemin, 0o600)
    for _ in range(20):
        try:
            mode = db.execute("PRAGMA journal_mode").fetchone()[0]
            if mode.lower() != "wal":
                db.execute("PRAGMA journal_mode=WAL")
            db.execute("PRAGMA synchronous=FULL")
            db.execute("CREATE TABLE IF NOT EXISTS demandes (id TEXT PRIMARY KEY, contenu TEXT NOT NULL)")
            return db, chemin
        except sqlite3.OperationalError:
            time.sleep(0.05)
    db.close()
    raise Refus("REGISTRE_INDISPONIBLE", "registre verrouillé après retries")


def enregistrer_avant_envoi(repertoire: str, entree: dict) -> None:
    ident = valider_request_id(entree.get("request_id"))
    db, _ = ouvrir_registre(repertoire)
    try:
        with db:
            db.execute("BEGIN IMMEDIATE")
            ligne = db.execute("SELECT contenu FROM demandes WHERE id=?", (ident,)).fetchone()
            if ligne:
                ancien = json.loads(ligne[0])
                for cle in ("empreinte", "operation", "serveur"):
                    if ancien.get(cle) != entree.get(cle):
                        raise Refus("REQUEST_CONFLICT", "identifiant associé à un autre contenu ou serveur")
                raise Refus("DEMANDE_EXISTANTE", "consulter l'état de la demande existante")
            db.execute("INSERT INTO demandes VALUES (?, ?)", (ident, json.dumps(entree)))
    finally:
        db.close()


def lire_registre(repertoire: str, ident: str) -> dict:
    valider_request_id(ident)
    db, _ = ouvrir_registre(repertoire)
    try:
        ligne = db.execute("SELECT contenu FROM demandes WHERE id=?", (ident,)).fetchone()
        return json.loads(ligne[0]) if ligne else {}
    finally:
        db.close()


def marquer_incertain(repertoire: str, ident: str) -> None:
    db, _ = ouvrir_registre(repertoire)
    try:
        with db:
            db.execute("BEGIN IMMEDIATE")
            ligne = db.execute("SELECT contenu FROM demandes WHERE id=?", (ident,)).fetchone()
            if ligne:
                entree = json.loads(ligne[0])
                entree["statut"] = "incertain"
                db.execute("UPDATE demandes SET contenu=? WHERE id=?", (json.dumps(entree), ident))
    finally:
        db.close()


def traiter_hello(msg: dict) -> dict:
    if msg.get("op") != "hello":
        raise Refus("OP_INCONNUE", "op hello exigé en première ligne")
    if msg.get("lang_version") not in (LANG_VERSION, "0.8"):
        raise Refus("VERSION_LANG_INCONNUE", f"lang_version {LANG_VERSION} (ou 0.8 configuré) exigé")
    jeton = jeton_depuis_b64(msg.get("token_b64"))
    host = msg.get("host")
    port = msg.get("port")
    machine = msg.get("machine")
    import ipaddress
    if not isinstance(host, str) or not host:
        raise Refus("CONFIG_INVALIDE", "host requis")
    try:
        boucle_locale = ipaddress.ip_address(host).is_loopback
    except ValueError:
        boucle_locale = False
    if not boucle_locale:
        raise Refus("TLS_REQUIS", "transport distant non qualifié : adresse loopback numérique requise")
    if type(port) is not int or not (1 <= port <= 65535):
        raise Refus("CONFIG_INVALIDE", "port requis")
    if not isinstance(machine, str) or not machine:
        raise Refus("CONFIG_INVALIDE", "machine requise")
    stockage = msg.get("stockage")
    if not isinstance(stockage, str) or not os.path.isabs(stockage):
        raise Refus("CONFIG_INVALIDE", "stockage : chemin absolu requis")
    cible = msg.get("cible", DESTINATION)
    if cible != DESTINATION:
        raise Refus("CONFIG_INVALIDE", f"cible attendue : {DESTINATION}")
    return {"jeton": jeton, "host": host, "port": port, "machine": machine,
            "stockage": stockage, "cible": cible}


class ClientManager:
    """Client du contrat d'appel Go sur CNET/TCC. Relais d'assertion sans clé
    de signature : l'assertion signée par la passerelle est transmise telle
    quelle dans les params."""

    def __init__(self, config: dict):
        self.host = config["host"]
        self.port = config["port"]
        self.machine = config["machine"]
        self.jeton = config["jeton"]
        self._client = None

    def _connecter(self):
        carte = coord_lang_c.decouvrir(self.host, self.machine, self.jeton, self.port)
        connecteurs = carte.get("connecteurs", [])
        cible = next((c for c in connecteurs if c.get("type") == "coordinatrice"), None)
        if cible is None:
            raise Refus("COORDINATRICE_INCONNUE", "coordinatrice absente de la carte")
        return coord_net.connecter(self.host, self.machine, self.jeton, cible)

    def _client_ouvert(self):
        if self._client is None:
            dernier = None
            for _ in range(MAX_TENTATIVES):
                try:
                    self._client = self._connecter()
                    return self._client
                except (OSError, EOFError, ValueError) as exc:
                    dernier = exc
            raise Refus("CONNEXION_IMPOSSIBLE", expurger(str(dernier)))
        return self._client

    def _paquet(self, intention, charge):
        p = coord_lang_c.creer(ADRESSE_DEPART, DESTINATION, intention,
                               json.dumps(charge, ensure_ascii=False, separators=(",", ":")))
        p["lang_version"] = LANG_VERSION
        return p

    def appeler(self, operation: str, params: dict, request_id: str) -> dict:
        from datetime import datetime, timedelta, timezone
        charge = {"type": "coord.lang.call.v1", "request_id": request_id,
                  "operation": operation, "params": params,
                  "deadline_at": (datetime.now(timezone.utc) + timedelta(seconds=DELAI_APPEL_S)
                                  ).isoformat(timespec="milliseconds").replace("+00:00", "Z")}
        paquet = self._paquet("DEMANDE", charge)
        client = self._client_ouvert()
        try:
            brut = client.echanger(json.dumps(paquet, ensure_ascii=False).encode("utf-8"))
            recu = json.loads(brut)
            if (not isinstance(recu, dict) or recu.get("type") != "coord.lang.admission.v1"
                    or recu.get("packet_id") != paquet["id"] or recu.get("status") not in ("ACCEPTED", "REJECTED")):
                raise ValueError("reçu d'admission non corrélé")
            if recu["status"] == "REJECTED":
                raise Refus(recu.get("code") or "APPEL_REJETE", "admission refusée par le Manager")
            return {"request_id": request_id, "statut": "envoye", "empreinte": paquet["empreinte"]}
        except (OSError, EOFError, ValueError, KeyError, TypeError) as exc:
            self.fermer()
            raise coord_net.RemiseIncertaine("remise incertaine, aucun rejeu") from exc

    def etat_distant(self, request_id: str) -> dict:
        paquet = self._paquet("INFO", {"type": "coord.lang.call.state.v1",
                                      "request_id": request_id, "status": ""})
        client = self._client_ouvert()
        try:
            brut = client.echanger(json.dumps(paquet, ensure_ascii=False).encode("utf-8"))
            recu = json.loads(brut)
            if recu.get("status") == "REJECTED":
                raise Refus("ECHANGE_REFUSE", "consultation refusée")
            return {"request_id": request_id, "statut": "CONSULTE"}
        except (OSError, EOFError, ValueError) as exc:
            self.fermer()
            raise Refus("ECHANGE_REFUSE", "consultation distante indisponible") from exc

    def fermer(self):
        if self._client is not None:
            try:
                self._client.fermer()
            except OSError:
                pass
            self._client = None


def _persister_avant_envoi(config: dict, request_id: str, operation: str, msg: dict) -> None:
    entree = {
        "request_id": request_id,
        "empreinte": empreinte_operation(operation, msg.get("params", {})),
        "operation": operation,
        "serveur": {"host": config["host"], "port": config["port"],
                    "machine": config["machine"], "cible": config["cible"],
                    "jeton_fp": hashlib.sha256(config["jeton"]).hexdigest()},
        "statut": "envoye",
    }
    enregistrer_avant_envoi(config["stockage"], entree)


def traiter_open(msg: dict, config: dict, manager: ClientManager) -> dict:
    request_id = valider_request_id(msg.get("request_id"))
    theme = msg.get("theme")
    if not isinstance(theme, str) or not theme.strip():
        raise Refus("THEME_INVALIDE", "theme non vide requis")
    assertion = msg.get("assertion")
    if not isinstance(assertion, str) or not assertion:
        raise Refus("ASSERTION_REQUISE", "assertion signée par la passerelle requise (relayée sans clé)")
    cle = msg.get("cle_idempotence")
    if not isinstance(cle, str) or not CLE_RE.match(cle):
        raise Refus("CLE_IDEMPOTENCE_INVALIDE", "cle_idempotence requise (1-128 [A-Za-z0-9._-])")
    params = {"type": "mission-firefox", "theme": theme, "cle_idempotence": cle, "assertion": assertion}
    configuration = msg.get("configuration", {})
    if not isinstance(configuration, dict):
        raise Refus("CONFIG_INVALIDE", "configuration : objet requis")
    for champ in ("modeles", "gateway", "max_messages"):
        if champ in configuration:
            params[champ] = configuration[champ]
    _persister_avant_envoi(config, request_id, OP_OPEN, {"params": params})
    try:
        res = manager.appeler(OP_OPEN, params, request_id)
    except coord_net.RemiseIncertaine:
        marquer_incertain(config["stockage"], request_id)
        raise Refus("REMISE_INCERTAINE", "dépôt possiblement effectué : consulter state, aucun rejeu")
    return {"op": "open_recu", "request_id": request_id, **res}


def traiter_state(msg: dict, config: dict, manager: ClientManager) -> dict:
    request_id = valider_request_id(msg.get("request_id"))
    entree = lire_registre(config["stockage"], request_id)
    if entree.get("request_id") != request_id:
        return {"op": "state", "request_id": request_id, "statut": "UNKNOWN"}
    local = entree.get("statut", "UNKNOWN")
    try:
        manager.etat_distant(request_id)
    except Refus as r:
        if r.code in ("ECHANGE_REFUSE", "CONNEXION_IMPOSSIBLE"):
            return {"op": "state", "request_id": request_id, "statut": local, "distant": "INDISPONIBLE"}
        raise
    return {"op": "state", "request_id": request_id, "statut": local, "distant": "CONSULTE"}


def traiter_lookup(msg: dict, config: dict, manager: ClientManager) -> dict:
    """Recherche métier mission-firefox.lookup : lecture seule par
    (owner_id, clé métier), distincte de call.state.v1. Aucun lancement."""
    request_id = valider_request_id(msg.get("request_id"))
    owner = msg.get("owner_id")
    cle = msg.get("cle_idempotence")
    empreinte = msg.get("empreinte")
    assertion = msg.get("assertion")
    if not isinstance(owner, str) or not owner:
        raise Refus("OWNER_INVALIDE", "owner_id requis")
    if not isinstance(cle, str) or not cle:
        raise Refus("CLE_INVALIDE", "cle_idempotence requise")
    if not isinstance(empreinte, str) or not empreinte:
        raise Refus("EMPREINTE_REQUISE", "empreinte requise")
    if not isinstance(assertion, str) or not assertion:
        raise Refus("ASSERTION_REQUISE", "assertion signée par la passerelle requise (relayée sans clé)")
    params = {"owner_id": owner, "cle_idempotence": cle, "empreinte": empreinte, "assertion": assertion}
    _persister_avant_envoi(config, request_id, OP_LOOKUP, {"params": params})
    try:
        res = manager.appeler(OP_LOOKUP, params, request_id)
    except coord_net.RemiseIncertaine:
        marquer_incertain(config["stockage"], request_id)
        raise Refus("REMISE_INCERTAINE", "consultation incertaine : relire, aucun rejeu")
    return {"op": "lookup_recu", "request_id": request_id, **res}


COMMANDES = {
    "open": traiter_open,
    "state": traiter_state,
    "lookup": traiter_lookup,
}


def boucle(entree, sortie, fabrique_manager=ClientManager) -> int:
    config = None
    manager = None
    while True:
        try:
            msg = lire_ligne(entree)
        except EOFError:
            if manager is not None:
                manager.fermer()
            return 0
        except ErreurProtocole as e:
            ecrire_ligne(sortie, {"op": "error", "code": "PROTOCOLE", "message": str(e)})
            return 2
        try:
            op = msg.get("op")
            if config is None:
                if op != "hello":
                    raise Refus("HELLO_REQUIS", "hello exigé en première ligne")
                config = traiter_hello(msg)
                manager = fabrique_manager(config)
                ecrire_ligne(sortie, {"op": "hello_ok", "lang_version": LANG_VERSION, "version": VERSION})
                continue
            if op not in COMMANDES:
                raise Refus("OP_INCONNUE", f"op inconnue: {op!r}")
            ecrire_ligne(sortie, COMMANDES[op](msg, config, manager))
        except Refus as r:
            ecrire_ligne(sortie, {"op": "error", "code": r.code, "message": expurger(r.message)})


CLE_RE = re.compile(r"[A-Za-z0-9._-]{1,128}\Z")


def request_id_depuis_cle(cle: str) -> str:
    """request_id déterministe (UUID v4) dérivé de la clé d'idempotence :
    même clé -> même request_id, donc même demande jamais relancée."""
    u = uuid.uuid5(uuid.NAMESPACE_URL, "coord-firefox:" + cle)
    b = bytearray(u.bytes)
    b[6] = (b[6] & 0x0F) | 0x40  # version 4
    b[8] = (b[8] & 0x3F) | 0x80  # variante RFC 4122
    return str(uuid.UUID(bytes=bytes(b)))


def instance_id_depuis_cle(cle: str) -> str:
    """instance_id déterministe exposé à l'extension (contrat v2). Il EMBARQUE
    le request_id (préfixe « inst- ») : le suivi GET /instances/{id} retrouve
    la demande sans registre."""
    return "inst-" + request_id_depuis_cle(cle)


def request_id_depuis_instance(inst: str) -> str:
    """Inverse de instance_id_depuis_cle."""
    if inst.startswith("inst-"):
        return inst[len("inst-"):]
    return inst


def empreinte_configuration(matrice_id: str, conf: dict) -> str:
    """Empreinte JCS de la configuration COMPLÈTE, identique au calcul du
    Manager (empreinteConfig Go) : {type, theme, modeles?, gateway?,
    max_messages?} — jamais le thème seul."""
    entree = {"type": matrice_id, "theme": conf.get("theme", "")}
    if conf.get("modeles"):
        entree["modeles"] = conf["modeles"]
    if conf.get("gateway"):
        entree["gateway"] = conf["gateway"]
    if conf.get("max_messages"):
        entree["max_messages"] = conf["max_messages"]
    return empreinte_operation("mission-firefox.open", entree)


def obtenir_assertion(config: dict, owner: str, cle: str, empreinte: str, operation: str) -> str:
    """Assertion signée obtenue de la PASSERELLE signataire (seule détentrice
    de la clé privée). L'extension Firefox 0.4.2 ne fournit aucun en-tête
    d'assertion : le raccordement à la passerelle signataire est fait ici."""
    fabrique = config.get("fabrique_assertion")
    if callable(fabrique):
        return fabrique(owner, cle, empreinte, operation)
    base = config.get("passerelle", "").rstrip("/")
    if not base:
        raise Refus("PASSERELLE_SIGNATAIRE_INDISPONIBLE", "passerelle signataire non configurée")
    import urllib.request
    req = urllib.request.Request(
        base + "/internal/assertion",
        data=json.dumps({"owner_id": owner, "cle_idempotence": cle,
                         "empreinte": empreinte, "operation": operation}).encode(),
        headers={"Content-Type": "application/json"}, method="POST")
    with urllib.request.urlopen(req, timeout=DELAI_APPEL_S) as rep:
        return json.loads(rep.read().decode())["assertion"]


def boucle_http(hote: str, port: int, config: dict, fabrique_manager=ClientManager):
    """Serveur HTTP local avec livraison vérifiée et suivi durable."""
    import coord_firefox_delivery
    return coord_firefox_delivery.serveur(hote, port, config, sys.modules[__name__], fabrique_manager)


def main() -> int:
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
    if "--http" in sys.argv:
        i = sys.argv.index("--http")
        hote, port = sys.argv[i + 1].rsplit(":", 1)
        stockage = sys.argv[sys.argv.index("--stockage") + 1]
        # Aucun jeton généré au hasard : le jeton client attendu est fourni
        # par configuration (même contrat que la passerelle v2).
        jetonClient = os.environ.get("COORD_FIREFOX_PONT_TOKEN", "")
        if not jetonClient:
            print("COORD_FIREFOX_PONT_TOKEN requis (fail closed)", file=sys.stderr)
            return 2
        config = {"jeton": base64.b64encode(os.urandom(32)).decode(), "host": "127.0.0.1",
                  "port": int(os.environ.get("COORD_MANAGER_PORT", "49152")),
                  "machine": "coord-firefox", "stockage": stockage,
                  "cible": DESTINATION, "jeton_client": jetonClient,
                  "passerelle": os.environ.get("COORD_PASSERELLE_URL", ""),
                  "manager_url": os.environ.get("COORD_MANAGER_URL", ""),
                  "manager_token": os.environ.get("COORD_MANAGER_TOKEN", "")}
        serveur = boucle_http(hote, int(port), config)
        print(f"pont HTTP coord-firefox: http://{hote}:{port}/api/client/v2/", flush=True)
        serveur.serve_forever()
        return 0
    return boucle(sys.stdin, sys.stdout)


if __name__ == "__main__":
    sys.exit(main())


