#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Tests du registre T0 (SPEC-ARCH-HUB-01 v0.6, #83). stdlib uniquement."""

import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import registre as R  # noqa: E402


QUOTAS = {"t2": {"gemini/": {"appels": 3, "entree": 100, "sortie": 50,
                             "concurrence": 1}}}
AGREGES = {"gemini/": {"appels": 4, "entree": 1000, "sortie": 1000}}


def ouvrir(id_appel, tentative=1, consommateur="t2", destination="gemini/",
           corps=None, entree=10, sortie=5, empreinte_paquet="paq1"):
    return R.Registre.ouvrir_appel  # non utilisé, voir methode de test


class BaseRegistre(unittest.TestCase):

    def setUp(self):
        self.tmp = tempfile.mkdtemp(prefix="test-registre-")
        os.environ["COORD_MAGASIN_CLE"] = "cle-de-test-du-magasin-32-caracteres"
        self.chemin = os.path.join(self.tmp, "registre.db")
        self.reg = R.Registre(self.chemin)

    def ouvrir(self, id_appel, tentative=1, consommateur="t2",
               destination="gemini/", empreinte_corps=None, entree=10,
               sortie=5, empreinte_paquet="paq1"):
        return self.reg.ouvrir_appel(
            id_appel, consommateur, destination, "gemini/xyz", tentative,
            empreinte_paquet,
            empreinte_corps or ("paq1|corps" if empreinte_corps is None
                                else empreinte_corps),
            QUOTAS, AGREGES, entree, sortie)

    def appel_complet(self, id_appel, sortie_texte="reponse"):
        self.ouvrir(id_appel)
        self.reg.en_cours(id_appel)
        self.reg.terminer(id_appel, "gemini/xyz-reel", 8, 4,
                          {"id": id_appel, "texte": sortie_texte})

    def test_cycle_nominal(self):
        self.ouvrir("a1")
        self.assertEqual(self.reg.etat_appel("a1", "t2")["etat"], "reserve")
        self.reg.en_cours("a1")
        self.reg.terminer("a1", "gemini/xyz-reel", 8, 4, {"texte": "ok"})
        etat = self.reg.etat_appel("a1", "t2")
        self.assertEqual(etat["etat"], "termine")
        self.assertEqual(etat["usage_entree"], 8)
        self.assertEqual(etat["modele_reel"], "gemini/xyz-reel")
        resultat = self.reg.resultat("a1", "t2")
        self.assertEqual(resultat["texte"], "ok")

    def test_idempotence_conflit(self):
        self.ouvrir("a1", empreinte_corps="corpsA")
        # même clé, empreinte différente => conflit, aucun second appel
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a1", empreinte_corps="corpsB")
        self.assertEqual(ctx.exception.type, "IDEMPOTENCY_CONFLICT")

    def test_idempotence_resultat_disponible(self):
        self.appel_complet("a1")
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a1")
        self.assertEqual(ctx.exception.type, "RESULTAT_DISPONIBLE")

    def test_idempotence_resultat_purge(self):
        self.appel_complet("a1")
        self.reg.purger(maintenant=R.time.time() + 25 * 3600)
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a1")
        self.assertEqual(ctx.exception.type, "RESULTAT_PURGE")

    def test_tentative_non_autorisee(self):
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a2", tentative=2)
        self.assertEqual(ctx.exception.type, "TENTATIVE_NON_AUTORISEE")

    def test_relance_autorisee_usage_unique(self):
        self.ouvrir("a1")
        self.reg.en_cours("a1")
        self.reg.indeterminer("a1")
        self.reg.resoudre("a1", "autoriser_nouvel_appel")
        # tentative 2 acceptée
        self.ouvrir("a1-t2", tentative=2, empreinte_corps="corpsA")
        # rejeu de la même autorisation => refus
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a1-t2b", tentative=2, empreinte_corps="corpsA2")
        self.assertEqual(ctx.exception.type, "TENTATIVE_NON_AUTORISEE")

    def test_quota_appels_fenetre(self):
        self.ouvrir("a1")
        self.ouvrir("a2")
        self.ouvrir("a3")
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a4")
        self.assertEqual(ctx.exception.type, "QUOTA_DEPASSE")

    def test_quota_absent_fail_closed(self):
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a1", consommateur="inconnu")
        self.assertEqual(ctx.exception.type, "QUOTA_ABSENT")

    def test_quota_entree(self):
        self.ouvrir("a1", entree=60)
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a2", entree=60)
        self.assertEqual(ctx.exception.type, "QUOTA_DEPASSE")

    def test_plafond_agrege(self):
        quotas2 = {"t2": {"gemini/": {"appels": 3, "entree": 100,
                                      "sortie": 50, "concurrence": 1}},
                   "qualif": {"gemini/": {"appels": 3, "entree": 100,
                                         "sortie": 50, "concurrence": 1}}}
        self.reg.ouvrir_appel("a1", "t2", "gemini/", "gemini/x", 1,
                              "p1", "c1", quotas2,
                              {"gemini/": {"appels": 2, "entree": 1000,
                                            "sortie": 1000}}, 10, 5)
        self.reg.ouvrir_appel("b1", "qualif", "gemini/", "gemini/x", 1,
                              "p2", "c2", quotas2,
                              {"gemini/": {"appels": 2, "entree": 1000,
                                            "sortie": 1000}}, 10, 5)
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.reg.ouvrir_appel("a2", "t2", "gemini/", "gemini/x", 1,
                                  "p3", "c3", quotas2,
                                  {"gemini/": {"appels": 2, "entree": 1000,
                                                "sortie": 1000}}, 10, 5)
        self.assertEqual(ctx.exception.type, "QUOTA_DEPASSE")

    def test_concurrence(self):
        self.ouvrir("a1")
        self.reg.en_cours("a1")
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a2")
        self.assertEqual(ctx.exception.type, "QUOTA_DEPASSE")

    def test_indetermine_suspension_couple(self):
        for i, ida in enumerate(("i1", "i2", "i3")):
            self.ouvrir(ida, empreinte_paquet="paq" + str(i))
            self.reg.en_cours(ida)
            self.reg.indeterminer(ida)
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.ouvrir("a-suivant")
        self.assertEqual(ctx.exception.type, "DESTINATION_SUSPENDUE")

    def test_quarantaine_et_resolutions(self):
        self.ouvrir("i1", empreinte_paquet="pq1")
        self.reg.en_cours("i1")
        self.reg.indeterminer("i1")
        quarantaine = self.reg.quarantaine()
        self.assertEqual(len(quarantaine), 1)
        self.assertEqual(quarantaine[0]["id_appel"], "i1")
        # consommer sans réponse conservée => impossible
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.reg.resoudre("i1", "consommer_tel_quel")
        self.assertEqual(ctx.exception.type, "DECISION_IMPOSSIBLE")
        # abandonner => résolu, notifiable, acquittable
        self.reg.resoudre("i1", "abandonner")
        self.assertEqual(self.reg.etat_appel("i1", "t2")["etat"],
                         "resolu_abandonne")
        a_notifier = self.reg.appels_a_notifier("t2")
        self.assertEqual(len(a_notifier), 1)
        self.reg.acquitter("i1", "t2", "deposee")
        self.assertEqual(self.reg.appels_a_notifier("t2"), [])
        # l'indéterminé résolu ne suspend plus
        self.ouvrir("a-suivant")

    def test_magasin_chiffre_et_journaux_sans_contenu(self):
        self.appel_complet("a1", sortie_texte="secret-de-reponse")
        brut = open(self.chemin, "rb").read()
        self.assertNotIn(b"secret-de-reponse", brut)
        resultat = self.reg.resultat("a1", "t2")
        self.assertEqual(resultat["texte"], "secret-de-reponse")

    def test_magasin_sans_cle_fail_closed(self):
        os.environ["COORD_MAGASIN_CLE"] = ""
        reg2 = R.Registre(self.chemin + "2")
        reg2.ouvrir_appel("a1", "t2", "gemini/", "gemini/x", 1, "p", "c",
                          QUOTAS, AGREGES, 10, 5)
        reg2.en_cours("a1")
        with self.assertRaises(R.ErreurRegistre) as ctx:
            reg2.terminer("a1", "gemini/x", 8, 4, {"texte": "ok"})
        self.assertEqual(ctx.exception.type, "CLE_MAGASIN_INVALIDE")

    def test_purge_preserve_quarantaine(self):
        self.ouvrir("i1", empreinte_paquet="pq1")
        self.reg.en_cours("i1")
        self.reg.indeterminer("i1")
        self.reg.purger(maintenant=R.time.time() + 40 * 24 * 3600)
        # l'indéterminé survit à la purge
        self.assertEqual(len(self.reg.quarantaine()), 1)

    def test_corps_canonique(self):
        self.assertEqual(R.corps_canonique({"b": 1, "a": [2, "x"]}),
                         b'{"a":[2,"x"],"b":1}')
        with self.assertRaises(R.ErreurRegistre):
            R.corps_canonique({"x": 1.5})

    def test_purge_etat_idempotence_30j(self):
        self.appel_complet("a1")
        n_mag, n_etat = self.reg.purger(
            maintenant=R.time.time() + 31 * 24 * 3600)
        self.assertGreaterEqual(n_etat, 1)
        with self.assertRaises(R.ErreurRegistre) as ctx:
            self.reg.etat_appel("a1", "t2")
        self.assertEqual(ctx.exception.type, "ROUTE_INCONNUE")


if __name__ == "__main__":
    unittest.main(verbosity=2)
