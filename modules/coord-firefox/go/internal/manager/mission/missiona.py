#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: Apache-2.0
"""Mission A de COORD Manager. Dialogue Rail à trois, sans nouvelle tentative."""
import argparse
import copy
import threading
import importlib.util
import json
import os
from pathlib import Path
import sys
import time
import urllib.error
import urllib.parse
import urllib.request

BASE = Path(__file__).resolve().parent


def trouver_racine():
    for parent in BASE.parents:
        if (parent / "coord-rail" / "coord_rail11.py").exists():
            return parent
    return BASE.parent


MOTEUR = trouver_racine() / "coord-rail" / "coord_rail11.py"
CARTE = trouver_racine() / "coord-rail" / "carte-rail.txt"
ROLES = ("proposant", "ameliorateur", "evaluateur")
ACTEURS = ("acteur1", "acteur2", "acteur3")


def charger_rail():
    spec = importlib.util.spec_from_file_location("missiona_rail", MOTEUR)
    module = importlib.util.module_from_spec(spec)
    sys.modules[spec.name] = module
    spec.loader.exec_module(module)
    return module


def valider(c):
    if not isinstance(c, dict) or set(c) - {
        "theme", "modeles", "gateway", "timeout_s", "timeout_acteur1_s",
        "silence_s", "critique_s", "max_messages"
    }:
        raise ValueError("Configuration inconnue ou invalide")
    if not isinstance(c.get("theme"), str) or not c["theme"].strip():
        raise ValueError("Thème du pilote requis")
    if not isinstance(c.get("modeles"), dict) or set(c["modeles"]) != set(ROLES):
        raise ValueError("Les trois modèles doivent être affectés")
    if any(not isinstance(v, str) or not v.strip() for v in c["modeles"].values()):
        raise ValueError("Identifiant de modèle vide")
    u = urllib.parse.urlsplit(c.get("gateway", ""))
    if (u.scheme != "http" or u.hostname not in ("127.0.0.1", "::1")
            or u.username or u.password or u.query or u.fragment or not u.port
            or u.path != "/v1/chat/completions"):
        raise ValueError("Gateway HTTP loopback explicite requise")
    defaults = {"timeout_s": 5, "timeout_acteur1_s": 60, "silence_s": 5,
                "critique_s": 5}
    for k, v in defaults.items():
        c.setdefault(k, v)
        if type(c[k]) not in (int, float) or not 0 < c[k] <= v:
            raise ValueError("Limite invalide : " + k)
    c.setdefault("max_messages", 24)
    if type(c["max_messages"]) is not int or c["max_messages"] < 1:
        raise ValueError("max_messages doit être un entier positif (défaut 24)")
    return c


