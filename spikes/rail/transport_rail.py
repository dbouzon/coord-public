# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0
"""Liaison réseau native RAIL ⇄ Coord Net/TCC — M-COORD-RAIL-NET-PY-01 (#207).

Remplace l'adaptateur de harnais du spike #205 par une session Net/TCC
réelle de PROFIL_RAIL :

- charge TCC = syntaxe RAIL sérialisée brute : ``Frame.wire_text()`` en
  UTF-8 pour un tour accepté, accusé de transport ``NACK <code> : <message>``
  (une ligne + terminateur ``.``) pour un tour rejeté par le moteur RAIL ;
- format ``FORMAT_TEXTE`` (valeur 1) : extension ADDITIVE du contrat,
  réservée aux sessions RAIL — aucun module existant ne l'émet, les
  sessions LANG restent ``FORMAT_JSON`` (valeur 2) et byte-identiques ;
- plafond RAIL 5 710 octets appliqué UNIQUEMENT par le codec TCC
  (``ErreurTCC`` « charge hors limite », fail-closed, avant toute
  émission côté client et à la lecture côté serveur) : aucune garde de
  harnais. La frontière porte exactement sur la charge sérialisée RAIL ;
  charge métier < syntaxe RAIL < trame TCC (syntaxe + en-tête 40 o + CRC) ;
- demi-duplex tour par tour (modèle RAIL) : l'acteur est encodé par la
  direction de l'échange — client = pair connecté, serveur = pair
  serveur — l'identité d'acteur est validée par le moteur de session ;
- une conversation RAIL = une session TCC (une connexion) ; une session
  RAIL neuve est créée par connexion côté serveur ; toute erreur TCC
  (CRC, profil, format, charge), erreur de séquence ou EOF ferme la
  session TCC sans rejeu (fail-closed) ; la reconnexion ouvre une
  session TCC neuve.
"""
import os
import sys
import threading


import coord_net as net  # noqa: E402
from coord_tcc import PROFIL_RAIL  # noqa: E402
import coord_rail11 as rail  # noqa: E402

FORMAT_TEXTE = 1          # extension additive (sessions RAIL uniquement)
PREFIXE_NACK = "NACK "
OP_INFO = net.OP_INFO
DELAI = 30


def fabriquer_nack(report) -> bytes:
    """Accusé de transport pour un tour rejeté (distinct d'une trame RAIL)."""
    return ("%s%s : %s\n.\n" % (PREFIXE_NACK, report.code,
                               report.message)).encode("utf-8")


def est_nack(payload: bytes) -> bool:
    return payload.startswith(PREFIXE_NACK.encode("utf-8"))


def decoder_nack(payload: bytes):
    """Rend (code, message) d'un accusé NACK de transport."""
    texte = payload.decode("utf-8")
    premiere = texte.split("\n", 1)[0][len(PREFIXE_NACK):]
    code, _, message = premiere.partition(" : ")
    return code, message


class ErreurRail(ValueError):
    """Rejet du moteur RAIL remonté au client par la liaison."""


# ---------------------------------------------------------------- serveur
class ServeurRail:
    """Un serveur RAIL natif : une session RAIL neuve par connexion.

    ``repondre`` (session, trame_client) -> str fournit le tour brut du
    pair serveur pour chaque tour accepté du client ; ce tour traverse le
    moteur de session (rejets possibles). Les tours invalides du client
    reçoivent un NACK de transport sans rompre la conversation.
    """

    def __init__(self, acteur_client, acteur_serveur, repondre,
                 acteurs=("llm-1", "llm-2")):
        self.acteur_client = acteur_client
        self.acteur_serveur = acteur_serveur
        self.repondre = repondre
        self.acteurs = acteurs
        self.verrous_sessions = threading.Lock()
        # une session RAIL par fil de service (= par connexion) :
        # clé libérée à la fermeture, aucune fuite (D5)
        self.sessions = {}

    def _session(self):
        ident = threading.get_ident()
        with self.verrous_sessions:
            s = self.sessions.get(ident)
            if s is None:
                s = rail.mk_session(self.acteurs)
                self.sessions[ident] = s
            return s

    def oublier(self):
        """Libère la session RAIL de la connexion servie par ce fil."""
        with self.verrous_sessions:
            self.sessions.pop(threading.get_ident(), None)

    def traiter(self, t):
        if t.opcode != OP_INFO:
            raise net.ErreurNet("opcode refusé en session RAIL")
        tour_client = t.payload.decode("utf-8")
        session = self._session()
        evenements = session.receive_turn(self.acteur_client, tour_client)
        trames = [e["frame"] for e in evenements if e["type"] == "frame"]
        if not trames:
            report = evenements[0]["report"]
            return fabriquer_nack(report), None
        tour_serveur = self.repondre(session, trames[0])
        evenements = session.receive_turn(self.acteur_serveur, tour_serveur)
        trames = [e["frame"] for e in evenements if e["type"] == "frame"]
        if not trames:
            report = evenements[0]["report"]
            return fabriquer_nack(report), None
        return trames[0].wire_text().encode("utf-8"), None


def demarrer_serveur(hote, jeton, machine, adresse, serveur, backlog=64):
    """Écoute bornée (Ecoute existant) + sessions RAIL par connexion."""
    import socket
    ln = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    ln.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
    ln.bind((hote, 0))
    ln.listen(backlog)
    ln.settimeout(0.5)
    port = ln.getsockname()[1]
    secrets_derives = {machine: net.secret_derive(jeton, adresse)}

    def traiter_connexion(conn):
        try:
            net.servir_echange(conn, adresse, secrets_derives, serveur.traiter,
                               profil=PROFIL_RAIL, format=FORMAT_TEXTE)
        finally:
            conn.close()
            serveur.oublier()   # aucune session RAIL résiduelle

    ecoute = net.Ecoute(ln, traiter_connexion)
    threading.Thread(target=ecoute.servir, daemon=True).start()
    return ecoute, port


# ---------------------------------------------------------------- client
class ClientRail:
    """Pair connecté : tour par tour sur une session TCC profil RAIL."""

    def __init__(self, hote, jeton, machine, adresse, port):
        self.co = net.connecter(hote, machine, jeton,
                                {"adresse": adresse, "port": port},
                                profil=PROFIL_RAIL, format=FORMAT_TEXTE)

    def envoyer_tour(self, tour: str) -> str:
        """Envoyé : tour brut du pair client. Reçu : wire du tour serveur.

        Lève ErreurRail (NACK de transport) ou ErreurTCC/ErreurNet
        (fail-closed : la session TCC est alors fermée, pas de rejeu).
        """
        recu = self.co.echanger(tour.encode("utf-8"))
        if est_nack(recu):
            code, message = decoder_nack(recu)
            raise ErreurRail("%s : %s" % (code, message))
        return recu.decode("utf-8")

    def fermer(self):
        self.co.fermer()
