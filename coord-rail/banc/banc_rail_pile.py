#!/usr/bin/env python3
"""Banc de la pile rail x net x lang (M-COORD-BANC-PILE-01, spec v0.3 figee).

Etape Python du banc : produit les 17 vecteurs des 7 scenarios P1-P7.

Raccordement A (profil LANG, session negociee) : paquets Lang CONTRIBUTION
avec id, tour, depart, arrivee, intention, horodatage, payload fixes. Les
empreintes JCS sont calculees par le code Go reel (coordlang.EmpreinteJCS)
au rejouage : le banc ne duplique jamais la crypto.

Raccordement B (profil RAIL, TCP direct) : dialogue mission REQ VIA ->
PATCH x2 -> ANS joue avec le moteur de reference (coord_rail11.py v1.2.2),
reprise locale verifiee (meme numeros, memes en-tetes).

Determinisme : toutes les valeurs sont fixes ; le JSON est ecrit en ASCII
avec cles ordonnees ; deux executions successives produisent des octets
identiques (controle de fraicheur du banc).

Usage : PYTHONPATH=coord-rail python3 coord-rail/banc/banc_rail_pile.py [sortie]
"""

import json
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from coord_rail11 import mk_session

SESSION_ID = bytes.fromhex(
    "00112233445566778899aabbccddeeff")   # 16 octets, fixture du banc

MISSION = "M-COORD-BANC-PILE-01"

DIALOGUE_MISSION = [
    ("req_via", "llm-1",
     "REQ #1 VIA PLAN\nligne1\nligne2\nligne3\n.\n"),
    ("patch1", "llm-1", "PATCH #1\n2= alpha\n.\n"),
    ("patch2", "llm-1", "PATCH #2\n3= beta\n.\n"),
    ("ans", "llm-2", "ANS #3 ACK\nreponse\n.\n"),
]


def jouer(dialogue):
    """Joue le dialogue mission ; retourne [(nom, acteur, brut, entete)].
    Reprise locale : rejoue dans un moteur neuf, en-tetes identiques requis."""
    s = mk_session()
    resultats = []
    for i, (nom, acteur, brut) in enumerate(dialogue):
        evs = s.receive_turn(acteur, brut, fin_tour=True, message_id=i + 1)
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        if len(frames) != 1:
            raise SystemExit("banc : tour rejete: %r" % brut)
        fr = frames[0]
        if nom.startswith("patch"):
            s.apply_patch(fr)
        resultats.append((nom, acteur, brut, fr.header()))
    ref = list(resultats)
    s2 = mk_session()
    for i, (nom, acteur, brut) in enumerate(dialogue):
        evs = s2.receive_turn(acteur, brut, fin_tour=True, message_id=i + 1)
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        fr = frames[0]
        if nom.startswith("patch"):
            s2.apply_patch(fr)
        if fr.header() != ref[i][3]:
            raise SystemExit(
                "banc : reprise locale KO pour %s: %s != %s"
                % (nom, fr.header(), ref[i][3]))
    return resultats


def paquet_lang(nom, pid, tour, intention, payload):
    """Champs du paquet Lang ; l'empreinte est calculee par le code Go reel."""
    return {
        "nom": nom,
        "id": pid,
        "tour": tour,
        "depart": "llm-1@banc",
        "arrivee": "coordinatrice@banc",
        "intention": intention,
        "lang_version": "0.6",
        "horodatage": "2026-12-19T12:00:00Z",
        "payload": payload,
        "empreinte_calculee_par": "go",
        "attendu": {"status": "ACCEPTED", "code": "OK"},
    }


