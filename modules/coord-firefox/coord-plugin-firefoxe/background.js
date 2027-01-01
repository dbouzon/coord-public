// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
"use strict";
const GH_ORIGIN = "https://github.com/*";
const GH_SCRIPT_ID = "coord-github-button";
let server = null;
let jetonClientV2 = null;
// Le jeton reste dans storage.session, en mémoire pour la durée de Firefox.
// Supprimer une éventuelle copie persistante laissée par la version 0.3.0.
const sessionV2Prete = (async () => {
  await browser.storage.local.remove("v2jeton");
  const {coordV2Session} = await browser.storage.session.get("coordV2Session");
  if (coordV2Session && typeof coordV2Session.jeton === "string") {
    server = CoordCore.origin(coordV2Session.address);
    jetonClientV2 = coordV2Session.jeton;
  }
})();

browser.action.onClicked.addListener(() => browser.tabs.create({url: browser.runtime.getURL("client.html")}));

async function apiGet(path) {
  if (!server) throw new Error("Non connecté.");
  const p = CoordCore.apiPath(path);
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 10000);
  try {
    const response = await fetch(server + p, {method: "GET", redirect: "error", cache: "no-store",
      credentials: "omit", signal: controller.signal});
    if (!response.ok) {
      const error = new Error("HTTP " + response.status);
      error.status = response.status;
      error.retry = response.headers.get("Retry-After");
      throw error;
    }
    const reader = response.body.getReader(), chunks = [];
    let size = 0;
    while (true) {
      const {done, value} = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > 1048576) { await reader.cancel(); throw new Error("Réponse trop grande"); }
      chunks.push(value);
    }
    const bytes = new Uint8Array(size);
    let offset = 0;
    for (const chunk of chunks) { bytes.set(chunk, offset); offset += chunk.length; }
    return JSON.parse(new TextDecoder("utf-8", {fatal: true}).decode(bytes));
  } finally { clearTimeout(timeout); }
}

async function ensureGithubScript() {
  const has = await browser.permissions.contains({origins: [GH_ORIGIN]});
  if (!has) return false;
  const existing = await browser.scripting.getRegisteredContentScripts({ids: [GH_SCRIPT_ID]});
  if (existing.length > 0) return true;
  await browser.scripting.registerContentScripts([{
    id: GH_SCRIPT_ID, matches: ["https://github.com/*"], js: ["github-content.js"], runAt: "document_idle"
  }]);
  return true;
}

const githubTabIds = new Set();
async function revokeGithub() {
  const existing = await browser.scripting.getRegisteredContentScripts({ids: [GH_SCRIPT_ID]});
  if (existing.length > 0) await browser.scripting.unregisterContentScripts({ids: [GH_SCRIPT_ID]});
  const tabs = await browser.tabs.query({});
  const ids = new Set(tabs.map(t => t.id));
  for (const id of githubTabIds) ids.add(id);
  await Promise.all([...ids].map(id => browser.tabs.sendMessage(id, {type: "github-revoked"}).catch(() => {})));
  githubTabIds.clear();
  return {ok: true};
}

async function handleContentMessage(msg, sender) {
  const m = CoordCore.contentMessage(msg);
  const sentUrl = CoordCore.githubContext(m.url);
  if (!CoordCore.githubSameRepo(sender.url, m.url))
    throw new Error("Contexte GitHub incohérent.");
  await browser.storage.session.set({pending_github: sentUrl});
  await browser.tabs.create({url: browser.runtime.getURL("client.html")});
  return {ok: true};
}

async function apiV2(methode, path, corps, cleIdempotence) {
  await sessionV2Prete;
  if (!server) throw new Error("Non connecté.");
  if (!jetonClientV2) throw new Error("Jeton client v2 absent : enrôlement requis.");
  const p = CoordCore.apiPathV2(path);
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 30000);
  try {
    const init = {method: methode, redirect: "error", cache: "no-store", credentials: "omit",
      headers: {"X-Coord-Client-Token": jetonClientV2}, signal: controller.signal};
    if (typeof cleIdempotence === "string" && cleIdempotence.length > 0)
      init.headers["Idempotency-Key"] = cleIdempotence;
    if (corps !== undefined) {
      init.headers["Content-Type"] = "application/json; charset=utf-8";
      init.body = JSON.stringify(corps);
    }
    let response;
    try { response = await fetch(server + p, init); }
    catch (e) { e.network = true; throw e; }
    const bytes = new Uint8Array(await response.arrayBuffer());
    if (!response.ok) {
      let detail = "HTTP " + response.status;
      try {
        const j = JSON.parse(new TextDecoder("utf-8").decode(bytes));
        if (j && j.error && j.error.code) detail = j.error.code + " (HTTP " + response.status + ")";
      } catch (e) { /* corps non JSON : garder le code HTTP */ }
      const error = new Error(detail);
      error.status = response.status;
      error.retry = response.headers.get("Retry-After");
      throw error;
    }
    if (bytes.length === 0) return null;
    return JSON.parse(new TextDecoder("utf-8", {fatal: true}).decode(bytes));
  } finally { clearTimeout(timeout); }
}

