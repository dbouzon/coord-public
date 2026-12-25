// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
// Correctifs 0.2.1 (issue #256) : ANNULE vs ERREUR, ré-inspection sur interrupted, reset du consentement.
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const vm = require("node:vm");
const path = require("node:path");
const docs = require("../documents.js");
const core = require("../core.js");
const read = f => fs.readFileSync(path.join(__dirname, "..", f), "utf8");

test("rejet technique distinct d'une annulation explicite (fail-closed)", () => {
  assert.strictEqual(docs.downloadRejectionState(new Error("USER_CANCELED")), "ANNULE");
  assert.strictEqual(docs.downloadRejectionState(new Error("Download canceled")), "ANNULE");
  assert.strictEqual(docs.downloadRejectionState(new Error("Download cancelled.")), "ANNULE");
  assert.strictEqual(docs.downloadRejectionState(new Error("Disk full")), "ERREUR");
  assert.strictEqual(docs.downloadRejectionState(undefined), "ERREUR");
  assert.strictEqual(docs.downloadRejectionState("USER_CANCELED"), "ANNULE");
  assert.strictEqual(docs.downloadRejectionState("erase disk now"), "ERREUR");
});

function clientCtx(downloads) {
  const handlers = {}, els = {};
  const el = id => els[id] || (els[id] = {
    value: "", checked: false, hidden: false, textContent: "", replaceChildren() {},
    addEventListener(type, fn) { handlers[id + ":" + type] = fn; }
  });
  const ctx = {
    document: {getElementById: el, addEventListener() {}},
    browser: {
      runtime: {getURL: p => "moz-extension://x/" + p},
      storage: {local: {get: async () => ({})}, session: {get: async () => ({})}},
      downloads
    },
    fetch: async () => ({ok: false, status: 404}),
    URL: {createObjectURL: () => "blob:x"},
    Blob: class Blob {},
    setTimeout, clearTimeout, console,
    CoordDocs: docs, CoordCore: core
  };
  vm.createContext(ctx);
  vm.runInContext(read("client.js"), ctx);
  return {ctx, handlers, els, el};
}

test("modification de la pièce, du producteur ou du texte invalide le consentement", () => {
  const {handlers, el} = clientCtx({download: async () => 1, onChanged: {addListener() {}, removeListener() {}}, search: async () => []});
  for (const [id, type] of [["extraittexte", "input"], ["extraitpiece", "change"], ["producteur", "change"]]) {
    el("consent").checked = true;
    handlers[id + ":" + type]();
    assert.strictEqual(el("consent").checked, false, id + " doit remettre le consentement à zéro");
  }
});

test("téléchargement interrompu sans détail : l'état complet reclassifie (ERREUR technique)", async () => {
  let listener;
  const downloads = {
    download: async () => 1,
    onChanged: {addListener(f) { listener = f; }, removeListener() {}},
    search: async () => [{id: 1, filename: "f.md", state: "interrupted", error: "FILE_NO_SPACE"}]
  };
  const {ctx} = clientCtx(downloads);
  const p = vm.runInContext("downloadChecked(new Blob(['x']), 'f.md', 500)", ctx);
  await new Promise(r => setTimeout(r, 0));
  listener({id: 1, state: {current: "interrupted"}});
  const r = await p;
  assert.strictEqual(r.etat, "ERREUR");
});

test("annulation explicite vs rejet technique sur la promesse download", async () => {
  const mk = err => ({download: async () => { throw err; }, onChanged: {addListener() {}, removeListener() {}}, search: async () => []});
  const c1 = clientCtx(mk(new Error("Download canceled")));
  assert.strictEqual((await vm.runInContext("downloadChecked(new Blob(['x']), 'a.md')", c1.ctx)).etat, "ANNULE");
  const c2 = clientCtx(mk(new Error("some technical failure")));
  assert.strictEqual((await vm.runInContext("downloadChecked(new Blob(['x']), 'a.md')", c2.ctx)).etat, "ERREUR");
});
