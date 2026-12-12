"use strict";
/* COORD front — recette M-COORD-CREATION-04 (pilote 04/12/2026) :
 * l'ancienne page générique /creation est DÉBRANCHÉE — seules
 * subsistent les deux pages dédiées. Vérifie :
 *  - /creation sans type redirige vers la page document (replaceState)
 *    et rend « Analyse de document multi IA » ;
 *  - ?type=codage ou ?type=chat (anciens types) → page document ;
 *  - AUCUN sélecteur de type, champ sujet, taille de livrable,
 *    dossiers entrée/sortie, ni appel Drive/GitHub de source ;
 *  - ?type=bar rend la page « Chat inter & multi IA ».
 * Usage : node test-ui-creation03.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
let remplacements = [];
global.history = { pushState: function () {}, replaceState: function (e, t, u) { remplacements.push(u); } };

let appels = [];
let reponses = {};
global.window.fetch = async function (chemin, opts) {
  appels.push({ chemin: chemin });
  const r = reponses[chemin] || reponses["*"] || { statut: 200, corps: {} };
  return { status: r.statut, ok: r.statut === 200, text: async function () { return JSON.stringify(r.corps); } };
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
function contient(n, predicat) {
  if (predicat(n)) { return true; }
  return (n.children || []).some(function (k) { return contient(k, predicat); });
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
  reponses = {
    "/api/console/etat": { statut: 200, corps: { fournisseurs: [
      { fournisseur: "mistral", nom: "Mistral", type: "raisonnement", active: true, etat: "OK", ping_ms: 40 },
      { fournisseur: "openai", nom: "OpenAI", type: "raisonnement", active: true, etat: "OK", ping_ms: 60 },
      { fournisseur: "zai", nom: "Zai", type: "raisonnement", active: false, etat: "OK" }
    ] } },
    "*": { statut: 200, corps: {} }
  };

  const c = global.document.getElementById("contenu");

  /* C1 : /creation SANS type → page document (redirection). */
  global.window.location.search = "";
  remplacements = [];
  appels = [];
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  verifie("C1 /creation sans type → page « Analyse de document multi IA »",
    texteComplet(c).indexOf(T("creation.titreDoc")) !== -1);
  verifie("C1 redirection replaceState vers /creation?type=document",
    remplacements.indexOf("/creation?type=document") !== -1);

  /* C2 : ancien type chat → page document. */
  global.window.location.search = "?type=chat";
  remplacements = [];
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  verifie("C2 ?type=chat (débranché) → page document",
    texteComplet(c).indexOf(T("creation.titreDoc")) !== -1);

  /* C3 : ancien type codage → page document. */
  global.window.location.search = "?type=codage";
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  verifie("C3 ?type=codage (débranché) → page document",
    texteComplet(c).indexOf(T("creation.titreDoc")) !== -1);

  /* C4 : restes de l'ancienne page TOUS absents, aucun appel source. */
  appels = [];
  verifie("C4 aucun sélecteur de type",
    !contient(c, function (n) { return n.tagName === "input" && n.type === "radio" && n.name === "creer-type"; }));
  verifie("C4 champ sujet absent", chercher(c, parId("creer-sujet")) === null);
  verifie("C4 bloc taille du livrable absent", chercher(c, parId("creer-niveau")) === null);
  verifie("C4 dossier entrée absent", chercher(c, parId("creer-entree")) === null);
  verifie("C4 dossier sortie absente", chercher(c, parId("creer-sortie")) === null);
  verifie("C4 aucun appel Drive/GitHub de source",
    !appels.some(function (a) {
      return a.chemin.indexOf("/api/drive/") !== -1 ||
        a.chemin.indexOf("/api/github/structure") !== -1 ||
        a.chemin.indexOf("/api/missions/repertoire") !== -1;
    }));

  /* C5 : ?type=bar → page « Chat inter & multi IA ». */
  global.window.location.search = "?type=bar";
  remplacements = [];
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  verifie("C5 ?type=bar → page « Chat inter & multi IA »",
    texteComplet(c).indexOf(T("creation.titreBar")) !== -1);
  verifie("C5 pas de redirection en type bar", remplacements.length === 0);
  verifie("C5 champ thème du bar présent", chercher(c, parId("creer-theme")) !== null);
  verifie("C5 participants du bar présents", chercher(c, parId("creer-participants")) !== null);

  if (echecs.length > 0) {
    console.error("CREATION04_UI_ECHECS : " + echecs.join(", "));
    process.exit(1);
  }
  console.log("CREATION04_UI_OK (" + compteur + " vérifications)");
  process.exit(0);
})().catch(function (e) {
  console.error("Erreur de recette : " + (e && e.stack ? e.stack : e));
  process.exit(1);
});
