# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0009-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Hôte de test (HARNAIS EXPLICITE) pour le contrat C de Coord Lang C.

Ce que le contrat C laisse à la charge de l'hôte, ce harnais le
fournit : identité de session, droits, files FIFO par adresse,
déduplication par identifiant de paquet. Le contrat seul ne prouve
PAS l'authenticité : une empreinte recalculée valide garantit
l'intégrité syntaxique et la cohérence de la signature, pas
l'identité de l'émetteur ; l'authenticité relève de l'hôte.

Règles de droits de ce harnais (EXPÉRIMENTALES, corrigées pour la
recette #212, verdict 7893239402) : dépôt en écriture ouverte ;
retrait et acquittement réservés aux sessions EXPLICITEMENT
autorisées par l'hôte (identité SIMULÉE, injectée par le harnais
via autoriser_lecture / deleguer_prochaine_session). Un dépôt,
même accepté, n'accorde JAMAIS le droit de lire une boîte.
Déduplication par id avec empreinte de RÉFÉRENCE conservée par
l'hôte : rejeu identique -> DOUBLON ; id réutilisé avec un contenu
différent -> CONFLIT, aucune mutation, l'original est préservé.
Tout refus d'accès lève ErreurLang, donc fermeture fail-closed de
la session par Coord Net.

Modes de trahison (vecteurs négatifs uniquement) :
- bannir_prochaine : la prochaine session reçoit REJECTED au
  transport ;
- trahison="correlation" : le request_id du retour est réécrit
  (le transport Coord Net doit le refuser avant ClientC) ;
- coupure_apres_depot : OSError après mutation du dépôt (remise
  incertaine déterministe côté client, aucun rejeu automatique).
