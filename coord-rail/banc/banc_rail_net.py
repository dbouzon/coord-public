#!/usr/bin/env python3
"""Banc d'integration coord-rail x coord-net (M-COORD-RAIL-NET-BANC-01, issue #67).

Etape Python du banc : execute un dialogue rail reel avec le moteur de
reference (fichier unique v1.2.2), en extrait les trames canoniques
(charge utile wire + en-tete + CRC) et les ecrit dans vecteurs_rail_net.json
pour l'etape Go (codec RAIL CNET v2, go/internal/coordrail).

Le banc valide egalement chaque vecteur en reprise locale : la trame
envoyee sur le rail reseau doit rester une trame rail valide, acceptee
par un moteur neuf avec le meme numero d'attribution.

Usage : python3 banc_rail_net.py [fichier-sortie]
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from coord_rail11 import mk_session

SESSION_ID = bytes.fromhex(
    "00112233445566778899aabbccddeeff")   # 16 octets, fixture du banc

# Dialogue canonique : REQ -> ANS -> INFO -> END (spec II.10, moteur v1.1)
TOURS = [
    ("req", "llm-1",
     "REQ PLAN\nsecure the API\n.\n"),
    ("ans", "llm-2",
     "ANS #1 ACK\nenable mTLS\n.\n"),
    ("info", "llm-1",
     "INFO #1 ETAT\nmTLS active\n.\n"),
    ("end", "llm-2",
     "END\n.\n"),
]


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(
        os.path.dirname(os.path.abspath(__file__)), "vecteurs_rail_net.json")
    s = mk_session()
    vecteurs = []
    mid = 1
    for nom, acteur, brut in TOURS:
        evs = s.receive_turn(acteur, brut, fin_tour=True, message_id=mid)
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        if len(frames) != 1:
            raise SystemExit("banc : tour rejete: %r" % brut)
        fr = frames[0]
        # reprise locale : le dialogue rejoue entierement dans un moteur neuf
        # doit attribuer les memes numeros et reproduire les memes en-tetes
        verif = mk_session()
        tete = []
        for _i, (_n, _a, _b) in enumerate(TOURS[:TOURS.index((nom, acteur, brut)) + 1]):
            _evs = verif.receive_turn(_a, _b, fin_tour=True,
                                      message_id=_i + 1)
            _fr = [e["frame"] for e in _evs if e["type"] == "frame"]
            tete.append(_fr[0].header() if _fr else None)
        if tete[-1] != fr.header():
            raise SystemExit("banc : reprise locale KO pour %s: %s != %s" % (nom, tete[-1], fr.header()))
        vecteurs.append({
            "nom": nom,
            "acteur": acteur,
            "sequence": mid,
            "message_id": 0xA1B2C3D4E5F60000 + mid,
            "entete_rail": fr.header(),
            "charge_hex": brut.encode("utf-8").hex(),
        })
        mid += 1
    doc = {
        "mission": "M-COORD-RAIL-NET-BANC-01",
        "session_id_hex": SESSION_ID.hex(),
        "profil_tcc": 2,
        "source_id": 1,
        "dest_id": 2,
        "format": 1,
        "opcode_trame": 1,
        "opcode_recu": 4,
        "vecteurs": vecteurs,
    }
    with open(out, "w", encoding="utf-8") as f:
        json.dump(doc, f, indent=1, ensure_ascii=True)
    print("banc python OK : %d vecteurs -> %s" % (len(vecteurs), out))


if __name__ == "__main__":
    main()