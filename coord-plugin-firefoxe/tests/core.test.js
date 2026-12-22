// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const c = require("../core.js");
test("origins are restricted to IPv4 loopback", () => {
  assert.equal(c.origin("https://127.0.0.1:8790"), "https://127.0.0.1:8790");
  assert.equal(c.origin("http://127.0.0.1:8790"), "http://127.0.0.1:8790");
  for (const x of ["http://example.org", "https://coord.example", "https://user:pass@example.org", "https://example.org/path", "https://example.org/?x=1"])
    assert.throws(() => c.origin(x));
});
test("mission identifiers cannot escape the route", () => {
  assert.equal(c.missionId("m-demo-001"), "m-demo-001");
  for (const x of ["..", ".", "../x", "a/b", "", "a".repeat(129)]) assert.throws(() => c.missionId(x));
});
test("discovery fails closed on unknown contracts", () => {
  const d = {contract_version:"1",api_base:"/api/client/v1",capabilities:["missions","budget","budget_flux"]};
  assert.equal(c.discovery(d), d);
  assert.throws(() => c.discovery({...d, api_base:"https://other.example"}));
  assert.throws(() => c.discovery({...d, contract_version:"2"}));
});
test("tokens remain separate and unavailable is not zero", () => {
  assert.equal(c.tokenText({etat:"DISPONIBLE",entrants:600,sortants:400}), "Entrants : 600 · Sortants : 400");
  assert.equal(c.tokenText({etat:"INDISPONIBLE",entrants:null,sortants:null}), "INDISPONIBLE");
  assert.equal(c.tokenText({etat:"DISPONIBLE",entrants:0,sortants:0}), "Entrants : 0 · Sortants : 0");
});
test("retry respects Retry-After", () => {
  assert.equal(c.retryDelay("30", 1), 30000);
  assert.equal(c.retryDelay(null, 2), 4000);
});

test("snapshot refreshes periodically and after an error", () => {
  assert.equal(c.refreshDue(0, 1000), true);
  assert.equal(c.refreshDue(1000, 5999), false);
  assert.equal(c.refreshDue(1000, 6000), true);
  assert.equal(c.refreshDue(6000, 1000), true);
});
