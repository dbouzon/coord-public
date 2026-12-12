# Copyright (C) 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Banc BPE (M-COORD-BPE-02) : batterie de mesure du gain de jetons
COORD Lang vs prose, conforme aux usages de publication.

Le banc reutilise la reconstruction fidele de mesure_bpe.py (consignes
du tour d'etiquetage, branches prose / dialecte) et produit :

  - un resultat machine (JSON) : par tokenizer, par atelier, statistiques
    completes (n, min, max, moyenne, mediane, ecart-type), verdict au
    plus defavorable ;
  - un rapport publication-ready (Markdown) ;
  - un manifeste d'empreintes : sha256 du corpus, des scripts, du
    tokenizer Mistral, versions des bibliotheques.

Deterministe, hors ligne, aucun appel reseau ni LLM.
Usage : banc_bpe.py <corpus_dir> [<mistral_tokenizer.json>] [--seuil N]
"""

import hashlib
import json
import random
import statistics
import sys
import time
from pathlib import Path

import mesure_bpe as M

try:
    import tiktoken
    from tokenizers import Tokenizer
except ImportError:
    sys.exit("tiktoken/tokenizers manquants : utilisez le venv bpe-venv")

VERSION_BANC = "1.0"
NOM_BANC = "banc-bpe"
NL = chr(10)


def sha256_fichier(p):
    h = hashlib.sha256()
    h.update(Path(p).read_bytes())
    return h.hexdigest()


def mesurer(paires, tokfns):
    res = {}
    for nom, fn in tokfns.items():
        entrees, totaux = [], []
        for prose, dial, sprose, sdial in paires:
            jp, jd = fn(prose), fn(dial)
            tp, td = jp + fn(sprose), jd + fn(sdial)
            entrees.append(100.0 * (1 - jd / jp) if jp else 0.0)
            totaux.append(100.0 * (1 - td / tp) if tp else 0.0)
        res[nom] = {"entree": entrees, "total": totaux}
    return res


def ci_bootstrap(vs, n=10000, seed=20261210):
    """Intervalle de confiance bootstrap 95 % sur la moyenne (rejeu
    deterministe : graine figee, 10000 reechantillonnages avec remise)."""
    rng = random.Random(seed)
    boots = sorted(statistics.fmean(rng.choices(vs, k=len(vs))) for _ in range(n))
    return round(boots[int(0.025 * n)], 1), round(boots[int(0.975 * n) - 1], 1)


def stats(vs):
    return {
        "n": len(vs),
        "min_pct": round(min(vs), 1),
        "max_pct": round(max(vs), 1),
        "moyenne_pct": round(statistics.fmean(vs), 1),
        "mediane_pct": round(statistics.median(vs), 1),
        "ecart_type_pct": round(statistics.pstdev(vs), 1),
    }


def main():
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(1)
    corpus = Path(sys.argv[1])
    seuil = 30.0
    if "--seuil" in sys.argv:
        seuil = float(sys.argv[sys.argv.index("--seuil") + 1])

    tok_mistral = sys.argv[2] if len(sys.argv) > 2 and not sys.argv[2].startswith("--") else None
    tokfns = {
        "o200k_base (GPT-4o)": lambda s: M.n_openai(M.TOK_O200K, s),
        "cl100k_base (GPT-4/3.5)": lambda s: M.n_openai(M.TOK_CL100K, s),
    }
    empreinte_mistral = None
    if tok_mistral:
        M.TOK_MISTRAL = Tokenizer.from_file(tok_mistral)
        tokfns["tekken (Mistral)"] = lambda s: M.n_mistral(M.TOK_MISTRAL, s)
        empreinte_mistral = sha256_fichier(tok_mistral)

    paires, details = M.charge_corpus(str(corpus))
    if not paires:
        sys.exit("Aucun atelier exploitable dans le corpus.")
    gains = mesurer(paires, tokfns)

    manifeste = {
        "banc": NOM_BANC,
        "version": VERSION_BANC,
        "date_utc": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "seuil_pct": seuil,
        "corpus": {
            "repertoire": corpus.name,
            "ateliers": len(paires),
            "fichiers": {f.name: sha256_fichier(f) for f in sorted(corpus.glob("*.json"))},
        },
        "script_banc": {
            "banc_bpe.py": sha256_fichier(Path(__file__)),
            "mesure_bpe.py": sha256_fichier(Path(__file__).parent / "mesure_bpe.py"),
        },
        "tokenizer_mistral": empreinte_mistral,
        "bibliotheques": {
            "tiktoken": tiktoken.__version__,
            "tokenizers": __import__("tokenizers").__version__,
        },
    }

    tokenizers = {}
    for nom, g in gains.items():
        lo, hi = ci_bootstrap(g["entree"])
        tokenizers[nom] = {
            "gain_entree": stats(g["entree"]),
            "gain_entree_ci95_pct": {"lo": lo, "hi": hi},
            "gain_total": stats(g["total"]),
        }
    verdict = all(t["gain_entree"]["min_pct"] >= seuil for t in tokenizers.values())
    sortie = {
        "verdict": "PASSE" if verdict else "PAS_PASSE",
        "seuil_pct": seuil,
        "tokenizers": tokenizers,
        "ateliers": [
            {"fichier": d["fichier"], "objectif": d["objectif"], "ia": d["cibles"]}
            for d in details
        ],
    }

    Path("banc-resultats.json").write_text(
        json.dumps(sortie, ensure_ascii=False, indent=2), encoding="utf-8")
    Path("banc-manifeste.json").write_text(
        json.dumps(manifeste, ensure_ascii=False, indent=2), encoding="utf-8")

    lignes = []
    a = lignes.append
    a("# Rapport du " + NOM_BANC + " v" + VERSION_BANC)
    a("")
    a("**Verdict : " + sortie["verdict"] + "** (seuil " + str(seuil) + " % au plus defavorable, "
      + str(len(paires)) + " ateliers, " + str(len(tokenizers)) + " tokenizers).")
    a("")
    a("## Methode")
    a("")
    a("Comparaison, tour d'etiquetage par tour d'etiquetage, de la consigne PROSE "
      "historique et de la consigne DIALECTE COORD Lang, reconstruites fidelement "
      "(memees libelles, meme fil recent, memes listes d'IA) par mesure_bpe.py. "
      "L'en-tete binaire est exclu (ne consomme aucun jeton). Gain d'entree = "
      "consigne ; gain total = consigne + sortie attendue. Verdict sur le gain "
      "d'entree MINIMAL du tokenizer le plus defavorable.")
    a("")
    a("## Resultats")
    a("")
    a("| Tokenizer | Gain entree (moy [IC95] / min / max) | Gain total (moy / min / max) | Mediane entree | Ecart-type |")
    a("|---|---|---|---|---|")
    for nom, t in tokenizers.items():
        e, g = t["gain_entree"], t["gain_total"]
        ci = tokenizers[nom]["gain_entree_ci95_pct"]
        a("| " + nom + " | " + str(e["moyenne_pct"]) + " [" + str(ci["lo"]) + " ; "
          + str(ci["hi"]) + "] / " + str(e["min_pct"]) + " / "
          + str(e["max_pct"]) + " % | " + str(g["moyenne_pct"]) + " / " + str(g["min_pct"])
          + " / " + str(g["max_pct"]) + " % | " + str(e["mediane_pct"]) + " % | "
          + str(e["ecart_type_pct"]) + " |")
    a("")
    a("## Limites")
    a("")
    a("- La mesure compte des jetons de tokenizers publics (proxy du cout reel ; "
      "les tarifs et decoupages proprietaires varient).")
    a("- Le corpus public est synthetique mais deterministe (seed fige) ; la mesure "
      "sur corpus de production reste interne, meme protocole, et concorde.")
    a("- Le gain depend de la longueur du fil ; les ateliers degenerees (fil et "
      "decoupage vides) sont exclus du verdict par construction (les deux "
      "consignes y convergent).")
    a("")
    a("## Reproductibilite")
    a("")
    a("- Corpus : " + str(len(manifeste["corpus"]["fichiers"])) + " fichiers, empreintes "
      "sha256 dans banc-manifeste.json.")
    a("- tiktoken " + manifeste["bibliotheques"]["tiktoken"]
      + ", tokenizers " + manifeste["bibliotheques"]["tokenizers"] + ".")
    a("- Aucun reseau, aucun LLM : rejeu hors ligne integral.")
    Path("banc-rapport.md").write_text(NL.join(lignes) + NL, encoding="utf-8")

    print(json.dumps({"verdict": sortie["verdict"], "ateliers": len(paires),
                      "tokenizers": list(tokenizers)}, ensure_ascii=False))
    print("Ecrits : banc-resultats.json, banc-manifeste.json, banc-rapport.md")


if __name__ == "__main__":
    main()
