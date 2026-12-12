#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Registre du cycle de vie des appels — SPEC-ARCH-HUB-01 v0.6 (T0, #83).

LLMBridge devient registre persistant du cycle de vie des appels :
quotas fenêtre glissante, idempotence déterministe, autorisations de
relance, quarantaine des indéterminés, magasin de résultats chiffré.

Principes (fail closed, spec §6 et §13) :
- stdlib UNIQUEMENT (sqlite3, hashlib, hmac, threading) ;
- chaque contrôle est ATOMIQUE : une transaction SQLite par décision ;
- un quota absent, illisible ou une fenêtre illisible => refus, jamais
  « illimité » ;
- le hub ne parle pas au bus : les décisions du pilote sont lues par T2
  via /v1/appels et acquittées ;
- JAMAIS de prompt ni de réponse intégrale dans les journaux : le contenu
  vit uniquement dans le magasin chiffré (24 h), le prompt n'y vit jamais.

Chiffrement du magasin : keystream SHA-256 (compteur), clé distincte des
clés fournisseurs, chargée par variable d'environnement, jamais en dépôt.
Limitation assumée et documentée : pas d'authentifié (pas de protection
contre la réécriture), à remplacer par une bibliothèque validée si le
périmètre l'exige.
"""

import hashlib
import hmac
import json
import os
import sqlite3
import threading
import time

FENETRE_S = 24 * 3600          # fenêtre glissante (§13.1)
RETENTION_MAGASIN_S = 24 * 3600  # contenu des réponses (§6.5)
RETENTION_JOURNAUX_S = 30 * 24 * 3600  # état d'idempotence (§6.5)
VALIDITE_AUTORISATION_S = 24 * 3600   # autorisation de relance (§13.5)
PLAFOND_INDETERMINES_COUPLE = 3       # §13.5
PLAFOND_INDETERMINES_DESTINATION = 5  # §13.5

ETATS = ("recu", "reserve", "en_cours", "termine", "refuse",
         "indetermine", "resolu_consomme", "resolu_relance",
         "resolu_abandonne")


class ErreurRegistre(Exception):
    """Erreur bornée du registre (type stable, message expurgé)."""

    def __init__(self, type_err, message, statut):
        super().__init__(message)
        self.type = type_err
        self.message = message
        self.statut = statut


def corps_canonique(corps):
    """JSON canonique (RFC 8785, sous-ensemble) : clés triées, sans espace.

    Couvre les objets, listes, chaînes, booléens, None et les entiers ;
    les flottants non entiers sont refusés (jamais de devinette).
    """
    def canon(v):
        if v is None:
            return "null"
        if v is True:
            return "true"
        if v is False:
            return "false"
        if isinstance(v, int):
            return str(v)
        if isinstance(v, float):
            if v.is_integer():
                return str(int(v))
            raise ErreurRegistre("CORPS_NON_CANONIQUE",
                                 "float non entier refusé", 400)
        if isinstance(v, str):
            return json.dumps(v, ensure_ascii=False)
        if isinstance(v, list):
            return "[" + ",".join(canon(x) for x in v) + "]"
        if isinstance(v, dict):
            items = sorted(v.keys())
            return "{" + ",".join(
                json.dumps(k, ensure_ascii=False) + ":" + canon(v[k])
                for k in items) + "}"
        raise ErreurRegistre("CORPS_NON_CANONIQUE", "type non supporté", 400)
    return canon(corps).encode("utf-8")


def empreinte(donnees):
    return hashlib.sha256(donnees).hexdigest()


class _ChiffreMagasin:
    """Keystream SHA-256 (mode compteur) ; clé jamais en dépôt."""

    def __init__(self, cle):
        if not cle or len(cle) < 32:
            raise ErreurRegistre("CLE_MAGASIN_INVALIDE",
                                 "clé du magasin absente ou trop courte", 500)
        self.cle = hashlib.sha256(cle.encode("utf-8")).digest()

    def _flux(self, nonce, longueur):
        sortie = b""
        compteur = 0
        while len(sortie) < longueur:
            sortie += hashlib.sha256(
                self.cle + nonce + compteur.to_bytes(8, "big")).digest()
            compteur += 1
        return sortie[:longueur]

    def chiffrer(self, clair):
        nonce = os.urandom(16)
        chiffre = bytes(a ^ b for a, b in zip(
            clair, self._flux(nonce, len(clair))))
        return nonce, chiffre

    def dechiffrer(self, nonce, chiffre):
        clair = bytes(a ^ b for a, b in zip(
            chiffre, self._flux(nonce, len(chiffre))))
        return clair


class Registre:
    """Registre persistant : appels, quotas, relances, magasin, audit."""

    def __init__(self, chemin_db, cle_env_magasin="COORD_MAGASIN_CLE"):
        self.chemin = chemin_db
        cle = os.environ.get(cle_env_magasin, "").strip()
        if not cle:
            # fail closed : pas de magasin sans clé => refus à l'écriture
            self.chiffre = None
        else:
            self.chiffre = _ChiffreMagasin(cle)
        self._verrou = threading.Lock()
        self.conn = sqlite3.connect(chemin_db, check_same_thread=False)
        self.conn.execute("PRAGMA journal_mode=WAL")
        self.conn.execute("PRAGMA synchronous=FULL")
        self.conn.execute("PRAGMA busy_timeout=5000")
        self._creer_schema()

    def _creer_schema(self):
        with self.conn:
            self.conn.execute(
                "CREATE TABLE IF NOT EXISTS appels ("
                " id_appel TEXT PRIMARY KEY,"
                " consommateur TEXT NOT NULL, destination TEXT NOT NULL,"
                " modele TEXT NOT NULL, tentative INTEGER NOT NULL DEFAULT 1,"
                " empreinte_paquet TEXT NOT NULL, empreinte_corps TEXT NOT NULL,"
                " etat TEXT NOT NULL,"
                " horodatage_reservation REAL,"
                " res_entree INTEGER, res_sortie INTEGER,"
                " usage_entree INTEGER, usage_sortie INTEGER,"
                " modele_reel TEXT, code_erreur TEXT, expire_at REAL,"
                " notifie INTEGER NOT NULL DEFAULT 0,"
                " resolu_par TEXT, horodatage REAL NOT NULL)")
            self.conn.execute(
                "CREATE INDEX IF NOT EXISTS idx_appels_quot"
                " ON appels(consommateur, destination, horodatage_reservation)")
            self.conn.execute(
                "CREATE TABLE IF NOT EXISTS autorisations ("
                " id TEXT PRIMARY KEY, mission TEXT NOT NULL,"
                " paquet TEXT NOT NULL, empreinte TEXT NOT NULL,"
                " consommateur TEXT NOT NULL, creee REAL NOT NULL,"
                " expire REAL NOT NULL, consommee INTEGER NOT NULL DEFAULT 0)")
            self.conn.execute(
                "CREATE TABLE IF NOT EXISTS magasin ("
                " id_appel TEXT PRIMARY KEY, nonce BLOB NOT NULL,"
                " chiffre BLOB NOT NULL, cree REAL NOT NULL)")
            self.conn.execute(
                "CREATE TABLE IF NOT EXISTS audit ("
                " id INTEGER PRIMARY KEY AUTOINCREMENT,"
                " horodatage REAL NOT NULL, acteur TEXT NOT NULL,"
                " action TEXT NOT NULL, details TEXT NOT NULL)")

    # ---------- audit de gouvernance (rétention 1 an, §13.6) ----------

    def _audit(self, acteur, action, **details):
        with self.conn:
            self.conn.execute(
                "INSERT INTO audit(horodatage, acteur, action, details)"
                " VALUES (?,?,?,?)",
                (time.time(), acteur, action,
                 json.dumps(details, ensure_ascii=False)))

    def journaliser_audit(self, acteur, action, **details):
        self._audit(acteur, action, **details)

    # ---------- appels : cycle de vie ----------

    def ouvrir_appel(self, id_appel, consommateur, destination, modele,
                     tentative, empreinte_paquet, empreinte_corps,
                     quotas, agreges, entree_estimee, sortie_demandee):
        """Contrôle + réservation ATOMIQUES avant tout appel amont.

        Ordre : idempotence → tentative autorisée → suspension (indéterminés)
        → quotas (fenêtre glissante + agrégé) → concurrence → réservation.
        """
        if not isinstance(tentative, int) or tentative < 1:
            raise ErreurRegistre("REQUETE_INVALIDE", "tentative >= 1 requise",
                                 400)
        now = time.time()
        with self._verrou:
            avec = self.conn
            avec.execute("BEGIN IMMEDIATE")
            try:
                existant = avec.execute(
                    "SELECT etat, empreinte_corps FROM appels"
                    " WHERE id_appel = ?", (id_appel,)).fetchone()
                if existant:
                    etat, emp = existant
                    if emp != empreinte_corps:
                        raise ErreurRegistre(
                            "IDEMPOTENCY_CONFLICT",
                            "même clé, empreinte du corps différente", 409)
                    if etat == "termine":
                        en_magasin = avec.execute(
                            "SELECT 1 FROM magasin WHERE id_appel = ?",
                            (id_appel,)).fetchone()
                        if en_magasin:
                            raise ErreurRegistre(
                                "RESULTAT_DISPONIBLE",
                                "appel terminé : résultat conservé", 409)
                        raise ErreurRegistre(
                            "RESULTAT_PURGE",
                            "résultat purgé, aucun nouvel appel amont", 410)
                    raise ErreurRegistre(
                        "APPEL_EN_COURS",
                        "appel déjà " + etat + " : état renvoyé", 409)

                if tentative > 1:
                    # l'autorisation de relance est identifiée par
                    # empreinte_paquet (créée par autoriser_nouvel_appel)
                    ligne = avec.execute(
                        "SELECT consommee, expire, consommateur"
                        " FROM autorisations WHERE id = ?",
                        (empreinte_paquet,)).fetchone()
                    if (ligne is None or ligne[0] or ligne[1] <= now):
                        raise ErreurRegistre(
                            "TENTATIVE_NON_AUTORISEE",
                            "tentative > 1 sans autorisation de relance "
                            "valide", 409)
                    if ligne[2] != consommateur:
                        raise ErreurRegistre(
                            "TENTATIVE_NON_AUTORISEE",
                            "autorisation liée à un autre consommateur", 409)

                # suspension : indéterminés ouverts (§13.5)
                ouvert_c = avec.execute(
                    "SELECT COUNT(*) FROM appels WHERE consommateur = ?"
                    " AND destination = ? AND etat = 'indetermine'",
                    (consommateur, destination)).fetchone()[0]
                if ouvert_c >= PLAFOND_INDETERMINES_COUPLE:
                    raise ErreurRegistre(
                        "DESTINATION_SUSPENDUE",
                        "plafond d'indéterminés atteint pour ce couple", 429)
                ouvert_d = avec.execute(
                    "SELECT COUNT(*) FROM appels WHERE destination = ?"
                    " AND etat = 'indetermine'",
                    (destination,)).fetchone()[0]
                if ouvert_d >= PLAFOND_INDETERMINES_DESTINATION:
                    raise ErreurRegistre(
                        "DESTINATION_SUSPENDUE",
                        "plafond d'indéterminés atteint pour la destination",
                        429)

                # quotas : fenêtre glissante par couple + agrégé destination
                q = (quotas or {}).get(consommateur, {}).get(destination)
                if not q:
                    raise ErreurRegistre(
                        "QUOTA_ABSENT",
                        "aucun quota configuré (fail closed)", 429)
                debut_fenetre = now - FENETRE_S
                cons = avec.execute(
                    "SELECT COUNT(*), COALESCE(SUM(res_entree),0),"
                    " COALESCE(SUM(res_sortie),0) FROM appels"
                    " WHERE consommateur = ? AND destination = ?"
                    " AND horodatage_reservation > ?",
                    (consommateur, destination, debut_fenetre)).fetchone()
                if (cons[0] + 1 > q["appels"]
                        or cons[1] + entree_estimee > q["entree"]
                        or cons[2] + sortie_demandee > q["sortie"]):
                    raise ErreurRegistre(
                        "QUOTA_DEPASSE",
                        "quota fenêtre glissante 24 h atteint", 429)
                ag = (agreges or {}).get(destination)
                if ag:
                    cons_a = avec.execute(
                        "SELECT COUNT(*), COALESCE(SUM(res_entree),0),"
                        " COALESCE(SUM(res_sortie),0) FROM appels"
                        " WHERE destination = ?"
                        " AND horodatage_reservation > ?",
                        (destination, debut_fenetre)).fetchone()
                    if (cons_a[0] + 1 > ag["appels"]
                            or cons_a[1] + entree_estimee > ag["entree"]
                            or cons_a[2] + sortie_demandee > ag["sortie"]):
                        raise ErreurRegistre(
                            "QUOTA_DEPASSE",
                            "plafond agrégé de destination atteint", 429)

                # concurrence (appels en cours)
                en_cours = avec.execute(
                    "SELECT COUNT(*) FROM appels WHERE consommateur = ?"
                    " AND destination = ? AND etat = 'en_cours'",
                    (consommateur, destination)).fetchone()[0]
                if en_cours >= q.get("concurrence", 1):
                    raise ErreurRegistre(
                        "QUOTA_DEPASSE", "limite de concurrence atteinte",
                        429)

                avec.execute(
                    "INSERT INTO appels(id_appel, consommateur, destination,"
                    " modele, tentative, empreinte_paquet, empreinte_corps,"
                    " etat, horodatage_reservation, res_entree, res_sortie,"
                    " horodatage) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)",
                    (id_appel, consommateur, destination, modele, tentative,
                     empreinte_paquet, empreinte_corps, "reserve",
                     now, entree_estimee, sortie_demandee, now))
                if tentative > 1:
                    avec.execute(
                        "UPDATE autorisations SET consommee = 1"
                        " WHERE id = ?", (empreinte_paquet,))
                avec.commit()
            except Exception:
                avec.rollback()
                raise
        return True

    def marquer(self, id_appel, etat, **champs):
        if etat not in ETATS:
            raise ErreurRegistre("INTERNE", "état inconnu : " + str(etat),
                                 500)
        colonnes = ", ".join(k + " = ?" for k in champs)
        valeurs = list(champs.values()) + [etat, id_appel]
        with self.conn:
            self.conn.execute(
                "UPDATE appels SET " + (colonnes + ", " if colonnes else "")
                + "etat = ? WHERE id_appel = ?", valeurs)

    def en_cours(self, id_appel):
        self.marquer(id_appel, "en_cours")

    def terminer(self, id_appel, modele_reel, usage_entree, usage_sortie,
                reponse):
        """Termine l'appel, règle la réservation, stocke la réponse chiffrée."""
        now = time.time()
        corps = json.dumps(reponse, ensure_ascii=False).encode("utf-8")
        with self._verrou:
            if self.chiffre is None:
                raise ErreurRegistre(
                    "CLE_MAGASIN_INVALIDE",
                    "magasin indisponible (clé absente) : appel indéterminé",
                    500)
            nonce, chiffre = self.chiffre.chiffrer(corps)
            with self.conn:
                self.conn.execute(
                    "UPDATE appels SET etat = 'termine', modele_reel = ?,"
                    " usage_entree = ?, usage_sortie = ? WHERE id_appel = ?",
                    (modele_reel, usage_entree, usage_sortie, id_appel))
                self.conn.execute(
                    "INSERT OR REPLACE INTO magasin(id_appel, nonce, chiffre,"
                    " cree) VALUES (?,?,?,?)",
                    (id_appel, nonce, chiffre, now))

    def refuser(self, id_appel, code_erreur):
        # un refus N'A PAS réservé : la ligne garde horodatage_reservation NULL
        with self.conn:
            self.conn.execute(
                "UPDATE appels SET etat = 'refuse', code_erreur = ?"
                " WHERE id_appel = ?", (code_erreur, id_appel))

    def indeterminer(self, id_appel, code_erreur="LLM_TIMEOUT"):
        """Appel émis sans règlement : libère le slot, entre en quarantaine."""
        with self.conn:
            self.conn.execute(
                "UPDATE appels SET etat = 'indetermine', code_erreur = ?,"
                " notifie = 0 WHERE id_appel = ?", (code_erreur, id_appel))
        self._audit("hub", "indetermine", id_appel=id_appel)

    def resultat(self, id_appel, consommateur):
        ligne = self.conn.execute(
            "SELECT etat FROM appels WHERE id_appel = ? AND consommateur = ?",
            (id_appel, consommateur)).fetchone()
        if ligne is None:
            raise ErreurRegistre("ROUTE_INCONNUE", "appel inconnu", 404)
        if ligne[0] != "termine" and not ligne[0].startswith("resolu"):
            raise ErreurRegistre("RESULTAT_INDISPONIBLE",
                                 "appel non terminé", 409)
        mag = self.conn.execute(
            "SELECT nonce, chiffre FROM magasin WHERE id_appel = ?",
            (id_appel,)).fetchone()
        if mag is None or self.chiffre is None:
            raise ErreurRegistre("RESULTAT_PURGE",
                                 "résultat purgé", 410)
        clair = self.chiffre.dechiffrer(mag[0], mag[1])
        return json.loads(clair.decode("utf-8"))

    def etat_appel(self, id_appel, consommateur):
        ligne = self.conn.execute(
            "SELECT id_appel, etat, tentative, empreinte_paquet,"
            " empreinte_corps, destination, modele, modele_reel,"
            " res_entree, res_sortie, usage_entree, usage_sortie,"
            " code_erreur, notifie FROM appels"
            " WHERE id_appel = ? AND consommateur = ?",
            (id_appel, consommateur)).fetchone()
        if ligne is None:
            raise ErreurRegistre("ROUTE_INCONNUE", "appel inconnu", 404)
        cles = ("id_appel", "etat", "tentative", "empreinte_paquet",
                "empreinte_corps", "destination", "modele", "modele_reel",
                "res_entree", "res_sortie", "usage_entree", "usage_sortie",
                "code_erreur", "notifie")
        return dict(zip(cles, ligne))

    def lister(self, consommateur):
        """Liste bornée des appels d'un consommateur (métadonnées seules)."""
        lignes = self.conn.execute(
            "SELECT id_appel, etat, tentative, empreinte_paquet,"
            " horodatage FROM appels WHERE consommateur = ?"
            " ORDER BY horodatage DESC LIMIT 500", (consommateur,)).fetchall()
        cles = ("id_appel", "etat", "tentative", "empreinte_paquet",
                "horodatage")
        return [dict(zip(cles, l)) for l in lignes]

    def appels_a_notifier(self, consommateur, seulement_non_notifies=True):
        requete = ("SELECT id_appel, etat, empreinte_paquet FROM appels"
                   " WHERE consommateur = ?")
        parametres = [consommateur]
        if seulement_non_notifies:
            requete += " AND notifie = 0 AND etat LIKE 'resolu_%'"
        lignes = self.conn.execute(requete, parametres).fetchall()
        return [{"id_appel": l[0], "etat": l[1], "empreinte_paquet": l[2]}
                for l in lignes]

    def acquitter(self, id_appel, consommateur, resultat_acquittement):
        if resultat_acquittement not in ("deposee", "non_executee"):
            raise ErreurRegistre("REQUETE_INVALIDE",
                                 "acquittement deposee|non_executee", 400)
        cur = self.conn.execute(
            "UPDATE appels SET notifie = 1 WHERE id_appel = ?"
            " AND consommateur = ?", (id_appel, consommateur))
        if cur.rowcount == 0:
            raise ErreurRegistre("ROUTE_INCONNUE", "appel inconnu", 404)
        self.conn.commit()
        self._audit("t2", "acquittement", id_appel=id_appel,
                    resultat=resultat_acquittement)

    # ---------- quarantaine : interface pilote ----------

    def quarantaine(self):
        lignes = self.conn.execute(
            "SELECT a.id_appel, a.consommateur, a.destination, a.modele,"
            " a.tentative, a.horodatage, a.code_erreur,"
            " (m.id_appel IS NOT NULL) AS reponse_conservee, a.notifie"
            " FROM appels a LEFT JOIN magasin m ON m.id_appel = a.id_appel"
            " WHERE a.etat = 'indetermine'"
            " OR (a.etat LIKE 'resolu_%' AND a.notifie = 0)").fetchall()
        cles = ("id_appel", "consommateur", "destination", "modele",
                "tentative", "horodatage", "code_erreur",
                "reponse_conservee", "notifie")
        return [dict(zip(cles, l)) for l in lignes]

    def resoudre(self, id_appel, decision, valideur=None):
        if decision not in ("consommer_tel_quel", "autoriser_nouvel_appel",
                            "abandonner"):
            raise ErreurRegistre("REQUETE_INVALIDE",
                                 "decision inconnue", 400)
        ligne = self.conn.execute(
            "SELECT etat, consommateur, empreinte_paquet FROM appels"
            " WHERE id_appel = ?", (id_appel,)).fetchone()
        if ligne is None:
            raise ErreurRegistre("ROUTE_INCONNUE", "appel inconnu", 404)
        etat, consommateur, empreinte_paquet = ligne
        now = time.time()
        if etat != "indetermine":
            raise ErreurRegistre("ETAT_INVALIDE",
                                 "résolution réservée aux indéterminés", 409)
        if decision == "consommer_tel_quel":
            mag = self.conn.execute(
                "SELECT 1 FROM magasin WHERE id_appel = ?",
                (id_appel,)).fetchone()
            if mag is None:
                raise ErreurRegistre(
                    "DECISION_IMPOSSIBLE",
                    "aucune réponse conservée", 409)
            with self.conn:
                self.conn.execute(
                    "UPDATE appels SET etat = 'resolu_consomme', notifie = 0"
                    " WHERE id_appel = ?", (id_appel,))
        elif decision == "autoriser_nouvel_appel":
            with self.conn:
                self.conn.execute(
                    "UPDATE appels SET etat = 'resolu_relance', notifie = 0"
                    " WHERE id_appel = ?", (id_appel,))
                self.conn.execute(
                    "INSERT OR REPLACE INTO autorisations(id, mission,"
                    " paquet, empreinte, consommateur, creee, expire,"
                    " consommee) VALUES (?,?,?,?,?,?,?,0)",
                    (empreinte_paquet, "", "", empreinte_paquet,
                     consommateur, now, now + VALIDITE_AUTORISATION_S))
        else:  # abandonner
            with self.conn:
                self.conn.execute(
                    "UPDATE appels SET etat = 'resolu_abandonne',"
                    " notifie = 0 WHERE id_appel = ?", (id_appel,))
        self._audit("pilote", "resolution", id_appel=id_appel,
                    decision=decision)
        return True

    # ---------- purge (magasin 24 h ; journaux d'idempotence 30 j) ----------

    def purger(self, maintenant=None):
        """Purge du magasin (24 h) et de l'état d'idempotence (30 j).

        Retourne (magasin_purges, idempotence_purgee). Un appel encore en
        quarantaine n'est JAMAIS purgé de l'état d'idempotence.
        """
        now = maintenant or time.time()
        limite_magasin = now - RETENTION_MAGASIN_S
        limite_etat = now - RETENTION_JOURNAUX_S
        n_mag = 0
        n_etat = 0
        with self.conn:
            purges = self.conn.execute(
                "SELECT id_appel FROM magasin WHERE cree <= ?",
                (limite_magasin,)).fetchall()
            n_mag = len(purges)
            self.conn.execute(
                "DELETE FROM magasin WHERE cree <= ?", (limite_magasin,))
            # l'état d'idempotence subsiste 30 jours ; quarantaine préservée
            vieilles = self.conn.execute(
                "SELECT COUNT(*) FROM appels WHERE horodatage <= ?"
                " AND etat != 'indetermine'", (limite_etat,)).fetchone()
            n_etat = vieilles[0]
            self.conn.execute(
                "DELETE FROM appels WHERE horodatage <= ?"
                " AND etat != 'indetermine'", (limite_etat,))
        if n_mag or n_etat:
            self._audit("hub", "purge", magasin=n_mag, idempotence=n_etat)
        return n_mag, n_etat
