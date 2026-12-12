"use strict";
/* COORD front — recette M-COORD-BAR-01 : type de mission « Bar des IA »
 * à côté de Chat / Codage / Document à la création, bloc thème /
 * participants (3 à 5) / plafond, soumission POST /api/projets type
 * bar, écran mission bar (ouverture, fil, pause, fermeture, repli).
 * JavaScript RÉELLEMENT exécuté contre un faux serveur déterministe.
 * Usage : node test-ui-bar01.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
global.history = { pushState: function () {}, replaceState: function () {} };

/* ---- faux serveur déterministe ---------------------------------- */
let appels = [];
let reponses = {};    /* motif -> {statut, corps} ; "*" = repli */
let etatProjets = {}; /* id -> corps GET /api/projets/{id} */
let barServeur = null; /* corps GET /api/projets/{id}/bar */

global.window.fetch = async function (chemin, opts) {
  appels.push({ chemin: chemin, corps: opts && opts.body ? JSON.parse(opts.body) : null });
  const id = (chemin.split("/"))[3];
  /* Piège : l'id de test "bar-debat" contient "/bar-" — la route bar
   * est "/bar" en FIN de chemin ou suivie d'un slash, pas le préfixe
   * d'un nom de projet. */
  if (/\/bar(\/|$)/.test(chemin)) {
    const r = barServeur || { statut: 404, corps: { code: "BAR_ABSENT" } };
    const texte = JSON.stringify(r.corps);
    return { status: r.statut, ok: r.statut === 200, text: async function () { return texte; } };
  }
  if (chemin.indexOf("/api/projets/") === 0 && !(opts && opts.method === "POST")) {
    const r = etatProjets[id] || { statut: 404, corps: { code: "PROJET_INCONNU" } };
    const texte = JSON.stringify(r.corps);
    return { status: r.statut, ok: r.statut === 200, text: async function () { return texte; } };
  }
  let cle = Object.keys(reponses).filter(function (k) { return k !== "*" && chemin.indexOf(k) === 0; })[0];
  const r = reponses[cle] || reponses["*"] || { statut: 200, corps: {} };
  const texte = typeof r.corps === "string" ? r.corps : JSON.stringify(r.corps);
  return {
    status: r.statut, ok: r.statut === 200,
    text: async function () { return texte; }
  };
};

/* ---- chargement des scripts dans l'ordre de index.html ----------- */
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

/* Libellés réels via la table i18n chargée (défaut : anglais). */
const T = global.Coord.t;

/* ---- outils d'exploration du mini-DOM ---------------------------- */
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
function parTexte(motif) { return function (n) { return texteComplet(n).indexOf(motif) !== -1; }; }

function radios(n, name) {
  const trouves = [];
  (function marcher(x) {
    if (x.tagName === "input" && x.type === "radio" && x.name === name) { trouves.push(x); }
    (x.children || []).forEach(marcher);
  })(n);
  return trouves;
}

function casesBar(n) {
  const trouves = [];
  (function marcher(x) {
    if (x.tagName === "input" && x.type === "checkbox") { trouves.push(x); }
    (x.children || []).forEach(marcher);
  })(n);
  return trouves;
}

function basculer(radio) {
  radio.checked = true;
  (radio.listeners.change || []).forEach(function (f) { f(); });
}

function cocher(c, valeur) {
  c.checked = valeur;
  (c.listeners.change || []).forEach(function (f) { f(); });
}

function clic(b) { (b.listeners.click || []).forEach(function (f) { f(); }); }

function saisir(id, valeur) {
  const n = global.document.getElementById(id);
  n.value = valeur;
  (n.listeners.input || []).forEach(function (f) { f(); });
}

async function attendre() { return new Promise(function (r) { setTimeout(r, 0); }); }

async function ecranCreation() {
  appels = [];
  const c = global.document.getElementById("contenu");
  vider(c);
  await global.Coord.ecrans.creation(c);
  await attendre();
  await attendre();
  await attendre();
  return c;
}

