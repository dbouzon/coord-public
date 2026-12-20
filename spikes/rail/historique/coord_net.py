# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-or-later
"""CNET v2 : négociation, découverte et échange TCP avec TCC v0.2 (profil LANG)."""
from __future__ import annotations

import hashlib
import hmac
import json
import secrets
import socket
import struct
import threading
import time
from dataclasses import dataclass
from typing import Callable

from coord_tcc import (TrameTCC, encoder_trame, lire_trame, lire_exactement,
                       valider_enveloppe, PROFIL_LANG, FORMAT_JSON)

VERSION = 2
PORT_COORDINATRICE = 49152
PORT_MIN, PORT_MAX = 49153, 49280
MAX_PREAMBULE, MAX_CARTE = 1024, 65536
CAP_DECOUVERTE = "coord.net.discovery.v1"
CAP_ADMISSION = "coord.lang.admission.v1"
DELAI_HELLO, DELAI_TRAME = 5, 30
OP_INFO, OP_DEMANDE = 4, 3
OP_CONTRIBUTION, OP_ECHEC = 1, 5


class ErreurNet(ValueError):
    pass


class RemiseIncertaine(OSError):
    """La trame a pu être reçue. Aucun rejeu automatique."""


def _json_strict(brut: bytes):
    """JSON strict (référence Go décoderJSONStrict) : clés dupliquées refusées."""
    def _paires(paires):
        d = {}
        for cle, valeur in paires:
            if cle in d:
                raise ValueError("clé dupliquée")
            d[cle] = valeur
        return d
    def _constante_interdite(_):
        raise ValueError("constante JSON non finie")
    try:
        return json.loads(brut, object_pairs_hook=_paires,
                          parse_constant=_constante_interdite)
    except (ValueError, UnicodeError) as exc:
        raise ErreurNet("JSON strict invalide") from exc


# Sous-ensemble CBOR nécessaire aux cartes de négociation : entiers, textes,
# octets, tableaux et maps. Les clés sont des textes, les longueurs définies.
def _tete(major: int, n: int) -> bytes:
    if n < 0:
        raise ErreurNet("longueur négative")
    if n < 24:
        return bytes([(major << 5) | n])
    for code, fmt, maximum in ((24, "!B", 255), (25, "!H", 65535),
                               (26, "!I", 2**32-1), (27, "!Q", 2**64-1)):
        if n <= maximum:
            return bytes([(major << 5) | code]) + struct.pack(fmt, n)
    raise ErreurNet("entier hors plage")


def cbor_encoder(v) -> bytes:
    """Encode le sous-ensemble CBOR admis par le décodeur de négociation."""
    sortie = bytearray()

    def ajouter(brut):
        if len(sortie) + len(brut) > MAX_PREAMBULE:
            raise ErreurNet("CBOR trop long")
        sortie.extend(brut)

    def texte(obj):
        if len(obj) > MAX_PREAMBULE:
            raise ErreurNet("CBOR trop long")
        brut = obj.encode("utf-8")
        return _tete(3, len(brut)) + brut

    def encoder(obj, profondeur):
        if profondeur > 8:
            raise ErreurNet("CBOR trop profond")
        if type(obj) is int:
            ajouter(_tete(0, obj) if obj >= 0 else _tete(1, -1-obj))
        elif type(obj) is bytes:
            if len(obj) > MAX_PREAMBULE:
                raise ErreurNet("CBOR trop long")
            ajouter(_tete(2, len(obj)))
            ajouter(obj)
        elif type(obj) is str:
            ajouter(texte(obj))
        elif type(obj) is list:
            if len(obj) > 16:
                raise ErreurNet("collection CBOR trop grande")
            ajouter(_tete(4, len(obj)))
            for x in obj:
                encoder(x, profondeur+1)
        elif type(obj) is dict:
            if len(obj) > 16:
                raise ErreurNet("collection CBOR trop grande")
            if not all(type(k) is str for k in obj):
                raise ErreurNet("clé CBOR non textuelle")
            cles = [(texte(k), k) for k in obj]
            cles.sort(key=lambda p: (len(p[0]), p[0]))
            ajouter(_tete(5, len(cles)))
            for brut, k in cles:
                if profondeur+1 > 8:
                    raise ErreurNet("CBOR trop profond")
                ajouter(brut)
                encoder(obj[k], profondeur+1)
        else:
            raise ErreurNet("type CBOR non pris en charge")

    encoder(v, 0)
    return bytes(sortie)


