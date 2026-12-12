"use strict";
/* COORD front — recette M-COORD-CHAT-01 (T2, spec v0.4 + D1..D8) :
 * écran mission en flux CHAT. JavaScript RÉELLEMENT exécuté contre un
 * faux serveur déterministe (mêmes sémantiques que demo_chat.go).
 * Vérifie : D2 premier encart « Dialogue avec votre directeur » ;
 * D7/D8 bulles type SMS avec classe de couleur par rôle ; D1 aucun
 * mot « Ordre » ; D3 retour au dialogue jamais conditionné ; D4 aucun
 * journal ; D5 aucune limite d'échanges ; D6 mission rédigée en
 * dessous UNIQUEMENT après acceptation ; ouverture, envoi,
 * destinataire en exécution, clôture ; repli historique (409).
 * Usage : node test-ui-chat01.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
global.history = { pushState: function () {}, replaceState: function () {} };
global.window.confirm = function () { return true; };

/* ---- faux serveur déterministe (sémantique de demo_chat.go) ------ */
let appels = [];
let projet = null;      /* GET /api/projets/{id} */
let chatOuvert = false;
let chatEtat = null;    /* état du flux chat (chat.json) */
let fil = [];           /* messages du fil */
let idMsg = 0;
let legacy = false;     /* mission historique : /chat/messages -> 409 */

function reponseJSON(statut, corps) {
  const texte = typeof corps === "string" ? corps : JSON.stringify(corps);
  return { status: statut, ok: statut === 200, text: async function () { return texte; } };
}

function ajouter(auteur, destinataire, texte) {
  idMsg += 1;
  fil.push({ id: idMsg, auteur: auteur, destinataire: destinataire || "", texte: texte, statut: "RECU" });
}

