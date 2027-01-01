// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function(root) {
  "use strict";
  async function demander(message) {
    const r = await browser.runtime.sendMessage(message);
    if (!r || !r.ok) {
      const e = new Error(r && r.error ? r.error : "API COORD indisponible");
      if (r) { e.status = r.status; e.retry = r.retry; e.network = r.network === true; }
      throw e;
    }
    return r.data;
  }
  function delaiRetry(value, now = Date.now()) {
    if (typeof value !== "string" || !value.trim()) return null;
    const s = value.trim();
    if (/^\d+$/.test(s)) return Number(s) * 1000;
    const date = Date.parse(s);
    return Number.isFinite(date) ? Math.max(0, date - now) : null;
  }
  function temporaire(e) {
    return e && (e.network === true || [429, 502, 503, 504].includes(e.status));
  }
  // Réservé aux opérations idempotentes, avec corps et clés déjà persistés.
  async function demanderAvecReprise(message, attendre = ms => new Promise(r => setTimeout(r, ms))) {
    for (let n = 0; ; n++) {
      try { return await demander(message); }
      catch (e) {
        if (!temporaire(e) || n >= 2) throw e;
        const indique = delaiRetry(e.retry);
        const ms = indique === null ? 500 * (2 ** n) : indique;
        if (ms > 30000) throw e; // ne jamais raccourcir Retry-After
        await attendre(ms);
      }
    }
  }
  const api = {demander, demanderAvecReprise, delaiRetry, temporaire};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordTransport = api;
})(globalThis);
