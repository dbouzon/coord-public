# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0009-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Spike du contrat C — M-COORD-CI-LANG-C-PY-01 (#212).

Deux piles à même travail observable (dépôt d'un lot de n messages,
retrait FIFO de n messages, n ACK individuels, contenu et ordre
vérifiés) :
- langc : Coord Lang C + Coord Net + TCC + TCP (contrat PR #211,
  garanties : empreinte sha256-jcs, admission HMAC, sessions TCC
  cadrées, corrélation request_id, déduplication, droits harnais) ;
- http : JSON/HTTP/TCP standard, indépendant de COORD (aucun module
  COORD, pas d'empreinte, pas de jeton, pas de cadrage), connexions
  persistantes HTTP/1.1 keep-alive.

Le témoin HTTP n'a PAS les garanties de la pile COORD : les cellules
saturées OK_AVEC_ERREURS ne constituent pas des débits garantis.

Règles du banc (issues des verdicts #207) : échauffement vérifié
comme la mesure ; jamais OK en cas d'erreur ; comptage exact exigé
(cycles + erreurs = quota) sinon ECHEC_CELLULE_INVALIDE ; travailleur
encore vivant au terme du délai de jointure = ECHEC_TRAVAILLEUR_BLOQUE,
arrêt immédiat du banc ; code de sortie non nul si une cellule non OK ;
gardes rejouables --gardes.

Métriques par cellule : cycles/s (dépôt lot + retrait + n ACK),
messages/s utiles (= cycles/s × n), latence p50/p95 du cycle,
erreurs, CPU getrusage du processus banc ENTIER (client+serveur même
processus, préparation des paquets et chauffe comprises — périmètre
documenté), coût CPU par message RÉUSSI calculé depuis les cycles
réussis (chauffe + répétitions) multipliés par le lot, VmHWM
(maximum cumulatif du processus commun, pas d'attribution
indépendante entre piles). Établissement (découverte + HELLO +
accord, ou connexion HTTP) mesuré dans des cellules séparées.

Reproduction : cd protocols/coord-lang/python/coord-lang-c && python3 spike_c.py
(ou --gardes). Journaux bruts : mesures/spike_c.jsonl.
"""
import http.client
import http.server
import json
import os
import resource
import statistics
import sys
import threading
import time
import uuid
from urllib.parse import parse_qs, urlsplit

ICI = os.path.dirname(os.path.abspath(__file__))

import coord_lang_c                     # noqa: E402
import coord_net                        # noqa: E402
from coord_tcc import CHARGE_MAX        # noqa: E402
from hote_lang_c import (AppliLangC, HoteLangC, MACHINE,  # noqa: E402
                         MACHINE_CLI)

LOTS = (1, 2, 4, 8, 16)
TRAVAILLEURS = (1, 4, 16, 50)
TAILLES_BASE = (64, 512, 4096)
QUOTA = 40
QUOTA_ETAB = 20
REPETITIONS = 5
JOIN_DELAI = 90.0
VMHWM = None


class ErreurCellule(Exception):
    """Écart constaté dans une cellule (statuts, contenu, corrélation)."""


# --------------------------------------------------------------- paliers
def corps_depot(lot, taille, adresse):
    ps = [coord_lang_c.creer("src@" + MACHINE_CLI, adresse, "INFO",
                             "a" * taille, ident=str(uuid.uuid4()))
          for _ in range(lot)]
    return ps, coord_lang_c.encoder_json(
        {"request_id": str(uuid.uuid4()), "action": "deposer_lot",
         "paquets": ps})


def _corps_retrait(ps):
    """Reponse boite_lot serialisee, enveloppe comprise (meme forme
    que le serveur : request_id + livres id/paquet)."""
    return coord_lang_c.encoder_json(
        {"request_id": str(uuid.uuid4()),
         "livres": [{"id": p["id"], "paquet": p} for p in ps]})


def palier_cycle(lot):
    """Taille maximale de payload dont le cycle COMPLET tient dans la
    trame : demande de depot ET reponse de retrait, enveloppes
    comprises. Le palier de depot seul est plus haut (asymetrie
    aller/retour documentee par les fixtures L)."""
    p = 4096 if lot < 8 else 512
    for _ in range(80):
        ps, corps = corps_depot(lot, p, "palier@" + MACHINE)
        ret = _corps_retrait(ps)
        if len(corps) <= CHARGE_MAX and len(ret) <= CHARGE_MAX:
            ps2, corps2 = corps_depot(lot, p + 1, "palier@" + MACHINE)
            if (len(corps2) > CHARGE_MAX
                    or len(_corps_retrait(ps2)) > CHARGE_MAX):
                return p
            p += max(1, (CHARGE_MAX - max(len(corps), len(ret))) // lot)
        else:
            p -= max(1, (max(len(corps), len(ret)) - CHARGE_MAX) // lot + 1)
    raise AssertionError("palier cycle non trouve pour lot %d" % lot)


def vmhwm_ko():
    try:
        with open("/proc/self/status") as f:
            for l in f:
                if l.startswith("VmHWM:"):
                    return int(l.split()[1])
    except OSError:
        pass
    return None


# ------------------------------------------------- coût CPU par message
def messages_reussis(ligne, lot):
    """Messages réussis : cycles réussis (chauffe + répétitions)
    multipliés par le lot. Les erreurs ne sont JAMAIS re-soustraites :
    un cycle n'est compté que s'il a réussi."""
    ech = ligne.get("echauffement") or {}
    reps = ligne.get("repetitions") or []
    return (ech.get("cycles", 0)
            + sum(r.get("cycles", 0) for r in reps)) * lot


def cpu_ms_par_message_reussi(cpu_s, ligne, lot):
    """Coût CPU (secondes) par message réussi. Périmètre CPU :
    processus banc entier, client+serveur même processus, préparation
    des paquets et chauffe comprises. Aucun succès -> None."""
    m = messages_reussis(ligne, lot)
    return round(cpu_s * 1000.0 / m, 4) if m else None


# ================================================== pile COORD Lang C
class TravailleurLangC:
    def __init__(self, app, indice, lot):
        self.app = app
        self.lot = lot
        self.client = app.client()

    def cycle(self, lot_paquets):
        # Adresse par lot (voir PileLangC.preparer) : le travailleur
        # derive l adresse du lot tire, aucun re-adressage ni recalcul
        # d empreinte au cycle.
        adresse = lot_paquets[0]["arrivee"]
        # Identité SIMULÉE : provisionnement EXPLICITE du droit de
        # lecture par l hôte (harnais), hors bande. Un dépôt n accorde
        # jamais ce droit (verdict 7893239402).
        self.app.autoriser(self.client, adresse)
        statuts = self.client.deposer_lot(lot_paquets)
        if any(s != "DEPOSE" for s in statuts):
            raise ErreurCellule("statuts: %r" % (statuts,))
        livres = self.client.boite_lot(adresse, self.lot,
                                       attendus=lot_paquets)
        for p in lot_paquets:
            self.client.ack(adresse, p["id"])

    def fermer(self):
        self.client.fermer()


class PileLangC:
    nom = "langc"

    def __init__(self, app):
        self.app = app
        self._compteur = 0

    def preparer(self, lot, taille):
        # Adresse unique par lot : les lots sont tires par n importe quel
        # travailleur, l adresse suit donc le lot et non le travailleur.
        self._compteur += 1
        ps, _ = corps_depot(lot, taille,
                            "x%d@" % self._compteur + MACHINE)
        return ps

    def creer(self, indice, lot):
        return TravailleurLangC(self.app, indice, lot)


class TravailleurEtabLangC:
    """Cycle complet avec découverte + HELLO + accord NEUFS à chaque
    cycle (régime de démarrage)."""

    def __init__(self, app, lot):
        self.app = app
        self.lot = lot
        self.adresse = "etab@" + MACHINE
        self.client = None

    def cycle(self, lot_paquets):
        self.client = self.app.client()
        # Identité SIMULÉE : droit de lecture provisionné par l hôte.
        self.app.autoriser(self.client, self.adresse)
        try:
            statuts = self.client.deposer_lot(lot_paquets)
            if any(s != "DEPOSE" for s in statuts):
                raise ErreurCellule("statuts: %r" % (statuts,))
            self.client.boite_lot(self.adresse, self.lot,
                                  attendus=lot_paquets)
            for p in lot_paquets:
                self.client.ack(self.adresse, p["id"])
        finally:
            self.client.fermer()

    def fermer(self):
        pass


class PileEtabLangC:
    nom = "langc_etab"

    def __init__(self, app):
        self.app = app

    def preparer(self, lot, taille):
        ps, _ = corps_depot(lot, taille, "etab@" + MACHINE)
        return ps

    def creer(self, indice, lot):
        return TravailleurEtabLangC(self.app, lot)


# ================================================ pile HTTP/JSON stdlib
class TemoinHTTP(http.server.ThreadingHTTPServer):
    daemon_threads = True
    allow_reuse_address = True


class Gestionnaire(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    disable_nagle_algorithm = True
    SERVEUR = None  # injecté : {"lock", "files", "acquittes"}

    def log_message(self, fmt, *args):
        pass

    def _json(self, code, obj):
        corps = json.dumps(obj, separators=(",", ":")).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(corps)))
        self.end_headers()
        self.wfile.write(corps)

    def do_POST(self):
        s = self.SERVEUR
        u = urlsplit(self.path)
        longueur = int(self.headers.get("Content-Length") or 0)
        corps = self.rfile.read(longueur) if longueur else b""
        if u.path == "/messages":
            try:
                msgs = json.loads(corps)
                if (type(msgs) is not dict or "dest" not in msgs
                        or type(msgs["msgs"]) is not list):
                    raise ValueError
            except ValueError:
                return self._json(400, {"code": "JSON_INVALIDE"})
            with s["lock"]:
                f = s["files"].setdefault(msgs["dest"], [])
                f.extend({"id": m["id"], "payload": m["payload"]}
                         for m in msgs["msgs"])
            return self._json(202, {"accepted": len(msgs["msgs"])})
        parties = u.path.split("/")
        if (len(parties) == 4 and parties[1] == "messages"
                and parties[3] == "ack"):
            with s["lock"]:
                s["acquittes"].add(parties[2])
            return self._json(200, {"statut": "ACQUITTE"})
        return self._json(404, {"code": "ROUTE_INCONNUE"})

    def do_GET(self):
        s = self.SERVEUR
        u = urlsplit(self.path)
        if u.path == "/messages":
            q = parse_qs(u.query)
            dest, n = q.get("dest", [None])[0], int(q.get("n", [8])[0])
            with s["lock"]:
                f = s["files"].get(dest, [])
                pris = f[:n]
                del f[:n]
            return self._json(200, {"messages": pris})
        return self._json(404, {"code": "ROUTE_INCONNUE"})


class TravailleurHTTP:
    def __init__(self, port, indice):
        self.dest = "t%d" % indice
        self.cn = http.client.HTTPConnection("127.0.0.1", port, timeout=10)

    def cycle(self, msgs):
        corps = json.dumps({"dest": self.dest, "msgs": msgs},
                           separators=(",", ":")).encode()
        self.cn.request("POST", "/messages", corps,
                        {"Content-Type": "application/json"})
        r = self.cn.getresponse()
        d = json.loads(r.read())
        if r.status != 202 or d.get("accepted") != len(msgs):
            raise ErreurCellule("depot http %d" % r.status)
        self.cn.request("GET", "/messages?dest=%s&n=%d"
                        % (self.dest, len(msgs)))
        r = self.cn.getresponse()
        pris = json.loads(r.read())["messages"]
        if [m["id"] for m in pris] != [m["id"] for m in msgs]:
            raise ErreurCellule("fifo http")
        if any(a["payload"] != b["payload"]
               for a, b in zip(pris, msgs)):
            raise ErreurCellule("contenu http")
        for m in msgs:
            self.cn.request("POST", "/messages/%s/ack" % m["id"], b"",
                            {"Content-Length": "0"})
            r = self.cn.getresponse()
            r.read()
            if r.status != 200:
                raise ErreurCellule("ack http %d" % r.status)

    def fermer(self):
        self.cn.close()


class PileHTTP:
    nom = "http"

    def __init__(self, port):
        self.port = port

    def preparer(self, lot, taille):
        return [{"id": str(uuid.uuid4()), "payload": "a" * taille}
                for _ in range(lot)]

    def creer(self, indice, lot):
        return TravailleurHTTP(self.port, indice)


class TravailleurEtabHTTP:
    def __init__(self, port, lot):
        self.port = port
        self.lot = lot
        self.dest = "etab"

    def cycle(self, msgs):
        cn = http.client.HTTPConnection("127.0.0.1", self.port,
                                        timeout=10)
        try:
            corps = json.dumps({"dest": self.dest, "msgs": msgs},
                               separators=(",", ":")).encode()
            cn.request("POST", "/messages", corps,
                       {"Content-Type": "application/json"})
            r = cn.getresponse()
            r.read()
            if r.status != 202:
                raise ErreurCellule("depot etab")
            cn.request("GET", "/messages?dest=%s&n=%d"
                       % (self.dest, len(msgs)))
            r = cn.getresponse()
            pris = json.loads(r.read())["messages"]
            if [m["id"] for m in pris] != [m["id"] for m in msgs]:
                raise ErreurCellule("fifo etab")
            for m in msgs:
                cn.request("POST", "/messages/%s/ack" % m["id"], b"",
                           {"Content-Length": "0"})
                cn.getresponse().read()
        finally:
            cn.close()

    def fermer(self):
        pass


class PileEtabHTTP:
    nom = "http_etab"

    def __init__(self, port):
        self.port = port

    def preparer(self, lot, taille):
        return [{"id": str(uuid.uuid4()), "payload": "a" * taille}
                for _ in range(lot)]

    def creer(self, indice, lot):
        return TravailleurEtabHTTP(self.port, lot)


# ================================================== moteur de cellules
def _p95(xs):
    if not xs:
        return None
    xs = sorted(xs)
    return xs[min(len(xs) - 1, int(0.95 * (len(xs) - 1) + 0.5))]


def repeter(pile, lot, taille, travailleurs, quota):
    lots = [pile.preparer(lot, taille) for _ in range(quota)]
    res = {"cycles": 0, "erreurs": 0}
    latences = []
    verrou = threading.Lock()
    idx = [0]

    def boucle(t):
        while True:
            with verrou:
                if idx[0] >= quota:
                    return
                i = idx[0]
                idx[0] += 1
            paquets = lots[i]
            t0 = time.perf_counter()
            try:
                t.cycle(paquets)
            except Exception:
                with verrou:
                    res["erreurs"] += 1
                continue
            t1 = time.perf_counter()
            with verrou:
                res["cycles"] += 1
                latences.append((t1 - t0) * 1000.0)

    fils = [threading.Thread(target=boucle, args=(t,))
            for t in travailleurs]
    depart = time.monotonic()
    for f in fils:
        f.start()
    for f in fils:
        f.join(max(0.05, JOIN_DELAI - (time.monotonic() - depart)))
    vivants = sum(1 for f in fils if f.is_alive())
    duree = time.monotonic() - depart
    r = dict(res)
    r["duree"] = round(duree, 4)
    r["bloques"] = vivants
    r["latence_mediane_ms"] = round(statistics.median(latences), 3) \
        if latences else None
    r["latence_p95_ms"] = round(_p95(latences), 3) if latences else None
    return r


def mesurer_cellule(pile, lot, taille, w, quota, sortie):
    ru0 = resource.getrusage(resource.RUSAGE_SELF)
    travailleurs = [pile.creer(i, lot) for i in range(w)]
    ligne = {"chemin": pile.nom, "lot": lot, "payload_octets": taille,
             "travailleurs": w, "repetitions": [], "echauffement": {},
             "erreurs_totales": 0}
    css = []
    bloque = False
    try:
        quota_e = max(2, quota // 5)
        ech = repeter(pile, lot, taille, travailleurs, quota_e)
        ligne["echauffement"] = {"cycles": ech["cycles"],
                                 "erreurs": ech["erreurs"]}
        if ech["bloques"]:
            ligne["resultat"] = "ECHEC_TRAVAILLEUR_BLOQUE"
            ligne["motif"] = "travailleurs bloques a l'echauffement"
            bloque = True
        elif (ech["erreurs"] or ech["cycles"] + ech["erreurs"] != quota_e):
            ligne["resultat"] = "ECHEC_CELLULE_INVALIDE"
            ligne["motif"] = ("erreurs a l'echauffement : %d (cycles %d)"
                              % (ech["erreurs"], ech["cycles"]))
        else:
            for _ in range(REPETITIONS):
                r = repeter(pile, lot, taille, travailleurs, quota)
                if r["bloques"]:
                    ligne["resultat"] = "ECHEC_TRAVAILLEUR_BLOQUE"
                    ligne["motif"] = "travailleurs bloques en mesure"
                    bloque = True
                    break
                if r["cycles"] + r["erreurs"] != quota:
                    ligne["resultat"] = "ECHEC_CELLULE_INVALIDE"
                    ligne["motif"] = ("cellule invalide : cycles %d + "
                                      "erreurs %d != %d"
                                      % (r["cycles"], r["erreurs"], quota))
                    break
                ligne["repetitions"].append({
                    "cycles": r["cycles"], "erreurs": r["erreurs"],
                    "cycles_s": round(r["cycles"] / max(r["duree"], 1e-9),
                                      1),
                    "latence_mediane_ms": r["latence_mediane_ms"],
                    "latence_p95_ms": r["latence_p95_ms"]})
        erreurs = ligne["erreurs_totales"] = (
            ligne["echauffement"]["erreurs"]
            + sum(x["erreurs"] for x in ligne["repetitions"]))
        if "resultat" not in ligne:
            ligne["resultat"] = "OK" if erreurs == 0 else "OK_AVEC_ERREURS"
        css = [x["cycles_s"] for x in ligne["repetitions"]]
        if css:
            ligne["cycles_s_median"] = round(statistics.median(css), 1)
            ligne["cycles_s_min"] = min(css)
            ligne["cycles_s_max"] = max(css)
            ligne["messages_s"] = round(
                ligne["cycles_s_median"] * lot, 1)
        ligne["messages_reussis"] = messages_reussis(ligne, lot)
    finally:
        for t in travailleurs:
            try:
                t.fermer()
            except Exception:
                pass
        ru1 = resource.getrusage(resource.RUSAGE_SELF)
        cpu = ((ru1.ru_utime + ru1.ru_stime)
               - (ru0.ru_utime + ru0.ru_stime))
        ligne["cpu_s_cellule"] = round(cpu, 3)
        ligne["cpu_ms_par_message_reussi"] = cpu_ms_par_message_reussi(
            cpu, ligne, lot)
        ligne["vmhwm_ko"] = vmhwm_ko()
        sortie.write(json.dumps(ligne) + "\n")
        sortie.flush()
        print("%s %-22s lot=%-2d t=%-5d w=%-2d : %s%s" %
              (ligne["resultat"], pile.nom, lot, taille, w,
               ("%s c/s" % ligne.get("cycles_s_median", "n/a"))
               if css else "",
               "" if "motif" not in ligne
               else " (%s)" % ligne["motif"]), flush=True)
    return ligne, bloque


def grille(app, port, sortie):
    piles = [PileLangC(app), PileHTTP(port)]
    paliers = {n: palier_cycle(n) for n in LOTS}
    i = 0
    non_ok = 0
    for lot in LOTS:
        tailles = [t for t in TAILLES_BASE if t < paliers[lot]]
        tailles.append(paliers[lot])
        for taille in tailles:
            for w in TRAVAILLEURS:
                duo = piles if i % 2 == 0 else piles[::-1]
                i += 1
                for pile in duo:
                    ligne, bloque = mesurer_cellule(pile, lot, taille, w,
                                                    QUOTA, sortie)
                    if ligne["resultat"] != "OK":
                        non_ok += 1
                    if bloque:
                        print("BANC ARRETE : travailleur bloque",
                              flush=True)
                        return non_ok, True
    # établissement (démarrage) — lot 1, 64 o, w 1
    for pile in (PileEtabLangC(app), PileEtabHTTP(port)):
        ligne, bloque = mesurer_cellule(pile, 1, 64, 1, QUOTA_ETAB,
                                        sortie)
        if ligne["resultat"] != "OK":
            non_ok += 1
        if bloque:
            return non_ok, True
    return non_ok, False


# ==================================================== gardes rejouables
class PileFactice:
    def __init__(self, nom, comportement):
        self.nom = nom
        self.comportement = comportement
        self.appels = 0

    def preparer(self, lot, taille):
        return [None] * lot

    def creer(self, indice, lot):
        return self

    def cycle(self, paquets):
        self.appels += 1
        self.comportement(self)

    def fermer(self):
        pass


def gardes(sortie):
    global JOIN_DELAI, QUOTA, REPETITIONS
    JOIN_DELAI, QUOTA, REPETITIONS = 1.5, 10, 2
    attendus = []

    def garde(nom, condition, detail=None):
        attendus.append(bool(condition))
        print("GARDE SPIKE %s : %s%s" %
              (nom, "PASS" if condition else "ECHEC",
               "" if detail is None else " (%s)" % detail), flush=True)

    # 1 : panne à l'échauffement -> ECHEC_CELLULE_INVALIDE, non poursuivi
    def panne_ech(p):
        raise ErreurCellule("panne")
    with open(os.devnull, "w") as puits:
        ligne, _ = mesurer_cellule(PileFactice("factice_ech", panne_ech),
                                   2, 64, 1, 10, puits)
    garde("echauffement_panne",
          ligne["resultat"] == "ECHEC_CELLULE_INVALIDE"
          and ligne["echauffement"]["erreurs"] >= 1
          and not ligne["repetitions"],
          ligne["resultat"])

    # 2 : panne en mesure -> OK_AVEC_ERREURS, jamais OK
    def panne_mesure(p):
        if p.appels > 2:
            raise ErreurCellule("panne")
    with open(os.devnull, "w") as puits:
        ligne, _ = mesurer_cellule(PileFactice("factice_mes",
                                               panne_mesure),
                                   2, 64, 1, 10, puits)
    garde("mesure_panne",
          ligne["resultat"] == "OK_AVEC_ERREURS"
          and ligne["erreurs_totales"] >= 1
          and ligne["messages_reussis"] >= 1,
          ligne["resultat"])

    # 3 : blocage -> ECHEC_TRAVAILLEUR_BLOQUE
    def bloque(p):
        time.sleep(30)
    with open(os.devnull, "w") as puits:
        ligne, bl = mesurer_cellule(PileFactice("factice_bloque", bloque),
                                    2, 64, 1, 10, puits)
    garde("mesure_bloque",
          bl and ligne["resultat"] == "ECHEC_TRAVAILLEUR_BLOQUE",
          ligne["resultat"])

    # 4 : calcul CPU par message réussi (déterministe, verdict 7891626717)
    syn = {"echauffement": {"cycles": 5, "erreurs": 0},
           "repetitions": [{"cycles": 100, "erreurs": 0}
                           for _ in range(5)]}
    garde("calcul_messages", messages_reussis(syn, 2) == 1010,
          messages_reussis(syn, 2))
    garde("calcul_cpu_ms_reussi",
          cpu_ms_par_message_reussi(2.0, syn, 2) == 1.9802,
          cpu_ms_par_message_reussi(2.0, syn, 2))
    garde("calcul_aucun_succes",
          cpu_ms_par_message_reussi(
              2.0, {"echauffement": {"cycles": 0, "erreurs": 3},
                    "repetitions": []}, 2) is None)
    return sum(attendus), len(attendus)


# ============================================================ principal
def main():
    global VMHWM
    VMHWM = None
    os.makedirs(os.path.join(ICI, "mesures"), exist_ok=True)
    print("Spike contrat C — M-COORD-CI-LANG-C-PY-01 — Python %s"
          % sys.version.split()[0], flush=True)
    if "--gardes" in sys.argv:
        passes, total = gardes(None)
        print("GARDES SPIKE : %d/%d PASS" % (passes, total), flush=True)
        return 0 if passes == total else 1
    app = AppliLangC()
    app.demarrer()
    etat = {"lock": threading.Lock(), "files": {}, "acquittes": set()}
    Gestionnaire.SERVEUR = etat
    temoin = TemoinHTTP(("127.0.0.1", 0), Gestionnaire)
    port = temoin.server_address[1]
    threading.Thread(target=temoin.serve_forever, daemon=True).start()
    code = 0
    try:
        with open(os.path.join(ICI, "mesures", "spike_c.jsonl"),
                  "w") as sortie:
            non_ok, bloque = grille(app, port, sortie)
            if non_ok or bloque:
                code = 1
            print("BILAN SPIKE : code %d, %d cellule(s) non OK "
                  "(journaux dans mesures/)" % (code, non_ok),
                  flush=True)
    finally:
        temoin.shutdown()
        app.fermer()
    return code


if __name__ == "__main__":
    sys.exit(main())