def cbor_decoder(data: bytes):
    if len(data) > MAX_PREAMBULE:
        raise ErreurNet("CBOR trop long")
    pos = 0

    def prendre(n):
        nonlocal pos
        if n > len(data)-pos:
            raise ErreurNet("CBOR tronqué")
        b = data[pos:pos+n]
        pos += n
        return b

    def lire(depth=0):
        if depth > 8:
            raise ErreurNet("CBOR trop profond")
        b = prendre(1)[0]
        major, info = b >> 5, b & 31
        if info < 24:
            n = info
        elif info in (24, 25, 26, 27):
            n = int.from_bytes(prendre({24: 1, 25: 2, 26: 4, 27: 8}[info]), "big")
        else:
            raise ErreurNet("longueur indéfinie ou type interdit")
        if major == 0:
            return n
        if major == 1:
            return -1-n
        if major == 2:
            return prendre(n)
        if major == 3:
            try:
                return prendre(n).decode("utf-8")
            except UnicodeError as exc:
                raise ErreurNet("UTF-8 invalide") from exc
        if major in (4, 5) and n > 16:
            raise ErreurNet("collection CBOR trop grande")
        if major == 4:
            return [lire(depth+1) for _ in range(n)]
        if major == 5:
            d = {}
            for _ in range(n):
                k = lire(depth+1)
                if type(k) is not str or k in d:
                    raise ErreurNet("clé invalide ou dupliquée")
                d[k] = lire(depth+1)
            return d
        raise ErreurNet("type CBOR interdit")

    v = lire()
    if pos != len(data):
        raise ErreurNet("octets CBOR supplémentaires")
    return v


def _caps(caps) -> bool:
    return (type(caps) is list and 1 <= len(caps) <= 8
            and all(type(c) is str and len(c.encode("utf-8")) <= 64 for c in caps)
            and len(set(caps)) == len(caps))


def _hello_valide(p) -> bool:
    return (type(p) is dict and set(p) == {"v", "machine", "jeton", "cible", "caps"}
            and type(p["v"]) is int and p["v"] == 2
            and type(p["machine"]) is str and 0 < len(p["machine"].encode()) <= 255
            and type(p["jeton"]) is bytes and len(p["jeton"]) == 32
            and type(p["cible"]) is str and bool(p["cible"]) and _caps(p["caps"]))


def encoder_preambule(machine: str, jeton: bytes, cible: str, caps: list[str]) -> bytes:
    p = dict(v=2, machine=machine, jeton=jeton, cible=cible, caps=caps)
    if not _hello_valide(p):
        raise ErreurNet("préambule invalide")
    b = cbor_encoder(p)
    if not 1 <= len(b) <= MAX_PREAMBULE:
        raise ErreurNet("préambule hors limites")
    return b"CNET" + struct.pack("!H", len(b)) + b


def lire_preambule(conn: socket.socket) -> dict:
    conn.settimeout(DELAI_HELLO)
    h = lire_exactement(conn, 6)
    n = int.from_bytes(h[4:], "big")
    if h[:4] != b"CNET" or not 1 <= n <= MAX_PREAMBULE:
        raise ErreurNet("cadrage HELLO invalide")
    p = cbor_decoder(lire_exactement(conn, n))
    if not _hello_valide(p):
        raise ErreurNet("HELLO invalide")
    return p


