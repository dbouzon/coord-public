// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const vm = require("node:vm");
const crypto = require("node:crypto");
const spec = require("../coord-livraison-spec.js");
const transport = require("../transport.js");
const root = path.resolve(__dirname, "..");

test("transitions terminales et identifiants conformes", () => {
  assert.equal(spec.canTransition("DELIVERED", "LAUNCH_PENDING"), false);
  assert.throws(() => spec.transition({state:"DELIVERED"}, "LAUNCH_PENDING"));
  assert.match(spec.generateServerId("idem"), /^[A-Za-z0-9._-]{1,128}$/);
  assert.throws(() => spec.assertValidServerId("coord:v2"));
  assert.equal(spec.repriseTelechargement({id:1,state:"complete",exists:false}), "INCOMPLET");
});
test("Retry-After borné et conflits sans retry", async () => {
  assert.equal(transport.delaiRetry("3"), 3000);
  assert.equal(transport.temporaire({status:409}), false);
  assert.equal(transport.temporaire({status:429}), true);
  let calls = 0, waits = [];
  global.browser = {runtime:{sendMessage:async () => {
    calls++; return calls < 3 ? {ok:false,status:503,retry:"2"} : {ok:true,data:"ok"};
  }}};
  try {
    assert.equal(await transport.demanderAvecReprise({}, async ms => waits.push(ms)), "ok");
    assert.deepEqual(waits,[2000,2000]);
    browser.runtime.sendMessage = async () => ({ok:false,status:429,retry:"60"});
    await assert.rejects(transport.demanderAvecReprise({}, async () => assert.fail("attente tronquée")), e => e.status === 429);
  } finally { delete global.browser; }
});

