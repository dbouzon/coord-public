"use strict";
/* COORD front — recette du bandeau M-COORD-BANDEAU-01 (2 écrans
 * publics : Bar des IA — démo, Missions & outils). Vérifie : contenu
 * i18n, cartes outils non cliquables « à venir », navigation vers
 * /creation, aucune requête API. Usage : node test-ui-bandeau.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
global.history = {
  pushState: function (e, t, chemin) { dernierPush = chemin; },
  replaceState: function () {}
};
let dernierPush = null;

/* ---- faux fetch : tout appel API est un échec de recette --------- */
let appels = [];
global.window.fetch = async function (chemin) {
  appels.push(chemin);
  return { status: 404, ok: false, text: async function () { return "{}"; } };
};

/* ---- chargement des scripts dans l'ordre de index.html ------------ */
const html = fs.readFileSync(path.join(racine, "index.html"), "utf8");
const motifScript = /<script(?:\s+src="([^"]+)")?[^>]*>([\s\S]*?)<\/script>/g;
let m;
while ((m = motifScript.exec(html)) !== null) {
  if (m[1]) {
    const fichier = m[1].split("?")[0];
    (0, eval)(fs.readFileSync(path.join(racine, fichier), "utf8"));
  } else if (m[2] && m[2].indexOf("Coord.demarrer") === -1 && m[2].trim() !== "") {
    (0, eval)(m[2]);
  }
}

/* ---- outils d'exploration du mini-DOM ----------------------------- */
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

function chercherTous(n, predicat) {
  let t = predicat(n) ? [n] : [];
  (n.children || []).forEach(function (c) { t = t.concat(chercherTous(c, predicat)); });
  return t;
}

function compter(n, predicat) {
  let t = predicat(n) ? 1 : 0;
  (n.children || []).forEach(function (c) { t += compter(c, predicat); });
  return t;
}

function clic(b) { (b.listeners.click || []).forEach(function (f) { f(); }); }

let echecs = [];
let compteur = 0;
function verifie(nom, cond) {
  compteur++;
  if (!cond) { echecs.push(nom); console.error("ECHEC : " + nom); }
  else { console.log("ok " + compteur + " - " + nom); }
}

const T = global.Coord.t;