async function apiV2Octets(path) {
  await sessionV2Prete;
  if (!server) throw new Error("Non connecté.");
  if (!jetonClientV2) throw new Error("Jeton client v2 absent : enrôlement requis.");
  const p = CoordCore.apiPathV2(path);
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 120000);
  try {
    let response;
    try { response = await fetch(server + p, {method: "GET", redirect: "error", cache: "no-store",
      credentials: "omit", headers: {"X-Coord-Client-Token": jetonClientV2}, signal: controller.signal}); }
    catch (e) { e.network = true; throw e; }
    if (!response.ok) {
      const error = new Error("HTTP " + response.status);
      error.status = response.status;
      error.retry = response.headers.get("Retry-After");
      throw error;
    }
    const tampon = new Uint8Array(await response.arrayBuffer());
    if (tampon.length > 16777216) throw new Error("Fichier trop grand");
    let b64 = "";
    for (let i = 0; i < tampon.length; i += 8192)
      b64 += String.fromCharCode.apply(null, tampon.subarray(i, Math.min(i + 8192, tampon.length)));
    return {base64: btoa(b64), contentType: response.headers.get("Content-Type") || "application/octet-stream",
      contentLength: tampon.length};
  } finally { clearTimeout(timeout); }
}

const EXT_ORIGIN = browser.runtime.getURL("");
browser.runtime.onMessage.addListener((msg, sender) => {
  if (!sender || sender.id !== browser.runtime.id) return;
  if (CoordCore.isExtensionSender(sender.url, EXT_ORIGIN)) {
    if (!msg || typeof msg !== "object") return;
    if (msg.address && msg.address !== server && ["api-v2","api-v2-key","v2-octets"].includes(msg.type))
      return Promise.resolve({ok: false, error: "Origine de livraison différente.", status: 409});
    if (msg.type === "set-server" && typeof msg.address === "string") {
      return sessionV2Prete.then(async () => {
        const address = CoordCore.origin(msg.address);
        if (server !== address) {
          jetonClientV2 = null;
          server = address;
          await browser.storage.session.remove("coordV2Session");
        }
        return {ok: true};
      }).catch(e => ({ok: false, error: e.message}));
    }
    if (msg.type === "v2-credentials" && typeof msg.jeton === "string" && msg.jeton.length > 0 && msg.jeton.length <= 256) {
      return sessionV2Prete.then(async () => {
        if (!server) throw new Error("Serveur v2 absent.");
        await browser.storage.session.set({coordV2Session: {address: server, jeton: msg.jeton}});
        jetonClientV2 = msg.jeton;
        return {ok: true};
      }).catch(e => ({ok: false, error: e.message}));
    }
    if (msg.type === "v2-session") {
      return sessionV2Prete.then(() => ({ok: true, connected: !!jetonClientV2}))
        .catch(e => ({ok: false, error: e.message}));
    }
    if (msg.type === "api-v2" && typeof msg.method === "string" && typeof msg.path === "string") {
      return apiV2(msg.method, msg.path, msg.body)
        .then(data => ({ok: true, data}))
        .catch(e => ({ok: false, error: e.message, status: e.status, retry: e.retry, network: e.network === true}));
    }
    if (msg.type === "api-v2-key" && typeof msg.method === "string" && typeof msg.path === "string" &&
        typeof msg.key === "string") {
      return apiV2(msg.method, msg.path, msg.body, msg.key)
        .then(data => ({ok: true, data}))
        .catch(e => ({ok: false, error: e.message, status: e.status, retry: e.retry, network: e.network === true}));
    }
    if (msg.type === "v2-octets" && typeof msg.path === "string") {
      return apiV2Octets(msg.path)
        .then(data => ({ok: true, data}))
        .catch(e => ({ok: false, error: e.message, status: e.status, retry: e.retry, network: e.network === true}));
    }
    if (msg.type === "api" && typeof msg.path === "string") {
      if (!CoordCore.sameConnection(msg.address, server))
        return Promise.resolve({ok: false, error: "Connexion remplacée.", status: 409});
      return apiGet(msg.path)
        .then(data => ({ok: true, data}))
        .catch(e => ({ok: false, error: e.message, status: e.status, retry: e.retry}));
    }
    if (msg.type === "github-granted") {
      return ensureGithubScript().then(ok => ({ok: !!ok})).catch(e => ({ok: false, error: e.message}));
    }
    if (msg.type === "revoke-github") {
      return revokeGithub().then(r => r).catch(e => ({ok: false, error: e.message}));
    }
    return;
  }
  if (sender.tab) {
    if (sender.tab.id != null) githubTabIds.add(sender.tab.id);
    return handleContentMessage(msg, sender)
      .then(r => r)
      .catch(e => ({ok: false, error: e.message}));
  }
});

browser.permissions.onRemoved.addListener(perms => {
  if (perms.origins && perms.origins.includes(GH_ORIGIN)) revokeGithub();
});
browser.runtime.onStartup.addListener(() => { ensureGithubScript(); });
browser.runtime.onInstalled.addListener(() => { ensureGithubScript(); });


// Un seul panneau de livraison Mission A à la fois. Le port appartient à
// l'onglet : sa fermeture libère le verrou même si le client est interrompu.
const verrousLivraison = new Map();
if (browser.runtime.onConnect) browser.runtime.onConnect.addListener(port => {
  if (port.name !== "coord-livraison-v2") return;
  const sender = port.sender;
  if (!sender || sender.id !== browser.runtime.id ||
      !CoordCore.isExtensionSender(sender.url, EXT_ORIGIN)) {
    port.disconnect(); return;
  }
  const cle = "mission-a";
  if (verrousLivraison.has(cle)) {
    port.postMessage({ok: false, code: "REPRISE_VERROU_ACTIF"}); return;
  }
  verrousLivraison.set(cle, port);
  port.onDisconnect.addListener(() => {
    if (verrousLivraison.get(cle) === port) verrousLivraison.delete(cle);
  });
  port.postMessage({ok: true});
});
