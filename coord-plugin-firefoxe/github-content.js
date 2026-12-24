// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function() {
  "use strict";
  const BUTTON_ID = "coord-client-button";
  let observer = null;
  function currentPath() {
    return location.pathname;
  }
  function isIssuePage() {
    return /^\/[A-Za-z0-9._-]{1,39}\/[A-Za-z0-9._-]{1,100}\/(issues|pull)\/\d{1,10}\/?$/.test(currentPath());
  }
  function removeButton() {
    const b = document.getElementById(BUTTON_ID);
    if (b) b.remove();
  }
  function ensureButton() {
    if (!isIssuePage()) { removeButton(); return; }
    if (document.getElementById(BUTTON_ID)) return;
    const b = document.createElement("button");
    b.id = BUTTON_ID;
    b.type = "button";
    b.textContent = "COORD Client";
    b.addEventListener("click", () => {
      browser.runtime.sendMessage({type: "github-context", url: location.href});
    });
    const header = document.querySelector("[data-testid='issue-header'], .gh-header, main") || document.body;
    header.insertBefore(b, header.firstChild);
  }
  function stop() {
    if (observer) { observer.disconnect(); observer = null; }
    removeButton();
  }
  function start() {
    ensureButton();
    if (observer) observer.disconnect();
    observer = new MutationObserver(() => ensureButton());
    observer.observe(document.body, {childList: true, subtree: true});
    if (browser.permissions && browser.permissions.onRemoved) {
      browser.permissions.onRemoved.addListener(perms => {
        if (perms.origins && perms.origins.includes("https://github.com/*")) stop();
      });
    }
  }
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", start);
  else start();
})();
