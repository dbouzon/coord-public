// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const d = require("../documents.js");
const fs = require("node:fs");
const path = require("node:path");
const H = "a".repeat(64);
const schema = JSON.parse(fs.readFileSync(path.join(__dirname, "..", "schemas", "coord-manifest.schema.json"), "utf8"));
test("manifest lifecycle validates and rejects bad data", () => {
  const m = d.newManifest("juridique");
  const pid = d.newPieceId();
  d.addPiece(m, {id: pid, taille_octets: 42, sha256: H, role: "source_primaire"});
  d.addExtrait(m, {piece_id: pid, source_sha256: H, extrait_sha256: d.extraitSha256("Bonjour"), methode: "copie", producteur: "humain", texte: "Bonjour", page: "1"});
  assert.equal(d.validateManifest(m), m);
  assert.equal(d.validateAgainstSchema(m, schema), m);
  assert.throws(() => d.newManifest("invalide"));
  assert.throws(() => d.addPiece(m, {id: pid, taille_octets: 1, sha256: H, role: "source_primaire"}));
  assert.throws(() => d.addPiece(m, {id: "x", taille_octets: 1, sha256: H, role: "source_primaire"}));
  assert.throws(() => d.addPiece(m, {id: d.newPieceId(), taille_octets: -1, sha256: H, role: "source_primaire"}));
  assert.throws(() => d.addPiece(m, {id: d.newPieceId(), taille_octets: 1, sha256: "z".repeat(64), role: "source_primaire"}));
  assert.throws(() => d.addPiece(m, {id: d.newPieceId(), taille_octets: 1, sha256: H, role: "inconnu"}));
  assert.throws(() => d.addExtrait(m, {piece_id: "inconnu", source_sha256: H, extrait_sha256: H, methode: "m", producteur: "p", texte: "t"}));
  assert.throws(() => d.validateManifest({...m, champ_inconnu: 1}));
});
test("falsified extrait or source hashes are rejected", () => {
  const m = d.newManifest("autre");
  const pid = d.newPieceId();
  d.addPiece(m, {id: pid, taille_octets: 3, sha256: H, role: "annexe"});
  assert.throws(() => d.addExtrait(m, {piece_id: pid, source_sha256: H, extrait_sha256: "b".repeat(64), methode: "m", producteur: "p", texte: "abc"}));
  assert.throws(() => d.addExtrait(m, {piece_id: pid, source_sha256: "c".repeat(64), extrait_sha256: d.extraitSha256("abc"), methode: "m", producteur: "p", texte: "abc"}));
  assert.throws(() => d.validateAgainstSchema({...m, domaine: "invalide"}, schema));
  assert.throws(() => d.validateAgainstSchema({...m, pieces: [{id: "x"}]}, schema));
});
test("schema rejects empty methode/producteur and addExtrait fails fast", () => {
  const m = d.newManifest("autre");
  const pid = d.newPieceId();
  d.addPiece(m, {id: pid, taille_octets: 3, sha256: H, role: "annexe"});
  const e = {piece_id: pid, source_sha256: H, extrait_sha256: d.extraitSha256("abc"), methode: "", producteur: "", texte: "abc"};
  assert.throws(() => d.addExtrait(m, {...e, methode: "m", producteur: ""}));
  assert.throws(() => d.addExtrait(m, {...e, methode: ""}));
  assert.throws(() => d.validateAgainstSchema({...m, extraits: [e]}, schema), /Trop court/);
});
test("client page loads hash-worker.js so CoordHash exists in browser", () => {
  const html = fs.readFileSync(path.join(__dirname, "..", "client.html"), "utf8");
  assert.ok(html.includes('src="hash-worker.js"'));
  const src = fs.readFileSync(path.join(__dirname, "..", "hash-worker.js"), "utf8");
  assert.ok(src.includes('typeof importScripts !== "function"'));
});
test("storage keys are namespaced per mission", () => {
  const k = d.storageKeys("m-demo-001");
  assert.equal(k.manifest, "doc_mission:m-demo-001:manifest");
  assert.throws(() => d.storageKeys("../x"));
});
test("github association key is namespaced", () => {
  assert.equal(d.assocKey("http://127.0.0.1:8790", {owner:"dbouzon", repo:"coord", kind:"issue", num:250}),
    "gh_assoc:http://127.0.0.1:8790:github.com/dbouzon/coord:issue:250");
  assert.throws(() => d.assocKey("http://127.0.0.1:8790", {owner:"a", repo:"b", kind:"fork", num:1}));
});
test("export names contain no path separator", () => {
  assert.equal(d.exportName("m-demo-001", "3", "20261223-221403", "analyse"), "m-demo-001_r3_20261223-221403_analyse.md");
  for (const [rev, stamp, type] of [["../x", "20261223-221403", "a"], ["1", "2026-12-23", "a"], ["1", "20261223-221403", "a/b"]]) {
    assert.throws(() => d.exportName("m-demo-001", rev, stamp, type));
  }
});
