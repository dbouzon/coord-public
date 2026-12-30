# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Grammaire LANG et échanges C expérimentaux, sans moteur de processus.

Le stockage, les droits métier, les tours et les boîtes appartiennent à
l'application hôte. Les opérations de lot reprennent le contrat du spike.
"""
import hashlib
import hmac
import json
import re
import uuid
from datetime import datetime, timezone

import coord_net
from coord_tcc import CHARGE_MAX, ErreurTCC

VERSION = "0.8"
MAX_PAYLOAD = 1 << 20
MAX_TOUR = (1 << 53) - 1
MAX_LOT = 16
INTENTIONS = frozenset(("CONTRIBUTION", "VERDICT", "DEMANDE", "INFO",
                        "ECHEC_TECHNIQUE", "GOUVERNANCE"))
CHAMPS = frozenset(("id", "lang_version", "tour", "depart", "arrivee",
                    "intention", "horodatage", "empreinte", "payload"))
ADRESSE = re.compile(r"[a-z0-9_-]{1,64}@[a-z0-9_-]{1,64}\Z", re.ASCII)
NOM = re.compile(r"[a-z0-9_-]{1,64}\Z", re.ASCII)
UUID = re.compile(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\Z")
DATE = re.compile(r"[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(?:\.[0-9]{1,9})?Z\Z")
EXTENSION_ANNUAIRE = "coord.directory.v1"


class ErreurLang(ValueError):
    """Rejet de syntaxe ou de contrat LANG."""


def _paires(paires):
    resultat = {}
    for k, v in paires:
        if k in resultat:
            raise ErreurLang("clé JSON dupliquée")
        resultat[k] = v
    return resultat


def _constante(_):
    raise ErreurLang("constante JSON interdite")


def decoder_json(brut):
    try:
        return json.loads(brut, object_pairs_hook=_paires, parse_constant=_constante)
    except (ValueError, UnicodeError, RecursionError) as exc:
        raise ErreurLang("JSON invalide") from exc


def encoder_json(obj):
    try:
        return json.dumps(obj, ensure_ascii=False, separators=(",", ":"),
                          allow_nan=False).encode("utf-8")
    except (ValueError, TypeError, UnicodeError, RecursionError) as exc:
        raise ErreurLang("JSON invalide") from exc


def empreinte(p):
    """Sous-ensemble JCS utilisé par LANG 0.8, ordre des champs figé."""
    tour = p["tour"]
    if type(tour) is not int or not 0 <= tour <= MAX_TOUR:
        raise ErreurLang("tour hors limites")
    champs = [p["id"], tour, p["depart"], p["arrivee"], p["intention"],
              p["payload"].replace("\r\n", "\n")]
    return "sha256-jcs:" + hashlib.sha256(encoder_json(champs)).hexdigest()


def verifier(p):
    if type(p) is not dict or set(p) != CHAMPS:
        raise ErreurLang("champs invalides")
    if any(type(p[k]) is not str for k in CHAMPS - {"tour"}):
        raise ErreurLang("type de champ invalide")
    if p["lang_version"] != VERSION or not UUID.fullmatch(p["id"]):
        raise ErreurLang("version ou identifiant invalide")
    if not ADRESSE.fullmatch(p["depart"]) or not (
        ADRESSE.fullmatch(p["arrivee"]) or NOM.fullmatch(p["arrivee"])
    ):
        raise ErreurLang("adresse invalide")
    if p["intention"] not in INTENTIONS or not DATE.fullmatch(p["horodatage"]):
        raise ErreurLang("intention ou date invalide")
    try:
        datetime.fromisoformat(p["horodatage"][:-1] + "+00:00")
        if len(p["payload"].encode("utf-8")) > MAX_PAYLOAD:
            raise ErreurLang("payload trop grand")
        if not hmac.compare_digest(empreinte(p).encode(), p["empreinte"].encode()):
            raise ErreurLang("empreinte invalide")
    except (ValueError, UnicodeError) as exc:
        raise ErreurLang("paquet invalide") from exc
    return p


def creer(depart, arrivee, intention, payload, *, tour=0, ident=None, horodatage=None):
    p = dict(id=ident or str(uuid.uuid4()), lang_version=VERSION, tour=tour,
             depart=depart, arrivee=arrivee, intention=intention,
             horodatage=horodatage or datetime.now(timezone.utc).isoformat(
                 timespec="seconds").replace("+00:00", "Z"),
             payload=payload, empreinte="")
    if type(payload) is not str:
        raise ErreurLang("payload texte requis")
    p["empreinte"] = empreinte(p)
    return verifier(p)


def encoder_paquet(p):
    return encoder_json(verifier(p))


def decoder_paquet(brut):
    return verifier(decoder_json(brut))


def requete_annuaire(operation, **champs):
    """Charge JSON coord.directory.v1. Les droits restent contrôlés par l'Annuaire."""
    if operation not in {"hello", "announce", "heartbeat", "presence.response",
                         "profile.update", "withdraw", "history",
                         "connection.request", "connection.release"}:
        raise ErreurLang("opération Annuaire inconnue")
    if {"extension", "operation", "request_id"} & champs.keys():
        raise ErreurLang("champ réservé")
    return {"extension": EXTENSION_ANNUAIRE, "operation": operation,
            "request_id": str(uuid.uuid4()), **champs}


def hello_annuaire(depart, adresse_annuaire):
    return creer(depart, adresse_annuaire, "DEMANDE",
                 encoder_json(requete_annuaire("hello")).decode())


