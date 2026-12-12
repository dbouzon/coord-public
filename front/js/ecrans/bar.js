"use strict";
/* Écran BAR DES IA — DÉMO (public) — mission M-COORD-BANDEAU-01.
 * Entrée directe du bandeau (« Démo ») : présente le débat multi-IA
 * animé par COORD et renvoie vers la création (type « Bar des IA »).
 * Contenu statique i18n, aucune requête API, session non requise. */
(function () {
  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", null, "bar.demoTitre"));
    contenu.appendChild(Coord.el("p", null, "bar.demoTexte"));

    contenu.appendChild(Coord.bouton("bar.demoCreer", function () {
      Coord.naviguer("/creation?type=bar");
    }));
  }
  Coord.ecrans.bar = afficher;
})();