def secret_derive(jeton: bytes, adresse: str) -> bytes:
    if len(jeton) != 32:
        raise ErreurNet("jeton machine de 32 octets exigé")
    return hmac.digest(jeton, adresse.encode("utf-8"), "sha256")


def encoder_accord(session: bytes | None = None) -> bytes:
    if session is None:
        p = {"v": 2, "cap": CAP_DECOUVERTE}
    else:
        if len(session) != 16 or not any(session):
            raise ErreurNet("session invalide")
        p = {"v": 2, "wire": "tcc/0.2", "profile": 1,
             "cap": CAP_ADMISSION, "session_id": session}
    b = cbor_encoder(p)
    return b"\x06" + struct.pack("!H", len(b)) + b


def lire_accord(conn: socket.socket, decouverte: bool = False) -> bytes | None:
    conn.settimeout(DELAI_HELLO)
    h = lire_exactement(conn, 3)
    n = int.from_bytes(h[1:], "big")
    if h[0] != 6 or not 1 <= n <= MAX_PREAMBULE:
        raise ErreurNet("cadrage accord invalide")
    p = cbor_decoder(lire_exactement(conn, n))
    if decouverte:
        if p != {"v": 2, "cap": CAP_DECOUVERTE}:
            raise ErreurNet("accord découverte invalide")
        return None
    if (type(p) is not dict or set(p) != {"v", "wire", "profile", "cap", "session_id"}
            or p["v"] != 2 or p["wire"] != "tcc/0.2" or p["profile"] != 1
            or p["cap"] != CAP_ADMISSION or type(p["session_id"]) is not bytes
            or len(p["session_id"]) != 16 or not any(p["session_id"])):
        raise ErreurNet("accord données invalide")
    return p["session_id"]


def lire_carte(conn: socket.socket) -> dict:
    n = int.from_bytes(lire_exactement(conn, 4), "big")
    if not 1 <= n <= MAX_CARTE:
        raise ErreurNet("carte hors limites")
    try:
        carte = _json_strict(lire_exactement(conn, n))
    except (ValueError, UnicodeError) as exc:
        raise ErreurNet("carte JSON invalide") from exc
    if not isinstance(carte, dict):
        raise ErreurNet("carte invalide")
    return carte


def demander_carte(host: str, machine: str, jeton: bytes,
                   port: int = PORT_COORDINATRICE) -> dict:
    with socket.create_connection((host, port), timeout=DELAI_HELLO) as c:
        c.sendall(encoder_preambule(machine, jeton, "coordinatrice", [CAP_DECOUVERTE]))
        lire_accord(c, decouverte=True)
        return lire_carte(c)


