"use strict";
/* COORD front — recette de l'écran GitHub (M-COORD-FGH-01, spec v0.2
 * §4.1 : 16 scénarios). JavaScript RÉELLEMENT exécuté contre un faux
 * serveur (réponses déterministes, codes AUTH-02 réels). Vérifie :
 * fail-closed, table des erreurs correctives i18n, anti double-clic,
 * jeton jamais en localStorage, carte d'état (badges, alertes, PR),
 * remplacement/déconnexion, lancement de mission GitHub.
 * Usage : node test-ui-github.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
global.history = { pushState: function () {}, replaceState: function () {} };
if (!global.sessionStorage) { const m = {}; global.sessionStorage = { getItem: function (k) { return Object.prototype.hasOwnProperty.call(m, k) ? m[k] : null; }, setItem: function (k, v) { m[k] = String(v); }, removeItem: function (k) { delete m[k]; } }; }

/* ---- faux serveur déterministe ---------------------------------- */
let appels = [];
let reponses = {};   /* motif -> {statut, corps} ; "*" = repli */
let attente = null;  /* si défini : promesse qui bloque les POST */
global.window.fetch = async function (chemin, opts) {
  if (attente && chemin === "/api/github/partage" && opts && opts.method === "POST") {
    await attente;
  }
  appels.push({ chemin: chemin, corps: opts && opts.body ? opts.body : null });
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

function parId(id) {
  return function (n) { return (n.attrs && n.attrs.id === id) || n.id === id; };
}

function boutons(n) {
  return chercher(n, function (x) {
    return x.tagName === "button" &&
      ((" " + (x.className || "") + " ").indexOf(" principal") !== -1 ||
       (x.classList && x.classList._s && x.classList._s.indexOf("principal") !== -1));
  });
}

function parLibelle(lib) {
  return function (n) { return n.tagName === "button" && texteComplet(n).indexOf(lib) !== -1; };
}

function classesDe(n) {
  if (!n) { return []; }
  const s = [];
  (n.classList && n.classList._s ? n.classList._s : []).forEach(function (c) { s.push(c); });
  String(n.className || "").split(/\s+/).forEach(function (c) { if (c) { s.push(c); } });
  return s;
}

async function ecran() {
  const c = global.document.getElementById("contenu");
  vider(c);
  await global.Coord.ecrans.github(c);
  return c;
}

function clic(b) {
  (b.listeners.click || []).forEach(function (f) { f(); });
}

/* ---- assertions -------------------------------------------------- */
let echecs = [];
let compteur = 0;
function verifie(nom, cond) {
  compteur++;
  if (!cond) { echecs.push(nom); console.error("ECHEC : " + nom); }
  else { console.log("ok " + compteur + " - " + nom); }
}

const T = global.Coord.t;

(async function () {
  const TOKEN = "github_pat_TEST1234";

  /* S1 : fail-closed, activer:false → aucun formulaire. */
  reponses = { "/api/github/partage": { statut: 200, corps: { activer: false } } };
  let c = await ecran();
  verifie("S1 desactive affiché, pas de formulaire",
    texteComplet(c).indexOf(T("github.desactive")) !== -1 && !chercher(c, parId("github-jeton")));

  /* S2 : non-identifié (401) → AUTH_REFUSEE, formulaire jamais affiché. */
  reponses = { "/api/github/partage": { statut: 401, corps: { code: "AUTH_REFUSEE", motif: "session absente" } } };
  c = await ecran();
  verifie("S2 AUTH_REFUSEE affiché, pas de formulaire",
    texteComplet(c).indexOf(T("github.erreur.AUTH_REFUSEE")) !== -1 && !chercher(c, parId("github-jeton")));

  /* S3 : parcours nominal → confirmation verte + repo + login. */
  reponses = {
    "/api/github/partage": { statut: 200, corps: { activer: true, partage: null } }
  };
  c = await ecran();
  const jeton = chercher(c, parId("github-jeton"));
  const expiration = chercher(c, parId("github-expiration"));
  verifie("S3a formulaire affiché (guide + 2 champs)", !!jeton && !!expiration &&
    texteComplet(c).indexOf(T("github.guide1")) !== -1);
  reponses["/api/github/partage"] = { statut: 200, corps: { repo: "alice/travail", login: "alice", expiration: "2027-01-01" } };
  /* le GET et le POST partagent la route : rejouer manuellement le POST */
  reponses = { "*": { statut: 200, corps: { activer: true, partage: null } } };
  c = await ecran();
  const j2 = chercher(c, parId("github-jeton"));
  j2.value = TOKEN;
  appels = [];
  reponses = { "*": { statut: 200, corps: { repo: "alice/travail", login: "alice", expiration: "2027-01-01" } } };
  clic(boutons(c));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("S3b succès : repo + identité COORD affichés",
    texteComplet(c).indexOf("alice/travail") !== -1 &&
    texteComplet(c).indexOf(T("github.succesTitre")) !== -1);
  verifie("S3c le jeton a voyagé dans le corps du POST",
    appels.length === 1 && appels[0].corps.indexOf(TOKEN) !== -1);

  /* S4 : TOKEN_ABSENT → message exact, pas d'appel. */
  reponses = { "*": { statut: 200, corps: { activer: true, partage: null } } };
  c = await ecran();
  chercher(c, parId("github-jeton")).value = "";
  appels = [];
  clic(boutons(c));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("S4 TOKEN_ABSENT affiché, aucun POST",
    texteComplet(c).indexOf(T("github.erreur.TOKEN_ABSENT")) !== -1 && appels.length === 0);

  /* S5/S6 : TOKEN_INVALIDE (classic puis refusé) → message + champ vidé. */
  for (let i = 0; i < 2; i++) {
    reponses = { "*": { statut: 200, corps: { activer: true, partage: null } } };
    c = await ecran();
    const inp = chercher(c, parId("github-jeton"));
    inp.value = "github_pat_refuse";
    reponses = { "*": { statut: 400, corps: { code: "TOKEN_INVALIDE", motif: "jeton classic" } } };
    clic(boutons(c));
    await new Promise(function (r) { setTimeout(r, 10); });
    verifie("S" + (5 + i) + " TOKEN_INVALIDE affiché, champ vidé",
      texteComplet(c).indexOf(T("github.erreur.TOKEN_INVALIDE")) !== -1 && inp.value === "");
  }

  /* S7 : EXPIRATION_REQUISE → message, date conservée. */
  reponses = { "*": { statut: 200, corps: { activer: true, partage: null } } };
  c = await ecran();
  const date = chercher(c, parId("github-expiration"));
  date.value = "2027-02-02";
  chercher(c, parId("github-jeton")).value = TOKEN;
  reponses = { "*": { statut: 400, corps: { code: "EXPIRATION_REQUISE", motif: "date requise" } } };
  clic(boutons(c));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("S7 EXPIRATION_REQUISE affiché, date conservée",
    texteComplet(c).indexOf(T("github.erreur.EXPIRATION_REQUISE")) !== -1 && date.value === "2027-02-02");

  /* S8/S9/S10/S11 : PERIMETRE_TROP_LARGE, PERMISSIONS_INSUFFISANTES,
   * RYTME_DEPASSE, GITHUB_INJOIGNABLE. */
  const casErreurs = [["PERIMETRE_TROP_LARGE", 400, "github.erreur.PERIMETRE_TROP_LARGE"],
   ["PERMISSIONS_INSUFFISANTES", 400, "github.erreur.PERMISSIONS_INSUFFISANTES"],
   ["RYTME_DEPASSE", 429, "github.erreur.RYTME_DEPASSE"],
   ["GITHUB_INJOIGNABLE", 502, "github.erreur.GITHUB_INJOIGNABLE"]];
  for (let i = 0; i < casErreurs.length; i++) {
    const cas = casErreurs[i];
    reponses = { "*": { statut: 200, corps: { activer: true, partage: null } } };
    c = await ecran();
    const inp = chercher(c, parId("github-jeton"));
    if (!inp) { verifie("S" + (8 + i) + " formulaire absent", false); continue; }
    inp.value = TOKEN;
    reponses = { "*": { statut: cas[1], corps: { code: cas[0], motif: "motif serveur" } } };
    clic(boutons(c));
    await new Promise(function (r) { setTimeout(r, 10); });
    verifie("S" + (8 + i) + " " + cas[0] + " affiché",
      texteComplet(c).indexOf(T(cas[2])) !== -1);
  }

  /* S12 : anti double-clic → UN seul POST pendant l'appel. */
  reponses = { "*": { statut: 200, corps: { activer: true, partage: null } } };
  c = await ecran();
  chercher(c, parId("github-jeton")).value = TOKEN;
  let resoudreAttente;
  attente = new Promise(function (r) { resoudreAttente = r; });
  appels = [];
  const b = boutons(c);
  clic(b); clic(b);
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("S12 bouton désactivé pendant l'appel",
    b.disabled === true && appels.length === 0 /* le POST est bloqué en attente */);
  resoudreAttente();
  attente = null;
  reponses = { "*": { statut: 200, corps: { repo: "alice/travail", login: "alice", expiration: "2027-01-01" } } };
  await new Promise(function (r) { setTimeout(r, 10); });
  const posts = appels.filter(function (x) { return x.corps && x.corps.indexOf(TOKEN) !== -1; });
  verifie("S12b UN SEUL POST après double-clic", posts.length === 1);

  /* S13 : le jeton ne survit nulle part (localStorage + champ). */
  const valeursStockees = Object.keys(global.window.localStorage._m).
    map(function (k) { return global.window.localStorage._m[k]; }).join(" ");
  const champJeton = chercher(c, parId("github-jeton"));
  verifie("S13 jeton absent de localStorage et vidé du champ",
    valeursStockees.indexOf(TOKEN) === -1 &&
    (!champJeton || champJeton.value.indexOf(TOKEN) === -1));

  /* S14 : carte d'état (badges, alertes, PR). */
  const partage = function (alerte, jours, pr) {
    return { statut: 200, corps: { activer: true, partage: {
      repo: "alice/travail", login: "alice", masque: "••••abcd",
      expiration: "2027-01-01", jours_restants: jours, alerte: alerte,
      branche: "coord/missions/m1", pr: pr
    } } };
  };
  reponses = { "*": partage("", 30, 7) };
  c = await ecran();
  const badge = chercher(c, function (n) { return classesDe(n).indexOf("badge-etat") !== -1; });
  verifie("S14a carte d'état : repo, identité, masque, badge vert, PR",
    texteComplet(c).indexOf("alice/travail") !== -1 &&
    texteComplet(c).indexOf("••••abcd") !== -1 &&
    classesDe(badge).indexOf("vert") !== -1 &&
    !!chercher(c, function (n) {
      const h = (n.attrs && n.attrs.href) || n.href;
      return h && String(h).indexOf("/pull/7") !== -1;
    }));
  reponses = { "*": partage("J-7", 5, 0) };
  c = await ecran();
  verifie("S14b alerte J-7 : badge orange + bandeau",
    classesDe(chercher(c, function (n) { return classesDe(n).indexOf("badge-etat") !== -1; })).indexOf("orange") !== -1 &&
    chercher(c, function (n) { return classesDe(n).indexOf("bandeau-alerte") !== -1; }));
  reponses = { "*": partage("EXPIRE", -1, 0) };
  c = await ecran();
  verifie("S14c EXPIRE : badge rouge + bandeau",
    classesDe(chercher(c, function (n) { return classesDe(n).indexOf("badge-etat") !== -1; })).indexOf("rouge") !== -1 &&
    texteComplet(c).indexOf(T("github.expireBandeau")) !== -1);

  /* S15 : déconnexion du repo → DELETE appelé. */
  reponses = { "*": partage("", 30, 0) };
  c = await ecran();
  appels = [];
  clic(chercher(c, parLibelle(T("github.deconnecter"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("S15 DELETE /api/github/partage appelé",
    appels.some(function (a) { return a.chemin.indexOf("/api/github/partage") === 0; }));

  /* S16 : remplacement du jeton → formulaire rouvert. */
  reponses = { "*": partage("", 30, 0) };
  c = await ecran();
  clic(chercher(c, parLibelle(T("github.remplacer"))));
  verifie("S16 remplacement : formulaire rouvert",
    !!chercher(c, parId("github-jeton")));

  /* Missions GitHub (§2.5) : création, nom invalide, REPRISE. */
  reponses = { "*": partage("", 30, 0) };
  c = await ecran();
  const champMission = chercher(c, parId("github-mission"));
  verifie("M0 section mission présente", !!champMission);
  champMission.value = "ma mission!";
  appels = [];
  clic(chercher(c, parLibelle(T("github.missionCreer"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("M1 NOM_INVALIDE local, aucun appel",
    texteComplet(c).indexOf(T("github.erreur.NOM_INVALIDE")) !== -1 && appels.length === 0);
  champMission.value = "m1";
  reponses["*"] = { statut: 200, corps: { branche: "coord/missions/m1", pr: 12, url_pr: "https://github.com/alice/travail/pull/12", repo: "alice/travail" } };
  clic(chercher(c, parLibelle(T("github.missionCreer"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("M2 mission créée : branche + PR affichées",
    texteComplet(c).indexOf(T("github.missionCreee", { branche: "coord/missions/m1", pr: 12 })) !== -1);
  reponses["*"] = { statut: 200, corps: { branche: "coord/missions/m1-reprise-1", statut: "REPRISE", chemin: "coord/missions/m1/mission.md" } };
  clic(chercher(c, parLibelle(T("github.missionPublier"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("M3 REPRISE affichée (divergence, pas de force push)",
    texteComplet(c).indexOf(T("github.missionReprise", { branche: "coord/missions/m1-reprise-1", chemin: "coord/missions/m1/mission.md" })) !== -1);
  /* code serveur inconnu → message générique (§4.3). */
  champMission.value = "m2";
  reponses["*"] = { statut: 503, corps: { code: "CODE_NOUVEAU", motif: "" } };
  clic(chercher(c, parLibelle(T("github.missionCreer"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("M4 code inconnu → message générique, bouton réactivé",
    texteComplet(c).indexOf(T("github.erreur.inattendue")) !== -1 &&
    !chercher(c, parLibelle(T("github.missionCreer"))).disabled);


  /* --- M-COORD-FGH-02 : éditeur, secrets, navigateur, suivi -------- */

  /* F1 : éditeur complet (chemin par défaut mission.md, contenu, message). */
  reponses = { "*": partage("", 30, 0) };
  c = await ecran();
  const champChemin = chercher(c, parId("github-chemin"));
  const zoneContenu = chercher(c, parId("github-contenu"));
  const champMessage = chercher(c, parId("github-message"));
  verifie("F1 éditeur complet (chemin/contenu/message, défaut mission.md)",
    !!champChemin && champChemin.value === "mission.md" &&
    !!zoneContenu && !!champMessage);

  /* F2 : secret apparent → SECRET_CLIENT, aucun POST. */
  chercher(c, parId("github-mission")).value = "m3";
  zoneContenu.value = "clé = ghp_abc1234567890";
  appels = [];
  clic(chercher(c, parLibelle(T("github.missionPublier"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F2 SECRET_CLIENT bloquant, aucun POST",
    texteComplet(c).indexOf(T("github.erreur.SECRET_CLIENT")) !== -1 && appels.length === 0);

  /* F3 : chemin invalide (..) → CHEMIN_INVALIDE local, aucun POST. */
  zoneContenu.value = "texte propre";
  champChemin.value = "../hors";
  appels = [];
  clic(chercher(c, parLibelle(T("github.missionPublier"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F3 CHEMIN_INVALIDE local, aucun POST",
    texteComplet(c).indexOf(T("github.erreur.CHEMIN_INVALIDE")) !== -1 && appels.length === 0);

  /* F4 : publication nominale → chemin complet, contenu, message par défaut. */
  champChemin.value = "rapports/note.md";
  champMessage.value = "";
  appels = [];
  reponses = { "*": { statut: 200, corps: { chemin: "coord/missions/m3/rapports/note.md", branche: "coord/missions/m3" } } };
  clic(chercher(c, parLibelle(T("github.missionPublier"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  const corpsF4 = appels.map(function (a) { return a.corps || ""; }).
    join(" ") || "";
  verifie("F4 POST /api/github/pousser : chemin complet, contenu, message par défaut",
    appels.some(function (a) { return a.chemin === "/api/github/pousser"; }) &&
    corpsF4.indexOf("coord/missions/m3/rapports/note.md") !== -1 &&
    corpsF4.indexOf("texte propre") !== -1 &&
    corpsF4.indexOf("COORD : m3") !== -1);
  verifie("F4b missionPubliee affichée avec le chemin",
    texteComplet(c).indexOf(T("github.missionPubliee", { chemin: "coord/missions/m3/rapports/note.md", branche: "coord/missions/m3" })) !== -1);

  /* F5 : navigateur de fichiers (racine, sous-dossier, parent). */
  reponses = {
    "/api/github/partage": partage("", 30, 0),
    "/api/github/arbre?chemin=coord%2Fmissions": { statut: 200, corps: { entrees: [] } },
    "/api/github/arbre?chemin=coord": { statut: 200, corps: { entrees: [
      { type: "dossier", nom: "missions" },
      { type: "fichier", nom: "spec.md", taille_octets: 40, url: "https://github.com/alice/travail/blob/main/coord/spec.md" }
    ] } },
    "/api/github/arbre?chemin=": { statut: 200, corps: { entrees: [
      { type: "dossier", nom: "coord" },
      { type: "fichier", nom: "README.md", taille_octets: 12 }
    ] } },
    "*": { statut: 200, corps: {} }
  };
  c = await ecran();
  clic(chercher(c, parLibelle(T("github.fichiersBouton"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F5a arbre racine affiché (dossier + fichier + lien Voir)",
    texteComplet(c).indexOf("📁 coord") !== -1 &&
    texteComplet(c).indexOf("📄 README.md (12 o)") !== -1 &&
    texteComplet(c).indexOf("📄 spec.md") === -1);
  clic(chercher(c, function (n) { return n.tagName === "button" && (n.textContent || "") === "📁 coord"; }));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F5b sous-dossier ouvert (fil ariane /coord, spec.md, lien)",
    texteComplet(c).indexOf(T("github.fichiersChemin", { chemin: "/coord" })) !== -1 &&
    texteComplet(c).indexOf("📄 spec.md (40 o)") !== -1 &&
    texteComplet(c).indexOf("missions") !== -1);
  clic(chercher(c, function (n) { return n.tagName === "button" && (n.textContent || "").indexOf(T("github.fichiersParent")) !== -1; }));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F5c retour au dossier parent (fil ariane racine)",
    texteComplet(c).indexOf(T("github.fichiersChemin", { chemin: "/" })) !== -1 &&
    texteComplet(c).indexOf("📄 README.md (12 o)") !== -1);

  /* F6 : erreur de lecture du navigateur → non bloquante, écran intact. */
  reponses = {
    "/api/github/partage": partage("", 30, 0),
    "/api/github/arbre?chemin=": { statut: 404, corps: { code: "DOSSIER_ABSENT", motif: "introuvable" } },
    "*": { statut: 200, corps: {} }
  };
  c = await ecran();
  clic(chercher(c, parLibelle(T("github.fichiersBouton"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F6 DOSSIER_ABSENT affiché, éditeur toujours présent",
    texteComplet(c).indexOf(T("github.erreur.DOSSIER_ABSENT")) !== -1 &&
    !!chercher(c, parId("github-contenu")));

  /* F7 : suivi des missions + état PR + pré-remplissage. */
  reponses = {
    "/api/github/partage": partage("", 30, 0),
    "/api/github/arbre?chemin=coord%2Fmissions": { statut: 200, corps: { entrees: [
      { type: "dossier", nom: "m1" },
      { type: "dossier", nom: "m2" }
    ] } },
    "/api/github/pr?branche=coord%2Fmissions%2Fm1": { statut: 200, corps: { etat: "OUVERTE", url: "https://github.com/alice/travail/pull/21" } },
    "/api/github/pr?branche=coord%2Fmissions%2Fm2": { statut: 200, corps: { etat: "FUSIONNEE" } },
    "*": { statut: 200, corps: {} }
  };
  c = await ecran();
  clic(chercher(c, parLibelle(T("github.suiviCharger"))));
  await new Promise(function (r) { setTimeout(r, 30); });
  const badgeF7 = chercher(c, function (n) { return classesDe(n).indexOf("badge-etat") !== -1 && classesDe(n).indexOf("orange") !== -1; });
  verifie("F7a suivi : missions listées, états PR (OUVERTE orange, FUSIONNEE vert)",
    !!badgeF7 && texteComplet(c).indexOf("FUSIONNEE") !== -1 &&
    texteComplet(c).indexOf("m1") !== -1 && texteComplet(c).indexOf("m2") !== -1);
  clic(chercher(c, parLibelle(T("github.suiviPublier"))));
  verifie("F7b pré-remplissage éditeur (mission + contenu modèle)",
    chercher(c, parId("github-mission")).value === "m1" &&
    chercher(c, parId("github-contenu")).value.indexOf("# m1") === 0);

  /* F8 : suivi vide → message dédié, non bloquant. */
  reponses = {
    "/api/github/partage": partage("", 30, 0),
    "/api/github/arbre?chemin=coord%2Fmissions": { statut: 200, corps: { entrees: [] } },
    "*": { statut: 200, corps: {} }
  };
  c = await ecran();
  clic(chercher(c, parLibelle(T("github.suiviCharger"))));
  await new Promise(function (r) { setTimeout(r, 10); });
  verifie("F8 suivi vide : message dédié, éditeur intact",
    texteComplet(c).indexOf(T("github.suiviVide")) !== -1 &&
    !!chercher(c, parId("github-chemin")));

  console.log("");
  if (echecs.length === 0) {
    console.log("GITHUB_UI_OK (" + compteur + " verifications)");
  } else {
    console.error("GITHUB_UI_ECHECS : " + echecs.join(", "));
    process.exit(1);
  }
})().catch(function (e) { console.error("GITHUB_UI_ECHECS : " + (e && e.stack ? e.stack : String(e))); process.exit(1); });