def main():
    out = sys.argv[1] if len(sys.argv) > 1 else os.path.join(
        os.path.dirname(os.path.abspath(__file__)), "vecteurs_rail_pile.json")

    # P1 : raccordement A nominal (1 vecteur)
    paquets = [
        paquet_lang("a_nominal", "0a1b2c3d-4e5f-4a6b-8c9d-000000000001", 0,
                    "CONTRIBUTION",
                    '{"objet":"banc-pile","contenu":"vecteur P1 nominal"}'),
        # P6 : retransmission de l'admission (1 vecteur, id distinct)
        paquet_lang("a_retransmission", "0a1b2c3d-4e5f-4a6b-8c9d-000000000006", 0,
                    "CONTRIBUTION",
                    '{"objet":"banc-pile","contenu":"vecteur P6 retransmission"}'),
    ]

    # P2 : raccordement B, dialogue mission (1 vecteur, 4 trames)
    trames = []
    seq = 1
    for nom, acteur, brut, entete in jouer(DIALOGUE_MISSION):
        trames.append({
            "nom": nom,
            "acteur": acteur,
            "sequence": seq,
            "message_id": 0xC1B2C3D4E5F60000 + seq,
            "entete_rail": entete,
            "charge_hex": brut.encode("utf-8").hex(),
        })
        seq += 1

    # P3 : isolation fail-closed entre profils (3 vecteurs)
    isolation = [
        {"nom": "rail_vers_lang", "cas": "trame profil RAIL 0x02 presentee au lecteur LANG",
         "attendu": "refus"},
        {"nom": "lang_vers_rail", "cas": "trame profil LANG 0x01 presentee au lecteur RAIL",
         "attendu": "refus"},
        {"nom": "opcode_hors_espace", "cas": "opcode 0x07 hors espace RAIL",
         "attendu": "refus"},
    ]

    # P4 : paquets Lang JSON invalides (3 vecteurs)
    lang_invalides = [
        {"nom": "cle_dupliquee",
         "payload_hex": ('{"id":"x","id":"y","lang_version":"0.7","tour":0,'
                         '"depart":"a@b","arrivee":"c@d","intention":"CONTRIBUTION",'
                         '"horodatage":"2026-12-19T12:00:00Z","empreinte":"z",'
                         '"payload":"p"}').encode("utf-8").hex()},
        {"nom": "octets_apres_objet",
         "payload_hex": b'{"id":"x"} octets surnumeraires'.hex()},
        {"nom": "id_absent",
         "payload_hex": ('{"lang_version":"0.7","tour":0,"depart":"a@b",'
                         '"arrivee":"c@d","intention":"CONTRIBUTION",'
                         '"horodatage":"2026-12-19T12:00:00Z",'
                         '"empreinte":"z","payload":"p"}').encode("utf-8").hex()},
    ]

    # P5 : bornes reelles, limite exacte acceptee / limite+1 refusee (6 vecteurs)
    bornes = [
        {"nom": "rail_charge_5710", "borne": "RAILChargeMax", "taille": 5710,
         "attendu": "accepte"},
        {"nom": "rail_charge_5711", "borne": "RAILChargeMax", "taille": 5711,
         "attendu": "refuse"},
        {"nom": "tcc_lang_charge_65486", "borne": "TCCChargeMax", "taille": 65486,
         "attendu": "accepte"},
        {"nom": "tcc_lang_charge_65487", "borne": "TCCChargeMax", "taille": 65487,
         "attendu": "refuse"},
        {"nom": "accord_corps_1024", "borne": "MaxPreambule", "taille": 1024,
         "attendu": "lu_puis_refus_semantique"},
        {"nom": "accord_corps_1025", "borne": "MaxPreambule", "taille": 1025,
         "attendu": "refuse_lecture"},
    ]

    # P7 : accords malformes, rejet au decodage (2 vecteurs)
    accords_invalides = [
        {"nom": "session_taille_15", "cas": "session_id de 15 octets"},
        {"nom": "session_tous_nuls", "cas": "session_id de 16 octets tous nuls"},
    ]

    doc = {
        "mission": MISSION,
        "session_id_hex": SESSION_ID.hex(),
        "source_id": 1,
        "dest_id": 2,
        "format_json": 2,
        "opcode_contribution": 1,
        "opcode_info": 4,
        "opcode_trame_rail": 1,
        "opcode_recu_rail": 4,
        "paquets": paquets,
        "trames_mission": trames,
        "isolation": isolation,
        "lang_invalides": lang_invalides,
        "bornes": bornes,
        "accords_invalides": accords_invalides,
    }
    with open(out, "w", encoding="utf-8") as f:
        json.dump(doc, f, indent=1, ensure_ascii=True)
    # Decompte spec v0.3 : le dialogue mission P2 compte pour 1 vecteur.
    n = len(paquets) + 1 + len(isolation) + len(lang_invalides) \
        + len(bornes) + len(accords_invalides)
    print("banc pile python OK : %d vecteurs -> %s" % (n, out))


if __name__ == "__main__":
    main()
