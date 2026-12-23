#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Client Coord Lang C autonome. Aucun import du serveur de test."""
import argparse
import json
import os
from pathlib import Path
import sys

import coord_lang_c as lang
import coord_net


def arguments():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--host", required=True, help="hôte de la coordinatrice Net")
    p.add_argument("--machine", required=True, help="identité machine autorisée")
    p.add_argument("--port-decouverte", type=int, default=coord_net.PORT_COORDINATRICE)
    p.add_argument("--connecteur", required=True, help="adresse du connecteur découvert")
    p.add_argument("--jeton-fichier", help="fichier contenant le jeton machine hexadécimal")
    commandes = p.add_subparsers(dest="commande", required=True)
    envoyer = commandes.add_parser("envoyer", help="déposer un paquet")
    envoyer.add_argument("--depart", required=True)
    envoyer.add_argument("--arrivee", required=True)
    envoyer.add_argument("--intention", default="INFO", choices=sorted(lang.INTENTIONS))
    envoyer.add_argument("--texte", required=True)
    recevoir = commandes.add_parser("recevoir", help="retirer un lot de la boîte")
    recevoir.add_argument("--adresse", required=True)
    recevoir.add_argument("--n", type=int, default=8)
    recevoir.add_argument("--ack", action="store_true", help="acquitter chaque livraison")
    return p.parse_args()


def main():
    args = arguments()
    try:
        secret = (Path(args.jeton_fichier).read_text(encoding="ascii").strip()
                  if args.jeton_fichier else os.environ.get("COORD_JETON_HEX", ""))
        jeton = bytes.fromhex(secret)
        if len(jeton) != 32:
            raise ValueError("jeton machine de 32 octets requis")
        if not 1 <= args.port_decouverte <= 65535:
            raise ValueError("port de découverte invalide")
        carte = lang.decouvrir(args.host, args.machine, jeton, args.port_decouverte)
        connecteurs = [c for c in carte["connecteurs"]
                       if c["adresse"] == args.connecteur]
        if len(connecteurs) != 1:
            raise ValueError("connecteur absent ou ambigu dans la carte")
        client = lang.connecter(args.host, args.machine, jeton, connecteurs[0])
        try:
            if args.commande == "envoyer":
                paquet = lang.creer(args.depart, args.arrivee, args.intention, args.texte)
                resultat = {"id": paquet["id"], "statuts": client.deposer_lot([paquet])}
            else:
                livres = client.boite_lot(args.adresse, args.n)
                resultat = {"livres": livres, "acquittements": []}
                if args.ack:
                    for livre in livres:
                        ident = livre["paquet"]["id"]
                        resultat["acquittements"].append(
                            {"id": ident, "statut": client.ack(args.adresse, ident)})
            print(json.dumps(resultat, ensure_ascii=False))
        finally:
            client.fermer()
    except (ValueError, KeyError, OSError, EOFError, coord_net.ErreurNet) as exc:
        print("Échec : %s. Aucun rejeu automatique." % exc, file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
