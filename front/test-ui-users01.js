"use strict";
/* COORD front, recette M-COORD-USERS-01 : comptes utilisateurs.
 * Vérifie, sans navigateur :
 *   1. bandeau de gauche d'un utilisateur : identite (email complet
 *      pour SOI), role, quota demo, lien « Mon historique », et
 *      AUCUN appel a /api/projets (page Missions fermee, spec 6) ;
 *   2. routes /outils et /mission/x : redirection sobre vers
 *      l'accueil, message i18n, aucun appel API missions ;
 *   3. route /historique : appel a /api/utilisateur/historique,
 *      tables sessions (duree, motif) et essais demo ;
 *   4. 401 SESSION_EXPIREE : retour a l'ecran de connexion avec le
 *      message d'expiration (le serveur seul juge l'inactivite) ;
 *   5. gestionnaire : bandeau missions classique, bouton Missions
 *      visible, /api/projets appele ;
 *   6. messageErreur : le motif QUOTA_DEMO_EPUISE est traduit.
 * Usage : node test-ui-users01.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));

let dernierRemplace = null;
global.history.replaceState = function (e, t, chemin) { dernierRemplace = chemin; };
global.history.pushState = function () {};

/* ---- faux fetch : reponses pilotées, tout appel est tracé -------- */
let appels = [];
let reponses = {};
function definirReponses(r) { reponses = r || {}; }
global.window.fetch = async function (chemin) {
  appels.push(chemin);
  const r = reponses[chemin];
  if (r) { return r; }
  return { status: 200, ok: true, text: async function () { return "{}"; }, json: async function () { return {}; } };
};
function appele(chemin) { return appels.indexOf(chemin) !== -1; }
function reinitialiser() { appels = []; }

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

function texteComplet(n) {
  let s = n.textContent || "";
  if (n.text !== undefined) { s += n.text; }
  (n.children || []).forEach(function (c) { s += " " + texteComplet(c); });
  return s;
}
function chercherTous(n, predicat) {
  let t = predicat(n) ? [n] : [];
  (n.children || []).forEach(function (c) { t = t.concat(chercherTous(c, predicat)); });
  return t;
}
function contenu() { return global.document.getElementById("contenu"); }
function bandeau() { return global.document.getElementById("col-missions"); }
function boutonsMission() {
  return chercherTous(bandeau(), function (n) {
    return n.tagName === "button" && ((n.text || "") + " " + (n.textContent || "")).indexOf("My history") !== -1;
  });
}
async function aller(chemin) {
  global.window.location.pathname = chemin;
  global.window.location.hash = "";
  await global.Coord.router();
}

let echecs = [];
function verifier(cond, message) {
  if (!cond) { echecs.push(message); }
}

