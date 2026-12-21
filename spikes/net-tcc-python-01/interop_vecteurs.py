# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-or-later
"""Interopérabilité Go <-> Python (mission M-COORD-CI-NET-TCC-PY-01, #197).

Usage :
  python3 interop_vecteurs.py ecrire  <dossier>   # vecteurs Python de référence
  python3 interop_vecteurs.py verifier <dossier>  # vérifie les vecteurs Go

Chaque vecteur est un objet JSON {"nom", "type", "hex"} ; les types sont
"tcc", "preambule", "accord_decouverte", "accord_donnees". La vérification
décodifie chaque vecteur Go avec les codecs Python, réencode, et compare
octet par octet.
"""
import json
import sys

import coord_net as net
import coord_tcc as tcc

JETON = bytes(range(32))
SESSION = bytes(range(1, 17))


def vecteurs():
    trames = [
        tcc.TrameTCC(1, 1, SESSION, 1, 0, 4, 2, b""),
        tcc.TrameTCC(2, 2, SESSION, 1, 0, 3, 2, b"charge-utf8-\xc3\xa9\xc3\xa0"),
        tcc.TrameTCC(42, 987654321, SESSION, 1, 0, 4, 2,
                     bytes((i * 7) & 0xFF for i in range(1000))),
    ]
    vect = [{"nom": "tcc-%d" % i, "type": "tcc",
             "hex": tcc.encoder_trame(t).hex()} for i, t in enumerate(trames)]
    preambules = [
        ("machine-a", JETON, "coordinatrice", [net.CAP_DECOUVERTE]),
        ("machiné-utf8-42", b"J" * 32, "coord://connecteur/demo",
         [net.CAP_DECOUVERTE, net.CAP_ADMISSION]),
    ]
    for i, (m, j, c, caps) in enumerate(preambules):
        vect.append({"nom": "preambule-%d" % i, "type": "preambule",
                     "hex": net.encoder_preambule(m, j, c, caps).hex()})
    vect.append({"nom": "accord-decouverte", "type": "accord_decouverte",
                 "hex": net.encoder_accord().hex()})
    vect.append({"nom": "accord-donnees", "type": "accord_donnees",
                 "hex": net.encoder_accord(SESSION).hex()})
    return vect


def ecrire(dossier):
    with open(dossier + "/vecteurs.json", "w") as f:
        json.dump({"source": "python", "vecteurs": vecteurs()}, f, indent=1)
    print("OK ecrire", dossier, len(vecteurs()), "vecteurs")


def decoder(hexa, type_):
    brut = bytes.fromhex(hexa)
    if type_ == "tcc":
        t = tcc.decoder_trame(brut)
        return tcc.encoder_trame(t) == brut
    if type_ == "preambule":
        assert brut[:4] == b"CNET"
        corps = brut[6:]
        p = net.cbor_decoder(corps)
        return net.encoder_preambule(
            p["machine"], p["jeton"], p["cible"], p["caps"]) == brut
    if type_ == "accord_decouverte":
        assert brut[0] == 6
        p = net.cbor_decoder(brut[3:])
        assert p == {"v": 2, "cap": net.CAP_DECOUVERTE}
        return net.encoder_accord() == brut
    if type_ == "accord_donnees":
        assert brut[0] == 6
        p = net.cbor_decoder(brut[3:])
        assert p["session_id"] == SESSION
        return net.encoder_accord(p["session_id"]) == brut
    raise ValueError("type inconnu " + type_)


def verifier(dossier):
    attendus = {"tcc-0": "tcc", "tcc-1": "tcc", "preambule-0": "preambule",
                "accord-decouverte": "accord_decouverte",
                "accord-donnees": "accord_donnees"}
    with open(dossier + "/vecteurs.json") as f:
        doc = json.load(f)
    assert doc["source"] == "go", "les vecteurs ne viennent pas du test Go"
    vus = {v["nom"]: v["type"] for v in doc["vecteurs"]}
    assert vus == attendus, "vecteurs Go inattendus : %s" % sorted(vus)
    total = 0
    for v in doc["vecteurs"]:
        if not decoder(v["hex"], v["type"]):
            raise SystemExit("ECHEC %s (%s)" % (v["nom"], v["type"]))
        total += 1
    print("OK verifier", dossier, total, "vecteurs")


if __name__ == "__main__":
    if len(sys.argv) != 3 or sys.argv[1] not in ("ecrire", "verifier"):
        raise SystemExit(__doc__)
    (ecrire if sys.argv[1] == "ecrire" else verifier)(sys.argv[2])
