#!/usr/bin/env python3
"""Banc d'integration coord-rail x coord-net (M-COORD-RAIL-NET-BANC-01, issue #67).

Etape Python du banc : execute des dialogues rail reels avec le moteur de
reference (fichier unique v1.2.2), en extrait les trames canoniques (charge
utile wire + en-tete + CRC) et les ecrit dans vecteurs_rail_net.json pour
l'etape Go (codec RAIL CNET v2, go/internal/coordrail).

Dialogue "nominal" : REQ -> ANS -> INFO -> END (spec II.10).
Dialogue "mission" (relecture IA partenaire) : REQ VIA -> PATCH x2 appliques
-> ANS ; il combine les correctifs v1.2.2 (VIA preserve, PATCH chaines,
cloture REQ sur ANS) et sert de vecteur au test de retransmission Go.

Chaque vecteur est verifie en reprise locale : le dialogue rejoue entierement
dans un moteur neuf doit attribuer les memes numeros et reproduire les memes
en-tetes (les PATCH etant reappliques).

Usage : PYTHONPATH=coord-rail python3 coord-rail/banc/banc_rail_net.py [sortie]
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from coord_rail11 import mk_session

SESSION_ID = bytes.fromhex(
    "00112233445566778899aabbccddeeff")   # 16 octets, fixture du banc

DIALOGUES = {
    "nominal": [
        ("req", "llm-1", "REQ PLAN\nsecure the API\n.\n"),
        ("ans", "llm-2", "ANS #1 ACK\nenable mTLS\n.\n"),
        ("info", "llm-1", "INFO #1 ETAT\nmTLS active\n.\n"),
        ("end", "llm-2", "END\n.\n"),
    ],
    "mission": [
        ("req_via", "llm-1",
         "REQ #1 VIA PLAN\nligne1\nligne2\nligne3\n.\n"),
        ("patch1", "llm-1", "PATCH #1\n2= alpha\n.\n"),
        ("patch2", "llm-1", "PATCH #2\n3= beta\n.\n"),
        ("ans", "llm-2", "ANS #3 ACK\nreponse\n.\n"),
    ],
}


def jouer(dialogue, verifier=False):
    """Joue un dialogue ; retourne [(nom, acteur, brut, entete)].
    verifier=True : rejoue dans un moteur neuf, en-tetes identiques requis."""
    s = mk_session()
    resultats = []
    for i, (nom, acteur, brut) in enumerate(dialogue):
        evs = s.receive_turn(acteur, brut, fin_tour=True, message_id=i + 1)
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        if len(frames) != 1:
            raise SystemExit("banc : tour rejete: %r" % brut)
        fr = frames[0]
        if nom.startswith("patch"):
            s.apply_patch(fr)   # application effective (relecture IA)
        resultats.append((nom, acteur, brut, fr.header()))
    if verifier:
        ref = jouer(dialogue, verifier=False)
        for (n1, a1, b1, t1), (n2, a2, b2, t2) in zip(resultats, ref):
            if (n1, a1, b1, t1) != (n2, a2, b2, t2):
                raise SystemExit(
                    "banc : reprise locale KO pour %s: %s != %s"
                    % (n1, t1, t2))
    return resultats


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(
        os.path.dirname(os.path.abspath(__file__)), "vecteurs_rail_net.json")
    vecteurs = []
    seq = 1
    for dlg, tours in DIALOGUES.items():
        for nom, acteur, brut, entete in jouer(tours, verifier=True):
            vecteurs.append({
                "dialogue": dlg,
                "nom": nom,
                "acteur": acteur,
                "sequence": seq,
                "message_id": 0xA1B2C3D4E5F60000 + seq,
                "entete_rail": entete,
                "charge_hex": brut.encode("utf-8").hex(),
            })
            seq += 1
    doc = {
        "mission": "M-COORD-RAIL-NET-BANC-01",
        "session_id_hex": SESSION_ID.hex(),
        "profil_tcc": 2,
        "source_id": 1,
        "dest_id": 2,
        "format": 1,
        "opcode_trame": 1,
        "opcode_recu": 4,
        "opcode_refus": 6,
        "vecteurs": vecteurs,
    }
    with open(out, "w", encoding="utf-8") as f:
        json.dump(doc, f, indent=1, ensure_ascii=True)
    print("banc python OK : %d vecteurs -> %s" % (len(vecteurs), out))


if __name__ == "__main__":
    main()