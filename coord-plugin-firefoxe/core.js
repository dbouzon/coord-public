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
  function serverProfiles(values) {
    if (!Array.isArray(values)) return [];
    const result = [];
    for (const value of values) {
      try {
        const address = origin(value);
        if (!result.includes(address)) result.push(address);
      } catch (_) { /* ignorer les anciennes adresses invalides */ }
    }
    return result;
  }
  function serverTokenText(tokens) {
    if (!tokens || tokens.etat !== "DISPONIBLE") return {entrants: "INDISPONIBLE", sortants: "INDISPONIBLE"};
    const format = n => Number.isSafeInteger(n) && n >= 0 ? new Intl.NumberFormat("fr-FR").format(n) : "INDISPONIBLE";
    return {entrants: format(tokens.entrants), sortants: format(tokens.sortants)};
  }
  function sameConnection(requested, active) {
    return typeof requested === "string" && requested === active;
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
  function isHex64(value) {
    return typeof value === "string" && /^[0-9a-f]{64}$/.test(value);
  }
  function githubContext(value) {
    if (typeof value !== "string") throw new Error("URL GitHub invalide.");
    const u = new URL(value);
    if (u.protocol !== "https:" || u.hostname !== "github.com" || u.username || u.password || u.search || u.hash)
      throw new Error("Seules les pages https://github.com sont prises en charge.");
    const m = u.pathname.match(/^\/([A-Za-z0-9._-]{1,39})\/([A-Za-z0-9._-]{1,100})\/(issues|pull)\/(\d{1,10})\/?$/);
    if (!m) throw new Error("Chemin GitHub hors périmètre.");
    const num = Number(m[4]);
    if (!Number.isSafeInteger(num) || num < 1) throw new Error("Numéro GitHub invalide.");
    return {owner: m[1], repo: m[2], kind: m[3] === "issues" ? "issue" : "pull", num};
  }
  function githubSameRepo(senderUrl, msgUrl) {
    const a = githubContext(senderUrl);
    const b = githubContext(msgUrl);
    return a.owner === b.owner && a.repo === b.repo;
  }
  function contentMessage(msg) {
    if (!msg || typeof msg !== "object" || msg.type !== "github-context" ||
        typeof msg.url !== "string" || Object.keys(msg).some(k => k !== "type" && k !== "url"))
      throw new Error("Message de contenu invalide.");
    return msg;
  }
  function isExtensionSender(url, extensionOrigin) {
    return typeof url === "string" && typeof extensionOrigin === "string" &&
      extensionOrigin.length > 0 && url.startsWith(extensionOrigin);
  }
  function apiPath(path) {
    if (typeof path !== "string" || path.length === 0 || path.length > 2048 || !path.startsWith("/"))
      throw new Error("Chemin d'API invalide.");
    let decoded;
    try { decoded = decodeURIComponent(path); }
    catch (e) { throw new Error("Chemin d'API invalide."); }
    if (decoded.includes("..") || decoded.startsWith("//") || /[\x00-\x1f]/.test(decoded))
      throw new Error("Traversée de chemin refusée.");
    if (!/^\/(api\/client\/v1(\/|$)|\.well-known\/coord\.json$)/.test(path))
      throw new Error("Route non autorisée.");
    if (!/^[A-Za-z0-9._\-\/:?=&%]*$/.test(path))
      throw new Error("Chemin d'API invalide.");
    return path;
  }
  function apiPathV2(path) {
    if (typeof path !== "string" || path.length === 0 || path.length > 2048 || !path.startsWith("/"))
      throw new Error("Chemin d'API invalide.");
    let decoded;
    try { decoded = decodeURIComponent(path); }
    catch (e) { throw new Error("Chemin d'API invalide."); }
    if (decoded.includes("..") || decoded.startsWith("//") || /[\x00-\x1f]/.test(decoded))
      throw new Error("Traversée de chemin refusée.");
    if (!/^\/api\/client\/v2(\/|$)/.test(path))
      throw new Error("Route v2 non autorisée.");
    if (!/^[A-Za-z0-9._\-\/:?=&%]*$/.test(path))
      throw new Error("Chemin d'API invalide.");
    return path;
  }
  const api = {origin, missionId, discovery, tokenText, serverProfiles, serverTokenText, sameConnection, retryDelay, refreshDue, isHex64, githubContext, githubSameRepo, contentMessage, isExtensionSender, apiPath, apiPathV2};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordCore = api;
})(globalThis);
