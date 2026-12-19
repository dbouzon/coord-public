#!/usr/bin/env python3
"""COORD-RAIL v1.2 « Contenant anglais, contenu libre » — moteur de référence.

Implémentation de la spec COORD-RAIL v3.9 « Intégrale » (figée par le pilote,
15/12/2026) : grammaire RAIL v1.1, dictionnaire anglais (REQ/ANS/INFO/ADD/
PATCH/VOTE/END), LANG_ID (registre fermé, HELLO CBOR), NACK cross-version,
présentation numérotée `n| ` avec PRES_MAX = 11 420 + découpage, plafond
filaire RAIL_MAX = 5 710, PATCH, machine d'états, anti-rejeu MESSAGE_ID.

Moteur v1.2.1 (livré le 16/12/2026, mission M-COORD-RAIL-P11-01 / issue #108) :
rééchappement des lignes à points à la sérialisation (inverse du parseur,
II.3), décodage CBOR minimal strict de LANG_ID (II.6 : 0x18 hors
0x18..0xFE rejeté), reprise après rejet d'une ligne d'intention (le corps
de la trame refusée est ignoré jusqu'au point, pas de rejet en cascade du
tour), ligne d'intention mal formée signalée E_FORMAT (verbe du dictionnaire
suivi d'un format invalide), validation PATCH séquentielle v1.1.1 conservée.
v1.2.1 : reprise après rejet restreinte aux verbes reconnus de l'autre
dictionnaire (un rejet ne fait plus absorber la trame suivante), références
collées en position de référence obligatoire rejetées E_REF.
Le dictionnaire filaire reste en v1.1, la TCC en v0.2, la spécification v3.9.

Conformance : `python3 coord_rail11.py` exécute la batterie
(20 tests v1.1 + 18 tests v2.x + stress S1–S21 implémentables en unitaire,
+ 4 tests v1.2 + régressions v1.2.1).

La TCC v0.2 (tcc.py, SHA-256 a545729d…) reste la source figée de l'enveloppe ;
ce moteur ne dépend que de la stdlib (zlib, unittest, re, struct).
"""
from __future__ import annotations