class Connexion:
    def __init__(self, conn: socket.socket, session: bytes,
                 profil: int = PROFIL_LANG, format: int = FORMAT_JSON):
        self.conn, self.session = conn, session
        self.profil, self.format = profil, format
        self.seq, self.seq_recu, self.message_id = 1, 1, 1
        self.lock = threading.Lock()
        self.closed = False

    def echanger(self, payload: bytes, opcode: int = OP_INFO) -> bytes:
        """Échange une trame et son reçu TCC. Le reçu Lang est à valider par l'appelant."""
        with self.lock:
            if self.closed:
                raise OSError("connexion fermée")
            if opcode != OP_INFO:
                raise ErreurNet("utiliser appeler pour une demande")
            t = TrameTCC(self.seq, self.message_id, self.session, 1, 0,
                         opcode, self.format, payload)
            raw = encoder_trame(t, self.profil)
            try:
                self.conn.settimeout(DELAI_TRAME)
                self.conn.sendall(raw)
                self.seq += 1
                self.message_id += 1
                r, _ = lire_trame(self.conn, self.profil)
                valider_enveloppe(r, self.session, 2, 0)
                if (r.sequence != self.seq_recu or r.message_id != t.message_id
                        or r.opcode != OP_INFO or r.format != self.format):
                    raise ErreurNet("reçu TCC non corrélé")
                self.seq_recu += 1
                return r.payload
            except (OSError, EOFError, ValueError) as exc:
                self.fermer()
                raise RemiseIncertaine("remise incertaine, aucun rejeu automatique") from exc

    def appeler(self, payload: bytes) -> tuple[bytes, tuple[int, bytes] | None]:
        """Échange DEMANDE et ses deux réponses sous un verrou unique.

        Le reçu JSON et le résultat métier restent à valider par le connecteur.
        Un reçu REJECTED ne doit pas être suivi d'un résultat.
        """
        with self.lock:
            if self.closed:
                raise OSError("connexion fermée")
            # Référence Go Appeler : la charge porte le request_id,
            # rejetée avant toute émission si absente ou non JSON strict.
            demande = _json_strict(payload)
            if (not isinstance(demande, dict)
                    or not isinstance(demande.get("request_id"), str)
                    or not demande["request_id"]):
                raise ErreurNet("appel : request_id exigé dans la charge")
            t = TrameTCC(self.seq, self.message_id, self.session, 1, 0,
                         OP_DEMANDE, self.format, payload)
            raw = encoder_trame(t, self.profil)
            try:
                self.conn.settimeout(DELAI_TRAME)
                self.conn.sendall(raw)
                self.seq += 1
                self.message_id += 1
                r, _ = lire_trame(self.conn, self.profil)
                valider_enveloppe(r, self.session, 2, 0)
                if (r.sequence != self.seq_recu or r.message_id != t.message_id
                        or r.opcode != OP_INFO or r.format != self.format):
                    raise ErreurNet("reçu TCC non corrélé")
                self.seq_recu += 1
                recu = _json_strict(r.payload)
                if not isinstance(recu, dict) or recu.get("status") not in ("ACCEPTED", "REJECTED"):
                    raise ErreurNet("statut du reçu invalide")
                if recu["status"] == "REJECTED":
                    return r.payload, None
                retour, _ = lire_trame(self.conn, self.profil)
                valider_enveloppe(retour, self.session, 2, 0)
                if (retour.sequence != self.seq_recu or retour.message_id != t.message_id
                        or retour.format != self.format):
                    raise ErreurNet("retour TCC non corrélé")
                # Référence Go lireRetourAppelVerrouillé : opcodes
                # autorisés et corrélation request_id validés avant toute mise
                # à jour du compteur ; sur rejet la connexion ferme (fail-closed).
                if retour.opcode not in (OP_CONTRIBUTION, OP_ECHEC, OP_INFO):
                    raise ErreurNet("opcode du retour refusé")
                m = _json_strict(retour.payload)
                if (not isinstance(m, dict)
                        or m.get("request_id") != demande["request_id"]):
                    raise ErreurNet("request_id du retour non corrélé")
                self.seq_recu += 1
                return r.payload, (retour.opcode, retour.payload)
            except (OSError, EOFError, ValueError) as exc:
                self.fermer()
                raise RemiseIncertaine("remise incertaine, aucun rejeu automatique") from exc

    def fermer(self):
        self.closed = True
        self.conn.close()


def connecter(host: str, machine: str, jeton: bytes, connecteur: dict,
              profil: int = PROFIL_LANG, format: int = FORMAT_JSON) -> Connexion:
    c = socket.create_connection((host, int(connecteur["port"])), timeout=DELAI_HELLO)
    try:
        adresse = connecteur["adresse"]
        c.sendall(encoder_preambule(machine, secret_derive(jeton, adresse),
                                  adresse, [CAP_ADMISSION]))
        session = lire_accord(c)
        return Connexion(c, session, profil, format)
    except BaseException:
        c.close()
        raise


