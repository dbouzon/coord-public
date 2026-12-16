#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Pont COORD HTTP/JSON — contrat coord.llm.v1 (M-COORD-LLMBRIDGE-01, #62).

Serveur HTTP/1.1 loopback (stdlib UNIQUEMENT côté pont), JSON seul :

    GET  /ping                 -> {"statut":"ok","contrat":"coord.llm.v1",...}
    GET  /v1/models            -> destinations autorisées
    POST /v1/chat/completions  -> inférence (compatible OpenAI)

Sécurité (fail closed) :
- écoute 127.0.0.1 UNIQUEMENT ; jeton Bearer obligatoire (comparaison à temps
  constant) ; secrets par variables d'environnement, JAMAIS journalisés ;
- liste FERMÉE de destinations autorisées (préfixe de modèle -> api_base) :
  tout modèle hors liste est refusé (DESTINATION_REFUSEE), aucun routage
  arbitraire ;
- corps borné, type de contenu vérifié, délais bornés (lecture, backend) ;
- AUCUN retry, AUCUN fallback, AUCUN streaming : le pont est un transport
  SANS ÉTAT ; la voûte monétaire, l'anti-doublon, l'annulation et la reprise
  appartiennent au moteur Go.

Le pont est redémarrable sans perte : aucune donnée persistée ici.
"""

import argparse
import hmac
import json
import os
import queue
import socket
import sys
import threading
import time
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from backend import (ErreurBackend, FacticeBackend, LiteLLMBackend,  # noqa: E402
                     expurger)
from registre import (ErreurRegistre, Registre, corps_canonique,  # noqa: E402
                      empreinte)


CONTRAT = "coord.llm.v1"
CORPS_MAX_DEFAUT = 2 * 1024 * 1024   # 2 Mo
DELAI_LECTURE_S = 30
DELAI_BACKEND_DEFAUT = 60

_TYPES_ERREUR = {
    "JSON_INVALIDE": 400, "REQUETE_INVALIDE": 400, "DESTINATION_REFUSEE": 400,
    "MARQUEURS_CONTRADICTOIRES": 400,
    "JETON_INVALIDE": 401, "ROUTE_INCONNUE": 404,
    "METHODE_NON_AUTORISEE": 405, "CORPS_TROP_GRAND": 413,
    "TYPE_INVALIDE": 415, "SDK_ABSENT": 503, "CLE_ABSENTE": 503,
    "REPONSE_BACKEND_INVALIDE": 502, "ERREUR_SDK": 502, "ERREUR_BACKEND": 502,
    "DELAi_DEPASSE": 504, "DELAI_DEPASSE": 504, "INTERNE": 500,
    # registre T0 (SPEC-ARCH-HUB-01 v0.6) :
    "IDEMPOTENCY_CONFLICT": 409, "TENTATIVE_NON_AUTORISEE": 409,
    "RESULTAT_DISPONIBLE": 409, "RESULTAT_PURGE": 410,
    "RESULTAT_INDISPONIBLE": 409, "APPEL_EN_COURS": 409,
    "QUOTA_DEPASSE": 429, "DESTINATION_SUSPENDUE": 429, "QUOTA_ABSENT": 429,
    "ETAT_INVALIDE": 409, "DECISION_IMPOSSIBLE": 409,
    "CLE_MAGASIN_INVALIDE": 500, "CORPS_NON_CANONIQUE": 400,
}


def statut_depuis_type(type_err, statut_defaut=400):
    return _TYPES_ERREUR.get(type_err, statut_defaut)


def charger_config(chemin):
    """Charge et valide la configuration (fail closed, aucun secret dedans).

    Rejet explicite : version inconnue, destinations vides, entrée sans
    api_base/cle_env, champ de type « cle »/« token » (un secret ne vit QUE
    dans l'environnement).
    """
    with open(chemin, "r", encoding="utf-8") as f:
        cfg = json.load(f)
    if not isinstance(cfg, dict):
        raise ValueError("config : objet JSON attendu")
    if cfg.get("version") != CONTRAT:
        raise ValueError("config : version attendue " + CONTRAT)
    dests = cfg.get("destinations")
    if not isinstance(dests, dict) or not dests:
        raise ValueError("config : destinations (liste fermée) requises")
    for prefixe, d in dests.items():
        if not isinstance(d, dict):
            raise ValueError("config : destination " + str(prefixe) + " invalide")
        base = d.get("api_base", "")
        if not (str(base).startswith("http://127.0.0.1") or
                str(base).startswith("http://localhost") or
                str(base).startswith("https://")):
            raise ValueError("config : api_base de " + str(prefixe) + " invalide")
        if not d.get("cle_env"):
            raise ValueError("config : cle_env requise pour " + str(prefixe))
        for interdit in ("cle", "api_key", "token", "jeton"):
            if interdit in d:
                raise ValueError("config : secret interdit dans le fichier ("
                                 + interdit + " pour " + str(prefixe) + ")")
    bornes = cfg.get("bornes", {})
    jetons = cfg.get("jetons", {})
    if not isinstance(jetons, dict):
        raise ValueError("config : jetons (id -> nom de variable) requis")
    return {
        "version": CONTRAT,
        "destinations": dests,
        "bornes": {
            "corps_max_octets": int(bornes.get("corps_max_octets",
                                               CORPS_MAX_DEFAUT)),
            "delai_backend_s": float(bornes.get("delai_backend_s",
                                                DELAI_BACKEND_DEFAUT)),
        },
        "jetons": jetons,
        "quotas": cfg.get("quotas", {}),
        "agreges": cfg.get("agreges", {}),
    }


def resoudre_destination(model, destinations):
    """Préfixe le plus long matché ; modèle hors liste => None (refus)."""
    meilleur = None
    for prefixe in destinations:
        if model.startswith(prefixe) and (meilleur is None or
                                          len(prefixe) > len(meilleur)):
            meilleur = prefixe
    return meilleur


RAISONNEMENTS_ADMIS = ("none", "minimal", "low", "medium", "high")


def valider_requete(corps):
    """Validation stricte du contrat coord.llm.v1 (jamais de devinette)."""
    try:
        req = json.loads(corps.decode("utf-8"))
    except (ValueError, UnicodeDecodeError):
        raise ErreurBackend("JSON_INVALIDE", "corps JSON invalide", 400)
    if not isinstance(req, dict):
        raise ErreurBackend("REQUETE_INVALIDE", "objet JSON attendu", 400)
    model = req.get("model")
    if not isinstance(model, str) or not model:
        raise ErreurBackend("REQUETE_INVALIDE", "model requis (chaîne)", 400)
    messages = req.get("messages")
    if not isinstance(messages, list) or not messages:
        raise ErreurBackend("REQUETE_INVALIDE", "messages requis (liste)", 400)
    for m in messages:
        if (not isinstance(m, dict) or not isinstance(m.get("role"), str)
                or not isinstance(m.get("content"), str)):
            raise ErreurBackend("REQUETE_INVALIDE",
                                "message {role, content} requis", 400)
    max_tokens = req.get("max_tokens")
    if max_tokens is not None and (not isinstance(max_tokens, int)
                                    or max_tokens < 1):
        raise ErreurBackend("REQUETE_INVALIDE", "max_tokens entier >= 1", 400)
    effort = req.get("reasoning_effort")
    if effort is not None and effort not in RAISONNEMENTS_ADMIS:
        raise ErreurBackend("REQUETE_INVALIDE",
                            "reasoning_effort inconnu (ensemble ferme : "
                            "none, minimal, low, medium, high)", 400)
    return model, messages, max_tokens, effort


def valider_reponse_backend(rep, model_demande):
    """Contrôle de surface de la réponse du backend (fond = côté Go)."""
    if not isinstance(rep, dict):
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE", "réponse non objet", 502)
    for champ in ("model", "choices", "usage"):
        if champ not in rep:
            raise ErreurBackend("REPONSE_BACKEND_INVALIDE",
                                "champ " + champ + " absent", 502)
    if not rep["model"] or not isinstance(rep["model"], str):
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE", "model absent", 502)
    choix = rep["choices"]
    if not isinstance(choix, list) or not choix:
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE", "choices vide", 502)
    premier = choix[0]
    if not isinstance(premier, dict) or not isinstance(premier.get("message"), dict):
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE", "message absent", 502)
    if not premier["message"].get("content") and \
            premier["message"].get("content") != "":
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE", "content absent", 502)
    if not premier.get("finish_reason"):
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE",
                            "finish_reason absent", 502)
    usage = rep["usage"]
    if not isinstance(usage, dict) or not isinstance(usage.get("total_tokens"), int):
        raise ErreurBackend("REPONSE_BACKEND_INVALIDE",
                            "usage.total_tokens absent", 502)
    return rep


class Pont:
    """Cœur du pont, séparable du transport HTTP (testable directement)."""

    def __init__(self, backend, destinations, bornes=None, jeton="",
                 journal="", registre=None, jetons=None, jeton_pilote="",
                 quotas=None, agreges=None):
        self.backend = backend
        self.destinations = destinations or {}
        # registre T0 : jetons par consommateur + jeton pilote (fail closed)
        self.registre = registre
        self.jetons = jetons or {}
        self.jeton_pilote = jeton_pilote
        self.quotas = quotas or {}
        self.agreges = agreges or {}
        b = bornes or {}
        self.corps_max = int(b.get("corps_max_octets", CORPS_MAX_DEFAUT))
        self.delai_backend = float(b.get("delai_backend_s", DELAI_BACKEND_DEFAUT))
        self.jeton = jeton
        # Journal additif optionnel (M-COORD-DEP-03) : une ligne JSONL par
        # requête d'inférence — JAMAIS de charge, JAMAIS de jeton (corrélation
        # des traces moteur ⇄ pont). Échec d'écriture : stderr, jamais un
        # faux silence, jamais une erreur client.
        self.journal = journal or ""
        self._verrou_journal = threading.Lock()

    def _ecrire_journal(self, entree):
        if not self.journal:
            return
        entree = dict(entree)
        entree["model"] = expurger(str(entree.get("model", "")))
        ligne = json.dumps(entree, ensure_ascii=False)
        try:
            with self._verrou_journal:
                with open(self.journal, "a", encoding="utf-8") as f:
                    f.write(ligne + "\n")
        except Exception as e:
            sys.stderr.write("[llmbridge] journal indisponible : " +
                              expurger(str(e)) + "\n")

    def authentifier(self, entete):
        if not self.jeton:
            return False  # jeton non configuré = tout refusé (fail closed)
        if not entete or not entete.startswith("Bearer "):
            return False
        return hmac.compare_digest(entete[len("Bearer "):], self.jeton)

    def authentifier_identite(self, entete):
        """Retourne ("consommateur", id) | ("pilote", "") | None.

        Fail closed : sans jeton configuré, tout est refusé ; le jeton
        pilote ne vaut jamais pour un consommateur et réciproquement.
        """
        if not entete or not entete.startswith("Bearer "):
            return None
        brut = entete[len("Bearer "):]
        for identite, valeur in self.jetons.items():
            if valeur and hmac.compare_digest(brut, valeur):
                return ("consommateur", identite)
        if self.jeton_pilote and hmac.compare_digest(brut, self.jeton_pilote):
            return ("pilote", "")
        return None

    def resoudre(self, model):
        prefixe = resoudre_destination(model, self.destinations)
        if prefixe is None:
            raise ErreurBackend(
                "DESTINATION_REFUSEE",
                "model hors liste fermée des destinations : " + model, 400)
        return self.destinations[prefixe]

    def inferer(self, model, messages, max_tokens, effort=None):
        destination = self.resoudre(model)
        prefixe = resoudre_destination(model, self.destinations) or ""
        debut = time.time()
        # Délai backend : exécution bornée dans un fil dédié (un fil Python
        # n'est pas tuable ; le dépassement est RÉPONDU, le processus peut
        # être redémarré sans perte : le pont est sans état).
        resultat = queue.Queue(maxsize=1)

        def _appel():
            try:
                resultat.put(("ok", self.backend.completion(
                    model, messages, max_tokens,
                    contexte={"destination": destination,
                              "reasoning_effort": effort})))
            except ErreurBackend as e:
                resultat.put(("err", e))
            except Exception as e:  # erreur interne : jamais un faux succès
                resultat.put(("err", ErreurBackend("ERREUR_BACKEND",
                                                   expurger(str(e)), 502)))
        fil = threading.Thread(target=_appel, daemon=True)
        fil.start()
        fil.join(self.delai_backend)
        if fil.is_alive():
            raise ErreurBackend("DELAI_DEPASSE",
                               "backend au-delà du délai " +
                               str(self.delai_backend) + " s", 504)
        _, valeur = resultat.get_nowait()
        if isinstance(valeur, ErreurBackend):
            self._ecrire_journal({
                "horodatage": time.strftime(
                    "%Y-%m-%dT%H:%M:%S", time.gmtime(debut)) + "Z",
                "model": model,
                "destination": prefixe,
                "statut": "erreur",
                "type_erreur": valeur.type,
                "duree_ms": int((time.time() - debut) * 1000),
            })
            raise valeur
        reponse = valider_reponse_backend(valeur, model)
        self._ecrire_journal({
            "horodatage": time.strftime(
                "%Y-%m-%dT%H:%M:%S", time.gmtime(debut)) + "Z",
            "model": model,
            "destination": prefixe,
            "statut": "ok",
            "duree_ms": int((time.time() - debut) * 1000),
        })
        return reponse


def fabrique_handler(pont, mode_backend):
    class Handler(BaseHTTPRequestHandler):
        protocol_version = "HTTP/1.1"

        def log_message(self, fmt, *args):  # journal minimal, sans charge
            sys.stderr.write("[llmbridge] " + (fmt % args) + "\n")

        def _repondre_json(self, statut, objet):
            corps = json.dumps(objet, ensure_ascii=False).encode("utf-8")
            self.send_response(statut)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(corps)))
            self.end_headers()
            self.wfile.write(corps)

        def _erreur(self, type_err, message):
            statut = statut_depuis_type(type_err)
            self._repondre_json(statut, {"error": {"type": type_err,
                                                   "message": expurger(message)}})

        def _lire_corps(self):
            longueur = self.headers.get("Content-Length")
            try:
                n = int(longueur) if longueur else 0
            except ValueError:
                raise ErreurBackend("REQUETE_INVALIDE", "Content-Length invalide", 400)
            if n > pont.corps_max:
                raise ErreurBackend("CORPS_TROP_GRAND",
                                   "corps > " + str(pont.corps_max) + " octets", 413)
            if n == 0:
                raise ErreurBackend("JSON_INVALIDE", "corps vide", 400)
            return self.rfile.read(n)

        def _identite(self):
            """Authentifie et retourne l'identité, ou None (réponse envoyée)."""
            if pont.registre is not None:
                idt = pont.authentifier_identite(
                    self.headers.get("Authorization"))
                if idt is None:
                    self._erreur("JETON_INVALIDE",
                                 "jeton Bearer requis (fail closed)")
                    return None
                return idt
            if not pont.authentifier(self.headers.get("Authorization")):
                self._erreur("JETON_INVALIDE", "jeton Bearer requis (fail closed)")
                return None
            return ("consommateur", "unique")

        def _parse_mission(self):
            """X-Coord-Mission : mission,paquet,empreinte,tentative (borné)."""
            brut = self.headers.get("X-Coord-Mission", "")
            parties = [p for p in brut.split(",") if p]
            if len(parties) != 4:
                raise ErreurBackend("REQUETE_INVALIDE",
                                    "X-Coord-Mission : mission,paquet,"
                                    "empreinte,tentative requis", 400)
            mission, paquet, emp, tentative = parties
            for champ in (mission, paquet, emp, tentative):
                if len(champ) > 128 or any(ord(c) < 32 for c in champ):
                    raise ErreurBackend("REQUETE_INVALIDE",
                                        "X-Coord-Mission : champ invalide",
                                        400)
            try:
                tentative = int(tentative)
            except ValueError:
                raise ErreurBackend("REQUETE_INVALIDE",
                                    "X-Coord-Mission : tentative entière",
                                    400)
            return mission, paquet, emp, tentative

        def _completion(self, corps):
            """POST /v1/chat/completions avec registre T0."""
            idt = self._identite()
            if idt is None:
                return
            consommateur = idt[1]
            model, messages, max_tokens, effort = valider_requete(corps)
            if max_tokens is None or max_tokens > 2000:
                self._erreur("REQUETE_INVALIDE",
                             "max_tokens requis et <= 2000")
                return
            destination = pont.resoudre(model)
            prefixe = resoudre_destination(model, pont.destinations) or ""
            mission, paquet, emp_paquet, tentative = self._parse_mission()
            cle = self.headers.get("Idempotency-Key", "").strip()
            if not cle or len(cle) > 128:
                self._erreur("REQUETE_INVALIDE",
                             "Idempotency-Key requis (<= 128)")
                return
            try:
                canonique = corps_canonique(json.loads(
                    corps.decode("utf-8")))
            except ErreurRegistre:
                self._erreur("CORPS_NON_CANONIQUE", "corps non canonisable")
                return
            except (ValueError, UnicodeDecodeError):
                self._erreur("JSON_INVALIDE", "corps JSON invalide")
                return
            emp_corps = empreinte(canonique)
            entre_estime = len(canonique) // 3 + 1  # majorant conservateur
            if entre_estime > 32000:
                self._erreur("REQUETE_INVALIDE",
                             "corps estimé au-delà de 32 000 tokens")
                return
            identifiant = empreinte(
                (mission + "|" + paquet + "|" + emp_paquet + "|" + prefixe
                 + "|" + model + "|" + str(tentative)).encode("utf-8"))
            reg = pont.registre
            try:
                reg.ouvrir_appel(identifiant, consommateur, prefixe, model,
                                 tentative, emp_paquet, emp_corps,
                                 pont.quotas, pont.agreges, entre_estime,
                                 max_tokens)
            except ErreurRegistre as e:
                self._erreur(e.type, e.message)
                return
            reg.en_cours(identifiant)
            try:
                reponse = pont.inferer(model, messages, max_tokens, effort)
            except ErreurBackend as e:
                if e.type == "DELAI_DEPASSE":
                    reg.indeterminer(identifiant)
                else:
                    reg.refuser(identifiant, e.type)
                self._erreur(e.type, e.message)
                return
            usage = reponse.get("usage", {})
            try:
                reg.terminer(identifiant, reponse.get("model", model),
                             int(usage.get("prompt_tokens",
                                           usage.get("total_tokens", 0))),
                             int(usage.get("completion_tokens", 0)),
                             reponse)
            except ErreurRegistre as e:
                reg.indeterminer(identifiant, "USAGE_INVALIDE")
                self._erreur(e.type, e.message)
                return
            self._repondre_json(200, reponse)

        def do_GET(self):
            idt = self._identite()
            if idt is None:
                return
            chemin = self.path.split("?", 1)[0]
            requete = self.path.split("?", 1)[1] if "?" in self.path else ""
            params = dict(p.split("=", 1) for p in requete.split("&")
                          if "=" in p)
            reg = pont.registre
            if chemin == "/ping":
                self._repondre_json(200, {
                    "statut": "ok", "contrat": CONTRAT,
                    "backend": mode_backend,
                    "registre": reg is not None})
                return
            if chemin == "/v1/models":
                self._repondre_json(200, {
                    "object": "list",
                    "data": [{"id": p, "object": "model",
                              "owned_by": "coord-llmbridge"} for p in
                             sorted(pont.destinations)]})
                return
            if reg is None:
                self._erreur("ROUTE_INCONNUE", "route inconnue : " + self.path)
                return
            try:
                if chemin == "/v1/appels" and idt[0] == "consommateur":
                    if params.get("notifie") == "false":
                        liste = reg.appels_a_notifier(idt[1])
                    else:
                        liste = reg.lister(idt[1])
                    self._repondre_json(200, {"appels": liste})
                    return
                morceaux = chemin.strip("/").split("/")
                if (len(morceaux) == 3 and morceaux[0] == "v1"
                        and morceaux[1] == "appels"
                        and idt[0] == "consommateur"):
                    self._repondre_json(
                        200, reg.etat_appel(morceaux[2], idt[1]))
                    return
                if (len(morceaux) == 4 and morceaux[0] == "v1"
                        and morceaux[1] == "appels" and morceaux[3] == "resultat"
                        and idt[0] == "consommateur"):
                    self._repondre_json(
                        200, reg.resultat(morceaux[2], idt[1]))
                    return
                if (chemin == "/admin/quarantaine" and idt[0] == "pilote"):
                    self._repondre_json(200, {"quarantaine": reg.quarantaine()})
                    return
            except ErreurRegistre as e:
                self._erreur(e.type, e.message)
                return
            self._erreur("ROUTE_INCONNUE", "route inconnue : " + self.path)

        def do_POST(self):
            chemin = self.path.split("?", 1)[0]
            ctype = self.headers.get("Content-Type", "")
            if chemin == "/v1/chat/completions":
                if ctype and "application/json" not in ctype:
                    self._erreur("TYPE_INVALIDE",
                                 "Content-Type application/json requis")
                    return
                try:
                    corps = self._lire_corps()
                except ErreurBackend as e:
                    self._erreur(e.type, e.message)
                    return
                if pont.registre is None:
                    try:
                        (model, messages, max_tokens, effort) =                             valider_requete(corps)
                        reponse = pont.inferer(model, messages, max_tokens,
                                               effort)
                    except ErreurBackend as e:
                        self._erreur(e.type, e.message)
                        return
                    except Exception as e:
                        self._erreur("INTERNE", str(e))
                        return
                    self._repondre_json(200, reponse)
                    return
                try:
                    self._completion(corps)
                except ErreurBackend as e:
                    self._erreur(e.type, e.message)
                except ErreurRegistre as e:
                    self._erreur(e.type, e.message)
                return
            reg = pont.registre
            idt = self._identite()
            if idt is None:
                return
            if reg is None:
                self._erreur("ROUTE_INCONNUE", "route inconnue : " + self.path)
                return
            try:
                corps = self._lire_corps()
                donnees = json.loads(corps.decode("utf-8"))
                if not isinstance(donnees, dict):
                    raise ErreurBackend("REQUETE_INVALIDE",
                                        "objet JSON attendu", 400)
            except (ErreurBackend, ValueError, UnicodeDecodeError) as e:
                if isinstance(e, ErreurBackend):
                    self._erreur(e.type, e.message)
                else:
                    self._erreur("JSON_INVALIDE", "corps JSON invalide")
                return
            morceaux = chemin.strip("/").split("/")
            try:
                if (len(morceaux) == 4 and morceaux[0] == "v1"
                        and morceaux[1] == "appels" and morceaux[3] == "acquitter"
                        and idt[0] == "consommateur"):
                    reg.acquitter(morceaux[2], idt[1],
                                  donnees.get("resultat", ""))
                    self._repondre_json(202, {"statut": "acquitte"})
                    return
                if (len(morceaux) == 4 and morceaux[0] == "admin"
                        and morceaux[1] == "quarantaine"
                        and morceaux[3] == "resoudre"
                        and idt[0] == "pilote"):
                    reg.resoudre(morceaux[2], donnees.get("decision", ""))
                    self._repondre_json(202, {"statut": "resolution_enregistree"})
                    return
            except ErreurRegistre as e:
                self._erreur(e.type, e.message)
                return
            self._erreur("ROUTE_INCONNUE", "route inconnue : " + self.path)

        def do_DELETE(self):
            self._erreur("METHODE_NON_AUTORISEE", "méthode refusée")

    return Handler


def main():
    parseur = argparse.ArgumentParser(description="Pont COORD coord.llm.v1")
    parseur.add_argument("--config", default="", help="fichier de configuration JSON")
    parseur.add_argument("--factice", action="store_true",
                         help="backend factice déterministe (qualification locale, 0 €)")
    parseur.add_argument("--adresse", default="127.0.0.1")
    parseur.add_argument("--port", type=int, default=8788,
                         help="port d'écoute (0 = éphémère)")
    parseur.add_argument("--jeton-env", default="COORD_BRIDGE_JETON",
                         help="variable d'environnement contenant le jeton (OBLIGATOIRE)")
    parseur.add_argument("--registre", default="",
                         help="chemin du registre SQLite (T0) ; absent = pont "
                              "sans état (mode historique)")
    parseur.add_argument("--jeton-pilote-env", default="COORD_PILOTE_JETON",
                         help="variable d'environnement du jeton pilote "
                              "(OBLIGATOIRE avec --registre)")
    parseur.add_argument("--pret", action="store_true", default=True,
                         help="imprime BRIDGE_PRET <adresse:port> à l'écoute")
    args = parseur.parse_args()

    destinations = {}
    bornes = {}
    cfg = {}
    if args.config:
        cfg = charger_config(args.config)
        destinations = cfg["destinations"]
        bornes = cfg["bornes"]

    if args.factice:
        destinations = {"factice/exec/": {"api_base": "factice://local",
                                          "cle_env": "COORD_BRIDGE_CLE_FACTICE"},
                        "factice/recep/": {"api_base": "factice://local",
                                           "cle_env": "COORD_BRIDGE_CLE_FACTICE"},
                        "gemini/": {"api_base": "factice://local",
                                    "cle_env": "COORD_BRIDGE_CLE_FACTICE"}}
        backend = FacticeBackend()
        mode_backend = "factice"
    else:
        if not destinations:
            print("NON_EXECUTE : --config requis (destinations fermées) hors "
                  "mode factice", file=sys.stderr)
            return 3
        backend = LiteLLMBackend(delai_s=bornes.get("delai_backend_s",
                                                    DELAI_BACKEND_DEFAUT))
        mode_backend = "litellm-core"

    jeton = os.environ.get(args.jeton_env, "").strip()
    if not jeton or len(jeton) < 8:
        print("NON_EXECUTE : jeton absent ou trop court (variable " +
              args.jeton_env + ", fail closed)", file=sys.stderr)
        return 3

    journal = os.environ.get("COORD_BRIDGE_JOURNAL", "").strip()

    registre = None
    jetons_consommateurs = {}
    jeton_pilote = ""
    quotas = {}
    agreges = {}
    if args.registre:
        from registre import Registre as _Registre
        registre = _Registre(args.registre)
        if args.config:
            jetons_consommateurs = {
                identite: os.environ.get(variable, "").strip()
                for identite, variable in cfg.get("jetons", {}).items()
            }
            quotas = cfg.get("quotas", {})
            agreges = cfg.get("agreges", {})
        jeton_pilote = os.environ.get(
            args.jeton_pilote_env, "").strip()
        # fail closed : registre sans jetons/pilote/quotas => NON_EXECUTE
        if (not jetons_consommateurs or not jeton_pilote or not quotas):
            print("NON_EXECUTE : registre exige jetons consommateurs, "
                  "jeton pilote et quotas configurés (fail closed)",
                  file=sys.stderr)
            return 3
        for identite, valeur in jetons_consommateurs.items():
            if not valeur or len(valeur) < 8:
                print("NON_EXECUTE : jeton consommateur " + identite
                      + " absent ou trop court (fail closed)",
                      file=sys.stderr)
                return 3
        if len(jeton_pilote) < 8:
            print("NON_EXECUTE : jeton pilote absent ou trop court",
                  file=sys.stderr)
            return 3

    pont = Pont(backend, destinations, bornes, jeton=jeton, journal=journal,
                registre=registre, jetons=jetons_consommateurs,
                jeton_pilote=jeton_pilote, quotas=quotas, agreges=agreges)
    serveur = ThreadingHTTPServer((args.adresse, args.port),
                                  fabrique_handler(pont, mode_backend))
    serveur.socket.settimeout(None)
    serveur.daemon_threads = True
    if args.pret:
        hote, port = serveur.server_address[:2]
        print("BRIDGE_PRET " + str(hote) + ":" + str(port), flush=True)
    try:
        serveur.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        serveur.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
