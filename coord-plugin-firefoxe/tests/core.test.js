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

test("github context only accepts issue and pull pages", () => {
  assert.deepEqual(c.githubContext("https://github.com/dbouzon/coord/issues/250"),
    {owner:"dbouzon", repo:"coord", kind:"issue", num:250});
  assert.deepEqual(c.githubContext("https://github.com/dbouzon/coord/pull/248/"),
    {owner:"dbouzon", repo:"coord", kind:"pull", num:248});
  for (const x of ["http://github.com/a/b/issues/1", "https://github.com/a/b", "https://github.com/a/b/issues/",
    "https://github.com/a/b/pulls/1", "https://github.com/a/b/issues/1/files", "https://github.com/a/b/issues/0",
    "https://github.com/a/b/issues/1?x=1", "https://evil.example/a/b/issues/1", "https://github.com/../issues/1"])
    assert.throws(() => c.githubContext(x));
});
test("github same-repo check tolerates SPA navigation but rejects cross-repo", () => {
  assert.equal(c.githubSameRepo("https://github.com/dbouzon/coord/issues/250", "https://github.com/dbouzon/coord/pull/248"), true);
  assert.equal(c.githubSameRepo("https://github.com/dbouzon/coord/issues/250", "https://github.com/dbouzon/coord/issues/251"), true);
  assert.equal(c.githubSameRepo("https://github.com/dbouzon/coord/issues/250", "https://github.com/other/repo/issues/1"), false);
  assert.throws(() => c.githubSameRepo("https://github.com/dbouzon/coord", "https://github.com/dbouzon/coord/issues/250"));
  assert.throws(() => c.githubSameRepo("https://github.com/dbouzon/coord/issues/250", "https://evil.example/dbouzon/coord/issues/1"));
});
test("internal page is trusted even when opened in a tab (sender.tab set)", () => {
  const ext = "moz-extension://abc123/";
  assert.equal(c.isExtensionSender(ext + "client.html", ext), true);
  assert.equal(c.isExtensionSender("https://github.com/dbouzon/coord/issues/250", ext), false);
  assert.equal(c.isExtensionSender(undefined, ext), false);
  assert.equal(c.isExtensionSender(ext + "client.html", ""), false);
});
test("content messages are strictly shaped", () => {
  assert.deepEqual(c.contentMessage({type:"github-context", url:"https://github.com/a/b/issues/1"}), {type:"github-context", url:"https://github.com/a/b/issues/1"});
  for (const m of [null, {}, {type:"other", url:"x"}, {type:"github-context"}, {type:"github-context", url:"x", extra:1}])
    assert.throws(() => c.contentMessage(m));
});
test("api paths are restricted to COORD client routes", () => {
  assert.equal(c.apiPath("/api/client/v1/missions"), "/api/client/v1/missions");
  assert.equal(c.apiPath("/api/client/v1/budget/flux?curseur=abc%3D"), "/api/client/v1/budget/flux?curseur=abc%3D");
  assert.equal(c.apiPath("/.well-known/coord.json"), "/.well-known/coord.json");
  for (const p of ["", "api", "/admin", "/api/", "/api/client/v2/x", "/../x", "/a/../b", "//evil.example", "/a b",
    "/api/%2e%2e/admin", "/api/client/v1/%2e%2e%2fadmin", "/api/client/v1/missions/%2e%2e"]) assert.throws(() => c.apiPath(p));
});
test("sha256 hex is 64 lowercase hex chars", () => {
  assert.equal(c.isHex64("a".repeat(64)), true);
  for (const x of ["A".repeat(64), "a".repeat(63), "z".repeat(64), 64, null]) assert.equal(c.isHex64(x), false);
});