/* ---- configuration du faux serveur ------------------------------- */
const FOURNISSEURS = { statut: 200, corps: { fournisseurs: [
  { fournisseur: "mistral", nom: "Mistral", type: "raisonnement", active: true, etat: "OK" },
  { fournisseur: "openai", nom: "OpenAI", type: "raisonnement", active: true, etat: "OK" },
  { fournisseur: "gemini", nom: "Gemini", type: "raisonnement", active: true, etat: "OK" },
  { fournisseur: "deepseek", nom: "DeepSeek", type: "raisonnement", active: true, etat: "OK" },
  { fournisseur: "mistral_codage", nom: "Mistral Codage", type: "codage", active: true, etat: "OK" }
] } };
const TARIFS_IALISTE = { statut: 200, corps: { tarifs: {
  mistral: { entree_marche: 0.1, sortie_marche: 0.3, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
  openai: { entree_marche: 0.15, sortie_marche: 0.6, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
  gemini: { entree_marche: 0.2, sortie_marche: 0.8, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
  deepseek: { entree_marche: 0.25, sortie_marche: 0.9, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
  mistral_codage: { entree_marche: 0.3, sortie_marche: 1.0, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
} } };

/* ---- assertions -------------------------------------------------- */
let echecs = 0;
function verif(condition, message) {
  if (condition) {
    console.log("PASS " + message);
  } else {
    echecs++;
    console.log("ÉCHEC " + message);
  }
}

async function main() {
  reponses = { "/api/tarifs": TARIFS_IALISTE, "/api/console/etat": FOURNISSEURS, "/api/auth/google/etat": { statut: 200, corps: { activer: false } },
    "/api/auth/github/etat": { statut: 200, corps: { activer: false } }, "*": { statut: 200, corps: {} } };

  /* B1 : le type Bar des IA est proposé à côté des trois autres. */
  global.window.location.search = "?type=bar";
  let c = await ecranCreation();
  const types = radios(c, "creer-type");
  verif(types.length === 0, "B1 : page bar directe, plus de sélecteur de type (reçu " + types.length + ")");
  /* Piège du mini-DOM : getElementById fabrique des singletons
   * déconnectés de l'arbre. On cherche les nœuds RÉELS rendus par
   * creation.js, et on saisit directement dessus (le code lit ses
   * propres références de module, pas getElementById). */
  const champTheme = chercher(c, parId("creer-theme"));
  const blocPart = chercher(c, parId("creer-participants"));
  verif(champTheme !== null, "B2 : champ thème affiché pour le type bar");
  verif(chercher(c, parId("creer-plafond")) === null, "B2 : champ plafond retire (parametre back-end)");
  verif(blocPart !== null, "B2 : bloc participants affiché");
  const cases = blocPart ? casesBar(blocPart) : [];
  verif(cases.length === 5, "B2 : cinq connecteurs cochables (reçu " + cases.length + ")");

  /* B3 : validation locale — moins de 3 participants refusée. */
  /* Pilote 04/12 : plus de champ nom (auto-généré serveur). Le
   * thème est lu via la référence de module : nœud réel. */
  champTheme.value = "Les IA vont-elles remplacer les développeurs ?";
  const boutonCommencer = chercher(c, parLibelle(T("creation.demarrerBar")));
  clic(boutonCommencer);
  await attendre();
  const soumis = appels.filter(function (a) { return a.chemin === "/api/projets"; });
  verif(soumis.length === 0, "B3 : aucune soumission avec moins de 3 participants");

  /* B4 : soumission valide. */
  cocher(cases[0], true); cocher(cases[1], true); cocher(cases[2], true);
  clic(boutonCommencer);
  await attendre();
  const soumis2 = appels.filter(function (a) { return a.chemin === "/api/projets"; });
  verif(soumis2.length === 1, "B4 : une soumission après sélection de 3 participants");
  const corps = (soumis2[0] || {}).corps || {};
  verif(corps.type === "bar", "B4 : type bar dans la soumission");
  verif(corps.theme === "Les IA vont-elles remplacer les développeurs ?", "B4 : thème transmis");
  verif((corps.participants || []).length === 3, "B4 : 3 participants transmis");
  verif(corps.plafond === 12, "B4 : plafond 12 transmis");
  verif(!corps.id, "B4 : aucun id envoyé (nom auto-généré serveur, pilote 04/12)");

  /* B5 : écran mission bar — ouverture, fil, pause, fermeture. */
  etatProjets["bar-debat"] = { statut: 200, corps: { id: "bar-debat", etat: "INTENTION", type: "bar" } };
  let etatBar = {
    etat: "FERME", theme: "Les IA vont-elles remplacer les développeurs ?",
    participants: ["mistral", "openai", "gemini"], plafond: 10,
    postes: [], evenements: []
  };
  reponses["/api/projets"] = { statut: 201, corps: { id: "bar-debat" } };
  barServeur = { statut: 200, corps: etatBar };
  appels = [];
  const contenu = global.document.getElementById("contenu");
  vider(contenu);
  await global.Coord.ecrans.mission(contenu, "bar-debat");
  await attendre();
  await attendre();
  verif(texteComplet(contenu).indexOf(T("bar.titre")) !== -1, "B5 : la vue mission affiche le bar");

  /* ouverture puis un tour : le faux serveur avance l'état à chaque
   * POST /bar/tour ; le front boucle jusqu'à FERMETURE. */
  let comptePostes = 0;
  reponses["/api/projets/bar-debat/bar/ouvrir"] = { statut: 200, corps: Object.assign({}, etatBar, { etat: "OUVERT" }) };
  reponses["/api/projets/bar-debat/bar/tour"] = { statut: 201, corps: {} };
  const srvTour = reponses["/api/projets/bar-debat/bar/tour"];
  const srvOuvrir = reponses["/api/projets/bar-debat/bar/ouvrir"];
  global.window.fetch = async function (chemin, opts) {
    appels.push({ chemin: chemin });
    if (chemin.indexOf("/bar/ouvrir") !== -1) {
      etatBar = Object.assign({}, etatBar, { etat: "OUVERT" });
      return { status: 200, ok: true, text: async function () { return JSON.stringify(etatBar); } };
    }
    if (chemin.indexOf("/bar/tour") !== -1) {
      comptePostes++;
      if (comptePostes >= 3) { etatBar = Object.assign({}, etatBar, { etat: "FERMETURE" }); }
      etatBar.postes = (etatBar.postes || []).concat([{
        n: comptePostes, fournisseur: "mistral", type: "AVIS", texte: "poste " + comptePostes
      }]);
      return { status: 201, ok: true, text: async function () {
        return JSON.stringify({ poste: { n: comptePostes }, bar: etatBar });
      } };
    }
    if (/\/bar(\/|$)/.test(chemin)) {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(etatBar); } };
    }
    if (chemin.indexOf("/api/projets/bar-debat") === 0) {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ id: "bar-debat", etat: "INTENTION", type: "bar" }); } };
    }
    if (chemin === "/api/console/etat") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(FOURNISSEURS.corps); } };
    }
    if (chemin === "/api/tarifs") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(TARIFS_IALISTE.corps); } };
    }
    return { status: 404, ok: false, text: async function () { return "{}"; } };
  };
  const boutonOuvrir = chercher(contenu, parLibelle(T("bar.ouvrir")));
  verif(boutonOuvrir !== null, "B5 : bouton « Ouvrir le bar » présent à l'état FERME");
  clic(boutonOuvrir);
  await attendre(); await attendre(); await attendre(); await attendre();
  verif(comptePostes === 3, "B5 : la boucle s'arrête à la FERMETURE (3 tours joués, reçu " + comptePostes + ")");
  verif(texteComplet(contenu).indexOf("poste 3") !== -1, "B5 : le fil affiche les postes");

  /* B5b : M-COORD-BAR-02 — le pilote poste son avis dans le fil. */
  etatProjets["bar-pilote"] = { statut: 200, corps: { id: "bar-pilote", etat: "INTENTION", type: "bar" } };
  let etatPilote = {
    etat: "OUVERT", theme: "Le bar a-t-il besoin du pilote ?",
    participants: ["mistral", "openai", "gemini"], plafond: 10,
    postes: [{ n: 1, fournisseur: "mistral", type: "AVIS", texte: "poste 1" }], evenements: []
  };
  appels = [];
  let refusAvis = false;
  global.window.fetch = async function (chemin, opts) {
    appels.push({ chemin: chemin, corps: opts && opts.body ? JSON.parse(opts.body) : null });
    if (chemin.indexOf("/bar/avis") !== -1) {
      if (refusAvis) {
        return { status: 400, ok: false, text: async function () {
          return JSON.stringify({ code: "AVIS_TROP_LONG", motif: "101 caracteres, maximum 100" });
        } };
      }
      const corps = appels[appels.length - 1].corps;
      etatPilote = Object.assign({}, etatPilote, {
        postes: etatPilote.postes.concat([{
          n: etatPilote.postes.length + 1, fournisseur: "pilote",
          type: corps.type.toUpperCase(), cible: corps.cible || 0, texte: corps.texte
        }])
      });
      return { status: 201, ok: true, text: async function () {
        return JSON.stringify({ poste: etatPilote.postes[etatPilote.postes.length - 1], bar: etatPilote });
      } };
    }
    if (/\/bar(\/|$)/.test(chemin)) {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(etatPilote); } };
    }
    if (chemin.indexOf("/api/projets/bar-pilote") === 0) {
      return { status: 200, ok: true, text: async function () {
        return JSON.stringify({ id: "bar-pilote", etat: "INTENTION", type: "bar" });
      } };
    }
    if (chemin === "/api/console/etat") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(FOURNISSEURS.corps); } };
    }
    if (chemin === "/api/tarifs") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(TARIFS_IALISTE.corps); } };
    }
    return { status: 404, ok: false, text: async function () { return "{}"; } };
  };
  const c3 = global.document.getElementById("contenu");
  vider(c3);
  await global.Coord.ecrans.mission(c3, "bar-pilote");
  await attendre(); await attendre();
  verif(chercher(c3, parId("bar-avis")) !== null, "B5b : zone d'avis du pilote presente a l'etat OUVERT");
  const zoneAvis = chercher(c3, parId("bar-avis"));
  const champAvis = chercher(c3, parId("bar-avis-texte"));
  verif(champAvis !== null && champAvis.maxLength === 100, "B5b : champ texte limite a 100 caracteres");
  champAvis.value = "Bien vu, Mistral, mais le pilote garde la main.";
  (champAvis.listeners.input || []).forEach(function (f) { f(); });
  const selAvis = chercher(c3, parId("bar-avis-type"));
  verif(selAvis !== null && selAvis.value === "avis", "B5b : type avis par defaut");
  const boutonAvis = chercher(zoneAvis, parLibelle(T("bar.avisEnvoyer")));
  verif(boutonAvis !== null, "B5b : bouton d'envoi present");
  clic(boutonAvis);
  await attendre(); await attendre();
  let envoyes = appels.filter(function (a) { return a.chemin.indexOf("/bar/avis") !== -1; });
  verif(envoyes.length === 1, "B5b : un seul POST /bar/avis (reçu " + envoyes.length + ")");
  const corpsAvis = (envoyes[0] || {}).corps || {};
  verif(corpsAvis.type === "avis" && corpsAvis.texte.indexOf("Bien vu") === 0,
    "B5b : type et texte transmis");
  verif(texteComplet(c3).indexOf("pilote") !== -1 && texteComplet(c3).indexOf("Bien vu") !== -1,
    "B5b : le poste du pilote apparait dans le fil");
  /* Refus serveur : texte conserve, erreur affichee. */
  refusAvis = true;
  const champAvis2 = chercher(c3, parId("bar-avis-texte"));
  champAvis2.value = "Texte trop long exprès pour tester le refus serveur.";
  (champAvis2.listeners.input || []).forEach(function (f) { f(); });
  const boutonAvis2 = chercher(c3, parId("bar-avis"));
  const boutonEnvoyer2 = chercher(boutonAvis2, parLibelle(T("bar.avisEnvoyer")));
  clic(boutonEnvoyer2);
  await attendre(); await attendre();
  verif(texteComplet(c3).indexOf("101 caracteres") !== -1,
    "B5b : refus serveur affiche avec son motif");
  verif(chercher(c3, parId("bar-avis-texte")) !== null &&
    chercher(c3, parId("bar-avis-texte")).value.indexOf("trop long") !== -1,
    "B5b : le texte saisi survit au refus");
  /* B5c : contradiction — la cible est transmise. */
  refusAvis = false;
  appels = [];
  const selC = chercher(c3, parId("bar-avis-type"));
  selC.value = "contradiction";
  (selC.listeners.change || []).forEach(function (f) { f(); });
  const champCibleC = chercher(c3, parId("bar-avis-cible"));
  verif(champCibleC !== null, "B5c : champ cible present pour une contradiction");
  champCibleC.value = "1";
  const champAvisC = chercher(c3, parId("bar-avis-texte"));
  champAvisC.value = "Je nuance mon poste precedent.";
  (champAvisC.listeners.input || []).forEach(function (f) { f(); });
  const boutonEnvoyerC = chercher(chercher(c3, parId("bar-avis")), parLibelle(T("bar.avisEnvoyer")));
  clic(boutonEnvoyerC);
  await attendre(); await attendre();
  const envoyesC = appels.filter(function (a) { return a.chemin.indexOf("/bar/avis") !== -1; });
  verif(envoyesC.length === 1 && (envoyesC[0].corps || {}).cible === 1,
    "B5c : contradiction avec cible 1 transmise");
  verif(texteComplet(c3).indexOf("Je nuance") !== -1, "B5c : contradiction du pilote dans le fil");

  /* B8 : M-COORD-BAR-SRC-01 — sources URL du bar. */
  appels = [];
  let c8 = await ecranCreation();
  await attendre();
  const champSrc = chercher(c8, parId("creer-sources"));
  verif(champSrc === null, "B8 : champ sources ABSENT de la creation (M-COORD-DEMO-07)");
  const theme8 = chercher(c8, parId("creer-theme"));
  theme8.value = "Ce debat merite-t-il des sources ?";
  const cases8 = casesBar(chercher(c8, parId("creer-participants")));
  cocher(cases8[0], true); cocher(cases8[1], true); cocher(cases8[2], true);
  const bouton8 = chercher(c8, parLibelle(T("creation.demarrerBar")));
  clic(bouton8);
  await attendre();
  const soumis8 = appels.filter(function (a) { return a.chemin === "/api/projets"; });
  verif(soumis8.length === 1, "B8 : une soumission avec sources");
  const corps8 = (soumis8[0] || {}).corps || {};
  verif((corps8.sources || []).length === 0,
    "B8 : creation sans sources URL (module retire, M-COORD-DEMO-07)");
  /* Affichage : bar OUVERT avec une source OK et une en echec. */
  etatProjets["bar-aff-src"] = { statut: 200, corps: { id: "bar-aff-src", etat: "INTENTION", type: "bar" } };
  etatPilote = Object.assign({}, etatPilote, {
    etat: "OUVERT",
    sources: [
      { url: "https://exemple.org/article", statut: "OK", titre: "Un article", extrait: "Contenu de l article source." },
      { url: "https://exemple.org/ko", statut: "ERREUR", erreur: "HTTP_404" }
    ]
  });
  appels = [];
  global.window.fetch = async function (chemin, opts) {
    appels.push({ chemin: chemin, corps: opts && opts.body ? JSON.parse(opts.body) : null });
    if (/\/bar(\/|$)/.test(chemin)) {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(etatPilote); } };
    }
    if (chemin.indexOf("/api/projets/bar-aff-src") === 0) {
      return { status: 200, ok: true, text: async function () {
        return JSON.stringify({ id: "bar-aff-src", etat: "INTENTION", type: "bar" });
      } };
    }
    if (chemin === "/api/console/etat") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(FOURNISSEURS.corps); } };
    }
    if (chemin === "/api/tarifs") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify(TARIFS_IALISTE.corps); } };
    }
    return { status: 404, ok: false, text: async function () { return "{}"; } };
  };
  const c9 = global.document.getElementById("contenu");
  vider(c9);
  await global.Coord.ecrans.mission(c9, "bar-aff-src");
  await attendre(); await attendre();
  verif(texteComplet(c9).indexOf("https://exemple.org/article") !== -1,
    "B8 : source OK affichee dans le bar");
  verif(texteComplet(c9).indexOf(T("bar.sourceErreur")) !== -1,
    "B8 : source en echec affichee avec son statut");
  verif(texteComplet(c9).indexOf("Contenu de l article source.") !== -1,
    "B8 : extrait de la source affiche");

  /* B6 : repli — serveur sans bar (BAR_ABSENT/404). */
  barServeur = { statut: 404, corps: { code: "BAR_ABSENT" } };
  etatProjets["bar-sans"] = { statut: 200, corps: { id: "bar-sans", etat: "INTENTION", type: "bar" } };
  global.window.fetch = async function (chemin) {
    if (/\/bar(\/|$)/.test(chemin)) {
      return { status: 404, ok: false, text: async function () { return JSON.stringify({ code: "BAR_ABSENT" }); } };
    }
    if (chemin.indexOf("/api/projets/bar-sans") === 0) {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ id: "bar-sans", etat: "INTENTION", type: "bar" }); } };
    }
    return { status: 404, ok: false, text: async function () { return "{}"; } };
  };
  const c2 = global.document.getElementById("contenu");
  vider(c2);
  await global.Coord.ecrans.mission(c2, "bar-sans");
  await attendre();
  verif(texteComplet(c2).indexOf(T("bar.repli")) !== -1,
    "B6 : repli affiché pour un serveur sans bar");

  if (echecs === 0) {
    console.log("\nRECETTE BAR-01 : 100 % PASS");
    process.exit(0);
  }
  console.log("\nRECETTE BAR-01 : " + echecs + " ÉCHEC(S)");
  process.exit(1);
}

main().catch(function (e) {
  console.error("Erreur de recette : " + (e && e.stack || e));
  process.exit(1);
});
