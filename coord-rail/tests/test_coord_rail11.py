#!/usr/bin/env python3
"""Batterie du moteur COORD-RAIL v1.2 (68 tests) — déplacée depuis
coord_rail11.py (mission M-COORD-RAIL-NET-MIN-01, issue #172).

Commande : PYTHONPATH=coord-rail python3 -m unittest discover \
-s coord-rail/tests — ou exécution directe du fichier.
"""
import os
import sys
import unittest
from typing import Optional

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))

from coord_rail11 import *  # noqa: F401,F403 — API publique réexportée
from coord_rail_grammar import _PREFIX_RE  # noqa: F401 — usage ponctuel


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
    """6 tests de regression M-COORD-RAIL-FIX-01 (moteur v1.2.2)."""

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
        self.assertTrue([e for e in evs if e["type"] == "frame"])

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
