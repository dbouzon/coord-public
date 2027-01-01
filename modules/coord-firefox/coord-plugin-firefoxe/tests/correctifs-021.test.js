// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
// Correctifs 0.2.1 (issue #256) : suivi des téléchargements et consentement.
const test = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");
const d = require("../documents.js");

test("rejet technique distinct d'une annulation explicite (fail-closed)", () => {
  assert.equal(d.downloadRejectionState(new Error("USER_CANCELED")), "ANNULE");
  assert.equal(d.downloadRejectionState(new Error("Download canceled.")), "ANNULE");
  assert.equal(d.downloadRejectionState(new Error("Download cancelled")), "ANNULE");
  assert.equal(d.downloadRejectionState(new Error("Disk full")), "ERREUR");
  assert.equal(d.downloadRejectionState(undefined), "ERREUR");
  assert.equal(d.downloadRejectionState("USER_CANCELED"), "ANNULE");
});

test("interruption sans détail d'erreur : l'état complet est relu via search", async () => {
  let reads = 0;
  const downloads = {
    search: async () => (++reads === 1)
      ? [{id: 1, state: "in_progress"}]
      : [{id: 1, state: "interrupted", error: "FILE_NO_SPACE"}]
  };
  let final = null;
  await d.inspectDownload(downloads, 1, s => { final = s; });
  assert.equal(reads, 1, "search appelé pour relire l'état complet");
  // Second appel : l'état relu porte l'erreur technique.
  await d.inspectDownload(downloads, 1, s => { final = s; });
  assert.equal(final, "ERREUR");
});

test("modification de la pièce, du producteur ou du texte invalide le consentement", () => {
  const handlers = {};
  const els = {};
  const el = id => els[id] || (els[id] = {
    value: "", checked: false, hidden: false,
    addEventListener(type, fn) { handlers[id + ":" + type] = fn; },
    replaceChildren() {}
  });
  const ctx = {
    document: {getElementById: el, addEventListener() {}},
    browser: {
      runtime: {getURL: p => p, sendMessage: async () => {}, onMessage: {addListener() {}}},
      storage: {local: {get: async () => ({}), set: async () => {}, remove: async () => {}}, session: {get: async () => ({})}},
      permissions: {request: async () => true},
      downloads: {download: async () => 1, search: async () => [], onChanged: {addListener() {}, removeListener() {}}}
    },
    fetch: async () => ({ok: false, status: 404}),
    CoordDocs: d,
    CoordCore: require("../core.js"),
    Option: class { constructor(text, value) { this.textContent = text; this.value = value; } },
    URL, setTimeout, clearTimeout, console
  };
  vm.createContext(ctx);
  vm.runInContext(fs.readFileSync(path.join(__dirname, "..", "client.js"), "utf8"), ctx);
  for (const [id, type] of [["extraitpiece", "change"], ["producteur", "change"], ["extraittexte", "input"]]) {
    el("consent").checked = true;
    el("extraittexte").value = "quelque chose";
    handlers[id + ":" + type]();
    assert.equal(el("consent").checked, false, id + " : consentement remis à zéro");
    assert.equal(el("extraittexte").value, "quelque chose", id + " : saisie conservée");
  }
});

