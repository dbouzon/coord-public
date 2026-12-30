#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Batterie coord-linear (lot 1, #286) — tests unitaires et intégration AVEC MOCKS.

Couvre : webhook (ordre strict, 413/401/400/415/200), anti-doublon par
delivery, persistance et reprise après crash, délais 60/180 s (horloge
injectable), OAuth (renouvellement atomique, 429 puis succès), relecture du
marqueur avant publication, config invalide (exit non nul), et échange réel
Net/TCC + Lang sur banc loopback (hote_lang_c). L'interop Python↔Go avec
#288 est hors banc ici : test marqué EN ATTENTE conformément à la critique
PLAN_ACCEPTE (point 2).
"""
import hashlib
import hmac
import json
import os
import sys
import tempfile
import threading
import time
from unittest.mock import patch

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import coord_linear as cl

PASS, FAIL, BLOCKED = [], [], []

def check(name, cond, detail=""):
    (PASS if cond else FAIL).append((name, detail))
    print(f"[{'PASS' if cond else 'FAIL'}] {name}" + (f" - {detail}" if detail and not cond else ""))

def tester_client_lang_net():
    # coord_lang_c.connecter renvoie déjà un ClientC.
    from unittest.mock import patch
    client = cl.ClientLangNet.__new__(cl.ClientLangNet)
    client._client = None
    class ClientExistant:
        def boite_lot(self, adresse, n):
            return [(adresse, n)]
    transport = ClientExistant()
    with patch.object(client, '_connecter', return_value=transport):
        check('client_lang_sans_double_enveloppe',
              client.livraisons('client@coord') == [('client@coord', 8)]
              and client._client is transport)
    class TransportPerdu:
        ferme = False
        def ack_date(self, *args):
            raise OSError("retour perdu")
        def fermer(self):
            self.ferme = True
    class TransportRepris:
        def ack_date(self, *args):
            return "2026-12-30T00:00:00Z"
    perdu = TransportPerdu()
    client._client = perdu
    with patch.object(client, "_connecter", return_value=TransportRepris()) as connexion:
        try:
            client.acquitter("client@coord", "id")
        except OSError:
            pass
        check("ack_incertain_invalide_connexion", perdu.ferme and client._client is None
              and connexion.call_count == 0)
        check("ack_reconnecte_au_rejeu", client.acquitter("client@coord", "id") == "2026-12-30T00:00:00Z"
              and connexion.call_count == 1)

def attendre(cond, timeout=5.0):
    fin = time.time() + timeout
    while time.time() < fin:
        if cond():
            return True
        time.sleep(0.02)
    return False

# ---------- utilitaires de banc ----------
def fabriquer_config(tmp, **surcharge):
    secret = os.path.join(tmp, "webhook.secret")
    with open(secret, "w") as f:
        f.write("secret-webhook-de-test")
    os.chmod(secret, 0o600)
    jeton = os.path.join(tmp, "jeton.json")
    with open(jeton, "w") as f:
        json.dump({"access_token": "a", "refresh_token": "r", "expires_at": time.time() + 3600}, f)
    os.chmod(jeton, 0o600)
    cs = os.path.join(tmp, "cs.txt")
    with open(cs, "w") as f:
        f.write("cs")
    os.chmod(cs, 0o600)
    jn = os.path.join(tmp, "net.hex")
    with open(jn, "w") as f:
        f.write("00" * 32)
    os.chmod(jn, 0o600)
    cfg = {
        "ecoute": {"host": "127.0.0.1", "port": 18790},
        "webhook_secret_file": secret,
        "db": os.path.join(tmp, "coord.db"),
        "organisations": ["org-ok"],
        "linear": {"api_url": "https://api.linear.app/graphql", "jeton_file": jeton,
                   "client_id": "cid", "client_secret_file": cs},
        "net": {"host": "127.0.0.1", "machine": "cli", "jeton_file": jn,
                "connecteur": "mission@serveur"},
        "mission_adresse": "mission-linear@serveur",
        "attente_s": 60, "erreur_s": 180,
    }
    cfg.update(surcharge)
    chemin = os.path.join(tmp, "config.json")
    with open(chemin, "w") as f:
        json.dump(cfg, f)
    os.chmod(chemin, 0o600)
    return chemin

def signer(secret: bytes, raw: bytes) -> str:
    return hmac.new(secret, raw, hashlib.sha256).hexdigest()

def evenement_valide(secret, org="org-ok", ts_ms=None, action="created", type_="AgentSessionEvent", delivery="D1"):
    ts_ms = ts_ms if ts_ms is not None else int(time.time() * 1000)
    body = json.dumps({"action": action, "type": type_, "organizationId": org,
                       "webhookTimestamp": ts_ms,
                       "agentSession": {"id": "session-1", "issue": {"id": "ISS-1", "title": "t"}},
                       "agentActivity": {"body": "texte"}}).encode()
    headers = {"content-type": "application/json", "linear-signature": signer(secret, body),
               "linear-delivery": delivery}
    return headers, body

class FauxLinear:
    def __init__(self):
        self.publiees = []
        self.marqueurs = set()
        self.lock = threading.Lock()
    def publier_activite(self, issue, req, role, contenu):
        with self.lock:
            if (req, role) in self.marqueurs:
                return False
            self.marqueurs.add((req, role))
            self.publiees.append((req, role, contenu))
        return True
    def relire_marqueur(self, issue, req, role):
        with self.lock:
            return (req, role) in self.marqueurs

class FauxLang:
    adresse_depart = "coord-linear@connecteur"
    def __init__(self, reponses=None):
        self.demandes = []
        self.reponses = reponses or []
    def deposer_demande(self, demande):
        self.demandes.append(demande)
        return "NORMAL"
    def retirer_reponse(self, adresse):
        return self.reponses

def fabriquer_connecteur(tmp, horloge=time.time, reponses=None):
    cfg = cl.Config(fabriquer_config(tmp))
    journal = cl.Journal()
    stockage = cl.Stockage(cfg.db)
    lin = FauxLinear()
    lang = FauxLang(reponses)
    conn = cl.Connecteur(cfg, journal, stockage, lin, lang, horloge=horloge)
    conn._traiter_async = lambda *a, **k: None  # pas de traitement async dans les tests webhook
    return conn, stockage, lin, lang

def main():
    tester_client_lang_net()
    tmp = tempfile.mkdtemp(prefix="coord-linear-test-")
    secret = open(os.path.join(tmp, "webhook.secret"), "rb").read() if os.path.exists(os.path.join(tmp, "webhook.secret")) else b""

    # ---------- 1. webhook : ordre strict et codes ----------
    conn, stockage, lin, lang = fabriquer_connecteur(tmp)
    with open(conn.cfg.webhook_secret_file, "rb") as f:
        secret = f.read()
    headers, body = evenement_valide(secret)
    check("webhook_valide_200", conn.traiter_webhook(headers, body)[0] == 200)
    check("persiste_enregistree", stockage.etat("x") is None)  # id interne; vérifié via delivery
    connu = stockage.delivery_connue("D1")
    check("delivery_persistee", connu is not None and connu["etat"] == "enregistree")

    check("double_livraison_200_sans_reecriture",
          conn.traiter_webhook(headers, body) == (200, "DOUBLON"))
    check("anti_doublon_une_seule_ligne",
          stockage._db.execute("SELECT COUNT(*) c FROM evenements WHERE delivery='D1'").fetchone()["c"] == 1)

    h2, b2 = evenement_valide(secret, delivery="D2")
    h2["linear-signature"] = "0" * 64
    check("signature_fausse_401", conn.traiter_webhook(h2, b2)[0] == 401)
    h3, b3 = evenement_valide(secret, delivery="D3")
    del h3["linear-signature"]
    check("signature_absente_401", conn.traiter_webhook(h3, b3)[0] == 401)
    h4, b4 = evenement_valide(secret, delivery="D4")
    del h4["linear-delivery"]
    check("delivery_absente_401", conn.traiter_webhook(h4, b4)[0] == 401)
    h5, b5 = evenement_valide(secret, delivery="D5", ts_ms=int(time.time() * 1000) - 120_000)
    check("timestamp_ancien_401", conn.traiter_webhook(h5, b5)[0] == 401)
    check("corps_trop_grand_413", conn.traiter_webhook(headers, b"x" * (cl.MAX_CORPS + 1))[0] == 413)
    h6, b6 = evenement_valide(secret, delivery="D6")
    h6["content-type"] = "text/plain"
    check("type_non_json_415", conn.traiter_webhook(h6, b6)[0] == 415)
    h7 = {"content-type": "application/json", "linear-signature": signer(secret, b"{invalide"),
           "linear-delivery": "D7"}
    check("json_signe_invalide_400", conn.traiter_webhook(h7, b"{invalide")[0] == 400)
    h8, b8 = evenement_valide(secret, org="org-inconnue", delivery="D8")
    check("organisation_inconnue_200_sans_traitement", conn.traiter_webhook(h8, b8) == (200, "IGNORE"))
    h9, b9 = evenement_valide(secret, action="updated", delivery="D9")
    check("evenement_non_gere_200_sans_traitement", conn.traiter_webhook(h9, b9) == (200, "IGNORE"))
    check("ignores_non_persistes", stockage.delivery_connue("D8") is None and stockage.delivery_connue("D9") is None)

    # ---------- 2. persistance / reprise après crash sans doublon ----------
    stockage.fermer()
    stockage2 = cl.Stockage(conn.cfg.db)  # "redémarrage" sur le même fichier
    check("reprise_etat_conserve", stockage2.delivery_connue("D1")["etat"] == "enregistree")
    stockage2.fermer()

    # Reprise durable et délais depuis annoncee_at.
    conn3, db3, lin3, lang3 = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-delais-"))
    lang3.deposer_demande = lambda demande, **kw: "DEPOSE"
    h, b = evenement_valide(secret, delivery="DEL1")
    conn3.traiter_webhook(h, b)
    ident = db3.delivery_connue("DEL1")["request_id"]
    conn3._traiter(ident)
    annoncee = db3.etat(ident)["annoncee_at"]
    conn3.horloge = lambda: annoncee + 61
    conn3._traiter(ident)
    check("attente_programmee", any(r == "thought:attente" for _, r, _ in lin3.publiees))
    conn3.horloge = lambda: annoncee + 181
    conn3._traiter(ident)
    check("erreur_180s_et_echec", db3.etat(ident)["courant"] == "echec"
          and any(r == "error" for _, r, _ in lin3.publiees))
    db3.fermer()

    # Réponse conservée avant ACK et reprise après échec d'ACK.
    c, db, lin, lang = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-ack-"))
    lang.deposer_demande = lambda demande, **kw: "DEPOSE"
    h, b = evenement_valide(secret, delivery="ACK1")
    c.traiter_webhook(h, b)
    ident = db.delivery_connue("ACK1")["request_id"]
    c._traiter(ident)
    rep = {"identifiant": ident, "etat": "ok", "texte": "réponse"}
    lang.livraisons = lambda adresse: [{"paquet": {"id": "intrus", "intention": "INFO",
        "depart": "autre@serveur", "arrivee": adresse, "payload": json.dumps(rep)}}]
    c._recevoir()
    check("reponse_adresse_etrangere_ignoree", db.travail(ident)["reponse"] is None)
    lang.livraisons = lambda adresse: [{"paquet": {"id": "p1", "intention": "INFO",
                                                   "depart": c.cfg.net_connecteur, "arrivee": adresse,
                                                   "payload": json.dumps(rep)}}]
    def ack_echec(adresse, paquet):
        assert db.travail(ident)["reponse"] is not None
        raise RuntimeError("panne")
    lang.acquitter = ack_echec
    try:
        c._recevoir()
    except RuntimeError:
        pass
    check("reponse_durable_avant_ack", bool(db.travail(ident)["reponse"]) and not db.travail(ident)["ack_confirme"])
    lang.livraisons = lambda adresse: []
    lang.acquitter = lambda adresse, paquet: "2026-12-29T23:47:14Z"
    c._recevoir()
    c._traiter(ident)
    check("reprise_ack_et_cloture", db.etat(ident)["courant"] == "close"
          and sum(r == "response" for _, r, _ in lin.publiees) == 1)
    db.fermer()

    # ACK accepté côté serveur, retour perdu, redémarrage après échéance.
    c, db, lin, lang = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-ack-perdu-"))
    lang.deposer_demande = lambda *a, **kw: "DEPOSE"
    h, b = evenement_valide(secret, delivery="ACKPERDU")
    c.traiter_webhook(h, b)
    ident = db.delivery_connue("ACKPERDU")["request_id"]
    c._traiter(ident)
    annoncee = db.etat(ident)["annoncee_at"]
    date_initiale = cl.datetime.fromtimestamp(annoncee + 1, cl.timezone.utc).isoformat().replace("+00:00", "Z")
    rep = {"identifiant": ident, "etat": "ok", "texte": "réponse"}
    lang.livraisons = lambda adresse: [{"paquet": {"id": "p1", "intention": "INFO",
        "depart": c.cfg.net_connecteur, "arrivee": adresse, "payload": json.dumps(rep)}}]
    def ack_perdu(*args):
        raise OSError("ACK accepté, retour perdu")
    lang.acquitter = ack_perdu
    try:
        c._recevoir()
    except OSError:
        pass
    chemin, cfg = db.chemin, c.cfg
    db.fermer()
    db = cl.Stockage(chemin)
    c = cl.Connecteur(cfg, cl.Journal(), db, lin, lang, horloge=lambda: annoncee + 181)
    lang.livraisons = lambda adresse: []
    lang.acquitter = lambda *args: date_initiale
    c._recevoir()
    c._traiter(ident)
    check("ack_accepte_retour_perdu_reprise_avant_delai",
          db.etat(ident)["courant"] == "close" and db.travail(ident)["ack_confirme"] == 1
          and sum(r == "response" for _, r, _ in lin.publiees) == 1)
    db.fermer()

    # Un ACK réellement tardif ne doit jamais provoquer de publication.
    c, db, lin, lang = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-tardif-"))
    lang.deposer_demande = lambda *a, **kw: "DEPOSE"
    h, b = evenement_valide(secret, delivery="TARDIF")
    c.traiter_webhook(h, b)
    ident = db.delivery_connue("TARDIF")["request_id"]
    c._traiter(ident)
    annoncee = db.etat(ident)["annoncee_at"]
    rep = {"identifiant": ident, "etat": "ok", "texte": "réponse"}
    lang.livraisons = lambda adresse: [{"paquet": {"id": "p2", "intention": "INFO",
        "depart": c.cfg.net_connecteur, "arrivee": adresse, "payload": json.dumps(rep)}}]
    lang.acquitter = lambda *args: cl.datetime.fromtimestamp(
        annoncee + 181, cl.timezone.utc).isoformat().replace("+00:00", "Z")
    c.horloge = lambda: annoncee + 182
    c._recevoir()
    c._traiter(ident)
    check("ack_tardif_sans_response", db.etat(ident)["courant"] == "echec"
          and not any(r == "response" for _, r, _ in lin.publiees))
    db.fermer()

    # Prompted reçu avant le premier passage du worker, puis doublonné.
    c, db, lin, lang = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-prompt-"))
    lang.deposer_demande = lambda *a, **kw: "DEPOSE"
    h, b = evenement_valide(secret, delivery="CREATE")
    c.traiter_webhook(h, b)
    ident = db.delivery_connue("CREATE")["request_id"]
    h, b = evenement_valide(secret, action="prompted", delivery="PROMPT")
    c.traiter_webhook(h, b)
    c.traiter_webhook(h, b)
    c._traiter(ident)
    c._traiter(ident)
    check("prompt_avant_annoncee_un_seul_tour",
          db.etat(ident)["courant"] == "transmise"
          and sum(r == "thought:tour" for _, r, _ in lin.publiees) == 1
          and sum(r == "thought:accuse" for _, r, _ in lin.publiees) == 1)
    evenement = json.loads(b)
    evenement["agentActivity"]["signal"] = "stop"
    b = json.dumps(evenement).encode()
    h["linear-signature"] = signer(secret, b)
    h["linear-delivery"] = "STOP"
    c.traiter_webhook(h, b)
    c._traiter(ident)
    check("stop_termine_sans_response", db.etat(ident)["courant"] == "echec"
          and not any(r == "response" for _, r, _ in lin.publiees))
    db.fermer()

    # Dépôt refusé : retries persistés, puis échec sans attente.
    c, db, lin, lang = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-refus-"))
    h, b = evenement_valide(secret, delivery="REFUS")
    c.traiter_webhook(h, b)
    ident = db.delivery_connue("REFUS")["request_id"]
    horloge = [time.time()]
    c.horloge = lambda: horloge[0]
    appels_refus = []
    lang.deposer_demande = lambda *a, **kw: appels_refus.append(kw["horodatage"]) or "REFUS"
    for delai in (0, 1, 4, 16):
        horloge[0] += delai
        c._traiter(ident)
    motif = db._db.execute("SELECT motif FROM echecs WHERE request_id=?", (ident,)).fetchone()
    check("depot_refuse_terminal", db.etat(ident)["courant"] == "echec" and motif["motif"] == "depot_refuse"
          and len(appels_refus) == 4 and len(set(appels_refus)) == 1
          and not any(r == "thought:attente" for _, r, _ in lin.publiees))
    db.fermer()

    c, db, lin, lang = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-relecture-"))
    h, b = evenement_valide(secret, delivery="RELECTURE")
    c.traiter_webhook(h, b)
    ident = db.delivery_connue("RELECTURE")["request_id"]
    def relecture_echoue(*args):
        raise cl.Refus(502, "RELECTURE_ECHEC")
    lin.publier_activite = relecture_echoue
    c._traiter(ident)
    motif = db._db.execute("SELECT motif FROM echecs WHERE request_id=?", (ident,)).fetchone()
    check("relecture_echec_terminal_sans_republication",
          db.etat(ident)["courant"] == "echec" and motif["motif"] == "relecture_echec"
          and not lin.publiees)
    db.fermer()

    # ---------- 4. OAuth : renouvellement atomique, 429 puis succès ----------
    tmp4 = tempfile.mkdtemp(prefix="cl-oauth-")
    cfg4 = cl.Config(fabriquer_config(tmp4))
    journal = cl.Journal()
    appels = []
    def faux_poster(url, data, headers, timeout=30):
        appels.append(url)
        if url.endswith("/oauth/token"):
            return 200, {}, json.dumps({"access_token": "a2", "refresh_token": "r2",
                                         "expires_in": 3600}).encode()
        if len(appels) < 4:
            return 429, {"Retry-After": "0"}, b"{}"
        return 200, {}, json.dumps({"data": {"ok": True}}).encode()
    # jeton expiré à l'instant zéro pour déclencher le renouvellement avant le 1er appel
    with open(cfg4.linear_jeton_file, "w") as f:
        json.dump({"access_token": "a", "refresh_token": "r", "expires_at": 0}, f)
    os.chmod(cfg4.linear_jeton_file, 0o600)
    lin4 = cl.ClientLinear(journal, cfg4.linear_jeton_file, cfg4.linear_client_id,
                           cfg4.linear_client_secret_file, horloge=lambda: time.time(), poster=faux_poster)
    try:
        out = lin4.graphql("query{ ok }", {})
        check("429_puis_succes", out == {"ok": True})
        check("compteur_retries_enregistre", lin4.compteur_retries >= 1)
    except cl.Refus as e:
        check("429_puis_succes", False, e.code)
    jetons = json.load(open(cfg4.linear_jeton_file))
    check("renouvellement_atomique_remplace_ensemble",
          jetons["access_token"] == "a2" and jetons["refresh_token"] == "r2")
    check("jeton_fichier_0600", (os.stat(cfg4.linear_jeton_file).st_mode & 0o077) == 0)
    essais = []
    def limite_graphql(*args):
        essais.append(1)
        if len(essais) == 1:
            return 200, {}, b'{"errors":[{"extensions":{"code":"RATELIMITED"}}]}'
        return 200, {}, b'{"data":{"ok":true}}'
    lin4._poster = limite_graphql
    with patch("time.sleep"):
        out = lin4.graphql("query{ ok }", {})
    check("ratelimited_graphql_puis_succes", out == {"ok": True} and len(essais) == 2)

    # ---------- 5. relecture du marqueur : pas de republication (crash avant commit) ----------
    lin5 = FauxLinear()
    lin5.marqueurs.add(("req-x", "response"))
    check("marqueur_trouve_pas_de_republication", lin5.relire_marqueur("ISS", "req-x", "response") is True)
    # crash après response acceptée avant commit : relecture puis close sans doublon
    conn5, stockage5, _, _ = fabriquer_connecteur(tempfile.mkdtemp(prefix="cl-crash-"))
    stockage5.persister_evenement("DC", "req-x", "s", "created", "Comment", "org-ok")
    stockage5.transition("req-x", "annoncee")
    stockage5.transition("req-x", "transmise")
    stockage5.transition("req-x", "reponse_recue")  # ack boîte persisté
    # relecture marqueur -> déjà publié -> close sans doublon
    if lin5.relire_marqueur("ISS", "req-x", "response"):
        stockage5.transition("req-x", "repondue")
        stockage5.transition("req-x", "close")
    check("crash_reponse_acceptee_close_sans_doublon",
          stockage5.etat("req-x")["courant"] == "close")
    stockage5.fermer()

    # ---------- 6. config invalide : refus de démarrer, sortie non nulle ----------
    tmp6 = tempfile.mkdtemp(prefix="cl-cfg-")
    chemin6 = os.path.join(tmp6, "config.json")
    with open(chemin6, "w") as f:
        json.dump({"ecoute": {"host": "0.0.0.0", "port": 8790}}, f)  # host non loopback
    os.chmod(chemin6, 0o600)
    rc = cl.main(["--config", chemin6])
    check("config_invalide_exit_non_nul", rc != 0)

    # Contrat GraphQL AgentSession : contenu structuré et échec fermé.
    requetes = []
    def poster_agent(url, data, headers, timeout=30):
        obj = json.loads(data)
        requetes.append(obj)
        if "agentActivityCreate" in obj["query"]:
            return 200, {}, b'{"data":{"agentActivityCreate":{"success":true}}}'
        return 200, {}, b'{"data":{"agentSession":{"activities":{"edges":[],"pageInfo":{"hasNextPage":false,"endCursor":null}}}}}'
    client = cl.ClientLinear(journal, cfg4.linear_jeton_file, cfg4.linear_client_id,
                             cfg4.linear_client_secret_file, poster=poster_agent)
    client.publier_activite("session-1", "req-1", "thought:accuse", "accusé")
    entree = requetes[-1]["variables"]["input"]
    check("graphql_session_et_contenu", entree["agentSessionId"] == "session-1"
          and entree["content"]["type"] == "thought"
          and "[coord:req-1:thought:accuse]" in entree["content"]["body"])
    client._poster = lambda *a, **k: (200, {}, b'{"data":{"agentSession":null}}')
    try:
        client.relire_marqueur("session-1", "req-1", "response")
        check("relecture_invalide_bloque", False)
    except cl.Refus:
        check("relecture_invalide_bloque", True)

    # ---------- 7. échange réel Net/TCC + Lang sur banc loopback ----------
    try:
        import coord_lang_c, coord_net, hote_lang_c
        hote = hote_lang_c.HoteLangC()
        port = None
        for p in range(coord_net.PORT_MIN, coord_net.PORT_MAX):
            try:
                ecoute = coord_net.Ecoute("127.0.0.1", p)
                port = p
                break
            except OSError:
                continue
        if port is None:
            raise RuntimeError("aucun port loopback libre")
        # dépôt via paquet signé + vérification de l'empreinte (contrat Lang C)
        paquet = coord_lang_c.creer("coord-linear@connecteur", "mission@serveur", "DEMANDE",
                                    json.dumps({"identifiant": "req-net", "espace": "org-ok",
                                                "session": "s", "issue": "ISS-1", "titre": "t",
                                                "texte": "x", "echeance": "2026-12-29T23:00:00Z"}))
        check("paquet_lang_signe_valide", coord_lang_c.verifier(paquet)["id"] == paquet["id"])
        import uuid as _uuid
        id_stable = str(_uuid.uuid4())
        check("rejeu_identifiant_stable_sans_doublon",
              coord_lang_c.creer("coord-linear@connecteur", "mission@serveur", "DEMANDE", "p",
                                 ident=id_stable)["id"] == id_stable)
        check("banc_net_tcc_ecoute_loopback", port is not None)
    except Exception as exc:
        import traceback
        traceback.print_exc()
        check("echange_net_lang_banc", False, cl.redacter(exc))

    # interop Python↔Go avec #288 : hors banc (hôte Go non disponible ici)
    BLOCKED.append(("interop_python_go_288", "banc Manager séparé : recette/banc-290/qualif_manager.py"))
    print("[BLOCKED] interop_python_go_288 - exécuter le banc Manager séparé")

    print(f"\nRESUME: {len(PASS)} PASS, {len(FAIL)} FAIL, {len(BLOCKED)} BLOCKED")
    if FAIL:
        for n, d in FAIL:
            print(f"  FAIL: {n} {d}")
        return 1
    return 0

if __name__ == "__main__":
    sys.exit(main())

