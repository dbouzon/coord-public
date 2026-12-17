# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0

"""Rejeu du codec TCC Python sur le profil LANG partagé avec le SDK."""
import json
from pathlib import Path
import unittest
import coord_rail11_stack as tcc

PATH = Path(__file__).resolve().parents[1] / "schemas/vectors/coordrail-v1.json"


class TestTCCVectors(unittest.TestCase):
    def test_sequence(self):
        consumed = set()
        for c in json.loads(PATH.read_text())["cas"]:
            with self.subTest(id=c["id"]):
                v = c["entree"]
                sid = bytes.fromhex(v["session_hex"])
                f = tcc.build_frame(tcc.PROFILE_LANG, v["opcode"], v["sequence"],
                                    int(v["message_id_hex"], 16), sid, v["source"],
                                    v["destination"], v["format"], v["payload"].encode())
                self.assertEqual(f.wire().hex(), c["sortie_attendue"])
                try:
                    parsed = tcc.parse_frame(bytes.fromhex(c["sortie_attendue"]), sid, consumed)
                    result = "OK"
                    self.assertEqual(parsed.payload, v["payload"].encode())
                except tcc.TccError as exc:
                    result = exc.code
                self.assertEqual(result, c["reception_python"])
