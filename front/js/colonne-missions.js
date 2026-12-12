"use strict";
/* Colonne MISSIONS (mission M-COORD-UI-01, S1) : volet gauche de
 * l'espace connecté. Bouton « + Nouvelle mission », liste des
 * missions (pastille client, nom, libellé du statut client), missions
 * clôturées visibles, rafraîchie à chaque navigation. Sur mobile
 * (< 720 px), la colonne est repliée derrière le bouton « Missions »
 * de l'en-tête. Données : GET /api/projets puis GET /api/projets/{id}
 * (aucune nouvelle route côté serveur).
 * M-COORD-BANDEAU-02 (pilote 06/12/2026) : le bandeau ne reste plus
 * vide pendant le chargement — rendu immédiat depuis le cache
 * mémoire, rafraîchissement en tâche de fond, détails des missions
 * chargés EN PARALLÈLE (plus de GET séquentiels), squelette
 * « chargement » au premier affichage, et garde de génération pour
 * que deux rendus concurrents ne se marchent pas dessus. */
(function () {
  const EVENEMENTS_BINOME = ["PROPOSITION_ORDRE", "QUALIFICATION", "VALIDATION", "PUBLICATION", "TRANSMISSION"];

  /* M-COORD-BANDEAU-02 : cache mémoire de la dernière liste rendue
   * (vidée après une suppression). Il rend le bandeau INSTANTANÉ à
   * chaque navigation ; la vérité serveur arrive ensuite en tâche
   * de fond et ne reconstruit la liste que si elle a changé. */
  let cacheMissions = null;
  /* Garde de génération : chaque appel de rendre() incrémente le
   * compteur ; une réponse réseau obsolète (nouvelle navigation
   * entre-temps) est simplement jetée. */
  let generation = 0;

  function selectionContient(id, cibles) {
    return cibles.indexOf(id) !== -1;
  }

  function panneau() { return document.getElementById("col-missions"); }

  async function chargerMissions() {
    /* Retourne {missions: [...]} ou {erreur: motif}. */
    const rep = await Coord.requete("GET", "/api/projets");
    if (rep.statut !== 200 || !rep.donnees) {
      return { erreur: (rep.donnees && rep.donnees.motif) || Coord.t("app.erreurReseau") };
    }
    const ids = rep.donnees.projets || [];
    /* M-COORD-BANDEAU-02 : détails chargés EN PARALLÈLE — un seul
     * aller-retour de latence au lieu de N séquentiels (cause
     * principale du bandeau vide sur mobile). */
    const reponses = await Promise.all(ids.map(function (id) {
      return Coord.requete("GET", "/api/projets/" + encodeURIComponent(id))
        .then(function (r) { return (r.statut === 200 && r.donnees) ? r.donnees : null; })
        .catch(function () { return null; });
    }));
    const missions = [];
    reponses.forEach(function (d) { if (d) { missions.push(d); } });
    /* Pilote 01/12/2026 : la colonne classe les missions de la
     * plus recente (en haut) a la plus ancienne (en bas), sur la
     * date de creation instant_utc (defaut 0 si absent). */
    missions.sort(function (a, b) {
      const da = Date.parse(a.instant_utc || "") || 0;
      const db = Date.parse(b.instant_utc || "") || 0;
      return db - da;
    });
    return { missions: missions };
  }

  function squelette(aside) {
    /* En-tête passif « Historique » (M-COORD-DEMO-09, pilote
     * 03/12/2026) : affiché IMMÉDIATEMENT, avant tout réseau. */
    const titreCol = document.createElement("h2");
    titreCol.className = "col-titre";
    titreCol.setAttribute("data-i18n", "ui.historique");
    titreCol.textContent = Coord.t("ui.historique");
    aside.appendChild(titreCol);
    /* Première visite sans cache : note de chargement visible
       plutôt qu'un bandeau vide. */
    const note = Coord.el("p", "aide", "ui.chargementHistorique");
    note.id = "col-chargement";
    aside.appendChild(note);
  }

  function construireListe(aside, missions, idCourant) {
    if (missions.length === 0) {
      aside.appendChild(Coord.el("p", "aide", "accueil.vide"));
      return;
    }
    const liste = document.createElement("ul");
    liste.className = "liste-missions";
    /* Pilote 01/12/2026 (tour 9) : sélection multiple + poubelle
     * en bas de la colonne pour effacer les missions. */
    const coches = {};
    const poubelle = document.createElement("button");
    poubelle.type = "button";
    poubelle.className = "bouton bloc poubelle-missions";
    poubelle.textContent = Coord.t("ui.supprimerMissions");
    poubelle.disabled = true;
    function nbSelectionnees() {
      let n = 0;
      Object.keys(coches).forEach(function (k) { if (coches[k]) { n++; } });
      return n;
    }
    missions.forEach(function (p) {
      const li = document.createElement("li");
      li.className = "ligne-mission-li";
      const coche = document.createElement("input");
      coche.type = "checkbox";
      coche.className = "coche-mission";
      coche.setAttribute("aria-label", Coord.t("ui.cocheMission", { mission: p.id }));
      coche.addEventListener("change", function () {
        coches[p.id] = coche.checked;
        poubelle.disabled = nbSelectionnees() === 0;
      });
      li.appendChild(coche);
      const boutonMission = document.createElement("button");
      boutonMission.type = "button";
      boutonMission.className = "ligne-mission" + (p.id === idCourant ? " actuelle" : "");
      if (p.id === idCourant) { boutonMission.setAttribute("aria-current", "page"); }
      boutonMission.appendChild(document.createTextNode(Coord.pastilleClient(p.etat) + " "));
      const nom = Coord.el("span", "mission-nom mono");
      nom.textContent = p.id;
      boutonMission.appendChild(nom);
      /* M-COORD-CREATION-01 (D6) : type de mission affiché dans le
       * bandeau, à côté du nom. */
      if (p.type) {
        const badge = Coord.el("span", "mission-type");
        badge.textContent = Coord.t("mission.type." + p.type);
        boutonMission.appendChild(badge);
      }
      const libelle = Coord.el("span", "mission-statut");
      libelle.textContent = Coord.libelleStatutClient(p.etat);
      boutonMission.appendChild(libelle);
      /* Pilote 01/12/2026 : date de creation affichee sur la ligne
       * (jj/mm/aaaa hh:mm, format local du navigateur). */
      if (p.instant_utc && !isNaN(Date.parse(p.instant_utc))) {
        const d = new Date(p.instant_utc);
        const date = Coord.el("span", "mission-date");
        date.textContent = d.toLocaleDateString() + " " +
          d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
        boutonMission.appendChild(date);
      }
      boutonMission.addEventListener("click", function () {
        fermer();
        Coord.naviguer("/mission/" + encodeURIComponent(p.id));
      });
      li.appendChild(boutonMission);
      liste.appendChild(li);
    });
    aside.appendChild(liste);
    poubelle.addEventListener("click", async function () {
      const cibles = Object.keys(coches).filter(function (k) { return coches[k]; });
      if (cibles.length === 0) { return; }
      if (!window.confirm(Coord.t("ui.supprimerConfirm", { n: cibles.length }))) { return; }
      poubelle.disabled = true;
      let echecs = 0;
      for (let i = 0; i < cibles.length; i++) {
        const rep = await Coord.requete("DELETE", "/api/projets/" + encodeURIComponent(cibles[i]));
        if (rep.statut !== 200) { echecs++; coches[cibles[i]] = false; }
        else { delete coches[cibles[i]]; }
      }
      if (echecs > 0) {
        window.alert(Coord.t("ui.supprimerKo", { n: echecs }));
        poubelle.disabled = nbSelectionnees() === 0;
        return;
      }
      /* Le cache est vidée : le prochain rendu repart du serveur. */
      cacheMissions = null;
      /* Mission affichée supprimée : retour à l'accueil. */
      if (coches[idCourant] || selectionContient(idCourant, cibles)) {
        Coord.naviguer("/accueil");
        return;
      }
      rendre(idCourant);
    });
    aside.appendChild(poubelle);
  }

  function renduAvecErreur(aside, motif, idCourant) {
    const blocErreur = Coord.el("div", "erreur");
    blocErreur.appendChild(document.createTextNode(
      Coord.t("ui.erreurChargement", { motif: motif })));
    aside.appendChild(blocErreur);
    aside.appendChild(Coord.bouton("ui.reessayer", function () { rendre(idCourant); }));
  }

  async function rendre(idCourant) {
    generation += 1;
    const maGeneration = generation;
    const aside = panneau();
    aside.textContent = "";
    /* M-COORD-VOLET-01 : la poignee de largeur vit dans le volet. */
    attacherPoignee(aside);
    squelette(aside);
    /* Cache d'abord : la liste précédente s'affiche TOUT DE SUITE,
     * même avant que le réseau réponde. */
    if (cacheMissions && cacheMissions.length > 0) {
      construireListe(aside, cacheMissions, idCourant);
    }
    const resultat = await chargerMissions();
    /* Une autre navigation a relancé rendre() : cette réponse est
     * obsolète, on ne touche plus au DOM. */
    if (maGeneration !== generation) { return; }
    if (resultat.erreur) {
      /* Sans cache : bloc d'erreur + bouton Réessayer. Avec cache :
       * la liste reste affichée, l'erreur est silencieuse (le
       * bandeau n'est jamais vidé par un échec réseau). */
      if (!cacheMissions) {
        aside.textContent = "";
        attacherPoignee(aside);
        renduAvecErreur(aside, resultat.erreur, idCourant);
      }
      return;
    }
    const missions = resultat.missions;
    /* Reconstruire uniquement si la liste a changé (sinon on
       préserve les cases cochées en cours). */
    const identique = cacheMissions && JSON.stringify(cacheMissions) === JSON.stringify(missions);
    cacheMissions = missions;
    if (identique) { return; }
    aside.textContent = "";
    attacherPoignee(aside);
    squelette(aside);
    construireListe(aside, missions, idCourant);
  }

  /* ---- M-COORD-VOLET-01 : largeur du volet reglable ----
   * Poignee sur le bord droit du volet : le pilote choisit la
   * largeur, memorisee dans le navigateur (localStorage,
   * best-effort). Bornes de securite : minimum 90 px, maximum
   * 90 % de l ecran sur mobile (tiroir), 480 px sur desktop.
   * Fleches clavier : +/- 16 px (accessibilite). */
  const CLE_LARGEUR = "coord-largeur-col-missions";
  const LARGEUR_MIN = 90;

  function largeurMax() {
    return window.innerWidth < 720 ?
      Math.min(Math.round(window.innerWidth * 0.9), 480) : 480;
  }

  function borneLargeur(px) {
    const n = parseInt(px, 10);
    if (!isFinite(n)) { return null; }
    if (n < LARGEUR_MIN) { return LARGEUR_MIN; }
    const max = largeurMax();
    return n > max ? max : n;
  }

  function appliquerLargeur(px) {
    const n = borneLargeur(px);
    if (n !== null) { panneau().style.width = n + "px"; }
    return n;
  }

  function memoriserLargeur(px) {
    const n = borneLargeur(px);
    if (n === null) { return; }
    try { window.localStorage.setItem(CLE_LARGEUR, String(n)); } catch (e) { /* stockage indisponible */ }
  }

  function restaurerLargeur() {
    let v = null;
    try { v = window.localStorage.getItem(CLE_LARGEUR); } catch (e) { /* stockage indisponible */ }
    if (v !== null) { appliquerLargeur(v); }
  }

  let poigneeCol = null;
  let glisse = null;

  function creerPoignee() {
    const p = document.createElement("div");
    p.className = "poignee-col";
    p.setAttribute("role", "separator");
    p.setAttribute("aria-orientation", "vertical");
    p.setAttribute("aria-label", Coord.t("ui.largeurVolet"));
    p.tabIndex = 0;
    p.addEventListener("pointerdown", function (e) {
      e.preventDefault();
      try { p.setPointerCapture(e.pointerId); } catch (err) { /* capture indisponible */ }
      glisse = { x: e.clientX, largeur: panneau().getBoundingClientRect().width };
      p.classList.add("active");
    });
    p.addEventListener("pointermove", function (e) {
      if (!glisse) { return; }
      appliquerLargeur(glisse.largeur + (e.clientX - glisse.x));
    });
    const finGlisse = function () {
      if (!glisse) { return; }
      glisse = null;
      p.classList.remove("active");
      memoriserLargeur(panneau().getBoundingClientRect().width);
    };
    p.addEventListener("pointerup", finGlisse);
    p.addEventListener("pointercancel", finGlisse);
    p.addEventListener("keydown", function (e) {
      const pas = e.key === "ArrowLeft" ? -16 : (e.key === "ArrowRight" ? 16 : 0);
      if (!pas) { return; }
      e.preventDefault();
      const n = appliquerLargeur(panneau().getBoundingClientRect().width + pas);
      if (n !== null) { memoriserLargeur(n); }
    });
    return p;
  }

  function attacherPoignee(aside) {
    /* rendre() vide le volet a chaque affichage : la poignee est
       creee une fois puis reattachee (position absolue sur le bord
       droit, hors du flux). */
    if (!poigneeCol) { poigneeCol = creerPoignee(); }
    aside.appendChild(poigneeCol);
  }

/* ---- visibilité ---- */
  let idCourant = null;

  function maj(idMission) {
    idCourant = idMission || null;
    const aside = panneau();
    aside.classList.remove("cache");
    aside.classList.remove("repliee");
    rendre(idCourant);
    majErgo();
  }

  function masquer() {
    panneau().classList.add("cache");
    fermer();
    majErgo();
  }

  /* ---- M-COORD-VOLET-ERGO (pilote 06/12/2026) : petite poignee
     fixe dormant au bord gauche de l ecran pour rappeler le volet
     Missions. Visible uniquement avec une session active et quand
     le volet est masque ou replie (desktop) ou ferme (mobile). */
  function majErgo() {
    const b = document.getElementById("volet-ergo");
    if (!b) { return; }
    const aside = panneau();
    b.setAttribute("aria-label", Coord.t("ui.ergoVolet"));
    b.title = Coord.t("ui.ergoVolet");
    let visible = false;
    if (Coord.getSession()) {
      if (window.innerWidth < 720) { visible = !ouvert(); }
      else { visible = aside.classList.contains("cache") || aside.classList.contains("repliee"); }
    }
    b.classList.toggle("visible", visible);
  }

  function actionErgo() {
    if (window.innerWidth < 720) { ouvrirTiroir(); return; }
    maj(idCourant);
  }

  /* ---- repli mobile ---- */
  function ouvert() { return panneau().classList.contains("ouvert"); }

  function fermer() { panneau().classList.remove("ouvert"); majErgo(); }

  /* M-COORD-DEMO-09 (pilote 03/12/2026) : ouverture du tiroir sur
   * mobile (mesure de l'en-tête fixe inchangée, puis classe
   * .ouvert). Utilisée par le swipe et par basculer(). */
  function ouvrirTiroir() {
    const aside = panneau();
    aside.classList.remove("cache");
    const entete = document.querySelector(".entete");
    if (entete) {
      const bas = Math.round(entete.getBoundingClientRect().bottom);
      aside.style.top = bas + "px";
      aside.style.maxHeight = "calc(100vh - " + bas + "px)";
    }
    aside.classList.add("ouvert");
    rendre(idCourant);
    majErgo();
  }

  function basculer() {
    /* Desktop (M-COORD-UI-02 v2) : le bouton « Missions » replie ou
     * déplie la colonne (classe .repliee). Mobile : tiroir existant. */
    if (window.innerWidth >= 720) {
      const aside = panneau();
      if (aside.classList.contains("cache")) { maj(idCourant); return; }
      aside.classList.toggle("repliee");
      majErgo();
      return;
    }
    const aside = panneau();
    if (ouvert()) { fermer(); } else { ouvrirTiroir(); }
  }

  /* Initialisation des interactions : appelé par Coord.demarrer. */
  function init() {
    /* M-COORD-BANDEAU-01 : le bouton « Missions » du bandeau ouvre
     * désormais la page des outils (app.js) ; la bascule manuelle du
     * volet n'existe plus, il reste piloté par les écrans (maj/montrer). */
    /* Fermeture au clic en dehors du panneau (mobile). */
    document.addEventListener("click", function (e) {
      const aside = panneau();
      if (!ouvert()) { return; }
      if (aside.contains(e.target) || document.getElementById("btn-missions").contains(e.target) || document.getElementById("volet-ergo").contains(e.target)) { return; }
      fermer();
    });
    /* M-COORD-DEMO-09 (pilote 03/12/2026) : sur mobile, le bandeau
     * latéral s'ouvre par un swipe de gauche à droite PARTI du bord
     * gauche de l'écran (zone <= 32 px) et se ferme par un swipe de
     * droite à gauche. Le geste vertical (défilement) est ignoré ;
     * le geste ne se déclenche que sur un déplacement horizontal net
     * (> 48 px). */
    var swipeX = null;
    var swipeY = null;
    document.addEventListener("touchstart", function (e) {
      if (window.innerWidth >= 720) { swipeX = null; return; }
      const t = e.changedTouches[0];
      /* Fermeture : le geste peut partir de n'importe où quand le
         tiroir est ouvert ; ouverture : uniquement du bord gauche. */
      if (ouvert() || t.clientX <= 32) {
        swipeX = t.clientX;
        swipeY = t.clientY;
      } else {
        swipeX = null;
      }
    }, { passive: true });
    document.addEventListener("touchend", function (e) {
      if (swipeX === null) { return; }
      const t = e.changedTouches[0];
      const dx = t.clientX - swipeX;
      const dy = Math.abs(t.clientY - (swipeY || 0));
      swipeX = null;
      swipeY = null;
      if (dy > 44) { return; } /* défilement vertical, pas un swipe */
      if (dx > 48 && !ouvert()) { ouvrirTiroir(); }
      else if (dx < -48 && ouvert()) { fermer(); }
    }, { passive: true });
    /* M-COORD-VOLET-01 : largeur memorisee appliquee au demarrage,
     * puis re-bornee si la fenetre change (mobile). */
    restaurerLargeur();
    window.addEventListener("resize", function () { restaurerLargeur(); majErgo(); });
    const ergoB = document.createElement("button");
    ergoB.id = "volet-ergo";
    ergoB.type = "button";
    ergoB.className = "volet-ergo";
    ergoB.appendChild(document.createTextNode("\u27E9"));
    ergoB.addEventListener("click", actionErgo);
    document.body.appendChild(ergoB);
    majErgo();
  }

  /* M-COORD-USERS-01 (spec section 2) : bandeau des comptes non
   * gestionnaires. Aucun appel reseau : l'identite, le role et le
   * quota demo viennent de la reponse /api/session (deja chargee par
   * app.js). L'email y est complet : c'est SON PROPRE compte. */
  function majUtilisateur() {
    const aside = panneau();
    aside.textContent = "";
    attacherPoignee(aside);
    const s = (Coord.getSession && Coord.getSession()) || {};
    aside.appendChild(Coord.el("h2", "col-titre", "bandeau.compte"));
    const carte = Coord.el("div", "carte bandeau-compte");
    const email = Coord.el("p", "mono bandeau-email");
    email.textContent = s.compte || "";
    carte.appendChild(email);
    carte.appendChild(Coord.el("p", null,
      "bandeau.role." + (s.role || "utilisateur")));
    if (s.quota_demo) {
      const quota = Coord.el("p", null);
      quota.textContent = Coord.t("bandeau.quotaDemo",
        { consomme: s.quota_demo.consomme, cible: s.quota_demo.cible });
      carte.appendChild(quota);
    }
    aside.appendChild(carte);
    aside.appendChild(Coord.bouton("bandeau.monHistorique", function () {
      fermer();
      Coord.naviguer("/historique");
    }, "bloc"));
  }

  /* M-COORD-USERS-02 (pilote 09/12/2026) : bandeau des comptes non
   * gestionnaires connectes. Lecture discrete : carte de compte (comme
   * majUtilisateur) PUIS liste des missions du site en lecture seule,
   * chaque ligne portant le badge « reservee aux clients ». Aucune
   * case a cocher, aucune poubelle, aucun clic de fiche : le detail
   * reste reserve au gestionnaire (controle serveur). */
  async function majReservee() {
    const aside = panneau();
    aside.textContent = "";
    attacherPoignee(aside);
    const s = (Coord.getSession && Coord.getSession()) || {};
    aside.appendChild(Coord.el("h2", "col-titre", "bandeau.compte"));
    const carte = Coord.el("div", "carte bandeau-compte");
    const email = Coord.el("p", "mono bandeau-email");
    email.textContent = s.compte || "";
    carte.appendChild(email);
    carte.appendChild(Coord.el("p", null,
      "bandeau.role." + (s.role || "utilisateur")));
    if (s.quota_demo) {
      const quota = Coord.el("p", null);
      quota.textContent = Coord.t("bandeau.quotaDemo",
        { consomme: s.quota_demo.consomme, cible: s.quota_demo.cible });
      carte.appendChild(quota);
    }
    aside.appendChild(carte);
    aside.appendChild(Coord.bouton("bandeau.monHistorique", function () {
      fermer();
      Coord.naviguer("/historique");
    }, "bloc"));
    /* Liste reservee : meme source que le gestionnaire (l'API ne
     * renvoie au role utilisateur que nom et statut, filtre serveur). */
    const intro = Coord.el("p", null, "ui.missionsReserveesIntro");
    aside.appendChild(intro);
    const charge = await chargerMissions();
    const liste = document.createElement("ul");
    liste.className = "liste-missions";
    if (charge.erreur || !charge.missions || charge.missions.length === 0) {
      const vide = Coord.el("p", "aide", "accueil.vide");
      aside.appendChild(vide);
    } else {
      charge.missions.forEach(function (p) {
        const li = document.createElement("li");
        li.className = "ligne-mission-li";
        const ligne = document.createElement("p");
        ligne.className = "ligne-mission";
        ligne.appendChild(document.createTextNode(Coord.pastilleClient(p.etat) + " "));
        const nom = Coord.el("span", "mission-nom mono");
        nom.textContent = p.id;
        ligne.appendChild(nom);
        const libelle = Coord.el("span", "mission-statut");
        libelle.textContent = Coord.libelleStatutClient(p.etat);
        ligne.appendChild(libelle);
        const badge = Coord.el("span", "mission-type");
        badge.textContent = Coord.t("ui.missionReserveeClients");
        ligne.appendChild(badge);
        li.appendChild(ligne);
        liste.appendChild(li);
      });
      aside.appendChild(liste);
    }
  }

  Coord.colonneMissions = {
    maj: maj, masquer: masquer, init: init, majUtilisateur: majUtilisateur,
    majReservee: majReservee,
    evenementsBinome: EVENEMENTS_BINOME
  };
})();