def servir_decouverte(conn: socket.socket, jetons: dict[str, bytes], carte: Callable[[], dict]):
    """Traite une connexion découverte déjà acceptée. Le propriétaire ferme le socket."""
    p = lire_preambule(conn)
    attendu = jetons.get(p["machine"])
    if (p["cible"] != "coordinatrice" or CAP_DECOUVERTE not in p["caps"]
            or attendu is None or not hmac.compare_digest(attendu, p["jeton"])):
        raise ErreurNet("découverte refusée")
    b = json.dumps(carte(), ensure_ascii=False, separators=(",", ":")).encode()
    if not 1 <= len(b) <= MAX_CARTE:
        raise ErreurNet("carte hors limites")
    conn.sendall(encoder_accord() + struct.pack("!I", len(b)) + b)


def servir_echange(conn: socket.socket, adresse: str, secrets_derived: dict[str, bytes],
                    traiter: Callable[[TrameTCC], tuple[bytes, tuple[int, bytes] | None]],
                    profil: int = PROFIL_LANG, format: int = FORMAT_JSON):
    """Session LANG. Le callback retourne reçu et éventuel résultat (opcode, charge).

    Le propriétaire ferme le socket à la sortie et gère les limites de connexions.
    """
    p = lire_preambule(conn)
    attendu = secrets_derived.get(p["machine"])
    if (p["cible"] != adresse or CAP_ADMISSION not in p["caps"] or attendu is None
            or not hmac.compare_digest(attendu, p["jeton"])):
        raise ErreurNet("admission refusée")
    # Une trame déjà disponible avant l'accord entraîne la fermeture.
    delai = conn.gettimeout()
    try:
        conn.settimeout(0.002)
        try:
            conn.recv(1, socket.MSG_PEEK)
        except socket.timeout:
            pass
        else:
            raise ErreurNet("données prématurées ou connexion fermée")
    finally:
        conn.settimeout(delai)
    session = secrets.token_bytes(16)
    while not any(session):
        session = secrets.token_bytes(16)
    conn.sendall(encoder_accord(session))
    seq, sortie = 1, 1
    derniere, reponses = None, b""
    conn.settimeout(DELAI_TRAME)
    while True:
        t, brut = lire_trame(conn, profil)
        valider_enveloppe(t, session)
        if t.format != format:
            raise ErreurNet("format refusé")
        if t.sequence != seq:
            if brut == derniere:
                conn.sendall(reponses)
                continue
            raise ErreurNet("séquence invalide")
        if t.opcode not in (OP_INFO, OP_DEMANDE):
            raise ErreurNet("opcode refusé")
        recu, retour = traiter(t)
        def fabriquer(op, charge, numero):
            return encoder_trame(TrameTCC(numero, t.message_id, session, 2, 0,
                                          op, format, charge), profil)
        reponses = fabriquer(OP_INFO, recu, sortie)
        sortie += 1
        if retour is not None:
            op, charge = retour
            reponses += fabriquer(op, charge, sortie)
            sortie += 1
        conn.sendall(reponses)
        derniere = brut
        seq += 1
        if t.opcode == OP_DEMANDE and retour is None:
            return


def _ecouter(host: str, port: int) -> socket.socket:
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        s.bind((host, port))
        s.listen(64)
        s.settimeout(0.5)
        return s
    except BaseException:
        s.close()
        raise


class Ecoute:
    """Écoute bornée : 32 négociations et 50 sessions servies par port."""
    def __init__(self, listener: socket.socket, traiter: Callable,
                 decouverte: bool = False):
        self.listener, self.traiter = listener, traiter
        self.auth = threading.BoundedSemaphore(32)
        self.sessions = threading.BoundedSemaphore(50)
        self.decouverte = decouverte
        self.stop_event = threading.Event()

    def servir(self):
        while not self.stop_event.is_set():
            try:
                c, _ = self.listener.accept()
            except socket.timeout:
                continue
            except OSError:
                break
            if not self.auth.acquire(blocking=False):
                c.close()
                continue
            threading.Thread(target=self._client, args=(c,), daemon=True).start()

    def _client(self, c):
        auth_liberee = False
        session_acquise = False
        try:
            if self.decouverte:
                self.traiter(c)
                return
            # Le premier envoi est l'accord, après validation du HELLO.
            # Réserver la session avant cet envoi, puis libérer le créneau HELLO.
            class SocketAdmission:
                def __getattr__(self, nom):
                    return getattr(c, nom)

                def sendall(inner, data):
                    nonlocal auth_liberee, session_acquise
                    if not session_acquise:
                        if not self.sessions.acquire(blocking=False):
                            raise ErreurNet("capacité de sessions atteinte")
                        session_acquise = True
                    c.sendall(data)
                    if not auth_liberee:
                        self.auth.release()
                        auth_liberee = True
            self.traiter(SocketAdmission())
        except (OSError, EOFError, ValueError):
            pass
        finally:
            c.close()
            if not auth_liberee:
                self.auth.release()
            if session_acquise:
                self.sessions.release()

    def fermer(self):
        self.stop_event.set()
        self.listener.close()


