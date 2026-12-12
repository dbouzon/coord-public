"use strict";
/* COORD front — recette M-COORD-DEMO-07 (pilote 03/12/2026) : page de
 * création dédiée au mode bar (?type=bar, entrée de la démo
 * « Chat inter et multi-IA »). Vérifie :
 *  - titre « Chat inter & multi IA » ;
 *  - bloc « Type de mission » masqué ;
 *  - module « Sources à débattre » absent ;
 *  - aides binôme et « Cadrage gratuit » absentes ;
 *  - bloc « Taille du livrable » masqué ;
 *  - bouton « Démarrer la discussion » ;
 *  - champ « Nom du thème » (16 caractères) présent et création
 *    bar fonctionnelle sans sources.
 * Usage : node test-ui-demo-bar.js [dossier-du-front] */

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
function parId(id) { return function (n) { return (n.attrs && n.attrs.id === id) || n.id === id; }; }
function parLibelle(lib) { return function (n) { return n.tagName === "button" && texteComplet(n).indexOf(lib) !== -1; }; }
function aClasse(n, classe) {
  return (n.className || "").indexOf(classe) !== -1 ||
    (n.classList && n.classList.contains(classe));
}
function clic(b) { (b.listeners.click || []).forEach(function (f) { f(); }); }
function cocher(b, v) { b.checked = v; (b.listeners.change || []).forEach(function (f) { f(); }); }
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
  /* État serveur nominal : console avec 3 raisonnements actifs. */
  reponses = {
    "/api/auth/google/etat": { statut: 200, corps: { activer: false } },
    "/api/auth/github/etat": { statut: 200, corps: { activer: false } },
    "/api/tarifs": { statut: 200, corps: { tarifs: {
      mistral: { entree_marche: 0.1, sortie_marche: 0.3, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      openai: { entree_marche: 0.15, sortie_marche: 0.6, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      anthropic: { entree_marche: 0.2, sortie_marche: 0.8, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
    } } },
    "/api/console/etat": { statut: 200, corps: { fournisseurs: [
      { fournisseur: "mistral", nom: "Mistral", type: "raisonnement", active: true, etat: "OK" },
      { fournisseur: "openai", nom: "OpenAI", type: "raisonnement", active: true, etat: "OK" },
      { fournisseur: "anthropic", nom: "Anthropic", type: "raisonnement", active: true, etat: "OK" }
    ] } },
    "/api/projets": { statut: 201, corps: { id: "theme", etat: "INTENTION" } },
    "*": { statut: 200, corps: {} }
  };

  /* Arrivée sur /creation?type=bar. */
  global.window.location.search = "?type=bar";
  const c = global.document.getElementById("contenu");
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();

  verifie("D1 titre « Chat inter & multi IA »",
    texteComplet(c).indexOf(T("creation.titreBar")) !== -1 &&
    T("creation.titreBar") === "Chat inter & multi IA");
  verifie("D2 pas de titre « Nouvelle mission »",
    texteComplet(c).indexOf(T("creation.titre")) === -1);

  function contient(n, predicat) {
    if (predicat(n)) { return true; }
    return (n.children || []).some(function (k) { return contient(k, predicat); });
  }
  const estRadioType = function (x) {
    return x.tagName === "input" && x.type === "radio" && x.name === "creer-type";
  };
  const blocType = chercher(c, function (n) {
    return aClasse(n, "cache") && contient(n, estRadioType);
  });
  verifie("D3 ancien bloc Type de mission ABSENT", blocType === null);

  verifie("D4 champ sources ABSENT", chercher(c, parId("creer-sources")) === null);
  verifie("D5 aide binôme absente", texteComplet(c).indexOf(T("creation.rolesAide")) === -1);
  verifie("D6 aide statut absente", texteComplet(c).indexOf(T("creation.nonActifAide")) === -1);
  verifie("D7 « Cadrage gratuit » absent", texteComplet(c).indexOf(T("creation.cadrageGratuit")) === -1);

  const champNiveau = chercher(c, parId("creer-niveau"));
  const blocTaille = champNiveau !== null ? chercher(c, function (n) {
    return aClasse(n, "cache") && contient(n, function (x) { return x === champNiveau; });
  }) : null;
  verifie("D8 ancien bloc Taille du livrable ABSENT", blocTaille === null);

  const boutonBar = chercher(c, parLibelle(T("creation.demarrerBar")));
  verifie("D9 bouton « Démarrer la discussion »", boutonBar !== null);
  verifie("D10 pas de bouton « Commencer le cadrage gratuit »",
    chercher(c, parLibelle(T("creation.commencer"))) === null);

  const champNomReel = chercher(c, parId("creer-nom"));
  verifie("D11 champ « Nom du thème » ABSENT (auto-généré serveur, pilote 04/12)",
    champNomReel === null &&
    texteComplet(c).indexOf(T("creation.nomBar")) === -1);
  verifie("D12 thème de discussion présent",
    chercher(c, parId("creer-theme")) !== null);
  verifie("D13 participants présents",
    chercher(c, parId("creer-participants")) !== null);
  verifie("D14 champ plafond retire (parametre back-end, pilote 04/12)",
    chercher(c, parId("creer-plafond")) === null);

  /* Création complète sans sources : POST /api/projets type bar. */
  appels = [];
  /* Pilote 04/12 : plus de nom saisi, le serveur le génère. */
  chercher(c, parId("creer-theme")).value = "Un thème libre.";
  const cases = (function marcher2(x, acc) {
    if (x.tagName === "input" && x.type === "checkbox" && x.id &&
        x.id.indexOf("creer-part-") === 0) { acc.push(x); }
    (x.children || []).forEach(function (k) { marcher2(k, acc); });
    return acc;
  })(c, []);
  verifie("D15 trois participants proposés", cases.length === 3);
  cocher(cases[0], true); cocher(cases[1], true); cocher(cases[2], true);
  clic(boutonBar);
  await attendre();
  const soumis = appels.filter(function (a) { return a.chemin === "/api/projets"; });
  verifie("D16 une soumission bar", soumis.length === 1);
  const corps = (soumis[0] || {}).corps || {};
  verifie("D17 corps type bar, 3 participants, sans sources, sans id (auto)",
    corps.type === "bar" && (corps.participants || []).length === 3 &&
    (!corps.sources || corps.sources.length === 0) &&
    corps.plafond === 12 && !corps.id);

  if (echecs.length > 0) {
    console.error("DEMO_BAR_UI_ECHECS : " + echecs.join(", "));
    process.exit(1);
  }
  console.log("DEMO_BAR_UI_OK (" + compteur + " vérifications)");
  process.exit(0);
})().catch(function (e) { console.error(e); process.exit(1); });
