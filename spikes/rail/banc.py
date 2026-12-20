#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0 OR AGPL-3.0-or-later
# Adapté du banc historique de Denis Bouzon, initialement sous Apache-2.0.
"""Banc Rail natif et HTTP/JSON, sur boucle locale. Voir README.md."""
import json
import os
from pathlib import Path
import statistics
import sys
import threading
import time

ICI = Path(__file__).resolve().parent
RACINE = ICI.parents[1]
sys.path.insert(0, str(RACINE / "coord-rail"))
sys.path.insert(0, str(RACINE / "coord-net" / "python"))
sys.path.insert(0, str(ICI / "historique"))
sys.path.insert(0, str(ICI))
import coord_rail11 as rail
import coord_tcc as tcc
import transport_rail as tr

HOTE = "127.0.0.1"
JETON = bytes(range(32))  # jeton public réservé au banc local
MACHINE = "machine-rail"
ADRESSE = "coord://connecteur/rail"
ACT_CLIENT, ACT_SERVEUR = "llm-1", "llm-2"
JOIN_DELAI = 120

def tour_req(taille):
    k = taille - len("REQ PLAN\n") - len("\n.\n")
    assert k > 0
    return "REQ PLAN\n" + ("x" * k) + "\n.\n"


def tour_ans(numero, taille):
    prefixe = "ANS #%d PLAN\n" % numero
    k = max(1, taille - len(prefixe) - len("\n.\n"))
    return prefixe + ("x" * k) + "\n.\n"


class Chemin:
    def __init__(self, nom):
        self.nom = nom


class CheminNatif(Chemin):
    """Liaison native : REQ transporté, ANS du moteur distant en retour."""

    ETABLISSEMENT = False

    def demarrer(self, taille):
        self.taille = taille

        def repondre(session, trame):
            return tour_ans(trame.numero, self.taille)

        self.serveur = tr.ServeurRail(ACT_CLIENT, ACT_SERVEUR, repondre)
        self.ecoute, self.port = tr.demarrer_serveur(
            HOTE, JETON, MACHINE, ADRESSE, self.serveur, backlog=80)
        self.verrous = [threading.Lock() for _ in range(64)]
        self.clients = [None] * 64
        self.miroirs = [None] * 64
        return self.cycle, None

    def cycle(self, i):
        import threading as _t
        slot = int(_t.current_thread().name.split("-")[1]) % 64
        if self.ETABLISSEMENT:
            client = tr.ClientRail(HOTE, JETON, MACHINE, ADRESSE, self.port)
            miroir = rail.mk_session((ACT_CLIENT, ACT_SERVEUR))
            try:
                emis, recus = self._echanger(client, miroir)
            finally:
                client.fermer()
            return emis, recus
        with self.verrous[slot]:
            if self.clients[slot] is None:
                self.clients[slot] = tr.ClientRail(
                    HOTE, JETON, MACHINE, ADRESSE, self.port)
                self.miroirs[slot] = rail.mk_session(
                    (ACT_CLIENT, ACT_SERVEUR))
            client = self.clients[slot]
            miroir = self.miroirs[slot]
        return self._echanger(client, miroir)

    def _echanger(self, client, miroir):
        req = tour_req(self.taille)
        evs = miroir.receive_turn(ACT_CLIENT, req)
        frs = [e["frame"] for e in evs if e["type"] == "frame"]
        if not frs:
            raise RuntimeError("natif : REQ refusee par le miroir")
        numero = frs[0].numero
        wire_recu = client.envoyer_tour(req)
        evs = miroir.receive_turn(ACT_SERVEUR, wire_recu)
        frs = [e["frame"] for e in evs if e["type"] == "frame"]
        if (not frs or frs[0].intention != "ANS"
                or frs[0].ref.numero != numero
                or frs[0].wire_text() != wire_recu):
            raise RuntimeError("natif : ANS distante invalide")
        return ((tcc.HEADER_SIZE + len(req.encode()) + 4),
                (tcc.HEADER_SIZE + len(wire_recu.encode()) + 4))

    def arreter(self):
        for c in self.clients:
            if c is not None:
                try:
                    c.fermer()
                except OSError:
                    pass
        self.ecoute.fermer()


class CheminNatifEtablissement(CheminNatif):
    ETABLISSEMENT = True


