#!/usr/bin/env python3
"""COORD-RAIL v1.1 — grammaire, parsing et sérialisation (couche pure).

Extrait du moteur coord_rail11.py (mission M-COORD-RAIL-NET-MIN-01,
issue #172, spec SPEC-COORD-RAIL-NET-MIN-01) : constantes filaires et regex,
codes d'erreur, en-tête de présentation II.10 (CRC inchangé), LANG_ID CBOR,
types (Ref, Frame, RejectReport, EngineConfig, RailReject), détection de
version, NACK cross-version, parsing pur d'un tour (parse_turn) et
validation PATCH (apply_op). Aucun état de session ici : la grammaire ne
dépend que de la stdlib (re, zlib, dataclasses, typing).

Spec COORD-RAIL v3.9 figée ; dictionnaire v1.1, moteur v1.2.1, TCC v0.2.
"""
from __future__ import annotations

import re
import zlib
from dataclasses import dataclass, field
from typing import Optional


# ---------------------------------------------------------------------------
# Constantes (spec II.2)
# ---------------------------------------------------------------------------
VERSION = "v1.1"             # dictionnaire/grammaire filaire (conservé, II.10)
MOTEUR_VERSION = "v1.2.2"    # version du moteur (v1.2.1 = moteur seule)
DATE_LIVRAISON = "16/12/2026"

INTENTIONS = ("REQ", "ANS", "INFO", "ADD", "PATCH", "VOTE", "END")
MARQUES = ("+", "?", "-")
# Dictionnaire v1.0 (pour le comportement cross-version II.13 uniquement)
INTENTIONS_V10 = ("DEM", "REP", "INFO", "COMP", "CORR", "AVIS", "FIN")
_MOTS_COMMUNS = {"INFO"}
_MOTS_EXCLUSIFS_V11 = set(INTENTIONS) - _MOTS_COMMUNS
_MOTS_EXCLUSIFS_V10 = set(INTENTIONS_V10) - _MOTS_COMMUNS

RAIL_MAX = 5_710            # charge filaire max — spec II.2 (v3.8) : 5 710 octets ;
                             # (5 760 - 49 TCC = 5 711 ; valeur normative conservée : 5 710)
PRES_MAX = 11_420           # plafond de présentation (2 x RAIL_MAX, v3.9)
BUDGET_SORTIE_BRUTE = 11_420  # par tour (2 x MAX, v3.8)
ADD_MAX = 3                 # compléments par trame
REQ_MAX = 3                 # demandes de précision par REQ
RAPPEL_MAX = 6              # rappels par session (2 x 3 types d'erreur)
TIMEOUT_REQ = 30.0          # s (défaut)
TIMEOUT_FIN = 30.0          # s (défaut)
DOC_MAX = 10_000_000        # octets

LANG_NONE = 0x00            # langue non déclarée
LANG_FR = 0x01
LANG_EN = 0x02
LANG_INTERDIT = 0xFF        # jamais une valeur de registre

# Opcodes TCC du profil RAIL (Partie I.2) — machine-only, jamais du texte LLM
OPCODE_RAIL = {"TRAME": 0x01, "DATA": 0x02, "FINDATA": 0x03,
               "RECU": 0x04, "MANQUE": 0x05, "REFUS": 0x06}

# Motifs REFUS (II.11) — registre DISTINCT des codes E_* (revue DeepSeek §4.1)
MOTIFS_REFUS = ("HOTE_NON_AUTORISE", "REDIRECT", "TROP_GRAND")

_NATURE_RE = re.compile(r"^[A-Z]{2,12}$")
_REF_RE = re.compile(r"^#(\d+)(?:\.(\d+)(?:-(\d+))?)?$")
_INTENT_LINE_RE = re.compile(
    r"^(REQ|ANS|INFO|ADD|PATCH|VOTE|END)(?:\s+(\+|\?|-))?"
    r"(?:\s+(#\d+(?:\.\d+(?:-\d+)?)?))?(?:\s+(VIA))?"
    r"(?:\s+([A-Z]{2,12}))?(?:\s+(.*))?$")
_FUSION_RE = re.compile(r"^(REQ|ANS|INFO|ADD|PATCH|VOTE|END)\s+#\d+")
_PREFIX_RE = re.compile(r"^\d+\| ")


