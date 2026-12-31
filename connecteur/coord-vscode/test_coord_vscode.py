#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Batterie coord-vscode (lot 1, #292) — tests unitaires AVEC MOCKS.

Couvre : framing NDJSON (max 64 Kio, ligne invalide, EOF), handshake hello
(jeton 32 octets via stdin, lang_version, host/port/machine/stockage),
request_id UUID v4, persistance atomique du registre avant envoi, refus
explicites, expurge des secrets, boucle bornée sans relance automatique.
Aucun appel réseau réel dans cette batterie.
"""
import base64
import io
import json
import os
import sys
import tempfile

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import coord_vscode as cv

PASS, FAIL = [], []


def check(name, cond, detail=""):
    (PASS if cond else FAIL).append(name)
    print(f"[{'PASS' if cond else 'FAIL'}] {name}" + (f" - {detail}" if detail and not cond else ""))


JETON = base64.b64encode(b"\x01" * 32).decode()
HELLO = {"op": "hello", "lang_version": cv.LANG_VERSION, "token_b64": JETON,
         "host": "127.0.0.1", "port": 4600, "machine": "poste-1",
         "stockage": tempfile.mkdtemp()}
REQ_ID = "123e4567-e89b-42d3-a456-426614174000"  # UUID v4 valide


class FauxManager:
    """Manager sans réseau pour les tests de boucle stdio."""

    def __init__(self, config):
        self.config = config

    def ouvrir(self, request_id, tache):
        return {"statut": "ACCEPTE"}

    def stop(self, request_id):
        return {"statut": "ACCEPTE"}

    def etat_distant(self, request_id):
        return {"request_id": request_id, "statut": "envoye"}

    def fermer(self):
        pass


def ligne(obj):
    return io.StringIO(json.dumps(obj) + "\n")


def test_framing():
    out = io.StringIO()
    cv.ecrire_ligne(out, {"op": "x", "n": 1})
    check("framing: ligne écrite relisible", json.loads(out.getvalue()) == {"op": "x", "n": 1})
    try:
        cv.lire_ligne(io.StringIO("x" * (cv.MAX_LIGNE + 1) + "\n"))
        check("framing: ligne > MAX_LIGNE refusée", False)
    except cv.ErreurProtocole:
        check("framing: ligne > MAX_LIGNE refusée", True)
    try:
        cv.lire_ligne(io.StringIO("pas du json\n"))
        check("framing: ligne non JSON refusée", False)
    except cv.ErreurProtocole:
        check("framing: ligne non JSON refusée", True)
    try:
        cv.lire_ligne(io.StringIO("[1,2]\n"))
        check("framing: non-objet refusé", False)
    except cv.ErreurProtocole:
        check("framing: non-objet refusé", True)
    try:
        cv.lire_ligne(io.StringIO(""))
        check("framing: EOF levé", False)
    except EOFError:
        check("framing: EOF levé", True)


def test_hello():
    cfg = cv.traiter_hello(HELLO)
    check("hello: config reçue", cfg["host"] == "127.0.0.1" and len(cfg["jeton"]) == 32)
    for champ, valeur in [("token_b64", "court"), ("lang_version", "0.6"),
                          ("host", ""), ("port", 0), ("machine", ""), ("stockage", "relatif")]:
        mauvais = dict(HELLO)
        mauvais[champ] = valeur
        try:
            cv.traiter_hello(mauvais)
            check(f"hello: {champ} invalide refusé", False)
        except cv.Refus:
            check(f"hello: {champ} invalide refusé", True)
    try:
        cv.traiter_hello({"op": "open"})
        check("hello: op hello exigé", False)
    except cv.Refus as r:
        check("hello: op hello exigé", r.code == "OP_INCONNUE")


def test_request_id():
    check("request_id: UUID v4 accepté", cv.valider_request_id(REQ_ID) == REQ_ID)
    for mauvais in ["pas-un-uuid", "123e4567-e89b-12d3-a456-426614174000", 42, None]:
        try:
            cv.valider_request_id(mauvais)
            check(f"request_id: {mauvais!r} refusé", False)
        except cv.Refus as r:
            check(f"request_id: {mauvais!r} refusé", r.code == "REQUEST_ID_INVALIDE")


def test_registre():
    with tempfile.TemporaryDirectory() as d:
        entree = {"request_id": REQ_ID, "empreinte": cv.empreinte_operation("mission.open", {"tache": "x"}),
                  "operation": "mission.open", "statut": "envoye"}
        cible = cv.enregistrer_avant_envoi(d, entree)
        check("registre: fichier écrit", os.path.exists(cible))
        check("registre: relecture identique", cv.lire_registre(d, REQ_ID) == entree)
        check("registre: pas de fichier temporaire restant",
              [f for f in os.listdir(d) if f.startswith(".registre-")] == [])
    check("registre: lecture absente = dict vide", cv.lire_registre(tempfile.mkdtemp(), REQ_ID) == {})


def test_registre_concurrent():
    from concurrent.futures import ThreadPoolExecutor
    with tempfile.TemporaryDirectory() as d:
        entree = {"request_id": REQ_ID, "empreinte": "a", "operation": "mission.open",
                  "serveur": {"host": "127.0.0.1"}, "statut": "envoye"}
        def inserer(_):
            try:
                cv.enregistrer_avant_envoi(d, entree)
                return "insere"
            except cv.Refus as exc:
                return exc.code
        with ThreadPoolExecutor(max_workers=4) as pool:
            resultats = list(pool.map(inserer, range(4)))
        check("registre concurrent: insertion unique", resultats.count("insere") == 1)
        check("registre concurrent: doublons refusés", resultats.count("DEMANDE_EXISTANTE") == 3)
        try:
            cv.enregistrer_avant_envoi(d, dict(entree, empreinte="b"))
            conflit = False
        except cv.Refus as exc:
            conflit = exc.code == "REQUEST_CONFLICT"
        check("registre: conflit refusé", conflit)
        autre = dict(entree, request_id="123e4567-e89b-42d3-a456-426614174001")
        cv.enregistrer_avant_envoi(d, autre)
        check("registre: demandes isolées", cv.lire_registre(d, REQ_ID) == entree and
              cv.lire_registre(d, autre["request_id"]) == autre)


def test_refus_distant():
    with tempfile.TemporaryDirectory() as d:
        try:
            cv.traiter_hello(dict(HELLO, host="192.0.2.1", stockage=d))
            refuse = False
        except cv.Refus as exc:
            refuse = exc.code == "TLS_REQUIS"
        check("sécurité: distant sans TLS refusé", refuse)


def test_expurge():
    log = f"jeton={JETON} empreinte=abcdef0123456789abcdef0123456789 ok"
    nettoye = cv.expurger(log)
    check("expurge: jeton masqué", JETON not in nettoye)
    check("expurge: hexa 32+ masqué", "abcdef0123456789" not in nettoye)
    check("expurge: texte ordinaire conservé", "ok" in nettoye)


def test_boucle():
    stockage = tempfile.mkdtemp()
    hello = dict(HELLO, stockage=stockage)
    entree = io.StringIO("\n".join([
        json.dumps(hello),
        json.dumps({"op": "open", "request_id": REQ_ID, "tache": "créer le connecteur"}),
        json.dumps({"op": "state", "request_id": REQ_ID}),
        json.dumps({"op": "state", "request_id": "00000000-0000-4000-8000-000000000000"}),
        json.dumps({"op": "inconnue"}),
        json.dumps({"op": "open", "request_id": "bidon", "tache": "x"}),
    ]) + "\n")
    sortie = io.StringIO()
    code = cv.boucle(entree, sortie, io.StringIO(), fabrique_manager=FauxManager)
    lignes = [json.loads(l) for l in sortie.getvalue().splitlines()]
    ops = [l["op"] for l in lignes]
    check("boucle: exit 0 sur EOF", code == 0)
    check("boucle: hello_ok négocié", ops[0] == "hello_ok" and lignes[0]["lang_version"] == cv.LANG_VERSION)
    check("boucle: open reçu avec request_id", ops[1] == "open_recu" and lignes[1]["request_id"] == REQ_ID)
    check("boucle: state retrouve le statut", ops[2] == "state" and lignes[2]["statut"] == "envoye")
    check("boucle: request_id inconnu = UNKNOWN sans relance",
          ops[3] == "state" and lignes[3]["statut"] == "UNKNOWN")
    check("boucle: op inconnue = error", ops[4] == "error" and lignes[4]["code"] == "OP_INCONNUE")
    check("boucle: request_id invalide = error", ops[5] == "error" and lignes[5]["code"] == "REQUEST_ID_INVALIDE")
    check("boucle: registre persisté avant envoi", cv.lire_registre(stockage, REQ_ID).get("request_id") == REQ_ID)
    check("boucle: aucun secret dans les réponses",
          all(JETON not in l for l in sortie.getvalue().splitlines()))


def test_boucle_hello_requis():
    entree = io.StringIO(json.dumps({"op": "open", "request_id": REQ_ID, "tache": "x"}) + "\n")
    sortie = io.StringIO()
    cv.boucle(entree, sortie, io.StringIO(), fabrique_manager=FauxManager)
    reponse = json.loads(sortie.getvalue().splitlines()[0])
    check("boucle: commande avant hello refusée", reponse["code"] == "HELLO_REQUIS")


def test_boucle_protocole():
    entree = io.StringIO("ligne cassée\n")
    sortie = io.StringIO()
    code = cv.boucle(entree, sortie, io.StringIO(), fabrique_manager=FauxManager)
    reponse = json.loads(sortie.getvalue().splitlines()[0])
    check("boucle: ligne invalide = PROTOCOLE + exit 2", code == 2 and reponse["code"] == "PROTOCOLE")


def test_banc_contrat_appel():
    """Banc TCC sur socketpair, avec répondant de contrat, sans Manager Go."""
    import socket
    import threading
    import coord_net as net
    import coord_lang_c as lang

    demandes, erreurs, threads = {}, [], []
    couper = set()

    def servir(sock, session):
        entree_seq, sortie_seq = 1, 1
        try:
            while True:
                trame, _ = net.lire_trame(sock, net.PROFIL_LANG)
                net.valider_enveloppe(trame, session)
                assert trame.sequence == entree_seq
                entree_seq += 1
                paquet = json.loads(trame.payload)
                assert paquet["lang_version"] == "0.6"
                lang.verifier(dict(paquet, lang_version=lang.VERSION))
                assert paquet["arrivee"] == "coordinatrice@systeme"
                charge = json.loads(paquet["payload"])
                ident = charge["request_id"]
                recu = {"type": "coord.lang.admission.v1", "packet_id": paquet["id"],
                        "packet_fingerprint": paquet["empreinte"], "status": "ACCEPTED", "code": ""}
                if trame.opcode == net.OP_DEMANDE:
                    assert paquet["intention"] == "DEMANDE"
                    assert charge["type"] == "coord.lang.call.v1"
                    assert charge["operation"] == "mission-vscode.open"
                    assert charge["params"]["type"] == "mission-vscode"
                    assert charge["deadline_at"].endswith("Z")
                    if ident in demandes and demandes[ident] != charge["params"]:
                        retour = (net.OP_ECHEC, {"type": "coord.lang.call.error.v1",
                                  "request_id": ident, "code": "REQUEST_CONFLICT"})
                    else:
                        demandes[ident] = charge["params"]
                        retour = (net.OP_CONTRIBUTION, {"type": "coord.lang.call.result.v1",
                                  "request_id": ident, "status": "SUCCEEDED", "result": {"id": "m1"}})
                else:
                    assert trame.opcode == net.OP_INFO and paquet["intention"] == "INFO"
                    assert charge["type"] == "coord.lang.call.state.v1" and charge["status"] == ""
                    retour = (net.OP_INFO, {"type": "coord.lang.call.state.v1", "request_id": ident,
                              "status": "SUCCEEDED" if ident in demandes else "UNKNOWN"})
                def envoyer(op, objet):
                    nonlocal sortie_seq
                    t = net.TrameTCC(sortie_seq, trame.message_id, session, 2, 0,
                                    op, net.FORMAT_JSON, json.dumps(objet).encode())
                    sock.sendall(net.encoder_trame(t))
                    sortie_seq += 1
                envoyer(net.OP_INFO, recu)
                if ident in couper and trame.opcode == net.OP_DEMANDE:
                    return
                if retour:
                    envoyer(*retour)
        except (EOFError, OSError):
            pass
        except BaseException as exc:
            erreurs.append(repr(exc))
        finally:
            sock.close()

    def connecter():
        a, b = socket.socketpair()
        session = os.urandom(16)
        t = threading.Thread(target=servir, args=(b, session), daemon=True)
        t.start()
        threads.append(t)
        return net.Connexion(a, session)

    config = {"jeton": b"x" * 32, "host": "127.0.0.1", "port": 49152,
              "machine": "poste", "stockage": tempfile.mkdtemp(), "cible": "coordinatrice@systeme"}
    m = cv.ClientManager(config)
    m._connecter = connecter
    try:
        resultat = m.ouvrir(REQ_ID, "tâche")
        check("contrat: ouverture corrélée SUCCEEDED", resultat["status"] == "SUCCEEDED")
        check("contrat: état distant corrélé", m.etat_distant(REQ_ID)["statut"] == "SUCCEEDED")
        inconnu = "123e4567-e89b-42d3-a456-426614174001"
        check("contrat: UNKNOWN distant", m.etat_distant(inconnu)["statut"] == "UNKNOWN")
        try:
            m.ouvrir(REQ_ID, "contenu différent")
            check("contrat: conflit refusé", False)
        except cv.Refus as exc:
            check("contrat: code de conflit propagé", exc.code == "REQUEST_CONFLICT")
        m.fermer()
        ident = "123e4567-e89b-42d3-a456-426614174002"
        couper.add(ident)
        try:
            cv.traiter_open({"request_id": ident, "tache": "coupure"}, config, m)
            check("contrat: coupure incertaine", False)
        except cv.Refus as exc:
            check("contrat: coupure incertaine", exc.code == "REMISE_INCERTAINE")
        m.fermer()
        etat = cv.traiter_state({"request_id": ident}, config, m)
        check("contrat: reprise sans nouvel appel", etat["statut"] == "SUCCEEDED"
              and len(demandes) == 2 and cv.lire_registre(config["stockage"], ident)["statut"] == "incertain")
    finally:
        m.fermer()
        for t in threads:
            t.join(timeout=1)
    check("contrat: aucune erreur du banc", not erreurs, str(erreurs))


def main():
    test_framing()
    test_hello()
    test_request_id()
    test_registre()
    test_registre_concurrent()
    test_refus_distant()
    test_expurge()
    test_boucle()
    test_boucle_hello_requis()
    test_boucle_protocole()
    test_banc_contrat_appel()
    print(f"\n{len(PASS)} PASS, {len(FAIL)} FAIL")
    if FAIL:
        print("E refs:", FAIL)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())



