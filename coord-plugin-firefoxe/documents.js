// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function(root) {
  "use strict";
  const CORE = (typeof module !== "undefined" && module.exports) ? require("./core.js") : root.CoordCore;
  const DOMAINES = ["administratif", "juridique", "historique", "autre"];
  const ROLES = ["source_primaire", "source_secondaire", "annexe"];
  function newManifest(domaine) {
    if (!DOMAINES.includes(domaine)) throw new Error("Domaine invalide.");
    return {schema_version: "0.4", type_mission: "analyse_documentaire", domaine, pieces: [], extraits: []};
  }
  function newPieceId() {
    if (typeof crypto !== "undefined" && crypto.randomUUID) return crypto.randomUUID();
    const b = new Uint8Array(16);
    crypto.getRandomValues(b);
    return Array.from(b).map(x => x.toString(16).padStart(2, "0")).join("");
  }
  function addPiece(manifest, piece) {
    if (!manifest || manifest.schema_version !== "0.4") throw new Error("Manifeste invalide.");
    if (!piece || typeof piece.id !== "string" || !/^[0-9a-f-]{36}$/.test(piece.id)) throw new Error("Identifiant de pièce invalide.");
    if (!Number.isSafeInteger(piece.taille_octets) || piece.taille_octets < 0) throw new Error("Taille invalide.");
    if (!CORE.isHex64(piece.sha256)) throw new Error("Empreinte invalide.");
    if (!ROLES.includes(piece.role)) throw new Error("Rôle invalide.");
    if (piece.nom_affiche !== undefined && (typeof piece.nom_affiche !== "string" || piece.nom_affiche.length > 200))
      throw new Error("Nom affiché invalide.");
    if (manifest.pieces.some(p => p.id === piece.id)) throw new Error("Pièce déjà présente.");
    manifest.pieces.push({id: piece.id, taille_octets: piece.taille_octets, sha256: piece.sha256, role: piece.role,
      ...(piece.nom_affiche !== undefined ? {nom_affiche: piece.nom_affiche} : {})});
    return manifest;
  }
  function addExtrait(manifest, extrait) {
    if (!manifest || manifest.schema_version !== "0.4") throw new Error("Manifeste invalide.");
    if (!extrait || typeof extrait.piece_id !== "string") throw new Error("Référence de pièce invalide.");
    const piece = manifest.pieces.find(p => p.id === extrait.piece_id);
    if (!piece) throw new Error("Référence de pièce inconnue.");
    if (!CORE.isHex64(extrait.source_sha256) || !CORE.isHex64(extrait.extrait_sha256)) throw new Error("Empreinte invalide.");
    if (extrait.source_sha256 !== piece.sha256) throw new Error("source_sha256 ne correspond pas à la pièce référencée.");
    if (extrait.extrait_sha256 !== extraitSha256(extrait.texte))
      throw new Error("extrait_sha256 ne correspond pas au texte (octets UTF-8 exacts).");
    if (typeof extrait.methode !== "string" || extrait.methode.length < 1 || extrait.methode.length > 100) throw new Error("Méthode invalide.");
    if (typeof extrait.producteur !== "string" || extrait.producteur.length < 1 || extrait.producteur.length > 100) throw new Error("Producteur invalide.");
    if (typeof extrait.texte !== "string" || extrait.texte.length === 0) throw new Error("Texte d'extrait invalide.");
    if (extrait.page !== undefined && extrait.page !== null && typeof extrait.page !== "string") throw new Error("Page invalide.");
    if (extrait.section !== undefined && extrait.section !== null && typeof extrait.section !== "string") throw new Error("Section invalide.");
    manifest.extraits.push({piece_id: extrait.piece_id, source_sha256: extrait.source_sha256,
      extrait_sha256: extrait.extrait_sha256, methode: extrait.methode, producteur: extrait.producteur,
      texte: extrait.texte, ...(extrait.page != null ? {page: extrait.page} : {}),
      ...(extrait.section != null ? {section: extrait.section} : {})});
    return manifest;
  }
  function validateManifest(m) {
    const allowed = ["schema_version","type_mission","domaine","pieces","extraits"];
    if (!m || typeof m !== "object" || Object.keys(m).some(k => !allowed.includes(k))) throw new Error("Manifeste invalide.");
    if (m.schema_version !== "0.4" || m.type_mission !== "analyse_documentaire") throw new Error("Version ou type de mission invalide.");
    if (!DOMAINES.includes(m.domaine)) throw new Error("Domaine invalide.");
    if (!Array.isArray(m.pieces) || !Array.isArray(m.extraits)) throw new Error("Manifeste invalide.");
    const pieceKeys = ["id", "taille_octets", "sha256", "role", "nom_affiche"];
    const extraitKeys = ["piece_id", "source_sha256", "extrait_sha256", "methode", "producteur", "texte", "page", "section"];
    const ids = new Set();
    for (const p of m.pieces) {
      if (!p || Object.keys(p).some(k => !pieceKeys.includes(k))) throw new Error("Champ de pièce inconnu.");
      if (ids.has(p.id)) throw new Error("Identifiant de pièce en double.");
      ids.add(p.id);
      addPiece({schema_version: "0.4", pieces: [], extraits: []}, p);
    }
    for (const e of m.extraits) {
      if (!e || Object.keys(e).some(k => !extraitKeys.includes(k))) throw new Error("Champ d'extrait inconnu.");
      addExtrait({schema_version: "0.4", pieces: m.pieces, extraits: []}, e);
    }
    return m;
  }
  function storageKeys(mission) {
    const id = CORE.missionId(mission);
    return {manifest: "doc_mission:" + id + ":manifest", pieces: "doc_mission:" + id + ":pieces", extraits: "doc_mission:" + id + ":extraits"};
  }
  function assocKey(originCoord, ctx) {
    if (!ctx || !["issue","pull"].includes(ctx.kind)) throw new Error("Contexte GitHub invalide.");
    return "gh_assoc:" + originCoord + ":github.com/" + ctx.owner + "/" + ctx.repo + ":" + ctx.kind + ":" + ctx.num;
  }
  function baseName(p) {
    if (typeof p !== "string" || p.includes("\0")) throw new Error("Nom de fichier invalide.");
    const b = p.split(/[\\/]/).pop();
    if (!b || b === "." || b === "..") throw new Error("Nom de fichier invalide.");
    return b;
  }
  function exportName(mission, revision, stampUtc, type) {
    const id = CORE.missionId(mission);
    if (!/^[A-Za-z0-9_-]{1,32}$/.test(String(revision))) throw new Error("Révision invalide.");
    if (!/^\d{8}-\d{6}$/.test(stampUtc)) throw new Error("Horodatage invalide.");
    if (!/^[A-Za-z0-9_-]{1,32}$/.test(type)) throw new Error("Type de livrable invalide.");
    return id + "_r" + revision + "_" + stampUtc + "_" + type + ".md";
  }
  function resolveRef(schema, ref) {
    if (!ref.startsWith("#/")) throw new Error("Référence de schéma non supportée.");
    let cur = schema;
    for (const part of ref.slice(2).split("/")) cur = cur[part];
    if (!cur) throw new Error("Référence de schéma inconnue.");
    return cur;
  }
  function validateSchema(value, schema, rootSchema) {
    rootSchema = rootSchema || schema;
    if (schema.$ref) return validateSchema(value, resolveRef(rootSchema, schema.$ref), rootSchema);
    if (schema.const !== undefined && value !== schema.const)
      throw new Error("Valeur attendue : " + schema.const);
    if (schema.enum && !schema.enum.includes(value)) throw new Error("Valeur hors liste autorisée.");
    if (schema.type) {
      const t = Array.isArray(value) ? "array" : value === null ? "null" : typeof value;
      const ok = schema.type === "integer" ? Number.isSafeInteger(value)
        : schema.type === "number" ? typeof value === "number"
        : t === schema.type;
      if (!ok) throw new Error("Type invalide.");
    }
    if (typeof value === "string") {
      if (schema.pattern && !new RegExp(schema.pattern).test(value)) throw new Error("Format invalide.");
      if (schema.minLength !== undefined && value.length < schema.minLength) throw new Error("Trop court.");
      if (schema.maxLength !== undefined && value.length > schema.maxLength) throw new Error("Trop long.");
    }
    if (typeof value === "number" && schema.minimum !== undefined && value < schema.minimum) throw new Error("Trop petit.");
    if (Array.isArray(value)) {
      if (schema.minItems !== undefined && value.length < schema.minItems) throw new Error("Tableau trop court.");
      if (schema.uniqueItems && new Set(value.map(x => JSON.stringify(x))).size !== value.length) throw new Error("Doublon.");
      if (schema.items) for (const item of value) validateSchema(item, schema.items, rootSchema);
    }
    if (value && typeof value === "object" && !Array.isArray(value)) {
      if (schema.required) for (const k of schema.required) if (!(k in value)) throw new Error("Champ requis absent : " + k);
      if (schema.properties) for (const k of Object.keys(value)) {
        if (schema.additionalProperties === false && !(k in schema.properties)) throw new Error("Champ inconnu : " + k);
        if (k in schema.properties) validateSchema(value[k], schema.properties[k], rootSchema);
      }
    }
    return true;
  }
  function validateAgainstSchema(manifest, schema) {
    if (!schema || schema.$schema !== "https://json-schema.org/draft/2020-12/schema" || schema.version !== "0.4")
      throw new Error("Schéma non supporté.");
    validateSchema(manifest, schema);
    const ids = manifest.pieces.map(p => p.id);
    for (const e of manifest.extraits) if (!ids.includes(e.piece_id)) throw new Error("Référence piece_id inconnue.");
    return manifest;
  }
  function extraitSha256(texte) {
    const {Sha256} = (typeof module !== "undefined" && module.exports) ? require("./hash-worker.js") : root.CoordHash;
    return new Sha256().update(new TextEncoder().encode(texte)).hex();
  }
  function matchPieceBySizeHash(pieces, taille, sha) {
    const hits = pieces.filter(p => p.taille_octets === taille && p.sha256 === sha);
    if (hits.length === 1) return hits[0].id;
    if (hits.length > 1) throw new Error("Correspondance ambiguë : association explicite requise.");
    return null;
  }
  function checkSeparation(entree, sortie) {
    if (typeof entree !== "string" || typeof sortie !== "string" || !entree || !sortie)
      throw new Error("Dépôts non renseignés.");
    if (entree === sortie) throw new Error("Imposer in/ et out/ séparés pour un même emplacement.");
    return true;
  }
  function exportState(delta) {
    if (!delta || typeof delta !== "object") throw new Error("État de téléchargement invalide.");
    const cur = v => (v && typeof v === "object" && "current" in v) ? v.current : v;
    const s = cur(delta.state);
    if (s === "complete") return "SUCCES";
    if (s === "interrupted") {
      const err = cur(delta.error);
      const TECHNIQUE = ["CRASH","FILE_FAILED","FILE_ACCESS_DENIED","FILE_NO_SPACE","FILE_NAME_TOO_LONG",
        "FILE_TOO_LARGE","FILE_TRANSIENT_ERROR","FILE_DESTINATION_CONFLICT","FILE_NOT_FOUND",
        "FILE_VIRUS_INFECTED","FILE_BLOCKED_BY_POLICY"];
      if (TECHNIQUE.includes(err)) return "ERREUR";
      return "ANNULE";
    }
    return "INDISPONIBLE";
  }
  // Interruption sans détail d'erreur dans le delta : relire l'état complet.
  function inspectDownload(downloads, id, finish) {
    return downloads.search({id}).then(found => {
      if (found && found[0]) { try { finish(exportState(found[0])); } catch (e) { /* état illisible : ignoré */ } }
    }, () => {});
  }
  // Rejet de downloads.download() : distinguer l'annulation explicite (ANNULE)
  // d'un rejet technique (ERREUR, fail-closed). Regex dépendante de la langue
  // Firefox (hors anglais, une annulation est classée ERREUR — sûr).
  function downloadRejectionState(error) {
    const message = typeof error === "string" ? error : error && error.message;
    return typeof message === "string" && /^(USER_CANCELED|Download canceled|Download cancelled)\.?$/i.test(message)
      ? "ANNULE" : "ERREUR";
  }
  function checkPlafonds(bodyLen, respLen) {
    if (!Number.isSafeInteger(bodyLen) || bodyLen < 0 || !Number.isSafeInteger(respLen) || respLen < 0)
      throw new Error("Tailles invalides.");
    if (bodyLen > 512 * 1024) throw new Error("Corps de requête supérieur à 512 Kio : " + bodyLen + " octets.");
    if (respLen > 1024 * 1024) throw new Error("Réponse supérieure à 1 Mio : " + respLen + " octets.");
    return true;
  }
  function canSendRevision(sent, revision) {
    if (!Number.isSafeInteger(revision) || revision < 0) throw new Error("Révision invalide.");
    if (sent && sent.has(revision)) throw new Error("Un seul envoi par révision : révision " + revision + " déjà envoyée.");
    return true;
  }
  function isAnalysee(manifest, pieceId) {
    return manifest.extraits.some(e => e.piece_id === pieceId);
  }
  const api = {DOMAINES, ROLES, newManifest, newPieceId, addPiece, addExtrait, validateManifest, validateSchema, validateAgainstSchema,
    extraitSha256, matchPieceBySizeHash, checkSeparation, exportState, downloadRejectionState, inspectDownload, checkPlafonds, canSendRevision, isAnalysee,
    storageKeys, assocKey, exportName, baseName};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordDocs = api;
})(globalThis);