class ErrorCode:
    E_UTF8 = "E_UTF8"
    E_FORMAT = "E_FORMAT"
    E_TRONQUE = "E_TRONQUE"
    E_INTENTION = "E_INTENTION"
    E_REF = "E_REF"
    E_DROIT = "E_DROIT"
    E_TAILLE = "E_TAILLE"
    E_CLOS = "E_CLOS"
    E_SESSION = "E_SESSION"
    E_REPLAY = "E_REPLAY"


# ---------------------------------------------------------------------------
# En-tête de présentation (II.10) — jamais sur le fil
# ---------------------------------------------------------------------------
def compute_header(seq: int, body: str, version: str = VERSION) -> str:
    """`#<numero> <longueur> <crc32> <version>` — périmètre figé :
    <numero> LF <longueur> LF <version> LF + corps."""
    b = body.encode("utf-8")
    length = len(b)
    prefix = f"{seq}\n{length}\n{version}\n".encode()
    crc = zlib.crc32(prefix + b) & 0xFFFFFFFF
    return f"#{seq} {length} {crc:08x} {version}"


def strip_prefix(line: str) -> str:
    """Retrait du préfixe de présentation `^\\d+\\| ` avant tout recalcul."""
    return _PREFIX_RE.sub("", line, count=1)


# ---------------------------------------------------------------------------
# LANG_ID — registre fermé, HELLO CBOR (II.6)
# ---------------------------------------------------------------------------
def cbor_encode_uint(value: int) -> bytes:
    """Encodage entier CBOR minimal : 1 octet pour 0x00..0x17, 2 pour 0x18..0xFE."""
    if not 0 <= value <= 0xFF:
        raise ValueError("LANG_ID hors registre")
    if value <= 0x17:
        return bytes([value])
    return bytes([0x18, value])


def cbor_decode_uint(data: bytes) -> int:
    if not data:
        raise ValueError("entier CBOR vide")
    if data[0] <= 0x17:
        if len(data) != 1:
            raise ValueError("encodage non minimal")
        return data[0]
    if data[0] == 0x18:
        if len(data) != 2:
            raise ValueError("entier CBOR 0x18 tronqué")
        if not 0x18 <= data[1] <= 0xFE:
            raise ValueError("encodage non minimal/hors registre")
        return data[1]
    raise ValueError("encodage entier CBOR non minimal/hors registre")


def lang_id_valide(value: int) -> bool:
    """Registre : 0x00..0xFE. 0xFF = interdit. Hors registre = rejet."""
    return 0x00 <= value <= 0xFE


# ---------------------------------------------------------------------------
# Structures
# ---------------------------------------------------------------------------
@dataclass
class Ref:
    numero: int
    ligne: Optional[int] = None
    ligne_fin: Optional[int] = None

    @classmethod
    def parse(cls, tok: str) -> "Ref":
        m = _REF_RE.match(tok)
        if not m:
            raise ValueError(f"réf mal formée: {tok}")
        return cls(int(m.group(1)),
                   int(m.group(2)) if m.group(2) else None,
                   int(m.group(3)) if m.group(3) else None)

    def __str__(self) -> str:
        if self.ligne is None:
            return f"#{self.numero}"
        s = f"#{self.numero}.{self.ligne}"
        if self.ligne_fin is not None:
            s += f"-{self.ligne_fin}"
        return s


@dataclass
class Frame:
    numero: int                      # numéro de trame (#n), dès 1
    intention: str
    marque: Optional[str] = None
    ref: Optional[Ref] = None
    via: bool = False
    nature: Optional[str] = None
    libre: str = ""
    body: list[str] = field(default_factory=list)   # lignes de corps, échappées
    author: str = ""
    closed: bool = False

    def body_text(self) -> str:
        """Corps = lignes de corps (LF final inclus)."""
        return "\n".join(self.body) + "\n" if self.body else ""

    def wire_text(self) -> str:
        """Trame complète : ligne d'intention LF corps [.] LF (longueur II.10)."""
        out = self.intent_line() + "\n"
        for line in self.body:
            if line == "." or line.startswith(".."):
                line = "." + line           # rééchappement (inverse du parseur)
            out += line + "\n"
        out += ".\n"
        return out

    def intent_line(self) -> str:
        parts = [self.intention]
        if self.marque:
            parts.append(self.marque)
        if self.ref:
            parts.append(str(self.ref))
        if self.via:
            parts.append("VIA")
        if self.nature:
            parts.append(self.nature)
        if self.libre:
            parts.append(self.libre)
        return " ".join(parts)

    def header(self) -> str:
        return compute_header(self.numero, self.wire_text())


