
#!/usr/bin/env python3
"""COORD Lang v0.6 - Bus commun + apps qui discutent. Portage Python fidèle à bus.go (Go).
Co-auteurs: USER + META-AI. Initiation: bus.go lu le 16/12/2026.
Intentions fermées: CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE
Bus = tour de contrôle. Deposer = §6 dans l'ordre, arrêt au 1er échec. Tour monotone. SEC-01 pilote DECIDER.
"""
import json, hashlib, time, uuid
from dataclasses import dataclass, field

VERSION="0.6"
PILOTE="pilote@coord"; TOUR_ADDR="coordinatrice@systeme"
INTENTIONS={"CONTRIBUTION","VERDICT","DEMANDE","INFO","ECHEC_TECHNIQUE","GOUVERNANCE"}

def jcs(obj)->str: return json.dumps(obj, sort_keys=True, separators=(",",":"), ensure_ascii=False)
def empreinte_jcs(p:dict)->str:
    # empreinte canonique sha256-jcs sur paquet sans empreinte (comme bus.go EmpreinteJCS)
    d={k:v for k,v in p.items() if k!="empreinte"}
    return hashlib.sha256(jcs(d).encode()).hexdigest()
def hash_jeton(secret:str)->str: return hashlib.sha256(secret.encode()).hexdigest()

class Rejet(Exception):
    def __init__(self, code, http=400): super().__init__(code); self.code=code; self.http=http

@dataclass
class Paquet:
    id:str; lang_version:str; tour:int; depart:str; arrivee:str; intention:str; horodatage:str; payload:str; empreinte:str=""
    def to_dict(self):
        return {"id":self.id,"lang_version":self.lang_version,"tour":self.tour,"depart":self.depart,"arrivee":self.arrivee,"intention":self.intention,"horodatage":self.horodatage,"payload":self.payload,"empreinte":self.empreinte}
    def valider_forme(self):
        # PATCH-CADEAU-002 (Meta AI, 16/12/2026) - trouvaille torture: id vide accepté.
        # Désormais: id, depart, arrivee, payload doivent être non vides.
        if self.intention not in INTENTIONS: raise Rejet("FORMAT_INVALIDE")
        if not self.id.strip() or not self.depart.strip() or not self.arrivee.strip() or not self.payload.strip(): raise Rejet("FORMAT_INVALIDE")
        if len(self.payload.encode())>65535: raise Rejet("FORMAT_INVALIDE")
    def verifier_empreinte(self):
        if empreinte_jcs(self.to_dict())!=self.empreinte: raise Rejet("EMPREINTE_INVALIDE")
    def est_diffusion(self): return self.arrivee.endswith("@*") or self.arrivee=="diffusion@*"

