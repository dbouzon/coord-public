// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function(root) {
  "use strict";
  const transitions = {
    DRAFT: ["VALIDATED","FAILED_SCHEMA","ABORTED"],
    VALIDATED: ["LAUNCH_PENDING","FAILED_SCHEMA","ABORTED"],
    LAUNCH_PENDING: ["RESULT_PENDING","RESUME_PENDING","FAILED_PERMANENT","ABORTED"],
    RESULT_PENDING: ["MANIFEST_VALIDATED","RESUME_PENDING","FAILED_SCHEMA","FAILED_PERMANENT","ABORTED"],
    MANIFEST_VALIDATED: ["HASHING","RESUME_PENDING","FAILED_SCHEMA","FAILED_PERMANENT","ABORTED"],
    HASHING: ["DOWNLOADING","FAILED_HASH","RESUME_PENDING","FAILED_PERMANENT","ABORTED"],
    DOWNLOADING: ["HASHING","ACK_PENDING","RESUME_PENDING","FAILED_PERMANENT","ABORTED"],
    ACK_PENDING: ["DELIVERED","RESUME_PENDING","FAILED_PERMANENT"],
    RESUME_PENDING: ["LAUNCH_PENDING","RESULT_PENDING","MANIFEST_VALIDATED","HASHING","DOWNLOADING","ACK_PENDING","FAILED_SCHEMA","FAILED_PERMANENT","ABORTED"],
    FAILED_HASH: ["RESUME_PENDING","FAILED_PERMANENT"],
    DELIVERED: [], FAILED_SCHEMA: [], FAILED_PERMANENT: [], ABORTED: []
  };
  function transition(record, next, error = null, now = new Date().toISOString()) {
    if (!record || !transitions[record.state] ||
        (record.state !== next && !transitions[record.state].includes(next)))
      throw new Error("Transition de livraison interdite.");
    const event = {state: next, at: now, attempt: record.attempt || 0, error};
    return Object.assign({}, record, {state: next, last_error: error,
      history: (record.history || []).concat([event]).slice(-200)});
  }
  function canTransition(from, to) { return !!transitions[from] && transitions[from].includes(to); }
  function terminal(state) {
    return ["DELIVERED","FAILED_SCHEMA","FAILED_PERMANENT","ABORTED"].includes(state);
  }
  function erreur(code, stage, status = null) {
    return {code, stage, http_status: status || null, at: new Date().toISOString()};
  }
  function repriseTelechargement(item) {
    if (!item || !Number.isInteger(item.id)) return "INCERTAIN";
    if (item.exists === false) return "INCOMPLET";
    if (item.state === "complete") return "COMPLETE";
    if (item.state === "in_progress") return "EN_COURS";
    return "INCOMPLET";
  }
  function assertValidServerId(value) {
    if (typeof value !== "string" || !/^[A-Za-z0-9._-]{1,128}$/.test(value))
      throw new Error("Identifiant de livraison invalide.");
    return value;
  }
  function generateServerId(prefix = "id") {
    assertValidServerId(prefix);
    const bytes = new Uint8Array(16);
    crypto.getRandomValues(bytes);
    return assertValidServerId(prefix.slice(0, 16) + "-" +
      Array.from(bytes, b => b.toString(16).padStart(2, "0")).join(""));
  }
  function contenuCanonique(m) {
    return JSON.stringify([m.contract_version, m.instance_id, m.livraison_etat,
      m.available_at, m.expires_at, m.fichiers.map(f =>
        [f.id, f.nom, f.type_mime, f.taille_octets, f.sha256]).sort((a,b) => a[0].localeCompare(b[0], "en"))]);
  }
  const api = {transition, canTransition, terminal, erreur, repriseTelechargement, assertValidServerId, generateServerId, contenuCanonique};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordLivraisonSpec = api;
})(globalThis);
