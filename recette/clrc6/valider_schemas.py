#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Validation de conformite des schemas JSON 2020-12 du codec CLRC/6.

Etapes :
1. chaque schema est valide contre la metaschema draft 2020-12 ;
2. des echantillons positifs (un par sous-type de chaque opcode, plus les
   deux enveloppes) sont valides ;
3. des echantillons negatifs (champ inconnu, champ manquant, type
   incompatible, sous-type hors opcode, placeholder interdit) sont
   rejetes.

Le codec Go (payload.go) reste autoritaire ; ce validateur verifie que
les schemas restent un miroir exact de ses registres.

Exit non nul au premier defaut. Aucun reseau, aucune cle.
"""

import json
import sys
from pathlib import Path

from jsonschema import Draft202012Validator
from jsonschema.validators import validator_for

CHEMIN = Path(__file__).resolve().parent / "schemas"


def charger(nom: str) -> dict:
    with open(CHEMIN / nom, encoding="utf-8") as f:
        return json.load(f)


OPCODES = [
    "payloads-presence-obs",
    "payloads-mission-dec",
    "payloads-plan-req",
    "payloads-crit-obs",
    "payloads-crit-dec",
    "payloads-crit-rej",
    "payloads-exec-dec",
    "payloads-evid-obs",
    "payloads-verd-dec",
    "payloads-verd-rej",
    "payloads-err-rej",
]

ENVELOPPE_LOCALE = charger("enveloppe-locale.schema.json")
ENVELOPPE_DISTANTE = charger("enveloppe-distante.schema.json")
PAYLOADS = charger("payloads.schema.json")

# Echantillons positifs : un par sous-type, miroir de payload.go.
POSITIFS_PAYLOADS = [
    ("payloads-presence-obs", {"t": "hello"}),
    ("payloads-presence-obs", {"t": "announce", "participant": "recep-1", "capabilities": ["judge"]}),
    ("payloads-presence-obs", {"t": "withdraw"}),
    ("payloads-mission-dec", {"t": "open", "issue": "97", "objective": "gel"}),
    ("payloads-mission-dec", {"t": "close", "decision_ref": "dec-1"}),
    ("payloads-mission-dec", {"t": "recv_ack", "verdict_id": "v1", "f": 1, "pf": 1}),
    ("payloads-plan-req", {"t": "submit", "plan": "sha-plan", "parent_f": 1, "expected_state_rev": 1}),
    ("payloads-plan-req", {"t": "submit", "plan": "sha-plan", "parent_f": 1, "expected_state_rev": "__CURRENT__"}),
    ("payloads-crit-obs", {"t": "open", "f": 1}),
    ("payloads-crit-dec", {"t": "pass", "f": 1, "review_ref": "rev-1"}),
    ("payloads-crit-rej", {"t": "reject", "f": 1, "reason_ref": "raison-1"}),
    ("payloads-exec-dec", {"t": "declare", "f": 1, "progress": 50, "expected_state_rev": 1}),
    ("payloads-exec-dec", {"t": "declare", "f": 1, "progress": 0, "expected_state_rev": "__CURRENT__"}),
    ("payloads-evid-obs", {"t": "submit", "f": 1, "evidence": "sha-evid", "expected_state_rev": 1}),
    ("payloads-verd-dec", {"t": "verdict_ok", "f": 1, "pf": 1, "verdict_id": "v1", "verdict_ref": "conforme"}),
    ("payloads-verd-dec", {"t": "grant", "grant_id": "g1", "f": 1, "pf": 1, "amount_minor": 500, "currency": "EUR", "scope": "call", "ttl_seconds": 60, "policy_id": "coord-default-v1"}),
    ("payloads-verd-rej", {"t": "verdict_nok", "f": 1, "pf": 1, "reason_ref": "a-corriger"}),
    ("payloads-verd-rej", {"t": "deny", "grant_id": "g1", "reason_ref": "annule"}),
    ("payloads-verd-rej", {"t": "abort", "reason_ref": "abandon"}),
    ("payloads-err-rej", {"t": "reject", "ref": "E_STATE"}),
]

# Echantillons negatifs : chacun doit etre rejete.
NEGATIFS_PAYLOADS = [
    # sous-type inconnu
    {"t": "inconnu"},
    # champ inconnu (registre ferme)
    {"t": "open", "f": 1, "issue": "x"},
    # champ requis manquant (recv_ack sans pf)
    {"t": "recv_ack", "verdict_id": "v1", "f": 1},
    # champ requis manquant (pass sans f)
    {"t": "pass", "review_ref": "r"},
    # type incompatible : f flottant
    {"t": "open", "f": 1.5},
    # borne violee : f nul
    {"t": "pass", "f": 0, "review_ref": "r"},
    # borne violee : progress > 100
    {"t": "declare", "f": 1, "progress": 101, "expected_state_rev": 1},
    # devise autre que EUR
    {"t": "grant", "grant_id": "g", "f": 1, "pf": 1, "amount_minor": 1,
     "currency": "USD", "scope": "call", "ttl_seconds": 60,
     "policy_id": "p"},
    # portee hors enum
    {"t": "grant", "grant_id": "g", "f": 1, "pf": 1, "amount_minor": 1,
     "currency": "EUR", "scope": "call*", "ttl_seconds": 60,
     "policy_id": "p"},
    # liste vide
    {"t": "announce", "participant": "p", "capabilities": []},
    # liste avec chaine vide
    {"t": "announce", "participant": "p", "capabilities": [""]},
    # __CURRENT__ hors expected_state_rev
    {"t": "pass", "f": 1, "review_ref": "__CURRENT__"},
    # verdict_id interdit sur verdict_nok (schema v6 section 6)
    {"t": "verdict_nok", "f": 1, "pf": 1, "verdict_id": "v1",
     "reason_ref": "r"},
]

POSITIFS_ENVELOPPES = [
    ("locale", ENVELOPPE_LOCALE, {"m": "M-1", "p": {"t": "hello"}}),
    ("locale", ENVELOPPE_LOCALE, {"m": None, "p": {"t": "hello"}}),
    ("distante", ENVELOPPE_DISTANTE, {"m": "M-1", "p": {"t": "hello"}, "v": 6,
                                     "s": "01", "i": "exec-1", "q": 1,
                                     "k": "AbCdEf=="}),
]

NEGATIFS_ENVELOPPES = [
    ("locale", ENVELOPPE_LOCALE, {"p": {"t": "hello"}}),
    ("locale", ENVELOPPE_LOCALE, {"m": "M-1", "p": {"t": "hello"}, "q": 1}),
    ("distante", ENVELOPPE_DISTANTE, {"m": "M-1", "p": {"t": "hello"}, "v": 5,
                                     "s": "01", "i": "exec-1", "q": 1,
                                     "k": "AbCdEf=="}),
    ("distante", ENVELOPPE_DISTANTE, {"m": "M-1", "p": {"t": "hello"}, "v": 6,
                                     "s": "01", "i": "exec-1", "q": 0,
                                     "k": "AbCdEf=="}),
]


def main() -> int:
    schemas = [
        ("enveloppe-locale", ENVELOPPE_LOCALE),
        ("enveloppe-distante", ENVELOPPE_DISTANTE),
        ("payloads", PAYLOADS),
    ]
    for nom, schema in schemas:
        try:
            Draft202012Validator.check_schema(schema)
        except Exception as e:  # pragma: no cover - defaut de schema
            print(f"SCHEMA INVALIDE {nom}: {e}")
            return 1
    print("Metaschema 2020-12 : 3/3 schemas valides")

    def validateur(schema):
        cls = validator_for(schema)
        cls.check_schema(schema)
        return cls(schema)

    v_payloads = validateur(PAYLOADS)

    def sous_schema(nom):
        return validateur({"$ref": "#/$defs/" + nom, "$defs": PAYLOADS["$defs"],
                           "$schema": PAYLOADS["$schema"], "$id": PAYLOADS["$id"]})

    nb_pos = 0
    for opcode, echantillon in POSITIFS_PAYLOADS:
        erreurs = list(v_payloads.iter_errors(echantillon))
        if erreurs:
            print(f"POSITIF REJETE {json.dumps(echantillon, ensure_ascii=False)}: "
                  f"{erreurs[0].message}")
            return 1
        # coherence croisee : l'echantillon ne doit valider QUE son
        # opcode (mismatch sous-type / opcode -> E_OPCODE cote codec).
        v_ok = sous_schema(opcode)
        if not v_ok.is_valid(echantillon):
            print(f"POSITIF REJETE PAR SON PROPRE OPCODE {opcode}: "
                  f"{json.dumps(echantillon, ensure_ascii=False)}")
            return 1
        for autre in OPCODES:
            if autre == opcode:
                continue
            if sous_schema(autre).is_valid(echantillon):
                print(f"MISMATCH NON DETECTE {opcode} -> {autre}: "
                      f"{json.dumps(echantillon, ensure_ascii=False)}")
                return 1
        nb_pos += 1
    nb_neg = 0
    for echantillon in NEGATIFS_PAYLOADS:
        if v_payloads.is_valid(echantillon):
            print(f"NEGATIF ACCEPTE {json.dumps(echantillon, ensure_ascii=False)}")
            return 1
        nb_neg += 1
    print(f"Payloads : {nb_pos} positifs valides, {nb_neg} negatifs rejetes")

    nb_env = 0
    for profil, schema, echantillon in POSITIFS_ENVELOPPES:
        v = validateur(schema)
        if not v.is_valid(echantillon):
            print(f"ENVELOPPE {profil} POSITIVE REJETEE: {echantillon}")
            return 1
        nb_env += 1
    for profil, schema, echantillon in NEGATIFS_ENVELOPPES:
        v = validateur(schema)
        if v.is_valid(echantillon):
            print(f"ENVELOPPE {profil} NEGATIVE ACCEPTEE: {echantillon}")
            return 1
        nb_env += 1
    print(f"Enveloppes : {nb_env} vecteurs conformes")
    print("Schemas CLRC/6 : conformite OK")
    return 0


if __name__ == "__main__":
    sys.exit(main())