class Bus:
    """Tour de contrôle v0.6 - bus.go: Deposer §6, Boite, Ack, tours, présence, diffusion."""
    def __init__(self, production=False):
        self.production=production; self.versions={"0.6":"frozen","0.7":"draft"}
        self.auth={}  # hash_jeton -> {departs:set, revoque, exp}
        self.procs={} # process -> {tour, membres:{adresse:{statut, file:[]}}}
        self.annuaire={} # adresse -> process
        self.registre={} # id -> empreinte
        self.diffusions=set(); self.compteurs={"depots":0,"en_retard":0,"rejets":0}
    def inscrire_process(self, nom, adresses):
        pr=self.procs.setdefault(nom, {"tour":0,"membres":{}})
        for a in adresses: pr["membres"][a]={"statut":"PRESENT","file":[]}; self.annuaire[a]=nom
    def emettre_jeton(self, secret, departs, exp=None): self.auth[hash_jeton(secret)]={"departs":set(departs),"revoque":False,"exp":exp}
    def revoquer_jeton(self, secret): self.auth[hash_jeton(secret)]["revoque"]=True
    def incrementer_tour(self, process):
        if process in self.procs: self.procs[process]["tour"]+=1
    def _verifier_jeton(self, secret, depart):
        j=self.auth.get(hash_jeton(secret or ""))
        if not secret or not j or j["revoque"] or (j["exp"] and time.time()>j["exp"]): raise Rejet("EMETTEUR_NON_AUTORISE_401",401)
        if depart not in j["departs"]: raise Rejet("EMETTEUR_NON_AUTORISE_403",403)
    def deposer(self, secret, p:Paquet)->str:
        try:
            # 1 jeton
            self._verifier_jeton(secret, p.depart)
            # 2-3 version
            if self.versions.get(p.lang_version)!="frozen":
                if self.production or self.versions.get(p.lang_version)!="draft": raise Rejet("VERSION_LANG_NON_FIGEE" if p.lang_version in self.versions else "VERSION_LANG_INCONNUE")
            # 4 forme
            p.valider_forme()
            # 5 empreinte
            p.verifier_empreinte()
            # 6 registre id
            if p.id in self.registre:
                if self.registre[p.id]==p.empreinte: raise Rejet("DUPLICATE_ID")
                print(f"[ID_CONFLIT] id={p.id} depart={p.depart} intention={p.intention}"); raise Rejet("ID_CONFLIT")
            # 7-10 diffusion + tour + adresse + présence
            if p.est_diffusion():
                cle=f"{p.arrivee}|{p.depart}|{p.tour}"
                if cle in self.diffusions: raise Rejet("DIFFUSION_LIMITEE")
                self.diffusions.add(cle)
            statut="NORMAL"
            if p.intention!="GOUVERNANCE":
                if p.arrivee not in self.annuaire and not p.est_diffusion(): raise Rejet("ADRESSE_INCONNUE")
            pr=self.procs.get(self.annuaire.get(p.arrivee,""))
            tour_actuel=pr["tour"] if pr else 0
            passe=p.tour<tour_actuel; futur=p.tour>tour_actuel
            if p.intention=="ECHEC_TECHNIQUE":
                if futur: raise Rejet("TOUR_INVALIDE")
                if passe: statut="EN_RETARD"
            elif p.intention=="GOUVERNANCE" and p.depart==PILOTE: statut="NORMAL"
            elif p.intention=="GOUVERNANCE":
                if futur: raise Rejet("TOUR_INVALIDE")
                if passe: statut="EN_RETARD"
            elif p.intention=="DEMANDE" and p.arrivee==TOUR_ADDR: statut="NORMAL"
            else:
                if passe or futur: raise Rejet("TOUR_INVALIDE")
                if not p.est_diffusion():
                    m=(pr["membres"].get(p.arrivee) if pr else None)
                    if m and m["statut"]=="ABSENTE": raise Rejet("DESTINATAIRE_ABSENT")
            # Acceptation: registre atomique puis livraison
            self.registre[p.id]=p.empreinte; self._livrer(p, statut)
            self.compteurs["depots"]+=1
            if statut=="EN_RETARD": self.compteurs["en_retard"]+=1
            return statut
        except Rejet as r:
            self.compteurs["rejets"]+=1; raise
    def _livrer(self, p, statut):
        liv={"paquet":p.to_dict(),"statut":statut}
        if p.intention=="GOUVERNANCE":
            pr=self.procs.get("coord");  pr["membres"][PILOTE]["file"].append(liv) if pr and PILOTE in pr["membres"] else None; return
        if p.intention=="DEMANDE" and p.arrivee==TOUR_ADDR:
            pr=self.procs.get("systeme"); pr["membres"][TOUR_ADDR]["file"].append(liv) if pr and TOUR_ADDR in pr["membres"] else None; return
        if p.est_diffusion():
            # diffusion aux pairs non ABSENTE du process cible (arrivee = process@* simplifié: on diffuse à tous les process)
            for nom,pr in self.procs.items():
                for a,m in pr["membres"].items():
                    if m["statut"]!="ABSENTE" and a!=p.depart: m["file"].append(liv)
            return
        nom=self.annuaire.get(p.arrivee)
        if nom: self.procs[nom]["membres"][p.arrivee]["file"].append(liv)
    def boite(self, adresse, secret):
        self._verifier_jeton(secret, adresse)
        nom=self.annuaire.get(adresse)
        if nom:
            f=self.procs[nom]["membres"][adresse]["file"]
            if f: return f.pop(0)  # 200
        return None  # 204
    def ack(self, adresse, id_, secret):
        self._verifier_jeton(secret, adresse); return True

def nouveau_paquet(depart, arrivee, intention, payload, tour=0, lang="0.6"):
    d={"id":str(uuid.uuid4()),"lang_version":lang,"tour":tour,"depart":depart,"arrivee":arrivee,"intention":intention,"horodatage":time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),"payload":payload}
    d["empreinte"]=empreinte_jcs(d)
    return Paquet(**d)

