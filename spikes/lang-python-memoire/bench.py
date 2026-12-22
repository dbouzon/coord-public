# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Local LANG subset benchmark; timings include client and server in one process."""
import argparse
import concurrent.futures
import http.client
import json
import resource
import statistics
import threading
import time
import uuid
from datetime import datetime, timezone
from urllib.parse import quote

from coord_lang import Bus, empreinte, serve


def run(workers, size, count):
    bus = Bus(capacity=workers * count + 10)
    for w in range(workers):
        bus.inscrire(f"w{w}@local", f"secret-{w}")
    server = serve(bus)
    thread = threading.Thread(target=server.serve_forever, daemon=True)
    thread.start()
    clock = {}
    def begin():
        clock["wall"] = time.perf_counter()
        clock["cpu"] = time.process_time()
    start = threading.Barrier(workers, action=begin)

    def worker(w):
        address = f"w{w}@local"
        headers = {"Authorization": f"Bearer secret-{w}", "X-Coord-Lang-Version": "0.6",
                   "Content-Type": "application/json"}
        conn = http.client.HTTPConnection(*server.server_address, timeout=30)
        lat = []

        def request(method, path, body=None):
            conn.request(method, path, body, headers)
            r = conn.getresponse()
            data = r.read()
            if r.status not in (200, 202):
                raise RuntimeError(f"HTTP {r.status}: {data[:200]!r}")
            return data

        try:
            # Warm the connection with an empty mailbox request.
            conn.request("GET", "/v1/boite?adresse=" + quote(address), headers=headers)
            r = conn.getresponse()
            r.read()
            if r.status != 204:
                raise RuntimeError("boite initiale non vide")
            start.wait(timeout=30)
            for i in range(count):
                t = time.perf_counter_ns()
                p = dict(id=str(uuid.uuid4()), lang_version="0.6", tour=0,
                         depart=address, arrivee=address, intention="INFO",
                         horodatage=datetime.now(timezone.utc).isoformat(timespec="seconds").replace("+00:00", "Z"),
                         payload="a" * size)
                p["empreinte"] = empreinte(p)
                request("POST", "/v1/paquets", json.dumps(p, ensure_ascii=False).encode())
                livre = json.loads(request("GET", "/v1/boite?adresse=" + quote(address)))
                if livre["paquet"] != p:
                    raise RuntimeError("livraison incorrecte")
                request("POST", "/v1/paquets/" + p["id"] + "/ack?adresse=" + quote(address))
                lat.append((time.perf_counter_ns() - t) / 1e6)
            return lat
        finally:
            conn.close()

    try:
        with concurrent.futures.ThreadPoolExecutor(max_workers=workers) as pool:
            groups = list(pool.map(worker, range(workers)))
        elapsed = time.perf_counter() - clock["wall"]
        cpu = time.process_time() - clock["cpu"]
        lat = sorted(x for group in groups for x in group)
        return dict(workers=workers, size=size, exchanges=len(lat),
                    median_ms=round(statistics.median(lat), 3),
                    p95_ms=round(lat[min(len(lat)-1, int(len(lat)*0.95))], 3),
                    useful_MiB_s=round(len(lat)*size*2/elapsed/1048576, 3),
                    wall_s=round(elapsed, 3), cpu_s=round(cpu, 3),
                    process_peak_rss_KiB=resource.getrusage(resource.RUSAGE_SELF).ru_maxrss)
    finally:
        server.shutdown()
        server.server_close()
        thread.join()


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--count", type=int, default=20, help="échanges par travailleur")
    parser.add_argument("--workers", default="1,4,16,50")
    parser.add_argument("--sizes", default="64,512,4096,32768")
    parser.add_argument("--reps", type=int, default=3)
    args = parser.parse_args()
    if args.count < 1 or args.reps < 1:
        parser.error("count et reps doivent être positifs")
    for w in map(int, args.workers.split(",")):
        for size in map(int, args.sizes.split(",")):
            if w < 1 or size < 0:
                parser.error("grille invalide")
            for rep in range(1, args.reps + 1):
                print(json.dumps(dict(rep=rep, **run(w, size, args.count))), flush=True)