"""
import json
import os
import threading

import coord_lang_c
import coord_net

MACHINE = "vps"
MACHINE_CLI = "cli"


class HoteLangC:
    """Files FIFO par adresse + déduplication par id + droits par session."""

    def __init__(self):
        self.lock = threading.RLock()
        self.files = {}        # adresse -> [{"id", "paquet"}]
        self.en_attente = {}   # adresse -> {id: True} livrés non acquittés
        self.dedup = {}        # id -> empreinte de référence
        self.sessions = {}     # session_id TCC -> {"fil", "lectures", "banni"}
        self.autorisations = {}  # session_id TCC -> {adresses lisibles}
        self.delegation = None  # droits préaccordés à la prochaine session
        self.refus_adresses = set()
        self.bannir_prochaine = False
        self.trahison = None
        self.coupure_apres_depot = False

    # ------------------------------------------------ état observable
    def taille_file(self, adresse):
        with self.lock:
            return len(self.files.get(adresse, []))

    def en_attente_taille(self, adresse):
        with self.lock:
            return len(self.en_attente.get(adresse, {}))

    def sessions_vivantes(self):
        with self.lock:
            return sum(1 for s in self.sessions.values()
                       if s["fil"].is_alive())

    # --------------------------------------------- adaptateur transport
    def traiter(self, trame):
        # Clé = session_id TCC de la trame (stable pour une connexion,
        # jamais réutilisée par un autre fil : pas de résurrection).
        cle = bytes(trame.session_id)
        with self.lock:
            for k in [k for k, v in self.sessions.items()
                      if not v["fil"].is_alive()]:
                del self.sessions[k]
            s = self.sessions.get(cle)
            if s is None:
                lectures = set(self.autorisations.get(cle, ()))
                if self.delegation is not None:
                    lectures.update(self.delegation)
                    self.delegation = None
                s = self.sessions[cle] = {
                    "fil": threading.current_thread(),
                    "lectures": lectures,
                    "banni": self.bannir_prochaine}
                self.bannir_prochaine = False
            if s["banni"]:
                return b'{"status":"REJECTED"}', None
        recu, retour = coord_lang_c.traiter_demande(
            trame,
            deposer_lot=lambda ps, s=s: self._deposer(s, ps),
            boite_lot=lambda a, n, s=s: self._boite(s, a, n),
            ack=lambda a, i, s=s: self._ack(s, a, i))
        with self.lock:
            if self.coupure_apres_depot:
                self.coupure_apres_depot = False
                raise OSError("coupure simulee apres mutation du depot")
            if self.trahison == "correlation":
                self.trahison = None
                op, charge = retour
                obj = json.loads(charge)
                obj["request_id"] = "00000000-0000-0000-0000-000000000000"
                retour = (op, coord_lang_c.encoder_json(obj))
        return recu, retour

    # --------------------------------------- identité simulée (harness)
    def autoriser_lecture(self, session_id, adresse):
        """Droit de lecture accordé EXPLICITEMENT par l'hôte (identité
        SIMULÉE injectée par le harnais). Un dépôt n'en accorde jamais."""
        cle = bytes(session_id)
        with self.lock:
            self.autorisations.setdefault(cle, set()).add(adresse)
            s = self.sessions.get(cle)
            if s is not None:
                s["lectures"].add(adresse)

    def deleguer_prochaine_session(self, adresses):
        """Pré-acorde des droits de lecture à la prochaine session qui
        se présente (identité SIMULÉE)."""
        with self.lock:
            self.delegation = set(adresses)

    # -------------------------------------------------- opérations hôte
    def _deposer(self, session, paquets):
        statuts = []
        with self.lock:
            for p in paquets:
                if p["arrivee"] in self.refus_adresses:
                    statuts.append("REFUS")
                    continue
                ref = self.dedup.get(p["id"])
                if ref is not None:
                    # Rejeu identique (empreinte de référence égale) :
                    # DOUBLON. Même id, contenu différent : CONFLIT,
                    # aucune mutation, l'original reste en file.
                    statuts.append("DOUBLON" if ref == p["empreinte"]
                                   else "CONFLIT")
                    continue
                self.dedup[p["id"]] = p["empreinte"]
                self.files.setdefault(p["arrivee"], []).append(
                    {"id": p["id"], "paquet": p})
                statuts.append("DEPOSE")
        return statuts

    def _boite(self, session, adresse, n):
        with self.lock:
            if adresse not in session["lectures"]:
                raise coord_lang_c.ErreurLang(
                    "REFUS_ACCES : lecture non autorisee pour " + adresse)
            f = self.files.get(adresse, [])
            pris = f[:n]
            del f[:n]
            att = self.en_attente.setdefault(adresse, {})
            for e in pris:
                att[e["id"]] = True
            return [{"id": e["id"], "paquet": e["paquet"]} for e in pris]

    def _ack(self, session, adresse, ident):
        with self.lock:
            if adresse not in session["lectures"]:
                raise coord_lang_c.ErreurLang(
                    "REFUS_ACCES : acquittement non autorise pour " + adresse)
            att = self.en_attente.get(adresse, {})
            if ident not in att:
                return "REFUSE"
            del att[ident]
            return "ACQUITTE"


# ------------------------------------------------- montage applicatif
class AppliLangC:
    """Coordinatrice + hôte C démarrés sur loopback (une seule à la fois :
    le port de découverte 49152 est fixe)."""

    def __init__(self, hote=None, host="127.0.0.1"):
        self.hote = hote or HoteLangC()
        self.jeton = os.urandom(32)
        self.co = coord_net.Coordinatrice(MACHINE, {MACHINE_CLI: self.jeton},
                                         host)
        self.host = host
        self.carte_connecteur = None

    def demarrer(self):
        self.co.demarrer()
        self.carte_connecteur = self.co.enregistrer(
            "langc", "langc@" + MACHINE, "lang-c", self.hote.traiter)
        return self.carte_connecteur

    def carte(self):
        return coord_net.demander_carte(self.host, MACHINE_CLI, self.jeton)

    def connecteur(self):
        adresse = self.carte_connecteur["adresse"]
        for c in self.carte()["connecteurs"]:
            if c["adresse"] == adresse:
                return c
        raise coord_net.ErreurNet("connecteur absent de la carte")

    def autoriser(self, client, *adresses):
        """Provisionnement EXPLICITE des droits de lecture (identité
        SIMULÉE de l'hôte). Un dépôt n'accorde jamais ce droit."""
        for a in adresses:
            self.hote.autoriser_lecture(client.connexion.session, a)

    def client(self, lectures=()):
        client = coord_lang_c.connecter(self.host, MACHINE_CLI, self.jeton,
                                        self.connecteur())
        if lectures:
            self.autoriser(client, *lectures)
        return client

    def fermer(self):
        self.co.fermer()
