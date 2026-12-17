# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0

"""Oracle de test du sous-ensemble COORD de JCS, indépendant du code Go."""
import json
from pathlib import Path
import math
import unittest

VECTORS = Path(__file__).resolve().parents[1] / "schemas/vectors/jcs-v1.json"


def canonical(value):
    if value is None or isinstance(value, (str, bool)):
        return json.dumps(value, ensure_ascii=False, separators=(",", ":"))
    if isinstance(value, (int, float)):
        if not math.isfinite(value) or int(value) != value or abs(value) > 2**53:
            raise ValueError("nombre hors sous-ensemble COORD")
        return str(int(value))
    if isinstance(value, list):
        return "[" + ",".join(map(canonical, value)) + "]"
    if isinstance(value, dict):
        keys = sorted(value, key=lambda k: k.encode("utf-16-be"))
        return "{" + ",".join(canonical(k) + ":" + canonical(value[k]) for k in keys) + "}"
    raise ValueError("type inconnu")


class TestJCSVectors(unittest.TestCase):
    def test_vectors(self):
        for case in json.loads(VECTORS.read_text(encoding="utf-8"))["cas"]:
            with self.subTest(id=case["id"]):
                if case["sortie_attendue"] is None:
                    with self.assertRaises(ValueError):
                        canonical(case["entree"])
                else:
                    self.assertEqual(canonical(case["entree"]).encode(), case["sortie_attendue"].encode())
