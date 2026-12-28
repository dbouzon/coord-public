// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
"use strict";
const $ = id => document.getElementById(id);
let server = null, base = null, cursor = null, busy = false, timer = null, failures = 0, selected = "", lastSnapshot = 0;
let connectionEpoch = 0;
let pendingGithub = null, manifest = null, manifestMission = null, manifestSchema = null, schemaLoading = null;
const sourceFiles = new Map();
function ensureSchema() {
  if (manifestSchema) return Promise.resolve(manifestSchema);
  if (!schemaLoading) {
    schemaLoading = fetch(browser.runtime.getURL("schemas/coord-manifest.schema.json"))
      .then(r => { if (!r.ok) throw new Error("Schéma indisponible (HTTP " + r.status + ")"); return r.json(); })
      .then(s => { manifestSchema = s; schemaLoading = null; return s; })
      .catch(e => { schemaLoading = null; throw e; });
  }
  return schemaLoading;
}
function validateNow() {
  if (!manifestSchema) throw new Error("Schéma JSON non chargé : opération refusée (fail-closed).");
  const validation = CoordValidator.validateManifest(manifest, {type: "documentaire"});
  if (!validation.ok) throw new Error(validation.errors[0].message);
  return CoordDocs.validateAgainstSchema(validation.normalized, manifestSchema);
}
const text = (id, value) => { $(id).textContent = value; };
const state = value => text("state", value);
const pretty = value => JSON.stringify(value, null, 2);
async function api(path) {
  const epoch = connectionEpoch, address = server;
  const data = await CoordTransport.demander({type: "api", path, address});
  if (epoch !== connectionEpoch || address !== server) throw new Error("Connexion remplacée.");
  return data;
}
async function get(path) { return api(path); }
function stopTimer() { if (timer !== null) clearTimeout(timer); timer = null; }
function schedule(delay = 1000) {
  stopTimer();
  if (server && $("live").checked && !document.hidden)
    timer = setTimeout(() => run(flow), delay);
}
function clearView() {
  text("tokens", "INDISPONIBLE"); text("budget", ""); text("detail", "");
  text("serverin", "INDISPONIBLE"); text("serverout", "INDISPONIBLE");
  text("tokenstamp", "Aucun relevé");
}
async function run(fn) {
  if (busy) return;
  const epoch = connectionEpoch;
  busy = true;
  try { await fn(); if (epoch === connectionEpoch) failures = 0; }
  catch (e) {
    if (epoch !== connectionEpoch) return;
    failures++;
    lastSnapshot = 0;
    clearView();
    state("INDISPONIBLE · " + e.message);
    text("flowstate", "Flux interrompu");
    if (e.status === 409 || e.status === 410) {
      cursor = null;
      $("events").replaceChildren();
      text("flowstate", "Continuité perdue · reprise au prochain relevé");
    }
    schedule(CoordCore.retryDelay(e.retry, failures) + Math.floor(Math.random()*250));
    busy = false;
    return;
  }
  if (epoch !== connectionEpoch) return;
  busy = false;
  schedule();
}
async function refreshMissions() {
  const items = [];
  let next = null;
  const seen = new Set();
  do {
    const page = await get(base + "/missions" + (next ? "?curseur=" + encodeURIComponent(next) : ""));
    if (!Array.isArray(page.items)) throw new Error("Liste invalide");
    items.push(...page.items);
    next = page.next_cursor;
    if (next && (seen.has(next) || seen.size >= 100)) throw new Error("Pagination invalide");
    if (next) seen.add(next);
  } while (next);
  const select = $("missions");
  select.replaceChildren(new Option("Toutes les missions", ""));
  for (const m of items) {
    CoordCore.missionId(m.mission_id);
    select.add(new Option(m.mission_id + " · " + m.status, m.mission_id));
  }
  select.value = items.some(m => m.mission_id === selected) ? selected : "";
  selected = select.value;
}
function scope() { return selected ? base + "/missions/" + CoordCore.missionId(selected) : base; }
async function snapshot() {
  const path = scope();
  const serveurBudget = await get(base + "/budget");
  const compteurs = CoordCore.serverTokenText(serveurBudget.tokens);
  text("serverin", compteurs.entrants); text("serverout", compteurs.sortants);
  text("tokenstamp", "Relevé · " + (serveurBudget.timestamp || new Date().toLocaleTimeString()));
  if (selected) {
    const m = await get(path);
    text("detail", pretty({mission_id:m.mission_id, status:m.status, arret:m.arret,
      type_mission:m.type_mission, preuves:m.preuves, truncated:m.truncated}));
  } else text("detail", "");
  const b = selected ? await get(path + "/budget") : serveurBudget;
  text("tokens", CoordCore.tokenText(b.tokens));
  text("budget", pretty({scope:b.scope, timestamp:b.timestamp, totaux:b.totaux,
    centimes_plafond_global:b.centimes_plafond_global,
    depense_estimee_centimes:b.depense_estimee_centimes, note_depense:b.note_depense}));
  lastSnapshot = Date.now();
  state("Connecté · dernière réponse " + new Date().toLocaleTimeString());
}
async function flow() {
  if (!server || document.hidden || !$("live").checked) return;
  if (CoordCore.refreshDue(lastSnapshot)) await snapshot();
  const page = await get(scope() + "/budget/flux" + (cursor ? "?curseur=" + encodeURIComponent(cursor) : ""));
  if (!Array.isArray(page.events)) throw new Error("Flux invalide");
  cursor = page.next_cursor || null;
  const list = $("events");
  for (const event of page.events) {
    const li = document.createElement("li");
    li.textContent = String(event.mission_id || "") + " · " + String(event.type || "") + " · " + String(event.seq);
    list.prepend(li);
  }
  while (list.children.length > 100) list.lastChild.remove();
  text("flowstate", (page.truncated ? "Flux tronqué · " : "") + "Dernier relevé " + new Date().toLocaleTimeString());
}
async function hashFile(file) {
  const worker = new Worker(browser.runtime.getURL("hash-worker.js"));
  return new Promise((resolve, reject) => {
    worker.onmessage = e => {
      if (e.data && e.data.type === "digest") { worker.terminate(); resolve(e.data.hex); }
    };
    worker.onerror = e => { worker.terminate(); reject(new Error("Hachage indisponible")); };
    worker.postMessage({type: "init"});
    const reader = file.stream().getReader();
    (async () => {
      while (true) {
        const {done, value} = await reader.read();
        if (done) { worker.postMessage({type: "final"}); break; }
        worker.postMessage({type: "update", data: value}, [value.buffer]);
      }
    })().catch(err => { worker.terminate(); reject(err); });
  });
}
async function persistManifest() {
  const keys = CoordDocs.storageKeys(manifestMission);
  await browser.storage.local.set({[keys.manifest]: manifest, [keys.pieces]: manifest.pieces, [keys.extraits]: manifest.extraits});
}
function refreshPieceSelect() {
  const sel = $("extraitpiece");
  sel.replaceChildren();
  if (manifest) for (const p of manifest.pieces) sel.add(new Option(p.id.slice(0, 8) + "…", p.id));
}
async function loadMissionDoc() {
  sourceFiles.clear();
  manifest = null; manifestMission = null;
  if (!selected) { text("docpreview", ""); text("docstate", ""); return; }
  const keys = CoordDocs.storageKeys(selected);
  const s = await browser.storage.local.get(keys.manifest);
  if (s[keys.manifest]) {
    manifest = s[keys.manifest]; manifestMission = selected;
    text("docpreview", pretty(manifest));
    $("reselect").hidden = false;
    text("docstate", "Manifeste restauré pour " + selected + ". Sources à resélectionner avant export.");
  } else { text("docpreview", ""); text("docstate", ""); $("reselect").hidden = true; }
  refreshPieceSelect();
}
async function buildManifest() {
  if (!selected) { text("docstate", "Sélectionner une mission d'abord."); return; }
  const files = Array.from($("files").files);
  if (files.length === 0) { text("docstate", "Aucun fichier sélectionné."); return; }
  text("docstate", "Hachage en cours…");
  manifest = CoordDocs.newManifest($("domaine").value);
  sourceFiles.clear();
  for (const f of files) {
    const sha = await hashFile(f);
    const pid = CoordDocs.newPieceId();
    CoordDocs.addPiece(manifest, {id: pid, taille_octets: f.size, sha256: sha, role: $("role").value});
    sourceFiles.set(pid, f);
  }
  await ensureSchema();
  validateNow();
  manifestMission = selected;
  $("reselect").hidden = true;
  await persistManifest();
  refreshPieceSelect();
  text("docpreview", pretty(manifest));
  text("docstate", manifest.pieces.length + " pièce(s) enregistrée(s) localement pour " + selected + ".");
}
async function verifySources() {
  for (const p of manifest.pieces) {
    const f = sourceFiles.get(p.id);
    if (!f) throw new Error("INDISPONIBLE : source " + p.id.slice(0, 8) + " non resélectionnée.");
    let sha;
    try { sha = await hashFile(f); }
    catch (e) { throw new Error("INDISPONIBLE : lecture impossible de la source."); }
    if (sha !== p.sha256) throw new Error("Erreur d'intégrité sur la pièce " + p.id.slice(0, 8) + " : export bloqué.");
  }
  return true;
}
async function downloadChecked(blob, name, timeoutMs = 120000) {
  const cur = v => (v && typeof v === "object" && "current" in v) ? v.current : v;
  const idRef = {current: null};
  let id;
  try {
    id = await browser.downloads.download({url: URL.createObjectURL(blob), filename: name, saveAs: true, conflictAction: "uniquify"});
  } catch (e) {
    return {etat: CoordDocs.downloadRejectionState(e), finalName: name};
  }
  const p = new Promise(resolve => {
    let done = false;
    const finish = s => {
      if (done) return;
      done = true;
      clearTimeout(t);
      browser.downloads.onChanged.removeListener(onChanged);
      resolve(s);
    };
    const onChanged = delta => {
      if (!delta) return;
      if (idRef.current !== null && delta.id !== idRef.current) return;
      if (idRef.current === null && cur(delta.filename) !== name) return;
      let s;
      try { s = CoordDocs.exportState(delta); } catch (e) { return; }
      // Interruption sans détail d'erreur dans le delta : relire l'état complet.
      if (cur(delta.state) === "interrupted" && !cur(delta.error)) {
        CoordDocs.inspectDownload(browser.downloads, idRef.current, finish);
        return;
      }
      if (s !== "INDISPONIBLE") finish(s);
    };
    const t = setTimeout(() => finish("INDISPONIBLE"), timeoutMs);
    browser.downloads.onChanged.addListener(onChanged);
  });
  idRef.current = id;
  const etat = await p;
  const found = await browser.downloads.search({id});
  const finalPath = found && found[0] && found[0].filename ? found[0].filename : name;
  return {etat, finalName: CoordDocs.baseName(finalPath)};
}
async function exportLivrable() {
  if (!manifest || !selected) { text("docstate", "Aucun manifeste à exporter."); return; }
  if (manifestMission !== selected) { text("docstate", "Manifeste d'une autre mission : export refusé."); return; }
  if (!$("consent").checked) { text("docstate", "Confirmation requise : relisez l'aperçu puis cochez la case."); return; }
  text("docstate", "Vérification des sources…");
  try { await verifySources(); }
  catch (e) {
    if (String(e.message).startsWith("INDISPONIBLE")) {
      $("reselect").hidden = false;
      text("docstate", e.message + " — resélectionnez les sources (bouton « Resélectionner les sources ») puis réessayez. Export bloqué.");
      return;
    }
    throw e;
  }
  await ensureSchema();
  validateNow();
  CoordDocs.checkPlafonds(new TextEncoder().encode(pretty(manifest)).length, 0);
  const stamp = new Date().toISOString().replace(/[-:]/g, "").replace(/\..*$/, "").replace("T", "-");
  const name = CoordDocs.exportName(selected, "0", stamp, "analyse");
  const provenance = "Mission COORD " + selected + " · révision 0\nOrigine : locale (mode A)\nSHA-256 des sources et extraits : voir manifeste.\nCorrespondance avec la source non vérifiée.\n";
  const octets = new TextEncoder().encode(provenance + "\n```json\n" + pretty(manifest) + "\n```\n");
  const empreinte = new CoordHash.Sha256().update(octets).hex();
  const blob = new Blob([octets], {type: "text/markdown;charset=utf-8"});
  const r1 = await downloadChecked(blob, name);
  let msg = "Sources vérifiées. Export " + r1.finalName + " : " + r1.etat + " · SHA-256 du livrable : " + empreinte.slice(0, 16) + "…";
  if (r1.etat === "SUCCES") {
    const shaBlob = new Blob([empreinte + "  " + r1.finalName + "\n"], {type: "text/plain;charset=utf-8"});
    const r2 = await downloadChecked(shaBlob, CoordDocs.baseName(r1.finalName) + ".sha256");
    msg += " · compagnon .sha256 : " + r2.etat + (r2.etat === "SUCCES" ? "" : " (export interrompu, signalé)");
  } else {
    msg += " — aucune relance automatique.";
  }
  text("docstate", msg);
}
async function addExtrait() {
  if (!manifest || manifestMission !== selected) { text("docstate", "Construire ou restaurer un manifeste d'abord."); return; }
  const texte = $("extraittexte").value;
  const pieceId = $("extraitpiece").value;
  if (!texte || !pieceId) { text("docstate", "Texte et pièce requis."); return; }
  if (!$("consent").checked) { text("docstate", "Consentement requis : aperçu relu et case cochée."); return; }
  const piece = manifest.pieces.find(p => p.id === pieceId);
  CoordDocs.addExtrait(manifest, {piece_id: pieceId, source_sha256: piece.sha256,
    extrait_sha256: CoordDocs.extraitSha256(texte), methode: "copie manuelle", producteur: $("producteur").value, texte});
  await ensureSchema();
  validateNow();
  await persistManifest();
  text("docpreview", pretty(manifest));
  text("docstate", "Extrait ajouté (" + manifest.extraits.length + " au total). Mention : correspondance avec la source non vérifiée.");
}
async function reselectSources() {
  if (!manifest || manifestMission !== selected) { text("docstate", "Aucun manifeste pour cette mission."); return; }
  const files = Array.from($("files").files);
  if (files.length === 0) { text("docstate", "Sélectionnez d'abord les fichiers source."); return; }
  text("docstate", "Recalcul des empreintes…");
  let matched = 0;
  const ambigus = [];
  for (const f of files) {
    const sha = await hashFile(f);
    try {
      const id = CoordDocs.matchPieceBySizeHash(manifest.pieces, f.size, sha);
      if (id) { sourceFiles.set(id, f); matched++; }
    } catch (e) { ambigus.push(f.name); }
  }
  const missing = manifest.pieces.filter(p => !sourceFiles.has(p.id)).length;
  $("reselect").hidden = missing === 0 && ambigus.length === 0;
  text("docstate", "Resélection : " + matched + " réassociée(s) par taille+empreinte, " + missing + " manquante(s)" +
    (ambigus.length ? ", ambiguës (association explicite requise) : " + ambigus.join(", ") : "") + ".");
}
async function effacerMission() {
  if (!selected) { text("docstate", "Sélectionner une mission d'abord."); return; }
  const keys = CoordDocs.storageKeys(selected);
  await browser.storage.local.remove([keys.manifest, keys.pieces, keys.extraits]);
  manifest = null; manifestMission = null; sourceFiles.clear();
  $("extraittexte").value = ""; $("consent").checked = false; $("reselect").hidden = true;
  refreshPieceSelect();
  text("docpreview", ""); text("docstate", "Mission " + selected + " effacée localement.");
}
async function showGithub() {
  const s = await browser.storage.session.get("pending_github");
  pendingGithub = s.pending_github || null;
  if (!pendingGithub) { text("gh", ""); $("ghsection").hidden = true; return; }
  $("ghsection").hidden = false;
  text("gh", "Contexte GitHub : " + pendingGithub.owner + "/" + pendingGithub.repo + " #" + pendingGithub.num + " (" + pendingGithub.kind + ")");
  const key = server ? CoordDocs.assocKey(server, pendingGithub) : null;
  if (key) {
    const a = await browser.storage.local.get(key);
    text("ghassoc", a[key] ? "Associée à la mission : " + a[key] : "Non associée.");
  }
}
$("ghgrant").addEventListener("click", async () => {
  try {
    const granted = await browser.permissions.request({origins: ["https://github.com/*"]});
    text("ghperm", granted ? "Permission GitHub accordée." : "Permission GitHub refusée.");
    if (granted) await browser.runtime.sendMessage({type: "github-granted"});
  } catch (e) {
    text("ghperm", "Permission indisponible : " + e.message);
  }
});
$("ghassoc").addEventListener("click", async () => {
  if (!pendingGithub || !server || !selected) { text("ghassoc", "Sélectionner une mission d'abord."); return; }
  await browser.storage.local.set({[CoordDocs.assocKey(server, pendingGithub)]: selected});
  text("ghassoc", "Associée à la mission : " + selected);
  await browser.storage.session.remove("pending_github");
  pendingGithub = null;
});
function showServers(values, active = "") {
  const select = $("servers");
  select.replaceChildren(new Option("Choisir un serveur", ""));
  for (const address of CoordCore.serverProfiles(values)) select.add(new Option(address, address));
  select.value = active;
}
async function connectServer(value) {
  let address;
  try { address = CoordCore.origin(value); }
  catch (e) { state(e.message); return; }
  try {
    const u = new URL(address);
    const granted = await browser.permissions.request({origins:[u.protocol + "//" + u.hostname + "/*"]});
    if (!granted) { state("Permission refusée"); return; }
  } catch (e) { state("Permission indisponible"); return; }
  const epoch = ++connectionEpoch;
  stopTimer(); busy = false; failures = 0;
  server = address; base = null; cursor = null; selected = ""; lastSnapshot = 0;
  $("address").value = address;
  text("tokenserver", address);
  $("events").replaceChildren(); clearView();
  const ack = await browser.runtime.sendMessage({type: "set-server", address});
  if (epoch !== connectionEpoch) return;
  if (!ack || !ack.ok) { server = null; state("Connexion indisponible"); return; }
  await run(async () => {
    try {
      const d = CoordCore.discovery(await get("/.well-known/coord.json"));
      base = d.api_base;
      await get(base + "/status");
      await refreshMissions(); await snapshot();
      const saved = await browser.storage.local.get("coordServers");
      if (epoch !== connectionEpoch) return;
      const coordServers = CoordCore.serverProfiles([...(Array.isArray(saved.coordServers) ? saved.coordServers : []), address]);
      await browser.storage.local.set({address, coordServers});
      if (epoch === connectionEpoch) showServers(coordServers, address);
    } catch (e) { if (epoch === connectionEpoch) { server = null; base = null; text("tokenserver", "Aucun serveur connecté"); } throw e; }
  });
}
$("connection").addEventListener("submit", event => {
  event.preventDefault();
  connectServer($("address").value);
});
$("servers").addEventListener("change", () => {
  if ($("servers").value) connectServer($("servers").value);
});
$("refresh").addEventListener("click", () => { if (server && base) run(async () => { await refreshMissions(); await snapshot(); }); });
$("missions").addEventListener("change", () => {
  if (busy || !server || !base) { $("missions").value = selected; return; }
  selected = $("missions").value; cursor = null; lastSnapshot = 0; $("events").replaceChildren();
  run(snapshot);
  loadMissionDoc();
});
$("live").addEventListener("change", () => { stopTimer(); if ($("live").checked) schedule(0); else text("flowstate", "Arrêté"); });
$("buildman").addEventListener("click", () => { run(buildManifest); });
$("exportdoc").addEventListener("click", () => { run(exportLivrable); });
$("addextrait").addEventListener("click", () => { run(addExtrait); });
$("reselect").addEventListener("click", () => { run(reselectSources); });
$("effacermission").addEventListener("click", () => { run(effacerMission); });
function resetConsent() { $("consent").checked = false; }
$("extraittexte").addEventListener("input", resetConsent);
$("extraitpiece").addEventListener("change", resetConsent);
$("producteur").addEventListener("change", resetConsent);
browser.storage.local.get(["address", "coordServers"]).then(v => {
  const profiles = CoordCore.serverProfiles([...(Array.isArray(v.coordServers) ? v.coordServers : []), v.address]);
  showServers(profiles);
  if (v.address) $("address").value = v.address;
});
ensureSchema().catch(() => { state("Schéma JSON non chargé : opérations documentaires bloquées (fail-closed)."); });
showGithub();
if (typeof CoordLivraison !== "undefined" && typeof CoordLivraison.init === "function") CoordLivraison.init();
document.addEventListener("visibilitychange", () => {
  stopTimer();
  if (document.hidden) text("flowstate", "Suspendu · vue masquée");
  else schedule(0);
});