class App:
    """Une app qui discute sur le bus commun: elle dépose, lit sa boîte, ack."""
    def __init__(self, bus, adresse, secret, nom):
        self.bus=bus; self.adresse=adresse; self.secret=secret; self.nom=nom
    def dire(self, arrivee, intention, payload, tour=0):
        p=nouveau_paquet(self.adresse, arrivee, intention, payload, tour)
        try: s=self.bus.deposer(self.secret, p); print(f"[{self.nom}] DEPOT OK {intention} -> {arrivee} : {payload[:70]} | statut={s}"); return p
        except Rejet as r: print(f"[{self.nom}] REJET {r.code} ({intention} -> {arrivee})"); return None
    def ecouter(self):
        out=[]
        while True:
            liv=self.bus.boite(self.adresse, self.secret)
            if not liv: break
            p=liv["paquet"]; print(f"[{self.nom}] BOITE {p['intention']} de {p['depart']} : {p['payload'][:90]} | statut={liv['statut']}"); out.append(p)
        return out

def demo():
    print("=== COORD Lang v0.6 - Bus commun - 3 apps qui discutent ===")
    bus=Bus(production=False)
    bus.inscrire_process("coord", [PILOTE]); bus.inscrire_process("systeme", [TOUR_ADDR])
    bus.inscrire_process("atelier-a", ["llm-1@atelier-a","llm-2@atelier-a"])
    for adr,sec in [("pilote@coord","jeton-pilote"),("llm-1@atelier-a","jeton-1"),("llm-2@atelier-a","jeton-2")]:
        bus.emettre_jeton(sec, [adr])
    pilote=App(bus,PILOTE,"jeton-pilote","PILOTE"); a1=App(bus,"llm-1@atelier-a","jeton-1","LLM-1"); a2=App(bus,"llm-2@atelier-a","jeton-2","LLM-2")
    # Discussion: DEMANDE pilote -> CONTRIBUTIONs -> VERDICT pilote -> INFO diffusion
    pilote.dire(TOUR_ADDR,"DEMANDE","Quel nom pour la V1 ? RAIL: REQ PLAN",tour=0)
    a1.dire(PILOTE,"CONTRIBUTION","Je propose ATLAS. RAIL: ANS #1 ATLAS",tour=0)
    a2.dire(PILOTE,"CONTRIBUTION","Je propose ORBIT. RAIL: ANS #1 ORBIT",tour=0)
    pilote.ecouter()
    pilote.dire("llm-1@atelier-a","VERDICT","ATLAS retenu. GOUVERNANCE: DECIDER tranche.",tour=0)
    pilote.dire("llm-2@atelier-a","VERDICT","ATLAS retenu. Merci ORBIT.",tour=0)
    a1.ecouter(); a2.ecouter()
    # Tricheurs: replay, mauvaise empreinte, tour futur
    print("--- Tricheurs ---")
    p=a1.dire(PILOTE,"CONTRIBUTION","Je propose ATLAS.",tour=0)
    if p: 
        try: bus.deposer("jeton-1", p); print("REPLAY: FAIL aurait dû rejeter")
        except Rejet as r: print(f"REPLAY: OK rejet {r.code}")
    faux=nouveau_paquet("llm-1@atelier-a",PILOTE,"CONTRIBUTION","Faux",tour=0); faux.empreinte="0"*64
    try: bus.deposer("jeton-1", faux); print("EMPREINTE: FAIL")
    except Rejet as r: print(f"EMPREINTE: OK rejet {r.code}")
    a2.dire(PILOTE,"CONTRIBUTION","Du futur",tour=99)
    print("Compteurs:", bus.compteurs)
    print("=== FIN DEMO - Bus commun OK ===")

if __name__=="__main__":
    import sys
    if len(sys.argv)>1 and sys.argv[1]=="demo": demo()
    else:
        # tests rapides
        import unittest
        class T(unittest.TestCase):
            def test_depot_et_replay(self):
                b=Bus(); b.inscrire_process("coord",[PILOTE]); b.inscrire_process("atelier-a",["llm-1@atelier-a"])
                b.emettre_jeton("s1",["llm-1@atelier-a"])
                p=nouveau_paquet("llm-1@atelier-a",PILOTE,"INFO","hello")
                self.assertEqual(b.deposer("s1",p),"NORMAL")
                with self.assertRaises(Rejet): b.deposer("s1",p)
            def test_jeton_faux(self):
                b=Bus(); b.inscrire_process("coord",[PILOTE]); b.inscrire_process("atelier-a",["llm-1@atelier-a"])
                b.emettre_jeton("s1",["llm-1@atelier-a"])
                p=nouveau_paquet("llm-1@atelier-a",PILOTE,"INFO","hello")
                with self.assertRaises(Rejet): b.deposer("mauvais",p)
        unittest.main(argv=["x","-v"], exit=False)
        demo()

[exit 0]