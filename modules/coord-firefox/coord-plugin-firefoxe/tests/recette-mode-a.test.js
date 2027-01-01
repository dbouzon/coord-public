// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only
// Recette du mode A (issue #250 §6) en simulation Node — la recette Firefox réelle reste à exécuter sur poste réel.
const test = require("node:test");
const assert = require("node:assert/strict");
const d = require("../documents.js");
const H = "a".repeat(64), H2 = "b".repeat(64);
function manifestAvecDeuxPieces() {
  const m = d.newManifest("administratif");
  const p1 = d.newPieceId(), p2 = d.newPieceId();
  d.addPiece(m, {id: p1, taille_octets: 10, sha256: H, role: "source_primaire"});
  d.addPiece(m, {id: p2, taille_octets: 10, sha256: H, role: "source_secondaire"});
  return {m, p1, p2};
}
test("1. dépôts distincts acceptés, identical refuse (in/ out/ séparés)", () => {
  assert.equal(d.checkSeparation("/mnt/entree", "/mnt/sortie"), true);
  assert.throws(() => d.checkSeparation("/mnt/mix", "/mnt/mix"));
});
test("2. double export même nom : nom stable, unicité déléguée au navigateur", () => {
  const n1 = d.exportName("m-1", "0", "20261223-221403", "analyse");
  const n2 = d.exportName("m-1", "0", "20261223-221403", "analyse");
  assert.equal(n1, n2);
  assert.match(n1, /^m-1_r0_20261223-221403_analyse\.md$/);
});
test("3+5. perte d'accès ou source modifiée après le manifeste : aucune correspondance, export bloqué", () => {
  const {m} = manifestAvecDeuxPieces();
  assert.throws(() => d.matchPieceBySizeHash(m.pieces, 10, H), /ambigu/);
  assert.equal(d.matchPieceBySizeHash([{id: "x", taille_octets: 10, sha256: H}], 10, H), "x");
  assert.equal(d.matchPieceBySizeHash([{id: "x", taille_octets: 10, sha256: H}], 10, H2), null);
  assert.equal(d.matchPieceBySizeHash([{id: "x", taille_octets: 10, sha256: H}], 11, H), null);
});
test("4. états d'export (DownloadDelta Firefox state.current/error.current + formes legacy)", () => {
  assert.equal(d.exportState({state: {current: "complete", previous: "in_progress"}}), "SUCCES");
  assert.equal(d.exportState({state: "complete"}), "SUCCES");
  assert.equal(d.exportState({state: {current: "interrupted"}, error: {current: "USER_CANCELED"}}), "ANNULE");
  assert.equal(d.exportState({state: {current: "interrupted"}, error: {current: "FILE_FAILED"}}), "ERREUR");
  assert.equal(d.exportState({state: "interrupted", error: "FILE_ACCESS_DENIED"}), "ERREUR");
  assert.equal(d.exportState({state: {current: "in_progress"}}), "INDISPONIBLE");
  assert.equal(d.exportState({state: "interrupted", error: "USER_CANCELED"}), "ANNULE");
  assert.equal(d.exportState({state: {current: "interrupted"}}), "ANNULE");
  assert.equal(d.exportState({state: {current: "interrupted"}, error: {current: null}}), "ANNULE");
  assert.throws(() => d.exportState(null));
});
test("baseName refuse les chemins absolus et garde le nom relatif", () => {
  assert.equal(d.baseName("/home/user/Téléchargements/mission_r0_20261223-221403_analyse.md"), "mission_r0_20261223-221403_analyse.md");
  assert.equal(d.baseName("C:\\Users\\x\\a.md"), "a.md");
  assert.equal(d.baseName("a.md"), "a.md");
  for (const x of ["/", "..", ".", "", "/a/.."]) assert.throws(() => d.baseName(x));
});
test("6. renommage : id stable si taille+empreinte non ambiguë ; homonymes = id distincts", () => {
  const {m, p1, p2} = manifestAvecDeuxPieces();
  assert.notEqual(p1, p2);
  assert.equal(d.matchPieceBySizeHash([{id: p1, taille_octets: 10, sha256: H}], 10, H), p1);
  assert.throws(() => d.matchPieceBySizeHash(m.pieces, 10, H), /ambigu/);
});
test("7. aucun chemin ni nom de fichier dans le manifeste sérialisé", () => {
  const {m} = manifestAvecDeuxPieces();
  const json = JSON.stringify(m);
  assert.ok(!json.includes("/mnt/") && !json.includes(".pdf") && !json.includes("rapport"));
});
test("8. plafonds 512 Kio / 1 Mio et un seul envoi par révision", () => {
  assert.equal(d.checkPlafonds(512 * 1024, 1024 * 1024), true);
  assert.throws(() => d.checkPlafonds(512 * 1024 + 1, 0));
  assert.throws(() => d.checkPlafonds(0, 1024 * 1024 + 1));
  const sent = new Set();
  assert.equal(d.canSendRevision(sent, 0), true);
  sent.add(0);
  assert.throws(() => d.canSendRevision(sent, 0), /seul envoi/);
  assert.equal(d.canSendRevision(sent, 1), true);
});
test("9. extrait vérifié, pièce sans extrait non déclarée analysée", () => {
  const {m, p1, p2} = manifestAvecDeuxPieces();
  d.addExtrait(m, {piece_id: p1, source_sha256: H, extrait_sha256: d.extraitSha256("texte extrait"), methode: "copie manuelle", producteur: "humain", texte: "texte extrait"});
  assert.equal(d.isAnalysee(m, p1), true);
  assert.equal(d.isAnalysee(m, p2), false);
  assert.throws(() => d.addExtrait(m, {piece_id: p1, source_sha256: H, extrait_sha256: H2, methode: "m", producteur: "p", texte: "texte extrait"}));
});
