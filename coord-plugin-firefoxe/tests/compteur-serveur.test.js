// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const core = require("../core.js");

test("les profils restent distincts et limités aux origines locales autorisées", () => {
  assert.deepEqual(core.serverProfiles(["http://127.0.0.1:8790/", "http://127.0.0.1:8790",
    "https://127.0.0.1:8791", "https://example.org", null]),
  ["http://127.0.0.1:8790", "https://127.0.0.1:8791"]);
  assert.deepEqual(core.serverProfiles(null), []);
});
test("les compteurs proviennent uniquement du budget reçu", () => {
  assert.deepEqual(core.serverTokenText({etat:"DISPONIBLE", entrants:1200, sortants:0}),
    {entrants:new Intl.NumberFormat("fr-FR").format(1200), sortants:"0"});
  assert.deepEqual(core.serverTokenText({etat:"INDISPONIBLE", entrants:0, sortants:0}),
    {entrants:"INDISPONIBLE", sortants:"INDISPONIBLE"});
  assert.deepEqual(core.serverTokenText({etat:"DISPONIBLE", entrants:null, sortants:4}),
    {entrants:"INDISPONIBLE", sortants:"4"});
  assert.deepEqual(core.serverTokenText(null), {entrants:"INDISPONIBLE", sortants:"INDISPONIBLE"});
});
test("une requête d'une ancienne connexion est refusée", () => {
  const a = "http://127.0.0.1:8790", b = "http://127.0.0.1:8791";
  assert.equal(core.sameConnection(a, a), true);
  assert.equal(core.sameConnection(a, b), false);
  assert.equal(core.sameConnection(null, null), false);
});
