#!/usr/bin/env python3
# Qualification #290 : connecteur de PRODUCTION coord-linear (ClientLangNet,
# PR #289) contre le bus Go mission-linear (PR #287) via Coord Net/TCC/Lang,
# sans aucun pont de version (Lang 0.8 admis explicitement en atelier côté Go).
# phase1 : dépôt demande (DEPOSE), réponse factice, rejeu (DOUBLON), conflit
#          (CONFLIT). ACK reporté après crash.
# phase2 : relecture durable de la réponse, ACK x2 avec ack_le identique reçu
#          SUR Net/TCC (ack_date), boîte vide après ACK, rejeu post-crash
#          (DOUBLON), aucun doublon en base.
# Usage : qualif_290.py <machine> <jeton_hex> <bus.sqlite> phase1|phase2
import json
import os
import sqlite3
import sys
import time
import uuid

sys.path.insert(0, "connecteur/coord-linear")
sys.path.insert(0, "protocols/coord-lang/python/coord-lang-c")
import coord_linear as cl  # noqa: E402
import coord_net  # noqa: E402

ADRESSE_DEPART = "coord-linear@connecteur"
ADRESSE_MISSION = "mission-linear@coord"

ECHECS = 0


def log(msg):
    print("[QUALIF-290]", msg, flush=True)


def check(nom, ok, detail=""):
    global ECHECS
    log(("PASS " if ok else "FAIL ") + nom + ((" | " + detail) if detail else ""))
    if not ok:
        ECHECS += 1


def fabriquer_lang(machine, jeton_hex, tmpdir):
    jeton_file = os.path.join(tmpdir, "jeton-machine.hex")
    with open(jeton_file, "w") as f:
        f.write(jeton_hex)
    os.chmod(jeton_file, 0o600)
    journal = cl.Journal(open(os.path.join(tmpdir, "journal-qualif.jsonl"), "a"))
    return cl.ClientLangNet(journal, "127.0.0.1", machine, jeton_file,
                           ADRESSE_MISSION, coord_net.PORT_COORDINATRICE, ADRESSE_DEPART)


def demande(ident):
    return {"identifiant": ident, "espace": "dbouzon", "session": "s-290",
            "issue": "COORD-290", "titre": "Qualif #290", "texte": "mention factice",
            "echeance": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 180))}


def attendre_reponse(lang, timeout=30.0):
    fin = time.time() + timeout
    while time.time() < fin:
        for livre in lang.livraisons(ADRESSE_DEPART):
            p = livre["paquet"]
            if p.get("intention") != "INFO":
                continue
            try:
                rep = json.loads(p["payload"])
            except ValueError:
                continue
            if set(rep) == {"identifiant", "etat", "texte"} and rep.get("etat") in ("ok", "erreur"):
                return p, rep
        time.sleep(0.2)
    return None, None


def ack_le_registre(db, adresse, paquet_id):
    con = sqlite3.connect("file:%s?mode=ro" % db, uri=True)
    try:
        row = con.execute("SELECT ack_le FROM livraisons WHERE adresse=? AND paquet_id=?",
                          (adresse, paquet_id)).fetchone()
        return row[0] if row else None
    finally:
        con.close()


def compter_livraisons(db, adresse):
    con = sqlite3.connect("file:%s?mode=ro" % db, uri=True)
    try:
        return con.execute("SELECT COUNT(*) FROM livraisons WHERE adresse=?",
                           (adresse,)).fetchone()[0]
    finally:
        con.close()


def main():
    machine, jeton_hex, db, mode = sys.argv[1:5]
    tmpdir = os.path.dirname(db)
    etat_path = os.path.join(tmpdir, "etat-qualif.json")
    lang = fabriquer_lang(machine, jeton_hex, tmpdir)

    if mode == "phase1":
        ident = str(uuid.uuid4())
        d = demande(ident)
        statut = lang.deposer_demande(d)
        check("depot_demande_statut", statut in ("DEPOSE", "DOUBLON"), "statut=" + str(statut))

        p, rep = attendre_reponse(lang)
        check("reponse_factice_lue_nettcc", p is not None and rep is not None)
        if p is None:
            log("PHASE1 ECHECS=%d" % ECHECS)
            return 1
        check("reponse_schema", rep.get("identifiant") == ident and rep.get("etat") == "ok",
              json.dumps(rep, ensure_ascii=False)[:140])
        rep_id = p["id"]

        statut2 = lang.deposer_demande(d)
        check("rejeu_meme_contenu_doublon", statut2 == "DOUBLON", "statut=" + str(statut2))

        d2 = dict(d)
        d2["texte"] = "contenu différent"
        statut3 = lang.deposer_demande(d2)
        check("conflit_contenu_different", statut3 == "CONFLIT", "statut=" + str(statut3))

        with open(etat_path, "w") as f:
            json.dump({"identifiant": ident, "reponse_id": rep_id, "demande": d}, f)
        log("PHASE1_DONE ECHECS=%d (ACK reporté après crash)" % ECHECS)
        return 1 if ECHECS else 0

    # phase2 : après crash + redémarrage sur le même -dir
    with open(etat_path) as f:
        etat = json.load(f)
    rep_id = etat["reponse_id"]

    p, rep = attendre_reponse(lang)
    check("reponse_relisible_apres_crash_nettcc",
          p is not None and p["id"] == rep_id and rep.get("identifiant") == etat["identifiant"])

    # ACK via le connecteur de production : ack_date = date du premier ACK
    # reçue SUR Net/TCC (champ ack_le de la trame retour).
    date1 = lang.acquitter(ADRESSE_DEPART, rep_id)
    check("ack_nettcc_avec_date", isinstance(date1, str) and date1.endswith("Z"), "ack_le=" + str(date1))
    date2 = lang.acquitter(ADRESSE_DEPART, rep_id)
    check("ack_idempotent_meme_date_sur_transport", date1 == date2, "%s vs %s" % (date1, date2))
    check("ack_le_transport_egale_registre", ack_le_registre(db, ADRESSE_DEPART, rep_id) == date1,
          "registre=%s" % ack_le_registre(db, ADRESSE_DEPART, rep_id))

    reste = lang.livraisons(ADRESSE_DEPART)
    check("boite_vide_apres_ack", len(reste) == 0, "reste=%d" % len(reste))

    statut3 = lang.deposer_demande(etat["demande"])
    check("rejeu_post_crash_doublon", statut3 == "DOUBLON", "statut=" + str(statut3))

    check("pas_de_doublon_en_base",
          compter_livraisons(db, ADRESSE_MISSION) == 1 and compter_livraisons(db, ADRESSE_DEPART) == 1,
          "mission=%d client=%d" % (compter_livraisons(db, ADRESSE_MISSION),
                                    compter_livraisons(db, ADRESSE_DEPART)))

    log("PHASE2_DONE ECHECS=%d" % ECHECS)
    return 1 if ECHECS else 0


if __name__ == "__main__":
    sys.exit(main())
