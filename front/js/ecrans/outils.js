"use strict";
/* Écran OUTILS DES MISSIONS (public) — missions M-COORD-BANDEAU-01/02/03.
 * Page cible du bouton « Missions » du bandeau : cartes des outils de
 * travail. M-BANDEAU-02 : logo de chaque outil et carte GitHub connectée
 * à l'écran /github (M-COORD-FGH-01/02). M-BANDEAU-03 : ordre GitHub,
 * Linear, Jira, Google Drive (arbitrage pilote). M-COORD-OUTILS-01 :
 * logos réels (fichiers front/assets/logos/, fournis par le pilote) et
 * nouvelle carte Cursor AI. Contenu statique i18n, aucune requête API. */
(function () {
  var LOGOS = {
    googleDrive: "/assets/logos/logo-drive.jpg",
    github: "/assets/logos/logo-github.jpg",
    cursor: "/assets/logos/logo-cursor.jpg",
    linear: "/assets/logos/logo-linear.jpg",
    jira: "/assets/logos/logo-jira.jpg",
    explorateur: "/assets/logos/logo-explorateur.svg",
    notion: "/assets/logos/logo-notion.jpg"
  };

  var OUTILS = [
    /* M-COORD-MODE-LOCAL-01 : application « Étude sur répertoire », carte
       active pointant vers la page /modelocal (logo explorateur). */
    { nom: "outils.modeLocal", aide: "outils.modeLocal.aide", logo: "explorateur", actif: true, cible: "/modelocal" },
    { nom: "outils.github", aide: "outils.github.aide", logo: "github", actif: false }, /* M-COORD-OUTILS-02 : pilote 06/12, lien ferme, en attente de financement pilote */
    { nom: "outils.cursor", aide: "outils.cursor.aide", logo: "cursor", actif: false },
    { nom: "outils.linear", aide: "outils.linear.aide", logo: "linear", actif: false },
    { nom: "outils.jira", aide: "outils.jira.aide", logo: "jira", actif: false },
    { nom: "outils.notion", aide: "outils.notion.aide", logo: "notion", actif: false },
    { nom: "outils.googleDrive", aide: "outils.googleDrive.aide", logo: "googleDrive", actif: false }
  ];

  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", null, "outils.titre"));
    contenu.appendChild(Coord.el("p", null, "outils.intro"));

    var grille = document.createElement("div");
    grille.className = "outils-grille";
    OUTILS.forEach(function (o) {
      var carte = document.createElement("div");
      carte.className = "carte outils-carte" + (o.actif ? " outils-carte-actif" : "");
      if (!o.actif) { carte.setAttribute("aria-disabled", "true"); }

      var logo = document.createElement("img");
      logo.className = "outils-logo";
      logo.src = LOGOS[o.logo];
      logo.alt = Coord.t(o.nom);
      logo.height = 40;
      logo.setAttribute("decoding", "async");
      carte.appendChild(logo);

      carte.appendChild(Coord.el("h2", null, o.nom));
      carte.appendChild(Coord.el("p", "aide", o.aide));

      /* Pilote 04/12 : badges rectangulaires vert / orange, comme
         le reste du site. */
      var badge = document.createElement("span");
      badge.className = "agent-etat " + (o.actif ? "etat-actif" : "etat-inactif");
      badge.textContent = Coord.t(o.actif ? (o.cible ? "outils.disponible" : "outils.connecte") : "outils.aVenir");
      carte.appendChild(badge);

      if (o.actif) {
        carte.appendChild(document.createTextNode(" "));
        var bOuvrir = document.createElement("button");
        bOuvrir.className = "bouton discret";
        bOuvrir.textContent = Coord.t("outils.ouvrir");
        bOuvrir.addEventListener("click", function () {
          Coord.naviguer(o.cible || "/github");
        });
        carte.appendChild(bOuvrir);
      }
      grille.appendChild(carte);
    });
    contenu.appendChild(grille);

    /* M-COORD-MODE-LOCAL-FRONT-02 : encart « Analyse documentaire
       en local » sous la grille, mise en avant du Mode Local. */
    var encart = document.createElement("div");
    encart.className = "outils-encart";
    encart.appendChild(Coord.el("h2", null, "outils.encartLocal.titre"));
    encart.appendChild(Coord.el("p", "aide", "outils.encartLocal.texte"));
    var bEncart = document.createElement("button");
    bEncart.className = "bouton discret";
    bEncart.textContent = Coord.t("outils.encartLocal.bouton");
    bEncart.addEventListener("click", function () { Coord.naviguer("/modelocal"); });
    encart.appendChild(bEncart);
    contenu.appendChild(encart);
  }
  Coord.ecrans.outils = afficher;
})();