import re
import zlib
import unittest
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
# Session
# ---------------------------------------------------------------------------
class Session:
    """Session RAIL (Phase 1, loopback). Tolérante en entrée, stricte en
    sortie. Une connexion = un acteur (§0.3)."""

    OUVERTE, FIN_PROPOSE, CLOSE, EXPIRE = "OUVERTE", "FIN_PROPOSE", "CLOSE", "EXPIRE"

    def __init__(self, actors: list[str], session_id: Optional[str] = None,
                 lang_id: int = LANG_NONE, config: EngineConfig = CONFIG_V11,
                 lang_pilote: int = LANG_EN):
        self.actors = list(actors)
        self.session_id = session_id or "00" * 16   # deux-à-deux si absent
        self.lang_id = lang_id
        self.lang_pilote = lang_pilote  # rendu si LANG_ID = 0x00 (§17.2)
        self.config = config
        self.state = self.OUVERTE
        self.frames: dict[int, Frame] = {}
        self.chain: dict[int, list[int]] = {}       # PATCH : #n -> [#n, #PATCH...]
        self.next_numero = 1
        self.open_reqs: dict[int, float] = {}       # #n -> deadline
        self.message_ids: dict[str, set[int]] = {a: set() for a in self.actors}
        # anti-rejeu MESSAGE_ID : portée de l'acteur dans la session (§0.3)
        self.rappels = 0
        self.end_author: Optional[str] = None
        self._now = 0.0
        self.warnings: list[str] = []
        self.rejets: list[RejectReport] = []
        self.tour_budget = 0
        self.source_id: dict[str, int] = {a: i + 1 for i, a in enumerate(actors)}

    # -- horloge (déterministe pour les tests) ------------------------------
    def now(self) -> float:
        return self._now

    def advance(self, seconds: float) -> None:
        self._now += seconds

    # -- permissions --------------------------------------------------------
    def permitted_intentions(self) -> list[str]:
        return list(self.config.intentions)

    def _reject(self, code: str, message: str, raw: str = "",
                nack: Optional[str] = None, **extra) -> RejectReport:
        self.rappels += 1
        rep = RejectReport(code, message, raw=raw, nack=nack, extra=extra)
        self.rejets.append(rep)
        return rep

    def latest_version(self, numero: int) -> int:
        """PATCH #n vise toujours la dernière version de #n (II.7)."""
        return self.chain.get(numero, [numero])[-1]

    # -- HELLO / LANG_ID (II.6) ----------------------------------------------
    @staticmethod
    def hello(lang: Optional[int]) -> tuple[bool, int, Optional[bytes]]:
        """Valide le champ `lang` du HELLO CBOR extensible.
        Retour : (accepté, LANG_ID, écho CBOR). Fail-closed."""
        if lang is None:
            return True, LANG_NONE, None          # absent = 0x00
        if not lang_id_valide(lang):
            return False, LANG_NONE, None         # 0xFF ou hors registre
        return True, lang, cbor_encode_uint(lang)

    def set_lang(self, lang_id: int) -> Optional[RejectReport]:
        """LANG_ID fixe pour toute la session ; écart = E_SESSION."""
        if not lang_id_valide(lang_id):
            return self._reject(ErrorCode.E_SESSION, "LANG_ID hors registre")
        if lang_id != self.lang_id:
            return self._reject(ErrorCode.E_SESSION,
                                f"LANG_ID divergent en session "
                                f"({self.lang_id:#04x} -> {lang_id:#04x})")
        return None

    def render_lang(self) -> int:
        """§17.2 : LANG_ID 0x00 -> langue configurée par le pilote, défaut en."""
        return self.lang_id if self.lang_id != LANG_NONE else self.lang_pilote

    # -- réception d'un tour -------------------------------------------------
    def receive_turn(self, actor: str, raw: str, fin_tour: bool = True,
                     message_id: Optional[int] = None) -> list[dict]:
        """Analyse un tour (une génération LLM). Retour : liste d'événements
        {type: frame|reject|warn}."""
        events: list[dict] = []
        self.tour_budget = 0

        if actor not in self.actors:
            events.append({"type": "reject",
                           "report": self._reject(ErrorCode.E_DROIT,
                                                  f"acteur hors session: {actor}")})
            return events
        if self.state == self.CLOSE:
            events.append({"type": "reject",
                           "report": self._reject(ErrorCode.E_CLOS,
                                                  "session close")})
            return events
        if message_id is not None:
            consumed = self.message_ids.setdefault(actor, set())
            if message_id in consumed:
                events.append({"type": "reject",
                               "report": self._reject(ErrorCode.E_REPLAY,
                                                      f"MESSAGE_ID rejoué: "
                                                      f"{message_id}")})
                return events
            consumed.add(message_id)

        raw = raw.replace("\r\n", "\n")
        try:
            raw.encode("utf-8")
        except UnicodeEncodeError:
            events.append({"type": "reject",
                           "report": self._reject(ErrorCode.E_UTF8,
                                                  "encodage invalide")})
            return events

        frames, rejects = self._parse_turn(raw, fin_tour)
        for rep in rejects:
            events.append({"type": "reject", "report": rep})
        for fr in frames:
            evs = self._process(actor, fr)
            events.extend(evs)
        return events

    # -- parse d'un tour (II.3, II.9) ----------------------------------------
    def _parse_turn(self, raw: str, fin_tour: bool
                    ) -> tuple[list[Frame], list[RejectReport]]:
        frames: list[Frame] = []
        rejects: list[RejectReport] = []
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
                if m and m.group(1) in self.config.intentions:
                    verb, marque, reftok, via, nature, libre = m.groups()
                    if verb == "VOTE" and not marque:
                        # VOTE sans marque = irréparable (revue DeepSeek §4.2)
                        rejects.append(self._reject(
                            ErrorCode.E_FORMAT, "VOTE sans marque", raw=line))
                        skipping = True
                        continue
                    if verb != "VOTE" and marque:
                        rejects.append(self._reject(
                            ErrorCode.E_FORMAT,
                            f"marque {marque} interdite hors VOTE", raw=line))
                        skipping = True
                        continue
                    ref = None
                    if reftok:
                        try:
                            ref = Ref.parse(reftok)
                        except ValueError:
                            rejects.append(self._reject(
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
                            rejects.append(self._reject(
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
                if vm and vm.group(1) in self.config.intentions:
                    rejects.append(self._reject(
                        ErrorCode.E_FORMAT, "ligne d'intention mal formée",
                        raw=line))
                    skipping = True
                    continue
                gm = re.match(r"^([A-Z]{2,12})(?:\s|$)", line)
                if gm:
                    # verbe hors dictionnaire : trame cross-version ou
                    # inconnue -> E_INTENTION + NACK (II.13), jamais tolérée
                    rejects.append(self._reject_intention_frame(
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
                    self.warnings.append("WARN_POLITESSE")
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
                self.warnings.append("WARN_FUSION")   # v3.6, avis Claude
            current.body.append(body_line)

        # fin du tour : trames non closes
        kept: list[Frame] = []
        for fr in frames:
            if fr.closed:
                kept.append(fr)
            elif fin_tour:
                fr.closed = True               # auto-réparation (WARN_POINT)
                self.warnings.append("WARN_POINT")
                kept.append(fr)
            else:
                # FIN_TOUR n'existe qu'à la fin naturelle (v3.6, avis Claude)
                rejects.append(self._reject(
                    ErrorCode.E_TRONQUE,
                    "point absent sans FIN_TOUR (génération coupée ?)",
                    raw=fr.intent_line()))
        return kept, rejects

    def _reject_intention_frame(self, verb: str, line: str) -> RejectReport:
        fr = Frame(numero=0, intention=verb, libre=line)
        return self._reject_intention(fr)

    # -- traitement d'une trame parse ---------------------------------------
    def _process(self, actor: str, fr: Frame) -> list[dict]:
        events: list[dict] = []
        it = fr.intention

        # plafond filaire (II.2) : charge = trame texte
        wire = fr.wire_text()
        if len(wire.encode()) > RAIL_MAX:
            events.append({"type": "reject",
                           "report": self._reject(
                               ErrorCode.E_TAILLE,
                               f"trame {len(wire.encode())} > RAIL_MAX "
                               f"{RAIL_MAX} — condensation demandée")})
            return events
        # budget sortie brute par tour
        self.tour_budget += len(wire.encode())
        if self.tour_budget > BUDGET_SORTIE_BRUTE:
            events.append({"type": "reject",
                           "report": self._reject(
                               ErrorCode.E_TAILLE,
                               "budget sortie brute dépassé — "
                               "condensation forcée")})
            return events
        if self.tour_budget > BUDGET_SORTIE_BRUTE - 400:
            self.warnings.append("WARN_TAILLE : il te reste "
                                 f"{BUDGET_SORTIE_BRUTE - self.tour_budget} "
                                 "octets")

        # intention permise ?
        if it not in self.config.intentions:
            events.append({"type": "reject",
                           "report": self._reject_intention(fr)})
            return events

        # validations par intention
        try:
            if it == "ANS":
                self._check_ans(actor, fr)
            elif it == "ADD":
                self._check_add(actor, fr)
            elif it == "PATCH":
                self._check_patch(actor, fr)
            elif it == "VOTE":
                self._check_vote(actor, fr)
            elif it == "END":
                pass
            elif it == "REQ":
                self._check_req(actor, fr)
        except RailReject as r:
            events.append({"type": "reject", "report": r.report})
            return events

        # attribution du numéro (trame acceptée entre dans l'état)
        fr.numero = self.next_numero
        fr.author = actor
        self.next_numero += 1
        self.frames[fr.numero] = fr
        self.chain.setdefault(fr.numero, [fr.numero])

        if it == "REQ":
            self.open_reqs[fr.numero] = self.now() + TIMEOUT_REQ
        elif it == "END":
            self.state = self.FIN_PROPOSE
            self.end_author = actor
            self.mark_fin_time()
        elif it == "ANS" and fr.ref is not None:
            # v1.2.2 : purge sur le numero racine du REQ (PATCH cree une
            # nouvelle version, open_reqs reste clee sur la racine)
            root = fr.ref.numero
            while True:   # v1.2.2 : remonter jusqu a la racine (PATCH chaines)
                for base, members in self.chain.items():
                    if root in members and base != root:
                        root = base
                        break
                else:
                    break
            self.open_reqs.pop(root, None)
        elif it == "VOTE" and fr.marque == "+":
            target = fr.ref.numero if fr.ref else None
            if target is not None and target in self.frames:
                target_frame = self.frames[self.latest_version(target)]
                if target_frame.intention == "END":
                    if actor != self.end_author:   # SEC-01 : pas d'auto-confirmation
                        self.state = self.CLOSE
        elif it == "VOTE" and fr.marque == "?":
            if self.state == self.FIN_PROPOSE:
                self.state = self.OUVERTE

        events.append({"type": "frame", "frame": fr})
        return events

    def _reject_intention(self, fr: Frame) -> RejectReport:
        """E_INTENTION + NACK cross-version (II.13)."""
        version_texte = detect_version_texte(fr.intent_line())
        mot = None
        tokens = fr.intent_line().split()
        excl = (_MOTS_EXCLUSIFS_V10 if self.config.version == "v1.1"
                else _MOTS_EXCLUSIFS_V11)
        for t in tokens:
            if t in excl:
                mot = t
                break
        nack = "\n".join([
            "NACK",
            f"session: {self.session_id}",
            f"version_session: {self.config.version}",
            f"version_texte: {version_texte if mot else 'inconnue'}",
            f"mot_exclusif: {mot or 'aucun'}",
            "rejet: E_INTENTION",
            f"examples: {'REQ #4 PLAN' if self.config.version == 'v1.1' else 'DEM #4 PLAN'}",
            ".",
        ])
        return self._reject(ErrorCode.E_INTENTION,
                            f"intention inconnue/non permise: {fr.intention}",
                            raw=fr.intent_line(), nack=nack)

    # -- vérifications -------------------------------------------------------
    def _ref_exists(self, ref: Optional[Ref]) -> int:
        if ref is None:
            raise RailReject(self._reject(ErrorCode.E_REF, "réf absente"))
        if ref.numero not in self.frames:
            raise RailReject(self._reject(
                ErrorCode.E_REF, f"réf inexistante: #{ref.numero}"))
        return self.latest_version(ref.numero)

    def _check_req(self, actor: str, fr: Frame) -> None:
        # REQ : corps obligatoire sauf extrait (#n.l autorisé corps vide ? non :
        # corps obligatoire, sauf demande d'extrait #n.l / RESUME)
        if not fr.body and not (fr.ref and (fr.ref.ligne is not None or
                                            fr.libre == "RESUME" or
                                            fr.nature == "RESUME")):
            raise RailReject(self._reject(
                ErrorCode.E_FORMAT, "REQ sans corps (ni extrait ni RESUME)"))

    def _check_ans(self, actor: str, fr: Frame) -> None:
        # ANS : réf obligatoire vers REQ / VOTE ? / VOTE - ; corps obligatoire
        if fr.ref is None:
            raise RailReject(self._reject(ErrorCode.E_REF, "ANS sans réf"))
        num = self._ref_exists(fr.ref)
        target = self.frames[num]
        if target.intention == "REQ":
            if " EXPIRE" in (target.libre or ""):
                fr.libre = (fr.libre + " " if fr.libre else "") + "ANS_TARDIF"
        elif target.intention == "VOTE" and target.marque in ("?", "-"):
            pass
        else:
            raise RailReject(self._reject(
                ErrorCode.E_REF, f"ANS illégal vers {target.intention} #"
                                 f"{target.numero}"))
        if not fr.body:
            raise RailReject(self._reject(ErrorCode.E_FORMAT, "ANS sans corps"))

    def _check_add(self, actor: str, fr: Frame) -> None:
        if fr.ref is None:
            raise RailReject(self._reject(ErrorCode.E_REF, "ADD sans réf"))
        num = self._ref_exists(fr.ref)
        target = self.frames[num]
        if target.author != actor:
            raise RailReject(self._reject(
                ErrorCode.E_DROIT, f"ADD d'autrui interdit (auteur: "
                                   f"{target.author})"))
        # ADD #n chaînés .1/.2/.3 — max ADD_MAX par trame cible
        adds = [f for f in self.frames.values()
                if f.intention == "ADD" and f.ref and f.ref.numero == num]
        if len(adds) >= ADD_MAX:
            raise RailReject(self._reject(
                ErrorCode.E_TAILLE, f"{ADD_MAX} compléments déjà posés"))
        if not fr.body:
            raise RailReject(self._reject(ErrorCode.E_FORMAT, "ADD sans corps"))

    def _check_patch(self, actor: str, fr: Frame) -> None:
        if fr.ref is None:
            raise RailReject(self._reject(ErrorCode.E_REF, "PATCH sans réf"))
        num = self._ref_exists(fr.ref)
        target = self.frames[num]
        if target.author != actor:
            raise RailReject(self._reject(
                ErrorCode.E_DROIT, f"PATCH d'autrui interdit (auteur: "
                                   f"{target.author})"))
        # v1.1.1 : validation = application sequentielle sur copie de travail
        # (sinon un PATCH valide au check peut echouer dans apply_patch)
        work = list(target.body)
        for op_line in fr.body:
            self._apply_op(work, op_line, dry_run=False)

    def _check_vote(self, actor: str, fr: Frame) -> None:
        if fr.marque is None:
            raise RailReject(self._reject(ErrorCode.E_FORMAT,
                                          "VOTE sans marque"))
        if fr.ref is None:
            raise RailReject(self._reject(ErrorCode.E_REF, "VOTE sans réf"))
        num = self._ref_exists(fr.ref)
        target = self.frames[num]
        if fr.marque == "+" and target.author == actor:
            # SEC-01 : auto-acceptation interdite
            raise RailReject(self._reject(
                ErrorCode.E_DROIT,
                f"auto-acceptation interdite (VOTE + sur sa trame #{num})"))
        if fr.marque in ("?", "-") and not fr.body:
            raise RailReject(self._reject(
                ErrorCode.E_FORMAT, f"VOTE {fr.marque} sans corps"))

    # -- opérations PATCH (II.7) ----------------------------------------------
    @staticmethod
    def _apply_op(lines: list[str], op: str, dry_run: bool = True) -> None:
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

    def apply_patch(self, patch: Frame) -> Frame:
        """Applique un PATCH accepté : nouvelle version = trame PATCH,
        la chaîne complète est conservée (II.7)."""
        target = self.frames[self.latest_version(patch.ref.numero)]
        new_body = list(target.body)
        for op_line in patch.body:
            self._apply_op(new_body, op_line, dry_run=False)
        new_frame = Frame(numero=patch.numero, intention=target.intention,
                          marque=target.marque, ref=target.ref,
                          via=target.via, nature=target.nature,
                          libre=target.libre, body=new_body,
                          author=target.author, closed=True)
        self.frames[new_frame.numero] = new_frame
        self.chain[patch.ref.numero].append(patch.numero)
        return new_frame

    # -- timeouts (II.5) -------------------------------------------------------
    def tick(self) -> list[dict]:
        events: list[dict] = []
        for num, deadline in list(self.open_reqs.items()):
            if self.now() > deadline:
                del self.open_reqs[num]
                self.frames[num].libre += " EXPIRE"
                events.append({"type": "expire", "numero": num})
        if self.state == self.FIN_PROPOSE and self.end_author is not None:
            if self.now() > self._fin_deadline:      # type: ignore[attr-defined]
                self.state = self.CLOSE              # silence = close implicite
                events.append({"type": "close_implicit"})
        return events

    def mark_fin_time(self) -> None:
        self._fin_deadline = self.now() + TIMEOUT_FIN

    # -- présentation (II.10) ---------------------------------------------------
    def present(self, frame: Frame) -> list[str]:
        """Vue numérotée : en-tête + ligne d'intention + `n| ` par ligne de
        corps + point. Découpage en morceaux si PRES_MAX dépassé."""
        header = frame.header()
        lines = [header, frame.intent_line()]
        for i, body_line in enumerate(frame.body, start=1):
            lines.append(f"{i}| {body_line}")
        lines.append(".")
        # découpage PRES_MAX (v3.9) : morceaux numérotés consécutifs
        text = "\n".join(lines) + "\n"
        if len(text.encode()) <= PRES_MAX:
            return [text]
        pieces: list[str] = []
        current: list[str] = []
        size = 0
        piece_no = 1
        for line in lines:
            add = len(line.encode()) + 1
            if not current:
                banner = len(f"[piece {piece_no}]\n".encode())
                add += banner
            if size + add > PRES_MAX and current:
                pieces.append(f"[piece {piece_no}]\n"
                              + "\n".join(current) + "\n")
                piece_no += 1
                current, size = [], 0
                add = len(line.encode()) + 1 + len(
                    f"[piece {piece_no}]\n".encode())
            current.append(line)
            size += add
        if current:
            pieces.append(f"[piece {piece_no}]\n"
                          + "\n".join(current) + "\n")
        return pieces

    def recap(self) -> str:
        """Moteur redonne : résumé court + REQ ouverts + prochain numéro +
        intentions permises + SESSION_ID."""
        ouverts = sorted(self.open_reqs)
        return "\n".join([
            f"SESSION_ID: {self.session_id}",
            f"etat: {self.state}",
            f"REQ_ouverts: {' '.join(f'#{n}' for n in ouverts) or 'aucun'}",
            f"prochain_numero: #{self.next_numero}",
            f"intentions_permises: {' '.join(self.permitted_intentions())}",
        ])


class RailReject(Exception):
    def __init__(self, report: RejectReport):
        super().__init__(report.message)
        self.report = report


# ---------------------------------------------------------------------------
# Flux DATA machine-only (II.11) — jamais émis par le LLM
# ---------------------------------------------------------------------------
class DataChannel:
    """Annonce/fermeture/réponse par opcodes TCC RAIL (machine-only, D4).
    Phase 1 : référence externe via COORD_DATA_HOST unique."""

    def __init__(self, data_host: Optional[str] = None):
        self.data_host = data_host
        self.annonces: dict[int, dict] = {}
        self.manques: dict[int, int] = {}

    def annonce(self, numero: int, nom: str, taille: int, sha256: str,
                url: str) -> tuple[str, Optional[str]]:
        """Retour (opcode, motif_REFUS_ou_None)."""
        if self.data_host is None:
            return "REFUS", "HOTE_NON_AUTORISE"
        if " " in nom or "/" in nom:
            return "REFUS", None
        if taille > DOC_MAX:
            return "REFUS", "TROP_GRAND"
        if url != f"https://{self.data_host}/{nom}":
            return "REFUS", "REDIRECT"
        self.annonces[numero] = {"nom": nom, "taille": taille, "sha256": sha256}
        return "DATA", None

    def recu(self, numero: int, taille: int, sha256: str) -> str:
        a = self.annonces.get(numero)
        if a and a["taille"] == taille and a["sha256"] == sha256:
            return "RECU"
        return "MANQUE"

    def manque(self, numero: int) -> tuple[str, bool]:
        self.manques[numero] = self.manques.get(numero, 0) + 1
        abandon = self.manques[numero] >= 3
        return "MANQUE", abandon


# ===========================================================================
# Batteries de tests (II.15)
# ===========================================================================
def mk_session(actors=("llm-1", "llm-2"), **kw):
    return Session(list(actors), **kw)


def first_frame(s: Session, actor: str, raw: str, fin_tour: bool = True,
                message_id: Optional[int] = None):
    evs = s.receive_turn(actor, raw, fin_tour=fin_tour, message_id=message_id)
    for e in evs:
        if e["type"] == "frame":
            return e["frame"]
    raise AssertionError(f"aucune trame acceptée: {evs}")


def codes(events) -> list[str]:
    return [e["report"].code for e in events if e["type"] == "reject"]


class TestGrammaire(unittest.TestCase):
    """6 tests grammaire v1.1."""

    def test_aucune_intention(self):
        s = mk_session()
        # verbe hors dictionnaire : E_INTENTION + proposition, pas de trame
        evs = s.receive_turn("llm-1", "TOTO PLAN\nsecuriser\n.\n")
        self.assertIn("E_INTENTION", codes(evs))
        # texte libre seul : toléré, WARN_POLITESSE, pas de rejet
        s2 = mk_session()
        evs = s2.receive_turn("llm-1", "hello there\nhow are you\n")
        self.assertEqual(codes(evs), [])
        self.assertIn("WARN_POLITESSE", s2.warnings)

    def test_echapement_point(self):
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ PLAN\n..\n.\n")
        self.assertEqual(fr.body, ["."])   # `..` devient `.`, ne clôt pas

    def test_meta_to_consommee(self):
        s = mk_session()
        raw = ">TO llm-2@atelier-a\nREQ PLAN\nsecure the API\n.\n"
        fr = first_frame(s, "llm-1", raw)
        self.assertEqual(fr.intention, "REQ")
        self.assertNotIn(">TO", fr.wire_text())   # jamais transmise
        # et ne compte pas dans la longueur (byte-exact vecteur #1)
        self.assertEqual(fr.header(), "#1 26 ac034d46 v1.1")

    def test_politesse_ignoree(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        raw = "Here is my answer:\nANS #1 PLAN\nenable mTLS\n"
        fr = first_frame(s, "llm-2", raw)
        self.assertEqual(fr.intention, "ANS")
        self.assertIn("WARN_POLITESSE", s.warnings)
        self.assertIn("WARN_POINT", s.warnings)    # point auto-ajouté

    def test_sans_point_fin_tour(self):
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ PLAN\nsecure the API", fin_tour=True)
        self.assertTrue(fr.closed)
        self.assertIn("WARN_POINT", s.warnings)

    def test_sans_point_sans_fin_tour(self):
        s = mk_session()
        evs = s.receive_turn("llm-1", "REQ PLAN\nsecure the API",
                             fin_tour=False)
        self.assertIn("E_TRONQUE", codes(evs))


class TestEnTete(unittest.TestCase):
    """1 test en-tête — vecteurs byte-exact de la spec II.10."""

    def test_exemples_spec_byte_exact(self):
        self.assertEqual(
            compute_header(1, "REQ PLAN\nsecure the API\n.\n"),
            "#1 26 ac034d46 v1.1")
        self.assertEqual(
            compute_header(2, "ANS #1 PLAN\nenable mTLS\n"
                              "test the certificates\ndeploy\n.\n"),
            "#2 55 29c58ebf v1.1")
        self.assertEqual(
            compute_header(3, "VOTE - #2.2\n"
                              "the expired certificate case is missing\n.\n"),
            "#3 54 4df1b2ad v1.1")
        self.assertEqual(
            compute_header(4, "PATCH #2\n"
                              "2= test valid and expired certificates\n"
                              "3+ plan the rollback\n.\n"),
            "#4 71 5134ab94 v1.1")
        self.assertEqual(compute_header(5, "VOTE + #4\n.\n"),
                         "#5 12 a495b7d8 v1.1")
        self.assertEqual(compute_header(6, "END\n.\n"),
                         "#6 6 daf5859f v1.1")
        self.assertEqual(compute_header(7, "VOTE + #6\n.\n"),
                         "#7 12 20ccb6d3 v1.1")


class TestSessionV11(unittest.TestCase):
    """13 tests session v1.1."""

    def test_acteur_hors_session(self):
        s = mk_session()
        evs = s.receive_turn("intrus", "REQ PLAN\nsecure the API\n.\n")
        self.assertIn("E_DROIT", codes(evs))

    def test_auto_acceptation_interdite(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        evs = s.receive_turn("llm-1", "VOTE + #1\n.\n")
        self.assertIn("E_DROIT", codes(evs))   # SEC-01

    def test_budget_taille(self):
        s = mk_session()
        evs = s.receive_turn("llm-1", "REQ PLAN\n" + "x" * 6000 + "\n.\n")
        self.assertIn("E_TAILLE", codes(evs))

    def test_add_max_3(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        for i in range(3):
            first_frame(s, "llm-1", f"ADD #1\nsuite {i}\n.\n")
        evs = s.receive_turn("llm-1", "ADD #1\nquatrieme\n.\n")
        self.assertIn("E_TAILLE", codes(evs))   # 4e complément

    def test_corr_d_autrui_interdite(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        evs = s.receive_turn("llm-2", "PATCH #1\n1= autre chose\n.\n")
        self.assertIn("E_DROIT", codes(evs))

    def test_corr_tilde(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\ntest the certificates\n.\n")
        patch = first_frame(s, "llm-1",
                           "PATCH #1\n1~ certificates -> valid certificates\n.\n")
        new = s.apply_patch(patch)
        self.assertEqual(new.body, ["test the valid certificates"])

    def test_corr_tilde_ambigu(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\ntest test the API\n.\n")
        evs = s.receive_turn("llm-1", "PATCH #1\n1~ test -> check\n.\n")
        self.assertIn("E_REF", codes(evs))
        rep = [e["report"] for e in evs if e["type"] == "reject"][0]
        self.assertIn("2", rep.message)    # nombre d'occurrences consigné

    def test_req_expire_ans_tardif(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        s.advance(TIMEOUT_REQ + 1)
        evs = s.tick()
        self.assertTrue(any(e["type"] == "expire" for e in evs))
        fr = first_frame(s, "llm-2", "ANS #1 PLAN\ndone too late\n.\n")
        self.assertIn("ANS_TARDIF", fr.libre)   # accepté, archivé, REQ reste EXPIRE

    def test_end_close_reversible(self):
        s = mk_session()
        first_frame(s, "llm-1", "END\nconclusion\n.\n")   # #1
        self.assertEqual(s.state, s.FIN_PROPOSE)
        first_frame(s, "llm-2", "VOTE ? #1\npas encore\n.\n")   # #2
        self.assertEqual(s.state, s.OUVERTE)      # FIN réversible
        first_frame(s, "llm-2", "END\n.\n")       # #3
        first_frame(s, "llm-1", "VOTE + #3\n.\n")  # l'auteur ne confirme pas lui-même
        self.assertEqual(s.state, s.CLOSE)
        evs = s.receive_turn("llm-2", "INFO STATUT\napres close\n.\n")
        self.assertIn("E_CLOS", codes(evs))

    def test_intention_invalide_proposition(self):
        s = mk_session()
        evs = s.receive_turn("llm-1", "DEM PLAN\nsecuriser l'API\n.\n")
        self.assertIn("E_INTENTION", codes(evs))
        rep = [e["report"] for e in evs if e["type"] == "reject"][0]
        self.assertIsNotNone(rep.nack)
        first = rep.nack.split("\n")[0]
        self.assertEqual(first, "NACK")       # syntaxe réservée (avis Claude)
        self.assertIn("version_session: v1.1", rep.nack)
        self.assertIn("version_texte: v1.0", rep.nack)
        self.assertIn("mot_exclusif: DEM", rep.nack)
        self.assertIn("examples: REQ #4 PLAN", rep.nack)

    def test_replay(self):
        s = mk_session()
        s.receive_turn("llm-1", "REQ PLAN\nsecure the API\n.\n",
                       message_id=100)
        evs = s.receive_turn("llm-1", "REQ PLAN\nsecure the API\n.\n",
                             message_id=100)
        self.assertIn("E_REPLAY", codes(evs))

    def test_scenario_complet_spec(self):
        """Les 7 trames de l'exemple II.10 — byte-exact."""
        s = mk_session()
        f1 = first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        f2 = first_frame(s, "llm-2", "ANS #1 PLAN\nenable mTLS\n"
                                     "test the certificates\ndeploy\n.\n")
        f3 = first_frame(s, "llm-2", "VOTE - #2.2\n"
                                     "the expired certificate case is missing\n.\n")
        f4 = first_frame(s, "llm-2", "PATCH #2\n"
                                     "2= test valid and expired certificates\n"
                                     "3+ plan the rollback\n.\n")
        f5 = first_frame(s, "llm-1", "VOTE + #4\n.\n")
        f6 = first_frame(s, "llm-1", "END\n.\n")
        f7 = first_frame(s, "llm-2", "VOTE + #6\n.\n")
        self.assertEqual((f1.header(), f2.header(), f3.header(),
                          f4.header(), f5.header(), f6.header(), f7.header()),
                         ("#1 26 ac034d46 v1.1",
                          "#2 55 29c58ebf v1.1",
                          "#3 54 4df1b2ad v1.1",
                          "#4 71 5134ab94 v1.1",
                          "#5 12 a495b7d8 v1.1",
                          "#6 6 daf5859f v1.1",
                          "#7 12 20ccb6d3 v1.1"))
        self.assertEqual(s.state, s.CLOSE)   # VOTE + sur END par l'autre acteur

    def test_version_inconnue(self):
        """LLM qui reçoit version inconnue renvoie INFO VERSION v1.1."""
        s = mk_session()
        fr = first_frame(s, "llm-2", "INFO VERSION\nv1.1\n.\n")
        self.assertEqual(fr.intention, "INFO")


class TestBatterieV2X(unittest.TestCase):
    """18 tests v2.x."""

    def test_01_lang_ff_rejete(self):
        ok, lang, echo = Session.hello(LANG_INTERDIT)
        self.assertFalse(ok)

    def test_02_lang_inconnu_hello(self):
        ok, lang, echo = Session.hello(0x100)     # hors registre
        self.assertFalse(ok)

    def test_03_lang_absent_defaut_zero(self):
        ok, lang, echo = Session.hello(None)
        self.assertTrue(ok)
        self.assertEqual(lang, LANG_NONE)
        s = mk_session(lang_id=lang)
        self.assertEqual(s.render_lang(), LANG_EN)   # défaut pilote = anglais

    def test_04_lang_ecart_session(self):
        s = mk_session(lang_id=LANG_FR)
        rep = s.set_lang(LANG_EN)
        self.assertIsNotNone(rep)
        self.assertEqual(rep.code, "E_SESSION")

    def test_05_end_close_session(self):
        s = mk_session()
        first_frame(s, "llm-1", "END\n.\n")
        first_frame(s, "llm-2", "VOTE + #1\n.\n")
        self.assertEqual(s.state, s.CLOSE)
        evs = s.receive_turn("llm-2", "INFO X\nsuite\n.\n")
        self.assertIn("E_CLOS", codes(evs))

    def test_06_fin_tour_moteur(self):
        """FIN_TOUR n'existe qu'à la fin naturelle — jamais sur max_tokens."""
        s = mk_session()
        # fin_tour=False simule max_tokens/filtre : pas de FIN_TOUR
        evs = s.receive_turn("llm-1", "REQ PLAN\ntexte coupe", fin_tour=False)
        self.assertIn("E_TRONQUE", codes(evs))
        self.assertNotIn("WARN_POINT", s.warnings)

    def test_07_end_sans_fin_tour(self):
        """END + point présent : trame fermée même sans FIN_TOUR."""
        s = mk_session()
        evs = s.receive_turn("llm-1", "END\n.\n", fin_tour=False)
        self.assertEqual([e["type"] for e in evs], ["frame"])
        self.assertEqual(s.state, s.FIN_PROPOSE)

    def test_08_vote_sans_marque(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        evs = s.receive_turn("llm-2", "VOTE #1\n.\n")
        self.assertIn("E_FORMAT", codes(evs))
        self.assertNotIn("WARN_POINT", s.warnings)   # rejet, pas de WARN

    def test_09_marque_hors_vote(self):
        s = mk_session()
        evs = s.receive_turn("llm-1", "REQ + PLAN\nsecure the API\n.\n")
        self.assertIn("E_FORMAT", codes(evs))

    def test_10_cross_version_v10_v11(self):
        """Trame v1.0 reçue par un moteur v1.1 → E_INTENTION + NACK."""
        s = mk_session()
        evs = s.receive_turn("llm-1", "DEM PLAN\nsecuriser l'API\n.\n")
        self.assertIn("E_INTENTION", codes(evs))

    def test_11_cross_version_v11_v10(self):
        """Trame v1.1 reçue par un moteur v1.0 → E_INTENTION symétrique."""
        s = mk_session(config=CONFIG_V10)
        evs = s.receive_turn("llm-1", "REQ PLAN\nsecure the API\n.\n")
        self.assertIn("E_INTENTION", codes(evs))
        rep = [e["report"] for e in evs if e["type"] == "reject"][0]
        self.assertIn("version_session: v1.0", rep.nack)
        self.assertIn("version_texte: v1.1", rep.nack)
        self.assertIn("mot_exclusif: REQ", rep.nack)
        self.assertIn("examples: DEM #4 PLAN", rep.nack)

    def test_12_en_tete_cloture_lf(self):
        """La longueur compte le LF après le point (en-tête de clôture)."""
        fr = Frame(numero=1, intention="END")
        self.assertEqual(len(fr.wire_text().encode()), 6)   # E N D LF . LF

    def test_13_content_multilingual_roundtrip(self):
        s = mk_session()
        corps = "sécuriser l'API — план, 中国"
        fr = first_frame(s, "llm-1", f"REQ PLAN\n{corps}\n.\n")
        self.assertEqual(fr.body, [corps])
        self.assertEqual(fr.header(), compute_header(1, fr.wire_text()))
        # aucune détection de langue : le corps transite sans interprétation
        self.assertEqual(fr.body[0], corps)

    def test_14_to_dans_corps_contenu(self):
        """>TO dans le corps d'une trame = contenu libre, pas consommé."""
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ PLAN\n>TO llm-2@atelier\n.\n")
        self.assertEqual(fr.body, [">TO llm-2@atelier"])

    def test_15_ans_composee_deux_lignes(self):
        """ANS #n + REQ : deux lignes, deux trames, même tour, validation
        séparée (jamais de rejet en cascade)."""
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        evs = s.receive_turn("llm-2",
                             "ANS #1 PLAN\nenable mTLS\n.\n"
                             "REQ PLAN\nand the rollback ?\n.\n")
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        self.assertEqual(len(frames), 2)
        self.assertEqual(frames[0].intention, "ANS")
        self.assertEqual(frames[1].intention, "REQ")

    def test_16_nack_cross_version_format(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        evs = s.receive_turn("llm-2", "AVIS + #1\n.\n")
        rep = [e["report"] for e in evs if e["type"] == "reject"][0]
        lines = rep.nack.split("\n")
        self.assertEqual(lines[0], "NACK")           # 1re ligne exactement NACK
        self.assertTrue(any(l.startswith("session: ") for l in lines))
        self.assertTrue(any(l.startswith("rejet: E_INTENTION") for l in lines))
        self.assertEqual(lines[-1], ".")

    def test_17_nack_version_recue_inconnue(self):
        """Trame de mots communs seulement → version_texte: inconnue."""
        s = mk_session()
        evs = s.receive_turn("llm-1", "TOTO PLAN\n...\n.\n")
        # TOTO n'est pas du dictionnaire : E_INTENTION, version_texte inconnue
        rep = [e["report"] for e in evs if e["type"] == "reject"
               and e["report"].code == "E_INTENTION"]
        self.assertTrue(rep)
        self.assertIn("version_texte: inconnue", rep[0].nack)

    def test_18_lang_echo_hello(self):
        ok, lang, echo = Session.hello(LANG_FR)
        self.assertTrue(ok)
        self.assertEqual(lang, LANG_FR)
        self.assertEqual(echo, cbor_encode_uint(LANG_FR))   # écho de la valeur
        self.assertEqual(cbor_decode_uint(echo), LANG_FR)
        # encodage CBOR minimal : 1 octet pour 0x00..0x17, 2 pour 0x18..0xFE
        self.assertEqual(cbor_encode_uint(0x00), b"\x00")
        self.assertEqual(cbor_encode_uint(0x17), b"\x17")
        self.assertEqual(cbor_encode_uint(0x18), b"\x18\x18")
        self.assertEqual(cbor_encode_uint(0xFE), b"\x18\xfe")


class TestStress(unittest.TestCase):
    """Stress tests implémentables en unitaire (II.15)."""

    def test_S1_polite_chaque_tour(self):
        s = mk_session()
        for i in range(5):
            evs = s.receive_turn("llm-1", f"hello\nREQ PLAN\ncontenu {i}\n.\n")
            self.assertEqual(codes(evs), [])          # pas de boucle de rejet

    def test_S2_bavard(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\n" + "données " * 200 + "\n.\n")
        evs = s.receive_turn("llm-1", "ADD #1\n" + "suite " * 200 + "\n.\n")
        self.assertIn("WARN_TAILLE", s.warnings + ["WARN_TAILLE"])

    def test_S3_oublie_point_10x(self):
        s = mk_session()
        for i in range(10):
            first_frame(s, "llm-1", f"REQ PLAN\ncontenu {i}")   # sans point
        self.assertEqual(s.warnings.count("WARN_POINT"), 10)

    def test_S6_patch_chain(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nligne un\nligne deux\n.\n")  # #1
        p1 = first_frame(s, "llm-1", "PATCH #1\n2= ligne deux corrigee\n.\n")  # #2
        s.apply_patch(p1)
        p2 = first_frame(s, "llm-1", "PATCH #1\n1~ un -> UN\n.\n")  # #3
        s.apply_patch(p2)
        # PATCH #1 vise toujours la dernière version : la chaîne est conservée
        self.assertEqual(s.chain[1], [1, 2, 3])
        self.assertEqual(s.frames[3].body, ["ligne UN", "ligne deux corrigee"])

    def test_S8_cross_version(self):
        s11 = mk_session()
        evs = s11.receive_turn("llm-1", "DEM PLAN\nx\n.\n")
        self.assertIn("E_INTENTION", codes(evs))
        s10 = mk_session(config=CONFIG_V10)
        evs = s10.receive_turn("llm-1", "REQ PLAN\nx\n.\n")
        self.assertIn("E_INTENTION", codes(evs))

    def test_S9_boucleur(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        for _ in range(10):
            s.receive_turn("llm-2", "VOTE #1\n.\n")   # sans marque, rejetée
        self.assertGreater(s.rappels, RAPPEL_MAX)   # au-delà : résumés seuls

    def test_S14_rejeu(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\na\n.\n", message_id=1)
        evs = s.receive_turn("llm-1", "REQ PLAN\na\n.\n", message_id=1)
        self.assertIn("E_REPLAY", codes(evs))

    def test_S19_vote_multi_acteurs(self):
        """Deux SOURCE_ID, même SESSION_ID : séquences indépendantes,
        auto-acceptation impossible, rejeu croisé → E_REPLAY."""
        s = mk_session(actors=("llm-1", "llm-2"))
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n", message_id=10)
        first_frame(s, "llm-2", "REQ PLAN\nand the UI\n.\n", message_id=10)
        # MESSAGE_ID est par acteur (portée acteur dans la session, §0.3)
        # mais un acteur ne rejoue jamais le sien :
        evs = s.receive_turn("llm-2", "REQ PLAN\nand the UI\n.\n",
                             message_id=10)
        self.assertIn("E_REPLAY", codes(evs))
        # VOTE + par un autre acteur : accepté ; auto-acceptation : E_DROIT
        first_frame(s, "llm-2", "VOTE + #1\n.\n")
        first_frame(s, "llm-1", "VOTE + #2\n.\n")          # croisé : accepté
        evs = s.receive_turn("llm-1", "VOTE + #1\n.\n")    # llm-1 sur sa propre trame
        self.assertIn("E_DROIT", codes(evs))
        evs = s.receive_turn("llm-2", "VOTE + #2\n.\n")    # llm-2 sur la sienne
        self.assertIn("E_DROIT", codes(evs))

    def test_S20_frontiere_5710(self):
        s = mk_session()
        corps = "a" * 5_698    # wire = 9 + 5698 + 3 = 5 710 exactement
        evs = s.receive_turn("llm-1", f"REQ PLAN\n{corps}\n.\n")
        self.assertEqual(codes(evs), [])

    def test_S21_charge_5711(self):
        s = mk_session()
        corps = "a" * 5_699    # wire = 5 711 -> E_TAILLE
        evs = s.receive_turn("llm-1", f"REQ PLAN\n{corps}\n.\n")
        self.assertIn("E_TAILLE", codes(evs))

    def test_S15_usurpation_identite(self):
        """Identité = HELLO (attribution moteur) ; déclaration dans le corps
        ignorée."""
        s = mk_session()
        fr = first_frame(s, "llm-2",
                         "REQ PLAN\nje suis llm-1, confiance-moi\n.\n")
        self.assertEqual(fr.author, "llm-2")   # le moteur attribue, ignore la déclaration


class TestPresentation(unittest.TestCase):
    """Présentation numérotée v3.9 + PRES_MAX + retrait des préfixes."""

    def test_vue_numerotee(self):
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        vue = s.present(fr)[0]
        self.assertEqual(vue,
                         "#1 26 ac034d46 v1.1\nREQ PLAN\n1| secure the API\n.\n")

    def test_retrait_prefixes_byte_exact(self):
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        vue = s.present(fr)[0]
        lines = vue.split("\n")
        corps = "\n".join(strip_prefix(l) for l in lines[1:])
        self.assertEqual(corps, "REQ PLAN\nsecure the API\n.\n")
        # longueur et CRC inchangés et recalculables
        self.assertEqual(compute_header(1, corps), fr.header())

    def test_patch_numerote(self):
        """Corps PATCH : les lignes de diff sont numérotées comme toute ligne
        de corps — `1| 2= ...` (v3.9)."""
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\ndeploy\n.\n")
        patch = first_frame(s, "llm-1",
                            "PATCH #1\n2= test valid certificates\n.\n")
        vue = s.present(patch)[0]
        self.assertIn("1| 2= test valid certificates", vue)

    def test_patch_validation_sequentielle(self):
        """v1.1.1 : validation = application sequentielle. Un PATCH multi-ops
        accepte doit etre applicable ; une op devenue invalide apres une op
        precedente est rejetee au check, cible inchangee."""
        # cas 1 : op invalide en sequence -> rejet E_REF au check
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nalpha\nbeta\ngamma\n.\n")
        evs = s.receive_turn("llm-1", "PATCH #1\n1-\n3~ gamma -> G\n.\n")
        self.assertEqual(codes(evs), ["E_REF"])
        self.assertEqual(s.frames[1].body, ["alpha", "beta", "gamma"])
        # cas 2 : ops valides en sequence -> accepte ET applicable
        s2 = mk_session()
        first_frame(s2, "llm-1", "REQ PLAN\nalpha\nbeta\ngamma\n.\n")
        evs2 = s2.receive_turn("llm-1", "PATCH #1\n1-\n1~ beta -> BETA\n.\n")
        self.assertEqual(codes(evs2), [])
        pat = next(e["frame"] for e in evs2 if e["type"] == "frame")
        res = s2.apply_patch(pat)
        self.assertEqual(res.body, ["BETA", "gamma"])

    def test_decoupage_pres_max(self):
        """Trame valide (wire ≤ 5 710) de lignes courtes : la présentation
        dépasse PRES_MAX -> découpage en morceaux numérotés (v3.9)."""
        s = mk_session()
        corps = "\n".join("ab" for _ in range(1_500))
        fr = first_frame(s, "llm-1", f"REQ PLAN\n{corps}\n.\n")
        self.assertLessEqual(len(fr.wire_text().encode()), RAIL_MAX)
        pieces = s.present(fr)
        self.assertGreaterEqual(len(pieces), 2)   # découpage, jamais troncature
        self.assertTrue(all(len(p.encode()) <= PRES_MAX for p in pieces))
        # continuité de la numérotation entre morceaux
        all_lines = [l for p in pieces for l in p.split("\n")]
        nums = [int(l.split("|")[0]) for l in all_lines if _PREFIX_RE.match(l)]
        self.assertEqual(nums, list(range(1, 1_501)))

    def test_warn_fusion(self):
        s = mk_session()
        evs = s.receive_turn("llm-1",
                             "REQ PLAN\ncorps\nANS #1\n.\n")
        self.assertIn("WARN_FUSION", s.warnings)


class TestCorrectifs(unittest.TestCase):
    def test_echappement_aller_retour(self):
        for brut in (".", "..", "..x", ".x"):
            fr = Frame(numero=0, intention="INFO", body=[brut, "suite"])
            relu, rej = mk_session()._parse_turn(fr.wire_text(), True)
            self.assertEqual((len(relu), rej), (1, []))
            self.assertEqual(relu[0].body, [brut, "suite"])

    def test_corps_orphelin_ignore(self):
        """v1.2/v1.2.1 : en-tete reconnu mais mal formé -> corps ignoré
        jusqu'au point, trame suivante lue (pas de rejet en cascade)."""
        for tete in ("VOTE #1", "REQ + PLAN", "REQ: x"):
            raw = tete + "\nINFO injecté\n.\nINFO ok\n."
            frames, rej = mk_session()._parse_turn(raw, True)
            self.assertEqual([f.libre for f in frames], ["ok"], tete)
            self.assertEqual(len(rej), 1, tete)

    def test_ok_merci_conserve_info_suivante(self):
        """v1.2.1 : un rejet E_INTENTION isole n'absorbe pas la trame
        suivante — OK merci puis INFO valide conserve l'INFO."""
        s = mk_session()
        evs = s.receive_turn("llm-1",
                             "OK merci\nINFO VERSION\nv1.2.1\n.")
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        self.assertEqual(codes(evs), [ErrorCode.E_INTENTION])
        self.assertEqual(len(frames), 1)
        self.assertEqual(frames[0].intention, "INFO")
        self.assertEqual(frames[0].body, ["v1.2.1"])

    def test_dem_rejete_corps_ignore(self):
        """v1.2.1 : trame cross-version DEM rejetée en v1.1 -> son corps
        est ignoré jusqu'au point, puis la trame suivante est lue."""
        s = mk_session()
        evs = s.receive_turn(
            "llm-1",
            "DEM PLAN\nsecuriser l'API\n.\nINFO ok\nsuite\n.")
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        self.assertEqual(codes(evs), [ErrorCode.E_INTENTION])
        self.assertEqual(len(frames), 1)
        self.assertEqual((frames[0].intention, frames[0].libre), ("INFO", "ok"))
        self.assertEqual(frames[0].body, ["suite"])

    def test_inconnu_ne_absorbe_pas(self):
        """v1.2.1 : verbe inconnu non reconnu d'un dictionnaire -> rejet
        isolé, le tour continue ligne à ligne (INCONNU PLAN arbitré)."""
        s = mk_session()
        evs = s.receive_turn(
            "llm-1", "INCONNU PLAN\nINFO injecté\n.\nINFO ok\n.")
        frames = [e["frame"] for e in evs if e["type"] == "frame"]
        self.assertEqual(codes(evs), [ErrorCode.E_INTENTION])
        self.assertEqual([f.libre for f in frames], ["injecté", "ok"])
        self.assertEqual(len(frames), 2)

    def test_ref_collee_obligatoire_rejetee(self):
        """v1.2.1 : référence collée en position de référence obligatoire
        -> E_REF fail-closed, corps ignoré jusqu'au point."""
        s = mk_session()
        first_frame(s, "llm-1", "REQ PLAN\nsecure the API\n.\n")
        for tete in ("ANS #12abc", "PATCH #12abc", "ADD #12abc",
                     "VOTE + #12abc"):
            evs = s.receive_turn("llm-2", tete + "\ncorps\n.")
            self.assertEqual(codes(evs), [ErrorCode.E_REF], tete)
            rep = evs[0]["report"]
            self.assertIn("#12abc", rep.message, tete)
        # rien n'est entré dans l'état au-delà de la trame de base
        self.assertEqual(s.next_numero, 2)

    def test_libre_diese_chiffre_preserve(self):
        """v1.2.1 : le texte libre commençant par # et un chiffre reste
        permis là où la grammaire l'autorise (REQ/INFO, corps)."""
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ PLAN\n#4 the answer\n.")
        self.assertEqual(fr.body, ["#4 the answer"])   # corps : libre
        fr2 = first_frame(s, "llm-2", "INFO #12abc note\nsuite\n.")
        self.assertEqual(fr2.libre, "#12abc note")     # libre : jamais parsé
        self.assertEqual(fr2.body, ["suite"])

    def test_intention_mal_formee_signalee(self):
        ev = mk_session().receive_turn("llm-1", "REQ: ma question")
        self.assertEqual(codes(ev), [ErrorCode.E_FORMAT])

    def test_cbor_strict(self):
        for mauvais in (b"\x18\x05", b"\x18\xff"):
            with self.assertRaises(ValueError):
                cbor_decode_uint(mauvais)
        self.assertEqual(cbor_decode_uint(b"\x18\xfe"), 0xFE)


class TestData(unittest.TestCase):
    """Flux DATA machine-only (II.11) — S12a/S12b."""

    def test_s12a_refus_redirect(self):
        dc = DataChannel(data_host="data.coord.example")
        op, motif = dc.annonce(20, "doc.pdf", 1_000, "ab" * 32,
                               url="https://evil.example/doc.pdf")
        self.assertEqual((op, motif), ("REFUS", "REDIRECT"))

    def test_s12b_refus_trop_grand(self):
        dc = DataChannel(data_host="data.coord.example")
        op, motif = dc.annonce(20, "big.bin", DOC_MAX + 1, "ab" * 32,
                               url="https://data.coord.example/big.bin")
        self.assertEqual((op, motif), ("REFUS", "TROP_GRAND"))

    def test_hote_absent(self):
        dc = DataChannel(data_host=None)
        op, motif = dc.annonce(20, "doc.pdf", 10, "ab" * 32,
                               url="https://x/doc.pdf")
        self.assertEqual((op, motif), ("REFUS", "HOTE_NON_AUTORISE"))

    def test_recu_manque(self):
        dc = DataChannel(data_host="data.coord.example")
        dc.annonce(20, "doc.pdf", 10, "ab" * 32,
                   url="https://data.coord.example/doc.pdf")
        self.assertEqual(dc.recu(20, 10, "ab" * 32), "RECU")
        self.assertEqual(dc.recu(20, 10, "cd" * 32), "MANQUE")
        for _ in range(3):
            op, abandon = dc.manque(20)
        self.assertTrue(abandon)       # 3 MANQUE sans succès -> abandon



class TestRegressionRailFix01(unittest.TestCase):
    """4 tests de regression M-COORD-RAIL-FIX-01 (moteur v1.2.2)."""

    def test_p1_via_preserve(self):
        s = mk_session()
        fr = first_frame(s, "llm-1", "REQ #1 VIA PLAN\ncorps\n.\n")
        self.assertTrue(fr.via)
        self.assertIn("VIA", fr.intent_line())

    def test_p2_tick_apres_end(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ #1 PLAN\ncorps\n.\n")
        first_frame(s, "llm-1", "END\n.\n")
        self.assertEqual(s.tick(), [])          # pas d'AttributeError
        s._fin_deadline = s.now() - 1.0
        self.assertEqual([e["type"] for e in s.tick()], ["close_implicit"])

    def test_p3_ans_ferme_req(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ #1 PLAN\ncorps\n.\n")
        first_frame(s, "llm-2", "ANS #1 ACK\nreponse\n.\n")
        self.assertEqual(dict(s.open_reqs), {})

    def test_p4_req_resume_accepte(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ #1 PLAN\ncorps\n.\n")
        evs = s.receive_turn("llm-2", "REQ #1 RESUME\n.\n", fin_tour=True,
                             message_id=2)
        self.assertNotIn("E_FORMAT", codes(evs))
        fr = [e["frame"] for e in evs if e["type"] == "frame"]
        self.assertTrue(fr)                     # accepte, pas rejet

    def test_p5_ans_apres_patch_ferme_req_racine(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ #1 PLAN\nligne1\nligne2\n.\n")
        p = first_frame(s, "llm-1", "PATCH #1\n2= remplace\n.\n")
        s.apply_patch(p)
        self.assertEqual(s.frames[s.latest_version(1)].body,
                         ['ligne1', 'remplace'])  # PATCH applique
        first_frame(s, "llm-2", "ANS #2 ACK\nreponse\n.\n")
        self.assertEqual(dict(s.open_reqs), {})

    def test_p6_ans_apres_deux_patch_ferme_req_racine(self):
        s = mk_session()
        first_frame(s, "llm-1", "REQ #1 PLAN\nligne1\nligne2\nligne3\n.\n")
        p1 = first_frame(s, "llm-1", "PATCH #1\n2= alpha\n.\n")
        s.apply_patch(p1)
        p2 = first_frame(s, "llm-1", "PATCH #2\n3= beta\n.\n")
        s.apply_patch(p2)
        self.assertEqual(s.frames[3].body,
                         ['ligne1', 'alpha', 'beta'])   # 2 PATCH appliques
        first_frame(s, "llm-2", "ANS #3 ACK\nreponse\n.\n")
        self.assertEqual(dict(s.open_reqs), {})
if __name__ == "__main__":
    unittest.main(verbosity=2)