class SansRedirection(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


def appel(c, acteur, consigne, contexte, delai, jeton):
    """Une seule requête HTTP. Aucun retry, aucune redirection."""
    role = ROLES[ACTEURS.index(acteur)]
    corps = json.dumps({
        "model": c["modeles"][role], "max_tokens": 1000,
        "messages": [{"role": "system", "content": consigne},
                     {"role": "user", "content": contexte}]
    }).encode()
    if len(corps) // 4 > 20000:
        raise ValueError("PLAFOND_ENTREE_ESTIMATIF_20000")
    req = urllib.request.Request(c["gateway"], data=corps, method="POST",
        headers={"Content-Type": "application/json", "Authorization": "Bearer " + jeton})
    with urllib.request.build_opener(urllib.request.ProxyHandler({}), SansRedirection).open(req, timeout=delai) as r:
        data = json.load(r)
    return data["choices"][0]["message"]["content"], data.get("usage") or {}


def executer(c, transporter=appel):
    rail = charger_rail()
    session = rail.Session(actors=list(ACTEURS))
    trace, historique, exclus = [], [], set()
    compte = {a: {"appels": 0, "entrants": 0, "sortants": 0,
                  "usage_incomplet": False} for a in ACTEURS}
    jeton = os.environ.get("COORD_BRIDGE_JETON", "")
    if transporter is appel and not jeton:
        raise ValueError("COORD_BRIDGE_JETON requis")
    messages = 0
    try:
        carte = CARTE.read_text(encoding="utf-8")
    except OSError:
        carte = ""
    vu = {a: 0 for a in ACTEURS}          # indice du dernier message vu par acteur
    carte_envoyee = {a: False for a in ACTEURS}
    delai = {}
    for a in ACTEURS:
        t0 = time.monotonic()
        rep, h, ok, _u = None, None, False, {}
        try:
            rep, _u = transporter(c, a, "Réponds exactement HELLO.", "{}", 5, jeton)
            h = time.monotonic() - t0
            ok = isinstance(rep, str) and rep.strip().upper() == "HELLO"
        except Exception:
            ok = False
        compte[a]["appels"] += 1
        for cle, champ in (("entrants", "prompt_tokens"), ("sortants", "completion_tokens")):
            n = (_u or {}).get(champ)
            if type(n) is int and n >= 0:
                compte[a][cle] += n
            else:
                compte[a]["usage_incomplet"] = True
        if a == "acteur1":
            delai[a] = c["timeout_acteur1_s"]
            trace.append({"acteur": a, "hello": "OK" if ok else "NON_VALIDE", "duree_s": h, "delai_s": delai[a]})
        elif not ok:
            exclus.add(a)
            trace.append({"acteur": a, "hello": "ECHEC", "duree_s": h, "exclusion": "HELLO_INVALIDE"})
        else:
            delai[a] = max(h + 5, 5.0)
            trace.append({"acteur": a, "hello": "OK", "duree_s": h, "delai_s": delai[a]})

    def noter(a, resultat, usage=None):
        d = compte[a]
        d["appels"] += 1
        usage = usage or {}
        for cle, champ in (("entrants", "prompt_tokens"), ("sortants", "completion_tokens")):
            n = usage.get(champ)
            if type(n) is int and n >= 0:
                d[cle] += n
            else:
                d["usage_incomplet"] = True
        trace.append({"acteur": a, "appel": resultat})

    def droits_rail(a):
        # Sondage sur copie de session : couples intention/référence réellement
        # recevables par cet acteur (ex. ANS vers INFO, pas d'auto-acceptation).
        base = copy.deepcopy(session)
        refs = sorted(base.frames.keys())[-5:] or [0]
        droits = []
        for intention in base.permitted_intentions():
            candidats = ["VOTE ?", "VOTE +"] if intention == "VOTE" else [intention]
            for cand in candidats:
                ok_refs = []
                for r in refs:
                    sonde = copy.deepcopy(base)
                    trame = (f"{cand} #{r}\ncorps de sonde\n.\n" if r else f"{cand}\ncorps de sonde\n.\n")
                    ev = sonde.receive_turn(a, trame)
                    if any(e["type"] == "frame" for e in ev):
                        ok_refs.append(r)
                if ok_refs:
                    droits.append({"intention": cand, "refs": ok_refs})
        return {"etat": base.state, "acteur": a, "droits": droits}

    def contexte_pour(a, complet=False):
        # Acteur 1 : carte complète et dialogue intégral à chaque appel.
        # Acteurs 2/3 : carte une seule fois par session, puis seulement les
        # trames nouvelles, les droits Rail calculés sur copie de session et
        # la référence courante. En contestation (complet=True), le dialogue
        # intégral est transmis pour que la synthèse soit examinée avec les
        # propositions originales sous les yeux.
        ref = historique[-1]["n"] if historique else 0
        droits = droits_rail(a)
        if a == "acteur1" or not carte_envoyee[a]:
            carte_envoyee[a] = True
            vu[a] = len(historique)
            return json.dumps({"theme": c["theme"], "carte": carte,
                               "dialogue": historique, "ref": ref, "droits": droits}, ensure_ascii=False)
        if complet:
            return json.dumps({"theme": c["theme"], "dialogue": historique,
                               "ref": ref, "droits": droits}, ensure_ascii=False)
        nouveau = historique[vu[a]:]
        vu[a] = len(historique)
        return json.dumps({"theme": c["theme"], "dialogue": nouveau,
                           "ref": ref, "droits": droits}, ensure_ascii=False)

    def ajouter(a, entete, texte=""):
        nonlocal messages
        if messages >= c["max_messages"]:
            return None
        lignes = texte.replace("\r", "").splitlines()
        corps = "\n".join(("." + l if l.startswith(".") else l) for l in lignes)
        trame = entete + "\n" + (corps + "\n" if corps else "") + ".\n"
        ev = session.receive_turn(a, trame)
        frames = [e["frame"] for e in ev if e["type"] == "frame"]
        if not frames:
            trace.append({"acteur": a, "rejet_rail": True})
            return None
        fr = frames[0]
        messages += 1
        historique.append({"n": fr.numero, "acteur": a, "trame": trame})
        return fr.numero

    def unique(a, prompt, contexte_appel, delai):
        if a in exclus:
            return None
        try:
            texte, usage = transporter(c, a, prompt, contexte_appel, delai, jeton)
            if not isinstance(texte, str) or not texte.strip():
                noter(a, "SORTIE_VIDE", usage)
                exclus.add(a)
                return None
            noter(a, "OK", usage)
            return texte.strip()
        except (OSError, ValueError, KeyError, IndexError, TypeError):
            noter(a, "ERREUR_OU_TIMEOUT")
            exclus.add(a)
            return None

    # Les workers ne modifient que leur propre résultat. Le fil principal
    # décide des échéances et tient les compteurs. Une requête encore en vol
    # ne provoque jamais une attente supplémentaire ni un second appel.
    en_vol = {}
    verrou = threading.Lock()

    def recolter():
        for a, rec in list(en_vol.items()):
            with verrou:
                arrivee = rec["arrivee"]
                resultat = rec["resultat"]
            if arrivee is None:
                continue
            en_vol.pop(a, None)
            usage = resultat[1] if isinstance(resultat, tuple) and len(resultat) > 1 else {}
            for cle, champ in (("entrants", "prompt_tokens"), ("sortants", "completion_tokens")):
                n = (usage or {}).get(champ)
                if type(n) is int and n >= 0:
                    compte[a][cle] += n
                else:
                    compte[a]["usage_incomplet"] = True
            trace.append({"acteur": a, "arrivee_tardive": True,
                          "duree_s": round(arrivee - rec["debut"], 3)})

    def preparer_nouvelle_consultation():
        # Attendre seulement un appel réel encore dans son délai propre.
        # La nouvelle fenêtre commence après cette préparation.
        while en_vol:
            recolter()
            for a, rec in list(en_vol.items()):
                if time.monotonic() >= rec["debut"] + delai[a]:
                    exclus.add(a)
                    compte[a]["usage_incomplet"] = True
                    trace.append({"acteur": a, "exclusion": "TIMEOUT_APPEL_EN_VOL",
                                  "usage_tardif_indisponible": True})
                    en_vol.pop(a, None)
            if en_vol:
                time.sleep(0.01)

    def solliciter(actifs, prompts, contexte_fn, echeance=None):
        recolter()
        actifs = [a for a in actifs if a not in exclus]
        t0 = time.monotonic()
        recs, omis = {}, set()
        for a in actifs:
            if a in en_vol:
                omis.add(a)
                trace.append({"acteur": a, "sollicitation_omise": "APPEL_EN_VOL"})
                continue
            contexte = contexte_fn(a)
            if echeance is not None and time.monotonic() >= echeance:
                omis.add(a)
                trace.append({"acteur": a, "sollicitation_omise": "FENETRE_ECHUE"})
                continue
            rec = {"debut": time.monotonic(), "arrivee": None, "resultat": None}
            en_vol[a] = rec
            recs[a] = rec
            def worker(a=a, rec=rec, contexte=contexte):
                try:
                    resultat = transporter(c, a, prompts[a], contexte, delai[a], jeton)
                except Exception as e:
                    resultat = e
                with verrou:
                    rec["resultat"] = resultat
                    rec["arrivee"] = time.monotonic()
            threading.Thread(target=worker, daemon=True).start()

        arrivees, reponses = {}, {}
        attente = set(recs)
        while attente:
            for a in list(attente):
                rec = recs[a]
                with verrou:
                    arrivee, resultat = rec["arrivee"], rec["resultat"]
                limite_acteur = rec["debut"] + delai[a]
                limite = min(limite_acteur, echeance) if echeance is not None else limite_acteur
                if arrivee is not None and arrivee <= limite:
                    attente.remove(a)
                    en_vol.pop(a, None)
                    arrivees[a] = arrivee
                    if isinstance(resultat, Exception):
                        noter(a, "ERREUR_OU_TIMEOUT")
                        exclus.add(a)
                    else:
                        texte, usage = resultat
                        if not isinstance(texte, str) or not texte.strip():
                            noter(a, "SORTIE_VIDE", usage)
                            exclus.add(a)
                        else:
                            noter(a, "OK", usage)
                            reponses[a] = texte.strip()
                elif time.monotonic() >= limite or arrivee is not None:
                    attente.remove(a)
                    hors_fenetre = echeance is not None and echeance <= limite_acteur
                    etat = "HORS_FENETRE" if hors_fenetre else "TIMEOUT"
                    compte[a]["appels"] += 1
                    trace.append({"acteur": a, "appel": etat})
                    if hors_fenetre:
                        trace.append({"acteur": a, "hors_fenetre": True})
                    else:
                        exclus.add(a)
                    # Le résultat reste suivi pour ses usages éventuels.
            if attente:
                time.sleep(0.01)
        return reponses, arrivees, omis

    premier = unique("acteur1", "Donne ton premier avis argumenté sur le thème du pilote.",
                     contexte_pour("acteur1"), delai["acteur1"])
    fin = "ACTEUR1_INDISPONIBLE"
    synthese = None
    if premier:
        ref = ajouter("acteur1", "REQ PLAN", c["theme"] + "\n" + premier + "\nQuels avis proposes-tu ?")
        fin = "LIMITE_OU_ABSENCE_AVIS"
        while ref and messages < c["max_messages"]:
            actifs = [a for a in ACTEURS[1:] if a not in exclus]
            if not actifs:
                break
            prompts = {
                "acteur2": "Améliore la proposition. Réponds RIEN si tu n'as aucun apport utile.",
                "acteur3": "Critique les avis et améliorations. Réponds RIEN si aucune objection utile."
            }
            utiles = 0
            avis2 = solliciter(["acteur2"], {"acteur2": prompts["acteur2"]}, contexte_pour)[0] if "acteur2" in actifs else {}
            t2 = avis2.get("acteur2", "")
            if t2 and t2.upper() != "RIEN" and ajouter("acteur2", "ANS #" + str(ref), t2):
                utiles += 1
            avis3 = solliciter(["acteur3"], {"acteur3": prompts["acteur3"]}, contexte_pour)[0] if "acteur3" in actifs else {}
            t3 = avis3.get("acteur3", "")
            if t3 and t3.upper() != "RIEN" and ajouter("acteur3", "VOTE ? #" + str(ref), t3):
                utiles += 1
            if not utiles or messages >= c["max_messages"]:
                break
            suite = unique("acteur1",
                "Anime la discussion. Si convergence, réponds exactement SYNTHESE. "
                "Sinon pose une question précise pour améliorer ou critiquer.",
                contexte_pour("acteur1"), delai["acteur1"])
            if not suite or suite.upper() == "SYNTHESE":
                break
            ref = ajouter("acteur1", "REQ PLAN", suite)
        if messages >= c["max_messages"]:
            fin = "PLAFOND_MESSAGES"
        elif not ref:
            fin = "REJET_OU_LIMITE_RAIL"
        brouillon = unique("acteur1",
            "Rédige une synthèse naturelle pour le pilote, moins de 5710 caractères, "
            "avec idées, raisons, objections et incertitudes. Texte seul.",
            contexte_pour("acteur1"), delai["acteur1"])
        if brouillon and len(brouillon) < 5710:
            synthese = brouillon
            fin = "SYNTHESE_AVIS_NON_CONFIRME"
            revisions = 0
            MAX_REVISIONS = 3
            for _ in range(MAX_REVISIONS + 1):
                if revisions:
                    preparer_nouvelle_consultation()
                actifs = [a for a in ACTEURS[1:] if a not in exclus]
                prompts = {a: "Examine cette synthèse. Réponds OK sans réserve, ou CONTESTE suivi d'une objection précise."
                           for a in actifs}
                t_env = time.monotonic()
                echeance = t_env + c["critique_s"]
                avis, arrivees, omis = solliciter(actifs, prompts,
                                  lambda a: contexte_pour(a, complet=True) + "\nSynthèse :\n" + synthese,
                                  echeance=echeance)
                reste = echeance - time.monotonic()
                if reste > 0:
                    time.sleep(reste)
                for a, ta in arrivees.items():
                    if ta > echeance:
                        trace.append({"acteur": a, "contestation_tardive_ignoree": True,
                                      "retard_s": round(ta - echeance, 3)})
                trace.append({"fenetre_contestation_s": c["critique_s"],
                              "duree_s": round(time.monotonic() - t_env, 3),
                              "exclus": sorted(exclus)})
                objections = [v for a, v in avis.items()
                              if arrivees.get(a, echeance + 1) <= echeance and v.upper() != "OK"]
                if not objections:
                    if omis:
                        fin = "SYNTHESE_AVIS_NON_CONFIRME"
                        trace.append({"avis_non_sollicites": sorted(omis)})
                        break
                    fin = "CLOTURE_SANS_CONTESTATION"
                    break
                if revisions >= MAX_REVISIONS:
                    fin = "CONTESTATION_NON_RESOLUE"
                    trace.append({"contestation_non_resolue": True, "revisions": revisions})
                    break
                revise = unique("acteur1",
                    "Révise la synthèse pour le pilote en intégrant les objections. "
                    "Texte naturel seul, moins de 5710 caractères.",
                    contexte_pour("acteur1") + "\nSynthèse :\n" + synthese + "\nAvis :\n" + "\n".join(objections),
                    delai["acteur1"])
                if not revise or len(revise) >= 5710:
                    synthese, fin = None, "SYNTHESE_REVISEE_INDISPONIBLE"
                    break
                if revise == synthese:
                    fin = "CONTESTATION_NON_RESOLUE"
                    trace.append({"contestation_non_resolue": True, "raison": "synthese_inchangee", "revisions": revisions})
                    break
                synthese = revise
                revisions += 1
        else:
            fin = "SYNTHESE_INDISPONIBLE_OU_TROP_LONGUE"
    recolter()
    for a in en_vol:
        compte[a]["usage_incomplet"] = True
        trace.append({"acteur": a, "usage_tardif_indisponible": True})
    return {"fin": fin, "synthese": synthese, "messages": messages,
            "exclus": sorted(exclus), "compteurs": compte,
            "historique": historique, "trace": trace}


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--config", required=True, help="Fichier JSON ou - pour stdin")
    p.add_argument("--sortie", required=True, help="Nouveau dossier de résultats")
    p.add_argument("--simule", action="store_true")
    args = p.parse_args()
    c = valider(json.load(sys.stdin) if args.config == "-" else
                json.loads(Path(args.config).read_text(encoding="utf-8")))
    sortie = Path(args.sortie)
    sortie.mkdir(parents=True, exist_ok=False)
    if args.simule:
        def factice(c, a, prompt, contexte, delai, jeton):
            if prompt.startswith("Réponds exactement HELLO"):
                return "HELLO", {}
            if "Examine cette synthèse" in prompt:
                return "OK", {}
            if "Anime la discussion" in prompt:
                return "SYNTHESE", {}
            return "Avis de démonstration", {}
        resultat = executer(c, factice)
    else:
        resultat = executer(c)
    synthese = resultat.pop("synthese")
    (sortie / "trace.json").write_text(json.dumps(resultat, ensure_ascii=False, indent=2), encoding="utf-8")
    if synthese:
        (sortie / "livrable.txt").write_text(synthese, encoding="utf-8")
    print(json.dumps({"fin": resultat["fin"], "messages": resultat["messages"],
                      "livrable": bool(synthese)}, ensure_ascii=False))
    return 0 if synthese and resultat["fin"] == "CLOTURE_SANS_CONTESTATION" else 1


if __name__ == "__main__":
    sys.exit(main())