@dataclass
class RejectReport:
    code: str
    message: str
    raw: str = ""
    nack: Optional[str] = None      # NACK éventuel (II.13)
    extra: dict = field(default_factory=dict)


# ---------------------------------------------------------------------------
# Machine RAIL v1.0 (cross-version II.13 — shim de test symétrique)
# ---------------------------------------------------------------------------
class EngineConfig:
    def __init__(self, version: str, intentions: tuple[str, ...]):
        self.version = version
        self.intentions = intentions


CONFIG_V11 = EngineConfig(VERSION, INTENTIONS)
CONFIG_V10 = EngineConfig("v1.0", INTENTIONS_V10)


def detect_version_texte(text: str) -> str:
    """version_texte : v1.0|v1.1 si un mot-clé exclusif l'identifie, sinon
    `inconnue` (avis OpenAI, II.13)."""
    tokens = set(text.split())
    if tokens & _MOTS_EXCLUSIFS_V11:
        return "v1.1"
    if tokens & _MOTS_EXCLUSIFS_V10:
        return "v1.0"
    return "inconnue"


# ---------------------------------------------------------------------------


# ----------------------------------------------------------------------
# Rejet métier (exception) — nécessaire à la validation PATCH
# ----------------------------------------------------------------------
class RailReject(Exception):
    def __init__(self, report: RejectReport):
        super().__init__(report.message)
        self.report = report

def nack_intention(intention: str, intent_line: str,
              session_id: str, version: str) -> RejectReport:
    """E_INTENTION + NACK cross-version (II.13)."""
    version_texte = detect_version_texte(intent_line)
    mot = None
    tokens = intent_line.split()
    excl = (_MOTS_EXCLUSIFS_V10 if version == "v1.1"
            else _MOTS_EXCLUSIFS_V11)
    for t in tokens:
        if t in excl:
            mot = t
            break
    nack = "\n".join([
        "NACK",
        f"session: {session_id}",
        f"version_session: {version}",
        f"version_texte: {version_texte if mot else 'inconnue'}",
        f"mot_exclusif: {mot or 'aucun'}",
        "rejet: E_INTENTION",
        f"examples: {'REQ #4 PLAN' if version == 'v1.1' else 'DEM #4 PLAN'}",
        ".",
    ])
    return RejectReport(ErrorCode.E_INTENTION,
                        f"intention inconnue/non permise: {intention}",
                        raw=intent_line, nack=nack)


