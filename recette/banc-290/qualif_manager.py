#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Qualifie le transport du vrai Manager, avec un binaire coord-manager fourni."""
import base64
import json
import os
from pathlib import Path
import re
import secrets
import selectors
import subprocess
import sys
import tempfile
import time
import urllib.request


def ecrire_prive(path, contenu):
    fd = os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600)
    with os.fdopen(fd, "w") as f:
        json.dump(contenu, f)


def lancer(binaire, cfg, db, port):
    env = dict(os.environ, COORD_LINEAR_TRANSPORT_CONFIG=str(cfg),
               COORD_MISSION_LINEAR_DB=str(db), COORD_MISSION_LINEAR_EXECUTION="simulee")
    return subprocess.Popen([binaire, "-addr", "127.0.0.1:" + str(port)], env=env,
                            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)


def jeton_manager(proc, timeout=15):
    limite = time.monotonic() + timeout
    tampon = b""
    with selectors.DefaultSelector() as sel:
        sel.register(proc.stdout, selectors.EVENT_READ)
        while time.monotonic() < limite:
            if proc.poll() is not None:
                raise RuntimeError("Manager arrêté au démarrage")
            if sel.select(max(0, limite - time.monotonic())):
                tampon += os.read(proc.stdout.fileno(), 4096)
                m = re.search(rb"Jeton local de session : ([0-9a-f]{64})", tampon)
                if m:
                    return m.group(1).decode("ascii")
    raise RuntimeError("Démarrage Manager expiré")


def api(port, token, path, body):
    req = urllib.request.Request("http://127.0.0.1:%s/api/missions/mission-linear%s" % (port, path),
                                 data=json.dumps(body).encode(), method="POST",
                                 headers={"Content-Type": "application/json", "X-Coord-Manager-Token": token})
    with urllib.request.urlopen(req, timeout=5) as r:
        return json.load(r)


def main():
    if len(sys.argv) != 3:
        print("Usage : qualif_manager.py /chemin/coord-manager port-http-libre", file=sys.stderr)
        return 2
    binaire, port = os.path.abspath(sys.argv[1]), int(sys.argv[2])
    racine = Path(__file__).resolve().parents[2]
    machine, jeton = "coord-linear-client", secrets.token_bytes(32)
    with tempfile.TemporaryDirectory(prefix="coord-linear-") as tmp:
        tmp = Path(tmp)
        jetons, cfg = tmp / "jetons.json", tmp / "transport.json"
        ecrire_prive(jetons, {machine: base64.b64encode(jeton).decode()})
        ecrire_prive(cfg, {"machine": machine, "jetons": str(jetons), "bus_db": str(tmp / "bus.sqlite")})
        proc = None
        try:
            proc = lancer(binaire, cfg, tmp / "manager.sqlite", port)
            token = jeton_manager(proc)
            api(port, token, "/instances", {"id": "instance-test", "type": "mission-linear", "version": "1.0.0"})
            api(port, token, "/association", {"connecteur": "coord-linear", "instance_id": "instance-test",
                                              "type": "mission-linear", "version": "1.0.0"})
            def phase(n):
                subprocess.run([sys.executable, str(racine / "recette/banc-290/qualif_290.py"),
                                machine, jeton.hex(), str(tmp / "bus.sqlite"), n], cwd=racine, check=True)
            phase("phase1")
            proc.kill()
            proc.wait()
            proc = lancer(binaire, cfg, tmp / "manager.sqlite", port)
            jeton_manager(proc)
            phase("phase2")
        finally:
            if proc is not None and proc.poll() is None:
                proc.terminate()
                try:
                    proc.wait(timeout=5)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()
    return 0


if __name__ == "__main__":
    sys.exit(main())
