// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const {Sha256} = require("../hash-worker.js");
const enc = s => new TextEncoder().encode(s);
test("sha256 known vectors", () => {
  assert.equal(new Sha256().update(enc("abc")).hex(),
    "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
  assert.equal(new Sha256().update(enc("")).hex(),
    "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855");
});
test("incremental hashing matches single-shot", () => {
  const data = enc("COORD".repeat(10000));
  const one = new Sha256().update(data).hex();
  const inc = new Sha256();
  for (let i = 0; i < data.length; i += 1000) inc.update(data.subarray(i, Math.min(i + 1000, data.length)));
  assert.equal(inc.hex(), one);
});
test("chunk boundaries do not change the digest", () => {
  const data = enc("x".repeat(200));
  const a = new Sha256();
  a.update(data.subarray(0, 63)); a.update(data.subarray(63, 64)); a.update(data.subarray(64));
  const b = new Sha256();
  b.update(data.subarray(0, 64)); b.update(data.subarray(64));
  assert.equal(a.hex(), b.hex());
});
