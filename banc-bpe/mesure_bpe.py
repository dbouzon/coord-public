# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Mesure BPE — M-COORD-BPE-01 (spec COORD Lang v4.2 figée, §5.3).

Compare, tour d'étiquetage par tour d'étiquetage, l'économie de tokens
réelle entre la consigne PROSE historique et la consigne DIALECTE
COORD Lang, sur les journaux réels des ateliers du site (persist JSON).

Les deux prompts sont reconstruits EXACTEMENT comme debat_atelier.go
les construit (mêmes libellés, même fil récent, mêmes listes d'IA).
L'en-tête binaire est exclu : il ne consomme aucun token (§4bis r.4).

Tokenizers (3) : o200k_base (GPT-4o), cl100k_base (GPT-4/3.5),
tekken/Mistral (Mistral-Small-Instruct-2409). Verdict sur le gain
MINIMAL (tokenizer le plus défavorable), seuil arbitré ≥ 30 %.

Usage : mesure_bpe.py <corpus_dir> [<mistral_tokenizer.json>]
  corpus_dir : dossier de fichiers persist JSON (projet + fil + journal).

Aucun appel réseau, aucun appel LLM : rejeu hors ligne.
"""

import json
import sys
from pathlib import Path

try:
    import tiktoken
except ImportError:
    sys.exit("tiktoken manquant : utilisez le venv bpe-venv")

TOK_O200K = tiktoken.get_encoding("o200k_base")
TOK_CL100K = tiktoken.get_encoding("cl100k_base")
TOK_MISTRAL = None


def n_openai(enc, s):
    return len(enc.encode(s))


def n_mistral(tok, s):
    return len(tok.encode(s, add_special_tokens=False).ids)


# ---- Reconstruction fidèle des prompts (cf. debat_atelier.go, tour
# ---- d'étiquetage, branches coordLang / prose). ----

def fil_recent(fil, borne=24):
    """chatFilRecent : derniers messages, budget d'octets `borne`."""
    total = 0
    lignes = []
    for msg in reversed(fil):
        l = f"{msg.get('auteur', '')}: {msg.get('texte', '')}"
        if total + len(l) > borne:
            break
        lignes.insert(0, l)
        total += len(l)
    return "".join(l + "\n" for l in lignes)


def prompt_dialecte(objectif, fil, cibles):
    # Miroir exact du patch Coord Lang v4.4 (S+E2, PLAN_ACCEPTE OpenAI) :
    # ligne de format unique, definitions retirees, regle operationnelle seule.
    return (
        "Objectif du pilote : " + objectif
        + "\nFil de l atelier :\n" + fil
        + "\nÉtiquette CHAQUE réponse de ce tour, UNE ligne par IA, format :\n"
        "<id> : INTEGRE|REJETE|RESERVE - motif court\n"
        "IA attendues : " + ", ".join(cibles)
        + "\nAucune autre ligne. REJETE exige un motif."
    )


def prompt_prose(objectif, decoupage, fil, cibles):
    return (
        "Objectif du pilote : " + objectif
        + "\nDécoupage initial :\n" + decoupage
        + "\nFil de l atelier :\n" + fil
        + "\nPour CHAQUE réponse de ce tour, décide et écris UNE ligne par IA, EXACTEMENT :\n"
        "<id> : INTEGRE - <motif court>\nou <id> : REJETE - <motif court>\nou <id> : RESERVE - <motif court>\n"
        "IA attendues : " + ", ".join(cibles)
        + "\nAucun biais : une contribution est INTEGRE si elle fait progresser la construction vers "
        "l objectif, REJETE si elle l écarte (motif obligatoire), RESERVE si elle attend un éclaircissement."
    )


def sortie_dialecte(cibles):
    return "\n".join(f"{c} : INTEGRE - contribution pertinente" for c in cibles)


def sortie_prose(cibles):
    return "\n".join(f"{c} : INTEGRE - contribution pertinente" for c in cibles)


def compte(fonction, texte):
    return fonction(texte)


def mesure(paires, seuil=30.0):
    """paires : liste de (prompt_prose, prompt_dialecte, sortie_prose, sortie_dialecte)."""
    tokfns = [
        ("o200k_base", lambda s: n_openai(TOK_O200K, s)),
        ("cl100k_base", lambda s: n_openai(TOK_CL100K, s)),
    ]
    if TOK_MISTRAL is not None:
        tokfns.append(("mistral-tekken", lambda s: n_mistral(TOK_MISTRAL, s)))
    resultats = {}
    for nom, fn in tokfns:
        gains_entree, gains_total = [], []
        for prose, dial, sprose, sdial in paires:
            jp, jd = fn(prose), fn(dial)
            tp, td = jp + fn(sprose), jd + fn(sdial)
            gains_entree.append(100.0 * (1 - jd / jp) if jp else 0.0)
            gains_total.append(100.0 * (1 - td / tp) if tp else 0.0)
        n = len(paires) or 1
        resultats[nom] = {
            "tours": len(paires),
            "gain_entree_moyen_pct": round(sum(gains_entree) / n, 1),
            "gain_entree_min_pct": round(min(gains_entree), 1) if gains_entree else None,
            "gain_total_moyen_pct": round(sum(gains_total) / n, 1),
            "gain_total_min_pct": round(min(gains_total), 1) if gains_total else None,
        }
    verdict = all(
        r["gain_entree_min_pct"] is not None and r["gain_entree_min_pct"] >= seuil
        for r in resultats.values()
    )
    return {"tokenizers": resultats, "seuil_pct": seuil, "verdict_min_defavorable": "PASSE" if verdict else "PAS_PASSE"}


def charge_corpus(dossier):
    paires = []
    details = []
    for f in sorted(Path(dossier).glob("*.json")):
        try:
            d = json.loads(f.read_text())
        except Exception as e:
            print(f"(ignore {f.name} : {e})", file=sys.stderr)
            continue
        projet = d.get("projet") or {}
        atelier = None
        for k in ("atelier", "Atelier"):
            if isinstance(projet.get(k), dict):
                atelier = projet[k]
        if not atelier or not atelier.get("objectif"):
            continue
        cibles = atelier.get("participants") or []
        if not cibles:
            continue
        fil = d.get("fil") or []
        objectif = atelier.get("objectif", "")
        decoupage = atelier.get("decoupage") or ""
        fr = fil_recent(fil)
        # Arbitrage pilote (option B, 10/12) : un atelier sans fil recent ET
        # sans decoupage n'a aucune matiere mesurable, les deux consignes y
        # convergent par construction. Exclu du verdict.
        if not fr and not decoupage:
            continue
        paires.append((
            prompt_prose(objectif, decoupage, fr, cibles),
            prompt_dialecte(objectif, fr, cibles),
            sortie_prose(cibles),
            sortie_dialecte(cibles),
        ))
        details.append({
            "fichier": f.name,
            "objectif": objectif[:80],
            "cibles": cibles,
            "journal_metrics": [j for j in (d.get("journal") or []) if j.get("type") == "COORD_LANG_METRICS"],
        })
    return paires, details


def main():
    if len(sys.argv) < 2:
        print(__doc__)
        sys.exit(1)
    global TOK_MISTRAL
    if len(sys.argv) > 2:
        from tokenizers import Tokenizer
        TOK_MISTRAL = Tokenizer.from_file(sys.argv[2])
    paires, details = charge_corpus(sys.argv[1])
    if not paires:
        sys.exit("Aucun atelier exploitable dans le corpus.")
    res = mesure(paires)
    print(json.dumps(res, ensure_ascii=False, indent=2))
    print("\nDétail des ateliers mesurés :")
    for dt in details:
        m = dt["journal_metrics"]
        reel = f" métriques réelles : {len(m)} tour(s) COORD_LANG_METRICS" if m else ""
        print(f"- {dt['fichier']} : objectif « {dt['objectif']}… », IA {', '.join(dt['cibles'])}{reel}")


if __name__ == "__main__":
    main()
