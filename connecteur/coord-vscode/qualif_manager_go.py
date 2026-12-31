#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Qualification du transport contre l'adaptateur et le registre Go.

Le harnais valide la définition scellée et utilise un service de mission
simulé. Il ne lance pas le service HTTP du Manager de production.
"""
import base64
import json
import os
import subprocess
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import coord_vscode as cv

PASS, FAIL = [], []


def check(name, cond):
    (PASS if cond else FAIL).append(name)
    print(f"[{'PASS' if cond else 'FAIL'}] {name}", flush=True)


def main():
    binaire = sys.argv[1] if len(sys.argv) > 1 else "/tmp/harnais-vscode"
    with tempfile.TemporaryDirectory() as dossier:
        audit = os.path.join(dossier, "audit")
        env = dict(os.environ, COORD_VSCODE_HARNAIS_AUDIT=audit)
        proc = subprocess.Popen([binaire], stdout=subprocess.PIPE,
                                stderr=subprocess.DEVNULL, text=True, env=env)
        m = None
        try:
            info = json.loads(proc.stdout.readline())
            config = {
                "jeton": base64.b64decode(info["jeton_base64"], validate=True),
                "host": "127.0.0.1", "port": info["port_coordinatrice"],
                "machine": info["machine"], "stockage": dossier,
                "cible": "coordinatrice@systeme",
            }
            m = cv.ClientManager(config)
            req = "123e4567-e89b-42d3-a456-426614174000"
            res = m.ouvrir(req, "qualifier le connecteur contre le registre Go")
            check("open SUCCEEDED", res.get("status") == "SUCCEEDED")
            mission_id = (res.get("result") or {}).get("mission_id", "")
            check("identifiant du service de banc", mission_id.startswith("M-VSCODE-"))
            check("état corrélé", m.etat_distant(req) == {"request_id": req, "statut": "SUCCEEDED"})
            res2 = m.ouvrir(req, "qualifier le connecteur contre le registre Go")
            check("doublon identique", res2.get("result") == res.get("result"))

            try:
                m.ouvrir(req, "contenu différent")
                check("conflit REQUEST_CONFLICT", False)
            except cv.Refus as exc:
                check("conflit REQUEST_CONFLICT", exc.code == "REQUEST_CONFLICT")

            inconnu = "123e4567-e89b-42d3-a456-4266141740ff"
            check("état inconnu", m.etat_distant(inconnu).get("statut") == "UNKNOWN")
            try:
                m.ouvrir("123e4567-e89b-42d3-a456-4266141740aa", "   ")
                check("paramètres invalides PARAMS_INVALIDES", False)
            except cv.Refus as exc:
                check("paramètres invalides PARAMS_INVALIDES", exc.code == "PARAMS_INVALIDES")

            # Lire le reçu puis perdre la trame résultat réelle au niveau du
            # transport. Le serveur a terminé son exécution avant cette perte.
            coupe = "123e4567-e89b-42d3-a456-426614174001"
            lire_trame = cv.coord_net.lire_trame
            nombre = 0

            def perdre_trame(*args, **kwargs):
                nonlocal nombre
                trame = lire_trame(*args, **kwargs)
                nombre += 1
                if nombre == 2:
                    raise OSError("trame résultat perdue")
                return trame

            cv.coord_net.lire_trame = perdre_trame
            try:
                cv.traiter_open({"request_id": coupe, "tache": "coupure"}, config, m)
                check("coupure signalée incertaine", False)
            except cv.Refus as exc:
                check("coupure signalée incertaine", exc.code == "REMISE_INCERTAINE")
            finally:
                cv.coord_net.lire_trame = lire_trame
                m.fermer()
            etat = cv.traiter_state({"request_id": coupe}, config, m)
            check("reprise par état distant", etat.get("statut") == "SUCCEEDED"
                  and etat.get("local") == "incertain")
            with open(audit, encoding="utf-8") as f:
                appels = f.read().splitlines()
            check("une seule exécution du service après coupure", appels.count(coupe) == 1)
            check("doublon sans seconde exécution", appels.count(req) == 1)
        finally:
            if m is not None:
                m.fermer()
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
    print(f"{len(PASS)} PASS, {len(FAIL)} FAIL")
    return 1 if FAIL else 0


if __name__ == "__main__":
    sys.exit(main())
