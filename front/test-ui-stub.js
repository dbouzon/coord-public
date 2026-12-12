"use strict";
/* COORD front — mini-DOM d'exécution (mission M-COORD-UI-01, incident
 * recette mobile). Le harnais test-ui.py vérifiait la syntaxe et la
 * parité des tables mais n'EXÉCUTAIT jamais le JavaScript : le défaut
 * « ReferenceError: CoordLangues is not defined » (aucun fichier ne
 * déclarait la variable avant les js/langues/*.js) a tenu de la v1 à
 * la v3 sans être vu, figeant le navigateur sur « Chargement… ».
 * Ce module fournit juste assez de DOM pour exécuter app.js et les
 * écrans hors navigateur ; il ne remplace pas la recette réelle. */

function noeud(tag) {
  const n = {
    tagName: tag, children: [], className: "", value: "",
    attrs: {}, listeners: {}, style: {},
    get childNodes() { return this.children; },
    /* selectedOptions : le mini-DOM ne gère pas la présélection ;
     * le harnais M-COORD-CREATION-03 déclenche des changements de
     * <select> dont le gestionnaire lit selectedOptions[0]. */
    get selectedOptions() {
      return this.children.filter(function (c) { return c.tagName === "option" && c.value === this.value; }, this);
    },
    appendChild: function (c) { this.children.push(c); return c; },
    setAttribute: function (k, v) { this.attrs[k] = v; },
    getAttribute: function (k) { return this.attrs[k]; },
    addEventListener: function (t, f) {
      (this.listeners[t] = this.listeners[t] || []).push(f);
    },
    classList: {
      _s: [],
      add: function (c) { if (this._s.indexOf(c) === -1) { this._s.push(c); } },
      remove: function (c) { this._s = this._s.filter(function (x) { return x !== c; }); },
      toggle: function (c) { this.contains(c) ? this.remove(c) : this.add(c); },
      contains: function (c) { return this._s.indexOf(c) !== -1; }
    },
    insertBefore: function (n) { this.children.unshift(n); },
    querySelector: function () { return null; },
    querySelectorAll: function () { return []; },
    contains: function () { return false; },
    removeAttribute: function () {}
  };
  /* textContent fidèle au DOM : toute AFFECTATION supprime les
   * enfants (le harnais M-COORD-CREATION-03 vide des zones par
   * element.textContent = "" ; le mini-DOM historique conservait
   * les enfants, contrairement au navigateur). */
  let _texte = "";
  Object.defineProperty(n, "textContent", {
    get: function () { return _texte; },
    set: function (v) { _texte = String(v); n.children.length = 0; },
    configurable: true, enumerable: true
  });
  return n;
}

const parId = {};

global.document = {
  title: "",
  documentElement: noeud("html"),
  getElementById: function (id) {
    if (!parId[id]) { parId[id] = noeud("div"); }
    return parId[id];
  },
  createElement: function (tag) { return noeud(tag); },
  createTextNode: function (t) { return { text: t }; },
  querySelector: function () { return null; },
  querySelectorAll: function () { return []; },
  addEventListener: function () {},
  cookie: ""
};

global.window = global;
global.window.location = { hash: process.env.COORD_HASH || "#/accueil", reload: function () {} };
/* M-COORD-USERS-01 : History API minimale pour coord-seo.js (qui
 * intercepte history.pushState) et le routeur app.js (replaceState,
 * pushState). Le mini-DOM ne simule pas la navigation reelle. */
global.history = {
  state: {},
  length: 1,
  pushState: function () { global.history.state = arguments[0] || {}; global.history.length += 1; },
  replaceState: function () { global.history.state = arguments[0] || {}; },
  back: function () {},
  forward: function () {},
  go: function () {}
};
global.window.history = global.history;
/* node ≥ 21 expose navigator en propriété sans setter : passer par
 * defineProperty pour le stub. */
Object.defineProperty(global, "navigator", {
  value: { languages: ["fr"] }, configurable: true, writable: true
});
global.window.navigator = global.navigator;
global.window.localStorage = {
  _m: {},
  getItem: function (k) { return global.window.localStorage._m[k] || null; },
  setItem: function (k, v) { global.window.localStorage._m[k] = String(v); }
};
global.window.addEventListener = function () {};
global.window.confirm = function () { return true; };
global.window.prompt = function () { return "motif de test"; };
global.navigator = global.window.navigator;

/* Moteur démo simulé : réponses minimales du gateway pour un parcours
 * connecté (session demo, une mission DIALOGUE). */
global.window.fetch = async function (chemin) {
  let objet = null;
  let texte = "";
  const repondre = function (o) { objet = o; texte = JSON.stringify(o); };
  if (chemin === "/api/session") { repondre({ compte: "demo", demo: true, dossier_drive: "" }); }
  else if (chemin === "/api/comptes") { repondre({ comptes: ["demo"] }); }
  else if (chemin === "/api/projets") { repondre({ projets: ["mission-essai"] }); }
  else if (chemin === "/api/projets/mission-essai") {
    repondre({
      id: "mission-essai", etat: "DIALOGUE", version: 1,
      cadrage: { dossier_entree: "entree", dossier_sortie: "rendu" }
    });
  } else if (chemin.indexOf("/journal") !== -1) {
    texte = JSON.stringify({ type: "TOUR_CLIENT", entree: "essai" }) + "\n";
  } else if (chemin === "/api/drive/verifier") {
    repondre({ entree: { ok: true }, sortie: { ok: true } });
  } else { repondre({}); }
  return {
    status: 200,
    ok: true,
    text: async function () { return texte; },
    json: async function () { return objet; }
  };
};

module.exports = {
  contenu: function () { return global.document.getElementById("contenu"); },
  langues: function () { return global.window.CoordLangues || {}; }
};
