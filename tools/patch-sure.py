#!/usr/bin/env python3
# patch-sure.py — remplacement d'ancre UNIQUE avec verification syntaxique.
# Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Raison d'etre (M-COORD-OUTILS-01, pilote 04/12/2026) : eviter la classe
# d'erreurs des patches passes par heredoc/argv (echappement perdus, ancres
# multi-lignes reconstruites, patch "applique" en realite absent).
#
# Les ancres et remplacements sont lus dans des FICHIERS (jamais en argv) :
#   patch-sure.py <fichier> <ancre.txt> <remplacement.txt> [--n N]
#     remplace N occurrences (defaut 1 ; --n 0 = verifier l absence).
#   patch-sure.py --region <fichier> <depuis.txt> <jusqua.txt> <rempl.txt>
#     remplace le texte situe ENTRE les deux ancres (ancres conservees),
#     pour les blocs ou une ancre de fin unique existe.
#
# Garanties : unicite verifiee AVANT ecriture ; ecriture atomique
# (.tmp puis rename) ; verification syntaxique APRES ecriture
# (node --check pour .js, gofmt -e pour .go) ; sur echec, restauration
# du fichier original et sortie 1. Aucun fichier modifie si une ancre
# est introuvable.

import os
import subprocess
import sys
import tempfile


def lire(chemin):
    with open(chemin, encoding="utf-8") as f:
        return f.read()


def verifier(chemin):
    """Verifie la syntaxe du fichier ; retourne (ok, message)."""
    if chemin.endswith(".js"):
        r = subprocess.run(["node", "--check", chemin],
                           capture_output=True, text=True)
        return r.returncode == 0, r.stderr.strip()
    if chemin.endswith(".go"):
        r = subprocess.run(["gofmt", "-e", chemin],
                           capture_output=True, text=True)
        if r.returncode != 0 or r.stderr.strip():
            return False, r.stderr.strip()
        return True, ""
    return True, ""


def main():
    args = sys.argv[1:]
    region = False
    if args and args[0] == "--region":
        region = True
        args = args[1:]
    n = 1
    if "--n" in args:
        i = args.index("--n")
        n = int(args[i + 1])
        args = args[:i] + args[i + 2:]
    if len(args) != (4 if region else 3):
        print("usage : patch-sure.py [--region] <fichier> <ancre(s).txt> "
              "[<ancre-fin>.txt] <remplacement.txt> [--n N]", file=sys.stderr)
        return 2

    if region:
        chemin, dep, fin, remp = args
    else:
        chemin, dep, remp = args

    original = lire(chemin)
    a = lire(dep)
    r = lire(remp)
    if region:
        b = lire(fin)
        if original.count(a) != 1:
            print("[ANCRE] depart %d fois (attendu 1) : %s" % original.count(a),
                  file=sys.stderr)
            return 1
        if original.count(b) != 1:
            print("[ANCRE] fin %d fois (attendu 1)" % original.count(b),
                  file=sys.stderr)
            return 1
        i = original.index(a) + len(a)
        j = original.index(b)
        if j < i:
            print("[ANCRE] la fin est avant le depart", file=sys.stderr)
            return 1
        nouveau = original[:i] + r + original[j:]
    else:
        c = original.count(a)
        if c != n:
            print("[ANCRE] %d occurrence(s) (attendu %d)" % (c, n),
                  file=sys.stderr)
            return 1
        if n == 0:
            print("[OK] absence confirmee, rien a ecrire")
            return 0
        nouveau = original.replace(a, r, n)

    d = os.path.dirname(chemin)
    with tempfile.NamedTemporaryFile("w", encoding="utf-8", dir=d,
                                     delete=False, suffix=".tmp") as t:
        t.write(nouveau)
        tmp = t.name
    os.replace(tmp, chemin)

    ok, msg = verifier(chemin)
    if not ok:
        with open(chemin, "w", encoding="utf-8") as f:
            f.write(original)
        print("[VERIF] ECHEC, fichier restaure : %s" % msg, file=sys.stderr)
        return 1
    print("[OK] patch applique et verifie : %s" % chemin)
    return 0


if __name__ == "__main__":
    sys.exit(main())
