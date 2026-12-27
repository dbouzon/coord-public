// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const {suivreTelechargement} = require("../livraison.js");

test("un téléchargement déjà terminé ne reste pas en attente", async () => {
  const listeners = new Set();
  global.browser = {downloads: {
    onChanged: {addListener: f => listeners.add(f), removeListener: f => listeners.delete(f)},
    search: async () => [{id: 42, state: "complete"}]
  }};
  try {
    assert.equal(await suivreTelechargement(42), "complete");
    assert.equal(listeners.size, 0);
  } finally { delete global.browser; }
});
