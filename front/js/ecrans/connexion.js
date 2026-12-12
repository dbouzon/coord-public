"use strict";
/* Écran CONNEXION (M-COORD-SRC-01, M-COORD-FRONT-CONN-01) : le moyen de
 * connexion désigne la source de travail —
 *   - « Se connecter avec GitHub » : compte GitHub, missions dans un
 *     repo GitHub ;
 *   - « Se connecter avec Google » : compte Google (Gmail inclus),
 *     missions dans le Google Drive de la personne.
 * Boutons AVEC LOGOS (SVG inline, aucune ressource externe, CSP self,
 * offline) : octocat GitHub monochrome (currentColor, thème clair/sombre)
 * et « G » Google multicolore officiel (identique dans les deux thèmes).
 * GitHub : fail-closed (bouton uniquement si configuré). Google :
 * bouton TOUJOURS affiché (pilote 30/11, UI d'abord) ; navigation
 * pleine page vers le consentement si configuré, sinon message sobre.
 * Email : bloc « Se connecter avec un email » + lien magique
 * (M-COORD-AUTH-EMAIL-01) ; fonctionnel si le back end est armé,
 * sinon message sobre, aucun appel réseau. Ordre du pilote :
 * GitHub puis Google puis email.
 *
 * M-COORD-FGH-02 : sous les boutons, le GUIDE PÉDAGOGIQUE est conservé et
 * visible dans TOUS les cas (sources actives OU repli fail-closed). */
