"use strict";
/* COORD parcours client — noyau applicatif (mission M-COORD-FRONT-01).
 * Conventions (plan v2 §5.4) : un module par écran dans l'espace
 * Coord.ecrans, i18n central via Coord.t(cle), aucun style en ligne,
 * aucun outil de construction. Priorité de langue : choix mémorisé
 * (localStorage) > langue du navigateur > anglais. */
window.Coord = (function () {
  const LANGUES = ["fr", "en", "de", "es", "zh"];
  let langue = "en";
  let session = null; /* {compte, demo, dossier_drive} */

  /* ---- i18n ---- */
  function t(cle, vars) {
    const table = window.CoordLangues && (window.CoordLangues[langue] || window.CoordLangues.en) || {};
    const secours = (window.CoordLangues && window.CoordLangues.en) || {};
    let texte = table[cle] !== undefined ? table[cle] :
      (secours[cle] !== undefined ? secours[cle] : cle);
    if (vars) {
      Object.keys(vars).forEach(function (k) {
        texte = texte.split("{" + k + "}").join(String(vars[k]));
      });
    }
    return texte;
  }

  function initLangue() {
    let choix = null;
    try { choix = window.localStorage.getItem("coord-langue"); } catch (e) { /* stockage indisponible */ }
    if (choix && LANGUES.indexOf(choix) !== -1) { langue = choix; return; }
    const nav = (window.navigator && (window.navigator.languages || [window.navigator.language])) || [];
    for (let i = 0; i < nav.length; i++) {
      const code = String(nav[i] || "").toLowerCase().slice(0, 2);
      if (LANGUES.indexOf(code) !== -1) { langue = code; return; }
    }
    langue = "en";
  }

  function changerLangue(l) {
    if (LANGUES.indexOf(l) === -1) { return; }
    langue = l;
    try { window.localStorage.setItem("coord-langue", l); } catch (e) { /* stockage indisponible */ }
    document.documentElement.lang = l === "zh" ? "zh-Hans" : l;
    appliquerMetadonnees();
    appliquerTextesStatiques();
    router();
  }

  function appliquerMetadonnees() {
    /* Nom commercial et description par langue (M-COORD-BYCOORD-01). */
    document.title = t("app.title");
    const meta = document.querySelector('meta[name="description"]');
    if (meta) { meta.setAttribute("content", t("app.metaDescription")); }
  }

  function appliquerTextesStatiques() {
    /* Chrome statique (en-tête, bandeau, pied) : le HTML de référence est
     * en français ; chaque clé data-i18n est appliquée au chargement et à
     * chaque changement de langue (M-COORD-UI-01, S6). */
    const noeuds = document.querySelectorAll("[data-i18n]");
    for (let i = 0; i < noeuds.length; i++) {
      /* Le bouton compte porte une clé dynamique (Se connecter /
       * Se déconnecter) : rafraichirEntete s'en occupe. */
      if (noeuds[i].id === "btn-compte") { continue; }
      noeuds[i].textContent = t(noeuds[i].getAttribute("data-i18n"));
    }
    appliquerTheme();
    /* Badge « COORD by COORD » en haut à gauche (frame fixe : l'en-tête est
     * sticky) : le PNG est transporté en data-URI (assets/coord-by-coord.js),
     * le binaire ne traversant pas le canal de push GitHub. */
    const logo = document.querySelector(".logo-img");
    if (logo && window.CoordLogoBadge) { logo.src = window.CoordLogoBadge; }
  }

  /* ---- M-COORD-LIMIT-01 (SPEC-LIMIT-01 v0.3 §2) : bandeau capacite ----
   * 503 CAPACITE_ATTEINTE : bandeau i18n explicite, retente automatique
   * unique apres Retry-After, puis bouton Reessayer manuel. Les donnees
   * de formulaire ne sont jamais perdues : la requete est rejouee avec
   * le meme corps, deja en memoire. Aucun rejet silencieux. */
  let bandeauCapacite = null;

  function masquerBandeauCapacite() {
    if (bandeauCapacite) { bandeauCapacite.remove(); bandeauCapacite = null; }
  }

  function afficherBandeauCapacite(avecBouton, rejouer) {
    masquerBandeauCapacite();
    bandeauCapacite = document.createElement("div");
    bandeauCapacite.className = "bandeau-capacite";
    bandeauCapacite.setAttribute("role", "alert");
    const texte = document.createElement("span");
    texte.textContent = t("app.capacite.atteinte");
    bandeauCapacite.appendChild(texte);
    if (avecBouton && rejouer) {
      const bouton = document.createElement("button");
      bouton.textContent = t("app.capacite.reessayer");
      bouton.addEventListener("click", function () {
        masquerBandeauCapacite();
        rejouer();
      });
      bandeauCapacite.appendChild(bouton);
    }
    document.body.appendChild(bandeauCapacite);
  }

  /* ---- API ---- */
  async function requete(methode, chemin, corps) {
    const opts = { method: methode, headers: { "Content-Type": "application/json" } };
    if (corps !== undefined) { opts.body = JSON.stringify(corps); }
    let rep;
    try {
      rep = await window.fetch(chemin, opts);
    } catch (e) {
      return { statut: 0, donnees: null, texte: "", erreur: t("app.erreurReseau") };
    }
    /* M-COORD-LIMIT-01 : 503 CAPACITE_ATTEINTE -> bandeau, attente
     * Retry-After, retente automatique UNIQUE, puis bouton manuel. */
    if (rep.status === 503) {
      let premier = null;
      try { premier = JSON.parse(await rep.text()); } catch (e) { premier = null; }
      if (premier && premier.erreur === "CAPACITE_ATTEINTE") {
        afficherBandeauCapacite(false, null);
        const delai = (parseInt(rep.headers.get("Retry-After") || "5", 10) || 5) * 1000;
        await new Promise(function (resoudre) { setTimeout(resoudre, delai); });
        try {
          rep = await window.fetch(chemin, opts);
        } catch (e) {
          return { statut: 0, donnees: null, texte: "", erreur: t("app.erreurReseau") };
        }
      }
    }
    const texte = await rep.text();
    let donnees = null;
    try { donnees = JSON.parse(texte); } catch (e) { donnees = null; }
    if (rep.status === 503 && donnees && donnees.erreur === "CAPACITE_ATTEINTE") {
      afficherBandeauCapacite(true, function () { requete(methode, chemin, corps); });
    } else {
      masquerBandeauCapacite();
    }
    /* M-COORD-USERS-01 : le serveur juge SEUL l'inactivité (10 min,
     * verrou de session v3) ; la 401 SESSION_EXPIREE ramène l'écran
     * de connexion avec un message explicite, quel que soit l'écran
     * appelant. La réponse est renvoyée telle quelle : l'écran
     * concerné affiche son erreur locale au pire. */
    if (rep.status === 401 && donnees && donnees.motif === "SESSION_EXPIREE") {
      fermerSession("app.sessionExpiree");
    }
    return { statut: rep.status, donnees: donnees, texte: texte };
  }

  /* ---- M-COORD-USERS-01 : veille d'inactivite (spec section 3) ----
   * Le serveur reste seul juge ; ce minuteur front ACCOMPAGNE
   * l'expiration : apres 10 minutes sans clic, frappe ou defilement,
   * retour a l'ecran de connexion avec un message sobre. Toute
   * activite rearme le minuteur. Desarme sans session. */
  const MINUTES_INACTIVITE = 10;
  let minuteurVeille = null;
  let messageSession = null; /* cle i18n affichee une fois, sur la connexion */

  function fermerSession(cleMessage) {
    session = null;
    messageSession = cleMessage || null;
    armerVeille();
    naviguer("/accueil");
  }

  function expirerPourInactivite() {
    if (!session) { return; }
    /* Best-effort : le serveur a deja (ou va) fermer la session ; la
     * demande nettoie le cookie et journalise au passage. */
    requete("POST", "/api/deconnexion");
    fermerSession("app.sessionExpiree");
  }

  function armerVeille() {
    if (minuteurVeille) { clearTimeout(minuteurVeille); minuteurVeille = null; }
    if (!session) { return; }
    minuteurVeille = setTimeout(expirerPourInactivite,
      MINUTES_INACTIVITE * 60 * 1000);
  }

  function toucherVeille() {
    /* Rearme uniquement si la veille est active (session ouverte). */
    if (minuteurVeille) { armerVeille(); }
  }

  /* ---- affichage ---- */
  function contenu() { return document.getElementById("contenu"); }

  function effacer() { contenu().textContent = ""; return contenu(); }

  function texte(cle) { return document.createTextNode(t(cle)); }

  function el(tag, classe, cle) {
    const n = document.createElement(tag);
    if (classe) { n.className = classe; }
    if (cle) { n.setAttribute("data-i18n", cle); n.textContent = t(cle); }
    return n;
  }

  function bouton(cle, onClick, classe) {
    const b = el("button", "bouton" + (classe ? " " + classe : ""), cle);
    b.type = "button";
    b.addEventListener("click", onClick);
    return b;
  }

  /* M-COORD-USERS-01 : motifs serveur connus traduits en cle i18n
   * (le code JWT du motif n'est jamais montre tel quel a l'ecran). */
  var MOTIFS_I18N = {
    QUOTA_DEMO_EPUISE: "demo.quotaEpuiise",
    SESSION_EXPIREE: "app.sessionExpiree"
  };

  function messageErreur(cible, cleOuTexte, vars) {
    const d = el("div", "erreur");
    if (cleOuTexte && MOTIFS_I18N[cleOuTexte]) { cleOuTexte = MOTIFS_I18N[cleOuTexte]; }
    if (cleOuTexte && cleOrTexteEstCle(cleOuTexte)) { d.textContent = t(cleOuTexte, vars); }
    else { d.textContent = cleOuTexte || ""; }
    cible.appendChild(d);
  }

  function cleOrTexteEstCle(s) { return s.indexOf(" ") === -1 && s.indexOf(".") !== -1; }

  function libelleEtat(etat) {
    /* Chaque état de la machine porte son libellé dans la table i18n ;
     * le libellé est TOUJOURS affiché à côté de la pastille. */
    return t("etat." + etat) !== "etat." + etat ? t("etat." + etat) : etat;
  }

  function pastilleEtat(etat) {
    /* 🟠 définie · non lancée (ordre qualifié, devis en attente de
     * décision) ; ⚪ autres états actifs ; 🟢 livrable réceptionné. */
    if (etat === "ORDRE_QUALIFIE") { return t("etat.pastille.DEFINIE"); }
    if (etat === "TRANSMIS") { return t("etat.pastille.AUTRE"); }
    return t("etat.pastille.AUTRE");
  }

  /* ---- statuts client (M-COORD-UI-01, S3) ---- */
  /* Vue SIMPLIFIÉE demandée par le pilote : 3 statuts lisibles au lieu
   * des 11 états machine, qui restent affichés en détail dans
   * l'écran mission (libellés etat.* inchangés). */
  function statutClient(etat) {
    if (etat === "INTENTION" || etat === "DIALOGUE" ||
        etat === "ORDRE_PROPOSE" || etat === "ORDRE_QUALIFIE") { return "initiee"; }
    if (etat === "VALIDE" || etat === "PUBLIE" || etat === "TRANSMIS" ||
        etat === "ATTENTE_PILOTE") { return "encours"; }
    /* REALISEE, ABANDONNE, INVALIDE + tout état inconnu fermé. */
    return "cloturee";
  }

  function pastilleClient(etat) {
    return t("statut.pastille." + statutClient(etat));
  }

  function libelleStatutClient(etat) {
    return t("statut." + statutClient(etat));
  }

  /* M-COORD-VERSION-01 (pilote 30/11) : bandeau fixe — numéro et
   * date de la dernière version en service, servis par GET
   * /api/version (lecture serveur du release-actuelle.txt).
   * Best-effort : ligne masquée si l'information est indisponible. */
  let derniereVersion = null;

  function appliquerVersion() {
    const span = document.getElementById("entete-version");
    if (!span) { return; }
    const d = derniereVersion;
    if (d && d.version && d.date) {
      const m = String(d.date).match(/^(\d{4})-(\d{2})-(\d{2})/);
      const affichee = m ? (m[3] + "/" + m[2] + "/" + m[1]) : String(d.date);
      span.textContent = t("app.derniereVersion", { version: d.version, date: affichee });
      span.classList.remove("cache");
    } else {
      span.classList.add("cache");
    }
  }

  async function chargerVersion() {
    try {
      const rep = await requete("GET", "/api/version");
      if (rep.statut === 200 && rep.donnees) { derniereVersion = rep.donnees; }
    } catch (e) { /* best-effort : ligne masquée */ }
    appliquerVersion();
  }

  function rafraichirEntete() {
    /* En-tête compact (M-COORD-UI-01 S5, puis pilote 30/11) : la
     * navigation (Démo, Missions, Engine, compte) tient sur une
     * ligne (entete-nav) ; les réglages (thème + langue) sont
     * regroupés à droite, sous la ligne sur écran étroit.
     * M-COORD-ENTETE-07 (pilote 03/12) : le badge de compte est
     * supprimé du bandeau (l'indication « demo » sous le bouton
     * Démo disparaît), le bouton de compte suffit. */
    appliquerVersion();
    const select = document.getElementById("select-langue");
    select.value = langue;
    /* Bouton compte (M-COORD-UI-02 v2) : « Se connecter » sans session,
     * « Se déconnecter » avec session ; l'écran « Choisir un compte »
     * est supprimé, la connexion directe se fait depuis ce bouton. */
    const btnCompte = document.getElementById("btn-compte");
    const cleCompte = session ? "app.seDeconnecter" : "app.seConnecter";
    btnCompte.setAttribute("data-i18n", cleCompte);
    btnCompte.textContent = t(cleCompte);
    /* M-COORD-USERS-02 (pilote 09/12/2026) : le bouton Missions reste
     * visible pour tous les comptes connectes ; la liste est en
     * lecture discrete, chaque mission porte le badge « reservee aux
     * clients » (detail et actions reserves au gestionnaire). */
  }

  /* ---- thème clair / sombre (M-COORD-UI-02 v2) ----
   * Le bouton montre l'ACTION : 🌙 pour passer en sombre, ☀️ pour
   * revenir en clair. Choix mémorisé (repli silencieux si stockage
   * indisponible). */
  function appliquerTheme() {
    const sombre = document.body.classList.contains("sombre");
    const btn = document.getElementById("btn-theme");
    btn.textContent = sombre ? "☀️" : "🌙";
    const libelle = t("ui.theme");
    btn.setAttribute("aria-label", libelle);
    btn.setAttribute("title", libelle);
  }

  function basculerTheme() {
    document.body.classList.toggle("sombre");
    try {
      window.localStorage.setItem("coord-theme",
        document.body.classList.contains("sombre") ? "sombre" : "clair");
    } catch (e) { /* stockage indisponible */ }
    appliquerTheme();
  }

  function initTheme() {
    let choix = null;
    try { choix = window.localStorage.getItem("coord-theme"); } catch (e) { /* stockage indisponible */ }
    if (choix === "sombre") { document.body.classList.add("sombre"); }
    appliquerTheme();
    document.getElementById("btn-theme").addEventListener("click", basculerTheme);
  }

  /* ---- routeur ---- */
  /* ---- M-COORD-USERS-01 : role et bandeau de gauche ----
   * La page Missions (liste et fiches) est reservee au gestionnaire ;
   * le bandeau des autres comptes montre l'identite du compte, le
   * quota demo et le lien vers Mon historique (spec sections 2 et 6). */
  function estGestionnaire() {
    return !!(session && session.role === "gestionnaire");
  }

  function majBandeau(idCourant) {
    if (estGestionnaire()) { Coord.colonneMissions.maj(idCourant); }
    else if (session) { Coord.colonneMissions.majReservee(); }
    else { Coord.colonneMissions.majUtilisateur(); }
  }

  const ecrans = {}; /* rempli par les modules d'écran */

  /* M-COORD-SEO-01 : routage par History API (pathname), lisible par
   * les crawlers. Les anciennes URL #/xxx sont redirigées une fois
   * proprement vers /xxx (replaceState, sans rechargement). */
  function chemin() {
    const h = window.location.hash;
    if (h.indexOf("#/") === 0) {
      const c = h.slice(1);
      history.replaceState({}, "", c === "/" ? "/" : c);
      return c;
    }
    return window.location.pathname || "/";
  }

  async function router() {
    rafraichirEntete();
    const h = chemin();
    /* M-COORD-USERS-02 (pilote 09/12/2026) : la page Missions est
     * OUVERTE a tous les comptes. Le role utilisateur voit la liste en
     * lecture discrete (badge « reservee aux clients » sur chaque
     * mission) ; la fiche detail reste reservee au gestionnaire
     * (notice sobre, controle serveur deja en place). */
    if (session && session.role && session.role !== "gestionnaire" &&
        h.indexOf("/mission/") === 0) {
      await ecrans.accueil(effacer());
      const c = contenu();
      const notice = el("div", "erreur");
      notice.textContent = t("ui.missionDetailReserve");
      c.insertBefore(notice, c.firstChild);
      Coord.colonneMissions.majReservee();
      return;
    }
    /* Écrans plein cadre : la colonne des missions est masquée. */
    if (h === "/presentation") { Coord.colonneMissions.masquer(); await ecrans.presentation(effacer()); return; }
    /* M-COORD-MODE-LOCAL-01 : page « Étude sur répertoire » (Mode Local). */
    if (h === "/modelocal") { Coord.colonneMissions.masquer(); await ecrans.modelocal(effacer()); return; }
    /* M-COORD-PROJET-01 : onglet Projet (public, statique). */
    if (h === "/projet") { Coord.colonneMissions.masquer(); await ecrans.projet(effacer()); return; }
    if (h === "/apropos") { Coord.colonneMissions.masquer(); await ecrans.apropos(effacer()); return; }
    /* M-COORD-BANDEAU-01 : pages publiques du bandeau — Démo (Bar des
     * IA) et Missions (outils à venir). Aucune API, session non requise. */
    if (h === "/bar") { Coord.colonneMissions.masquer(); await ecrans.bar(effacer()); return; }
    /* M-COORD-DEMO-04 (pilote 03/12) : entrée du bouton « Démo » — choix
     * entre les deux démos (Chat inter et multi-IA → /bar ; Analyse de
     * document multi IA → création type document). Page publique ; bandeau
     * de gauche ouvert si session (aucun appel API anonyme). */
    if (h === "/demo") {
      await ecrans.demo(effacer());
      if (session) { majBandeau(null); } else { Coord.colonneMissions.masquer(); }
      return;
    }
    /* M-COORD-VOLET-02 (pilote 03/12) : cliquer « Missions » ouvre AUSSI
     * le bandeau de gauche, comme « Démo » — la page des outils reste
     * l'écran principal. Sans session, le bandeau reste masqué (aucun
     * appel API anonyme : pas de bloc d'erreur dans le volet). */
    if (h === "/outils") {
      await ecrans.outils(effacer());
      if (session) { majBandeau(null); } else { Coord.colonneMissions.masquer(); }
      return;
    }
    /* M-COORD-ENGINE-04 : la page Engine est PUBLIQUE (décision pilote
     * M-COORD-ENGINE-02) — elle doit s'afficher SANS session, le serveur
     * contrôle déjà seul les données (GET public, POST de test admin).
     * Le contrôle de session arrive APRÈS cette route. */
    if (h === "/engine") { Coord.colonneMissions.masquer(); await ecrans.console(effacer()); return; }
    /* M-COORD-TARIFS-02 : page publique des prix des tokens, intégrée
     * au site (pilote 04/12 : même entête, assets /assets/, i18n
     * central) ; l'ancienne page autonome tarifs.html redirige ici. */
    if (h === "/tarifs") { Coord.colonneMissions.masquer(); await ecrans.tarifs(effacer()); return; }
    if (!session) {
      if (h.indexOf("/mission/") === 0 || h === "/creation") { /* conserve le chemin */ }
      Coord.colonneMissions.masquer();
      await ecrans.connexion(effacer());
      /* M-COORD-USERS-01 : message unique de fin de session
       * (expiration apres 10 minutes d'inactivite). */
      if (messageSession) {
        const c = contenu();
        const d = el("div", "erreur");
        d.textContent = t(messageSession);
        c.insertBefore(d, c.firstChild);
        messageSession = null;
      }
      return;
    }
    /* M-COORD-USERS-01 (spec section 3) : Mon historique, sessions du
     * compte (connexion, fin, motif) et essais demo. */
    if (h === "/historique") {
      Coord.colonneMissions.masquer();
      await ecrans.historique(effacer());
      return;
    }
    if (h === "/creation") { await ecrans.creation(effacer()); majBandeau(null); return; }
    /* M-COORD-FGH-01 : onboarding du repo GitHub du client (partage
     * fine-grained, carte d'état, lancement de mission GitHub). */
    if (h === "/github") { Coord.colonneMissions.masquer(); await ecrans.github(effacer()); return; }
    /* M-COORD-API-STATUS-01 : console de supervision (admin serveur). */
    if (h === "/console") { Coord.colonneMissions.masquer(); await ecrans.console(effacer()); return; }
    /* M-COORD-ENGINE-01 : /engine = alias du bouton Engine ; la console
     * reste contrôlée côté serveur (403 si non admin). */
    if (h === "/engine") { Coord.colonneMissions.masquer(); await ecrans.console(effacer()); return; }
    /* Écrans deux volets : colonne des missions visible. */
    const m = h.match(/^\/mission\/([^/]+)$/);
    if (m) {
      const id = decodeURIComponent(m[1]);
      await ecrans.mission(effacer(), id);
      majBandeau(id);
      return;
    }
    await ecrans.accueil(effacer());
    majBandeau(null);
  }

  function naviguer(cible) {
    /* Accepte l'ancien format "#/xxx" et le nouveau "/xxx". */
    const cheminCible = cible.indexOf("#/") === 0 ? cible.slice(1) : cible;
    if (cheminCible === window.location.pathname) {
      routerProtege();
      return;
    }
    history.pushState({}, "", cheminCible);
    routerProtege();
  }

  /* routerProtege : toute erreur d'écran est AFFICHÉE (cause +
   * Réessayer) au lieu de devenir une promesse rejetée silencieuse
   * (incident M-COORD-UI-01 : un écran vide sans explication). */
  function afficherErreurFatale(e) {
    const c = contenu();
    c.textContent = "";
    messageErreur(c, "ui.erreurDemarrage",
      { motif: (e && e.message) ? e.message : String(e) });
    c.appendChild(bouton("ui.reessayer", function () { window.location.reload(); }, "principal"));
  }

  async function routerProtege() {
    try {
      await router();
    } catch (e) {
      afficherErreurFatale(e);
    }
  }

  async function demarrerInterne() {
    initLangue();
    document.documentElement.lang = langue === "zh" ? "zh-Hans" : langue;
    appliquerMetadonnees();
    appliquerTextesStatiques();
    Coord.colonneMissions.init();
    document.getElementById("select-langue").addEventListener("change", function (e) {
      changerLangue(e.target.value);
    });
    document.getElementById("btn-engine").addEventListener("click", function () {
      naviguer("/engine");
    });
    document.getElementById("btn-projet").addEventListener("click", function () {
      naviguer("/projet");
    });
    /* M-COORD-BANDEAU-01 : « Missions » ouvre la page des outils
     * (la bascule de colonne est retirée de colonne-missions.js).
     * M-COORD-ENTETE-06 (pilote 03/12) : le bouton « Démo » est
     * conservé, à gauche de Missions ; il ouvre l'écran de création
     * (choix du type : Chat, Codage, Document, Bar des IA).
     * « Se connecter / Se déconnecter » (btn-compte) est à droite
     * d'Engine dans entete-nav, le bouton thème juste après. */
    document.getElementById("btn-demo").addEventListener("click", function () {
      naviguer("/demo");
    });
    document.getElementById("btn-missions").addEventListener("click", function () {
      naviguer("/outils");
    });
    document.getElementById("btn-compte").addEventListener("click", async function () {
      if (session) {
        await requete("POST", "/api/deconnexion");
        session = null;
      }
      /* Sans session, le routeur affiche l'écran de connexion. */
      naviguer("/accueil");
    });
    initTheme();
    /* M-COORD-USERS-01 : toute activite (clic, frappe, defilement,
     * toucher) rearme la veille de 10 minutes. */
    ["click", "keydown", "scroll", "touchstart"].forEach(function (ev) {
      document.addEventListener(ev, toucherVeille, { passive: true });
    });
    chargerVersion();
    window.addEventListener("popstate", function () { routerProtege(); });
    /* M-COORD-SEO-01 : redirection des anciennes URL #/xxx. */
    const rep = await requete("GET", "/api/session");
    if (rep.statut === 200 && rep.donnees && rep.donnees.compte) {
      session = rep.donnees;
      armerVeille();
    }
    await routerProtege();
  }

  async function demarrer() {
    /* Dernier filet (M-COORD-UI-01, S5) : JAMAIS un écran figé sans
     * explication. Toute erreur au démarrage affiche la cause et un
     * bouton « Réessayer » au lieu du « Chargement… » muet. */
    try {
      await demarrerInterne();
    } catch (e) {
      afficherErreurFatale(e);
    }
  }

  return {
    t: t, requete: requete, el: el, bouton: bouton, texte: texte,
    /* M-COORD-CONNECT-01 : langue courante, pour lire la spécialité
     * i18n envoyée par le catalogue serveur. */
    langue: function () { return langue; },
    messageErreur: messageErreur, libelleEtat: libelleEtat, pastilleEtat: pastilleEtat,
    statutClient: statutClient, pastilleClient: pastilleClient, libelleStatutClient: libelleStatutClient,
    naviguer: naviguer, router: router, demarrer: demarrer,
    ecrans: ecrans,
    getSession: function () { return session; },
    setSession: function (s) { session = s; armerVeille(); }
  };
})();
