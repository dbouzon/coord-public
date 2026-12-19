# Copyright © 2026 Denis Bouzon | SPDX-License-Identifier: AGPL-3.0-only
"""Batterie de conformite TCC v0.2 - point d entree (reference independante).

Le code de la reference vit dans le paquet coord_rail11_stack (deplace depuis
coord-rail/coord_rail11_stack.py, mission #170). Les vecteurs et les tests
sont inchanges.

Execution depuis la racine du depot :
    PYTHONPATH=coord-rail:preuves python3 -m coord_rail11_stack.batterie
"""
import sys
import unittest

import coord_rail11_stack  # noqa: E402


def main() -> int:
    suite = unittest.defaultTestLoader.loadTestsFromModule(coord_rail11_stack)
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    return 0 if result.wasSuccessful() else 1


if __name__ == "__main__":
    sys.exit(main())
