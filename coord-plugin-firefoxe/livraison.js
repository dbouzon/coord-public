// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
// Livraison locale v2 (M-COORD-MISSIONS-LIVRAISON-01, issue #266) : lancement
// idempotent d'une instance Mission A, recuperation authentifiee des fichiers,
// verification SHA-256, enregistrement local dans un sous-dossier relatif autorise,
// accuse complet puis purge cote serveur. Reprise sans nouvel appel LLM : la cle
// d'idempotence, l'identifiant d'accuse et l'etat des fichiers sont persistants.
(function(root) {
  "use strict";
  const CORE = (typeof module !== "undefined" && module.exports) ? require("./core.js") : root.CoordCore;

  // sousDossierRelatif : valide un sous-dossier RELATIF de telechargement.
  // Jamais de chemin absolu, jamais de traversee (".."), segments sans '\'.
  function sousDossierRelatif(chemin) {
    if (typeof chemin !== "string") throw new Error("Sous-dossier invalide.");
    const brut = chemin.trim();
    if (brut.length === 0 || brut.length > 200) throw new Error("Sous-dossier invalide.");
    if (brut.includes("\\") || brut.startsWith("/")) throw new Error("Chemin absolu refuse.");
    const segments = brut.split("/");
    for (const s of segments) {
      if (s === "" || s === "." || s === "..") throw new Error("Segment de chemin invalide.");
      if (!/^[A-Za-z0-9][A-Za-z0-9._ -]*$/.test(s)) throw new Error("Segment de chemin invalide : " + s);
    }
    return segments.join("/");
  }

  function nouvelleCle() {
    if (typeof crypto !== "undefined" && crypto.randomUUID) return crypto.randomUUID();
    const b = new Uint8Array(16);
    crypto.getRandomValues(b);
    return Array.from(b).map(x => x.toString(16).padStart(2, "0")).join("");
  }

  // corpsAccuse : exige exactement tous les fichiers du manifeste, empreintes
  // verifiees identiques, sans doublon. Toute divergence leve une erreur (409 cote serveur).
  function corpsAccuse(manifeste, verifies, accusantId) {
    if (!manifeste || !Array.isArray(manifeste.fichiers)) throw new Error("Manifeste invalide.");
    if (typeof accusantId !== "string" || !/^[A-Za-z0-9._-]{1,128}$/.test(accusantId))
      throw new Error("Identifiant d'accuse invalide.");
    const vus = new Set();
    const fichiers = [];
    for (const f of manifeste.fichiers) {
      if (!f || typeof f.id !== "string" || !CORE.isHex64(f.sha256)) throw new Error("Manifeste invalide.");
      if (vus.has(f.id)) throw new Error("Manifeste avec doublon.");
      vus.add(f.id);
      const sha = verifies[f.id];
      if (!CORE.isHex64(sha) || sha !== f.sha256)
        throw new Error("Fichier non verifie ou empreinte divergente : " + f.nom);
      fichiers.push({id: f.id, sha256: sha});
    }
    if (fichiers.length !== manifeste.fichiers.length) throw new Error("Accuse incomplet.");
    return {fichiers, accusant_id: accusantId};
  }

  function cleStockagePending() { return "v2:pending"; }

  const api = {sousDossierRelatif, nouvelleCle, corpsAccuse, cleStockagePending, suivreTelechargement};
  if (typeof module !== "undefined" && module.exports) { module.exports = api; return; }
  root.CoordLivraison = api;

  // ---- flux navigateur (page) ----

  const $ = id => document.getElementById(id);
  const log = msg => { const el = $("v2log"); el.textContent += msg + "\n"; el.scrollTop = el.scrollHeight; };
  const etat = msg => { $("v2state").textContent = msg; };

  let catalogue = null;
  let pending = null; // {cle, accusantId, instanceId, sousDossier, verifies:{fileId:sha}}
  let livraisonEnCours = false; // garde anti-concurrence : jamais deux flux de livraison paralleles

  // garder serialise les actions de livraison (double clic, reprise auto +
  // bouton manuel) : un seul flux a la fois, aucun telechargement concurrent.
  function garder(fn) {
    if (livraisonEnCours) return Promise.resolve();
    livraisonEnCours = true;
    for (const id of ["v2connecter", "v2lancer", "v2rafraichir"]) {
      const el = $(id);
      if (el) el.disabled = true;
    }
    return Promise.resolve()
      .then(fn)
      .finally(() => {
        livraisonEnCours = false;
        for (const id of ["v2connecter", "v2lancer", "v2rafraichir"]) {
          const el = $(id);
          if (el) el.disabled = false;
        }
      });
  }

  async function apiV2(method, path, body) {
    const r = await browser.runtime.sendMessage({type: "api-v2", method, path, body});
    if (!r || !r.ok) {
      const e = new Error(r && r.error ? r.error : "API v2 indisponible");
      if (r) e.status = r.status;
      throw e;
    }
    return r.data;
  }

  async function hasher(blob) {
    const worker = new Worker(browser.runtime.getURL("hash-worker.js"));
    return new Promise((resolve, reject) => {
      worker.onmessage = e => {
        if (e.data && e.data.type === "digest") { worker.terminate(); resolve(e.data.hex); }
      };
      worker.onerror = e => { worker.terminate(); reject(new Error("Hachage indisponible")); };
      worker.postMessage({type: "init"});
      const reader = blob.stream().getReader();
      (async () => {
        while (true) {
          const {done, value} = await reader.read();
          if (done) { worker.postMessage({type: "final"}); break; }
          worker.postMessage({type: "update", data: value}, [value.buffer]);
        }
      })().catch(err => { worker.terminate(); reject(err); });
    });
  }

  async function persisterPending() {
    if (pending) await browser.storage.local.set({[api.cleStockagePending()]: pending});
    else await browser.storage.local.remove(api.cleStockagePending());
  }

  async function restaurerPending() {
    const s = await browser.storage.local.get(api.cleStockagePending());
    pending = s[api.cleStockagePending()] || null;
    if (pending) {
      etat("Reprise de la livraison " + pending.instanceId + "…");
      log("Instance en attente : " + pending.instanceId);
      try { await garder(rafraichir); } catch (e) { log("Reprise : " + e.message); }
    }
  }

  async function connecter() {
    const address = CORE.origin($("v2address").value);
    const jeton = $("v2jeton").value.trim();
    const serveur = await browser.runtime.sendMessage({type: "set-server", address});
    if (!serveur || !serveur.ok) throw new Error("Connexion serveur impossible.");
    if (jeton) {
      const auth = await browser.runtime.sendMessage({type: "v2-credentials", jeton});
      if (!auth || !auth.ok) throw new Error("Enrôlement v2 impossible.");
      $("v2jeton").value = "";
    } else {
      const session = await browser.runtime.sendMessage({type: "v2-session"});
      if (!session || !session.ok || !session.connected) { etat("Jeton client v2 requis."); return; }
    }
    await browser.storage.local.set({address});
    catalogue = await apiV2("GET", "/api/client/v2/catalogue");
    if (!catalogue || catalogue.contract_version !== "2") throw new Error("Contrat v2 non pris en charge.");
    const m = catalogue.matrices && catalogue.matrices[0];
    if (m && m.valeurs_par_defaut && m.valeurs_par_defaut.max_messages && !$("v2max").value)
      $("v2max").value = m.valeurs_par_defaut.max_messages;
    etat("Connecté v2 · contrat " + catalogue.contract_version + " · matrice " + (m ? m.id : "?"));
    log("Catalogue v2 reçu. Execution disponible : " + (m ? m.execution_disponible : "?"));
  }

  function configurationCourante() {
    const m = catalogue && catalogue.matrices && catalogue.matrices[0];
    const defaut = (m && m.valeurs_par_defaut) || {};
    const max = parseInt($("v2max").value, 10);
    if (!Number.isSafeInteger(max) || max <= 0) throw new Error("max_messages entier positif requis.");
    return Object.assign({}, defaut, {theme: $("v2theme").value.trim(), max_messages: max});
  }

  async function lancer() {
    if (!catalogue) { etat("Connecter v2 d'abord."); return; }
    const sousDossier = api.sousDossierRelatif($("v2dossier").value || "coord-livraisons");
    if (!pending) {
      pending = {cle: api.nouvelleCle(), accusantId: api.nouvelleCle(), sousDossier,
        verifies: {}, instanceId: null};
      await persisterPending();
    }
    pending.sousDossier = sousDossier;
    const body = {matrice_id: "mission-a", matrice_version: "1", configuration: configurationCourante()};
    // Idempotence : on envoie TOUJOURS la meme cle pour cette action, y compris
    // si la reponse precedente s'est perdue (jamais de nouvelle cle alors).
    const rep = await apiV2Key("POST", "/api/client/v2/instances", body, pending.cle);
    pending.instanceId = rep.instance_id;
    await persisterPending();
    etat("Instance " + pending.instanceId + " · état " + rep.etat);
    log("Lancement accepté (cle " + pending.cle.slice(0, 8) + "…)");
    await rafraichir();
  }

  async function apiV2Key(method, path, body, cle) {
    const r = await browser.runtime.sendMessage({type: "api-v2-key", method, path, body, key: cle});
    if (!r || !r.ok) {
      const e = new Error(r && r.error ? r.error : "API v2 indisponible");
      if (r) e.status = r.status;
      throw e;
    }
    return r.data;
  }

  async function rafraichir() {
    if (!pending || !pending.instanceId) return;
    const inst = await apiV2("GET", "/api/client/v2/instances/" + pending.instanceId);
    etat("Instance " + pending.instanceId + " · " + inst.etat +
      (inst.livraison_etat ? " · livraison " + inst.livraison_etat : ""));
    if (inst.etat === "ECHEC" || inst.etat === "INTERROMPUE") {
      log("État terminal " + inst.etat + " : aucune relance automatique (aucun appel LLM).");
      return;
    }
    if (!inst.resultats_disponibles) { log("Résultat non prêt."); return; }
    await livrer();
  }

  async function livrer() {
    const inst = pending.instanceId;
    let man;
    try {
      man = await apiV2("GET", "/api/client/v2/instances/" + inst + "/manifest");
    } catch (e) {
      if (e.status === 410) {
        log("Livraison expirée ou confirmée (410) : purge côté serveur. Nouvelle mission = nouvelle action.");
        pending = null; await persisterPending(); etat("Expiré/confirmé");
        return;
      }
      throw e;
    }
    const restants = man.fichiers.filter(f => !pending.verifies[f.id]);
    for (const f of restants) {
      log("Téléchargement de " + f.nom + " (" + f.taille_octets + " o)…");
      const r = await browser.runtime.sendMessage({type: "v2-octets",
        path: "/api/client/v2/instances/" + inst + "/files/" + f.id});
      if (!r || !r.ok) throw new Error(r && r.error ? r.error : "Téléchargement interrompu");
      const binaire = atob(r.data.base64);
      const octets = new Uint8Array(binaire.length);
      for (let i = 0; i < binaire.length; i++) octets[i] = binaire.charCodeAt(i);
      if (octets.length !== f.taille_octets) throw new Error("Taille reçue divergente pour " + f.nom);
      const sha = await hasher(new Blob([octets]));
      if (sha !== f.sha256) throw new Error("Intégrité SHA-256 rompue pour " + f.nom + " : accusé bloqué.");
      const nomRelatif = pending.sousDossier + "/" + f.nom;
      const url = URL.createObjectURL(new Blob([octets], {type: f.type_mime || "application/octet-stream"}));
      try {
        const dlId = await browser.downloads.download({url, filename: nomRelatif, conflictAction: "uniquify"});
        const fin = await suivreTelechargement(dlId);
        if (fin !== "complete") throw new Error("Téléchargement " + f.nom + " non terminé (" + fin + ") : accusé bloqué.");
      } finally {
        URL.revokeObjectURL(url);
      }
      pending.verifies[f.id] = sha;
      await persisterPending();
      log(f.nom + " vérifié (SHA-256 ok) et enregistré.");
    }
    // Accusé complet (même identifiant d'accusé en cas de réponse perdue).
    const ack = api.corpsAccuse(man, pending.verifies, pending.accusantId);
    const rep = await apiV2("POST", "/api/client/v2/instances/" + inst + "/ack", ack);
    if (rep && rep.confirme) {
      log("Accusé accepté : livraison confirmée, fichiers purgés côté serveur.");
      etat("Livré et confirmé · " + man.fichiers.length + " fichier(s)");
      pending = null;
      await persisterPending();
    }
  }

  function suivreTelechargement(id) {
    return new Promise(resolve => {
      let termine = false;
      const finir = resultat => {
        if (termine) return;
        termine = true;
        clearTimeout(t);
        browser.downloads.onChanged.removeListener(fin);
        resolve(resultat);
      };
      const verifier = s => {
        if (s === "complete" || s === "interrupted") finir(s);
      };
      const fin = delta => {
        if (delta && delta.id === id) verifier(delta.state && delta.state.current);
      };
      const t = setTimeout(() => finir("timeout"), 120000);
      browser.downloads.onChanged.addListener(fin);
      // Le téléchargement peut être terminé avant l'abonnement.
      browser.downloads.search({id}).then(items => {
        if (items.length) verifier(items[0].state);
      }, () => finir("erreur"));
    });
  }

  api.init = function() {
    if (!$("v2section")) return;
    $("v2connecter").addEventListener("click", () => {
      garder(connecter).catch(e => { etat("Erreur : " + e.message); log("Erreur : " + e.message); });
    });
    $("v2lancer").addEventListener("click", () => {
      garder(lancer).catch(e => { etat("Erreur : " + e.message); log("Erreur : " + e.message); });
    });
    $("v2rafraichir").addEventListener("click", () => {
      garder(rafraichir).catch(e => { etat("Erreur : " + e.message); log("Erreur : " + e.message); });
    });
    browser.storage.local.get("address").then(v => {
      if (v.address) $("v2address").value = v.address;
    });
    restaurerPending();
  };
})(globalThis);

