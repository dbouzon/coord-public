// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0
const test = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");
const CoordCore = require("../core.js");
const source = fs.readFileSync(path.join(__dirname, "../background.js"), "utf8");

function arrierePlan(session, local) {
  let listener;
  const evenement = {addListener() {}};
  const browser = {
    storage: {
      session: {
        async get(k) { return {[k]: session[k]}; },
        async set(v) { Object.assign(session, v); },
        async remove(k) { delete session[k]; }
      },
      local: {async remove(k) { delete local[k]; }}
    },
    action: {onClicked: evenement},
    runtime: {
      id: "coord-test", getURL: () => "moz-extension://coord-test/",
      onMessage: {addListener(f) { listener = f; }}, onStartup: evenement, onInstalled: evenement
    },
    permissions: {onRemoved: evenement}
  };
  vm.runInNewContext(source, {browser, CoordCore, URL, setTimeout, clearTimeout});
  return msg => listener(msg, {id: "coord-test", url: "moz-extension://coord-test/client.html"});
}

test("jeton v2 limité à la session et à son origine", async () => {
  const session = {}, local = {v2jeton: "ancienne-copie"};
  let envoyer = arrierePlan(session, local);
  assert.equal((await envoyer({type: "set-server", address: "http://127.0.0.1:8790"})).ok, true);
  assert.equal((await envoyer({type: "v2-credentials", jeton: "secret-test"})).ok, true);
  assert.equal(local.v2jeton, undefined);
  assert.equal(session.coordV2Session.jeton, "secret-test");
  envoyer = arrierePlan(session, local);
  assert.equal((await envoyer({type: "v2-session"})).connected, true);
  await envoyer({type: "set-server", address: "http://127.0.0.1:8791"});
  assert.equal((await envoyer({type: "v2-session"})).connected, false);
  assert.equal(session.coordV2Session, undefined);
});
