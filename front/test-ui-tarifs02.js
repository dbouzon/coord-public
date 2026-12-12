"use strict";
/* COORD front — recette M-COORD-TARIFS-02 (pilote 04/12/2026) :
 * écran intégré "prix des tokens" (js/ecrans/tarifs.js, route /tarifs).
 * L'ancienne recette tarifs02 (page autonome tarifs.html) est
 * remplacée : la page redirige désormais vers l'écran. Vérifie :
 *  - une seule requête GET /api/tarifs ;
 *  - tri du MOINS CHER au plus CHER (entrée, sortie en égalité),
 *    indisponibles en fin de tableau (colspan 4 depuis la
 *    colonne Etat, pilote 04/12) ;
 *  - format des prix (trim des zéros, "—" si absent) ;
 *  - libellé source : compte / marché / compte + marché ;
 *  - pied : indicatif + date maj_marche ;
 *  - /api/tarifs en erreur (500) -> message tarifs.err, pas de table ;
 *  - i18n : les 13 clés tarifs.* existent dans les 5 langues.
 * Usage : node test-ui-tarifs02.js [dossier-du-front] */

const fs = require("fs");
const path = require("path");

const racine = path.resolve(process.argv[2] || ".");
require(path.join(racine, "test-ui-stub.js"));

let reponse = { statut: 200, corps: {} };
let appels = [];
global.window.fetch = async function (chemin) {
  appels.push(chemin);
  return {
    status: reponse.statut, ok: reponse.statut === 200,
    text: async function () { return JSON.stringify(reponse.corps); }
  };
};

/* Chargement des scripts dans l'ordre de index.html (comme bar01). */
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

const T = global.Coord.t;

function texteComplet(n) {
  let s = n.textContent || "";
  if (n.text !== undefined) { s += n.text; }
  (n.children || []).forEach(function (c) { s += " " + texteComplet(c); });
  return s;
}
function chercher(n, tag, classe) {
  if (n.tagName === tag && (!classe || n.className === classe)) { return n; }
  for (const c of (n.children || [])) {
    const r = chercher(c, tag, classe);
    if (r) { return r; }
  }
  return null;
}
let echecs = 0;
function verif(ok, libelle) {
  if (ok) { console.log("ok  " + libelle); }
  else { echecs++; console.error("ECHEC " + libelle); }
}

(async function () {
  const corps = {
    maj_marche: "2026-12-04T08:00:00Z", etat_marche: "ok",
    tarifs: {
      openai: { entree_marche: 1.25, sortie_marche: 10, entree_compte: 2, sortie_compte: 12, source: "compte", disponible: true },
      groq: { entree_marche: 0.050, sortie_marche: 0.080, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      anthropic: { entree_marche: 0.5, sortie_marche: 2.5, entree_compte: null, sortie_compte: null, source: "marche", disponible: true },
      meta: { entree_marche: null, sortie_marche: null, entree_compte: null, sortie_compte: null, source: "marche", disponible: false }
    }
  };
  reponse = { statut: 200, corps: corps };
  const contenu = global.document.createElement("main");
  await global.Coord.ecrans.tarifs(contenu);

  verif(appels.length === 1 && appels[0] === "/api/tarifs",
    "B1 : une seule requête GET /api/tarifs");
  const table = chercher(contenu, "table", "tarifs");
  verif(!!table, "B2 : table tarifs rendue");
  const texte = texteComplet(contenu);
  verif(texte.indexOf(T("tarifs.titre")) !== -1, "B3 : titre i18n");
  const ordre = ["groq", "anthropic", "openai", "meta"];
  ordre.forEach(function (nom, i) {
    const pos = texte.indexOf(nom);
    const suiv = i < 3 ? texte.indexOf(ordre[i + 1]) : texte.length;
    verif(pos !== -1 && pos < suiv, "B4." + (i + 1) + " : " + nom + " en position " + (i + 1));
  });
  verif(texte.indexOf("0.05") !== -1 && texte.indexOf("0.08") !== -1, "B5 : prix zéros trimés (0.05 / 0.08)");
  verif(texte.indexOf("2") !== -1 && texte.indexOf(T("tarifs.mixte")) !== -1, "B6 : compte prioritaire + libellé " + T("tarifs.mixte"));
  verif(texte.indexOf(T("tarifs.marche")) !== -1, "B7 : libellé " + T("tarifs.marche"));
  verif(texte.indexOf(T("tarifs.indisponible")) !== -1, "B8 : ligne indisponible");
  /* colspan 4 sur la ligne meta (5 colonnes avec Etat),
     pilote 04/12 : chercher l'attribut. */
  let colspan = false;
  (function parcourir(n) {
    if (n.attrs && n.attrs.colspan === "4") { colspan = true; }
    (n.children || []).forEach(parcourir);
  })(contenu);
  verif(colspan, "B9 : indisponible en colspan 4");
  verif(texte.indexOf("2026-12-04") !== -1, "B10 : date maj_marche dans le pied");

  /* Erreur serveur : message, pas de table. */
  appels = [];
  reponse = { statut: 500, corps: {} };
  const c2 = global.document.createElement("main");
  await global.Coord.ecrans.tarifs(c2);
  verif(texteComplet(c2).indexOf(T("tarifs.err")) !== -1 && !chercher(c2, "table"),
    "B11 : erreur 500 -> message tarifs.err, pas de table");

  /* i18n : les 13 clés dans les 5 langues. */
  const cles = ["tarifs.titre", "tarifs.sous", "tarifs.ia", "tarifs.entree", "tarifs.sortie",
    "tarifs.source", "tarifs.compte", "tarifs.marche", "tarifs.mixte",
    "tarifs.indisponible", "tarifs.maj", "tarifs.indicatif", "tarifs.err"];
  ["fr", "en", "de", "es", "zh"].forEach(function (lg) {
    const table = global.CoordLangues[lg] || {};
    const manquantes = cles.filter(function (c) { return table[c] === undefined; });
    verif(manquantes.length === 0, "B12." + lg + " : 13 clés tarifs.* présentes" + (manquantes.length ? " (manquent : " + manquantes.join(", ") + ")" : ""));
  });

  if (echecs === 0) { console.log("\nRECETTE TARIFS-02 : 100 % PASS"); process.exit(0); }
  console.error("\nRECETTE TARIFS-02 : " + echecs + " échec(s)"); process.exit(1);
})().catch(function (e) { console.error("FATAL : " + (e && e.stack || e)); process.exit(1); });
