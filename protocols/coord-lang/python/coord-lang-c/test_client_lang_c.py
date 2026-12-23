# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Vérification du client dans un processus Python indépendant."""
import json
import os
from pathlib import Path
import subprocess
import sys
import unittest

from hote_lang_c import AppliLangC

CLIENT = Path(__file__).with_name("client_lang_c.py")


class ClientExterne(unittest.TestCase):
    def test_decouverte_depot_et_refus_lecture(self):
        app = AppliLangC()
        app.demarrer()
        try:
            env = dict(os.environ, COORD_JETON_HEX=app.jeton.hex())
            base = [sys.executable, str(CLIENT), "--host", "127.0.0.1",
                    "--machine", "cli", "--connecteur", app.carte_connecteur["adresse"]]
            def lancer(*args):
                return subprocess.run(base + list(args), env=env, capture_output=True,
                                      text=True, timeout=15)
            envoi = lancer("envoyer", "--depart", "alice@cli",
                           "--arrivee", "bob@vps", "--texte", "été 🦜")
            self.assertEqual(envoi.returncode, 0, envoi.stderr)
            self.assertEqual(json.loads(envoi.stdout)["statuts"], ["DEPOSE"])
            self.assertEqual(app.hote.taille_file("bob@vps"), 1)
            # Une nouvelle session sans autorisation ne doit rien retirer.
            retrait = lancer("recevoir", "--adresse", "bob@vps")
            self.assertNotEqual(retrait.returncode, 0)
            self.assertEqual(app.hote.taille_file("bob@vps"), 1)
        finally:
            app.fermer()

    def test_jeton_invalide(self):
        env = dict(os.environ, COORD_JETON_HEX="00")
        r = subprocess.run([sys.executable, str(CLIENT), "--host", "127.0.0.1",
                            "--machine", "cli", "--connecteur", "langc@vps",
                            "recevoir", "--adresse", "bob@vps"], env=env,
                           capture_output=True, text=True, timeout=5)
        self.assertNotEqual(r.returncode, 0)


if __name__ == "__main__":
    unittest.main()
