// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function(root) {
  "use strict";
  function origin(value) {
    const u = new URL(value);
    if (u.username || u.password || u.search || u.hash || u.pathname !== "/" ||
        !(u.hostname === "127.0.0.1" && (u.protocol === "http:" || u.protocol === "https:")))
      throw new Error("Seule une origine locale 127.0.0.1 en HTTP ou HTTPS est autorisée.");
    return u.origin;
  }
  function missionId(id) {
    if (typeof id !== "string" || !/^[A-Za-z0-9._-]{1,128}$/.test(id) || id === "." || id === "..")
      throw new Error("Identifiant de mission invalide.");
    return encodeURIComponent(id);
  }
  function discovery(d) {
    if (!d || d.contract_version !== "1" || d.api_base !== "/api/client/v1" ||
        !Array.isArray(d.capabilities) || !["missions","budget","budget_flux"].every(c => d.capabilities.includes(c)))
      throw new Error("Contrat serveur non pris en charge.");
    return d;
  }
  function tokenText(tokens) {
    if (!tokens || tokens.etat !== "DISPONIBLE" || !Number.isSafeInteger(tokens.entrants) ||
        !Number.isSafeInteger(tokens.sortants) || tokens.entrants < 0 || tokens.sortants < 0)
      return "INDISPONIBLE";
    return "Entrants : " + tokens.entrants + " · Sortants : " + tokens.sortants;
  }
  function retryDelay(header, failures, now = Date.now()) {
    let ms = Math.min(60000, 1000 * 2 ** Math.min(failures, 6));
    if (header) {
      const n = Number(header);
      const delay = Number.isFinite(n) ? n * 1000 : Date.parse(header) - now;
      if (Number.isFinite(delay) && delay > 0) ms = Math.max(ms, delay);
    }
    return ms;
  }
  function refreshDue(last, now = Date.now()) {
    return !last || now - last >= 5000 || now < last;
  }
  const api = {origin, missionId, discovery, tokenText, retryDelay, refreshDue};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordCore = api;
})(globalThis);