(async function () {
  const c = global.document.getElementById("contenu");

  /* B1 : page Bar des IA — démo : titre, texte, bouton vers /creation. */
  appels = [];
  vider(c);
  await global.Coord.ecrans.bar(c);
  verifie("B1 bar : titre i18n affiché", texteComplet(c).indexOf(T("bar.demoTitre")) !== -1);
  verifie("B2 bar : texte i18n affiché", texteComplet(c).indexOf(T("bar.demoTexte")) !== -1);
  const bCreer = chercher(c, function (n) { return n.tagName === "button"; });
  verifie("B3 bar : bouton Créer présent", !!bCreer && bCreer.textContent === T("bar.demoCreer"));
  verifie("B5 bar : aucune requête API au rendu", appels.length === 0);
  clic(bCreer);
  verifie("B4 bar : clic Créer → navigation /creation?type=bar", dernierPush === "/creation?type=bar");

  /* B6 : page outils : 4 cartes, badge à venir, non cliquables. */
  appels = [];
  vider(c);
  await global.Coord.ecrans.outils(c);
  verifie("B6 outils : titre i18n affiché", texteComplet(c).indexOf(T("outils.titre")) !== -1);
  verifie("B7 outils : les 4 outils présents",
    texteComplet(c).indexOf("Google Drive") !== -1 &&
    texteComplet(c).indexOf("GitHub") !== -1 &&
    texteComplet(c).indexOf("Linear") !== -1 &&
    texteComplet(c).indexOf("Jira") !== -1);
  verifie("B8 outils : 3 badges « à venir » (non connectés)",
    compter(c, function (n) {
      return (n.textContent || "") === T("outils.aVenir") &&
        String(n.className || "").indexOf("badge") !== -1;
    }) === 3);
  verifie("B8b outils : 1 badge Connecté (carte GitHub)",
    compter(c, function (n) {
      return (n.textContent || "") === T("outils.connecte") &&
        String(n.className || "").indexOf("badge") !== -1;
    }) === 1);
  verifie("B9 outils : exactement 1 bouton (Ouvrir, carte GitHub)",
    compter(c, function (n) { return n.tagName === "button"; }) === 1 &&
    !!chercher(c, function (n) {
      return n.tagName === "button" && (n.textContent || "") === T("outils.ouvrir");
    }));
  verifie("B10 outils : 3 cartes aria-disabled (les non connectées)",
    compter(c, function (n) {
      return n.attrs && n.attrs["aria-disabled"] === "true";
    }) === 3);
  verifie("B11 outils : aucune requête API", appels.length === 0);
  verifie("B14 outils : 4 logos img data URI SVG",
    compter(c, function (n) {
      return n.tagName === "img" && String(n.attrs && n.attrs.src || n.src || "").
        indexOf("data:image/svg+xml;base64,") === 0;
    }) === 4);
  /* B16/B17 (M-COORD-BANDEAU-03) : ordre et couleurs AVANT le clic
   * de B15 (le routeur vidéderait le contenu après navigation). */
  var ordreCartes = [];
  (function collecter(n) {
    if (n.tagName === "h2") { ordreCartes.push(n.textContent || ""); }
    (n.children || []).forEach(collecter);
  })(c);
  verifie("B16 outils : ordre GitHub, Linear, Jira, Google Drive",
    ordreCartes.length === 4 &&
    ordreCartes[0] === T("outils.github") &&
    ordreCartes[1] === T("outils.linear") &&
    ordreCartes[2] === T("outils.jira") &&
    ordreCartes[3] === T("outils.googleDrive"));
  var gris = 0, couleurs = 0;
  chercherTous(c, function (n) { return n.tagName === "img"; }).forEach(function (img) {
    const src = String((img.attrs && img.attrs.src) || img.src || "");
    if (src.indexOf("data:image/svg+xml;base64,") !== 0) { return; }
    const svg = Buffer.from(src.slice("data:image/svg+xml;base64,".length), "base64").toString("utf8");
    if (svg.indexOf("#444") !== -1) { gris++; }
    ["#181717", "#4285F4", "#34A853", "#FBBC04", "#5E6AD2", "#2684FF"].forEach(function (coul) {
      if (svg.indexOf(coul) !== -1) { couleurs++; }
    });
  });
  verifie("B17 outils : aucun logo gris, 6 couleurs de marque présentes",
    gris === 0 && couleurs === 6);
  dernierPush = null;
  clic(chercher(c, function (n) {
    return n.tagName === "button" && (n.textContent || "") === T("outils.ouvrir");
  }));
  verifie("B15 outils : clic Ouvrir → navigation /github",
    dernierPush === "/github");

  /* B12 : les boutons du bandeau existent dans index.html. */
  const btnDemo = html.indexOf("btn-demo") !== -1;
  const btnMissions = html.indexOf("btn-missions") !== -1;
  const scriptsBar = html.indexOf("js/ecrans/bar.js") !== -1;
  const scriptsOutils = html.indexOf("js/ecrans/outils.js") !== -1;
  verifie("B12 bandeau : btn-demo, btn-missions et les 2 scripts déclarés",
    btnDemo && btnMissions && scriptsBar && scriptsOutils);
  verifie("B13 bandeau : Démo à gauche de Missions",
    html.indexOf("btn-demo") < html.indexOf("btn-missions"));

  console.log("");
  if (echecs.length === 0) {
    console.log("BANDEAU_UI_OK (" + compteur + " verifications)");
  } else {
    console.error("BANDEAU_UI_ECHECS : " + echecs.join(", "));
    process.exit(1);
  }
})().catch(function (e) {
  console.error("BANDEAU_UI_ECHECS : " + (e && e.stack ? e.stack : String(e)));
  process.exit(1);
});
