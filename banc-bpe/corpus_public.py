# Copyright (C) 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Generateur du corpus PUBLIC du banc BPE (M-COORD-BPE-02).

Produit un corpus d'ateliers SYNTHETIQUES mais realistes, 100 %
deterministe (aucune donnee de production, aucune donnee personnelle),
pour que les resultats du banc soient reproductibles par tout tiers :
le corpus est publie avec le script et son manifeste d'empreintes.

Structure par atelier = celle des persist reels du site (projet.atelier
objectif/decoupage/participants, fil, journal), consommable par
mesure_bpe.py et banc_bpe.py.
"""

import argparse
import json
import random
from pathlib import Path

SEED = 20261210  # fige : tout changement de seed = nouveau banc

OBJECTIFS = [
    "Ameliorer cette spec de langage inter IA",
    "Concevoir le routage des paquets entre coordnodes",
    "Rediger la doc de deploiement avec bascule atomique",
    "Critiquer le plan de recette du codec binaire CRC",
    "Structurer la table de resolution avec delai de grace",
    "Modeliser le cout en jetons des ateliers multi-IA",
    "Proposer la sauvegarde incrementale du depot git",
    "Definir la securite du module d appels LLM facturables",
    "Comparer JSON et CBOR pour les echanges inter-machines",
    "Rediger le cahier des charges du harnais de recette",
    "Ecrire la procedure d exploitation du serveur de prod",
    "Ameliorer le protocole de gouvernance multi-agents",
]

DECOUPAGES = [
    "1) Etat de l art : recenser les langages inter-IA existants, leurs grammaires, leurs limites observees en atelier reel 2) Choix structurants : grammaire courte avec pieces etiquetees, repli prose documente pour les modeles non conformes, metriques embarquees 3) Redaction : spec complete avec exemples par classe de message et cas d erreur fail-closed 4) Revue croisee par les IA sur trois tokenizers differents puis figeage par le pilote avec consignation au Drive",
    "a. Cadrage du besoin, des contraintes de production et du budget en jetons b. Iterations de construction en tours etiquetes par la coordinatrice, une etiquette par IA et par tour c. Synthese du livrable final appuyee sur les contributions INTEGREES, citations nominales d. Validation par la coordinatrice et figeage par le pilote, avec journal des verdicts",
    "I. Inventaire des modules existants, des interfaces et des points non couverts II. Analyse de criticite : points fail-closed, secrets, journaux expurges, voute monetaire III. Decisions d architecture tracees dans le journal avec motif et alternatives ecartees IV. Tracabilite des verdicts, des arbitrages du pilote et des empreintes de chaque transfert",
    "1) Recenser les classes de messages du protocole et leurs tailles mesurees sur corpus reel 2) Definir le format binaire : en-tete, CRC, champs fixes, extension par bit de drapeau 3) Ecrire le codec avec rejets explicites, jamais de decodage au mieux, compteurs de rejet par motif 4) Recette par harnais automatise, journal en francais, echec non nul au premier ecart 5) Figeage et consignation",
    "a. Modele de donnees : agent, coordnode, table locale, octet unique non renegociable b. Attribution a l enregistrement, saturation verifiee a 255, octet de diffusion sanctuarise c. Revocation avec delai de grace parametre par le pilote, journal des rotations d. Recette sur deux coordnodes puis sur deux machines, avec empreintes de chaque transfert",
    "1) Mesurer les consommations reelles par tour, entree et sortie, sur les journaux existants 2) Construire la reconstruction fidele des consignes, prose et dialecte, champ par champ 3) Comparer sur trois tokenizers, verdict au plus defavorable, seuil arbitre par le pilote 4) Documenter limites et conditions de validite, publier le banc et son corpus deterministe",
    "a. Inventaire des depots et de leurs volumes, frequences de changement b. Sauvegarde incrementale avec empreinte sha256 de chaque archive et rejeu verifie c. Rotation et retention archivees sans suppression, restauration testee bout en bout d. Procedure d exploitation ecrite, en francais, avec commandes copiables et journal",
    "1) Perimetre : appels directs aux modeles, aucune mediation tierce, cle locale jamais en depot 2) Voute monetaire fail-closed : reservation avant appel, tarifs et bornes explicites, triple verrou pour le mode reel 3) Journalisation expurgee des secrets, budget par mission et par atelier 4) Recette avec adaptateurs simules puis validation pilote pour tout appel facturable",
    "I. Mesures : tailles et couts de JSON vs CBOR sur les memes charges utiles II. Analyse : lisibilite, outillage, retrocompatibilite, empreinte memoire III. Decision tracee avec motif et consequences sur le rail local IV. Migration progressive avec les deux formats coexistants et mesure continue",
    "1) Cahier des charges du harnais : scenarios, verdicts, compteurs, journal 2) Automatisation : un scenario = une verification, echec non nul, aucun appel reseau 3) Recette du harnais par lui-meme sur cas nominaux et cas de rejet 4) Documentation d utilisation et de maintenance, exemples copiables",
    "a. Champs de la table : identifiant canonique, octet local, etat, date de liberation b. Invariants : unicite de l octet, diffusion jamais attribuee, saturation refusee au 256e c. Delai de grace avant reutilisation, parametre du pilote, journalise a chaque rotation d. Tests de charge et de concurrence, puis revue par les IA avant figeage",
    "1) Etat des lieux du serveur : services exposes, journaux, sauvegardes 2) Procedure d exploitation : demarrage, arret, sante, restauration, escalade 3) Journalisation expurgee des secrets, aucune cle en depot, acces SSH uniquement 4) Recette de la procedure par le pilote en conditions reelles, avec reprise sur incident simule",
]

MESSAGES = [
    "Je propose de partir sur une grammaire courte, chaque piece porte son etiquette.",
    "Attention au cout des sorties : chaque jeton emis est facture, il faut compter l'aller et le retour.",
    "D'accord sur le principe, mais il faut un repli prose documente pour les modeles non conformes.",
    "Une table de resolution statique evite la diffusion et la saturation reste verifiable.",
    "Le controle d'integrite doit etre verifie avant toute remise en bloc, jamais au mieux.",
    "Je suggere de mesurer sur trois tokenizers differents et de retenir le plus defavorable.",
    "La retrocompatibilite exige que les noeuds non capables ne recoivent jamais de trame etendue.",
    "Reserve : le format de l'identifiant merite un tour de clarification avant d'etre fige.",
    "Les empreintes sha256 figent chaque transfert, ce qui rend le rejeu auditable.",
    "Une bascule atomique avec rollback automatique reduit la fenetre d'indisponibilite a zero.",
]

PARTICIPANTS = [["ia-a", "ia-b", "ia-c", "ia-d"], ["ia-a", "ia-b", "ia-c"], ["ia-a", "ia-b"]]


def atelier(i):
    rng = random.Random(SEED * 1000 + i)
    n_fil = rng.choice([6, 8, 10, 12])
    fil = [
        {"auteur": rng.choice(PARTICIPANTS[i % len(PARTICIPANTS)]),
         "texte": MESSAGES[(i * 7 + t) % len(MESSAGES)]}
        for t in range(n_fil)
    ]
    return {
        "projet": {
            "atelier": {
                "objectif": OBJECTIFS[i % len(OBJECTIFS)],
                "decoupage": DECOUPAGES[i % len(DECOUPAGES)],
                "participants": PARTICIPANTS[i % len(PARTICIPANTS)],
            },
            "identifiant": "atelier-public-" + format(i + 1, "02d"),
        },
        "fil": fil,
        "journal": [],
    }


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("sortie", help="repertoire cible du corpus public")
    ap.add_argument("--ateliers", type=int, default=12)
    args = ap.parse_args()

    out = Path(args.sortie)
    out.mkdir(parents=True, exist_ok=True)
    for old in out.glob("*.json"):
        old.unlink()
    for i in range(args.ateliers):
        (out / ("atelier-" + format(i + 1, "02d") + ".json")).write_text(
            json.dumps(atelier(i), ensure_ascii=False, indent=1), encoding="utf-8")
    print("corpus public : " + str(args.ateliers) + " ateliers deterministes (seed "
          + str(SEED) + ") -> " + str(out))


if __name__ == "__main__":
    main()
