"use strict";
/* COORD front — recette M-COORD-MODE-LOCAL-FRONT-01 (carte + page
 * « Étude sur répertoire », SPEC-MODE-LOCAL-01 v0.4). Vérifie :
 *  - l'écran outils porte la carte « Étude sur répertoire » en tête,
 *    logo explorateur, badge « Disponible » et bouton « Ouvrir » ;
 *  - le clic ouvre la page /modelocal (titre, 3 répertoires,
 *    parcours en 8 étapes, promesse des 2 dossiers) ;
 *  - la page est statique : aucune requête API émise ;
 *  - le bouton « Retour » ramène aux outils.
 * Usage : node test-ui-modelocal01.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));
global.history = { pushState: function () {}, replaceState: function () {} };

let appels = [];
global.window.fetch = async function (chemin) {
  appels.push(chemin);
  const texte = JSON.stringify({});
  return { status: 200, ok: true, text: async function () { return texte; } };
};

const html = fs.readFileSync(path.join(racine, "index.html"), "utf8");
const motifScript = /<script(?:\s+src="([^"]+)")?[^>]*>([\s\S]*?)<\/script>/g;
let m;
while ((m = motifScript.exec(html)) !== null) {
  if (m[1]) { (0, eval)(fs.readFileSync(path.join(racine, m[1].split("?")[0]), "utf8")); }
  else if (m[2] && m[2].indexOf("Coord.demarrer") === -1 && m[2].trim() !== "") { (0, eval)(m[2]); }
}

function texteComplet(n) {
  let s = n.textContent || "";
  if (n.text !== undefined) { s += n.text; }
  (n.children || []).forEach(function (c) { s += " " + texteComplet(c); });
  return s;
}
function chercherTous(n, predicat, acc) {
  acc = acc || [];
  if (predicat(n)) { acc.push(n); }
  (n.children || []).forEach(function (c) { chercherTous(c, predicat, acc); });
  return acc;
}

let echecs = 0;
function verifier(cond, message) {
  if (cond) { console.log("PASS : " + message); }
  else { echecs++; console.log("ECHEC : " + message); }
}

(async function () {
  /* 1. Écran outils : la carte en tête de grille. */
  let contenu = global.document.getElementById("contenu");
  contenu.children.length = 0;
  await Coord.ecrans.outils(contenu);
  const cartes = chercherTous(contenu, function (n) { return String(n.className || "").indexOf("outils-carte") !== -1; });
  verifier(cartes.length >= 7, "au moins 7 cartes outils présentes (" + cartes.length + ")");
  const premiere = cartes[0];
  const texteCarte = texteComplet(premiere);
  verifier(texteCarte.indexOf(Coord.t("outils.modeLocal")) !== -1, "carte « Étude sur répertoire » en tête");
  verifier(texteCarte.indexOf(Coord.t("outils.disponible")) !== -1, "badge « Disponible » sur la carte");
  const logo = chercherTous(premiere, function (n) { return n.tagName === "img"; })[0];
  verifier(logo && logo.src.indexOf("logo-explorateur.svg") !== -1, "logo explorateur référencé");
  const bOuvrir = chercherTous(premiere, function (n) { return n.tagName === "button"; })[0];
  verifier(!!bOuvrir, "bouton « Ouvrir » présent sur la carte");

  /* 1bis. M-COORD-MODE-LOCAL-FRONT-02 : encart « Analyse documentaire en local ». */
  const encart = chercherTous(contenu, function (n) { return String(n.className || "").indexOf("outils-encart") !== -1; })[0];
  verifier(!!encart, "encart « Analyse documentaire en local » présent");
  const texteEncart = encart ? texteComplet(encart) : "";
  verifier(texteEncart.indexOf(Coord.t("outils.encartLocal.titre")) !== -1, "titre de l’encart affiché");
  verifier(texteEncart.indexOf(Coord.t("outils.encartLocal.texte")) !== -1, "texte de l’encart affiché");
  const bEncart = encart ? chercherTous(encart, function (n) { return n.tagName === "button"; })[0] : null;
  verifier(!!bEncart, "bouton de l’encart présent");

  /* 2. Clic : navigation vers /modelocal, page rendue, aucune API. */
  bOuvrir.listeners.click[0]();
  contenu.children.length = 0;
  await Coord.ecrans.modelocal(contenu);
  const page = texteComplet(contenu);
  verifier(page.indexOf(Coord.t("modelocal.titre")) !== -1, "titre de la page");
  verifier(page.indexOf(Coord.t("modelocal.entree")) !== -1, "répertoire dentrée affiché");
  verifier(page.indexOf(Coord.t("modelocal.sortie")) !== -1, "répertoire de sortie affiché");
  verifier(page.indexOf(Coord.t("modelocal.trace")) !== -1, "répertoire de trace affiché");
  const etapes = chercherTous(contenu, function (n) { return String(n.className || "").indexOf("modelocal-etapes") !== -1; })[0];
  verifier(!!etapes && etapes.children.length === 8, "parcours en 8 étapes");
  verifier(page.indexOf(Coord.t("modelocal.promesse")) !== -1, "promesse des 2 dossiers affichée");
  const horsEntete = appels.filter(function (c) { return c.indexOf("/api/session") === -1 && c.indexOf("/api/auth/google/etat") === -1 && c.indexOf("/api/auth/github/etat") === -1 && c.indexOf("/api/console/etat") === -1; });
  verifier(horsEntete.length === 0, "page statique : aucune requête API au-delà du rafraîchissement d’en-tête");

  /* 3. Bouton retour. */
  const bRetour = chercherTous(contenu, function (n) { return n.tagName === "button"; })[0];
  verifier(!!bRetour, "bouton « Retour aux missions & outils » présent");

  /* 4. M-COORD-MODE-LOCAL-FRONT-04 : assistant de préparation. */
  const assistant = chercherTous(contenu, function (n) { return String(n.className || "").indexOf("modelocal-assistant") !== -1; })[0];
  verifier(!!assistant, "assistant de préparation présent");
  const boutonsAssistant = assistant ? chercherTous(assistant, function (n) { return n.tagName === "button"; }) : [];
  verifier(boutonsAssistant.length === 4, "quatre boutons dans l'assistant (entrée, drive, message, lancer) (" + boutonsAssistant.length + ")");
  const texteAssistant = texteComplet(contenu);
  verifier(texteAssistant.indexOf(Coord.t("modelocal.assistant.titre")) !== -1, "titre de l'assistant affiché");
  verifier(texteAssistant.indexOf(Coord.t("modelocal.assistant.etape1")) !== -1, "étape répertoire d'entrée affichée");
  verifier(texteAssistant.indexOf(Coord.t("modelocal.assistant.etape3")) !== -1, "étape IA d'analyse affichée");
  verifier(texteAssistant.indexOf(Coord.t("modelocal.assistant.iaAucune")) !== -1, "message « aucune IA active » affiché (réponse vide du stub)");
  verifier(appels.some(function (c) { return c.indexOf("/api/console/etat") !== -1; }), "IA actives chargées depuis /api/console/etat");
  const bLancerRecette = boutonsAssistant[boutonsAssistant.length - 1];
  verifier(!!bLancerRecette && bLancerRecette.disabled === true, "bouton « Lancer l'analyse » désactivé tant que rien n'est choisi");

  /* 5. M-COORD-MODE-LOCAL-UPLOAD-01 : envoi de l'étude (API mockée). */
  if (!global.URL.createObjectURL) { global.URL.createObjectURL = function () { return "blob:temoin"; }; }
  const seam = global.window.CoordModeLocal;
  verifier(!!seam, "seam CoordModeLocal exposé");
  seam.etat.entreeNom = "dossier-test";
  seam.etat.entreeFichiers = [];
  seam.etat.ia = { fournisseur: "mistral", nom: "Mistral" };
  seam.majEtats();
  verifier(bLancerRecette.disabled === false, "bouton « Lancer l'analyse » activé après les 2 choix");
  let corpsCapture = null;
  const fetchAvant = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    appels.push(chemin);
    if (chemin === "/api/modelocal/etude") {
      corpsCapture = options && options.body;
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ livrable_nom: "ANALYSE.md", livrable_contenu_base64: "Q09PUkQ=", trace: { moteur: "mistral", jetons_entree: 7 } }); } };
    }
    return fetchAvant(chemin, options);
  };
  bLancerRecette.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  verifier(appels.some(function (c) { return c === "/api/modelocal/etude"; }), "POST /api/modelocal/etude émis");
  verifier(!!corpsCapture && typeof corpsCapture.get === "function" && corpsCapture.get("id_moteur") === "mistral", "FormData porte id_moteur=mistral");
  const texteRecap = texteComplet(contenu);
  verifier(texteRecap.indexOf("ANALYSE.md") !== -1, "livrable livré et affiché");
  verifier(texteRecap.indexOf("TRACE _COORD") !== -1, "trace affichée");
  global.window.fetch = fetchAvant;

  /* 6. M-COORD-MODE-LOCAL-ENTRETIEN-01 : menu déroulant + discussion. */
  const fetchEtatAvant = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 2, octets: 1245, contenus: "FICHIER a.md :\nCONTENU A\n---\nFICHIER b.txt :\nCONTENU B", lus: 2, non_lus: [], fichiers: [{ nom: "a.md", type: "texte", octets: 1200, lu: true }, { nom: "b.txt", type: "texte", octets: 45, lu: true }] }); } };
    }
    if (chemin === "/api/console/etat") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ fournisseurs: [{ active: true, fournisseur: "mistral", nom: "Mistral", modele_teste: "mistral-large-latest" }] }); } };
    }
    return fetchEtatAvant(chemin, options);
  };
  contenu.children.length = 0;
  await Coord.ecrans.modelocal(contenu);
  /* M-COORD-MODE-LOCAL-VALID-01 : le scan serveur reste moqué après le rendu (le stub vide renverrait zéro contenus). */
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 2, octets: 1245, contenus: "FICHIER a.md :\nCONTENU A\n---\nFICHIER b.txt :\nCONTENU B", lus: 2, non_lus: [], fichiers: [{ nom: "a.md", type: "texte", octets: 1200, lu: true }, { nom: "b.txt", type: "texte", octets: 45, lu: true }] }); } };
    }
    return fetchEtatAvant(chemin, options);
  };
  const selectIa = chercherTous(contenu, function (n) { return n.tagName === "select"; })[0];
  verifier(!!selectIa, "menu déroulant des IA présent");
  verifier(!!selectIa && selectIa.children.length === 2, "menu déroulant : option par défaut + Mistral");
  if (selectIa) { selectIa.value = "mistral"; selectIa.listeners.change[0](); }
  const seam2 = global.window.CoordModeLocal;
  verifier(!!seam2 && seam2.etat.ia && seam2.etat.ia.fournisseur === "mistral", "choix dans le menu met à jour l'IA d'analyse");
  seam2.etat.entreeNom = "dossier-test";
  seam2.etat.nbEntree = 2;
  seam2.etat.entreeFichiers = [
    { name: "a.md", size: 1200, slice: function () { return { text: async function () { return "CONTENU A"; } }; }, text: async function () { return "CONTENU A"; } },
    { name: "b.txt", size: 45, slice: function () { return { text: async function () { return "CONTENU B"; } }; }, text: async function () { return "CONTENU B"; } }
  ];
  seam2.majEtats();
  await new Promise(function (res) { setTimeout(res, 30); });
  const texteOuverture = texteComplet(contenu);
  verifier(texteOuverture.indexOf(Coord.t("modelocal.assistant.ouvertureQuestion")) !== -1, "message d'ouverture local affiché (description répertoire + question)");
  verifier(texteOuverture.indexOf(Coord.t("modelocal.assistant.contenusCharges")) !== -1, "scan local : contenus chargés signalés dans l'ouverture");
  verifier(texteOuverture.indexOf("a.md") !== -1 && texteOuverture.indexOf("1.2 Ko") !== -1, "description locale : fichiers et taille totale affichées");
  verifier(seam2.etat.historique.length === 1 && seam2.etat.historique[0].role === "ia", "ouverture consignée dans l'historique local");
  const champMsg = chercherTous(contenu, function (n) { return n.tagName === "textarea"; })[0];
  verifier(!!champMsg, "champ de message de discussion présent");
  const boutonsTous = chercherTous(contenu, function (n) { return n.tagName === "button"; });
  const bMsg = boutonsTous.filter(function (b) { return b.textContent === Coord.t("modelocal.assistant.envoyerMessage"); })[0];
  verifier(!!bMsg, "bouton Envoyer de la discussion présent");
  let corpsMsgCapture = null;
  const fetchAvantMsg = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    appels.push(chemin);
    if (chemin === "/api/modelocal/entretien") {
      corpsMsgCapture = JSON.parse(options.body);
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ reponse: "REPONSE FACTICE IA", trace: { moteur: "mistral" } }); } };
    }
    return fetchAvantMsg(chemin, options);
  };
  champMsg.value = "Bonjour, cadrons l'etude.";
  bMsg.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  verifier(appels.some(function (c) { return c === "/api/modelocal/entretien"; }), "POST /api/modelocal/entretien émis");
  verifier(!!corpsMsgCapture && corpsMsgCapture.id_moteur === "mistral", "corps JSON porte id_moteur=mistral");
  verifier(!!corpsMsgCapture && corpsMsgCapture.historique.length >= 1, "historique transmis au serveur");
  verifier(!!corpsMsgCapture && String(corpsMsgCapture.description).indexOf("CONTENU A") !== -1 && String(corpsMsgCapture.description).indexOf("CONTENU B") !== -1, "scan local : contenus des fichiers transmis en DONNÉES dans la description");
  const texteDiscussion = texteComplet(contenu);
  verifier(texteDiscussion.indexOf("REPONSE FACTICE IA") !== -1, "réponse de l'IA affichée dans le fil");
  verifier(texteDiscussion.indexOf("Bonjour, cadrons l'etude.") !== -1, "message du pilote affiché dans le fil");
  verifier(seam2.etat.historique.length === 3, "historique local mis à jour (ouverture + pilote + ia)");

  /* 7. M-COORD-MODE-LOCAL-DRIVE-01 : répertoire Drive servi par le VPS. */
  let corpsDriveCapture = null;
  const fetchAvantDrive = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    appels.push(chemin);
    if (chemin === "/api/modelocal/drive/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 2, octets: 1450, fichiers: [{ nom: "note.txt", type: "texte", octets: 1200, lu: true }, { nom: "doc.docx", type: "office", octets: 250, lu: true }] }); } };
    }
    if (chemin === "/api/modelocal/etude-drive") {
      corpsDriveCapture = JSON.parse(options.body);
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ livrable_nom: "ANALYSE.md", livrable_contenu_base64: "Q09PUkQ=", livrable_drive: { id: "DEPOT-1", nom: "ANALYSE-temoin.docx" }, drive_erreur: null, trace: { moteur: "mistral", fichiers: 2 } }); } };
    }
    return fetchAvantDrive(chemin, options);
  };
  const boutonsAvantDrive = chercherTous(contenu, function (n) { return n.tagName === "button"; });
  const bDrive = boutonsAvantDrive.filter(function (b) { return b.textContent === Coord.t("modelocal.assistant.choisirDrive"); })[0];
  verifier(!!bDrive, "bouton Répertoire Drive dédié présent");
  bDrive.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  verifier(seam2.etat.sourceDrive === true, "source Drive activée après le scan serveur");
  verifier(seam2.etat.entreeNom === Coord.t("modelocal.assistant.driveSource") && seam2.etat.nbEntree === 2, "répertoire d'entrée Drive renseigné par le scan serveur");
  verifier(seam2.etat.entreeNoms && seam2.etat.entreeNoms.length === 2 && seam2.etat.entreeNoms[0].indexOf("note.txt") !== -1, "fichiers du scan serveur retenus dans l'état d'entrée");
  const bLancerDrive = chercherTous(contenu, function (n) { return n.tagName === "button"; }).filter(function (b) { return b.textContent === Coord.t("modelocal.assistant.lancer"); })[0];
  verifier(!!bLancerDrive && bLancerDrive.disabled === false, "bouton Lancer actif en mode Drive");
  bLancerDrive.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  verifier(appels.some(function (c) { return c === "/api/modelocal/etude-drive"; }), "POST /api/modelocal/etude-drive émis");
  verifier(!!corpsDriveCapture && corpsDriveCapture.id_moteur === "mistral", "corps JSON drive porte id_moteur=mistral");
  verifier(texteComplet(contenu).indexOf("ANALYSE.md") !== -1, "livrable drive affiché");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.livrableDrive")) !== -1 && texteComplet(contenu).indexOf("ANALYSE-temoin.docx") !== -1, "dépôt DOCX du livrable dans le Drive affiché");
  global.window.fetch = fetchAvantDrive;

  /* 8. M-COORD-MODE-LOCAL-VALID-01 : le serveur valide l'accessibilité
     du répertoire pour l'IA (scan serveur 0 EUR, pdf/docx inclus). */
  const fetchAvantVal = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 3, octets: 3000, contenus: "FICHIER a.md :\nCONTENU A", lus: 1, non_lus: ["jpg", "pdf"], fichiers: [{ nom: "a.md", type: "texte", octets: 1200, lu: true }, { nom: "b.pdf", type: "pdf", octets: 900, lu: false }, { nom: "c.jpg", type: "jpg", octets: 500, lu: false }] }); } };
    }
    return fetchAvantVal(chemin, options);
  };
  seam2.etat.sourceDrive = false;
  seam2.etat.entreeNom = "dossier-mixte";
  seam2.etat.nbEntree = 3;
  seam2.etat.entreeHandle = null;
  seam2.etat.entreeFichiers = [
    { name: "a.md", size: 1200 },
    { name: "b.pdf", size: 900 },
    { name: "c.jpg", size: 500 }
  ];
  await seam2.scan();
  verifier(seam2.etat.nbLisibles === 1 && seam2.etat.nbIgnores === 2, "scan serveur : 1 fichier lu, 2 non lus");
  verifier(seam2.etat.extensionsIgnores.join(",") === "jpg,pdf", "extensions non lues recensées (jpg, pdf)");
  verifier(seam2.etat.contenus.indexOf("CONTENU A") !== -1, "contenus extraits par le serveur retenus");
  seam2.majEntree();
  verifier(texteComplet(contenu).indexOf("1 " + Coord.t("modelocal.assistant.lusServeur")) !== -1, "résumé d'accessibilité affiché (fichiers lus par le serveur)");
  verifier(texteComplet(contenu).indexOf("2 " + Coord.t("modelocal.assistant.nonLus")) !== -1 && texteComplet(contenu).indexOf("pdf") !== -1, "fichiers non lus affichés avec leurs extensions");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.aucunContenu")) === -1, "pas d'alerte quand au moins un fichier est lisible");

  /* 8b. Répertoire sans aucun contenu lisible : alerte + envoi refusé. */
  const fetchAvantVal2 = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 2, octets: 2000, contenus: "", lus: 0, non_lus: ["jpg", "pdf"], fichiers: [{ nom: "rapport.pdf", type: "pdf", octets: 4000, lu: false }, { nom: "photo.jpg", type: "jpg", octets: 2000, lu: false }] }); } };
    }
    return fetchAvantVal2(chemin, options);
  };
  seam2.etat.entreeNom = "dossier-pdf";
  seam2.etat.nbEntree = 2;
  seam2.etat.entreeFichiers = [
    { name: "rapport.pdf", size: 4000 },
    { name: "photo.jpg", size: 2000 }
  ];
  await seam2.scan();
  seam2.majEntree();
  verifier(seam2.etat.contenus === "" && seam2.etat.nbLisibles === 0, "scan : aucun contenu lisible");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.aucunContenu")) !== -1, "alerte « aucun fichier lisible » affichée");
  const appelsEntretienAvant = appels.filter(function (c) { return c === "/api/modelocal/entretien"; }).length;
  champMsg.value = "analyse les documents.";
  bMsg.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  verifier(appels.filter(function (c) { return c === "/api/modelocal/entretien"; }).length === appelsEntretienAvant, "envoi refusé : aucun appel /entretien émis");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.envoiSansContenu")) !== -1, "message explicite d'envoi refusé affiché");
  champMsg.value = "";

  /* 8c. Mode Drive : compteur de fichiers lus par le serveur. */
  const fetchAvantVal3 = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/drive/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 3, octets: 3000, fichiers: [{ nom: "n.txt", type: "texte", octets: 10, lu: true }, { nom: "d.pdf", type: "pdf", octets: 20, lu: true }, { nom: "x.bin", type: "autre", octets: 30, lu: false }] }); } };
    }
    return fetchAvantVal3(chemin, options);
  };
  bDrive.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  global.window.fetch = fetchAvantVal3;
  verifier(seam2.etat.sourceDrive === true && seam2.etat.nbLus === 2, "mode Drive : 2 fichiers lus par le serveur retenus");
  verifier(texteComplet(contenu).indexOf("2/3 " + Coord.t("modelocal.assistant.lusServeur")) !== -1, "compteur « fichiers lus par le serveur » affiché");

  /* 9. M-COORD-MODE-LOCAL-DRIVE-02 : échec du dépôt Drive, livrable
     toujours livré en téléchargement + avertissement explicite. */
  const fetchAvantVal4 = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/etude-drive") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ livrable_nom: "ANALYSE.md", livrable_contenu_base64: "Q09PUkQ=", livrable_drive: null, drive_erreur: { code: "DRIVE_REFUS", motif: "dépôt refusé (statut 500)" }, trace: { moteur: "mistral" } }); } };
    }
    return fetchAvantVal4(chemin, options);
  };
  var bLancerDrive2 = chercherTous(contenu, function (n) { return n.tagName === "button"; }).filter(function (b) { return b.textContent === Coord.t("modelocal.assistant.lancer"); })[0];
  bLancerDrive2.listeners.click[0]();
  await new Promise(function (res) { setTimeout(res, 30); });
  global.window.fetch = fetchAvantVal4;
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.driveErreurDepot")) !== -1 && texteComplet(contenu).indexOf("DRIVE_REFUS") !== -1, "échec du dépôt Drive signalé (livrable en téléchargement)");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.livrableTelecharge")) !== -1, "livrable toujours téléchargé malgré l'échec du dépôt");


  /* 10. M-COORD-MODE-LOCAL-VALID-02 : fichier deguise, motif explicite. */
  const fetchAvantVal5 = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 2, octets: 3000, contenus: "FICHIER note.txt :\nTEXTE HONNETE", lus: 1, non_lus: ["txt"], fichiers: [{ nom: "SPEC.docx.txt", type: "texte", octets: 800, lu: false, raison: "docx_deguise" }, { nom: "note.txt", type: "texte", octets: 14, lu: true, raison: "" }] }); } };
    }
    return fetchAvantVal5(chemin, options);
  };
  seam2.etat.sourceDrive = false;
  seam2.etat.entreeNom = "dossier-deguise";
  seam2.etat.nbEntree = 2;
  seam2.etat.entreeFichiers = [
    { name: "SPEC.docx.txt", size: 800 },
    { name: "note.txt", size: 14 }
  ];
  await seam2.scan();
  seam2.majEntree();
  verifier(seam2.etat.nbLisibles === 1 && seam2.etat.nbIgnores === 1, "scan deguise : 1 fichier lu, 1 non lu");
  verifier((seam2.etat.motifsIgnores || []).length === 1 && seam2.etat.motifsIgnores[0].raison === "docx_deguise", "motif docx_deguise retenu dans l'etat");
  verifier(texteComplet(contenu).indexOf("SPEC.docx.txt") !== -1 && texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.motifDocx")) !== -1, "motif « Word deguise » affiche avec le nom du fichier");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.aucunContenu")) === -1, "pas d'alerte globale : au moins un fichier lisible");
  global.window.fetch = fetchAvantVal5;


  /* 11. M-COORD-MODE-LOCAL-OCR-01 : motifs OCR affiches. */
  const fetchAvantVal6 = global.window.fetch;
  global.window.fetch = async function (chemin, options) {
    if (chemin === "/api/modelocal/scan") {
      return { status: 200, ok: true, text: async function () { return JSON.stringify({ nb: 2, octets: 9000, contenus: "FICHIER note.md :\nNOTE", lus: 1, non_lus: ["pdf"], fichiers: [{ nom: "scan.pdf", type: "pdf", octets: 8500, lu: false, raison: "ocr_indisponible" }, { nom: "note.md", type: "texte", octets: 4, lu: true, raison: "" }] }); } };
    }
    return fetchAvantVal6(chemin, options);
  };
  seam2.etat.sourceDrive = false;
  seam2.etat.entreeNom = "dossier-scanne";
  seam2.etat.nbEntree = 2;
  seam2.etat.entreeFichiers = [
    { name: "scan.pdf", size: 8500 },
    { name: "note.md", size: 4 }
  ];
  await seam2.scan();
  seam2.majEntree();
  verifier(texteComplet(contenu).indexOf("scan.pdf") !== -1 && texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.motifOcrIndisponible")) !== -1, "motif « OCR indisponible » affiche avec le nom du fichier");
  verifier(texteComplet(contenu).indexOf(Coord.t("modelocal.assistant.aucunContenu")) === -1, "pas d alerte globale : un fichier reste lisible");
  global.window.fetch = fetchAvantVal6;

  if (echecs > 0) { process.exit(1); }

  console.log("RECETTE MODE-LOCAL-FRONT : OK");
})().catch(function (e) {
  console.error("ERREUR : " + e);
  process.exit(1);
});