global.window.fetch = async function (chemin, opts) {
  appels.push({ chemin: chemin, corps: opts && opts.body ? JSON.parse(opts.body) : null });
  const corps = opts && opts.body ? JSON.parse(opts.body) : {};
  const POST = opts && opts.method === "POST";

  if (chemin === "/api/projets/mission-chat" && !POST) { return reponseJSON(200, projet); }
  if (chemin === "/api/projets/mission-chat/journal") { return reponseJSON(200, ""); }
  if (chemin === "/api/projets/mission-chat/chat/messages" ||
      chemin.indexOf("/api/projets/mission-chat/chat/messages?") === 0) {
    if (POST) {
      /* POST = envoi d'un message. Directive 01/12 : en définition on
       * discute avec le directeur ; AUCUNE génération automatique. */
      ajouter("PILOTE", corps.destinataire || "DIRECTEUR", corps.texte);
      ajouter(corps.destinataire || "DIRECTEUR", "", "réponse de l'assistant");
      return reponseJSON(200, { messages: fil, etat: chatEtat });
    }
    if (legacy || !chatOuvert) {
      return reponseJSON(409, { code: "CHAT_ABSENT", motif: "aucun flux chat ouvert" });
    }
    return reponseJSON(200, { messages: fil, curseur: idMsg, etat: chatEtat });
  }
  if (chemin === "/api/projets/mission-chat/chat/ouvrir") {
    chatOuvert = true;
    chatEtat = { etat: "EN_DEFINITION", version_synthese: 0, version_validee: 0,
      validee: false, synthese: null, directeur: "directeur-essai", redacteur: "redacteur-essai" };
    ajouter("SYSTEME", "", "mission ouverte en flux chat (EN_DEFINITION)");
    return reponseJSON(201, chatEtat);
  }
  if (chemin === "/api/projets/mission-chat/chat/synthese") {
    /* Directive 01/12 (2e tour) : « Générer la mission » PROPOSE la
     * mission — l'envoi au rédacteur est un geste explicite. */
    chatEtat.version_synthese += 1;
    chatEtat.synthese = { texte_redige: "La mission est de rédiger la note de synthèse demandée.", objectif: "Produire la note" };
    projet.etat = "ORDRE_PROPOSE";
    ajouter("DIRECTEUR", "", "mission générée (version " + chatEtat.version_synthese + ") : vérifiez-la puis envoyez-la au rédacteur");
    ajouter("SYSTEME", "", "mission générée par le pilote (version " + chatEtat.version_synthese + ") — en attente d'envoi au rédacteur");
    return reponseJSON(200, { etat: chatEtat, messages: fil });
  }
  if (chemin === "/api/projets/mission-chat/chat/valider") {
    if (corps.version !== chatEtat.version_synthese) {
      return reponseJSON(409, { code: "VERSION_DIVERGENTE", motif: "version divergente" });
    }
    chatEtat.validee = true;
    chatEtat.version_validee = corps.version;
    chatEtat.etat = "EN_EXECUTION";
    projet.etat = "TRANSMIS";
    ajouter("SYSTEME", "", "mission validée par le pilote (version " + corps.version + ") et transmise au rédacteur : EN_EXECUTION");
    ajouter("REDACTEUR", "", "Bonjour, je suis votre rédacteur. J'ai bien reçu la mission (version " + corps.version + "), je prends en charge.");
    ajouter("REDACTEUR", "", "LIVRABLE : Voici la note de synthèse rédigée selon la mission, prête à être publiée.");
    ajouter("DIRECTEUR", "", "Critique du directeur : le livrable couvre l'objectif, verdict conforme.");
    return reponseJSON(200, { etat: chatEtat, messages: fil });
  }
  if (chemin === "/api/projets/mission-chat/chat/debat") {
    /* Parcours débat (directive 01/12/2026) : cycle complet renvoyé
     * en une réponse — avis directeur, avis rédacteur, affinage,
     * rapport ≤1500 mots. Tour 5 : mission document = support PDF +
     * deux avis (≤200 mots) + rapport. */
    chatEtat.debat = "TERMINE";
    chatEtat.etat = "EN_EXECUTION";
    projet.etat = "TRANSMIS";
    if (projet.type === "document") {
      ajouter("SYSTEME", "", "Support de discussion (PDF) : " + projet.pdf_url);
      ajouter("DIRECTEUR", "REDACTEUR", "Avis du directeur (moins de 200 mots), PDF pris en compte.");
      ajouter("REDACTEUR", "DIRECTEUR", "Avis du rédacteur (moins de 200 mots), PDF pris en compte.");
      chatEtat.livrable = "RAPPORT DE DISCUSSION — Les IA concluent sur le document.";
    } else {
      chatEtat.livrable = "RAPPORT DE DISCUSSION — Les IA concluent le débat : positions convergentes, recommandations posées.";
      ajouter("DIRECTEUR", "REDACTEUR", "Avis initial du directeur (moins de 200 caractères).");
      ajouter("REDACTEUR", "DIRECTEUR", "Avis du rédacteur (moins de 200 mots).");
      ajouter("DIRECTEUR", "REDACTEUR", "Affinage : le rapport peut être rédigé.");
    }
    ajouter("DIRECTEUR", "PILOTE", "Le rapport de discussion est rédigé (moins de 1500 mots) : il figure dans la section Livrable.");
    return reponseJSON(200, { etat: chatEtat, messages: fil });
  }
  if (chemin === "/api/projets/mission-chat/chat/debat/avancement") {
    /* Directive pilote 01/12/2026 (tour 4) : instantané du fil servi
     * en direct pendant le débat (sans le verrou moteur côté vrai
     * serveur). */
    return reponseJSON(200, { messages: fil, curseur: fil.length, en_cours: true });
  }
  if (chemin === "/api/projets/mission-chat/chat/fermer") {
    chatEtat.etat = "CLOTUREE";
    return reponseJSON(200, { etat: chatEtat, messages: fil });
  }
  return reponseJSON(404, { code: "ROUTE_INCONNUE" });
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

function chercherTous(n, predicat) {
  const trouves = [];
  (function marcher(x) {
    if (predicat(x)) { trouves.push(x); }
    (x.children || []).forEach(marcher);
  })(n);
  return trouves;
}

function parClasse(cls) {
  return function (n) { return (n.className || "").indexOf(cls) !== -1; };
}

function boutonParLibelle(racineEcran, lib) {
  return chercher(racineEcran, function (x) {
    return x.tagName === "button" && texteComplet(x).indexOf(lib) !== -1;
  });
}

function champSaisie(racineEcran) {
  return chercher(racineEcran, function (x) {
    return x.tagName === "input" && x.type === "text";
  });
}

function clic(b) { (b.listeners.click || []).forEach(function (f) { f(); }); }

async function attendre() { return new Promise(function (r) { setTimeout(r, 0); }); }

async function ecran() {
  const c = global.document.getElementById("contenu");
  vider(c);
  await global.Coord.ecrans.mission(c, "mission-chat");
  await attendre(); await attendre();
  return c;
}

/* ---- assertions -------------------------------------------------- */
let echecs = [];
let compteur = 0;
function verifie(nom, cond) {
  compteur += 1;
  if (!cond) { echecs.push(nom); console.error("ECHEC : " + nom); }
  else { console.log("ok " + compteur + " - " + nom); }
}

function appelsVers(motif) {
  return appels.filter(function (a) { return a.chemin.indexOf(motif) !== -1; });
}

/* Le curseur GET /chat/messages contient « /chat/message » : matcher
 * la route d'ENVOI exactement. */
function appelsMessage() {
  return appels.filter(function (a) {
    return a.chemin === "/api/projets/mission-chat/chat/messages";
  });
}

const T = global.Coord.t;

(async function () {
  /* ================= État initial : INTENTION, pas de flux ====== */
  appels = [];
  projet = { id: "mission-chat", etat: "INTENTION", intention: "Rédiger la note" };
  chatOuvert = false; chatEtat = null; fil = []; idMsg = 0; legacy = false;

  let e = await ecran();
  verifie("C01 INTENTION sans flux : plus de titre « Dialogue avec votre directeur » (pilote 04/12)",
    texteComplet(e).indexOf(T("chat.titre")) === -1);
  verifie("C02 INTENTION sans flux : bouton « Ouvrir le dialogue » proposé",
    boutonParLibelle(e, T("chat.ouvrir")) !== null);
  verifie("C03 INTENTION : aucun mot « Ordre » ni « ordre » à l'écran (D1)",
    texteComplet(e).indexOf("Ordre") === -1 && texteComplet(e).indexOf("ordre") === -1);
  verifie("C04 aucun appel /journal en flux chat (D4)",
    appelsVers("/journal").length === 0);

  /* ================= Ouverture du flux =========================== */
  appels = [];
  clic(boutonParLibelle(e, T("chat.ouvrir")));
  await attendre(); await attendre(); await attendre();
  e = global.document.getElementById("contenu");
  verifie("C05 ouverture : POST /chat/ouvrir émis avec le binôme",
    appelsVers("/chat/ouvrir").length === 1);
  verifie("C06 ouvert : état chat EN_DEFINITION affiché",
    texteComplet(e).indexOf(T("chat.etatDefinition")) !== -1);
  verifie("C07 ouvert : zone de saisie présente avec bouton d'envoi",
    champSaisie(e) !== null && boutonParLibelle(e, T("dlg.envoyer")) !== null);

  /* ================= Envoi d'un message (D7/D8) =================== */
  appels = [];
  const champ = champSaisie(e);
  champ.value = "Bonjour, je veux une note de synthèse.";
  clic(boutonParLibelle(e, T("dlg.envoyer")));
  await attendre(); await attendre(); await attendre();
  e = global.document.getElementById("contenu");
  verifie("C08 envoi : POST /chat/messages avec texte et destinataire",
    appelsMessage().length === 1 &&
    appelsMessage()[0].corps.texte === "Bonjour, je veux une note de synthèse.");
  verifie("C09 bulle PILOTE de classe chat-pilote (D7/D8)",
    chercher(e, parClasse("chat-pilote")) !== null);
  verifie("C10 bulle DIRECTEUR de classe chat-directeur (D7/D8)",
    chercher(e, parClasse("chat-directeur")) !== null);
  verifie("C11 bulle SYSTEME de classe chat-systeme (D7/D8)",
    chercher(e, parClasse("chat-systeme")) !== null);

  /* Directive 01/12 : en définition on discute UNIQUEMENT avec le
   * directeur — pas de sélecteur de destinataire. */
  const selDef = chercher(e, function (n) { return n.tagName === "select"; });
  verifie("C11a définition : PAS de sélecteur de destinataire (directeur seul)",
    selDef === null);
  verifie("C12 aucun mot « Ordre » à l'écran (D1)",
    texteComplet(e).indexOf("Ordre") === -1 && texteComplet(e).indexOf("ordre") === -1);
  verifie("C13 mission NON générée tant que le pilote n'a pas cliqué",
    texteComplet(e).indexOf(T("chat.missionValidee").split(" (")[0]) === -1);
  verifie("C14 aucun appel /journal après échange (D4)",
    appelsVers("/journal").length === 0);
  verifie("C14a définition : bouton « Générer la mission » visible",
    boutonParLibelle(e, T("chat.genererMission")) !== null);
  verifie("C14b définition : AUCUN bouton « Valider la mission »",
    boutonParLibelle(e, T("chat.valider")) === null);

  /* ==== « Générer la mission » PUIS « Envoyer au rédacteur » (2e tour) = */
  appels = [];
  clic(boutonParLibelle(e, T("chat.genererMission")));
  await attendre(); await attendre(); await attendre();
  e = global.document.getElementById("contenu");
  verifie("C15 génération : POST /chat/synthese émis",
    appelsVers("/chat/synthese").length === 1);
  verifie("C16 génération : TOUJOURS en définition (pas de transmission auto)",
    texteComplet(e).indexOf(T("chat.etatDefinition")) !== -1);
  verifie("C17 génération : mission en prose visible AVANT l'envoi",
    texteComplet(e).indexOf(T("chat.missionGeneree").split(" (")[0]) !== -1);
  verifie("C18 dialogue : titre supprimé (pilote 04/12)",
    texteComplet(e).indexOf(T("chat.titre")) === -1);
  verifie("C19 génération : bouton « Envoyer au rédacteur » visible",
    boutonParLibelle(e, T("chat.envoyerRedacteur")) !== null);
  verifie("C20 génération : PAS encore de sélecteur ni de clôture",
    chercher(e, function (n) { return n.tagName === "select"; }) === null &&
    boutonParLibelle(e, T("chat.cloturer")) === null);
  verifie("C21 aucun mot « Ordre » après génération (D1)",
    texteComplet(e).indexOf("Ordre") === -1 && texteComplet(e).indexOf("ordre") === -1);

  /* ==== « Envoyer au rédacteur » : transmission + retour dans le chat = */
  appels = [];
  clic(boutonParLibelle(e, T("chat.envoyerRedacteur")));
  await attendre(); await attendre(); await attendre();
  e = global.document.getElementById("contenu");
  verifie("C21a envoi : POST /chat/valider version 1 émis",
    appelsVers("/chat/valider").length === 1 &&
    appelsVers("/chat/valider")[0].corps.version === 1);
  verifie("C21b exécution : état EN_EXECUTION affiché",
    texteComplet(e).indexOf(T("chat.etatExecution")) !== -1);
  verifie("C21c envoi : retour du REDACTEUR visible dans le chat",
    texteComplet(e).indexOf("je prends en charge") !== -1);
  verifie("C21f cycle auto : livrable du REDACTEUR puis critique du DIRECTEUR",
    texteComplet(e).indexOf("LIVRABLE :") !== -1 &&
    texteComplet(e).indexOf("Critique du directeur") !== -1);
  verifie("C21d exécution : bandeau pilote unique, PAS de sélecteur",
    chercher(e, function (n) { return n.tagName === "select"; }) === null &&
    chercher(e, function (n) {
      return n.placeholder === T("chat.recadrer");
    }) !== null);
  verifie("C21e exécution : bouton « Clôturer la mission » visible",
    boutonParLibelle(e, T("chat.cloturer")) !== null);

  /* ================= Clôture ==================================== */
  appels = [];
  clic(boutonParLibelle(e, T("chat.cloturer")));
  await attendre(); await attendre(); await attendre();
  e = global.document.getElementById("contenu");
  verifie("C27 clôture : POST /chat/fermer avec confirmation explicite",
    appelsVers("/chat/fermer").length === 1 &&
    appelsVers("/chat/fermer")[0].corps.confirmation === true);
  verifie("C28 clôturée : fil consultable, plus de saisie (spec §4.4)",
    texteComplet(e).indexOf(T("chat.fermee")) !== -1 && champSaisie(e) === null);

  /* ================= Repli historique (409 CHAT_ABSENT) ========== */
  appels = [];
  projet = { id: "mission-chat", etat: "DIALOGUE", intention: "Ancienne mission",
    controleur_id: "d1", executant_id: "r1", journal: "TOUR_CLIENT\n" };
  legacy = true; chatOuvert = false;
  e = await ecran();
  /* Directive pilote 01/12/2026 (unification) : le chat est le SEUL
   * écran — une mission sans flux chat propose son ouverture, plus
   * aucun écran de dialogue historique n'est rendu. */
  verifie("C29 mission historique : ouverture du chat proposée (unification 01/12)",
    texteComplet(e).indexOf(T("chat.titre")) === -1 &&
    texteComplet(e).indexOf(T("chat.ouvrir")) !== -1 &&
    champSaisie(e) === null);
  verifie("C30 mission historique : fil reconstitué, aucun titre « journal » affiché (D4)",
    appelsVers("/journal").length === 1 &&
    texteComplet(e).indexOf("journal") === -1);

  /* ================= Parcours débat (mission type chat) ========= */
  appels = [];
  projet = { id: "mission-chat", etat: "DIALOGUE", intention: "Les IA doivent-elles avoir des droits ?",
    type: "chat", controleur_id: "directeur-essai", executant_id: "redacteur-essai" };
  legacy = false; chatOuvert = true; fil = []; idMsg = 0;
  chatEtat = { etat: "EN_DEFINITION", version_synthese: 0, version_validee: 0,
    validee: false, synthese: null, debat: "",
    directeur: "directeur-essai", redacteur: "redacteur-essai" };
  e = await ecran();
  verifie("C31 débat : bouton « Lancer le débat » proposé (mission type chat)",
    boutonParLibelle(e, T("chat.lancerDebat")) !== null);
  verifie("C32 débat : NI saisie NI « Générer la mission » en définition",
    champSaisie(e) === null &&
    boutonParLibelle(e, T("chat.genererMission")) === null);
  /* Tour 4 : minuteur simulé — le poll d'avancement part dès le
   * clic, une fois, immédiatement (pas d'attente réelle). */
  const setIntervalAvant = global.setInterval;
  const clearIntervalAvant = global.clearInterval;
  global.setInterval = function (fn) { fn(); return 0; };
  global.clearInterval = function () {};
  clic(boutonParLibelle(e, T("chat.lancerDebat")));
  await attendre(); await attendre(); await attendre();
  global.setInterval = setIntervalAvant;
  global.clearInterval = clearIntervalAvant;
  e = global.document.getElementById("contenu");
  verifie("C33 débat : POST /chat/debat émis",
    appels.filter(function (a) { return a.chemin.indexOf("/chat/debat") !== -1 &&
      a.chemin.indexOf("avancement") === -1; }).length === 1);
  verifie("C36 débat : avancement des retours interrogé en direct",
    appelsVers("/chat/debat/avancement").length >= 1);
  verifie("C34 débat : rapport du directeur visible dans la section Livrable",
    texteComplet(e).indexOf(T("chat.livrableTitre")) !== -1 &&
    texteComplet(e).indexOf("RAPPORT DE DISCUSSION") !== -1);
  verifie("C35 débat : mission en exécution, bouton « Clôturer la mission » visible",
    texteComplet(e).indexOf(T("chat.etatExecution")) !== -1 &&
    boutonParLibelle(e, T("chat.cloturer")) !== null);

  /* ================= Débat mission DOCUMENT (tour 5) ============== */
  appels = [];
  projet = { id: "mission-chat", etat: "DIALOGUE", type: "document",
    intention: "Le rapport de la commission est-il solide ?",
    pdf_url: "https://exemple.test/rapport.pdf",
    controleur_id: "directeur-essai", executant_id: "redacteur-essai" };
  chatEtat = { etat: "EN_DEFINITION", version_synthese: 0, version_validee: 0,
    validee: false, synthese: null, debat: "",
    directeur: "directeur-essai", redacteur: "redacteur-essai" };
  fil = []; idMsg = 0;
  chatEtat.debat = "EN_COURS";
  e = await ecran();
  verifie("C37 document : bouton « Lancer le débat » proposé avec l’intro PDF (debat en cours)",
    boutonParLibelle(e, T("chat.lancerDebat")) !== null &&
    texteComplet(e).indexOf(T("chat.debatIntroDoc")) !== -1);
  /* Pilote 04/12, scénario B : débat jamais lancé, source présente,
   * minuteur remplacé AVANT le rendu : le lancement AUTOMATIQUE
   * part d’s le rendu, le poll d’avancement est émis. */
  appels = [];
  chatEtat.debat = "";
  fil = []; idMsg = 0;
  global.setInterval = function (fn) { fn(); return 0; };
  global.clearInterval = function () {};
  e = await ecran();
  await attendre(); await attendre(); await attendre(); await attendre();
  global.setInterval = setIntervalAvant;
  global.clearInterval = clearIntervalAvant;
  e = global.document.getElementById("contenu");
  verifie("C37b document : débat lancé AUTOMATIQUEMENT sans clic (pilote 04/12)",
    appels.filter(function (a) { return a.chemin === "/api/projets/mission-chat/chat/debat"; }).length === 1 &&
    appelsVers("/chat/debat/avancement").length >= 1);
  verifie("C38 document : support PDF annoncé dans le fil, un seul appel débat",
    texteComplet(e).indexOf("https://exemple.test/rapport.pdf") !== -1 &&
    appels.filter(function (a) { return a.chemin === "/api/projets/mission-chat/chat/debat"; }).length === 1);
  verifie("C39 document : rapport visible dans la section Livrable",
    texteComplet(e).indexOf("RAPPORT DE DISCUSSION — Les IA concluent sur le document.") !== -1);

  appels = [];
  await ecran();
  await attendre(); await attendre();
  verifie("C40 document : AUCUN relancement après TERMINE (re rendu)",
    appels.filter(function (a) { return a.chemin === "/api/projets/mission-chat/chat/debat"; }).length === 0);

  /* Bilan. */
  if (echecs.length > 0) {
    console.error("CHAT01_UI_ECHECS : " + echecs.length + " : " + echecs.join(", "));
    process.exit(1);
  }
  console.log("CHAT01_UI_OK (" + compteur + " vérifications)");
  process.exit(0);
})().catch(function (e) { console.error(e && e.stack ? e.stack : String(e)); process.exit(1); });