class CheminHTTPJson(Chemin):
    """Témoin HTTP/JSON (stdlib) : même charge métier (moteur RAIL côté
    serveur), connexions persistantes keep-alive, aucune garantie Net/TCC."""

    ETABLISSEMENT = False

    def demarrer(self, taille):
        import http.server
        self.taille = taille
        banc = self

        class Handler(http.server.BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"
            disable_nagle_algorithm = True

            def log_message(self, fmt, *args):
                pass

            def do_POST(self):
                n = int(self.headers.get("Content-Length", "0"))
                try:
                    corps = json.loads(self.rfile.read(n))
                except ValueError:
                    self.repondre(400, {"code": "FORMAT_INVALIDE"})
                    return
                if not hasattr(self, "_session_rail"):
                    self._session_rail = rail.mk_session(
                        (ACT_CLIENT, ACT_SERVEUR))
                session = self._session_rail
                evs = session.receive_turn(ACT_CLIENT, corps["wire"])
                frs = [e["frame"] for e in evs if e["type"] == "frame"]
                if not frs:
                    self.repondre(400, {"code": "E_RAIL"})
                    return
                ans = tour_ans(frs[0].numero, banc.taille)
                evs = session.receive_turn(ACT_SERVEUR, ans)
                frs = [e["frame"] for e in evs if e["type"] == "frame"]
                if not frs:
                    self.repondre(400, {"code": "E_RAIL"})
                    return
                self.repondre(200, {"request_id": corps["request_id"],
                                    "wire": frs[0].wire_text()})

            def repondre(self, statut, obj):
                data = json.dumps(obj, separators=(",", ":")).encode()
                self.send_response(statut)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

        self.srv = http.server.ThreadingHTTPServer((HOTE, 0), Handler)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()
        self.port = self.srv.server_address[1]
        self.verrous = [threading.Lock() for _ in range(64)]
        self.connexions = [None] * 64
        self.miroirs = [None] * 64
        return self.cycle, None

    def cycle(self, i):
        import http.client
        import threading as _t
        slot = int(_t.current_thread().name.split("-")[1]) % 64
        req = tour_req(self.taille)
        rid = "q%d-%d" % (slot, i)
        corps = json.dumps({"request_id": rid, "wire": req},
                           separators=(",", ":")).encode()
        entete_req = ("POST /v1/echanges HTTP/1.1\r\n"
                      "Accept-Encoding: identity\r\n"
                      "Content-Length: %d\r\n"
                      "Host: %s:%d\r\n"
                      "Content-Type: application/json\r\n\r\n"
                      % (len(corps), HOTE, self.port)).encode()
        if self.ETABLISSEMENT:
            cn = http.client.HTTPConnection(HOTE, self.port, timeout=10)
            miroir = rail.mk_session((ACT_CLIENT, ACT_SERVEUR))
            frais = True
        else:
            with self.verrous[slot]:
                if self.connexions[slot] is None:
                    self.connexions[slot] = http.client.HTTPConnection(
                        HOTE, self.port, timeout=10)
                    self.miroirs[slot] = rail.mk_session(
                        (ACT_CLIENT, ACT_SERVEUR))
                cn = self.connexions[slot]
                miroir = self.miroirs[slot]
            frais = False
        try:
            evs = miroir.receive_turn(ACT_CLIENT, req)
            frs = [e["frame"] for e in evs if e["type"] == "frame"]
            if not frs:
                raise RuntimeError("http : REQ refusee par le miroir")
            numero = frs[0].numero
            cn.request("POST", "/v1/echanges", corps,
                       {"Content-Type": "application/json"})
            r = cn.getresponse()
            recu = r.read()
            if r.status != 200:
                raise RuntimeError("http : statut %d inattendu" % r.status)
            rep = json.loads(recu)
            if rep.get("request_id") != rid:
                raise RuntimeError("http : request_id non correle")
            wire = rep.get("wire", "")
            evs = miroir.receive_turn(ACT_SERVEUR, wire)
            frs = [e["frame"] for e in evs if e["type"] == "frame"]
            if (not frs or frs[0].intention != "ANS"
                    or frs[0].ref.numero != numero
                    or frs[0].wire_text() != wire):
                raise RuntimeError("http : ANS distante invalide")
            entetes_rep = sum(len(k) + len(v) + 4
                              for k, v in r.headers.items())
            emis = len(entete_req) + len(corps)
            recus = len("HTTP/1.1 %d OK\r\n" % r.status) + entetes_rep \
                + len(recu)
            return emis, recus
        finally:
            if frais:
                cn.close()

    def arreter(self):
        for cn in self.connexions:
            if cn is not None:
                try:
                    cn.close()
                except OSError:
                    pass
        self.srv.shutdown()


class CheminHTTPJsonEtablissement(CheminHTTPJson):
    ETABLISSEMENT = True


def repeter(cycle, travailleurs, quota_total):
    latences = []
    erreurs = [0]
    octets = [0, 0]
    lock = threading.Lock()
    base = quota_total // travailleurs
    restant = quota_total - base * travailleurs

    def travailleur(k):
        quota = base + (1 if k < restant else 0)
        for i in range(quota):
            t0 = time.perf_counter()
            try:
                emis, recus = cycle(i + k * 1000000)
                with lock:
                    latences.append(time.perf_counter() - t0)
                    octets[0] += emis
                    octets[1] += recus
            except BaseException:
                with lock:
                    erreurs[0] += 1
                    latences.append(time.perf_counter() - t0)

    fils = []
    bar = threading.Barrier(travailleurs)
    for k in range(travailleurs):
        def run(k=k):
            bar.wait(timeout=60)     # barrière bornée : échec explicite
            travailleur(k)
        fils.append(threading.Thread(target=run, name="w-%d" % k,
                                     daemon=True))
    t0 = time.perf_counter()
    for th in fils:
        th.start()
    # échéance globale : JOIN_DELAI au total, pas par travailleur
    fin = t0 + JOIN_DELAI
    for th in fils:
        th.join(timeout=max(0.0, fin - time.perf_counter()))
    duree = time.perf_counter() - t0
    bloques = sum(1 for th in fils if th.is_alive())
    lat = sorted(latences)
    n = len(lat)
    return {
        "cycles": n - erreurs[0],
        "erreurs": erreurs[0],
        "bloques": bloques,
        "duree_s": round(duree, 4),
        "cycles_s": round((n - erreurs[0]) / duree, 1),
        "latence_mediane_ms": round(statistics.median(lat) * 1000, 3) if lat else None,
        "latence_p95_ms": round(lat[int(n * 0.95)] * 1000, 3) if lat else None,
        "octets_emis": octets[0],
        "octets_recus": octets[1],
    }



def main():
    import argparse
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--tailles", default="64,512,4096,5709,5710")
    parser.add_argument("--workers", default="1,4,16,50")
    parser.add_argument("--quota", type=int, default=120,
                        help="cycles par répétition")
    parser.add_argument("--repetitions", type=int, default=5)
    parser.add_argument("--sortie", default="resultats.jsonl")
    args = parser.parse_args()
    tailles = [int(x) for x in args.tailles.split(",")]
    workers = [int(x) for x in args.workers.split(",")]
    if (not all(32 <= x <= 5710 for x in tailles)
            or not all(1 <= x <= 50 for x in workers)
            or args.quota < max(workers) or args.repetitions < 1):
        parser.error("tailles 32..5710, workers 1..50, quota >= workers")
    echec = False
    with open(args.sortie, "w", encoding="utf-8") as sortie:
        for taille in tailles:
            for w in workers:
                for nom, cls in (("rail_natif", CheminNatif),
                                 ("http_json", CheminHTTPJson)):
                    chemin = cls(nom)
                    ligne = {"chemin": nom, "taille_octets": taille,
                             "travailleurs": w}
                    try:
                        cycle, _ = chemin.demarrer(taille)
                        chauffe = repeter(cycle, w, max(w, args.quota // 4))
                        reps = []
                        if not (chauffe["erreurs"] or chauffe["bloques"]):
                            for _ in range(args.repetitions):
                                r = repeter(cycle, w, args.quota)
                                reps.append(r)
                                if r["bloques"] or r["erreurs"]:
                                    break
                        ok = (len(reps) == args.repetitions
                              and all(not r["erreurs"] and not r["bloques"]
                                      and r["cycles"] == args.quota for r in reps)
                              and chauffe["cycles"] == max(w, args.quota // 4))
                        ligne.update(resultat="OK" if ok else "ECHEC",
                                     echauffement=chauffe, repetitions=reps)
                        if ok:
                            ligne["cycles_s_median"] = statistics.median(
                                r["cycles_s"] for r in reps)
                        else:
                            echec = True
                    except Exception as exc:
                        ligne.update(resultat="ECHEC", motif=repr(exc))
                        echec = True
                    finally:
                        try:
                            chemin.arreter()
                        except Exception:
                            pass
                    sortie.write(json.dumps(ligne) + "\n")
                    sortie.flush()
                    print(nom, taille, w, ligne.get("resultat"),
                          ligne.get("cycles_s_median"), flush=True)
                    if any(r.get("bloques", 0) for r in
                           [ligne.get("echauffement", {})] + ligne.get("repetitions", [])):
                        return 1
    return int(echec)

if __name__ == "__main__":
    sys.exit(main())