def annoncer_annuaire(depart, adresse_annuaire, participant):
    """Annonce applicative. L'inscription locale préalable reste du ressort de l'Annuaire."""
    return creer(depart, adresse_annuaire, "DEMANDE", encoder_json(
        requete_annuaire("announce", participant=participant)).decode())


def decouvrir(host, machine, jeton, port=coord_net.PORT_COORDINATRICE):
    """HELLO de découverte CNET sur le port de la coordinatrice."""
    return coord_net.demander_carte(host, machine, jeton, port)


def enregistrer_connecteur(coordinatrice, nom, adresse, type_connecteur, traiter):
    """Délègue l'enregistrement local au Coord Net existant."""
    return coordinatrice.enregistrer(nom, adresse, type_connecteur, traiter)


def connecter(host, machine, jeton, carte_connecteur):
    return ClientC(coord_net.connecter(host, machine, jeton, carte_connecteur))


def traiter_demande(trame, *, deposer_lot, boite_lot, ack):
    """Adaptateur Net vers les trois opérations fournies par l'hôte.

    L'hôte doit contrôler l'identité, les droits et la déduplication avant
    toute mutation. Ses refus sont propagés à l'adaptateur de transport.
    """
    if trame.opcode != coord_net.OP_DEMANDE:
        raise ErreurLang("opération transport invalide")
    req = decoder_json(trame.payload)
    if (type(req) is not dict or type(req.get("request_id")) is not str
            or not req["request_id"]):
        raise ErreurLang("demande non corrélée")
    action = req.get("action")
    champs = {"deposer_lot": {"paquets"}, "boite_lot": {"adresse", "n"},
              "ack": {"adresse", "ident"}}
    if type(action) is not str or action not in champs or set(req) != champs[action] | {"request_id", "action"}:
        raise ErreurLang("action ou champs invalides")
    rep = {"request_id": req["request_id"]}
    if action == "deposer_lot":
        ps = req["paquets"]
        if type(ps) is not list or not 1 <= len(ps) <= MAX_LOT:
            raise ErreurLang("taille de lot invalide")
        for p in ps:
            verifier(p)
        rep["statuts"] = deposer_lot(ps)
    else:
        adresse = req["adresse"]
        if type(adresse) is not str or not ADRESSE.fullmatch(adresse):
            raise ErreurLang("adresse invalide")
        if action == "boite_lot":
            n = req["n"]
            if type(n) is not int or not 1 <= n <= MAX_LOT:
                raise ErreurLang("taille de lot invalide")
            rep["livres"] = boite_lot(adresse, n)
        else:
            if type(req["ident"]) is not str or not UUID.fullmatch(req["ident"]):
                raise ErreurLang("identifiant invalide")
            rep["statut"] = ack(adresse, req["ident"])
    return b'{"status":"ACCEPTED"}', (coord_net.OP_INFO, encoder_json(rep))


class ClientC:
    """Client sans état métier. Aucun rejeu automatique après remise incertaine."""
    def __init__(self, connexion):
        self.connexion = connexion

    def _appel(self, action, **champs):
        ident = str(uuid.uuid4())
        corps = encoder_json({"request_id": ident, "action": action, **champs})
        if len(corps) > CHARGE_MAX:
            raise ErreurTCC("charge hors limite")
        recu, retour = self.connexion.appeler(corps)
        recu_obj = decoder_json(recu)
        if (type(recu_obj) is not dict or recu_obj.get("status") != "ACCEPTED"
                or retour is None or retour[0] != coord_net.OP_INFO):
            raise ErreurLang("demande refusée par le transport")
        resultat = decoder_json(retour[1])
        if type(resultat) is not dict or resultat.get("request_id") != ident:
            raise ErreurLang("réponse non corrélée")
        return resultat

    def deposer_lot(self, paquets):
        if not isinstance(paquets, (list, tuple)) or not 1 <= len(paquets) <= MAX_LOT:
            raise ErreurLang("taille de lot invalide")
        for p in paquets:
            verifier(p)
        statuts = self._appel("deposer_lot", paquets=list(paquets)).get("statuts")
        if type(statuts) is not list or len(statuts) != len(paquets):
            raise ErreurLang("statuts de lot invalides")
        return statuts

    def boite_lot(self, adresse, n=8, *, attendus=None):
        if type(n) is not int or not 1 <= n <= MAX_LOT:
            raise ErreurLang("taille de lot invalide")
        livres = self._appel("boite_lot", adresse=adresse, n=n).get("livres")
        if type(livres) is not list or len(livres) > n:
            raise ErreurLang("livres invalides")
        for livre in livres:
            if type(livre) is not dict or "paquet" not in livre:
                raise ErreurLang("livraison invalide")
            verifier(livre["paquet"])
        if attendus is not None and [l["paquet"] for l in livres] != list(attendus):
            raise ErreurLang("contenu ou ordre inattendu")
        return livres

    def ack(self, adresse, ident):
        resultat = self._appel("ack", adresse=adresse, ident=ident)
        if resultat.get("statut") != "ACQUITTE":
            raise ErreurLang("ACK refusé")
        return resultat["statut"]

    def ack_date(self, adresse, ident):
        """Acquitte et retourne la date durable du premier ACK du serveur."""
        resultat = self._appel("ack", adresse=adresse, ident=ident)
        date = resultat.get("ack_le")
        if (resultat.get("statut") != "ACQUITTE" or type(date) is not str
                or not DATE.fullmatch(date)):
            raise ErreurLang("date ACK absente ou invalide")
        try:
            datetime.fromisoformat(date[:-1] + "+00:00")
        except ValueError as exc:
            raise ErreurLang("date ACK invalide") from exc
        return date

    def fermer(self):
        self.connexion.fermer()
