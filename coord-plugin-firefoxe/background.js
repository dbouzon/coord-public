// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
"use strict";
const GH_ORIGIN = "https://github.com/*";
const GH_SCRIPT_ID = "coord-github-button";
let server = null;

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
  const fromUrl = CoordCore.githubContext(sender.url);
  const sentUrl = CoordCore.githubContext(m.url);
  if (sender.url !== m.url || JSON.stringify(fromUrl) !== JSON.stringify(sentUrl))
    throw new Error("Contexte GitHub incohérent.");
  await browser.storage.session.set({pending_github: sentUrl});
  await browser.tabs.create({url: browser.runtime.getURL("client.html")});
  return {ok: true};
}

const EXT_ORIGIN = browser.runtime.getURL("");
browser.runtime.onMessage.addListener((msg, sender) => {
  if (!sender || sender.id !== browser.runtime.id) return;
  if (CoordCore.isExtensionSender(sender.url, EXT_ORIGIN)) {
    if (!msg || typeof msg !== "object") return;
    if (msg.type === "set-server" && typeof msg.address === "string") {
      server = CoordCore.origin(msg.address);
      return Promise.resolve({ok: true});
    }
    if (msg.type === "api" && typeof msg.path === "string") {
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
