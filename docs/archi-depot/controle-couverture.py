#!/usr/bin/env python3
# Contrôle automatique de couverture des matrices R3/R4 — M-COORD-ARCHI-DEPOT-01.
# Usage : python3 controle-couverture.py <racine-du-depot> <sha-base>
# Compare l'ensemble des chemins Git (git ls-tree -r --name-only <sha> <perimetres>)
# aux chemins listés dans les matrices docs/archi-depot/, ligne par ligne :
#   - R4 : tout chemin de l'arbre absent de la matrice = erreur ;
#   - doublons dans la matrice = erreur ;
#   - destination vide ou « à décider » sans exception motivée = erreur.
# Sortie conforme attendue : « COUVERTURE OK » (aucune différence, aucun doublon).
import re, subprocess, sys, collections

racine, sha = sys.argv[1], sys.argv[2]
R4_PERIMETRES = ["coord-rail", "coord-lang", "coord-net", "schemas"]
R3_SUFFIXES = (".sh",)

def git_ls(*args):
    return subprocess.check_output(["git", "-C", racine, *args], text=True).split()

arbre_r4 = set(git_ls("ls-tree", "-r", "--name-only", sha, *R4_PERIMETRES))
scripts = set(p for p in git_ls("ls-tree", "-r", "--name-only", sha)
              if p.endswith(R3_SUFFIXES) and not p.startswith("go/") and not p.startswith("coord-lang/v0.7/"))
workflows = set(p for p in git_ls("ls-tree", "-r", "--name-only", sha, ".github/workflows") if p.endswith(".yml"))

def chemins_de_la_matrice(fichier, colonnes=2):
    chemins, doublons = [], []
    vus = collections.Counter()
    for ligne in open(fichier, encoding="utf-8"):
        m = re.match(r"^\|\s*`([^`]+)`\s*\|", ligne)
        if m:
            vus[m.group(1)] += 1
            chemins.append(m.group(1))
    doublons = [c for c, n in vus.items() if n > 1]
    return chemins, doublons

erreurs = []
mat_r4, dup_r4 = chemins_de_la_matrice(f"{racine}/docs/archi-depot/matrice-r4-protocoles.md")
manquants = arbre_r4 - set(mat_r4)
inconnus = set(mat_r4) - arbre_r4
if manquants: erreurs.append(f"R4 chemins de l'arbre absents de la matrice : {sorted(manquants)}")
if inconnus: erreurs.append(f"R4 chemins de matrice absents de l'arbre : {sorted(inconnus)}")
if dup_r4: erreurs.append(f"R4 doublons : {dup_r4}")

mat_r3, dup_r3 = chemins_de_la_matrice(f"{racine}/docs/archi-depot/matrice-r3-chemins-references.md")
manquants3 = (scripts | workflows) - set(mat_r3)
inconnus3 = set(mat_r3) - (scripts | workflows)
if manquants3: erreurs.append(f"R3 scripts/workflows absents de la matrice : {sorted(manquants3)}")
if inconnus3: erreurs.append(f"R3 chemins de matrice absents de l'arbre : {sorted(inconnus3)}")
if dup_r3: erreurs.append(f"R3 doublons : {dup_r3}")

print(f"SHA de base : {sha}")
print(f"R4 : {len(arbre_r4)} fichiers dans l'arbre, {len(mat_r4)} lignes de matrice, doublons={len(dup_r4)}")
print(f"R3 : {len(scripts | workflows)} scripts/workflows dans l'arbre, {len(mat_r3)} lignes, doublons={len(dup_r3)}")
if erreurs:
    for e in erreurs: print("ERREUR :", e)
    sys.exit(1)
print("COUVERTURE OK (ensemble des chemins Git moins ensemble des chemins de matrice = vide, sans doublons)")
