// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const root = path.resolve(__dirname, "..");
const read = p => fs.readFileSync(path.join(root, p), "utf8");

test("les modules précèdent leurs consommateurs et restent empaquetés", () => {
  const html = read("client.html"), build = read("build.py");
  for (const name of ["validator.js", "transport.js", "storage-local.js"]) {
    assert.ok(html.indexOf('src="' + name + '"') >= 0);
    assert.ok(html.indexOf('src="' + name + '"') < html.indexOf('src="livraison.js"'));
    assert.ok(build.includes('"' + name + '"'));
  }
  assert.ok(build.includes('"schemas/mission-a-v2.schema.json"'));
});
test("permissions et CSP de 0.4.2 inchangées", () => {
  const m = JSON.parse(read("manifest.json"));
  assert.equal(m.version, "0.4.2");
  assert.deepEqual(m.permissions, ["storage", "scripting", "downloads"]);
  assert.deepEqual(m.optional_host_permissions, ["https://127.0.0.1/*","http://127.0.0.1/*","https://github.com/*"]);
  assert.equal(m.content_security_policy.extension_pages, "script-src 'self'; object-src 'none'");
});
test("transport transmet les erreurs HTTP et les métadonnées", async () => {
  const {demander} = require("../transport.js");
  global.browser = {runtime: {sendMessage: async () => ({ok:false, error:"HTTP 403", status:403, retry:"5"})}};
  try {
    await assert.rejects(demander({type:"api"}), e => e.status === 403 && e.retry === "5");
    browser.runtime.sendMessage = async () => ({ok:true, data:{ok:1}});
    assert.deepEqual(await demander({type:"api"}), {ok:1});
  } finally { delete global.browser; }
});
