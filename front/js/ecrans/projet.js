"use strict";
/* Écran PROJET (public) — M-COORD-PROJET-01 puis M-COORD-PROJET-DECK-02
 * (pilote 06/12) : page épurée — le paragraphe « Une plateforme
 * multi-agents », le bouton du dossier investisseur (PDF selon la langue,
 * servi par /projet/), puis les mentions légales (serveur privé dédié
 * coord.anhydra.fr). Contenu statique i18n, aucune requête API.
 * M-COORD-PROJET-STRESS-03 : carte rapport de stress test (PDF anglais). */
(function () {
  async function afficher(contenu) {
    var hero = Coord.el("div", "hero");
    hero.appendChild(Coord.el("h1", null, "projet.h1"));
    hero.appendChild(Coord.el("p", "tagline", "projet.sousTitre"));
    contenu.appendChild(hero);

    var plateforme = Coord.el("div", "carte");
    plateforme.appendChild(Coord.el("h2", null, "projet.bloc1.titre"));
    plateforme.appendChild(Coord.el("p", null, "projet.bloc1.texte"));
    contenu.appendChild(plateforme);

    var deck = Coord.el("div", "carte");
    deck.appendChild(Coord.el("h2", null, "projet.deck.titre"));
    deck.appendChild(Coord.bouton("projet.deck.bouton", function () {
      window.open("/projet/deck-investisseurs-" + Coord.langue() + ".pdf", "_blank");
    }));
    contenu.appendChild(deck);
    /* Pilote 09/12/2026 : la vitrine GitHub publique, juste apres le
     * dossier investisseurs. */
    var gh = Coord.el("div", "carte");
    gh.appendChild(Coord.el("h2", null, "projet.github.titre"));
    gh.appendChild(Coord.el("p", null, "projet.github.texte"));
    gh.appendChild(Coord.bouton("projet.github.bouton", function () {
      window.open("https://github.com/dbouzon/coord-public", "_blank", "noopener");
    }));
    contenu.appendChild(gh);

    var etude = Coord.el("div", "carte");
    etude.appendChild(Coord.el("h2", null, "projet.etudeMarche.titre"));
    etude.appendChild(Coord.el("p", null, "projet.etudeMarche.texte"));
    etude.appendChild(Coord.bouton("projet.etudeMarche.bouton", function () {
      window.open("/projet/etude-marche-orchestration-coord-" + Coord.langue() + ".pdf", "_blank");
    }));
    contenu.appendChild(etude);

    var comparatif = Coord.el("div", "carte");
    comparatif.appendChild(Coord.el("h2", null, "projet.comparatifTechnique.titre"));
    comparatif.appendChild(Coord.el("p", null, "projet.comparatifTechnique.texte"));
    comparatif.appendChild(Coord.bouton("projet.comparatifTechnique.bouton", function () {
      window.open("/projet/technical-comparison-orchestration-coord-lang.pdf", "_blank");
    }));
    contenu.appendChild(comparatif);

    var stress = Coord.el("div", "carte");
    stress.appendChild(Coord.el("h2", null, "projet.stress.titre"));
    stress.appendChild(Coord.el("p", null, "projet.stress.texte"));
    stress.appendChild(Coord.bouton("projet.stress.bouton", function () {
      window.open("/projet/stresstest20261207-en.pdf", "_blank");
    }));
    contenu.appendChild(stress);

    var mentions = Coord.el("div", "carte");
    mentions.appendChild(Coord.el("h2", null, "projet.mentions.titre"));
    mentions.appendChild(Coord.el("p", null, "projet.mentions.texte"));
    mentions.appendChild(Coord.el("p", null, "projet.mentions.editeur"));
    mentions.appendChild(Coord.el("p", null, "projet.mentions.hebergeur"));
    mentions.appendChild(Coord.el("p", null, "projet.mentions.donnees"));
    mentions.appendChild(Coord.el("p", null, "projet.mentions.droits"));
    mentions.appendChild(Coord.el("p", null, "projet.mentions.propriete"));
    contenu.appendChild(mentions);
  }
  Coord.ecrans.projet = afficher;
})();
