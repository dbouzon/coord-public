# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0

"""Oracle limité au contrat de paquets JSON v0.6. Le moteur Rail ne les implémente pas."""
import hashlib
import json
from pathlib import Path
import re
import unittest
from test_vectors_jcs import canonical

ROOT = Path(__file__).resolve().parents[1] / "schemas/vectors"


def packet_result(p):
    if (not re.fullmatch(r"[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}", p["id"])
        or p["lang_version"] not in ("0.6", "0.7") or p["tour"] < 0
        or not re.fullmatch(r"[a-z0-9_-]{1,64}@[a-z0-9_-]{1,64}", p["depart"])
        or not re.fullmatch(r"(?:[a-z0-9_-]{1,64}@)?[a-z0-9_-]{1,64}", p["arrivee"])
        or not re.fullmatch(r"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\dZ", p["horodatage"])):
        return "FORMAT_INVALIDE"
    if p["intention"] not in ("CONTRIBUTION", "VERDICT", "DEMANDE", "INFO", "ECHEC_TECHNIQUE", "GOUVERNANCE"):
        return "INTENTION_INCONNUE"
    if not p["empreinte"].startswith("sha256-jcs:"):
        return "EMPREINTE_ALGO_INCONNU"
    arr = [p[k] for k in ("id", "tour", "depart", "arrivee", "intention")]
    arr.append(p["payload"].replace("\r\n", "\n"))
    expected = "sha256-jcs:" + hashlib.sha256(canonical(arr).encode()).hexdigest()
    return "OK" if p["empreinte"] == expected else "EMPREINTE_INVALIDE"


def strict_json(s):
    def pairs(items):
        d = {}
        for k, v in items:
            if k in d:
                raise ValueError("duplicate key")
            d[k] = v
        return d
    try:
        return isinstance(json.loads(s, object_pairs_hook=pairs), dict)
    except ValueError:
        return False


class TestLangVectors(unittest.TestCase):
    def test_packets(self):
        for c in json.loads((ROOT / "coordlang-v1.json").read_text())["cas"]:
            with self.subTest(id=c["id"]):
                self.assertEqual(packet_result(c["entree"]), c["sortie_attendue"])

    def test_json(self):
        for c in json.loads((ROOT / "coordlang-json-v1.json").read_text())["cas"]:
            with self.subTest(id=c["id"]):
                self.assertEqual(strict_json(c["entree"]), c["sortie_attendue"])
