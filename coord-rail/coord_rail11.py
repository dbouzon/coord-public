#!/usr/bin/env python3
"""COORD-RAIL v1.2 « Contenant anglais, contenu libre » — moteur de session.

Découpage mission M-COORD-RAIL-NET-MIN-01 (issue #172) : grammaire, parsing
pur, sérialisation et validation PATCH vivent dans coord_rail_grammar.py ;
ce module conserve la session, les transitions, les permissions,
l'anti-rejeu MESSAGE_ID, le flux DATA et mk_session. L'API publique
(Frame, Ref, ErrorCode, compute_header, CONFIG_V11…) est réexportée :
les imports existants (référence TCC, tests) ne changent pas.

Moteur v1.2.1, dictionnaire v1.1, TCC v0.2, spécification v3.9 (figés).
La TCC (tcc.py) reste la source figée de l'enveloppe.

Conformance : PYTHONPATH=coord-rail python3 -m unittest discover \
-s coord-rail/tests (68 tests). Le moteur n'est plus auto-testé en
exécution directe.
"""
from __future__ import annotations

from typing import Optional

from coord_rail_grammar import *  # noqa: F401,F403 — réexport API publique
from coord_rail_grammar import apply_op, nack_intention, parse_turn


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

    # -- parse d'un tour (II.3, II.9) — parsing pur délégué à la grammaire
    def _parse_turn(self, raw: str, fin_tour: bool
                    ) -> tuple[list[Frame], list[RejectReport]]:
        frames, rejects, warnings = parse_turn(
            raw, self.config.intentions,
            lambda verb, line: nack_intention(
                verb, line, self.session_id, self.config.version))
        self.rappels += len(rejects)
        self.rejets.extend(rejects)
        self.warnings.extend(warnings)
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
        """E_INTENTION + NACK cross-version (II.13) — construction pure
        déléguée à la grammaire (nack_intention).
        """
        rep = nack_intention(fr.intention, fr.intent_line(),
                             self.session_id, self.config.version)
        self.rappels += 1
        self.rejets.append(rep)
        return rep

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

    # -- opérations PATCH (II.7) : validation pure déplacée dans la grammaire
    _apply_op = staticmethod(apply_op)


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