def parse_turn(raw: str, intentions: tuple[str, ...],
           nack_builder) -> tuple[list[Frame], list[RejectReport],
                                 list[str]]:
    frames: list[Frame] = []
    rejects: list[RejectReport] = []
    warnings: list[str] = []
    current: Optional[Frame] = None
    polite_seen = False
    skipping = False      # corps d'une trame refusée, jusqu'au point

    for line in raw.split("\n"):
        if skipping:
            skipping = line != "."
            continue
        # >TO : hors trame uniquement, consommée, jamais transmise (§0.4)
        if current is None and line.startswith(">TO "):
            continue
        if current is None:
            m = _INTENT_LINE_RE.match(line)
            if m and m.group(1) in intentions:
                verb, marque, reftok, via, nature, libre = m.groups()
                if verb == "VOTE" and not marque:
                    # VOTE sans marque = irréparable (revue DeepSeek §4.2)
                    rejects.append(RejectReport(
                        ErrorCode.E_FORMAT, "VOTE sans marque", raw=line))
                    skipping = True
                    continue
                if verb != "VOTE" and marque:
                    rejects.append(RejectReport(
                        ErrorCode.E_FORMAT,
                        f"marque {marque} interdite hors VOTE", raw=line))
                    skipping = True
                    continue
                ref = None
                if reftok:
                    try:
                        ref = Ref.parse(reftok)
                    except ValueError:
                        rejects.append(RejectReport(
                            ErrorCode.E_REF, f"réf mal formée: {reftok}",
                            raw=line))
                        skipping = True
                        continue
                # v1.2.1 : référence collée en position de référence
                # obligatoire (ANS/ADD/PATCH/VOTE) -> E_REF fail-closed ;
                # le texte libre commencant par # reste permis ailleurs
                # (REQ/INFO, corps) conformement a la grammaire (II.3).
                if (ref is None and verb in ("ANS", "ADD", "PATCH", "VOTE")):
                    toks = line.split()
                    refpos = 1 + (1 if marque else 0)
                    if (len(toks) > refpos and toks[refpos].startswith("#")):
                        rejects.append(RejectReport(
                            ErrorCode.E_REF,
                            f"réf collée/mal formée: {toks[refpos]}",
                            raw=line))
                        skipping = True
                        continue
                current = Frame(numero=0, intention=verb, marque=marque,
                                ref=ref, via=bool(via),
                                    nature=nature, libre=libre or "")
                frames.append(current)
                polite_seen = False
                continue
            vm = re.match(r"^([A-Z]+)(?!\w)", line)
            if vm and vm.group(1) in intentions:
                rejects.append(RejectReport(
                    ErrorCode.E_FORMAT, "ligne d'intention mal formée",
                    raw=line))
                skipping = True
                continue
            gm = re.match(r"^([A-Z]{2,12})(?:\s|$)", line)
            if gm:
                # verbe hors dictionnaire : trame cross-version ou
                # inconnue -> E_INTENTION + NACK (II.13), jamais tolérée
                rejects.append(nack_builder(
                    gm.group(1), line))
                # v1.2.1 : le passage en skipping est restreint aux verbes
                # reconnus de l'autre dictionnaire (trame cross-version
                # réelle) ; un rejet isolé n'absorbe jamais la trame suivante
                skipping = gm.group(1) in (
                    _MOTS_EXCLUSIFS_V10 | _MOTS_EXCLUSIFS_V11)
                continue
            if line.strip() == "":
                continue
            if line.strip() == ".":
                continue      # point orphelin hors trame, ignoré
            # texte libre toléré, ignoré (WARN_POLITESSE)
            if not polite_seen:
                warnings.append("WARN_POLITESSE")
                polite_seen = True
            continue
        # --- dans une trame ---
        if line == ".":
            # test de fermeture précède l'échappement (v3.6, avis Claude)
            current.closed = True
            current = None
            continue
        body_line = line
        if body_line.startswith(".."):
            body_line = body_line[1:]      # échappement : un point retiré
        if _FUSION_RE.match(body_line):
            warnings.append("WARN_FUSION")   # v3.6, avis Claude
        current.body.append(body_line)

    return frames, rejects, warnings


def apply_op(lines: list[str], op: str, dry_run: bool = True) -> None:
    """2= texte | 3+ texte | 3- | 2~ mot1 -> mot2."""
    m = re.match(r"^(\d+)([=~+-])(?:\s+(.*))?$", op)
    if not m:
        raise RailReject(RejectReport(ErrorCode.E_REF,
                                      f"opération PATCH invalide: {op!r}"))
    n, kind, arg = int(m.group(1)), m.group(2), m.group(3)
    if kind == "=":
        if not (1 <= n <= len(lines)):
            raise RailReject(RejectReport(
                ErrorCode.E_REF, f"ligne {n} inexistante"))
        if not dry_run:
            lines[n - 1] = arg or ""
    elif kind == "+":
        if not (0 <= n <= len(lines)):
            raise RailReject(RejectReport(
                ErrorCode.E_REF, f"insertion après {n} impossible"))
        if not dry_run:
            lines.insert(n, arg or "")
    elif kind == "-":
        if not (1 <= n <= len(lines)):
            raise RailReject(RejectReport(
                ErrorCode.E_REF, f"ligne {n} inexistante"))
        if not dry_run:
            del lines[n - 1]
    else:  # kind == "~"
        # 2~ mot1 -> mot2 : 0 ou N>1 occurrences = E_REF avec nombre
        mm = re.match(r"^(.*?)\s+->\s+(.*)$", arg or "")
        if not mm:
            raise RailReject(RejectReport(
                ErrorCode.E_REF, "op ~ mal formée (mot1 -> mot2 attendu)"))
        old, new = mm.group(1), mm.group(2)
        if not (1 <= n <= len(lines)):
            raise RailReject(RejectReport(
                ErrorCode.E_REF, f"ligne {n} inexistante"))
        count = lines[n - 1].count(old)
        if count != 1:
            raise RailReject(RejectReport(
                ErrorCode.E_REF,
                f"{count} occurrence(s) de {old!r} en ligne {n}"))
        if not dry_run:
            lines[n - 1] = lines[n - 1].replace(old, new, 1)
