#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Batterie du codec CLRC/6 Python (lot P7).

Miroir des batteries Go : les memes regles, les memes rejets, le meme
registre. Une divergence Go <-> Python sur ces cas est un defaut.
"""
import io
import sys
import unittest

sys.path.insert(0, ".")
import clrc6


class TestOpcodes(unittest.TestCase):
    def test_registre_12(self):
        self.assertEqual(len(clrc6.LISTE_BLANCHE), 12)
        for op in clrc6.LISTE_BLANCHE:
            self.assertEqual(clrc6.decoder_opcode(op), op)

    def test_composition(self):
        self.assertEqual(clrc6.encoder_opcode(0, clrc6.INTENT_OBS, clrc6.VERSION_V6), clrc6.OP_PRESENCE_OBS)
        self.assertEqual(clrc6.verbe(clrc6.OP_ERR_REJ), 0x8)
        self.assertEqual(clrc6.intention(clrc6.OP_ERR_REJ), clrc6.INTENT_REJ)
        self.assertEqual(clrc6.version(clrc6.OP_ERR_REJ), clrc6.VERSION_V6)

    def test_version_invalide(self):
        for op in (0x02, 0x01, 0x10):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.decoder_opcode(op)
            self.assertEqual(cm.exception.code, clrc6.E_VERSION)

    def test_non_attribue(self):
        for op in (0x07, 0xB7):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.decoder_opcode(op)
            self.assertEqual(cm.exception.code, clrc6.E_OPCODE)


class TestTrames(unittest.TestCase):
    def test_encodage_exact(self):
        self.assertEqual(
            clrc6.ecrire_trame(clrc6.OP_PRESENCE_OBS, b"{}"),
            bytes([0x00, 0x03, 0x02]) + b"{}")
        self.assertEqual(clrc6.ecrire_hb(), bytes([0x13]))

    def test_aller_retour(self):
        for op in sorted(clrc6.LISTE_BLANCHE - {clrc6.OP_HB}):
            corps = b'{"t":"x"}'
            t = clrc6.lire_trame(io.BytesIO(clrc6.ecrire_trame(op, corps)))
            self.assertFalse(t["hb"])
            self.assertEqual(t["opcode"], op)
            self.assertEqual(t["corps"], corps)

    def test_hb_octet_seul(self):
        t = clrc6.lire_trame(io.BytesIO(bytes([0x13])))
        self.assertTrue(t["hb"])
        self.assertEqual(t["opcode"], clrc6.OP_HB)

    def test_0x13_dans_corps_sans_ambiguite(self):
        corps = b"\x13\x00\x13"
        t = clrc6.lire_trame(io.BytesIO(clrc6.ecrire_trame(clrc6.OP_HB if False else clrc6.OP_PRESENCE_OBS, corps)))
        self.assertEqual(t["corps"], corps)

    def test_premier_octet_invalide(self):
        for octets in (b"", b"\xff", b"\x05{}", b"\x01"):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.lire_trame(io.BytesIO(octets))
            self.assertEqual(cm.exception.code, clrc6.E_FRAME)

    def test_uleb_non_minimal(self):
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.lire_trame(io.BytesIO(bytes([0x00, 0x03, 0x80, 0x00]) + b"{}"))
        self.assertEqual(cm.exception.code, clrc6.E_FRAME)

    def test_uleb_quatre_octets(self):
        corps = b"x" * 100
        entree = bytes([0x00, 0x03, 0x80, 0x80, 0x80, 0x00]) + corps
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.lire_trame(io.BytesIO(entree))
        self.assertEqual(cm.exception.code, clrc6.E_FRAME)

    def test_bornes_corps(self):
        # 1 Mio : accepte
        gros = b"x" * (1 << 20)
        t = clrc6.lire_trame(io.BytesIO(clrc6.ecrire_trame(clrc6.OP_PLAN_REQ, gros)))
        self.assertEqual(len(t["corps"]), 1 << 20)
        # 1 Mio + 1 : rejet a l'encodage
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.ecrire_trame(clrc6.OP_PLAN_REQ, b"x" * ((1 << 20) + 1))
        self.assertEqual(cm.exception.code, clrc6.E_FRAME)
        # corps vide : rejet
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.ecrire_trame(clrc6.OP_PLAN_REQ, b"")
        self.assertEqual(cm.exception.code, clrc6.E_FRAME)

    def test_troncature(self):
        complete = clrc6.ecrire_trame(clrc6.OP_PLAN_REQ, b"x" * 300)
        for coupe in (1, 2, 3, 10, len(complete) - 1):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.lire_trame(io.BytesIO(complete[:coupe]))
            self.assertEqual(cm.exception.code, clrc6.E_FRAME)


class TestEnveloppe(unittest.TestCase):
    def test_locale_minimale(self):
        e = clrc6.decoder_enveloppe(b'{"m":null,"p":{}}', False)
        self.assertIsNone(e["m"])
        self.assertEqual(e["p"], {})

    def test_locale_new(self):
        e = clrc6.decoder_enveloppe(b'{"m":"__NEW__","p":{}}', False)
        self.assertEqual(e["m"], "__NEW__")

    def test_locale_manquants(self):
        for corps in (b"{}", b'{"p":{}}', b'{"m":null}', b"[1]", b"null"):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.decoder_enveloppe(corps, False)
            self.assertEqual(cm.exception.code, clrc6.E_PAYLOAD)

    def test_locale_cle_inconnue(self):
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.decoder_enveloppe(b'{"m":null,"p":{},"o":1}', False)
        self.assertEqual(cm.exception.code, clrc6.E_PAYLOAD)

    def test_locale_placeholders(self):
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.decoder_enveloppe(b'{"m":"__NEXT__","p":{}}', False)
        self.assertEqual(cm.exception.code, clrc6.E_PAYLOAD)
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.decoder_enveloppe(b'{"m":null,"p":{"x":"__NEW__"}}', False)
        self.assertEqual(cm.exception.code, clrc6.E_PAYLOAD)

    def test_locale_non_stricte(self):
        for corps in (b'{"m":1,"p":{}}', b'{"m":"","p":{}}', b'{"m":null,"p":[]}',
                      b'{"m":null,"p":1.5}', b'{"m":null,"m":null,"p":{}}',
                      b'{"m":null,"p":{}} x', b'{"m":null,"p":{}} ]',
                      b'{"m":null,"p":{}}garbage'):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.decoder_enveloppe(corps, False)
            self.assertEqual(cm.exception.code, clrc6.E_PAYLOAD)

    def test_distante_valide(self):
        corps = b'{"m":"M-1","p":{"t":"hello"},"v":6,"s":"01ARZ","i":"p1","q":1,"k":"QQ"}'
        e = clrc6.decoder_enveloppe(corps, True)
        self.assertEqual(e["v"], 6)
        self.assertEqual(e["q"], 1)
        self.assertEqual(e["k"], "QQ")

    def test_distante_version(self):
        corps = b'{"m":null,"p":{},"v":5,"s":"s","i":"i","q":1,"k":"k"}'
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.decoder_enveloppe(corps, True)
        self.assertEqual(cm.exception.code, clrc6.E_VERSION)

    def test_distante_manquants(self):
        base = '{"m":null,"p":{}%s,"s":"s","i":"i","q":1,"k":"k"}'
        for corps in (base % "", base % ',"v":6,"x":1'):
            with self.assertRaises(clrc6.Rejet) as cm:
                clrc6.decoder_enveloppe(corps.encode(), True)
            self.assertIn(cm.exception.code, (clrc6.E_PAYLOAD, clrc6.E_PROFILE))
        # k absent : E_PROFILE
        corps = b'{"m":null,"p":{},"v":6,"s":"s","i":"i","q":1}'
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.decoder_enveloppe(corps, True)
        self.assertEqual(cm.exception.code, clrc6.E_PROFILE)
        # q nul : E_PAYLOAD
        corps = b'{"m":null,"p":{},"v":6,"s":"s","i":"i","q":0,"k":"k"}'
        with self.assertRaises(clrc6.Rejet) as cm:
            clrc6.decoder_enveloppe(corps, True)
        self.assertEqual(cm.exception.code, clrc6.E_PAYLOAD)


class TestPayload(unittest.TestCase):
    def valider(self, op, p, attendu):
        try:
            clrc6.valider_payload(op, p)
            self.assertEqual(attendu, "OK")
        except clrc6.Rejet as r:
            self.assertEqual(attendu, r.code)

    def test_hello(self):
        self.valider(clrc6.OP_PRESENCE_OBS, b'{"t":"hello"}', "OK")

    def test_announce(self):
        self.valider(clrc6.OP_PRESENCE_OBS,
                     b'{"t":"announce","participant":"p","capabilities":["a"]}', "OK")
        self.valider(clrc6.OP_PRESENCE_OBS,
                     b'{"t":"announce","participant":"p","capabilities":[]}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_PRESENCE_OBS,
                     b'{"t":"announce","participant":"p","capabilities":[""]}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_PRESENCE_OBS,
                     b'{"t":"announce","participant":"p","capabilities":[1]}', clrc6.E_PAYLOAD)

    def test_champ_inconnu_manquant(self):
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open","f":1,"x":2}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open"}', clrc6.E_PAYLOAD)

    def test_bornes_entiers(self):
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open","f":0}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open","f":2147483648}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open","f":2147483647}', "OK")
        self.valider(clrc6.OP_EXEC_DEC, b'{"t":"declare","f":1,"progress":101,"expected_state_rev":1}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_EXEC_DEC, b'{"t":"declare","f":1,"progress":100,"expected_state_rev":1}', "OK")
        self.valider(clrc6.OP_EXEC_DEC, b'{"t":"declare","f":1,"progress":0,"expected_state_rev":1}', "OK")

    def test_sous_type_inconnu(self):
        self.valider(clrc6.OP_PRESENCE_OBS, b'{"t":"autre"}', clrc6.E_OPCODE)
        self.valider(clrc6.OP_CRIT_DEC, b'{"t":"open"}', clrc6.E_OPCODE)
        # sous-type d'un autre opcode
        self.valider(clrc6.OP_MISSION_DEC, b'{"t":"pass"}', clrc6.E_OPCODE)

    def test_hb_avec_enveloppe(self):
        self.valider(clrc6.OP_HB, b'{"t":"hello"}', clrc6.E_PAYLOAD)

    def test_grant(self):
        ok = (b'{"t":"grant","grant_id":"g","f":1,"pf":1,"amount_minor":1,'
              b'"currency":"EUR","scope":"call","ttl_seconds":1,"policy_id":"coord-default-v1"}')
        self.valider(clrc6.OP_VERD_DEC, ok, "OK")
        self.valider(clrc6.OP_VERD_DEC, ok.replace(b'"amount_minor":1', b'"amount_minor":0'), clrc6.E_POLICY)
        self.valider(clrc6.OP_VERD_DEC, ok.replace(b'"currency":"EUR"', b'"currency":"USD"'), clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_VERD_DEC, ok.replace(b'"scope":"call"', b'"scope":"global"'), clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_VERD_DEC, ok.replace(b'"ttl_seconds":1', b'"ttl_seconds":0'), clrc6.E_PAYLOAD)

    def test_revision(self):
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open","f":1}', "OK")
        submit = clrc6.OP_PLAN_REQ
        self.valider(submit, b'{"t":"submit","plan":"p","parent_f":1,"expected_state_rev":"__CURRENT__"}', "OK")
        self.valider(submit, b'{"t":"submit","plan":"p","parent_f":1,"expected_state_rev":0}', clrc6.E_PAYLOAD)
        self.valider(submit, b'{"t":"submit","plan":"p","parent_f":1,"expected_state_rev":1.5}', clrc6.E_PAYLOAD)

    def test_placeholder_interdit(self):
        self.valider(clrc6.OP_MISSION_DEC, b'{"t":"close","decision_ref":"__NEXT__"}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_MISSION_DEC, b'{"t":"close","decision_ref":"__SIGN__"}', clrc6.E_PAYLOAD)
        self.valider(clrc6.OP_MISSION_DEC, b'{"t":"close","decision_ref":"__CURRENT__"}', clrc6.E_PAYLOAD)

    def test_doublon_cle(self):
        self.valider(clrc6.OP_CRIT_OBS, b'{"t":"open","t":"open","f":1}', clrc6.E_PAYLOAD)


if __name__ == "__main__":
    unittest.main(verbosity=1)