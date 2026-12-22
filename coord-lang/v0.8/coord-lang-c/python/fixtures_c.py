# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0009-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Fixtures du contrat C — M-COORD-CI-LANG-C-PY-01 (#212).

Familles : G grammaire (empreintes croisées avec la référence
coord-lang-python, JSON strict, limites UTF-8, altérations) ;
C cycle complet sur TCP réel (dépôt lot, retrait FIFO, ACK
individuels, corrélation, doublons, conflits, isolation) ;
D découverte (HELLO CNET réel, inscription locale, Annuaire sur
hôte compatible SIMULÉ — aucun verdict d'interopérabilité) ;
L limites (lots 1..16/17, frontières sérialisées des deux sens,
refus avant envoi et à la réponse, remise incertaine sans rejeu) ;
V vie et concurrence (réponses mal corrélées, transport, droits,
fuite de sessions, concurrence).

Reproduction : cd coord-lang/v0.8/coord-lang-c/python && python3 fixtures_c.py.
Sortie non nulle si un vecteur échoue. 0 ignoré toléré.
"""
import os
import sys
import threading
import time
import uuid

ICI = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(ICI, "..", "..", "coord-lang-python"))

import coord_lang_c                     # noqa: E402
import coord_net                        # noqa: E402
from coord_tcc import CHARGE_MAX        # noqa: E402
import coord_lang                       # noqa: E402  (référence 0.8)
from hote_lang_c import (AppliLangC, HoteLangC, MACHINE,  # noqa: E402
                         MACHINE_CLI)

BILANS = []


def cas(famille, nom, passe, detail=None):
    BILANS.append(bool(passe))
    print("%s %-4s %s : %s%s" %
          ("PASS" if passe else "ECHEC", famille, nom,
           "OK" if passe else "KO",
           "" if detail is None else " (%s)" % detail), flush=True)


def corps_depot(lot, taille, adresse="cible@" + MACHINE):
    ps = [coord_lang_c.creer("src@" + MACHINE_CLI, adresse, "INFO",
                             "a" * taille, ident=str(uuid.uuid4()))
          for _ in range(lot)]
    corps = coord_lang_c.encoder_json(
        {"request_id": str(uuid.uuid4()), "action": "deposer_lot",
         "paquets": ps})
    return ps, corps


def palier_depot(lot):
    """Taille maximale de payload dont la demande de dépôt sérialisée
    (enveloppe comprise) tient dans la trame TCC profil LANG."""
    p = 4096 if lot < 8 else 512
    for _ in range(60):
        _, corps = corps_depot(lot, p)
        if len(corps) <= CHARGE_MAX:
            _, corps2 = corps_depot(lot, p + 1)
            if len(corps2) > CHARGE_MAX:
                return p
            p += max(1, (CHARGE_MAX - len(corps)) // lot)
        else:
            p -= max(1, (len(corps) - CHARGE_MAX) // lot + 1)
    raise AssertionError("palier non trouvé pour lot %d" % lot)


# ================================================================ G
def famille_g():
    # G1 : empreintes croisées avec la référence coord-lang-python
    p = coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                           "charge de référence 123")
    cas("G", "empreinte_croisee_reference",
        coord_lang.empreinte(p) == p["empreinte"],
        {"c": p["empreinte"][:24] + "…",
         "ref": coord_lang.empreinte(p)[:24] + "…"})
    p2 = {"id": str(uuid.uuid4()), "lang_version": "0.8", "tour": 7,
          "depart": "a@" + MACHINE_CLI, "arrivee": "b@" + MACHINE,
          "intention": "DEMANDE",
          "horodatage": "2026-12-20T18:00:00Z",
          "payload": "x" * 1000, "empreinte": ""}
    p2["empreinte"] = coord_lang.empreinte(p2)
    cas("G", "empreinte_croisee_sens_inverse",
        coord_lang_c.empreinte(p2) == p2["empreinte"]
        and coord_lang_c.verifier(dict(p2)) is not None)

    # G2 : JSON strict
    for nom, brut in (("cle_dupliquee", b'{"a":1,"a":2}'),
                      ("constante_nan", b'{"a":NaN}'),
                      ("tronque", b'{"a":')):
        try:
            coord_lang_c.decoder_json(brut)
            ok = False
        except coord_lang_c.ErreurLang:
            ok = True
        cas("G", "json_invalide_" + nom, ok)

    # G3 : identifiants et champs
    def refuse(**kw):
        base = dict(id=str(uuid.uuid4()), lang_version="0.8", tour=0,
                    depart="a@" + MACHINE_CLI, arrivee="b@" + MACHINE,
                    intention="INFO", horodatage="2026-12-20T18:00:00Z",
                    payload="p", empreinte="")
        base.update(kw)
        q = dict(base)
        q["empreinte"] = coord_lang_c.empreinte(q)
        try:
            coord_lang_c.verifier(q)
            return False
        except coord_lang_c.ErreurLang:
            return True
    cas("G", "id_non_uuid", refuse(id="zozo"))
    cas("G", "adresse_invalide", refuse(arrivee="Pas-Une-Adresse"))
    cas("G", "date_invalide", refuse(horodatage="2026-13-40T99:00:00Z"))
    cas("G", "intention_inconnue", refuse(intention="FROBNICATE"))
    cas("G", "version_divergente", refuse(lang_version="0.9"))

    # G4 : limites de payload en OCTETS UTF-8
    pmax = coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                             "a" * (1 << 20))
    cas("G", "payload_1mio_exact_accepte",
        len(pmax["payload"].encode()) == (1 << 20))
    try:
        coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                          "a" * ((1 << 20) + 1))
        ok = False
    except coord_lang_c.ErreurLang:
        ok = True
    cas("G", "payload_1mio_plus_un_refuse", ok)
    pm = coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                            "é" * (1 << 19))
    cas("G", "utf8_multioctets_frontiere_octets",
        len(pm["payload"].encode()) == (1 << 20))
    try:
        coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                          "é" * ((1 << 19) + 1))
        ok = False
    except coord_lang_c.ErreurLang:
        ok = True
    cas("G", "utf8_multioctets_depassement_refuse", ok)

    # G5 : altérations incohérentes (le contrat détecte)
    p = coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                          "contenu")
    q = dict(p)
    q["payload"] = "contenu modifie"
    try:
        coord_lang_c.verifier(q)
        ok = False
    except coord_lang_c.ErreurLang:
        ok = True
    cas("G", "payload_modifie_non_resigne_rejete", ok)
    q = dict(p)
    q["empreinte"] = coord_lang_c.creer(
        "a@" + MACHINE_CLI, "b@" + MACHINE, "INFO", "autre")["empreinte"]
    try:
        coord_lang_c.verifier(q)
        ok = False
    except coord_lang_c.ErreurLang:
        ok = True
    cas("G", "empreinte_d_autre_paquet_rejetee", ok)
    q = dict(p)
    del q["empreinte"]
    try:
        coord_lang_c.verifier(q)
        ok = False
    except coord_lang_c.ErreurLang:
        ok = True
    cas("G", "champ_empreinte_absent_rejete", ok)

    # G6 : altération cohérente — le contrat SEUL ne détecte pas
    # (documenté #212 : l'authenticité relève de l'hôte, pas de
    # l'empreinte ; preuve indépendante = déduplication par id)
    p = coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                          "contenu")
    q = dict(p)
    q["payload"] = "contenu modifie"
    q["empreinte"] = coord_lang_c.empreinte(q)
    accepte = coord_lang_c.verifier(q) is not None
    cas("G", "re_signature_acceptee_par_le_contrat", accepte,
        "le contrat ne prouve pas l'authenticite : droits hote requis")

    # G7 : tour hors limites
    for nom, tour in (("negatif", -1), ("trop_grand", (1 << 53))):
        try:
            coord_lang_c.creer("a@" + MACHINE_CLI, "b@" + MACHINE, "INFO",
                              "p", tour=tour)
            ok = False
        except coord_lang_c.ErreurLang:
            ok = True
        cas("G", "tour_" + nom + "_refuse", ok)


# ================================================================ C
def famille_c(app):
    hote = app.hote
    cli = app.client()
    adr = "c1@" + MACHINE
    # Identité SIMULÉE : droit de lecture accordé par l'hôte (harnais).
    # Un dépôt n'accorde jamais ce droit.
    app.autoriser(cli, adr)
    try:
        # C1 : cycle complet lot 8
        lot = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                  "charge %d" % i) for i in range(8)]
        statuts = cli.deposer_lot(lot)
        ok = statuts == ["DEPOSE"] * 8
        cas("C", "deposition_lot8_depose", ok, {"statuts": statuts})
        livres = cli.boite_lot(adr, 8, attendus=lot)
        ok = [l["paquet"]["id"] for l in livres] == [p["id"] for p in lot]
        cas("C", "retrait_fifo_ordre_exact", ok)
        acks = [cli.ack(adr, p["id"]) for p in lot]
        cas("C", "ack_individuels_acquitte", acks == ["ACQUITTE"] * 8)
        cas("C", "boite_vide_apres_retrait",
            cli.boite_lot(adr, 8) == [] and hote.taille_file(adr) == 0)

        # C3 : doublon (déduplication hôte par id)
        statuts = cli.deposer_lot(lot)
        cas("C", "doublon_id_signale", statuts == ["DOUBLON"] * 8,
            {"statuts": statuts})
        cas("C", "doublon_ne_duplique_pas_la_file",
            hote.taille_file(adr) == 0)

        # C3b : conflit d'identifiant — même id, contenu différent,
        # empreinte recalculée : l'hôte refuse (CONFLIT), aucune mutation.
        faux = coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                 "contenu usurpe", ident=lot[0]["id"])
        ok = cli.deposer_lot([faux]) == ["CONFLIT"]
        cas("C", "conflit_id_contenu_different_refuse", ok)
        # L'original n'est ni muté ni remplacé : rejeu de l'original
        # -> DOUBLON (empreinte de référence préservée), file intacte.
        ok = (cli.deposer_lot([lot[0]]) == ["DOUBLON"]
              and hote.taille_file(adr) == 0)
        cas("C", "conflit_sans_mutation_original_preserve", ok)

        # C4 : conflits d'ACK
        try:
            cli.ack(adr, str(uuid.uuid4()))
            ok = False
        except coord_lang_c.ErreurLang:
            ok = True
        cas("C", "ack_id_inconnu_refuse", ok)
        lot2 = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO", "k")
                for _ in range(1)]
        cli.deposer_lot(lot2)
        cli.boite_lot(adr, 1, attendus=lot2)
        cas("C", "ack_valide_acquitte", cli.ack(adr, lot2[0]["id"]))
        try:
            cli.ack(adr, lot2[0]["id"])
            ok = False
        except coord_lang_c.ErreurLang:
            ok = True
        cas("C", "double_ack_refuse", ok)

        # C5 : isolation des destinataires
        adr2 = "c2@" + MACHINE
        app.autoriser(cli, adr2)
        lot3 = [coord_lang_c.creer("src@" + MACHINE_CLI, adr2, "INFO", "iso")
                for _ in range(2)]
        cli.deposer_lot(lot3)
        livres = cli.boite_lot(adr2, 2, attendus=lot3)
        cas("C", "isolation_destinataires",
            [l["paquet"]["id"] for l in livres] == [p["id"] for p in lot3]
            and hote.taille_file(adr) == 0)
        for p in lot3:
            cli.ack(adr2, p["id"])

        # C6 : contenu exact (unicode, retours de ligne) aller-retour
        charge = "héllo € €\nligne\r\nretour\ttab"
        lot4 = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO", charge)
                for _ in range(2)]
        cli.deposer_lot(lot4)
        livres = cli.boite_lot(adr, 2, attendus=lot4)
        ok = (len(livres) == 2
              and all(livres[i]["paquet"]["payload"] == charge
                      and livres[i]["paquet"]["empreinte"]
                      == lot4[i]["empreinte"]
                      for i in range(len(livres))))
        cas("C", "contenu_exact_unicode_byte_a_byte", ok)
        for p in lot4:
            cli.ack(adr, p["id"])

        # C7 : bornes basses et hautes des lots
        for n in (1, 16):
            lotn = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                      "b%d" % n) for _ in range(n)]
            statuts = cli.deposer_lot(lotn)
            cli.boite_lot(adr, n, attendus=lotn)
            for p in lotn:
                cli.ack(adr, p["id"])
            cas("C", "lot_%d_cycle_complet" % n,
                statuts == ["DEPOSE"] * n and hote.taille_file(adr) == 0)

        # C8 : refus AVANT émission, connexion intacte ensuite
        palier = palier_depot(1)
        _, corps_palier = corps_depot(1, palier, adresse=adr)
        marge = CHARGE_MAX - len(corps_palier)
        gros = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                  "a" * (palier + marge + 1))]
        try:
            cli.deposer_lot(gros)
            ok = False
        except coord_lang_c.ErreurTCC:
            ok = True
        cas("C", "charge_hors_limite_refusee_avant_envoi", ok)
        petit = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                   "apres refus")]
        ok = cli.deposer_lot(petit) == ["DEPOSE"]
        cli.boite_lot(adr, 1, attendus=petit)
        cli.ack(adr, petit[0]["id"])
        cas("C", "connexion_intacte_apres_refus_client", ok)
    finally:
        cli.fermer()


# ================================================================ L
def famille_l(app):
    hote = app.hote
    cli = app.client()
    adr = "l1@" + MACHINE
    app.autoriser(cli, adr)
    try:
        # L1 : lots 1/2/4/8/16 acceptés
        ok = True
        for n in (1, 2, 4, 8, 16):
            lot = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                      "l%d" % n) for _ in range(n)]
            if cli.deposer_lot(lot) != ["DEPOSE"] * n:
                ok = False
                break
            cli.boite_lot(adr, n, attendus=lot)
            for p in lot:
                cli.ack(adr, p["id"])
        cas("L", "lots_1_a_16_acceptes", ok)

        # L2 : lot 17 refusé AVANT émission
        try:
            cli.deposer_lot([coord_lang_c.creer(
                "src@" + MACHINE_CLI, adr, "INFO", "x")
                for _ in range(17)])
            ok = False
        except coord_lang_c.ErreurLang:
            ok = True
        cas("L", "lot_17_refuse_avant_emission", ok)

        # L3 : frontière sérialisée (dépôt), enveloppe comprise
        palier = palier_depot(1)
        lot = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                  "a" * palier)]
        ok = cli.deposer_lot(lot) == ["DEPOSE"]
        cas("L", "frontiere_depot_palier_exact_accepte", ok,
            {"payload": palier, "charge_max": CHARGE_MAX})
        _, corps_palier = corps_depot(1, palier, adresse=adr)
        marge = CHARGE_MAX - len(corps_palier)
        gros = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                   "a" * (palier + marge + 1))]
        try:
            cli.deposer_lot(gros)
            ok = False
        except Exception as exc:
            ok = type(exc).__name__ == "ErreurTCC"
        cas("L", "frontiere_depot_plus_un_refuse_avant_envoi", ok)
        # sens RETOUR : réponse boite_lot sérialisée, enveloppe comprise
        rep = coord_lang_c.encoder_json(
            {"request_id": str(uuid.uuid4()),
             "livres": [{"id": lot[0]["id"], "paquet": lot[0]}]})
        if len(rep) <= CHARGE_MAX:
            cli.boite_lot(adr, 1, attendus=lot)
            cli.ack(adr, lot[0]["id"])
            cas("L", "frontiere_retrait_tient_dans_la_trame", True,
                {"reponse": len(rep)})
        else:
            try:
                cli.boite_lot(adr, 1)
                ok = False
            except coord_net.RemiseIncertaine:
                ok = True
            cas("L", "frontiere_retrait_reponse_hors_trame_fail_closed",
                ok, {"reponse": len(rep), "charge_max": CHARGE_MAX,
                     "effet": "le retrait casse la session : refuse "
                              "par la limite TCC cote serveur"})
            cli.fermer()
            cli = app.client()
            app.autoriser(cli, adr)
            lot2 = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                                       "a" * (palier // 2))]
            cli.deposer_lot(lot2)
            cli.boite_lot(adr, 1, attendus=lot2)
            cli.ack(adr, lot2[0]["id"])

        # L4 : retrait trop grand — refus client, puis serveur
        try:
            cli.boite_lot(adr, 17)
            ok = False
        except coord_lang_c.ErreurLang:
            ok = True
        cas("L", "retrait_17_refuse_cote_client", ok)
        adr2 = "l2@" + MACHINE
        lot3 = [coord_lang_c.creer("src@" + MACHINE_CLI, adr2, "INFO", "y")]
        cli.deposer_lot(lot3)
        corps = coord_lang_c.encoder_json(
            {"request_id": str(uuid.uuid4()), "action": "boite_lot",
             "adresse": adr2, "n": 17})
        try:
            cli.connexion.appeler(corps)
            ok = False
        except coord_net.RemiseIncertaine:
            ok = True
        cas("L", "retrait_17_injecte_serveur_fail_closed", ok,
            "session fermee par le serveur, trame de trame refusee")
        cli.fermer()
        cli = app.client()
        cas("L", "retrait_17_sans_effet_sur_les_donnees",
            hote.taille_file(adr2) == 1)

        # L5 : remise incertaine — coupure APRÈS mutation, aucun rejeu
        adr3 = "l3@" + MACHINE
        lot4 = [coord_lang_c.creer("src@" + MACHINE_CLI, adr3, "INFO",
                                   "incertain %d" % i) for i in range(4)]
        hote.coupure_apres_depot = True
        try:
            cli.deposer_lot(lot4)
            ok = False
        except coord_net.RemiseIncertaine:
            ok = True
        cas("L", "coupure_apres_mutation_remise_incertaine", ok)
        cas("L", "aucun_rejeu_automatique_client",
            hote.taille_file(adr3) == 4,
            "le client ne rejoue pas : decision a l'application")
        cli.fermer()
        cli = app.client()
        statuts = cli.deposer_lot(lot4)
        cas("L", "redepot_manuel_doublon_exactement_une_livraison",
            statuts == ["DOUBLON"] * 4 and hote.taille_file(adr3) == 4,
            {"statuts": statuts})
        # Fail-closed : un depot DOUBLON n accorde aucun droit de retrait.
        try:
            cli.boite_lot(adr3, 4)
            ok = False
        except Exception:
            ok = hote.taille_file(adr3) == 4
        cas("L", "retrait_sans_depot_effectif_refuse_fail_closed", ok,
            "aucune lecture, file intacte")
        cli.fermer()
        cli = app.client()
        # Reprise : l'hôte (identité SIMULÉE) accorde le droit de lecture
        # sur adr3, puis retrait intégral. Un dépôt n'accorde rien.
        app.autoriser(cli, adr3)
        sonde = [coord_lang_c.creer("src@" + MACHINE_CLI, adr3, "INFO",
                                   "reprise sonde")]
        ok = cli.deposer_lot(sonde) == ["DEPOSE"]
        cas("L", "sonde_de_reprise_deposee", ok)
        livres = cli.boite_lot(adr3, 5, attendus=lot4 + sonde)
        for p in lot4 + sonde:
            cli.ack(adr3, p["id"])
        cas("L", "reprise_apres_incertain_contenu_integre",
            len(livres) == 5 and hote.taille_file(adr3) == 0)
    finally:
        cli.fermer()


# ================================================================ V
def famille_v(app):
    hote = app.hote

    # V1 : réponse mal corrélée — le transport refuse avant ClientC
    cli = app.client()
    adr = "v1@" + MACHINE
    try:
        lot = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO", "t")]
        cli.deposer_lot(lot)
        hote.trahison = "correlation"
        try:
            cli.deposer_lot(lot)
            ok = False
        except coord_net.RemiseIncertaine as exc:
            ok = "non corr" in str(exc.__cause__) or \
                "correl" in str(exc.__cause__)
        cas("V", "retour_non_correle_refuse_au_transport", ok,
            "fail-closed par Coord Net avant la validation ClientC")
    finally:
        cli.fermer()

    # V2 : REJECTED au transport (session bannie)
    hote.bannir_prochaine = True
    cli = app.client()
    try:
        try:
            cli.deposer_lot([coord_lang_c.creer(
                "src@" + MACHINE_CLI, "v2@" + MACHINE, "INFO", "b")])
            ok = False
        except coord_lang_c.ErreurLang as exc:
            ok = "refus" in str(exc)
        cas("V", "rejet_transport_signale_au_client", ok)
    finally:
        cli.fermer()

    # V3 : erreur transport locale — connexion fermée, aucun rejeu
    cli = app.client()
    try:
        cli.connexion.fermer()
        try:
            cli.deposer_lot([coord_lang_c.creer(
                "src@" + MACHINE_CLI, "v3@" + MACHINE, "INFO", "z")])
            ok = False
        except OSError:
            ok = True
        cas("V", "connexion_fermee_aucun_rejeu", ok)
    finally:
        cli.fermer()

    # V4 : refus d'accès AVANT retrait (droits liés à la session)
    adr = "v4@" + MACHINE
    cla = app.client()
    try:
        lot = [coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO", "a")]
        cla.deposer_lot(lot)
    finally:
        cla.fermer()
    clb = app.client()
    try:
        try:
            clb.boite_lot(adr, 1)
            ok = False
        except Exception:
            ok = True
        ok = (ok and hote.taille_file(adr) == 1
              and hote.en_attente_taille(adr) == 0)
        cas("V", "retrait_sans_droits_refuse_fail_closed", ok,
            "session refusee, aucune lecture ni mutation")
    finally:
        clb.fermer()
    cas("V", "file_intacte_apres_refus_acces",
        hote.taille_file(adr) == 1)

    # V5 : absence de fuite de sessions
    for _ in range(25):
        c = app.client()
        c.deposer_lot([coord_lang_c.creer(
            "src@" + MACHINE_CLI, "v5@" + MACHINE, "INFO", "f")])
        c.fermer()
    vivantes = None
    for _ in range(50):
        vivantes = hote.sessions_vivantes()
        if vivantes == 0:
            break
        time.sleep(0.1)
    cas("V", "vingt_cinq_connexions_zero_session_vivante",
        vivantes == 0, {"vivantes": vivantes})

    # V6 : concurrence — 8 travailleurs, adresses distinctes
    resultats = {}

    def travailleur(i):
        adr = "w%d@" % i + MACHINE
        cli = app.client()
        app.autoriser(cli, adr)
        acks = []
        try:
            for _ in range(5):
                lot = [coord_lang_c.creer("src@" + MACHINE_CLI, adr,
                                          "INFO", "c%d" % i)
                       for _ in range(4)]
                if cli.deposer_lot(lot) != ["DEPOSE"] * 4:
                    resultats[i] = None
                    return
                livres = cli.boite_lot(adr, 4, attendus=lot)
                for p in lot:
                    cli.ack(adr, p["id"])
                acks.extend(p["id"] for p in lot)
            resultats[i] = acks
        except Exception:
            resultats[i] = None
        finally:
            cli.fermer()

    fils = [threading.Thread(target=travailleur, args=(i,))
            for i in range(8)]
    for f in fils:
        f.start()
    for f in fils:
        f.join(30)
    ids = [v for v in resultats.values() if v]
    tous = set()
    for v in ids:
        tous.update(v)
    ok = (len(ids) == 8 and all(len(v) == 20 for v in ids)
          and len(tous) == 160
          and all(hote.taille_file("w%d@" % i + MACHINE) == 0
                  for i in range(8)))
    cas("V", "huit_travailleurs_zero_perte_zero_contamination", ok,
        {"travailleurs": len(ids), "ids_uniques": len(tous)})

    # V7 : un dépôt n'accorde JAMAIS le droit de lire une boîte
    # (scénario du verdict 7893239402, reproduit puis corrigé).
    adr = "victime@" + MACHINE
    cla = app.client()
    app.autoriser(cla, adr)      # identité SIMULÉE : droit accordé par l'hôte
    secret = coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                               "secret victime")
    cla.deposer_lot([secret])
    pb = coord_lang_c.creer("src@" + MACHINE_CLI, adr, "INFO",
                            "paquet de b")
    clb = app.client()           # aucune autorisation accordée à B
    try:
        clb.deposer_lot([pb])
        ok = True
    except Exception:
        ok = False
    cas("V", "depot_ouvert_session_sans_droits", ok,
        "le dépôt reste ouvert : il n'accorde aucun droit de lecture")
    try:
        clb.boite_lot(adr, 2)
        ok = False
    except Exception:
        ok = True
    cas("V", "depot_n_accorde_pas_le_droit_de_lire", ok,
        "B ne lit pas le secret de A")
    clb.fermer()
    clb = app.client()
    try:
        clb.ack(adr, secret["id"])
        ok = False
    except Exception:
        ok = True
    ok = ok and hote.taille_file(adr) == 2 and hote.en_attente_taille(adr) == 0
    cas("V", "ack_sans_droits_refuse_messages_intacts", ok,
        "aucune lecture ni mutation")
    clb.fermer()
    livres = cla.boite_lot(adr, 2, attendus=[secret, pb])
    ok = (livres[0]["paquet"]["payload"] == "secret victime"
          and livres[0]["paquet"]["empreinte"] == secret["empreinte"])
    cas("V", "secret_victime_integre_au_retrait_autorise", ok)
    for p in (secret, pb):
        cla.ack(adr, p["id"])
    cla.fermer()


# ================================================================ D
def famille_d(app):
    # D1 : HELLO CNET réel, carte rendue
    carte = app.carte()
    ok = (carte.get("machine") == MACHINE and carte.get("revision", 0) >= 1
          and any(c["adresse"] == app.carte_connecteur["adresse"]
                  for c in carte["connecteurs"]))
    cas("D", "hello_cnet_carte_rendue", ok,
        {"revision": carte.get("revision")})

    # D2 : refus de découverte — jeton invalide
    try:
        coord_net.demander_carte("127.0.0.1", MACHINE_CLI, os.urandom(32))
        ok = False
    except Exception as exc:
        ok = isinstance(exc, (OSError, EOFError, ValueError))
    cas("D", "decouverte_jeton_invalide_refusee", ok)

    # D4 : inscription locale
    ok = all(k in app.carte_connecteur
             for k in ("nom", "adresse", "type", "octet", "port"))
    cas("D", "inscription_locale_connecteur", ok,
        {k: app.carte_connecteur[k] for k in ("nom", "adresse", "port")})

    # D5 : Annuaire — hôte compatible SIMULÉ (transport réel)
    cli = app.client()
    try:
        hello = coord_lang_c.hello_annuaire("src@" + MACHINE_CLI,
                                           "annuaire@" + MACHINE)
        charge = coord_lang_c.decoder_json(hello["payload"])
        ok = (charge["extension"] == coord_lang_c.EXTENSION_ANNUAIRE
              and charge["operation"] == "hello"
              and hello["intention"] == "DEMANDE")
        cas("D", "paquet_hello_annuaire_conforme", ok)
        cas("D", "depot_hello_annuaire_accepte",
            cli.deposer_lot([hello]) == ["DEPOSE"])
        annonce = coord_lang_c.annoncer_annuaire(
            "src@" + MACHINE_CLI, "annuaire@" + MACHINE,
            {"nom": "socle", "adresse": "socle@" + MACHINE})
        cas("D", "depot_annonce_annuaire_accepte",
            cli.deposer_lot([annonce]) == ["DEPOSE"])
    finally:
        cli.fermer()
    try:
        coord_lang_c.requete_annuaire("frobnicate")
        ok = False
    except coord_lang_c.ErreurLang:
        ok = True
    cas("D", "operation_annuaire_inconnue_refusee", ok)
    print("NOTE D : l'Annuaire applicatif est un harnais SIMULE ; "
          "aucune interopérabilité réelle n'est revendiquée ici "
          "(transport CNET/TCC réel, traitement applicatif simulé).",
          flush=True)


def main():
    print("Fixtures contrat C — M-COORD-CI-LANG-C-PY-01 — Python %s"
          % sys.version.split()[0], flush=True)
    famille_g()
    app = AppliLangC()
    app.demarrer()
    try:
        famille_c(app)
        famille_l(app)
        famille_v(app)
        famille_d(app)
    finally:
        app.fermer()
    # D3 : indisponibilité — port de découverte fermé
    try:
        coord_net.demander_carte("127.0.0.1", MACHINE_CLI, app.jeton)
        ok = False
    except OSError:
        ok = True
    cas("D", "coordinatrice_arretee_indisponibilite", ok)
    total = len(BILANS)
    passes = sum(BILANS)
    familles = {}
    print("BILAN : %d/%d PASS, %d ignore" % (passes, total, 0),
          flush=True)
    return 0 if passes == total else 1


if __name__ == "__main__":
    sys.exit(main())