(async function () {
  const HISTO = { sessions: [{ DebutSession: "2026-12-09T10:00:00Z",
      FinSession: "2026-12-09T10:30:00Z", DureeSecondes: 1800,
      Resultat: "EXPIRATION_INACTIVITE" }],
    essais_demo: [{ Moment: "2026-12-09T11:00:00Z", Resultat: "SUCCES" }] };

  /* 1. bandeau utilisateur : identite, quota, Mon historique,
   *    aucun appel missions. */
  definirReponses({
    "/api/utilisateur/historique": { status: 200, ok: true,
      text: async function () { return JSON.stringify(HISTO); },
      json: async function () { return HISTO; } }
  });
  global.Coord.setSession({ compte: "user@example.fr", demo: false,
    dossier_drive: "", role: "utilisateur",
    quota_demo: { consomme: 3, cible: 20 } });
  reinitialiser();
  await aller("/accueil");
  const texteBandeau = texteComplet(bandeau());
  verifier(texteBandeau.indexOf("user@example.fr") !== -1,
    "bandeau : email du compte absent");
  verifier(texteBandeau.indexOf("Demo tries: 3 / 20") !== -1,
    "bandeau : quota demo absent ou faux (" + texteBandeau.slice(0, 120) + ")");
  verifier(!appele("/api/projets"),
    "bandeau utilisateur : /api/projets ne doit jamais etre appele");
  verifier(boutonsMission().length >= 1,
    "bandeau : bouton « Mon historique » absent");
  verifier(global.document.getElementById("btn-missions").style.display === "none",
    "bouton Missions doit etre masque pour un utilisateur");

  /* 2. routes fermees : /outils puis /mission/x. */
  dernierRemplace = null;
  await aller("/outils");
  verifier(dernierRemplace === "/accueil",
    "/outils : redirection vers /accueil attendue, eue " + dernierRemplace);
  verifier(texteComplet(contenu()).indexOf("reserved for the manager") !== -1,
    "/outils : message Missions reservee absent");
  verifier(!appele("/api/projets"), "/outils : /api/projets appele a tort");
  await aller("/mission/xyz");
  verifier(dernierRemplace === "/accueil",
    "/mission/x : redirection vers /accueil attendue");
  verifier(!appele("/api/projets"), "/mission/x : /api/projets appele a tort");

  /* 3. route /historique : tables sessions et essais. */
  reinitialiser();
  await aller("/historique");
  verifier(appele("/api/utilisateur/historique"),
    "/historique : appel API absent");
  const texteH = texteComplet(contenu());
  verifier(texteH.indexOf("Sessions (6 months)") !== -1,
    "/historique : titre sessions absent");
  verifier(texteH.indexOf("30 min") !== -1,
    "/historique : duree de session mal affichee");
  verifier(texteH.indexOf("Expired after inactivity") !== -1,
    "/historique : motif EXPIRATION_INACTIVITE non traduit");
  verifier(texteH.indexOf("Demo tries") !== -1,
    "/historique : section essais demo absente");

  /* 4. 401 SESSION_EXPIREE : message d'expiration sur la connexion. */
  definirReponses({
    "/api/utilisateur/historique": { status: 401, ok: false,
      text: async function () { return JSON.stringify({ motif: "SESSION_EXPIREE" }); },
      json: async function () { return { motif: "SESSION_EXPIREE" }; } }
  });
  await aller("/historique");
  /* fermerSession relance le routeur sans etre attendu : laisser le
   * rendu de l'ecran de connexion se terminer avant de verifier. */
  await new Promise(function (r) { setTimeout(r, 50); });
  verifier(global.Coord.getSession() === null,
    "401 SESSION_EXPIREE : la session doit etre fermee");
  verifier(texteComplet(contenu()).indexOf("Session closed after 10 minutes") !== -1,
    "401 SESSION_EXPIREE : message d'expiration absent de la connexion");

  /* 5. gestionnaire : bandeau missions classique, bouton visible. */
  definirReponses({});
  global.Coord.setSession({ compte: "denis.bouzon@anhydra.fr", demo: false,
    dossier_drive: "", role: "gestionnaire" });
  reinitialiser();
  await aller("/outils");
  verifier(appele("/api/projets"),
    "gestionnaire : /api/projets doit etre appele pour le bandeau");
  verifier(global.document.getElementById("btn-missions").style.display === "",
    "bouton Missions doit rester visible pour le gestionnaire");

  /* 6. messageErreur : motif serveur traduit en i18n. */
  const zone = global.document.createElement("div");
  global.Coord.messageErreur(zone, "QUOTA_DEMO_EPUISE");
  verifier(texteComplet(zone).indexOf("Demo try quota used up") !== -1,
    "messageErreur : QUOTA_DEMO_EPUISE doit etre traduit (" +
    texteComplet(zone) + ")");

  if (echecs.length > 0) {
    console.error("ECHEC RECETTE USERS-01 :");
    echecs.forEach(function (e) { console.error(" - " + e); });
    process.exit(1);
  }
  console.log("Recette M-COORD-USERS-01 : OK (bandeau, gating, historique, expiration, gestionnaire)");
  /* La veille de 10 min (setTimeout) maintiendrait node vivant :
   * sortie explicite une fois la recette verte. */
  process.exit(0);
})();
