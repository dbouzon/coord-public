"use strict";
/* Écran DÉMO (M-COORD-DEMO-04, pilote 03/12/2026 ; M-COORD-DEMO-05,
 * pilote 06/12/2026) : entrée du bouton « Démo » du bandeau — QUATRE
 * démos cliquables (arbitrage pilote 06/12) :
 *  1. « Discussion libre entre IA » / Le Bar des IA → /creation?type=bar ;
 *  2. « Analyse divergente multi-IA » / Coord-D → /creation?type=document ;
 *  3. « Analyse convergente multi-IA » / Coord-C → /creation?type=document ;
 *  4. « Atelier des IA » (M-COORD-ATELIER-01) → /creation?type=atelier.
 * Contenu statique i18n, aucune requête API, session non requise. */
(function () {
  function carteDemo(titreCle, sousTitreCle, texteCle, action) {
    const carte = Coord.el("div", "carte demo-carte");
    carte.appendChild(Coord.bouton(titreCle, action, "principal demo-bouton"));
    const st = document.createElement("p");
    st.className = "declinaison";
    st.setAttribute("data-i18n", sousTitreCle);
    st.textContent = Coord.t(sousTitreCle);
    carte.appendChild(st);
    /* Pilote 04/12 : le texte accepte le **gras** (interattractions
       divergentes / convergentes mises en evidence). */
    const p = document.createElement("p");
    p.className = "aide";
    Coord.t(texteCle).split("**").forEach(function (morceau, i) {
      if (!morceau) { return; }
      if (i % 2 === 1) {
        const f = document.createElement("strong");
        f.textContent = morceau;
        p.appendChild(f);
      } else {
        p.appendChild(document.createTextNode(morceau));
      }
    });
    carte.appendChild(p);
    return carte;
  }

  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", null, "demo.titre"));
    contenu.appendChild(carteDemo("demo.barTitre", "demo.barSous", "demo.barTexte", function () {
      Coord.naviguer("/creation?type=bar");
    }));
    contenu.appendChild(carteDemo("demo.divTitre", "demo.divSous", "demo.divTexte", function () {
      /* M-COORD-DEMO-05 : le débat divergent vit sur le type chat. */
      Coord.naviguer("/creation?type=chat");
    }));
    contenu.appendChild(carteDemo("demo.convTitre", "demo.convSous", "demo.convTexte", function () {
      Coord.naviguer("/creation?type=document");
    }));
    /* M-COORD-ATELIER-01 (pilote 06/12) : quatrième démo — l'atelier
       d'idées, 2 à 5 IA actives, posts de 500 caractères, rapport
       priorisé impact x faisabilité. */
    contenu.appendChild(carteDemo("demo.atelierTitre", "demo.atelierSous", "demo.atelierTexte", function () {
      Coord.naviguer("/creation?type=atelier");
    }));
  }
  Coord.ecrans.demo = afficher;
})();
