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

  const STOCKAGE = (typeof module !== "undefined" && module.exports) ? require("./storage-local.js") : root.CoordStorageLocal;
  const TRANSPORT = (typeof module !== "undefined" && module.exports) ? require("./transport.js") : root.CoordTransport;
  const VALIDATEUR = (typeof module !== "undefined" && module.exports) ? require("./validator.js") : root.CoordValidator;
  const sousDossierRelatif = STOCKAGE.sousDossierRelatif;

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

  const SPEC = root.CoordLivraisonSpec;
  let catalogue = null, pending = null, livraisonEnCours = false, verrouActif = false;
  function verifierVerrou() {
    if (!verrouActif) { const e = new Error("Verrou de livraison perdu."); e.code = "REPRISE_VERROU_ACTIF"; throw e; }
  }

  function afficherErreur(e) {
    const prefix = pending ? pending.state + (pending.last_error ? " · " + pending.last_error.code : "") + " · " : "";
    etat(prefix + e.message); log(prefix + e.message);
  }
  function ouvrirVerrou() {
    return new Promise((resolve, reject) => {
      const port = browser.runtime.connect({name: "coord-livraison-v2"});
      let acquis = false;
      const timer = setTimeout(() => { port.disconnect(); reject(new Error("Verrou indisponible.")); }, 5000);
      port.onMessage.addListener(msg => {
        clearTimeout(timer);
        if (!msg || !msg.ok) {
          port.disconnect();
          const e = new Error("Une livraison est déjà active.");
          e.code = "REPRISE_VERROU_ACTIF"; reject(e); return;
        }
        acquis = true; verrouActif = true; resolve(port);
      });
      port.onDisconnect.addListener(() => {
        clearTimeout(timer);
        if (acquis) verrouActif = false;
        if (!acquis) reject(new Error("Verrou indisponible."));
      });
    });
  }
  async function chargerPending() {
    const s = await browser.storage.local.get(api.cleStockagePending());
    pending = s[api.cleStockagePending()] || null;
    if (pending && !pending.state)
      throw new Error("Ancienne livraison en attente : vérifier son état avant migration.");
  }
  async function persisterPending() {
    verifierVerrou();
    if (pending) await browser.storage.local.set({[api.cleStockagePending()]: pending});
    else await browser.storage.local.remove(api.cleStockagePending());
  }
  async function marquer(state, error = null) {
    pending = SPEC.transition(pending, state, error);
    await persisterPending();
    etat(state + (error ? " · " + error.code : ""));
  }
  async function garder(fn) {
    if (livraisonEnCours) return;
    livraisonEnCours = true;
    const boutons = ["v2connecter", "v2lancer", "v2rafraichir", "v2annuler"];
    for (const id of boutons) if ($(id)) $(id).disabled = true;
    let port;
    try {
      port = await ouvrirVerrou();
      await chargerPending();
      // Une exécution interrompue reprend depuis son état durable.
      if (pending && ["MANIFEST_VALIDATED","HASHING","DOWNLOADING","FAILED_HASH"].includes(pending.state))
        await marquer("RESUME_PENDING", SPEC.erreur("REPRISE_TELECHARGEMENT_INCOMPLET", pending.state));
      return await fn();
    } catch (e) {
      if (port && verrouActif && pending && !SPEC.terminal(pending.state) && pending.state !== "FAILED_HASH" && e.code !== "REPRISE_ORIGINE_DIFFERENTE") {
        const code = e.code || (e.status === 409 && String(e.message).includes("CONFLIT") ? "REPRISE_CLE_CONFLIT" :
          e.status === 429 ? "REPRISE_QUOTA_LIMITE" :
          e.status >= 500 ? "REPRISE_SERVEUR_5XX" :
          e.network ? "REPRISE_RESEAU_INDISPO" : "REPRISE_CONTRAT_REJETE");
        const permanent = e.code === "REPRISE_CLE_CONFLIT" ||
          (e.status === 400 || e.status === 409 || e.status === 410 || e.status === 422) &&
          !String(e.message).includes("RESULTAT_NON_PRET");
        const target = permanent ? "FAILED_PERMANENT" : "RESUME_PENDING";
        if (SPEC.canTransition(pending.state, target))
          await marquer(target, SPEC.erreur(code, pending.state, e.status));
      }
      throw e;
    } finally {
      verrouActif = false;
      if (port) port.disconnect();
      livraisonEnCours = false;
      for (const id of boutons) if ($(id)) $(id).disabled = false;
    }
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

  function requete(message) {
    verifierVerrou();
    return TRANSPORT.demanderAvecReprise(Object.assign({}, message, pending ? {address: pending.address} : {}));
  }
  function apiV2(method, path, body) {
    return requete({type: "api-v2", method, path, body});
  }
  function apiV2Key(method, path, body, key) {
    return requete({type: "api-v2-key", method, path, body, key});
  }
  function verifierOrigine() {
    if (pending && pending.address !== CORE.origin($("v2address").value)) {
      const e = new Error("Cette livraison appartient à une autre origine COORD.");
      e.code = "REPRISE_ORIGINE_DIFFERENTE"; throw e;
    }
  }
  async function restaurerPending() {
    try {
      await chargerPending();
      if (pending) etat(pending.state + (pending.last_error ? " · " + pending.last_error.code : "") +
        " · reconnecter le serveur pour reprendre.");
    } catch (e) { etat(e.message); }
  }
  async function connecter() {
    const address = CORE.origin($("v2address").value);
    if (pending && !SPEC.terminal(pending.state) && pending.address !== address) {
      const e = new Error("Reconnecter l’origine de la livraison en attente.");
      e.code = "REPRISE_ORIGINE_DIFFERENTE"; throw e;
    }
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
    catalogue = await TRANSPORT.demander({type: "api-v2", method: "GET", path: "/api/client/v2/catalogue", address});
    if (!catalogue || catalogue.contract_version !== "2") throw new Error("Contrat v2 non pris en charge.");
    const m = catalogue.matrices && catalogue.matrices[0];
    if (m && m.valeurs_par_defaut && m.valeurs_par_defaut.max_messages && !$("v2max").value)
      $("v2max").value = m.valeurs_par_defaut.max_messages;
    etat("Connecté v2 · matrice " + (m ? m.id : "?"));
    if (pending && !SPEC.terminal(pending.state)) {
      verifierOrigine();
      log("Livraison en attente : utiliser Actualiser pour reprendre.");
    }
  }
  function configurationCourante() {
    const m = catalogue && catalogue.matrices && catalogue.matrices[0];
    const defaut = (m && m.valeurs_par_defaut) || {};
    const max = Number($("v2max").value), theme = $("v2theme").value.trim();
    if (!theme || !Number.isSafeInteger(max) || max <= 0) throw new Error("Thème et maximum positif requis.");
    return Object.assign({}, defaut, {theme, max_messages: max});
  }
  async function lancer() {
    if (!catalogue) throw new Error("Connecter v2 d'abord.");
    if (pending && !SPEC.terminal(pending.state))
      throw new Error("Une livraison existe déjà. Utiliser Actualiser pour la reprendre.");
    const address = CORE.origin($("v2address").value);
    const sousDossier = sousDossierRelatif($("v2dossier").value || "coord-livraisons");
    const body = {matrice_id: "mission-a", matrice_version: "1", configuration: configurationCourante()};
    pending = {state: "DRAFT", address, cle: SPEC.generateServerId("idem"),
      accusantId: SPEC.generateServerId("ack"), body, sousDossier,
      instanceId: null, verifies: {}, downloads: {}, history: [], attempt: 0};
    await persisterPending();
    await marquer("VALIDATED");
    await marquer("LAUNCH_PENDING");
    await reprendreLancement();
    await rafraichir();
  }
  async function reprendreLancement() {
    verifierOrigine();
    if (!pending.body || !pending.cle) throw new Error("Configuration de lancement absente.");
    if (pending.state === "DRAFT") await marquer("VALIDATED");
    if (pending.state === "VALIDATED" || pending.state === "RESUME_PENDING") await marquer("LAUNCH_PENDING");
    if (pending.state !== "LAUNCH_PENDING") throw new Error("État de lancement invalide.");
    pending.attempt++;
    await persisterPending();
    const rep = await apiV2Key("POST", "/api/client/v2/instances", pending.body, pending.cle);
    SPEC.assertValidServerId(rep.instance_id);
    pending.instanceId = rep.instance_id;
    await marquer("RESULT_PENDING");
    log("Instance " + pending.instanceId + " confirmée.");
  }
  async function rafraichir() {
    if (!pending || SPEC.terminal(pending.state)) return;
    verifierOrigine();
    if (!catalogue) throw new Error("Connecter v2 d'abord.");
    if (pending.ack) { await envoyerAccuse(); return; }
    if (!pending.instanceId) await reprendreLancement();
    if (pending.state !== "RESULT_PENDING") {
      if (pending.state !== "RESUME_PENDING")
        await marquer("RESUME_PENDING");
      await marquer("RESULT_PENDING");
    }
    const inst = await apiV2("GET", "/api/client/v2/instances/" + pending.instanceId);
    if (inst.livraison_etat === "EXPIREE") {
      const e = new Error("Livraison expirée."); e.status = 410; throw e;
    }
    if (!inst.resultats_disponibles) {
      if (["ECHEC","INTERROMPUE"].includes(inst.etat)) {
        const e = new Error("Mission terminée sans résultat disponible."); e.status = 409; throw e;
      }
      etat("RESULT_PENDING · " + inst.etat); return;
    }
    await livrer();
  }
  async function envoyerAccuse() {
    verifierOrigine();
    if (!pending.ack) throw new Error("Accusé persistant absent.");
    if (pending.state !== "ACK_PENDING") await marquer("ACK_PENDING");
    // Ne jamais reconstruire un autre accusé après une réponse perdue.
    const rep = await apiV2("POST", "/api/client/v2/instances/" + pending.instanceId + "/ack", pending.ack);
    if (!rep || !rep.confirme) throw new Error("Accusé non confirmé.");
    await marquer("DELIVERED");
    log("Livraison confirmée · reçu " + rep.recu_id);
  }
  async function verifierDownload(f) {
    const d = pending.downloads && pending.downloads[f.id];
    if (!d) return false;
    if (!Number.isInteger(d.id)) {
      const e = new Error("Téléchargement de statut incertain. Vérifier Firefox avant une nouvelle livraison.");
      e.code = "REPRISE_TELECHARGEMENT_INCOMPLET"; throw e;
    }
    const items = await browser.downloads.search({id: d.id});
    let etatDl = SPEC.repriseTelechargement(items[0]);
    if (etatDl === "EN_COURS") {
      await suivreTelechargement(d.id);
      const suivants = await browser.downloads.search({id: d.id});
      etatDl = SPEC.repriseTelechargement(suivants[0]);
    }
    if (etatDl === "COMPLETE" && d.sha256 === f.sha256) {
      pending.verifies[f.id] = f.sha256;
      await persisterPending();
      return true;
    }
    if (etatDl === "EN_COURS") {
      const e = new Error("Téléchargement encore actif."); e.code = "REPRISE_TELECHARGEMENT_INCOMPLET"; throw e;
    }
    delete pending.verifies[f.id];
    delete pending.downloads[f.id];
    await persisterPending();
    return false;
  }
  async function livrer() {
    const inst = pending.instanceId;
    const man = await apiV2("GET", "/api/client/v2/instances/" + inst + "/manifest");
    const validation = VALIDATEUR.validateManifest(man, {type: "mission-a-v2"});
    if (!validation.ok || man.instance_id !== inst) {
      const e = new Error("Manifeste de livraison invalide.");
      e.code = "REPRISE_CONTRAT_REJETE";
      await marquer("FAILED_SCHEMA", SPEC.erreur(e.code, "MANIFEST_VALIDATED"));
      throw e;
    }
    const manifeste = validation.normalized;
    const contentKey = await hasher(new Blob([SPEC.contenuCanonique(manifeste)]));
    if (pending.contentKey && pending.contentKey !== contentKey) {
      const e = new Error("Le manifeste a changé pour cette livraison.");
      e.code = "REPRISE_CLE_CONFLIT"; throw e;
    }
    pending.contentKey = contentKey;
    pending.downloads = pending.downloads || {};
    await persisterPending();
    await marquer("MANIFEST_VALIDATED");
    await marquer("HASHING");
    for (const f of manifeste.fichiers) {
      if (await verifierDownload(f)) continue;
      if (pending.verifies[f.id] && !pending.downloads[f.id]) {
        const e = new Error("Ancien téléchargement sans identifiant vérifiable.");
        e.code = "REPRISE_TELECHARGEMENT_INCOMPLET"; throw e;
      }
      await marquer("HASHING");
      const data = await requete({type: "v2-octets", path: "/api/client/v2/instances/" + inst + "/files/" + f.id});
      const binaire = atob(data.base64);
      const octets = new Uint8Array(binaire.length);
      for (let i = 0; i < binaire.length; i++) octets[i] = binaire.charCodeAt(i);
      const sha = await hasher(new Blob([octets]));
      if (octets.length !== f.taille_octets || sha !== f.sha256) {
        const e = new Error("Empreinte ou taille divergente : accusé bloqué.");
        e.code = "REPRISE_HASH_DISCORDANT";
        await marquer("FAILED_HASH", SPEC.erreur(e.code, "HASHING"));
        throw e;
      }
      await marquer("DOWNLOADING");
      verifierVerrou();
      const url = URL.createObjectURL(new Blob([octets], {type: f.type_mime}));
      try {
        // Si Firefox s'arrête avant le retour de download(), l'issue est incertaine.
        pending.downloads[f.id] = {etat: "DEMANDE", sha256: sha};
        await persisterPending();
        verifierVerrou();
        const id = await browser.downloads.download({url, filename: pending.sousDossier + "/" + f.nom,
          conflictAction: "uniquify"});
        pending.downloads[f.id].id = id;
        await persisterPending();
        const fin = await suivreTelechargement(id);
        if (fin !== "complete") {
          const e = new Error("Téléchargement incomplet : accusé bloqué.");
          e.code = "REPRISE_TELECHARGEMENT_INCOMPLET"; throw e;
        }
        if (!(await verifierDownload(f))) throw new Error("Téléchargement absent.");
      } finally { URL.revokeObjectURL(url); }
    }
    if (pending.state === "HASHING") await marquer("DOWNLOADING");
    pending.ack = corpsAccuse(manifeste, pending.verifies, pending.accusantId);
    // L'accusé complet est durable avant le premier POST.
    await marquer("ACK_PENDING");
    await envoyerAccuse();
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
      garder(connecter).catch(afficherErreur);
    });
    $("v2lancer").addEventListener("click", () => {
      garder(lancer).catch(afficherErreur);
    });
    if ($("v2annuler")) $("v2annuler").addEventListener("click", () => {
      garder(async () => {
        if (!pending || SPEC.terminal(pending.state)) return;
        if (pending.ack) throw new Error("Résoudre l’accusé en attente avant annulation.");
        if (!confirm("Abandonner le suivi local ? La mission serveur peut continuer.")) return;
        if (!SPEC.canTransition(pending.state, "ABORTED")) await marquer("RESUME_PENDING");
        await marquer("ABORTED");
      }).catch(afficherErreur);
    });
    $("v2rafraichir").addEventListener("click", () => {
      garder(rafraichir).catch(afficherErreur);
    });
    browser.storage.local.get("address").then(v => {
      if (v.address) $("v2address").value = v.address;
    });
    restaurerPending();
  };
})(globalThis);

