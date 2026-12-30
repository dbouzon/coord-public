#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""coord-vscode — connecteur Python léger pour l'extension VS Code (lot 1, issue #292).

Contrat stdio (plan corrigé v2) : NDJSON, un objet JSON par ligne sur stdout,
taille max 64 Kio ; stderr réservé aux journaux expurgés. Handshake « hello »
avec jeton machine 32 octets transmis UNIQUEMENT via stdin (jamais argv, jamais
log), négociation de lang_version, puis commandes « open » / « state » / « stop »
avec request_id UUID. Persistance atomique du registre avant tout envoi
(tmp + fsync + rename + fsync répertoire). Délais bornés (négociation 10 s,
lecture 30 s, appel 30 s), max 3 tentatives, AUCUNE relance automatique après
résultat incertain. Réutilise coord_net / coord_lang_c (Lang 0.8).

Aucun appel réseau réel sans configuration valide reçue au handshake.
"""
from __future__ import annotations

import base64
import hashlib
import json
import ipaddress
import sqlite3
import os
import re
import signal
import sys
import tempfile
import time
import uuid

_REPO = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
sys.path.insert(0, os.path.join(_REPO, "protocols", "coord-lang", "python", "coord-lang-c"))
import coord_lang_c  # noqa: E402
import coord_net  # noqa: E402

VERSION = "0.1.0"
LANG_VERSION = coord_lang_c.VERSION  # "0.8"
MAX_LIGNE = 64 * 1024  # alignement MAX_CARTE côté TS
TAILLE_JETON = 32
DELAI_NEGOCIATION_S = 10
DELAI_LECTURE_S = 30
DELAI_APPEL_S = 30
MAX_TENTATIVES = 3
ARRET_S = 5

UUID_RE = re.compile(r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\Z")
B64_JETON = re.compile(r"[A-Za-z0-9+/]{43}=\Z")
MASQUE = re.compile(r"[A-Za-z0-9+/]{20,}={0,2}|[0-9a-f]{32,}")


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
    """Empreinte JCS de [operation, params], conforme au contrat serveur
    (go/internal/coordlang/appel.go : digest opération/params)."""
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


def jeton_depuis_b64(secret: str) -> bytes:
    if not isinstance(secret, str) or not B64_JETON.match(secret):
        raise Refus("JETON_INVALIDE", "jeton machine : 32 octets base64 exigés")
    jeton = base64.b64decode(secret, validate=True)
    if len(jeton) != TAILLE_JETON:
        raise Refus("JETON_INVALIDE", "jeton machine : 32 octets exigés")
    return jeton


def valider_request_id(valeur) -> str:
    if not isinstance(valeur, str) or not UUID_RE.match(valeur):
        raise Refus("REQUEST_ID_INVALIDE", "request_id : UUID v4 exigé")
    try:
        u = uuid.UUID(valeur)
        if u.version != 4:
            raise ValueError
    except ValueError:
        raise Refus("REQUEST_ID_INVALIDE", "request_id : UUID v4 exigé")
    return valeur


def ouvrir_registre(repertoire: str):
    os.makedirs(repertoire, mode=0o700, exist_ok=True)
    chemin = os.path.join(repertoire, "registre.sqlite3")
    db = sqlite3.connect(chemin, timeout=5)
    os.chmod(chemin, 0o600)
    # Le changement de journal_mode ne passe pas par le busy-timeout : ne le
    # demander que s'il n'est pas déjà actif, avec retries bornés.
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


def enregistrer_avant_envoi(repertoire: str, entree: dict) -> str:
    ident = valider_request_id(entree.get("request_id"))
    db, chemin = ouvrir_registre(repertoire)
    try:
        with db:
            db.execute("BEGIN IMMEDIATE")
            ligne = db.execute("SELECT contenu FROM demandes WHERE id=?", (ident,)).fetchone()
            if ligne:
                ancien = json.loads(ligne[0])
                for cle in ("empreinte", "operation", "serveur"):
                    if ancien.get(cle) != entree.get(cle):
                        raise Refus("REQUEST_CONFLICT", "identifiant associé à un autre contenu ou serveur")
                # Une demande déjà inscrite ne doit jamais être envoyée une deuxième fois.
                raise Refus("DEMANDE_EXISTANTE", "consulter l'état de la demande existante")
            db.execute("INSERT INTO demandes VALUES (?, ?)", (ident, json.dumps(entree)))
    finally:
        db.close()
    return chemin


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
    """Handshake : identité machine + hôte Manager + version Lang négociée."""
    if msg.get("op") != "hello":
        raise Refus("OP_INCONNUE", "op hello exigé en première ligne")
    if msg.get("lang_version") != LANG_VERSION:
        raise Refus("VERSION_LANG_INCONNUE", f"lang_version {LANG_VERSION} exigé")
    jeton = jeton_depuis_b64(msg.get("token_b64"))
    host = msg.get("host")
    port = msg.get("port")
    machine = msg.get("machine")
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
    cible = msg.get("cible", "coordinatrice@systeme")
    if cible != "coordinatrice@systeme":
        raise Refus("CONFIG_INVALIDE", "cible attendue : coordinatrice@systeme")
    return {
        "jeton": jeton,
        "host": host,
        "port": port,
        "machine": machine,
        "stockage": stockage,
        "cible": cible,
    }


class ClientManager:
    """Client du contrat d'appel Go, sur CNET/TCC, comme le client TypeScript."""
    ADRESSE_DEPART = "coord-vscode@vscode"
    DESTINATION = "coordinatrice@systeme"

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
        # Même empreinte que buildPacket côté TS. La version est hors empreinte.
        p = coord_lang_c.creer(self.ADRESSE_DEPART, self.DESTINATION, intention,
                               json.dumps(charge, ensure_ascii=False, separators=(",", ":")))
        p["lang_version"] = "0.6"
        return p

    def _verifier_recu(self, brut, paquet):
        recu = json.loads(brut)
        if (not isinstance(recu, dict) or recu.get("type") != "coord.lang.admission.v1"
                or recu.get("packet_id") != paquet["id"]
                or recu.get("packet_fingerprint") != paquet["empreinte"]
                or recu.get("status") not in ("ACCEPTED", "REJECTED")):
            raise ValueError("reçu d'admission non corrélé")
        return recu

    def _appeler_paquet(self, client, paquet, request_id):
        # Connexion.appeler attend un request_id au premier niveau. Ici le fil
        # transporte un paquet LANG dont l'identifiant métier est dans payload.
        with client.lock:
            if client.closed:
                raise OSError("connexion fermée")
            trame = coord_net.TrameTCC(client.seq, client.message_id, client.session,
                                      1, 0, coord_net.OP_DEMANDE, coord_net.FORMAT_JSON,
                                      json.dumps(paquet, ensure_ascii=False).encode("utf-8"))
            try:
                client.conn.settimeout(coord_net.DELAI_TRAME)
                client.conn.sendall(coord_net.encoder_trame(trame))
                client.seq += 1
                client.message_id += 1

                def recevoir():
                    retour, _ = coord_net.lire_trame(client.conn)
                    coord_net.valider_enveloppe(retour, client.session, 2, 0)
                    if (retour.sequence != client.seq_recu or retour.message_id != trame.message_id
                            or retour.format != coord_net.FORMAT_JSON):
                        raise ValueError("trame non corrélée")
                    client.seq_recu += 1
                    return retour

                recu = recevoir()
                if recu.opcode != coord_net.OP_INFO:
                    raise ValueError("opcode du reçu invalide")
                admission = self._verifier_recu(recu.payload, paquet)
                if admission["status"] == "REJECTED":
                    return recu.payload, None
                retour = recevoir()
                if (retour.opcode not in (coord_net.OP_CONTRIBUTION, coord_net.OP_ECHEC)
                        or json.loads(retour.payload).get("request_id") != request_id):
                    raise ValueError("résultat non corrélé")
                return recu.payload, (retour.opcode, retour.payload)
            except (OSError, EOFError, ValueError, TypeError, AttributeError) as exc:
                client.fermer()
                raise coord_net.RemiseIncertaine("remise incertaine, aucun rejeu") from exc

    def ouvrir(self, request_id: str, tache: str) -> dict:
        from datetime import datetime, timedelta, timezone
        charge = {"type": "coord.lang.call.v1", "request_id": request_id,
                  "operation": "mission-vscode.open",
                  "params": {"type": "mission-vscode", "tache": tache},
                  "deadline_at": (datetime.now(timezone.utc) + timedelta(seconds=DELAI_APPEL_S)
                                  ).isoformat(timespec="milliseconds").replace("+00:00", "Z")}
        paquet = self._paquet("DEMANDE", charge)
        client = self._client_ouvert()
        try:
            brut, retour = self._appeler_paquet(client, paquet, request_id)
            recu = self._verifier_recu(brut, paquet)
            if recu["status"] == "REJECTED":
                raise Refus(recu.get("code") or "APPEL_REJETE", "admission refusée par le Manager")
            if retour is None:
                raise ValueError("résultat absent")
            opcode, brut_resultat = retour
            resultat = json.loads(brut_resultat)
            if not isinstance(resultat, dict) or resultat.get("request_id") != request_id:
                raise ValueError("résultat non corrélé")
            if opcode == coord_net.OP_ECHEC and resultat.get("type") == "coord.lang.call.error.v1":
                code = resultat.get("code")
                raise Refus(code if isinstance(code, str) and code else "APPEL_ECHEC",
                            "échec signalé par le Manager")
            if opcode != coord_net.OP_CONTRIBUTION or resultat.get("type") != "coord.lang.call.result.v1":
                raise ValueError("résultat de type inattendu")
            if resultat.get("status") != "SUCCEEDED":
                raise Refus("APPEL_ECHEC", "appel non abouti")
            return resultat
        except coord_net.RemiseIncertaine:
            raise
        except (ValueError, KeyError, TypeError) as exc:
            self.fermer()
            raise coord_net.RemiseIncertaine("réponse invalide après envoi, aucun rejeu") from exc

    def etat_distant(self, request_id: str) -> dict:
        paquet = self._paquet("INFO", {"type": "coord.lang.call.state.v1",
                                      "request_id": request_id, "status": ""})
        client = self._client_ouvert()
        try:
            brut = client.echanger(json.dumps(paquet, ensure_ascii=False).encode("utf-8"))
            recu = self._verifier_recu(brut, paquet)
            if recu["status"] == "REJECTED":
                if recu.get("code") == "REQUEST_CONFLICT":
                    raise Refus("REQUEST_CONFLICT", "consultation refusée")
                raise Refus("ECHANGE_REFUSE", "consultation refusée")
            # INFO produit un reçu puis une seconde trame INFO sur la même session.
            with client.lock:
                client.conn.settimeout(coord_net.DELAI_TRAME)
                trame, _ = coord_net.lire_trame(client.conn)
                coord_net.valider_enveloppe(trame, client.session, 2, 0)
                if (trame.sequence != client.seq_recu or trame.message_id != client.message_id - 1
                        or trame.opcode != coord_net.OP_INFO or trame.format != coord_net.FORMAT_JSON):
                    raise ValueError("trame d'état non corrélée")
                etat = json.loads(trame.payload)
                if (not isinstance(etat, dict) or etat.get("type") != "coord.lang.call.state.v1"
                        or etat.get("request_id") != request_id
                        or etat.get("status") not in ("ACCEPTED", "RUNNING", "SUCCEEDED",
                                                       "FAILED", "REJECTED", "UNKNOWN", "EXPIRED")):
                    raise ValueError("état métier invalide")
                client.seq_recu += 1
            return {"request_id": request_id, "statut": etat["status"],
                    **({"mission_id": etat["mission_id"]} if "mission_id" in etat else {})}
        except (OSError, EOFError, ValueError, KeyError, TypeError) as exc:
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
        "empreinte": empreinte_operation(operation, msg),
        "operation": operation,
        "serveur": {"host": config["host"], "port": config["port"],
                    "machine": config["machine"], "cible": config["cible"],
                    "jeton_fp": hashlib.sha256(config["jeton"]).hexdigest()},
        "statut": "envoye",
    }
    enregistrer_avant_envoi(config["stockage"], entree)


