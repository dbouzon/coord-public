# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Banc HTTP local. Chaque échange inclut signature, dépôt, boîte et ACK."""
import argparse
from concurrent.futures import ThreadPoolExecutor
import http.client
import json
import os
from pathlib import Path
import statistics
import subprocess
import sys
import tempfile
import threading
import time
from urllib.parse import quote

import coord_lang as c


def proc_stats(pid):
    try:
        # Champs après le nom entre parenthèses : état, ... utime/stime.
        stat = Path(f"/proc/{pid}/stat").read_text().rsplit(")", 1)[1].split()
        cpu = (int(stat[11]) + int(stat[12])) / os.sysconf("SC_CLK_TCK")
        status = Path(f"/proc/{pid}/status").read_text().splitlines()
        rss = next(int(s.split()[1]) * 1024 for s in status if s.startswith("VmRSS:"))
        return cpu, rss
    except (OSError, ValueError, StopIteration, IndexError):
        return None, None


def cellule(workers, taille, nombre):
    with tempfile.TemporaryDirectory() as d:
        dossier = Path(d)
        config, sessions = dossier / "config.json", dossier / "sessions.json"
        adresses = [f"w{i}@atelier" for i in range(workers)]
        config.write_text(json.dumps({"process": {"atelier": adresses},
                                      "jetons": [{"nom": f"w{i}", "departs": [a]}
                                                 for i, a in enumerate(adresses)]}))
        config.chmod(0o600)
        proc = subprocess.Popen([sys.executable, str(Path(c.__file__)), "--config", str(config),
                                 "--sessions-file", str(sessions), "--port", "0"],
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        try:
            ligne = proc.stdout.readline().strip()
            if not ligne.startswith("COORD_LANG_READY "):
                raise RuntimeError("démarrage impossible : " + proc.stderr.read())
            port = int(ligne.split()[-1])
            secrets = json.loads(sessions.read_text())
            def travail(i, iterations):
                adresse, secret = adresses[i], secrets[f"w{i}"]
                conn = http.client.HTTPConnection("127.0.0.1", port, timeout=30)
                mesures = []
                def requete(method, path, body=None):
                    conn.request(method, path, body=body, headers={
                        "Authorization": "Bearer " + secret, "X-Coord-Lang-Version": c.VERSION})
                    r = conn.getresponse()
                    data = r.read()
                    return r.status, data
                try:
                    for _ in range(iterations):
                        debut = time.perf_counter()
                        p = c.signer(dict(id=c.nouvel_id(), lang_version=c.VERSION, tour=0,
                            depart=adresse, arrivee=adresse, intention="INFO",
                            horodatage=c.maintenant_utc(), empreinte="", payload="x"*taille))
                        status, _ = requete("POST", "/v1/paquets", json.dumps(p).encode())
                        if status != 202:
                            raise RuntimeError(f"dépôt {status}")
                        status, data = requete("GET", "/v1/boite?adresse=" + quote(adresse))
                        if status != 200 or json.loads(data)["paquet"] != p:
                            raise RuntimeError(f"boîte {status}")
                        status, _ = requete("POST", f"/v1/paquets/{p['id']}/ack?adresse=" + quote(adresse))
                        if status != 200:
                            raise RuntimeError(f"ack {status}")
                        mesures.append((time.perf_counter()-debut)*1000)
                    return mesures
                finally:
                    conn.close()
            # Échauffement séparé, puis nouvel état logique pour la mesure.
            # L'échauffement est acquitté et utilise de nouveaux identifiants.
            with ThreadPoolExecutor(max_workers=workers) as pool:
                # Ne pas réutiliser le flux d'échauffement dans les mesures.
                # Chaque travailleur exécute ses échanges séquentiellement.
                list(pool.map(lambda i: travail(i, 1), range(workers)))
                stop = threading.Event()
                pics = []
                def surveiller():
                    while not stop.wait(0.01):
                        _, rss = proc_stats(proc.pid)
                        if rss is not None:
                            pics.append(rss)
                mon = threading.Thread(target=surveiller, daemon=True)
                mon.start()
                cpu0, _ = proc_stats(proc.pid)
                client0 = time.process_time()
                debut = time.perf_counter()
                try:
                    valeurs = [v for lot in pool.map(lambda i: travail(i, nombre), range(workers)) for v in lot]
                finally:
                    stop.set()
                    mon.join()
                duree = time.perf_counter() - debut
                client = time.process_time() - client0
                cpu1, rss = proc_stats(proc.pid)
            valeurs.sort()
            return dict(workers=workers, octets=taille, echanges=len(valeurs), secondes=duree,
                        echanges_s=len(valeurs)/duree, debit_utile_octets_s=2*taille*len(valeurs)/duree,
                        mediane_ms=statistics.median(valeurs),
                        p95_ms=valeurs[min(len(valeurs)-1, int(0.95*len(valeurs)))],
                        cpu_client_s=client, cpu_serveur_s=None if cpu0 is None or cpu1 is None else cpu1-cpu0,
                        rss_pic_octets=max(pics+[rss or 0]), erreurs=0)
        finally:
            proc.terminate()
            try:
                proc.communicate(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.communicate()


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--workers", default="1,4,16,50")
    p.add_argument("--tailles", default="64,512,4096,32768")
    p.add_argument("--nombre", type=int, default=20, help="échanges par travailleur")
    p.add_argument("--repetitions", type=int, default=3)
    a = p.parse_args()
    if a.nombre < 1 or a.repetitions < 1:
        p.error("valeurs positives requises")
    for workers in map(int, a.workers.split(",")):
        for taille in map(int, a.tailles.split(",")):
            if not 1 <= workers <= 1000 or not 0 <= taille <= 65536:
                p.error("grille hors bornes")
            for rep in range(a.repetitions):
                print(json.dumps(dict(cellule(workers, taille, a.nombre), repetition=rep)), flush=True)


if __name__ == "__main__":
    main()
