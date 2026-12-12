#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Lanceur de concordance CLRC/6 (lot P7, mission M-COORD-LANG-GEL-01).

Rejoue les vecteurs machine-readable du banc codec
(recette/clrc6/vecteurs_codec.json) contre le codec Python de reference
(clrc6.py). Le codec Go rejoue les MEMES vecteurs (vecteurs_test.go) :
la concordance Go <-> Python est exigee a 100 %. Ce lanceur est un
adaptateur de REFERENCE : sa seule responsabilite est l'appel du codec ;
il ne reimplemente RIEN du protocole.

Usage : python3 runner_concordance.py [vecteurs.json]
Sortie : une ligne [OK]/[KO] par vecteur, bilan, exit 0 ssi aucun KO.
"""
import io
import json
import os
import sys

RACINE = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, RACINE)
import clrc6


def _hex(s):
    return bytes.fromhex(s.replace(" ", ""))


def rejouer(v):
    """Rejoue un vecteur contre le codec Python. Retourne (ok, detail)."""
    op = v.get("operation")
    try:
        if op == "opcode":
            clrc6.decoder_opcode(v["octet"])
            attendu = v.get("attendu")
            if attendu is not None and clrc6.nom_opcode(v["octet"]) != attendu:
                return False, "nom %s attendu %s" % (clrc6.nom_opcode(v["octet"]), attendu)
            return True, ""
        if op == "frame_enc":
            if "corps_hex" in v:
                corps = _hex(v["corps_hex"])
            else:
                corps = b"x" * v["corps_hex_pad"]
            trame = clrc6.ecrire_trame(v["opcode"], corps)
            if "attendu_hex" in v and trame != _hex(v["attendu_hex"]):
                return False, "trame %s attendu %s" % (trame.hex(), v["attendu_hex"])
            if "attendu_prefix_hex" in v:
                prefix = _hex(v["attendu_prefix_hex"])
                if not trame.startswith(prefix) or len(trame) != len(corps) + 4:
                    return False, "prefix %s" % trame[:8].hex()
            return True, ""
        if op == "frame_dec":
            t = clrc6.lire_trame(io.BytesIO(_hex(v["octets_hex"])))
            a = v["attendu"]
            if t["opcode"] != a["opcode"] or t["hb"] != a["hb"]:
                return False, "trame inattendue"
            if "corps_hex" in a and t["corps"] != _hex(a["corps_hex"]):
                return False, "corps %s" % t["corps"].hex()
            return True, ""
        if op == "enveloppe":
            e = clrc6.decoder_enveloppe(v["corps"].encode("utf-8"), v["distant"])
            for cle, attendu in (v.get("attendu_champs") or {}).items():
                if e.get(cle) != attendu:
                    return False, "champ %s=%r attendu %r" % (cle, e.get(cle), attendu)
            return True, ""
        if op == "payload":
            clrc6.valider_payload(v["opcode"], v["corps"].encode("utf-8"))
            return True, ""
        return False, "operation inconnue: " + str(op)
    except clrc6.Rejet as r:
        attendu = v.get("attendu_erreur")
        if attendu is None:
            return False, "rejet inattendu " + r.code
        if r.code != attendu:
            return False, "rejet %s attendu %s" % (r.code, attendu)
        return True, ""
    except Exception as exc:  # jamais un OK : fail-closed
        return False, "exception: %r" % (exc,)


def main():
    chemin = sys.argv[1] if len(sys.argv) > 1 else os.path.join(
        RACINE, "recette", "clrc6", "vecteurs_codec.json")
    with open(chemin, "r", encoding="utf-8") as f:
        banc = json.load(f)
    ok_total = 0
    for v in banc["vecteurs"]:
        ok, detail = rejouer(v)
        if ok:
            ok_total += 1
            print("[OK]  " + v["nom"])
        else:
            print("[KO]  " + v["nom"] + " : " + detail)
    total = len(banc["vecteurs"])
    print("Bilan : %d/%d vecteurs conformes" % (ok_total, total))
    if ok_total != total:
        sys.exit(1)


if __name__ == "__main__":
    main()