def _persister_incertain(config: dict, request_id: str) -> None:
    marquer_incertain(config["stockage"], request_id)


def traiter_open(msg: dict, config: dict, manager: ClientManager) -> dict:
    request_id = valider_request_id(msg.get("request_id"))
    tache = msg.get("tache")
    if not isinstance(tache, str) or not tache.strip():
        raise Refus("TACHE_INVALIDE", "tache non vide requise")
    # Persistance AVANT envoi : request_id + empreinte + identité serveur.
    _persister_avant_envoi(config, request_id, "mission-vscode.open", msg)
    try:
        resultat = manager.ouvrir(request_id, tache)
    except coord_net.RemiseIncertaine:
        _persister_incertain(config, request_id)
        raise Refus("REMISE_INCERTAINE", "dépôt possiblement effectué : consulter state, aucun rejeu")
    return {"op": "open_recu", "request_id": request_id, "statut": "envoye", "resultat": resultat}


def traiter_state(msg: dict, config: dict, manager: ClientManager) -> dict:
    request_id = valider_request_id(msg.get("request_id"))
    # Consultation d'état seule : registre local durable, AUCUNE réexécution.
    registre = lire_registre(config["stockage"], request_id)
    entree = registre if registre.get("request_id") == request_id else None
    if entree is None:
        return {"op": "state", "request_id": request_id, "statut": "UNKNOWN"}
    # Contrat d'appel Manager : consultation distante call.state.v1.
    local = entree.get("statut", "UNKNOWN")
    try:
        verdict = manager.etat_distant(request_id)
    except coord_net.RemiseIncertaine:
        _persister_incertain(config, request_id)
        raise Refus("REMISE_INCERTAINE", "consultation incertaine : relire state, aucun rejeu")
    except Refus as r:
        if r.code in ("ECHANGE_REFUSE", "CONNEXION_IMPOSSIBLE"):
            # Distant indisponible : le registre local durable fait foi.
            return {"op": "state", "request_id": request_id,
                    "statut": local, "local": local, "distant": "INDISPONIBLE"}
        raise
    if verdict.get("code") == "REQUEST_CONFLICT" or verdict.get("statut") == "REQUEST_CONFLICT":
        raise Refus("REQUEST_CONFLICT", "le serveur signale un conflit pour ce request_id")
    statut = verdict.get("statut", "UNKNOWN")
    return {"op": "state", "request_id": request_id,
            "statut": statut, "local": local, "distant": statut}


def traiter_stop(msg: dict, config: dict, manager: ClientManager) -> dict:
    request_id = valider_request_id(msg.get("request_id"))
    # Le contrat de production ne définit pas de commande mission.stop qualifiée.
    raise Refus("ARRET_NON_CONFIGURE", "arrêt métier non disponible")


COMMANDES = {
    "open": traiter_open,
    "state": traiter_state,
    "stop": traiter_stop,
}


def boucle(entree, sortie, erreur, fabrique_manager=ClientManager) -> int:
    """Boucle stdio bornée : une requête par ligne, une réponse par ligne."""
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
            reponse = COMMANDES[op](msg, config, manager)
            ecrire_ligne(sortie, reponse)
        except Refus as r:
            ecrire_ligne(sortie, {"op": "error", "code": r.code, "message": expurger(r.message)})


def main() -> int:
    signal.signal(signal.SIGTERM, lambda *_: sys.exit(0))
    return boucle(sys.stdin, sys.stdout, sys.stderr)


if __name__ == "__main__":
    sys.exit(main())



