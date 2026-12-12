#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Codec CLRC/6 en Python — reference croisee du codec Go (spec v6).

Mission M-COORD-LANG-GEL-01 (issue dbouzon/coord#97), lot P7.
Miroir strict de go/internal/clrc6 pour la partie codec : registre des
12 opcodes, framing (marqueur 0x00, ULEB128 minimal, corps 1..1 Mio,
heartbeat 0x13 octet seul), decodage strict de l'enveloppe locale
{m,p} et distante {m,p,v,s,i,q,k}, validation des payloads par
sous-type, registre des 16 codes de rejet. Fail-closed : tout octet,
cle, champ ou valeur hors liste blanche est rejete ; le codec ne
repare, ne complete, n'interprete jamais.

Concordance Go <-> Python : les memes vecteurs JSON (recette/clrc6/)
doivent produire exactement les memes resultats sur les deux codecs.

Python stdlib uniquement. Aucun secret. Aucun E2E reel dans ce module.
"""

import json

VERSION_ENVELOPPE = 6

# Placeholders (spec v6, section 7).
PLACEHOLDER_CURRENT = "__CURRENT__"
PLACEHOLDER_NEW = "__NEW__"
PLACEHOLDER_NEXT = "__NEXT__"
PLACEHOLDER_SIGN = "__SIGN__"

# Constantes de framing (spec v6, section 4).
MARQUEUR_TRAME = 0x00
TAILLE_MAX_CORPS = 1 << 20
MAX_OCTETS_LONGUEUR = 3

# Versions transportees par les bits b1-b0.
VERSION_MARQUEUR = 0b00
VERSION_V2_HISTORIQUE = 0b01
VERSION_V4_LABORATOIRE = 0b10
VERSION_V6 = 0b11

# Codes de rejet (registre ferme, section 12 de la spec v6).
E_FRAME = "E_FRAME"
E_VERSION = "E_VERSION"
E_OPCODE = "E_OPCODE"
E_PROFILE = "E_PROFILE"
E_PAYLOAD = "E_PAYLOAD"
E_ROLE = "E_ROLE"
E_STATE = "E_STATE"
E_STALE = "E_STALE"
E_SEQ_GAP = "E_SEQ_GAP"
E_REPLAY = "E_REPLAY"
E_AUTH = "E_AUTH"
E_RATE_LIMIT = "E_RATE_LIMIT"
E_REFERENCE = "E_REFERENCE"
E_CONFLICT = "E_CONFLICT"
E_POLICY = "E_POLICY"
E_SELF_JUDGE = "E_SELF_JUDGE"


class Rejet(Exception):
    """Rejet du registre ferme. Fail-closed : aucun rejet ne mute rien."""

    def __init__(self, code, detail=""):
        super().__init__(code + (": " + detail if detail else ""))
        self.code = code
        self.detail = detail


# ---- Registre des 12 opcodes (spec v6, section 5) ----

OP_PRESENCE_OBS = 0x03  # PRESENCE:OBS
OP_HB = 0x13           # HB:OBS, octet seul
OP_MISSION_DEC = 0x2B  # MISSION:DEC
OP_PLAN_REQ = 0x37     # PLAN:REQ
OP_CRIT_OBS = 0x43     # CRIT:OBS
OP_CRIT_DEC = 0x4B     # CRIT:DEC
OP_CRIT_REJ = 0x4F     # CRIT:REJ
OP_EXEC_DEC = 0x5B     # EXEC:DEC
OP_EVID_OBS = 0x63     # EVID:OBS
OP_VERD_DEC = 0x7B     # VERD:DEC
OP_VERD_REJ = 0x7F     # VERD:REJ
OP_ERR_REJ = 0x8F      # ERR:REJ (hub seul)

LISTE_BLANCHE = {
    OP_PRESENCE_OBS, OP_HB, OP_MISSION_DEC, OP_PLAN_REQ, OP_CRIT_OBS,
    OP_CRIT_DEC, OP_CRIT_REJ, OP_EXEC_DEC, OP_EVID_OBS, OP_VERD_DEC,
    OP_VERD_REJ, OP_ERR_REJ,
}

NOMS = {
    OP_PRESENCE_OBS: "PRESENCE:OBS",
    OP_HB: "HB:OBS",
    OP_MISSION_DEC: "MISSION:DEC",
    OP_PLAN_REQ: "PLAN:REQ",
    OP_CRIT_OBS: "CRIT:OBS",
    OP_CRIT_DEC: "CRIT:DEC",
    OP_CRIT_REJ: "CRIT:REJ",
    OP_EXEC_DEC: "EXEC:DEC",
    OP_EVID_OBS: "EVID:OBS",
    OP_VERD_DEC: "VERD:DEC",
    OP_VERD_REJ: "VERD:REJ",
    OP_ERR_REJ: "ERR:REJ",
}

INTENT_OBS = 0b00
INTENT_REQ = 0b01
INTENT_DEC = 0b10
INTENT_REJ = 0b11


def encoder_opcode(verbe, intention, version):
    """Compose l'octet depuis verbe, intention et version."""
    return (verbe << 4) | (intention << 2) | version


def verbe(op):
    return op >> 4


def intention(op):
    return (op >> 2) & 0b11


def version(op):
    return op & 0b11


def nom_opcode(op):
    return NOMS.get(op, "OPCODE_INCONNU(0x%02X)" % op)


def decoder_opcode(octet):
    """Valide un octet d'opcode : version d'abord, puis liste blanche.
    Rejete E_VERSION ou E_OPCODE ; jamais de correction implicite."""
    if version(octet) != VERSION_V6:
        raise Rejet(E_VERSION, "0x%02X" % octet)
    if octet not in LISTE_BLANCHE:
        raise Rejet(E_OPCODE, "0x%02X" % octet)
    return octet


# ---- Framing (spec v6, section 4) ----

def _lire_uleb128(flux):
    """Entier non signe, encodage minimal, 3 octets au plus."""
    valeur = 0
    octets = 0
    while True:
        b = flux.read(1)
        if not b:
            raise Rejet(E_FRAME, "uleb tronque")
        octets += 1
        if octets > MAX_OCTETS_LONGUEUR:
            raise Rejet(E_FRAME, "uleb trop long")
        valeur |= (b[0] & 0x7F) << (7 * (octets - 1))
        if b[0] & 0x80 == 0:
            if b[0] == 0 and octets > 1:
                raise Rejet(E_FRAME, "uleb non minimal")
            return valeur


def _ecrire_uleb128(n):
    """Encodage minimal de la longueur du corps."""
    sortie = bytearray()
    if n < 1:
        raise Rejet(E_FRAME, "longueur nulle")
    while n > 0:
        b = n & 0x7F
        n >>= 7
        if n > 0:
            b |= 0x80
        if len(sortie) >= MAX_OCTETS_LONGUEUR:
            raise Rejet(E_FRAME, "uleb trop long")
        sortie.append(b)
    return bytes(sortie)


def lire_trame(flux):
    """Lit exactement une trame depuis un flux d'octets.
    Retourne un dict {opcode, corps, hb}. 0x13 seul = heartbeat ;
    0x00 = debut de trame ordinaire ; tout autre premier octet = E_FRAME.
    Le lecteur consomme exactement les octets annonces."""
    premier = flux.read(1)
    if not premier:
        raise Rejet(E_FRAME, "flux vide")
    if premier[0] == OP_HB:
        return {"opcode": OP_HB, "corps": b"", "hb": True}
    if premier[0] != MARQUEUR_TRAME:
        raise Rejet(E_FRAME, "premier octet 0x%02X" % premier[0])
    octet = flux.read(1)
    if not octet:
        raise Rejet(E_FRAME, "opcode tronque")
    op = decoder_opcode(octet[0])
    n = _lire_uleb128(flux)
    if n < 1 or n > TAILLE_MAX_CORPS:
        raise Rejet(E_FRAME, "longueur %d" % n)
    corps = flux.read(n)
    if len(corps) != n:
        raise Rejet(E_FRAME, "corps tronque")
    return {"opcode": op, "corps": corps, "hb": False}


def ecrire_trame(op, corps):
    """Emet une trame ordinaire : marqueur, opcode, ULEB128 minimal,
    corps. Rejete un corps vide ou trop grand."""
    decoder_opcode(op)
    if len(corps) < 1 or len(corps) > TAILLE_MAX_CORPS:
        raise Rejet(E_FRAME, "corps %d" % len(corps))
    return bytes([MARQUEUR_TRAME, op]) + _ecrire_uleb128(len(corps)) + corps


def ecrire_hb():
    """Heartbeat d'un seul octet, dans les deux profils."""
    return bytes([OP_HB])


# ---- Decodage JSON strict ----

def _rejeter_float(litteral):
    raise Rejet(E_PAYLOAD, "flottant: " + litteral)


def _rejeter_constante(nom):
    raise Rejet(E_PAYLOAD, "constante: " + nom)


def _paires(paires):
    """Objet JSON strict : doublon de cle -> E_PAYLOAD."""
    champs = {}
    for cle, valeur in paires:
        if cle in champs:
            raise Rejet(E_PAYLOAD, "doublon: " + cle)
        champs[cle] = valeur
    return champs


def _charger_strict(corps):
    """Parse JSON strict : pas de flottant, pas de NaN/Infinity, pas de
    doublon de cle, pas de residu. Une valeur entiere hors bornes i64
    est rejete (miroir de valNombre/Int64)."""
    try:
        return _verifier_entiers(json.loads(
            corps.decode("utf-8"), parse_float=_rejeter_float,
            parse_constant=_rejeter_constante, object_pairs_hook=_paires))
    except Rejet:
        raise
    except (ValueError, UnicodeDecodeError):
        raise Rejet(E_PAYLOAD, "json invalide")


def _verifier_entiers(obj):
    """Rejete tout entier hors bornes int64 (miroir de json.Number.Int64)."""
    if isinstance(obj, bool):
        return obj
    if isinstance(obj, int):
        if obj < -(2 ** 63) or obj > 2 ** 63 - 1:
            raise Rejet(E_PAYLOAD, "entier hors bornes i64")
        return obj
    if isinstance(obj, dict):
        for v in obj.values():
            _verifier_entiers(v)
        return obj
    if isinstance(obj, list):
        for v in obj:
            _verifier_entiers(v)
        return obj
    return obj


def _val_chaine(v, cle):
    """Une valeur string non vide."""
    if not isinstance(v, str):
        raise Rejet(E_PAYLOAD, cle + " non chaine")
    if v == "":
        raise Rejet(E_PAYLOAD, cle + " vide")
    return v


def _val_nombre(v, cle):
    """Entier strict (jamais flottant, jamais avec exposant)."""
    if isinstance(v, bool) or not isinstance(v, int):
        raise Rejet(E_PAYLOAD, cle + " non entier")
    return v


# ---- Enveloppe (spec v6, section 6) ----

def decoder_enveloppe(corps, distant):
    """Decodage strict d'un corps de trame. Locale {m, p} ; distante
    {m, p, v, s, i, q, k}. Fail-closed : JSON malforme, cle inconnue,
    doublon de cle, champ manquant, flottant ou placeholder hors
    emplacement autorise -> rejet, sans reparation ni interpretation."""
    if not isinstance(corps, (bytes, bytearray)):
        raise Rejet(E_PAYLOAD, "corps non octets")
    champs = _charger_strict(bytes(corps))
    if not isinstance(champs, dict):
        raise Rejet(E_PAYLOAD, "pas un objet")
    e = {"distant": distant}
    # cle "m" : mission_id ou null ; __NEW__ uniquement ici (open).
    if "m" not in champs:
        raise Rejet(E_PAYLOAD, "m absent")
    if champs["m"] is not None:
        s = _val_chaine(champs["m"], "m")
        for ph in (PLACEHOLDER_NEXT, PLACEHOLDER_SIGN, PLACEHOLDER_CURRENT):
            if ph in s:
                raise Rejet(E_PAYLOAD, "placeholder m: " + ph)
        e["m"] = s
    else:
        e["m"] = None
    # cle "p" : objet payload obligatoire.
    if "p" not in champs:
        raise Rejet(E_PAYLOAD, "p absent")
    brut_p = champs["p"]
    if not isinstance(brut_p, dict):
        raise Rejet(E_PAYLOAD, "p non objet")
    # p est scanne tel quel : __NEXT__, __SIGN__ et __NEW__ n'y sont
    # jamais admis (spec v6, sections 6-7).
    for ph in (PLACEHOLDER_NEXT, PLACEHOLDER_SIGN, PLACEHOLDER_NEW):
        if ph in json.dumps(brut_p, ensure_ascii=False):
            raise Rejet(E_PAYLOAD, "placeholder p: " + ph)
    e["p"] = brut_p
    if not distant:
        if len(champs) != 2:
            raise Rejet(E_PAYLOAD, "cle locale inconnue")
        return e
    # Enveloppe distante : v, s, i, q, k requis.
    if "v" not in champs:
        raise Rejet(E_PAYLOAD, "v absent")
    v = _val_nombre(champs["v"], "v")
    if v != VERSION_ENVELOPPE:
        raise Rejet(E_VERSION, "v=%d" % v)
    e["v"] = v
    if "s" not in champs:
        raise Rejet(E_PAYLOAD, "s absent")
    e["s"] = _val_chaine(champs["s"], "s")
    if "i" not in champs:
        raise Rejet(E_PAYLOAD, "i absent")
    e["i"] = _val_chaine(champs["i"], "i")
    if "q" not in champs:
        raise Rejet(E_PAYLOAD, "q absent")
    q = _val_nombre(champs["q"], "q")
    if q < 1:
        raise Rejet(E_PAYLOAD, "q<1")
    e["q"] = q
    # k : coherent avec v ; incoherence v<->k -> E_PROFILE.
    if "k" not in champs:
        raise Rejet(E_PROFILE, "k absent")
    e["k"] = _val_chaine(champs["k"], "k")
    if len(champs) != 7:
        raise Rejet(E_PAYLOAD, "cle distante inconnue")
    return e


# ---- Payloads (spec v6, section 6) ----

# Types de valeurs admis.
_TYPE_CHAINE = "chaine"
_TYPE_ENTIER = "entier"
_TYPE_LISTE = "liste"
_TYPE_DEVISE = "devise"
_TYPE_SCOPE = "scope"
_TYPE_REVISION = "revision"

_INT32_MAX = 2147483647


def _chaine(**kw):
    return (_TYPE_CHAINE, kw)


def _entier(minimum, maximum=0, code=None):
    return (_TYPE_ENTIER, {"min": minimum, "max": maximum, "code": code})


def _liste():
    return (_TYPE_LISTE, {})


def _devise():
    return (_TYPE_DEVISE, {})


def _scope():
    return (_TYPE_SCOPE, {})


def _revision():
    return (_TYPE_REVISION, {})


# Registre (opcode, sous-type) -> champs, section 6 de la spec v6.
SCHEMAS = {
    OP_PRESENCE_OBS: {
        "hello": {"t": _chaine()},
        "announce": {"t": _chaine(), "participant": _chaine(), "capabilities": _liste()},
        "withdraw": {"t": _chaine()},
    },
    OP_MISSION_DEC: {
        "open": {"t": _chaine(), "issue": _chaine(), "objective": _chaine()},
        "close": {"t": _chaine(), "decision_ref": _chaine()},
        "recv_ack": {"t": _chaine(), "verdict_id": _chaine(),
                     "f": _entier(1, _INT32_MAX), "pf": _entier(1, _INT32_MAX)},
    },
    OP_PLAN_REQ: {
        "submit": {"t": _chaine(), "plan": _chaine(), "parent_f": _entier(1, _INT32_MAX),
                   "expected_state_rev": _revision()},
    },
    OP_CRIT_OBS: {
        "open": {"t": _chaine(), "f": _entier(1, _INT32_MAX)},
    },
    OP_CRIT_DEC: {
        "pass": {"t": _chaine(), "f": _entier(1, _INT32_MAX), "review_ref": _chaine()},
    },
    OP_CRIT_REJ: {
        "reject": {"t": _chaine(), "f": _entier(1, _INT32_MAX), "reason_ref": _chaine()},
    },
    OP_EXEC_DEC: {
        "declare": {"t": _chaine(), "f": _entier(1, _INT32_MAX),
                    "progress": _entier(0, 100), "expected_state_rev": _revision()},
    },
    OP_EVID_OBS: {
        "submit": {"t": _chaine(), "f": _entier(1, _INT32_MAX), "evidence": _chaine(),
                   "expected_state_rev": _revision()},
    },
    OP_VERD_DEC: {
        "verdict_ok": {"t": _chaine(), "f": _entier(1, _INT32_MAX), "pf": _entier(1, _INT32_MAX),
                       "verdict_id": _chaine(), "verdict_ref": _chaine()},
        "grant": {"t": _chaine(), "grant_id": _chaine(), "f": _entier(1, _INT32_MAX),
                  "pf": _entier(1, _INT32_MAX), "amount_minor": _entier(1, code=E_POLICY),
                  "currency": _devise(), "scope": _scope(), "ttl_seconds": _entier(1),
                  "policy_id": _chaine()},
    },
    OP_VERD_REJ: {
        "verdict_nok": {"t": _chaine(), "f": _entier(1, _INT32_MAX), "pf": _entier(1, _INT32_MAX),
                        "reason_ref": _chaine()},
        "deny": {"t": _chaine(), "grant_id": _chaine(), "reason_ref": _chaine()},
        "abort": {"t": _chaine(), "reason_ref": _chaine()},
    },
    OP_ERR_REJ: {
        "reject": {"t": _chaine(), "ref": _chaine()},
    },
}


def valider_payload(op, p):
    """Validation stricte d'un payload p pour un opcode. Le heartbeat
    n'a jamais de corps. Fail-closed : sous-type hors opcode ->
    E_OPCODE ; champ inconnu, requis manquant, doublon de cle,
    flottant, borne ou placeholder viole -> rejet, sans reparation."""
    if op == OP_HB:
        raise Rejet(E_PAYLOAD, "HB avec enveloppe")  # spec section 17
    if op not in SCHEMAS:
        raise Rejet(E_OPCODE, "0x%02X" % op)
    if not isinstance(p, (bytes, bytearray)):
        p = p.encode("utf-8") if isinstance(p, str) else None
        if p is None:
            raise Rejet(E_PAYLOAD, "payload non octets")
    champs = _charger_strict(bytes(p))
    if not isinstance(champs, dict):
        raise Rejet(E_PAYLOAD, "payload non objet")
    if "t" not in champs:
        raise Rejet(E_PAYLOAD, "t absent")
    sous_type = _val_chaine(champs["t"], "t")
    schema_op = SCHEMAS[op].get(sous_type)
    if schema_op is None:
        raise Rejet(E_OPCODE, sous_type)  # sous-type non attribue
    for cle in champs:
        if cle != "t" and cle not in schema_op:
            raise Rejet(E_PAYLOAD, "champ inconnu: " + cle)
    for cle, (typ, spec) in schema_op.items():
        if cle not in champs:
            raise Rejet(E_PAYLOAD, "requis manquant: " + cle)
        _valider_champ(cle, champs[cle], typ, spec)


def _valider_champ(cle, valeur, typ, spec):
    if typ == _TYPE_CHAINE:
        _valider_placeholder(cle, _val_chaine(valeur, cle))
        return
    if typ == _TYPE_ENTIER:
        n = _val_nombre(valeur, cle)
        code = spec.get("code") or E_PAYLOAD
        if n < spec["min"]:
            raise Rejet(code, cle)
        if spec.get("max") and n > spec["max"]:
            raise Rejet(code, cle)
        return
    if typ == _TYPE_LISTE:
        _val_liste_chaines(valeur, cle)
        return
    if typ == _TYPE_DEVISE:
        if _val_chaine(valeur, cle) != "EUR":
            raise Rejet(E_PAYLOAD, cle)
        return
    if typ == _TYPE_SCOPE:
        if _val_chaine(valeur, cle) not in ("call", "mission", "session"):
            raise Rejet(E_PAYLOAD, cle)
        return
    if typ == _TYPE_REVISION:
        # entier > 0, ou exactement __CURRENT__ (spec section 7).
        if valeur == PLACEHOLDER_CURRENT:
            return
        n = _val_nombre(valeur, cle)
        if n < 1:
            raise Rejet(E_PAYLOAD, cle)
        return
    raise Rejet(E_PAYLOAD, cle)


def _valider_placeholder(cle, s):
    """__NEXT__ et __SIGN__ jamais dans p ; __NEW__ jamais dans p ;
    __CURRENT__ uniquement comme valeur de expected_state_rev (type
    revision, interdit ailleurs)."""
    for ph in (PLACEHOLDER_NEXT, PLACEHOLDER_SIGN, PLACEHOLDER_NEW, PLACEHOLDER_CURRENT):
        if ph in s:
            raise Rejet(E_PAYLOAD, "placeholder %s dans %s" % (ph, cle))


def _val_liste_chaines(valeur, cle):
    """Tableau JSON de chaines non vides, rien d'autre."""
    if not isinstance(valeur, list):
        raise Rejet(E_PAYLOAD, cle + " non liste")
    if len(valeur) == 0:
        raise Rejet(E_PAYLOAD, cle + " vide")
    for v in valeur:
        if not isinstance(v, str):
            raise Rejet(E_PAYLOAD, cle + " element non chaine")
        if v == "":
            raise Rejet(E_PAYLOAD, cle + " chaine vide")
        for ph in (PLACEHOLDER_NEXT, PLACEHOLDER_SIGN, PLACEHOLDER_NEW, PLACEHOLDER_CURRENT):
            if ph in v:
                raise Rejet(E_PAYLOAD, cle + " placeholder")

