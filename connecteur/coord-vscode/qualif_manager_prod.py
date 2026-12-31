#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Qualification coord-vscode contre le Manager de PRODUCTION (lot 5, #292/#294).

Lance le vrai binaire cmd/coord-manager en loopback avec
COORD_MISSION_VSCODE_EXECUTION=simulee (autorisation explicite du pilote,
moteur déterministe sans LLM ni réseau) et qualifie l'API mission-vscode :
définition scellée, création RÉELLE du livrable conforme au schéma de sortie,
consultation d'état, refus 400/401/404, 503 sans autorisation d'exécution,
relecture après redémarrage (jobs en mémoire : limite documentée).

Usage : qualif_manager_prod.py [binaire-coord-manager]
"""
import json
import os
import re
import subprocess
import sys
import time
import urllib.error
import urllib.request

PASS, FAIL = [], []


def check(name, cond, detail=""):
    (PASS if cond else FAIL).append(name)
    print(f"[{'PASS' if cond else 'FAIL'}] {name}" + (f" - {detail}" if detail and not cond else ""), flush=True)


def lancer(binaire, port, execution_simulee=True):
    env = dict(os.environ)
    if execution_simulee:
        env["COORD_MISSION_VSCODE_EXECUTION"] = "simulee"
    else:
        env.pop("COORD_MISSION_VSCODE_EXECUTION", None)
    p = subprocess.Popen([binaire, "-addr", f"127.0.0.1:{port}"], env=env,
                         stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
    limite = time.monotonic() + 15
    tampon = ""
    while time.monotonic() < limite:
        if p.poll() is not None:
            raise RuntimeError("Manager arrêté au démarrage")
        tampon += p.stdout.readline()
        m = re.search(r"Jeton local de session : ([0-9a-f]{64})", tampon)
        if m:
            return p, m.group(1)
    raise RuntimeError("démarrage Manager expiré")


def api(port, token, method, path, body=None):
    req = urllib.request.Request(f"http://127.0.0.1:{port}{path}", method=method,
                                 data=json.dumps(body).encode() if body is not None else None,
                                 headers={"Content-Type": "application/json",
                                          "X-Coord-Manager-Token": token or ""})
    try:
        with urllib.request.urlopen(req, timeout=5) as r:
            return r.status, json.load(r)
    except urllib.error.HTTPError as e:
        try:
            return e.code, json.load(e)
        except Exception:
            return e.code, {}


def main():
    binaire = sys.argv[1] if len(sys.argv) > 1 else "/tmp/coord-manager"
    port = 18790
    proc, token = lancer(binaire, port, execution_simulee=True)
    base = "/api/missions/mission-vscode"
    try:
        st, defi = api(port, token, "GET", base)
        check("prod: définition scellée servie", st == 200 and defi.get("definition", {}).get("id") == "mission-vscode"
              and defi.get("definition", {}).get("version") == "1.0.0")
        check("prod: exécution simulée autorisée", defi.get("execution_disponible") is True)

        st, _ = api(port, token, "POST", base, {"type": "autre", "tache": "x"})
        check("prod: type invalide -> 400 PARAMETRES_INVALIDES", st == 400 and _ .get("error") == "PARAMETRES_INVALIDES")
        st, _ = api(port, token, "POST", base, {"type": "mission-vscode", "tache": "  "})
        check("prod: tache vide -> 400", st == 400)
        st, _ = api(port, token, "POST", base, {"type": "mission-vscode", "tache": "x", "chemin": "/etc"})
        check("prod: champ inconnu -> 400 (DisallowUnknownFields)", st == 400)
        st, _ = api(port, "", "GET", base)
        check("prod: sans jeton -> 401", st == 401)

        st, rep = api(port, token, "POST", base, {"type": "mission-vscode", "tache": "qualif production livrable"})
        check("prod: création réelle -> 202 TERMINEE", st == 202 and rep.get("etat") == "TERMINEE" and rep.get("id"))
        job_id = rep.get("id", "")

        st, job = api(port, token, "GET", f"{base}/{job_id}")
        res = job.get("resultat") or {}
        check("prod: livrable présent et conforme au schéma scellé",
              st == 200 and job.get("etat") == "TERMINEE"
              and res.get("mission_id") == job_id and isinstance(res.get("rapport"), str)
              and isinstance(res.get("trace"), str) and isinstance(res.get("fin"), str))
        check("prod: livrable déterministe sans LLM (rapport explicite)",
              "aucun appel LLM" in (res.get("rapport") or ""))

        st, _ = api(port, token, "GET", f"{base}/inconnu")
        check("prod: job inconnu -> 404", st == 404)
    finally:
        proc.terminate()
        try:
            proc.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc.kill()

    # Sans autorisation d'exécution : 503 EXECUTION_NON_CONFIGUREE.
    proc2, token2 = lancer(binaire, port + 1, execution_simulee=False)
    try:
        st, rep = api(port + 1, token2, "GET", base)
        check("prod: sans autorisation, exécution non disponible", st == 200 and rep.get("execution_disponible") is False)
        st, rep = api(port + 1, token2, "POST", base, {"type": "mission-vscode", "tache": "x"})
        check("prod: sans autorisation -> 503 EXECUTION_NON_CONFIGUREE",
              st == 503 and rep.get("error") == "EXECUTION_NON_CONFIGUREE")
    finally:
        proc2.terminate()
        try:
            proc2.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc2.kill()

    # Redémarrage : les jobs restent en mémoire (limite documentée, plan point 5).
    proc3, token3 = lancer(binaire, port + 2, execution_simulee=True)
    try:
        st, _ = api(port + 2, token3, "GET", f"{base}/{job_id}")
        check("prod: après redémarrage, job en mémoire seulement -> 404 (limite documentée)", st == 404)
    finally:
        proc3.terminate()
        try:
            proc3.wait(timeout=5)
        except subprocess.TimeoutExpired:
            proc3.kill()

    print(f"\n{len(PASS)} PASS, {len(FAIL)} FAIL")
    return 1 if FAIL else 0


if __name__ == "__main__":
    sys.exit(main())
