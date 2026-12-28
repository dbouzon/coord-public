// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const {validateManifest} = require("../validator.js");
const fixtures = require("./fixtures/validator-manifests.json");
const clone = v => JSON.parse(JSON.stringify(v));
for (const type of ["documentaire", "mission-a-v2"]) {
  test(type + " valide, copie indépendante sans mutation", () => {
    const input = clone(fixtures[type]), before = clone(input);
    const result = validateManifest(input, {type});
    assert.equal(result.ok, true, JSON.stringify(result.errors));
    assert.deepEqual(result.errors, []);
    assert.deepEqual(result.normalized, before);
    result.normalized.pieces ? result.normalized.pieces.pop() : result.normalized.fichiers.pop();
    assert.deepEqual(input, before);
  });
}
function invalid(type, edit, code, path) {
  const input = clone(fixtures[type]);
  edit(input);
  const result = validateManifest(input, {type});
  assert.equal(result.ok, false);
  assert.equal(result.normalized, null);
  assert.equal(result.errors[0].code, code);
  assert.equal(result.errors[0].path, path);
}
test("options absentes ou inconnues", () => {
  for (const opts of [undefined, null, false, "documentaire", {}, {type: undefined}, {type: "v2"}]) {
    const r = validateManifest({}, opts);
    assert.equal(r.errors[0].code, "TYPE_INCONNU");
    assert.equal(r.errors[0].path, "options.type");
    assert.equal(r.normalized, null);
  }
});
test("documentaire invalide", () => {
  const t = "documentaire";
  invalid(t, m => m.schema_version = "0.5", "VERSION_INCOMPATIBLE", "/schema_version");
  invalid(t, m => delete m.pieces, "CHAMP_MANQUANT", "/pieces");
  invalid(t, m => m.extra = true, "CHAMP_INCONNU", "/extra");
  invalid(t, m => m.pieces[0].sha256 = "abc", "INTEGRITE_INVALIDE", "/pieces/0/sha256");
  invalid(t, m => m.pieces.push(clone(m.pieces[0])), "FORMAT_INVALIDE", "/pieces/1/id");
  invalid(t, m => m.extraits[0].source_sha256 = "e".repeat(64), "INTEGRITE_INVALIDE", "/extraits/0/source_sha256");
});
test("livraison v2 invalide", () => {
  const t = "mission-a-v2";
  invalid(t, m => m.contract_version = "1", "VERSION_INCOMPATIBLE", "/contract_version");
  invalid(t, m => m.fichiers = [], "FORMAT_INVALIDE", "/fichiers");
  invalid(t, m => m.fichiers[0].nom = "../secret", "FORMAT_INVALIDE", "/fichiers/0/nom");
  invalid(t, m => m.fichiers[0].taille_octets = -1, "FORMAT_INVALIDE", "/fichiers/0/taille_octets");
  invalid(t, m => m.fichiers[0].sha256 = "A".repeat(64), "INTEGRITE_INVALIDE", "/fichiers/0/sha256");
  invalid(t, m => m.fichiers[1].id = m.fichiers[0].id, "FORMAT_INVALIDE", "/fichiers/1");
  invalid(t, m => m.expires_at = m.available_at, "FORMAT_INVALIDE", "/expires_at");
  invalid(t, m => m.available_at = "2026-02-31T10:00:00Z", "FORMAT_INVALIDE", "/available_at");
  invalid(t, m => m.fichiers[0].path = "/tmp", "CHAMP_INCONNU", "/fichiers/0/path");
});
