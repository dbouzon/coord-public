// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
const test = require("node:test");
const assert = require("node:assert/strict");
const vm = require("node:vm");
const fs = require("node:fs");
const path = require("node:path");
const CoordCore = require("../core.js");

test("background refuse un second onglet et libère le verrou à la fermeture", async () => {
  let onConnect;
  const event = {addListener() {}};
  const browser = {
    storage:{local:{remove:async()=>{}},session:{get:async()=>({})}},
    action:{onClicked:event}, permissions:{onRemoved:event},
    runtime:{id:"coord-test",getURL:()=>"moz-extension://coord-test/",
      onConnect:{addListener:f=>onConnect=f},onMessage:event,onStartup:event,onInstalled:event}
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname,"../background.js"),"utf8"),
    {browser,CoordCore,URL,setTimeout,clearTimeout});
  function port(url) {
    let disconnect;
    return {name:"coord-livraison-v2",sender:{id:"coord-test",url},messages:[],
      onDisconnect:{addListener:f=>disconnect=f},postMessage(m){this.messages.push(m);},
      disconnect(){if(disconnect) disconnect();}};
  }
  const a=port("moz-extension://coord-test/client.html"), b=port("moz-extension://coord-test/client.html");
  onConnect(a); onConnect(b);
  assert.equal(a.messages[0].ok,true);
  assert.equal(b.messages[0].code,"REPRISE_VERROU_ACTIF");
  a.disconnect();
  const c=port("moz-extension://coord-test/client.html"); onConnect(c);
  assert.equal(c.messages[0].ok,true);
  const hostile=port("https://github.com/x/y/issues/1"); onConnect(hostile);
  assert.equal(hostile.messages.length,0);
  c.disconnect();
});