(function () {
  var SVG_GITHUB = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor" aria-hidden="true"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27s1.36.09 2 .27c1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.01 8.01 0 0 0 16 8c0-4.42-3.58-8-8-8z"/></svg>';
  var SVG_GOOGLE = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48" aria-hidden="true"><path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"/><path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"/><path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"/><path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"/></svg>';

  function boutonSource(href, cleBouton, cleAide, svg) {
    const b = document.createElement("a");
    b.className = "bouton source";
    b.href = href;
    b.setAttribute("aria-label", Coord.t(cleBouton));
    const logo = document.createElement("span");
    logo.className = "logo";
    logo.setAttribute("aria-hidden", "true");
    logo.innerHTML = svg; /* constante locale, aucune entrée utilisateur */
    b.appendChild(logo);
    const texte = document.createElement("span");
    texte.className = "texte";
    texte.textContent = Coord.t(cleBouton);
    b.appendChild(texte);
    const bloc = Coord.el("div");
    bloc.appendChild(b);
    if (cleAide) { bloc.appendChild(Coord.el("div", "aide", cleAide)); }
    return bloc;
  }

  /* Bouton source NON ARMÉ (pilote 30/11) : même rendu visuel,
   * mais élément button (pas de href, aucune navigation, aucun appel
   * réseau) + message sobre sous le bouton. */
  function boutonSourceInactive(cleBouton, cleAide, svg) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "bouton source";
    b.setAttribute("aria-label", Coord.t(cleBouton));
    const logo = document.createElement("span");
    logo.className = "logo";
    logo.setAttribute("aria-hidden", "true");
    logo.innerHTML = svg; /* constante locale, aucune entrée utilisateur */
    b.appendChild(logo);
    const texte = document.createElement("span");
    texte.className = "texte";
    texte.textContent = Coord.t(cleBouton);
    b.appendChild(texte);
    const bloc = Coord.el("div");
    bloc.appendChild(b);
    if (cleAide) { bloc.appendChild(Coord.el("div", "aide", cleAide)); }
    return bloc;
  }

  /* « Se connecter avec un email » (pilote 30/11, M-COORD-AUTH-EMAIL-01)
   * : lien magique. Si le back end est armé (/api/auth/email/etat →
   * activer:true), le bouton appelle POST /api/auth/email/demander et
   * affiche le message i18n « si un compte existe… » (réponse 200
   * CONSTANTE côté serveur : aucune énumération possible, le message
   * est le même que l'adresse soit inscrite ou non). Sinon : message
   * sobre d'indisponibilité, AUCUN appel vers une route non armée. */
  function blocEmail(emailActif) {
    const bloc = Coord.el("div", "email-connexion");
    const label = document.createElement("label");
    label.setAttribute("for", "connexion-email");
    label.textContent = Coord.t("connexion.boutonEmail");
    bloc.appendChild(label);
    const champ = document.createElement("input");
    champ.type = "email";
    champ.setAttribute("id", "connexion-email");
    champ.setAttribute("placeholder", Coord.t("connexion.emailPlaceholder"));
    champ.setAttribute("autocomplete", "email");
    champ.setAttribute("inputmode", "email");
    bloc.appendChild(champ);
    const b = document.createElement("button");
    b.type = "button";
    b.className = "bouton";
    b.textContent = Coord.t("app.seConnecter");
    b.addEventListener("click", async function () {
      const message = document.getElementById("connexion-email-message");
      if (!emailActif) {
        if (message) { message.textContent = Coord.t("connexion.emailBientot"); }
        return;
      }
      const adresse = champ.value.trim();
      if (!adresse) {
        if (message) { message.textContent = Coord.t("connexion.emailPlaceholder"); }
        return;
      }
      b.disabled = true;
      const rep = await Coord.requete("POST", "/api/auth/email/demander",
        { email: adresse });
      b.disabled = false;
      if (!message) { return; }
      if (rep.statut === 429) {
        message.textContent = Coord.t("connexion.emailRythme");
        return;
      }
      /* 200 constante : le message est le même que l'adresse soit
       * inscrite ou non (anti-énumération, spec §2.7). */
      if (rep.statut === 200) {
        message.textContent = Coord.t("connexion.emailEnvoye");
        champ.value = "";
        return;
      }
      message.textContent = Coord.t("app.erreurReseau");
    });
    bloc.appendChild(b);
    const message = Coord.el("div", "aide");
    message.setAttribute("id", "connexion-email-message");
    bloc.appendChild(message);
    return bloc;
  }

  function lienExterne(url, cle) {
    const a = document.createElement("a");
    a.href = url;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.className = "bouton discret";
    a.textContent = Coord.t(cle);
    return a;
  }

  function lienInterne(url, cle) {
    const a = document.createElement("a");
    a.href = url;
    a.className = "bouton discret";
    a.textContent = Coord.t(cle);
    return a;
  }

  /* Guide pédagogique du nouveau venu (M-COORD-FGH-02), inchangé. */
  function carteGuide() {
    const carte = Coord.el("div", "carte guide-connexion");
    carte.appendChild(Coord.el("h2", null, "connexion.guide.titre"));
    const intro = document.createElement("p");
    intro.textContent = Coord.t("connexion.guide.intro");
    carte.appendChild(intro);
    const ol = document.createElement("ol");
    ["connexion.guide.etape1", "connexion.guide.etape2",
     "connexion.guide.etape3"].forEach(function (c) {
      const li = document.createElement("li");
      li.textContent = Coord.t(c);
      ol.appendChild(li);
    });
    carte.appendChild(ol);
    const liens = Coord.el("div", "github-actions");
    liens.appendChild(lienExterne("https://github.com/settings/tokens?type=beta",
      "connexion.guide.lienTokens"));
    liens.appendChild(lienInterne("/presentation", "connexion.guide.lienPresentation"));
    carte.appendChild(liens);
    const securite = document.createElement("p");
    securite.className = "aide";
    securite.textContent = Coord.t("connexion.guide.securite");
    carte.appendChild(securite);
    return carte;
  }

  async function afficher(contenu) {
    /* Pilote 09/12/2026 (M-COORD-CONNEXION-01) : la page de connexion
     * ne propose PLUS QUE le lien magique par courriel. Les boutons
     * Google et GitHub sont retires de l'interface : un seul geste,
     * explique (simplicité, rapidité, sans mot de passe). Les routes
     * serveur /api/auth/google|github restent fail-closed et
     * inchangees : simples, plus affichees. */
    var emailActif = false;
    try {
      const e3 = await Coord.requete("GET", "/api/auth/email/etat");
      emailActif = e3.statut === 200 && e3.donnees && e3.donnees.activer === true;
    } catch (e) { /* fail-closed */ }

    const carte = Coord.el("div", "carte");
    /* Pilote 09/12/2026 : message d'accueil dictate par le pilote,
     * en tete de la carte de connexion. */
    const bienvenue = Coord.el("h2", null, "connexion.bienvenue");
    carte.appendChild(bienvenue);
    /* Message explicatif : la simplicite au service de la securite. */
    const argument = Coord.el("p", null, "connexion.emailArgument");
    carte.appendChild(argument);
    carte.appendChild(blocEmail(emailActif));
    contenu.appendChild(carte);
    contenu.appendChild(carteGuide());
  }
  Coord.ecrans.connexion = afficher;
})();
