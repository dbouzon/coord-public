"use strict";
/* COORD front — écran CRÉATION (M-COORD-CREATION-04, pilote 04/12/2026)
 * : DEUX pages dédiées uniquement — « Analyse de document multi IA »
 * (/creation?type=document, par défaut) et « Chat inter & multi IA »
 * (/creation?type=bar). L'ancienne page générique (types chat/codage,
 * sources Drive/GitHub, missions avec dossiers, missions filles) est
 * DÉBRANCHÉE : /creation sans type redirige vers la page document.
 * Les missions déjà créées restent consultables et pilotables à 100 %
 * depuis l'écran de mission. */
(function () {
  async function afficher(contenu) {
    /* M-COORD-CREATION-04 : seuls bar et document existent ; tout
     * autre paramètre (ou son absence) redirige vers document. */
    var typeInitial = "document";
    try {
      var t = new URLSearchParams(window.location.search).get("type");
      if (t === "bar" || t === "document" || t === "chat" || t === "atelier" ||
        t === "resolution") { typeInitial = t; }
      else { history.replaceState({}, "", "/creation?type=document"); }
    } catch (e) { /* silencieux : défaut document */ }
    const modeBar = typeInitial === "bar";
    const modeDoc = typeInitial === "document";
    /* M-COORD-DEMO-05 (pilote 06/12) : troisieme page — le debat
     * DIVERGENT du binome (Coord-D, parcours debat.go). */
    const modeChat = typeInitial === "chat";
    const modeAtelier = typeInitial === "atelier";
    /* NOTE-FRONT-RESOLUTION-01 : mission resolution — chambre COORD-C. */
    const modeRes = typeInitial === "resolution";
    var cleTitre = modeBar ? "creation.titreBar" : (modeChat ? "creation.titreChat" :
      (modeAtelier ? "creation.titreAtelier" :
      (modeRes ? "creation.titreResolution" : "creation.titreDoc")));
    contenu.appendChild(Coord.el("h1", null, cleTitre));
    /* M-COORD-BAR-HUANG-01 : illustration du bar des IA en tete
     * de page, uniquement en mode bar (photo fournie par le pilote). */
    /* Pilote 08/12 (M-COORD-ATELIER-FUSEE-01) : illustration de l atelier
     * (fusee) en tete de page, uniquement en mode atelier. */
    if (modeAtelier) {
      const atelierHero = document.createElement("img");
      atelierHero.src = "/assets/atelier-fusee.jpg";
      atelierHero.alt = "Atelier des IA";
      atelierHero.className = "bar-hero";
      contenu.appendChild(atelierHero);
    }
    if (modeBar) {
      const barHero = document.createElement("img");
      barHero.src = "/assets/bar-huang.jpg";
      barHero.alt = "Bar chez Huang, accueil des IA";
      barHero.className = "bar-hero";
      contenu.appendChild(barHero);
    }
    const carte = Coord.el("div", "carte page-bar");
    const erreur = Coord.el("div");

    /* ---- Nom (16 caractères libres sur les deux pages). ---- */
    const blocNom = Coord.el("div", null);
    blocNom.id = "creer-bloc-nom";
    const labelNom = Coord.el("label", null, modeBar ? "creation.nomBar" : "creation.nomDoc");
    blocNom.appendChild(labelNom);
    const champNom = document.createElement("input");
    champNom.type = "text";
    champNom.id = "creer-nom";
    champNom.maxLength = 16;
    blocNom.appendChild(champNom);
    /* Pilote 04/12 : plus de saisie du nom, ni en mode document ni
     * en mode bar (chat inter-IA) : la mission se nomme elle-meme
     * (16 car. max, derive du theme) cote serveur, des le demarrage
     * de la discussion ; le nom genere est enregistre dans
     * l historique (c est l identifiant de la mission). */

    /* ---- Console et tarifs (badges prix indicatifs, silencieux). ---- */
    /* M-COORD-IAS-TARIFS (pilote 04/12/2026) : la liste des IA des
     * pages Démo est celle de la page tarifs — clés de /api/tarifs,
     * même tri (prix d'entrée croissant), sans autre jugement. */
    function listeIATarifs() {
      var tarifs = (etatTarifs && etatTarifs.tarifs) || {};
      function prixEntree(e) { return (e && ((e.entree_compte !== null && e.entree_compte !== undefined) ? e.entree_compte : e.entree_marche)) || Infinity; }
      function prixSortie(e) { return (e && ((e.sortie_compte !== null && e.sortie_compte !== undefined) ? e.sortie_compte : e.sortie_marche)) || Infinity; }
      return Object.keys(tarifs).sort(function (a, b) {
        var d = prixEntree(tarifs[a]) - prixEntree(tarifs[b]);
        if (d !== 0) { return d; }
        d = prixSortie(tarifs[a]) - prixSortie(tarifs[b]);
        if (d !== 0) { return d; }
        return a < b ? -1 : (a > b ? 1 : 0);
      });
    }
    var etatTarifs = null;

    /* Pilote 04/12 : etat actif/inactif du connecteur, importe de
       /api/tarifs et affiche sur les cartes des deux pages de
       creation (chat inter-IA et analyse de document). */
    function badgeEtat(f) {
      var actif = !!(etatTarifs && etatTarifs.tarifs &&
        etatTarifs.tarifs[f] && etatTarifs.tarifs[f].actif === true);
      var s = document.createElement("span");
      s.className = "agent-etat " + (actif ? "etat-actif" : "etat-inactif");
      s.textContent = Coord.t(actif ? "tarifs.actif" : "tarifs.inactif");
      return s;
    }
    try {
      const tr = await Coord.requete("GET", "/api/tarifs");
      if (tr.statut === 200 && tr.donnees && tr.donnees.tarifs) {
        etatTarifs = tr.donnees;
      }
    } catch (e) { /* silencieux */ }

    /* M-COORD-DEMO-03 : ordre de la page Engine — actifs d'abord du
     * plus rapide au plus lent, puis non actifs, tie-break alphabétique. */
    function trierOrdreEngine(liste) {
      function estActif(f) {
        return !!(f && f.active === true && f.etat !== "ERREUR");
      }
      function latence(f) {
        return (typeof f.ping_ms === "number" && f.ping_ms >= 0) ? f.ping_ms : Infinity;
      }
      return (liste || []).slice().sort(function (a, b) {
        var aa = estActif(a), bb = estActif(b);
        if (aa !== bb) { return aa ? -1 : 1; }
        var la = latence(a), lb = latence(b);
        if (la === Infinity && lb === Infinity) { return a.fournisseur < b.fournisseur ? -1 : 1; }
        if (la === Infinity) { return 1; }
        if (lb === Infinity) { return -1; }
        if (la !== lb) { return la - lb; }
        return a.fournisseur < b.fournisseur ? -1 : 1;
      });
    }

    /* M-COORD-TARIFS-01 : badge prix INDICATIF ; aucune clé = pas de
     * badge, jamais de blocage. */
    function badgeTarif(f) {
      var entree = (etatTarifs && etatTarifs.tarifs && etatTarifs.tarifs[f.fournisseur]) || null;
      if (!entree || entree.disponible !== true) { return null; }
      var e = (entree.entree_compte !== null && entree.entree_compte !== undefined)
        ? entree.entree_compte : entree.entree_marche;
      var s = (entree.sortie_compte !== null && entree.sortie_compte !== undefined)
        ? entree.sortie_compte : entree.sortie_marche;
      if (e === null || e === undefined || s === null || s === undefined) { return null; }
      function fmtTarif(x) {
        var v = String(Number(x).toFixed(3));
        if (v.indexOf(".") !== -1) { v = v.replace(/0+$/, "").replace(/[.]$/, ""); }
        return v;
      }
      var badge = document.createElement("span");
      badge.className = "badge-tarif";
      badge.textContent = fmtTarif(e) + " / " + fmtTarif(s) + " $/M";
      badge.setAttribute("aria-label", Coord.t("tarifs.badgeAria", { entree: fmtTarif(e), sortie: fmtTarif(s) }));
      var bulle = Coord.t("tarifs.indicatif");
      if (etatTarifs && etatTarifs.maj_marche) {
        bulle += " " + Coord.t("tarifs.maj", { date: etatTarifs.maj_marche });
      }
      badge.setAttribute("title", bulle);
      return badge;
    }

    /* ---- Champs propres à chaque page. ---- */
    var champPdf = null;
    var champThemeDoc = null;
    var champThemeBar = null;
    var contParticipantsBar = null;
    var casesParticipantsBar = [];
    var casesIADoc = [];
    var selectCoordinatriceAtelier = null;
    var zoneExigencesAtelier = null; // M-COORD-ATELIER-RELANCE-01 (R5)

    function participantsBarChoisis() {
      var choisis = [];
      for (var i = 0; i < casesParticipantsBar.length; i++) {
        if (casesParticipantsBar[i].checked) { choisis.push(casesParticipantsBar[i].value); }
      }
      return choisis;
    }

    function remplirParticipantsBar(fournisseurs) {
      if (!contParticipantsBar) { return; }
      contParticipantsBar.textContent = "";
      casesParticipantsBar = [];
      /* Pilote 06/12/2026 : seules les IA ACTIVES sont proposees sur
       * la page Bar des IA ; la liste exhaustive est conservee sur
       * les pages Engine et Tarifs. */
      var tous = listeIATarifs().filter(function (f) {
        return !!(etatTarifs && etatTarifs.tarifs &&
          etatTarifs.tarifs[f] && etatTarifs.tarifs[f].actif === true);
      });
      if (tous.length === 0) {
        contParticipantsBar.appendChild(Coord.el("div", "aide", "bar.repli"));
        return;
      }
      tous.forEach(function (f) {
        var carte = document.createElement("label");
        carte.className = "carte-agent";
        carte.htmlFor = "creer-part-" + f;
        var case_ = document.createElement("input");
        case_.type = "checkbox";
        case_.id = "creer-part-" + f;
        case_.value = f;
        var logo = Coord.el("span", "agent-logo");
        var im = document.createElement("img"); im.src = "/assets/logo-" + f + ".svg"; im.alt = f; im.className = "agent-logo-img"; im.onerror = function () { im.remove(); logo.textContent = (f || "?").slice(0, 2).toUpperCase(); }; logo.appendChild(im);
        var infos = Coord.el("span", "agent-infos");
        var nom = Coord.el("span", "agent-nom");
        nom.textContent = f;
        infos.appendChild(nom);
        var badgePart = badgeTarif({ fournisseur: f }); if (badgePart) { infos.appendChild(badgePart); }
        infos.appendChild(badgeEtat(f));
        carte.appendChild(case_);
        carte.appendChild(logo);
        carte.appendChild(infos);
        contParticipantsBar.appendChild(carte);
        casesParticipantsBar.push(case_);
      });
    }

    const contSources = Coord.el("div");
    carte.appendChild(contSources);
    const contRoles = Coord.el("div", "cont-roles");
    carte.appendChild(contRoles);

    /* M-COORD-ANALYSE-01 : radios analyse/critique + lecteur. */
    var radiosAnalyse = [];
    var radiosCritique = [];
    var radiosSynthese = [];
    /* M-COORD-ANALYSE-04 (pilote 06/12) : chaque role est choisi
     * dans un selecteur deroulant des IA ACTIVES. */
    function radioChoisi(selecteurs) {
      for (var i = 0; i < selecteurs.length; i++) {
        if (selecteurs[i].value) { return selecteurs[i].value; }
      }
      return "";
    }

    if (modeDoc || modeChat || modeAtelier || modeRes) {
      /* M-COORD-ANALYSE-01 (pilote 06/12) : les pages d'analyse
       * ont le même socle — thème/question, PDF URL ou local EN
       * OPTION, puis les deux connecteurs (analyse, critique). */
      if (modeAtelier) {
        /* Pilote 07/12 : vocation de l atelier (question comment). */
        contSources.appendChild(Coord.el("div", "aide", "atelier.vocation"));
      } else {
        contSources.appendChild(Coord.el("div", "aide", "creation.docAide"));
      }
      /* M-COORD-ANALYSE-03 (pilote 06/12) : ordre demande par le
       * pilote — 1) theme et question, 2) support PDF (URL ou
       * local), 3) connecteurs analyse / critique / synthese. */
      const blocThemeDoc = Coord.el("div", null);
      blocThemeDoc.id = "creer-bloc-theme-doc";
      blocThemeDoc.appendChild(Coord.el("label", null,
        modeAtelier ? "atelier.objectif" : (modeRes ? "creation.objectif" : "creation.themeDoc")));
      champThemeDoc = document.createElement("input");
      champThemeDoc.type = "text";
      champThemeDoc.id = "creer-theme-doc";
      champThemeDoc.maxLength = 200;
      blocThemeDoc.appendChild(champThemeDoc);
      contSources.appendChild(blocThemeDoc);
      if (modeAtelier) {
        contSources.appendChild(Coord.el("div", "aide", "atelier.objectifAide"));
      }
      /* Pilote 07/12 : plus d URL de PDF pour l atelier — depot local seul. */
      if (!modeAtelier) {
      const blocPdf = Coord.el("div", null);
      blocPdf.id = "creer-bloc-pdf";
      blocPdf.appendChild(Coord.el("label", null, "creation.pdfDoc"));
      champPdf = document.createElement("input");
      champPdf.type = "text";
      champPdf.id = "creer-pdf";
      champPdf.maxLength = 500;
      blocPdf.appendChild(champPdf);
      blocPdf.appendChild(Coord.el("div", "aide", "creation.pdfDocAide"));
      contSources.appendChild(blocPdf);
      }
      const blocPdfLocal = Coord.el("div", null);
      blocPdfLocal.id = "creer-bloc-pdf-local";
      blocPdfLocal.appendChild(Coord.el("label", null, "creation.pdfLocal"));
      const champPdfLocal = document.createElement("input");
      champPdfLocal.type = "file";
      champPdfLocal.id = "creer-pdf-local";
      champPdfLocal.accept = "application/pdf,.pdf";
      blocPdfLocal.appendChild(champPdfLocal);
      blocPdfLocal.appendChild(Coord.el("div", "aide", "creation.pdfLocalAide"));
      blocPdfLocal.appendChild(Coord.el("div", "note-source", "creation.pdfNote"));
      contSources.appendChild(blocPdfLocal);
      if (modeAtelier) {
        /* Pilote 08/12 (M-COORD-ATELIER-V03-01) : la coordinatrice est choisie
         * dans un menu deroulant, AVANT les 4 IA clientes. */
        contSources.appendChild(Coord.el("div", "aide", "atelier.coordinatriceAide"));
        contSources.appendChild(Coord.el("label", null, "atelier.coordinatrice"));
        selectCoordinatriceAtelier = document.createElement("select");
        selectCoordinatriceAtelier.id = "creer-coordinatrice";
        selectCoordinatriceAtelier.className = "select-ia";
        var videCoordo = document.createElement("option");
        videCoordo.value = "";
        videCoordo.textContent = Coord.t("creation.iaChoisir");
        selectCoordinatriceAtelier.appendChild(videCoordo);
        listeIATarifs().filter(function (f) {
          return !!(etatTarifs && etatTarifs.tarifs &&
            etatTarifs.tarifs[f] && etatTarifs.tarifs[f].actif === true);
        }).forEach(function (f) {
          var optCoordo = document.createElement("option");
          optCoordo.value = f;
          optCoordo.textContent = f;
          selectCoordinatriceAtelier.appendChild(optCoordo);
        });
        /* La coordinatrice n'est jamais une cliente : sa case est
         * decochee et desactivee dans le bloc des participantes. */
        selectCoordinatriceAtelier.addEventListener("change", function () {
          var c = selectCoordinatriceAtelier.value;
          for (var i = 0; i < casesParticipantsBar.length; i++) {
            if (casesParticipantsBar[i].value === c) {
              casesParticipantsBar[i].checked = false;
              casesParticipantsBar[i].disabled = true;
            } else {
              casesParticipantsBar[i].disabled = false;
            }
          }
        });
        contSources.appendChild(selectCoordinatriceAtelier);
        /* M-COORD-ATELIER-RELANCE-01 (R5) : exigences de réception du
           pilote, E1..En — la clôture est bloquée tant qu'elles ne
           sont pas couvertes (R3). */
        contSources.appendChild(Coord.el("label", null, "atelier.exigences"));
        zoneExigencesAtelier = document.createElement("textarea");
        zoneExigencesAtelier.id = "creer-exigences";
        zoneExigencesAtelier.rows = 3;
        zoneExigencesAtelier.maxLength = 2000;
        contSources.appendChild(zoneExigencesAtelier);
        contSources.appendChild(Coord.el("div", "aide", "atelier.exigencesAide"));
        contSources.appendChild(Coord.el("div", "aide", "atelier.participantsAide"));
        contSources.appendChild(Coord.el("label", null, "atelier.participants"));
        contParticipantsBar = Coord.el("div", "bloc-agents");
        contParticipantsBar.id = "creer-participants";
        contSources.appendChild(contParticipantsBar);
        remplirParticipantsBar();
      }
    } else {
      /* M-COORD-BAR-01 : bar — thème, 3 à 5 participants, plafond. */
      /* Pilote 04/12 (reprise mise en page) : Bonjour, bienvenue
         divergente, note des 5/25 connecteurs, PUIS le theme. */
      contSources.appendChild(Coord.el("h2", "bar-bonjour", "bar.bonjour"));
      contSources.appendChild(Coord.el("div", "aide", "bar.aide"));
      contSources.appendChild(Coord.el("div", "aide", "bar.participantsAide"));
      contSources.appendChild(Coord.el("label", null, "creation.themeBar"));
      champThemeBar = document.createElement("input");
      champThemeBar.type = "text";
      champThemeBar.id = "creer-theme";
      champThemeBar.maxLength = 200;
      contSources.appendChild(champThemeBar);
      contSources.appendChild(Coord.el("div", "aide", "creation.themeAide"));
      contSources.appendChild(Coord.el("label", null, "bar.participants"));
      contParticipantsBar = Coord.el("div", "bloc-agents");
      contParticipantsBar.id = "creer-participants";
      contSources.appendChild(contParticipantsBar);
      /* Pilote 04/12 : le plafond de postes est un parametre
         back-end (fixe a 12), plus propose au front. */
      remplirParticipantsBar();
    }

    /* ---- Sélection des IA. ---- */
    contRoles.textContent = "";
    if (modeDoc || modeChat || modeRes) {
      /* M-COORD-DEBAT-03 : liste EXHAUSTIVE d'Engine, sans aucun
       * jugement — tous les connecteurs, ordre Engine, 2 à cocher. */
      /* Pilote 04/12 : la mention va AU-DESSUS de la liste des connecteurs. */
      contRoles.appendChild(Coord.el("div", "aide", "creation.themeDocAide"));
      /* M-COORD-ANALYSE-02 (pilote 06/12) : seuls les moteurs ACTIFS
       * sont proposés (décision pilote) ; badge tarif conservé. */
      function estIAActive(f) {
        return !!(etatTarifs && etatTarifs.tarifs &&
          etatTarifs.tarifs[f] && etatTarifs.tarifs[f].actif === true);
      }
      function groupeIA(role, cleLabel) {
        contRoles.appendChild(Coord.el("label", null, cleLabel));
        const sel = document.createElement("select");
        sel.id = "creer-ia-" + role;
        sel.className = "select-ia";
        const vide = document.createElement("option");
        vide.value = "";
        vide.textContent = Coord.t("creation.iaChoisir");
        sel.appendChild(vide);
        listeIATarifs().filter(estIAActive).forEach(function (f) {
          const opt = document.createElement("option");
          opt.value = f;
          opt.textContent = f;
          sel.appendChild(opt);
        });
        contRoles.appendChild(sel);
        return [sel];
      }
      radiosAnalyse = groupeIA("analyse", "creation.iaAnalyse");
      radiosCritique = groupeIA("critique", "creation.iaCritique");
      if (!modeRes) { radiosSynthese = groupeIA("synthese", "creation.iaSynthese"); }
    }
    if (listeIATarifs().length === 0) {
      contRoles.appendChild(Coord.el("div", "erreur", "creation.consoleIndisponible"));
    }

    contenu.appendChild(carte);
    contenu.appendChild(erreur);

    /* ---- Soumission (bouton principal). ---- */
    contenu.appendChild(Coord.bouton(
      modeBar ? "creation.demarrerBar" : (modeAtelier ? "atelier.demarrer" :
        (modeChat ? "creation.demarrerChat" :
        (modeRes ? "creation.demarrerResolution" : "creation.demarrerAnalyse"))),
      async function () {
      erreur.textContent = "";
      /* Pilote 04/12 : le champ nom n existe plus (document ni bar),
       * la mission se nomme seule (cote serveur) : aucun id envoye,
       * le serveur renvoie l identifiant genere dans la reponse. */

      /* M-COORD-BAR-01 : mission de type bar. */
      if (modeBar) {
        const theme = champThemeBar ? champThemeBar.value.trim() : "";
        if (!theme) { Coord.messageErreur(erreur, "creation.errTheme"); return; }
        const parts = participantsBarChoisis();
        if (parts.length < 3 || parts.length > 5) {
          Coord.messageErreur(erreur, "creation.errParticipants"); return;
        }
        const repBar = await Coord.requete("POST", "/api/projets", {
          niveau: "essai",
          type: "bar",
          theme: theme,
          participants: parts,
          plafond: 12,
          sources: []
        });
        if (repBar.statut !== 201) {
          const codeBar = repBar.donnees && repBar.donnees.code ? repBar.donnees.code : "";
          const cleBar = "creation.erreur." + codeBar;
          var texteBar = codeBar ? Coord.t(cleBar) : "";
          if (!codeBar || texteBar === cleBar) {
            texteBar = repBar.donnees && repBar.donnees.motif ? repBar.donnees.motif : "app.erreurReseau";
          }
          Coord.messageErreur(erreur, texteBar);
          return;
        }
        /* Pilote 04/12 : le serveur a genere le nom (16 car. max,
         * derive du theme), on ouvre la mission par ce nom. */
        const idBar = (repBar.donnees && repBar.donnees.id) || "";
        if (!idBar) { Coord.messageErreur(erreur, "app.erreurReseau"); return; }
        Coord.naviguer("/mission/" + encodeURIComponent(idBar));
        return;
      }

      /* M-COORD-ATELIER-01 : mission de type atelier — objectif,
       * 2 à 5 participants actifs, IA de synthèse parmi eux ; le
       * flux chat est ouvert d'emblée côté serveur, l'écran mission
       * lance l'atelier automatiquement. */
      if (modeAtelier) {
        var objectifAtelier = (champThemeDoc ? champThemeDoc.value : "").trim();
        if (!objectifAtelier) {
          Coord.messageErreur(erreur, "atelier.errObjectif");
          return;
        }
        var partsAtelier = participantsBarChoisis();
        if (partsAtelier.length !== 4) {
          Coord.messageErreur(erreur, "atelier.errParticipants");
          return;
        }
        var coordinatriceAtelier = selectCoordinatriceAtelier ? selectCoordinatriceAtelier.value : "";
        if (!coordinatriceAtelier) {
          Coord.messageErreur(erreur, "atelier.errCoordinatriceVide");
          return;
        }
        if (partsAtelier.indexOf(coordinatriceAtelier) !== -1) {
          Coord.messageErreur(erreur, "atelier.errCoordinatriceHors");
          return;
        }
        var champPdfAtelierLocal = document.getElementById("creer-pdf-local");
        var fichierAtelierLocal = (champPdfAtelierLocal && champPdfAtelierLocal.files && champPdfAtelierLocal.files[0]) || null;
        const repAtelier = await Coord.requete("POST", "/api/projets", {
          intention: objectifAtelier,
          theme: objectifAtelier,
          niveau: "essai",
          type: "atelier",
          participants: partsAtelier,
          coordinatrice: coordinatriceAtelier,
          exigences: zoneExigencesAtelier ? zoneExigencesAtelier.value : ""
        });
        if (repAtelier.statut !== 201) {
          const codeAtelier = repAtelier.donnees && repAtelier.donnees.code ? repAtelier.donnees.code : "";
          var texteAtelier = codeAtelier ? Coord.t("creation.erreur." + codeAtelier) : "";
          if (!codeAtelier || texteAtelier === "creation.erreur." + codeAtelier) {
            texteAtelier = repAtelier.donnees && repAtelier.donnees.motif ? repAtelier.donnees.motif : "app.erreurReseau";
          }
          Coord.messageErreur(erreur, texteAtelier);
          return;
        }
        const idAtelier = (repAtelier.donnees && repAtelier.donnees.id) || "";
        if (!idAtelier) { Coord.messageErreur(erreur, "app.erreurReseau"); return; }
        if (fichierAtelierLocal) {
          /* Pilote 07/12 : sablier pendant le televersement du PDF. */
          erreur.textContent = "";
          const sablierAtelier = Coord.el("span", "depot-sablier");
          const iconeAtelier = Coord.el("span", "sablier");
          iconeAtelier.textContent = "⏳";
          sablierAtelier.appendChild(iconeAtelier);
          sablierAtelier.appendChild(document.createTextNode(" " + Coord.t("creation.depotEnCours")));
          erreur.appendChild(sablierAtelier);
          let deposeAtelier = false;
          try {
            const fdAtelier = new FormData();
            fdAtelier.append("pdf", fichierAtelierLocal);
            const repSrcAtelier = await window.fetch("/api/projets/" + encodeURIComponent(idAtelier) +
              "/source", { method: "POST", body: fdAtelier });
            deposeAtelier = !!(repSrcAtelier && repSrcAtelier.ok);
            if (!deposeAtelier && repSrcAtelier) {
              let motifAtelier = "";
              try { motifAtelier = (JSON.parse(await repSrcAtelier.text()).motif) || ""; } catch (e) { /* corps non JSON */ }
              Coord.messageErreur(erreur, motifAtelier || "chat.sourceDepotEchec");
            }
          } catch (e) { deposeAtelier = false; }
          erreur.textContent = "";
          if (!deposeAtelier) {
            Coord.messageErreur(erreur, "chat.sourceDepotEchec");
            return;
          }
        }
        Coord.naviguer("/mission/" + encodeURIComponent(idAtelier));
        return;
      }

      /* M-COORD-DEMO-05 : mission de type chat — le DEBAT DIVERGENT du
       * binôme (Coord-D, parcours debat.go). Nom généré côté client
       * (R6), sujet = intention ; l'écran mission lance le débat. */
      if (modeChat) {
        var analyseChat = radioChoisi(radiosAnalyse);
        var critiqueChat = radioChoisi(radiosCritique);
        var syntheseChat = radioChoisi(radiosSynthese);
        if (!analyseChat || !critiqueChat || !syntheseChat) {
          Coord.messageErreur(erreur, "creation.errDeuxIA");
          return;
        }
        if (analyseChat === critiqueChat || analyseChat === syntheseChat || critiqueChat === syntheseChat) {
          Coord.messageErreur(erreur, "creation.errMemeIA");
          return;
        }
        var sujetChat = (champThemeDoc ? champThemeDoc.value : "").trim();
        if (!sujetChat) {
          Coord.messageErreur(erreur, "creation.errTheme");
          return;
        }
        var pdfChat = champPdf ? document.getElementById("creer-pdf").value.trim() : "";
        var champPdfChatLocal = document.getElementById("creer-pdf-local");
        var fichierChatLocal = (champPdfChatLocal && champPdfChatLocal.files && champPdfChatLocal.files[0]) || null;
        var idChat = "coord-d-" + Math.random().toString(36).slice(2, 8);
        const repChat = await Coord.requete("POST", "/api/projets", {
          id: idChat,
          intention: sujetChat,
          niveau: "essai",
          type: "chat",
          controleur: analyseChat,
          redacteur: critiqueChat,
          synthese: syntheseChat,
          pdf_url: pdfChat
        });
        if (repChat.statut !== 201) {
          const codeChat = repChat.donnees && repChat.donnees.code ? repChat.donnees.code : "";
          var texteChat = codeChat ? Coord.t("creation.erreur." + codeChat) : "";
          if (!codeChat || texteChat === "creation.erreur." + codeChat) {
            texteChat = repChat.donnees && repChat.donnees.motif ? repChat.donnees.motif : "app.erreurReseau";
          }
          Coord.messageErreur(erreur, texteChat);
          return;
        }
        if (fichierChatLocal) {
          let deposeChat = false;
          try {
            const fdChat = new FormData();
            fdChat.append("pdf", fichierChatLocal);
            const repSrcChat = await window.fetch("/api/projets/" + encodeURIComponent(idChat) +
              "/source", { method: "POST", body: fdChat });
            deposeChat = !!(repSrcChat && repSrcChat.ok);
            if (!deposeChat && repSrcChat) {
              let motifChat = "";
              try { motifChat = (JSON.parse(await repSrcChat.text()).motif) || ""; } catch (e) { /* corps non JSON */ }
              Coord.messageErreur(erreur, motifChat || "chat.sourceDepotEchec");
            }
          } catch (e) { deposeChat = false; }
          if (!deposeChat && !pdfChat) {
            Coord.messageErreur(erreur, "chat.sourceDepotEchec");
            return;
          }
        }
        await Coord.requete("POST", "/api/projets/" + encodeURIComponent(idChat) +
          "/chat/ouvrir", { directeur: analyseChat, redacteur: critiqueChat });
        Coord.naviguer("/mission/" + encodeURIComponent(idChat));
        return;
      }

      /* Page document : binôme des 2 IA cochées, demande obligatoire,
       * source = URL OU PDF local (M-COORD-DEBAT-02/03). */
      const pdf = champPdf ? document.getElementById("creer-pdf").value.trim() : "";
      var champPdfDocLocal = document.getElementById("creer-pdf-local");
      var fichierLocal = (champPdfDocLocal && champPdfDocLocal.files && champPdfDocLocal.files[0]) || null;
      var choixControleur = radioChoisi(radiosAnalyse);
      var choixRedacteur = radioChoisi(radiosCritique);
      var choixSynthese = radioChoisi(radiosSynthese);
      if (!choixControleur || !choixRedacteur || (!modeRes && !choixSynthese)) {
        Coord.messageErreur(erreur, "creation.errDeuxIA");
        return;
      }
      if (choixControleur === choixRedacteur || choixControleur === choixSynthese ||
          choixRedacteur === choixSynthese) {
        Coord.messageErreur(erreur, "creation.errMemeIA");
        return;
      }
      if (!champThemeDoc.value.trim()) {
        Coord.messageErreur(erreur, "creation.errTheme");
        return;
      }
      /* M-COORD-ANALYSE-01 (pilote 06/12) : la source est OPTIONNELLE
       * à la création — elle reste déposable depuis l'écran mission ;
       * le débat convergent reste fail-closed côté moteur sans source. */
      const rep = await Coord.requete("POST", "/api/projets", {
        /* Pilote 04/12 : aucun id envoye, le serveur nomme la mission. */
        intention: champThemeDoc.value.trim(),
        niveau: "essai",
        type: modeRes ? "resolution" : "document",
        controleur: choixControleur,
        redacteur: choixRedacteur,
        synthese: modeRes ? "" : choixSynthese,
        pdf_url: pdf
      });
      if (rep.statut !== 201) {
        const code = rep.donnees && rep.donnees.code ? rep.donnees.code : "";
        const cle = "creation.erreur." + code;
        var texteErreur = code ? Coord.t(cle) : "";
        if (!code || texteErreur === cle) {
          texteErreur = rep.donnees && rep.donnees.motif ? rep.donnees.motif : "app.erreurReseau";
        }
        Coord.messageErreur(erreur, texteErreur);
        return;
      }
      /* Pilote 04/12 : la mission se nomme elle-meme, le serveur
       * renvoie l identifiant genere (16 car. max, derive du theme). */
      const idGenere = (rep.donnees && rep.donnees.id) || "";
      if (!idGenere) {
        Coord.messageErreur(erreur, "app.erreurReseau");
        return;
      }
      const rCadrage = await Coord.requete("POST",
        "/api/projets/" + encodeURIComponent(idGenere) + "/cadrage", {});
      if (rCadrage.statut !== 200) {
        Coord.messageErreur(erreur, rCadrage.donnees && rCadrage.donnees.motif ?
          rCadrage.donnees.motif : "app.erreurReseau");
        return;
      }
      /* M-COORD-DEBAT-02 : dépôt immédiat du PDF local ; un échec
       * n'efface pas la mission (zone de dépôt en écran mission). */
      if (fichierLocal) {
        let depose = false;
        try {
          const fd = new FormData();
          fd.append("pdf", fichierLocal);
          const repSource = await window.fetch("/api/projets/" + encodeURIComponent(idGenere) + "/source",
            { method: "POST", body: fd });
          depose = !!(repSource && repSource.ok);
          if (!depose && repSource) {
            let motif = "";
            try { motif = (JSON.parse(await repSource.text()).motif) || ""; } catch (e) { /* corps non JSON */ }
            Coord.messageErreur(erreur, motif || "chat.sourceDepotEchec");
          }
        } catch (e) { depose = false; }
        if (!depose && !pdf) { Coord.messageErreur(erreur, "chat.sourceDepotEchec"); return; }
      }
      /* Pilote 04/12 : plus de bouton « Ouvrir le dialogue » a cliquer 
       * apres la creation, le flux chat est ouvert d’office. */
      await Coord.requete("POST", "/api/projets/" + encodeURIComponent(idGenere) +
        "/chat/ouvrir", { directeur: choixControleur, redacteur: choixRedacteur });
      Coord.naviguer("/mission/" + encodeURIComponent(idGenere));
    }, "principal"));
  }
  Coord.ecrans.creation = afficher;
})();
