"use strict";
/* COORD front — recette M-COORD-DEMO-12 (pilote 03/12/2026) : page
 * « Analyse de document multi IA » (?type=document). Vérifie :
 *  - titre « Analyse de document multi IA » ;
 *  - bloc « Type de mission » masqué ;
 *  - « Nom de l'analyse » : 16 caractères libres ;
 *  - champ « URL du document, ou du site html » (sujet masqué) ;
 *  - champ « Thème du débat » sous l'URL, requis (200 car. max) ;
 *  - les MÊMES connecteurs que la page chat : actifs uniquement,
 *    ordre Engine, cartes identiques au Bar des IA (logo + nom),
 *    aucune notion de contrôleur/rédacteur ;
 *  - soumission : exactement 2 IA, pdf_url + thème (intention)
 *    transmis, binôme = les 2 IA cochées, aucun appel Drive/GitHub.
 * Usage : node test-ui-demo-doc.js [dossier-du-front] */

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
function parLibelle(lib) { return function (n) { return n.tagName === "button" && texteComplet(n).indexOf(lib) !== -1; }; }
function aClasse(n, classe) {
  return (n.className || "").indexOf(classe) !== -1 ||
    (n.classList && n.classList.contains(classe));
}
function contient(n, predicat) {
  if (predicat(n)) { return true; }
  return (n.children || []).some(function (k) { return contient(k, predicat); });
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
  reponses = {
    "/api/auth/google/etat": { statut: 200, corps: { activer: true, drive_connecte: true } },
    "/api/auth/github/etat": { statut: 200, corps: { activer: true, github_connecte: true } },
    "/api/tarifs": { statut: 200, corps: { tarifs: {
      mistral: { entree_marche: 0.1, sortie_marche: 0.3, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      openai: { entree_marche: 0.15, sortie_marche: 0.6, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      anthropic: { entree_marche: 0.2, sortie_marche: 0.8, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      zai: { entree_marche: 0.3, sortie_marche: 1.0, entree_compte: null, sortie_compte: null, source: "marche", disponible: true } } } },
    "/api/console/etat": { statut: 200, corps: { fournisseurs: [
      { fournisseur: "mistral", nom: "Mistral", type: "raisonnement", active: true, etat: "OK", ping_ms: 40 },
      { fournisseur: "openai", nom: "OpenAI", type: "raisonnement", active: true, etat: "OK", ping_ms: 60 },
      { fournisseur: "anthropic", nom: "Anthropic", type: "raisonnement", active: true, etat: "OK", ping_ms: 80 },
      { fournisseur: "zai", nom: "Zai", type: "raisonnement", active: false, etat: "OK" }
    ] } },
    "/api/projets": { statut: 201, corps: { id: "analyse", etat: "DIALOGUE" } },
    "*": { statut: 200, corps: {} }
  };

  global.window.location.search = "?type=document";
  const c = global.document.getElementById("contenu");
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();

  verifie("O1 titre « Analyse de document multi IA »",
    texteComplet(c).indexOf(T("creation.titreDoc")) !== -1 &&
    T("creation.titreDoc") === "Analyse de document multi IA");

  const estRadioType = function (x) {
    return x.tagName === "input" && x.type === "radio" && x.name === "creer-type";
  };
  verifie("O2 ancien bloc Type de mission ABSENT (page débranchée)",
    chercher(c, function (n) { return contient(n, estRadioType); }) === null);

  const champNom = chercher(c, parId("creer-nom"));
  verifie("O3 aucun champ de saisie du nom (pilote 04/12 : nommage automatique)",
    chercher(c, parId("creer-nom")) === null &&
    texteComplet(c).indexOf(T("creation.nomDoc")) === -1);

  const blocSujet = chercher(c, parId("creer-bloc-sujet"));
  verifie("O4 ancien champ sujet ABSENT", blocSujet === null);
  const champPdf = chercher(c, parId("creer-pdf"));
  verifie("O5 champ « URL du document, ou du site html »",
    champPdf !== null &&
    texteComplet(c).indexOf(T("creation.pdfDoc")) !== -1);

  /* M-COORD-DEMO-12 : thème du débat sous l'URL, visible, 200 car. */
  const blocTheme = chercher(c, parId("creer-bloc-theme-doc"));
  const champTheme = chercher(c, parId("creer-theme-doc"));
  verifie("O6 « Thème du débat » présent sous l'URL, visible",
    blocTheme !== null && !aClasse(blocTheme, "cache") &&
    champTheme !== null && champTheme.maxLength === 200 &&
    texteComplet(c).indexOf(T("creation.themeDoc")) !== -1);

  verifie("O7 aide binôme absente", texteComplet(c).indexOf(T("creation.rolesAide")) === -1);
  verifie("O7b mention « Cochez exactement 2 IA » supprimée",
    texteComplet(c).indexOf(T("creation.iaDocAide")) === -1);
  verifie("O8 « Cadrage gratuit » absent", texteComplet(c).indexOf(T("creation.cadrageGratuit")) === -1);
  const champNiveau = chercher(c, parId("creer-niveau"));
  verifie("O9 ancien bloc Taille du livrable ABSENT", champNiveau === null);

  /* M-COORD-DEMO-12 : mêmes connecteurs que la page chat — actifs
   * uniquement (3 raisonnement actifs ; la non active zai n'est PAS
   * proposée), cartes logo + nom comme au Bar des IA. */
  let cases = [];
  (function marcher(x) {
    if (x.tagName === "input" && x.type === "checkbox" && (x.id || "").indexOf("creer-ia-") === 0) { cases.push(x); }
    (x.children || []).forEach(marcher);
  })(c);
  verifie("O10 liste exhaustive de Engine : les 4 connecteurs (zai incluse)", cases.length === 4);
  verifie("O11 zai proposée sans jugement, aucun statut affiché",
    chercher(c, parId("creer-ia-zai")) !== null &&
    texteComplet(c).indexOf(T("creation.nonActif")) === -1);
  verifie("O12 étiquette « Sélection de 2 IA de votre choix »",
    texteComplet(c).indexOf(T("creation.iaDoc")) !== -1);
  const cartes = chercher(c, parId("creer-ias"));
  verifie("O13 cartes logo + nom (style Bar des IA)",
    cartes !== null &&
    contient(cartes, function (n) { return n.tagName === "img" && (n.className || "").indexOf("agent-logo-img") !== -1; }) &&
    contient(cartes, function (n) { return (n.className || "").indexOf("agent-nom") !== -1; }));

  const bouton = chercher(c, parLibelle(T("creation.demarrerAnalyse")));
  verifie("O14 bouton présent", bouton !== null);

  /* Une seule IA cochée : refus, aucune soumission. */
  appels = [];
  /* Le handler lit l'URL et le nom via document.getElementById (noeud
   * mémoire du mini-DOM) ; le thème via la référence interne. */
  global.document.getElementById("creer-pdf").value = "https://exemple.org/rapport.pdf";
  chercher(c, parId("creer-theme-doc")).value = "Le nucléaire est-il soutenable ?";
  cocher(cases[0], true);
  clic(bouton);
  await attendre();
  verifie("O15 une seule IA : erreur, aucune soumission",
    appels.filter(function (a) { return a.chemin === "/api/projets"; }).length === 0 &&
    texteComplet(c).indexOf(T("creation.errDeuxIA")) !== -1);

  /* Deux IA cochées mais thème vide : refus (thème requis). */
  appels = [];
  cocher(cases[1], true);
  chercher(c, parId("creer-theme-doc")).value = "   ";
  clic(bouton);
  await attendre();
  verifie("O16 thème vide : erreur, aucune soumission",
    appels.filter(function (a) { return a.chemin === "/api/projets"; }).length === 0 &&
    texteComplet(c).indexOf(T("creation.errTheme")) !== -1);

  /* Deux IA + thème : soumission document. */
  appels = [];
  const theme = "Le nucléaire est-il soutenable ?";
  chercher(c, parId("creer-theme-doc")).value = theme;
  clic(bouton);
  await attendre();
  const soumis = appels.filter(function (a) { return a.chemin === "/api/projets"; });
  verifie("O17 une soumission document", soumis.length === 1);
  const corps = (soumis[0] || {}).corps || {};
  verifie("O18 binôme = les 2 IA cochées, AUCUN id client (nommage serveur)",
    corps.controleur === "mistral" && corps.redacteur === "openai" &&
    corps.id === undefined);
  verifie("O19 pdf_url transmise, type document",
    corps.type === "document" && corps.pdf_url === "https://exemple.org/rapport.pdf");
  verifie("O20 thème transmis comme intention",
    corps.intention === theme);
  verifie("O21 cadrage lancé",
    appels.some(function (a) { return a.chemin.indexOf("/cadrage") !== -1; }));
  verifie("O22 aucun appel Drive/GitHub de source",
    !appels.some(function (a) {
      return a.chemin.indexOf("/api/drive/dossier") !== -1 ||
        a.chemin.indexOf("/api/github/structure") !== -1 ||
        a.chemin.indexOf("/api/missions/repertoire") !== -1;
    }));

  /* ---- M-COORD-DEBAT-02 (pilote 04/12/2026) : le front utilise le
   * travail back-end du 03/12 — dépôt du PDF local
   * (POST /api/projets/<id>/source, multipart champ "pdf") et
   * journal du débat (chatEtat.journal_debat). ---- */
  global.FormData = class {
    constructor() { this.entrees = []; }
    append(k, v) { this.entrees.push([k, v]); }
  };
  global.window.fetch = async function (chemin, opts) {
    const corps = (opts && opts.body && typeof opts.body === "string") ? JSON.parse(opts.body) : null;
    appels.push({ chemin: chemin, corps: corps, multipart: !!(opts && opts.body && opts.body.entrees) });
    const r = reponses[chemin] || reponses["*"] || { statut: 200, corps: {} };
    return { status: r.statut, ok: r.statut === 200, text: async function () { return JSON.stringify(r.corps); } };
  };

  const c2 = global.document.getElementById("contenu");
  vider(c2);
  await global.Coord.ecrans.creation(c2);
  await attendre();
  await attendre();
  verifie("O23 champ « déposer un PDF local » rendu (page document)",
    chercher(c2, parId("creer-pdf-local")) !== null);
  verifie("O29 note « analysé puis supprimé, aucun document conservé »",
    texteComplet(c2).indexOf(T("creation.pdfNote")) !== -1);

  const nom2 = chercher(c2, parId("creer-nom"));
  const theme2 = chercher(c2, parId("creer-theme-doc"));
  const url2 = chercher(c2, parId("creer-pdf"));
  const champLocal = chercher(c2, parId("creer-pdf-local"));
  let cases2 = [];
  (function marcher2(x) {
    if (x.tagName === "input" && x.type === "checkbox" && (x.id || "").indexOf("creer-ia-") === 0) { cases2.push(x); }
    (x.children || []).forEach(marcher2);
  })(c2);
  const bouton2 = chercher(c2, parLibelle(T("creation.demarrerAnalyse")));
  cocher(cases2[0], true); cocher(cases2[1], true);
  /* Le handler lit nom/URL/fichier local via document.getElementById
   * (noeuds persistants du mini-DOM) : affecter CES noeuds-là. */
  theme2.value = "Thème du débat";
  global.document.getElementById("creer-pdf").value = "";
  /* COORD-D (pilote 05/12/2026) : documents TOUJOURS optionnels —
   * le thème seul suffit, la création aboutit sans URL ni fichier. */
  reponses["/api/projets"] = { statut: 201, corps: {
    id: "analyse", type: "document", etat: "EN_DEFINITION",
    intention: "Thème du débat", controleur_id: "mistral",
    redacteur_id: "openai", pdf_url: "", pdf_fichier: ""
  } };
  appels = [];
  clic(bouton2);
  await attendre();
  await attendre();
  verifie("O24 sans URL ni fichier : création AUTORISÉE, aucun message « URL ou PDF local » (COORD-D 05/12)",
    texteComplet(c2).indexOf(T("creation.errSource")) === -1 &&
    appels.some(function (a) { return a.chemin === "/api/projets"; }));

  /* Le dépôt du PDF local reste fonctionnel quand un fichier est fourni. */
  const c2b = global.document.getElementById("contenu");
  vider(c2b);
  await global.Coord.ecrans.creation(c2b);
  await attendre();
  await attendre();
  let cases2b = [];
  (function marcher2b(x) {
    if (x.tagName === "input" && x.type === "checkbox" && (x.id || "").indexOf("creer-ia-") === 0) { cases2b.push(x); }
    (x.children || []).forEach(marcher2b);
  })(c2b);
  const bouton2b = chercher(c2b, parLibelle(T("creation.demarrerAnalyse")));
  cocher(cases2b[0], true); cocher(cases2b[1], true);
  chercher(c2b, parId("creer-theme-doc")).value = "Thème du débat";
  global.document.getElementById("creer-pdf").value = "";
  global.document.getElementById("creer-pdf-local").files = [{ name: "rapport.pdf" }];
  appels = [];
  clic(bouton2b);
  await attendre();
  await attendre();
  const depot = appels.filter(function (a) { return a.chemin === "/api/projets/analyse/source"; });
  verifie("O25 dépôt POST /api/projets/analyse/source (id généré par le serveur)",
    depot.length === 1 && depot[0].multipart === true);
  verifie("O26 création avec pdf_url vide (le fichier remplace l'URL)",
    ((appels.filter(function (a) { return a.chemin === "/api/projets"; })[0] || {}).corps || {}).pdf_url === "");

  /* Écran mission document SANS source : zone de dépôt (O27) ;
   * journal du débat rendu en annexe après le débat (O28). */
  reponses["/api/projets/essai"] = { statut: 200, corps: {
    id: "essai", type: "document", etat: "EN_DEFINITION", intention: "Thème du débat",
    controleur_id: "mistral", redacteur_id: "openai", pdf_url: "", pdf_fichier: ""
  } };
  reponses["/api/projets/essai/chat/messages?curseur=0"] = { statut: 200, corps: {
    etat: { etat: "EN_DEFINITION", debat: "" }, messages: []
  } };
  const c3 = global.document.getElementById("contenu");
  vider(c3);
  await global.Coord.ecrans.mission(c3, "essai");
  await attendre();
  await attendre();
  verifie("O27 écran mission sans source : zone « Déposer le PDF source »",
    texteComplet(c3).indexOf(T("chat.deposerSource")) !== -1 &&
    texteComplet(c3).indexOf(T("chat.sourceAbsente")) !== -1);

  reponses["/api/projets/essai/chat/messages?curseur=0"] = { statut: 200, corps: {
    etat: { etat: "EN_DEFINITION", debat: "TERMINE",
      journal_debat: [
        { prompt: "Thème : X. <source>texte long</source>", reponse: "Affirmation une.", timestamp: "2026-12-04T08:00:00Z", modele: "mistral-large-latest" },
        { prompt: "Thème : Y.", reponse: "", timestamp: "2026-12-04T08:01:00Z", modele: "gpt-5", motif_arret: "PLAFOND_APPELS", refus: "" }
      ] }, messages: []
  } };
  const c4 = global.document.getElementById("contenu");
  vider(c4);
  await global.Coord.ecrans.mission(c4, "essai");
  await attendre();
  await attendre();
  verifie("O28 journal du débat SUPPRIMé, remplacé par « Des remarques ? » (pilote 04/12)",
    texteComplet(c4).indexOf(T("chat.journalTitre")) === -1 &&
    texteComplet(c4).indexOf("mistral-large-latest") === -1 &&
    texteComplet(c4).indexOf(T("chat.remarques")) !== -1);

  /* M-COORD-DEBAT-03 : note de confidentialite + livrable mis en
   * page (titres, puces, gras) avec telechargement .docx. */


  reponses["/api/projets/essai/chat/messages?curseur=0"] = { statut: 200, corps: {
    etat: { etat: "EN_EXECUTION", debat: "TERMINE",
      livrable: "### Position commune\n- point **ferme**" }, messages: [] } };
  const c5 = global.document.getElementById("contenu");
  vider(c5);
  await global.Coord.ecrans.mission(c5, "essai");
  await attendre();
  await attendre();

  verifie("O30 livrable mis en page (h3, puce, gras) + lien .docx",
    chercher(c5, function (n) { return n.tagName === "h3" && texteComplet(n).indexOf("Position commune") !== -1; }) !== null &&
    chercher(c5, function (n) { return n.tagName === "strong" && texteComplet(n) === "ferme"; }) !== null &&
    contient(c5, function (n) { return n.tagName === "ul"; }) &&
    contient(c5, function (n) { return n.tagName === "a" && (n.href || (n.attrs && n.attrs.href) || "").indexOf("/livrable.docx") !== -1 &&
      texteComplet(n).indexOf(T("chat.telechargerLivrable")) !== -1; }));

  if (echecs.length > 0) {
    console.error("DEMO_DOC_UI_ECHECS : " + echecs.join(", "));
    process.exit(1);
  }
  console.log("DEMO_DOC_UI_OK (" + compteur + " vérifications)");
  process.exit(0);
})().catch(function (e) { console.error(e); process.exit(1); });
