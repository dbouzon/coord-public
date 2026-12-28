// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
(function(root) {
  "use strict";
  // Validation structurelle pure. normalized est une copie JSON indépendante,
  // sans trim, coercition ni correction. Le hachage des octets reste séparé.
  const hex64 = /^[0-9a-f]{64}$/;
  const idV2 = /^[0-9a-f]{32}$/;
  const idPiece = /^[0-9a-f-]{36}$/;
  const record = v => v !== null && typeof v === "object" && !Array.isArray(v);
  class Invalid extends Error {
    constructor(code, path, message) { super(message); this.code = code; this.path = path; }
  }
  function fail(code, path, message) { throw new Invalid(code, path, message); }
  function object(v, required, optional, path) {
    if (!record(v)) fail("FORMAT_INVALIDE", path, "Objet attendu.");
    for (const key of required) {
      if (!Object.prototype.hasOwnProperty.call(v, key)) fail("CHAMP_MANQUANT", path + "/" + key, "Champ requis.");
    }
    for (const key of Object.keys(v)) {
      if (!required.includes(key) && !optional.includes(key))
        fail("CHAMP_INCONNU", path + "/" + key.replace(/~/g, "~0").replace(/\//g, "~1"), "Champ inconnu.");
    }
  }
  function str(v, path, re, min = 0, max = Infinity) {
    if (typeof v !== "string" || v.length < min || v.length > max || (re && !re.test(v)))
      fail("FORMAT_INVALIDE", path, "Chaîne invalide.");
  }
  function digest(v, path) {
    if (typeof v !== "string" || !hex64.test(v))
      fail("INTEGRITE_INVALIDE", path, "Empreinte SHA-256 mal formée.");
  }
  function array(v, path) {
    if (!Array.isArray(v)) fail("FORMAT_INVALIDE", path, "Tableau attendu.");
    for (let i = 0; i < v.length; i++) {
      if (!Object.prototype.hasOwnProperty.call(v, i)) fail("FORMAT_INVALIDE", path + "/" + i, "Élément absent.");
    }
  }
  function size(v, path) {
    if (!Number.isSafeInteger(v) || v < 0) fail("FORMAT_INVALIDE", path, "Taille invalide.");
  }
  function oneOf(v, choices, path) {
    if (!choices.includes(v)) fail("FORMAT_INVALIDE", path, "Valeur hors liste.");
  }
  function documentaire(m) {
    object(m, ["schema_version","type_mission","domaine","pieces","extraits"], [], "");
    if (m.schema_version !== "0.4") fail("VERSION_INCOMPATIBLE", "/schema_version", "Version documentaire inconnue.");
    oneOf(m.type_mission, ["analyse_documentaire"], "/type_mission");
    oneOf(m.domaine, ["administratif","juridique","historique","autre"], "/domaine");
    array(m.pieces, "/pieces");
    array(m.extraits, "/extraits");
    const pieces = new Map();
    m.pieces.forEach((p, i) => {
      const path = "/pieces/" + i;
      object(p, ["id","taille_octets","sha256","role"], ["nom_affiche"], path);
      str(p.id, path + "/id", idPiece);
      size(p.taille_octets, path + "/taille_octets");
      digest(p.sha256, path + "/sha256");
      oneOf(p.role, ["source_primaire","source_secondaire","annexe"], path + "/role");
      if ("nom_affiche" in p) str(p.nom_affiche, path + "/nom_affiche", null, 1, 200);
      if (pieces.has(p.id)) fail("FORMAT_INVALIDE", path + "/id", "Identifiant en double.");
      pieces.set(p.id, p);
    });
    m.extraits.forEach((e, i) => {
      const path = "/extraits/" + i;
      object(e, ["piece_id","source_sha256","extrait_sha256","methode","producteur","texte"], ["page","section"], path);
      str(e.piece_id, path + "/piece_id", idPiece);
      digest(e.source_sha256, path + "/source_sha256");
      digest(e.extrait_sha256, path + "/extrait_sha256");
      if (!pieces.has(e.piece_id)) fail("FORMAT_INVALIDE", path + "/piece_id", "Pièce inconnue.");
      if (pieces.get(e.piece_id).sha256 !== e.source_sha256)
        fail("INTEGRITE_INVALIDE", path + "/source_sha256", "Empreinte différente de la pièce.");
      str(e.methode, path + "/methode", null, 1, 100);
      str(e.producteur, path + "/producteur", null, 1, 100);
      str(e.texte, path + "/texte", null, 1);
      if ("page" in e) str(e.page, path + "/page", null, 0, 50);
      if ("section" in e) str(e.section, path + "/section", null, 0, 200);
    });
  }
  function instant(v, path) {
    str(v, path, /^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/);
    const ms = Date.parse(v);
    if (!Number.isFinite(ms)) fail("FORMAT_INVALIDE", path, "Horodatage invalide.");
    const canonical = new Date(ms).toISOString();
    if (canonical.slice(0, 19) !== v.slice(0, 19)) fail("FORMAT_INVALIDE", path, "Date invalide.");
    return ms;
  }
  function missionA(m) {
    object(m, ["contract_version","instance_id","livraison_etat","available_at","expires_at","fichiers"], [], "");
    if (m.contract_version !== "2") fail("VERSION_INCOMPATIBLE", "/contract_version", "Contrat v2 requis.");
    str(m.instance_id, "/instance_id", idV2);
    oneOf(m.livraison_etat, ["DISPONIBLE"], "/livraison_etat");
    const available = instant(m.available_at, "/available_at");
    const expires = instant(m.expires_at, "/expires_at");
    if (expires <= available) fail("FORMAT_INVALIDE", "/expires_at", "Expiration antérieure à la disponibilité.");
    array(m.fichiers, "/fichiers");
    if (!m.fichiers.length) fail("FORMAT_INVALIDE", "/fichiers", "Liste vide.");
    const ids = new Set(), noms = new Set();
    m.fichiers.forEach((f, i) => {
      const path = "/fichiers/" + i;
      object(f, ["id","nom","type_mime","taille_octets","sha256"], [], path);
      str(f.id, path + "/id", idV2);
      str(f.nom, path + "/nom", /^[A-Za-z0-9][A-Za-z0-9._ -]*$/, 1, 200);
      if (f.nom === "." || f.nom === "..") fail("FORMAT_INVALIDE", path + "/nom", "Nom interdit.");
      str(f.type_mime, path + "/type_mime", null, 1, 200);
      size(f.taille_octets, path + "/taille_octets");
      digest(f.sha256, path + "/sha256");
      if (ids.has(f.id) || noms.has(f.nom.toLowerCase()))
        fail("FORMAT_INVALIDE", path, "Identifiant ou nom en double.");
      ids.add(f.id); noms.add(f.nom.toLowerCase());
    });
  }
  function validateManifest(payload, opts) {
    try {
      const type = record(opts) ? opts.type : undefined;
      if (type !== "documentaire" && type !== "mission-a-v2")
        fail("TYPE_INCONNU", "options.type", "Type de manifeste requis et pris en charge.");
      if (type === "documentaire") documentaire(payload);
      else missionA(payload);
      return {ok: true, normalized: JSON.parse(JSON.stringify(payload)), errors: []};
    } catch (e) {
      if (!(e instanceof Invalid)) throw e;
      return {ok: false, normalized: null, errors: [{code: e.code, path: e.path, message: e.message}]};
    }
  }
  const api = {validateManifest};
  if (typeof module !== "undefined" && module.exports) module.exports = api;
  else root.CoordValidator = api;
})(globalThis);