function environnement(options = {}) {
  const values = {}, elements = {}, downloads = new Map(), posts = [], blobs = new Map();
  let nextDownload = 0, launches = 0, ackCalls = 0, lock = false, interrupt = true, launchCalls = 0;
  const launchKeys = new Set();
  const bytes = Buffer.from("");
  const hash = crypto.createHash("sha256").update(bytes).digest("hex");
  const instance = "1".repeat(32), file = "2".repeat(32);
  const manifest = {contract_version:"2",instance_id:instance,livraison_etat:"DISPONIBLE",
    available_at:"2026-12-28T00:00:00Z",expires_at:"2026-12-29T00:00:00Z",
    fichiers:[{id:file,nom:"livrable.txt",type_mime:"text/plain",taille_octets:0,sha256:hash}]};
  const event = () => { const fns = []; return {addListener:f => fns.push(f),
    removeListener:f => { const i=fns.indexOf(f); if(i>=0) fns.splice(i,1); },
    emit:v => fns.slice().forEach(f => f(v))}; };
  const changed = event();
  function element(id) {
    if (!elements[id]) {
      const handlers = {};
      elements[id] = {value:({v2address:"http://127.0.0.1:8790",v2jeton:"test",v2theme:"thème",v2max:"24",v2dossier:"coord"})[id] || "",
        textContent:"", disabled:false, addEventListener:(t,f) => handlers[t]=f,
        click:() => handlers.click && handlers.click()};
    }
    return elements[id];
  }
  const browser = {
    storage:{local:{get:async k => typeof k === "string" ? {[k]:structuredClone(values[k])} : structuredClone(values),
      set:async v => Object.assign(values,structuredClone(v)), remove:async k => delete values[k]}},
    runtime:{
      getURL:p => p,
      connect:() => {
        const onMessage=event(), onDisconnect=event(); let held=false;
        const port={onMessage,onDisconnect,disconnect:() => {if(held){lock=false;held=false;} onDisconnect.emit();}};
        queueMicrotask(() => { if (!lock) {lock=true;held=true;onMessage.emit({ok:true});}
          else onMessage.emit({ok:false}); });
        return port;
      },
      sendMessage:async m => {
        if (m.type === "set-server" || m.type === "v2-credentials") return {ok:true};
        if (m.type === "v2-session") return {ok:true,connected:true};
        if (m.type === "v2-octets") return {ok:true,data:{base64:bytes.toString("base64")}};
        if (m.path.endsWith("/catalogue")) return {ok:true,data:{contract_version:"2",matrices:[{id:"mission-a"}]}};
        if (m.path === "/api/client/v2/instances") {
          posts.push({key:m.key,body:structuredClone(m.body)}); launchCalls++;
          if (!launchKeys.has(m.key)) { launchKeys.add(m.key); launches++; }
          if (options.perdreLancement && launchCalls <= 3) return {ok:false,network:true,error:"NetworkError"};
          return {ok:true,data:{instance_id:instance,etat:"EN_COURS"}};
        }
        if (m.path.endsWith("/manifest")) return {ok:true,data:manifest};
        if (m.path.endsWith("/ack")) {
          posts.push({ack:structuredClone(m.body)}); ackCalls++;
          // Le serveur a confirmé dès le premier POST ; sa réponse se perd.
          return ackCalls <= 3 ? {ok:false,network:true,error:"NetworkError"} :
            {ok:true,data:{confirme:true,recu_id:m.body.accusant_id}};
        }
        if (m.path.endsWith(instance)) return {ok:true,data:{etat:"TERMINEE",resultats_disponibles:true}};
        throw Error("Message inattendu " + JSON.stringify(m));
      }
    },
    downloads:{
      onChanged:changed,
      download:async () => {const id=++nextDownload; downloads.set(id,{id,state:interrupt?"interrupted":"complete",exists:true});
        interrupt=false; return id;},
      search:async ({id}) => downloads.has(id) ? [downloads.get(id)] : []
    }
  };
  class Worker {
    constructor() {this.hash=crypto.createHash("sha256");}
    postMessage(m) {
      if (m.type === "update") this.hash.update(m.data);
      if (m.type === "final") { const hex=this.hash.digest("hex"); queueMicrotask(() => this.onmessage({data:{type:"digest",hex}})); }
    }
    terminate() {}
  }
  const url = {createObjectURL:b => {const id="blob:"+blobs.size; blobs.set(id,b); return id;},
    revokeObjectURL:() => {}};
  const ctx=vm.createContext({browser,document:{getElementById:element},crypto:crypto.webcrypto,
    Blob,Worker,URL,TextDecoder,TextEncoder,Uint8Array,atob,queueMicrotask,confirm:()=>true,
    setTimeout:(f,ms) => setTimeout(f,ms === 500 || ms === 1000 ? 0 : ms),clearTimeout,
    console});
  // Les modules de production utilisent les scripts classiques de Firefox.
  for (const p of ["core.js","storage-local.js","validator.js","transport.js","coord-livraison-spec.js","livraison.js"]) {
    vm.runInContext(fs.readFileSync(path.join(root,p),"utf8"),ctx,{filename:p});
  }
  // URL est utilisée aussi par core.js pour valider l'origine.
  ctx.URL = class extends URL {};
  ctx.URL.createObjectURL=url.createObjectURL; ctx.URL.revokeObjectURL=url.revokeObjectURL;
  ctx.CoordLivraison.init();
  return {values,element,posts,downloads,get launches(){return launches;},ctx, reload:() => {
    vm.runInContext(fs.readFileSync(path.join(root,"livraison.js"),"utf8"),ctx);
    ctx.CoordLivraison.init();
  }};
}
async function attendre(pred) {
  const fin=Date.now()+4000;
  while (!pred()) { if(Date.now()>fin) throw Error("Attente de test expirée"); await new Promise(r=>setTimeout(r,5)); }
}
test("interruption, fichier vide, accusé perdu : reprise sans nouveau lancement", async () => {
  const e=environnement();
  e.element("v2connecter").click();
  await attendre(()=>!e.element("v2connecter").disabled && e.element("v2state").textContent.startsWith("Connecté"));
  e.element("v2lancer").click();
  await attendre(()=>e.values["v2:pending"]?.state === "RESUME_PENDING" && !e.element("v2lancer").disabled);
  assert.equal(e.launches,1);
  e.element("v2rafraichir").click();
  await attendre(()=>e.values["v2:pending"]?.state === "RESUME_PENDING" &&
    e.values["v2:pending"]?.ack && !e.element("v2lancer").disabled);
  const ack=structuredClone(e.values["v2:pending"].ack);
  e.element("v2rafraichir").click();
  await attendre(()=>e.values["v2:pending"]?.state === "DELIVERED");
  assert.equal(e.launches,1);
  assert.equal(e.downloads.size,2);
  assert.equal(e.posts.filter(p=>p.ack).length,4);
  for(const p of e.posts.filter(p=>p.ack)) assert.deepEqual(p.ack,ack);
});

test("réponse de lancement perdue puis rechargement : même clé et même corps", async () => {
  const e=environnement({perdreLancement:true});
  e.element("v2connecter").click();
  await attendre(()=>!e.element("v2connecter").disabled && e.element("v2state").textContent.startsWith("Connecté"));
  e.element("v2lancer").click();
  await attendre(()=>e.values["v2:pending"]?.state === "RESUME_PENDING" && !e.element("v2lancer").disabled);
  assert.equal(e.launches,1);
  const premier=e.posts.find(p=>p.key);
  e.reload();
  e.element("v2connecter").click();
  await attendre(()=>!e.element("v2connecter").disabled && e.element("v2state").textContent.startsWith("Connecté"));
  e.element("v2rafraichir").click();
  await attendre(()=>e.values["v2:pending"]?.downloads && Object.values(e.values["v2:pending"].downloads).some(d=>d.id) &&
    e.values["v2:pending"]?.state === "RESUME_PENDING" && !e.element("v2lancer").disabled);
  assert.equal(e.launches,1);
  for(const p of e.posts.filter(p=>p.key)) assert.deepEqual(p,premier);
});
