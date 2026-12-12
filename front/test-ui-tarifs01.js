"use strict";
/* COORD front — recette M-COORD-TARIFS-01 (SPEC-TARIFS-01 v0.2,
 * pilote 03/12/2026) : badge prix indicatif sur les cartes IA des
 * sélecteurs. Vérifie :
 *  - badge prix du compte prioritaire (mixte), format "E / S $/M" ;
 *  - badge prix marché quand le compte n'a pas de prix ;
 *  - aria-label et infobulle (indicatif, hors voûte, date) ;
 *  - disponible:false = PAS de badge, sélection jamais bloquée ;
 *  - /api/tarifs en erreur = aucun badge, écran intact ;
 *  - badges aussi sur la page Analyse de document (?type=document).
 * Usage : node test-ui-tarifs01.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
global.history = { pushState: function () {}, replaceState: function () {} };

let appels = [];
let reponses = {};
global.window.fetch = async function (chemin, opts) {
  appels.push({ chemin: chemin, corps: opts && opts.body ? JSON.parse(opts.body) : null });
  const r = reponses[chemin] || reponses["*"] || { statut: 200, corps: {} };
  const texte = JSON.stringify(r.corps);
  return { status: r.statut, ok: r.statut === 200, text: async function () { return texte; } };
};

const html = fs.readFileSync(path.join(racine, "index.html"), "utf8");
const motifScript = /<script(?:\s+src="([^"]+)")?[^>]*>([\s\S]*?)<\/script>/g;
let m;
while ((m = motifScript.exec(html)) !== null) {
  if (m[1]) { const fichier = m[1].split("?")[0];
    (0, eval)(fs.readFileSync(path.join(racine, fichier), "utf8")); }
  else if (m[2] && m[2].indexOf("Coord.demarrer") === -1 && m[2].trim() !== "") { (0, eval)(m[2]); }
}

function vider(n) { n.children.length = 0; }
function texteComplet(n) {
  let s = n.textContent || "";
  if (n.text !== undefined) { s += n.text; }
  (n.children || []).forEach(function (c) { s += " " + texteComplet(c); });
  return s;
}
function chercher(n, predicat) {
  if (predicat(n)) { return n; }
  for (let i = 0; i < (n.children || []).length; i++) {
    const r = chercher(n.children[i], predicat);
    if (r) { return r; }
  }
  return null;
}
function tous(n, predicat, acc) {
  acc = acc || [];
  if (predicat(n)) { acc.push(n); }
  (n.children || []).forEach(function (c) { tous(c, predicat, acc); });
  return acc;
}
function parId(id) { return function (n) { return (n.attrs && n.attrs.id === id) || n.id === id; }; }
function aClasse(n, classe) {
  return (n.className || "").indexOf(classe) !== -1 ||
    (n.classList && n.classList.contains(classe));
}
async function attendre() { return new Promise(function (r) { setTimeout(r, 0); }); }

let echecs = [];
let compteur = 0;
function verifie(nom, cond) {
  compteur++;
  if (!cond) { echecs.push(nom); console.error("ECHEC : " + nom); }
  else { console.log("ok " + compteur + " - " + nom); }
}

const T = global.Coord.t;

(async function () {
  const consoleOK = { statut: 200, corps: { fournisseurs: [
    { fournisseur: "mistral", nom: "Mistral", type: "raisonnement", active: true, etat: "OK", ping_ms: 100 },
    { fournisseur: "openai", nom: "OpenAI", type: "raisonnement", active: true, etat: "OK", ping_ms: 200 }
  ] } };
  const tarifsOK = { statut: 200, corps: {
    etat_marche: "ok",
    maj_marche: "2026-12-03T20:00:00Z",
    tarifs: {
      openai: { entree_marche: 0.15, sortie_marche: 0.6, entree_compte: 0.2, sortie_compte: 0.7, source: "mixte", disponible: true },
      mistral: { entree_marche: 0.1, sortie_marche: 0.3, entree_compte: null, sortie_compte: null, source: "marche", disponible: true }
    } } };

  reponses = {
    "/api/auth/google/etat": { statut: 200, corps: { activer: false } },
    "/api/auth/github/etat": { statut: 200, corps: { activer: false } },
    "/api/console/etat": consoleOK,
    "/api/tarifs": tarifsOK,
    "*": { statut: 200, corps: {} }
  };

  /* ---- Série A : ?type=chat, badges présents et justes ---- */
  global.window.location.search = "?type=bar";
  const c = global.document.getElementById("contenu");
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();

  const badges = tous(c, function (n) { return aClasse(n, "badge-tarif"); });
  verifie("A1 deux badges (participants du bar)", badges.length === 2);
  const textes = badges.map(function (b) { return b.textContent; });
  verifie("A2 prix compte prioritaire openai (0.2 / 0.7 $/M)",
    textes.indexOf("0.2 / 0.7 $/M") !== -1);
  verifie("A3 prix marché mistral (0.1 / 0.3 $/M)",
    textes.indexOf("0.1 / 0.3 $/M") !== -1);
  const badgeOpenai = chercher(c, function (n) { return aClasse(n, "badge-tarif") && (n.textContent || "").indexOf("0.2") !== -1; });
  verifie("A4 aria-label = clé i18n tarifs.badgeAria",
    badgeOpenai !== null && badgeOpenai.attrs["aria-label"] === T("tarifs.badgeAria", { entree: "0.2", sortie: "0.7" }));
  verifie("A5 infobulle indicatif + date",
    badgeOpenai !== null && (badgeOpenai.attrs["title"] || "").indexOf(T("tarifs.indicatif")) !== -1 &&
    (badgeOpenai.attrs["title"] || "").indexOf("2026-12-03") !== -1);

  /* ---- Série B : disponible:false = pas de badge, jamais bloqué ---- */
  reponses["/api/tarifs"] = { statut: 200, corps: {
    etat_marche: "ok", maj_marche: "2026-12-03T20:00:00Z",
    tarifs: { openai: { entree_marche: null, sortie_marche: null, entree_compte: null, sortie_compte: null, source: null, disponible: false } } } };
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  verifie("B1 disponible:false = aucun badge",
    tous(c, function (n) { return aClasse(n, "badge-tarif"); }).length === 0);
  verifie("B2 sélection IA intacte (case participant openai)",
    chercher(c, parId("creer-part-openai")) !== null);

  /* ---- Série C : /api/tarifs en erreur = aucun badge, écran intact ---- */
  reponses["/api/tarifs"] = { statut: 500, corps: {} };
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  verifie("C1 API en erreur = aucun badge",
    tous(c, function (n) { return aClasse(n, "badge-tarif"); }).length === 0);
  verifie("C2 API tarifs en erreur : aucune case (fail-closed, liste issue des tarifs)",
    chercher(c, parId("creer-part-openai")) === null);
  verifie("C3 erreur explicite affichée (fail-closed)",
    texteComplet(c).indexOf(T("creation.consoleIndisponible")) !== -1);

  /* ---- Série D : page Analyse de document (?type=document) ---- */
  reponses["/api/tarifs"] = tarifsOK;
  global.window.location.search = "?type=document";
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  const badgesDoc = tous(c, function (n) { return aClasse(n, "badge-tarif"); });
  verifie("D1 badges sur les cartes document (2 IA)", badgesDoc.length === 2);
  verifie("D2 checkbox IA openai toujours présente",
    chercher(c, parId("creer-ia-openai")) !== null);

  /* ---- Série E : i18n 5 langues (clés présentes, parité) ---- */
  ["fr", "en", "de", "es", "zh"].forEach(function (l) {
    verifie("E " + l + " : 3 clés tarifs présentes",
      global.CoordLangues[l] &&
      global.CoordLangues[l]["tarifs.badgeAria"] !== undefined &&
      global.CoordLangues[l]["tarifs.indicatif"] !== undefined &&
      global.CoordLangues[l]["tarifs.maj"] !== undefined);
  });

  if (echecs.length > 0) {
    console.error("RECAP ECHECS : " + echecs.join(", "));
    process.exit(1);
  }
  console.log("TARIFS-01 : " + compteur + " vérifications PASS");
})().catch(function (e) { console.error(e); process.exit(1); });