class Coordinatrice:
    """Carte locale des connecteurs et écoute de découverte.

    Les jetons sont fournis par le pilote. Aucun secret machine n'est transmis
    aux connecteurs : seuls les secrets dérivés pour leur adresse le sont.
    """
    def __init__(self, machine: str, jetons: dict[str, bytes],
                 host: str = "127.0.0.1"):
        if any(len(v) != 32 for v in jetons.values()):
            raise ErreurNet("jetons de 32 octets exigés")
        self.machine, self.jetons, self.host = machine, dict(jetons), host
        self.lock = threading.Lock()
        self.connecteurs = {}
        self.revision = 0
        self.quarantaine = {}
        self.decouverte = None

    def carte(self):
        with self.lock:
            return {"version": "0.46", "machine": self.machine,
                    "revision": self.revision,
                    "connecteurs": [dict(v[0]) for v in self.connecteurs.values()]}

    def demarrer(self):
        if self.decouverte is not None:
            raise ErreurNet("coordinatrice déjà démarrée")
        ln = _ecouter(self.host, PORT_COORDINATRICE)
        self.decouverte = Ecoute(ln, lambda c: servir_decouverte(c, self.jetons, self.carte), True)
        threading.Thread(target=self.decouverte.servir, daemon=True).start()

    def enregistrer(self, nom: str, adresse: str, typ: str,
                    traiter: Callable[[TrameTCC], tuple[bytes, tuple[int, bytes] | None]]):
        if not nom or not adresse:
            raise ErreurNet("nom et adresse requis")
        with self.lock:
            if adresse in self.connecteurs:
                raise ErreurNet("adresse déjà enregistrée")
            maintenant = time.monotonic()
            for port in range(PORT_MIN, PORT_MAX + 1):
                if self.quarantaine.get(port, 0) > maintenant:
                    continue
                try:
                    ln = _ecouter(self.host, port)
                    break
                except OSError:
                    continue
            else:
                raise ErreurNet("aucun port disponible")
            octet = next((i for i in range(64)
                          if all(v[0]["octet"] != i for v in self.connecteurs.values())), None)
            if octet is None:
                ln.close()
                raise ErreurNet("aucun octet disponible")
            carte = dict(nom=nom, adresse=adresse, type=typ, octet=octet, port=port)
            derives = {m: secret_derive(j, adresse) for m, j in self.jetons.items()}
            ecoute = Ecoute(ln, lambda c: servir_echange(c, adresse, derives, traiter))
            self.connecteurs[adresse] = (carte, ecoute)
            self.revision += 1
            threading.Thread(target=ecoute.servir, daemon=True).start()
            return dict(carte)

    def liberer(self, adresse: str):
        with self.lock:
            carte, ecoute = self.connecteurs.pop(adresse)
            ecoute.fermer()
            self.quarantaine[carte["port"]] = time.monotonic() + 86400
            self.revision += 1

    def fermer(self):
        if self.decouverte is not None:
            self.decouverte.fermer()
            self.decouverte = None
        for adresse in list(self.connecteurs):
            self.liberer(adresse)
