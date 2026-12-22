// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
"use strict";
const $ = id => document.getElementById(id);
let server = null, base = null, cursor = null, busy = false, timer = null, failures = 0, selected = "", lastSnapshot = 0;
const text = (id, value) => { $(id).textContent = value; };
const state = value => text("state", value);
const pretty = value => JSON.stringify(value, null, 2);
async function get(path) {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 10000);
  try {
    const response = await fetch(server + path, {method:"GET", redirect:"error", cache:"no-store",
      credentials:"omit", signal:controller.signal});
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
    return JSON.parse(new TextDecoder("utf-8", {fatal:true}).decode(bytes));
  } finally { clearTimeout(timeout); }
}
function stopTimer() { if (timer !== null) clearTimeout(timer); timer = null; }
function schedule(delay = 1000) {
  stopTimer();
  if (server && $("live").checked && !document.hidden)
    timer = setTimeout(() => run(flow), delay);
}
function clearView() {
  text("tokens", "INDISPONIBLE"); text("budget", ""); text("detail", "");
}
async function run(fn) {
  if (busy) return;
  busy = true;
  try { await fn(); failures = 0; }
  catch (e) {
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
  if (selected) {
    const m = await get(path);
    text("detail", pretty({mission_id:m.mission_id, status:m.status, arret:m.arret,
      type_mission:m.type_mission, preuves:m.preuves, truncated:m.truncated}));
  } else text("detail", "");
  const b = await get(path + "/budget");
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
browser.storage.local.get("address").then(v => { if (v.address) $("address").value = v.address; });
$("connection").addEventListener("submit", async event => {
  event.preventDefault();
  if (busy) return;
  let address;
  try { address = CoordCore.origin($("address").value); }
  catch (e) { state(e.message); return; }
  // Request directly from the user gesture, before any network request.
  try {
    const u = new URL(address);
    const granted = await browser.permissions.request({origins:[u.protocol + "//" + u.hostname + "/*"]});
    if (!granted) { state("Permission refusée"); return; }
  } catch (e) { state("Permission indisponible"); return; }
  stopTimer(); server = address; base = null; cursor = null; selected = ""; lastSnapshot = 0;
  $("events").replaceChildren(); clearView();
  await run(async () => {
    try {
      const d = CoordCore.discovery(await get("/.well-known/coord.json"));
      base = d.api_base;
      await get(base + "/status");
      await refreshMissions(); await snapshot();
      await browser.storage.local.set({address});
    } catch (e) { server = null; base = null; throw e; }
  });
});
$("refresh").addEventListener("click", () => { if (server && base) run(async () => { await refreshMissions(); await snapshot(); }); });
$("missions").addEventListener("change", () => {
  if (busy || !server || !base) { $("missions").value = selected; return; }
  selected = $("missions").value; cursor = null; lastSnapshot = 0; $("events").replaceChildren();
  run(snapshot);
});
$("live").addEventListener("change", () => { stopTimer(); if ($("live").checked) schedule(0); else text("flowstate", "Arrêté"); });
document.addEventListener("visibilitychange", () => {
  stopTimer();
  if (document.hidden) text("flowstate", "Suspendu · vue masquée");
  else schedule(0);
});
