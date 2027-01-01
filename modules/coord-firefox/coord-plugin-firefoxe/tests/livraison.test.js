// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const l = require("../livraison.js");

test("sous-dossier relatif : formes valides normalisées", () => {
  assert.equal(l.sousDossierRelatif("coord-livraisons"), "coord-livraisons");
  assert.equal(l.sousDossierRelatif("missions/a mission"), "missions/a mission");
  assert.equal(l.sousDossierRelatif("  a/b  "), "a/b");
});

test("sous-dossier relatif : absolus, traversées et caractères dangereux refusés", () => {
  for (const x of ["", "  ", "/absolu", "\\windows", "a/../b", "..", "a/./b", "a//b", "a\\b", "x".repeat(201), "a;b", "a|b"])
    assert.throws(() => l.sousDossierRelatif(x), undefined, JSON.stringify(x));
});

test("nouvelleCle : format stable et non vide", () => {
  const a = l.nouvelleCle();
  const b = l.nouvelleCle();
  assert.match(a, /^[0-9a-f-]{36}$/);
  assert.notEqual(a, b);
});

test("corpsAccuse : exige exactement tous les fichiers vérifiés du manifeste", () => {
  const sha = "ab".repeat(32);
  const man = {fichiers: [
    {id: "f1", nom: "livrable.txt", sha256: sha},
    {id: "f2", nom: "trace.json", sha256: sha},
  ]};
  const corps = l.corpsAccuse(man, {f1: sha, f2: sha}, "acc-1");
  assert.deepEqual(corps, {fichiers: [{id: "f1", sha256: sha}, {id: "f2", sha256: sha}], accusant_id: "acc-1"});
  // incomplet
  assert.throws(() => l.corpsAccuse(man, {f1: sha}, "acc-1"));
  // empreinte divergente
  assert.throws(() => l.corpsAccuse(man, {f1: sha, f2: "cd".repeat(32)}, "acc-1"));
  // accusant invalide
  assert.throws(() => l.corpsAccuse(man, {f1: sha, f2: sha}, "../x"));
});
