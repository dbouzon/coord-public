"use strict";
/* Écran GITHUB (M-COORD-FGH-01 spec v0.2 + M-COORD-FGH-02 spec v0.2) :
 * onboarding du repo GitHub du client ET cycle de mission complet.
 *
 *   - pas de partage  : guide 3 étapes (checklist interactive) + 2 champs
 *     (jeton fine-grained, expiration), un clic ;
 *   - partage actif   : carte d'état (repo, identité COORD, masque,
 *     badges d'expiration, branche, PR) + actions jeton ;
 *   - lancement d'une mission GitHub (branche coord/missions/<m>, PR,
 *     fusion toujours humaine) ;
 *   - M-COORD-FGH-02 : éditeur de contenu réel (chemin sous coord/
 *     uniquement, contenu, message de commit, garde-fou anti-secrets
 *     client NON contournable, le filtre serveur reste autoritaire),
 *     navigateur de fichiers (lecture seule, /api/github/arbre),
 *     suivi des missions avec état de PR (/api/github/pr).
 *
 * Fail-closed : sans activer:true côté serveur, aucun formulaire,
 * aucun message trompeur. Le jeton ne survit pas à la requête POST
 * (spec §3.1) : jamais en localStorage, jamais affiché. Contenu repo
 * = DONNÉES : textContent uniquement, aucun innerHTML, aucun rendu
 * Markdown. Anti double-clic sur tous les boutons d'action. */
(function () {
  function dateDansJours(n) {
    const d = new Date(Date.now() + n * 86400000);
    const m = String(d.getMonth() + 1);
    const j = String(d.getDate());
    return d.getFullYear() + "-" + (m.length < 2 ? "0" : "") + m +
      "-" + (j.length < 2 ? "0" : "") + j;
  }

  /* Message d'erreur par code serveur (spec §2.2 C) : clé i18n
   * github.erreur.<code> si elle existe, motif serveur sinon,
   * repli générique sinon. */
  function messageCode(rep) {
    const code = rep && rep.donnees && rep.donnees.code ? rep.donnees.code : "";
    if (code) {
      const cle = "github.erreur." + code;
      const texte = Coord.t(cle);
      if (texte !== cle) { return texte; }
    }
    if (rep && rep.donnees && rep.donnees.motif) { return rep.donnees.motif; }
    return Coord.t("github.erreur.inattendue");
  }

  function lien(url, classe, cle) {
    const a = document.createElement("a");
    a.href = url;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.className = classe;
    a.textContent = Coord.t(cle);
    return a;
  }

  function ligne(carte, cleLabel, valeur) {
    const l = Coord.el("div", "github-ligne");
    l.appendChild(Coord.el("span", "github-etiquette", cleLabel));
    const v = Coord.el("span", "github-valeur");
    v.textContent = valeur;
    l.appendChild(v);
    return l;
  }

  /* --- Garde-fou anti-secrets CLIENT (M-COORD-FGH-02 §2.1 D) ------- */
  /* Non contournable pour l'UX : bloque l'envoi AVANT la requête. Le
   * filtre serveur (SECRET_DETECTE) reste autoritaire. Retourne le
   * motif détecté, "" si contenu sain. */
  function secretClientDetecte(contenu) {
    const motifs = ["sk-", "ghp_", "github_pat_", "AIza",
      "-----BEGIN", "xoxb-", "api_key", "password="];
    for (let i = 0; i < motifs.length; i++) {
      if (contenu.indexOf(motifs[i]) !== -1) { return motifs[i]; }
    }
    return "";
  }

  /* --- Guide 3 étapes : checklist interactive (sessionStorage) ----- */

  function blocGuide(cible) {
    const guide = Coord.el("div", "github-guide");
    guide.appendChild(Coord.el("h2", null, "github.guideTitre"));
    const ol = document.createElement("ol");
    ["github.guide1", "github.guide2", "github.guide3"].forEach(function (c, i) {
      const li = document.createElement("li");
      const coche = document.createElement("input");
      coche.type = "checkbox";
      coche.id = "github-check-" + i;
      coche.checked = sessionStorage.getItem("github-check-" + i) === "1";
      coche.addEventListener("change", function () {
        sessionStorage.setItem("github-check-" + i, coche.checked ? "1" : "0");
      });
      li.appendChild(coche);
      const span = document.createElement("span");
      span.textContent = " " + Coord.t(c);
      li.appendChild(span);
      ol.appendChild(li);
    });
    guide.appendChild(ol);
    guide.appendChild(lien("https://github.com/settings/tokens?type=beta",
      "bouton discret", "github.docAide"));
    cible.appendChild(guide);
  }

  function blocFormulaire(contenu, erreur) {
    const carte = Coord.el("div", "carte");
    blocGuide(carte);

    carte.appendChild(Coord.el("label", null, "github.jeton"));
    const jeton = document.createElement("input");
    jeton.type = "password";
    jeton.id = "github-jeton";
    jeton.autocomplete = "off";
    carte.appendChild(jeton);
    carte.appendChild(Coord.el("div", "aide", "github.jetonAide"));

    carte.appendChild(Coord.el("label", null, "github.expiration"));
    const expiration = document.createElement("input");
    expiration.type = "date";
    expiration.id = "github-expiration";
    expiration.value = dateDansJours(60);
    carte.appendChild(expiration);
    carte.appendChild(Coord.el("div", "aide", "github.expirationAide"));

    const bConnecter = Coord.bouton("github.connecter", async function () {
      erreur.textContent = "";
      const token = jeton.value.trim();
      jeton.value = ""; /* le jeton ne survit pas à la requête (§3.1) */
      if (!token) {
        Coord.messageErreur(erreur, "github.erreur.TOKEN_ABSENT");
        if (jeton.focus) { jeton.focus(); }
        return;
      }
      bConnecter.disabled = true; /* anti double-clic (§3) */
      const rep = await Coord.requete("POST", "/api/github/partage", {
        token: token,
        expiration: expiration.value.trim()
      });
      bConnecter.disabled = false;
      if (rep.statut === 200 && rep.donnees && rep.donnees.repo) {
        const confirme = Coord.el("div", "confirme");
        confirme.appendChild(Coord.el("p", null, "github.succesTitre"));
        const p = Coord.el("p");
        p.textContent = Coord.t("github.succesTexte", {
          repo: rep.donnees.repo, login: rep.donnees.login
        });
        confirme.appendChild(p);
        contenu.textContent = "";
        contenu.appendChild(confirme);
        contenu.appendChild(Coord.bouton("github.voirRepo", function () {
          Coord.naviguer("/github");
        }, "principal"));
        return;
      }
      if (rep.statut === 401) {
        Coord.messageErreur(erreur, "github.erreur.AUTH_REFUSEE");
        return;
      }
      Coord.messageErreur(erreur, messageCode(rep));
    }, "principal");
    carte.appendChild(bConnecter);

    contenu.appendChild(carte);
    contenu.appendChild(erreur);
  }

  /* --- Carte d'état du partage (spec §2.3) ------------------------- */

  function blocEtat(contenu, partage, erreur) {
    const carte = Coord.el("div", "carte");
    carte.appendChild(Coord.el("h2", null, "github.carteTitre"));

    /* Repo (lien direct). */
    const lRepo = Coord.el("div", "github-ligne");
    lRepo.appendChild(Coord.el("span", "github-etiquette", "github.repoLabel"));
    const a = document.createElement("a");
    a.href = "https://github.com/" + partage.repo;
    a.target = "_blank";
    a.rel = "noopener noreferrer";
    a.textContent = partage.repo;
    lRepo.appendChild(a);
    carte.appendChild(lRepo);

    /* Identité COORD = login GitHub (badge). */
    const lId = ligne(carte, "github.identiteBadge", partage.login || "");
    lId.classList.add("github-identite");
    carte.appendChild(lId);

    /* Jeton masqué (jamais le token réel, §3.1). */
    carte.appendChild(ligne(carte, "github.jetonLabel", partage.masque || "••••"));

    /* Expiration + badge couleur (vert > 7 j, orange J-7, rouge J-1). */
    const lExp = ligne(carte, "github.expirationLabel",
      partage.expiration + " (" + Coord.t("github.jours", { n: partage.jours_restants }) + ")");
    const badge = Coord.el("span", "badge-etat");
    if (partage.alerte === "EXPIRE") {
      badge.classList.add("rouge");
      badge.textContent = Coord.t("github.expireBadge");
    } else if (partage.alerte === "J-1") {
      badge.classList.add("rouge");
      badge.textContent = "J-1";
    } else if (partage.alerte === "J-7") {
      badge.classList.add("orange");
      badge.textContent = "J-7";
    } else {
      badge.classList.add("vert");
      badge.textContent = "✔";
    }
    lExp.appendChild(badge);
    carte.appendChild(lExp);

    if (partage.alerte === "EXPIRE" || partage.alerte === "J-1" || partage.alerte === "J-7") {
      const bandeau = Coord.el("div", "bandeau-alerte");
      bandeau.textContent = Coord.t(partage.alerte === "EXPIRE" ?
        "github.expireBandeau" : "github.alerteBandeau");
      carte.appendChild(bandeau);
    }

    /* Branche et pull request de la mission courante. */
    carte.appendChild(ligne(carte, "github.brancheLabel", partage.branche || "—"));
    const lPr = ligne(carte, "github.prLabel", "");
    if (partage.pr && partage.pr > 0) {
      const aPr = document.createElement("a");
      aPr.href = "https://github.com/" + partage.repo + "/pull/" + partage.pr;
      aPr.target = "_blank";
      aPr.rel = "noopener noreferrer";
      aPr.textContent = "#" + partage.pr;
      lPr.appendChild(aPr);
    } else {
      const v = Coord.el("span", "github-valeur");
      v.textContent = Coord.t("github.prAbsente");
      lPr.appendChild(v);
    }
    carte.appendChild(lPr);

    /* Actions. */
    const actions = Coord.el("div", "github-actions");
    actions.appendChild(Coord.bouton("github.remplacer", function () {
      contenu.textContent = "";
      const erreurN = Coord.el("div");
      blocFormulaire(contenu, erreurN);
    }));
    actions.appendChild(Coord.bouton("github.deconnecter", async function () {
      if (!window.confirm(Coord.t("github.deconnecterConfirm"))) { return; }
      const rep = await Coord.requete("DELETE", "/api/github/partage");
      if (rep.statut === 200) {
        Coord.naviguer("/github");
        return;
      }
      Coord.messageErreur(erreur, messageCode(rep));
    }));
    carte.appendChild(actions);
    contenu.appendChild(carte);
    contenu.appendChild(erreur);

    const champs = blocMission(contenu, partage, erreur);
    blocNavigateur(contenu, partage, erreur);
    blocSuivi(contenu, partage, erreur, champs);
  }

  /* --- Éditeur de contenu réel (M-COORD-FGH-02 §2.1 A) ------------- */

  function contenuParDefaut(mission) {
    return "# " + mission + "\n\nOrdre de mission COORD.\n\n- Objet : \n- Limites : \n- Budget : \n- Critères : \n";
  }

  function blocMission(contenu, partage, erreur) {
    const carte = Coord.el("div", "carte");
    carte.appendChild(Coord.el("h2", null, "github.missionTitre"));

    carte.appendChild(Coord.el("label", null, "github.missionNom"));
    const nom = document.createElement("input");
    nom.type = "text";
    nom.id = "github-mission";
    carte.appendChild(nom);
    carte.appendChild(Coord.el("div", "aide", "github.missionNomAide"));

    const resultats = Coord.el("div");

    /* Créer la mission : inchangé (branche + PR, fusion humaine). */
    const bCreer = Coord.bouton("github.missionCreer", async function () {
      erreur.textContent = "";
      resultats.textContent = "";
      const mission = nom.value.trim();
      if (!mission || mission.length > 120 || !/^[A-Za-z0-9.-]+$/.test(mission)) {
        Coord.messageErreur(erreur, "github.erreur.NOM_INVALIDE");
        return;
      }
      bCreer.disabled = true;
      const rep = await Coord.requete("POST", "/api/github/mission", { mission: mission });
      bCreer.disabled = false;
      if (rep.statut !== 200 || !rep.donnees) {
        Coord.messageErreur(erreur, messageCode(rep));
        return;
      }
      const p = Coord.el("p", "confirme");
      p.textContent = Coord.t("github.missionCreee", {
        branche: rep.donnees.branche, pr: rep.donnees.pr
      });
      resultats.appendChild(p);
      if (rep.donnees.url_pr) {
        resultats.appendChild(lien(rep.donnees.url_pr, "bouton discret", "github.voirPr"));
      }
    });
    carte.appendChild(bCreer);

    /* --- Éditeur (spec v0.2 §2.1 A) : chemin, contenu, message. --- */
    carte.appendChild(Coord.el("h3", null, "github.editeurTitre"));

    const prefixe = Coord.el("div", "aide");
    prefixe.textContent = Coord.t("github.cheminPrefixe", { mission: "…" });
    carte.appendChild(prefixe);

    carte.appendChild(Coord.el("label", null, "github.cheminLabel"));
    const chemin = document.createElement("input");
    chemin.type = "text";
    chemin.id = "github-chemin";
    chemin.value = "mission.md";
    carte.appendChild(chemin);
    carte.appendChild(Coord.el("div", "aide", "github.cheminAide"));

    carte.appendChild(Coord.el("label", null, "github.contenuLabel"));
    const zoneContenu = document.createElement("textarea");
    zoneContenu.id = "github-contenu";
    zoneContenu.rows = 10;
    zoneContenu.placeholder = Coord.t("github.contenuAide");
    carte.appendChild(zoneContenu);

    carte.appendChild(Coord.el("label", null, "github.messageLabel"));
    const message = document.createElement("input");
    message.type = "text";
    message.id = "github-message";
    carte.appendChild(message);
    carte.appendChild(Coord.el("div", "aide", "github.messageAide"));

    /* Publication : garde-fous CLIENT avant toute requête. Le filtre
     * serveur reste autoritaire (SECRET_DETECTE, CHEMIN_HORS_COORD). */
    const bPublier = Coord.bouton("github.missionPublier", async function () {
      erreur.textContent = "";
      resultats.textContent = "";
      const mission = nom.value.trim();
      if (!mission || mission.length > 120 || !/^[A-Za-z0-9.-]+$/.test(mission)) {
        Coord.messageErreur(erreur, "github.erreur.NOM_INVALIDE");
        return;
      }
      const corpsTexte = zoneContenu.value;
      const secret = secretClientDetecte(corpsTexte);
      if (secret) {
        Coord.messageErreur(erreur, "github.erreur.SECRET_CLIENT");
        return; /* bloquant : jamais d'envoi avec un secret apparent */
      }
      if (corpsTexte.length > 1048576) {
        Coord.messageErreur(erreur, "github.erreur.CONTENU_TROP_LONG");
        return;
      }
      const suffixe = chemin.value.trim();
      if (!suffixe || suffixe.indexOf("..") !== -1 || suffixe.charAt(0) === "/") {
        Coord.messageErreur(erreur, "github.erreur.CHEMIN_INVALIDE");
        return;
      }
      bPublier.disabled = true;
      const rep = await Coord.requete("POST", "/api/github/pousser", {
        mission: mission,
        chemin: "coord/missions/" + mission + "/" + suffixe,
        contenu: corpsTexte !== "" ? corpsTexte : contenuParDefaut(mission),
        message: message.value.trim() !== "" ? message.value.trim() : "COORD : " + mission
      });
      bPublier.disabled = false;
      if (rep.statut !== 200 || !rep.donnees) {
        Coord.messageErreur(erreur, messageCode(rep));
        return;
      }
      const p = Coord.el("p", "confirme");
      const cle = rep.donnees.statut === "REPRISE" ?
        "github.missionReprise" : "github.missionPubliee";
      p.textContent = Coord.t(cle, {
        chemin: rep.donnees.chemin, branche: rep.donnees.branche
      });
      resultats.appendChild(p);
    });
    carte.appendChild(bPublier);

    carte.appendChild(resultats);
    contenu.appendChild(carte);
    contenu.appendChild(erreur);
    return { mission: nom, contenu: zoneContenu };
  }

  /* --- Navigateur de fichiers, lecture seule (§2.1 B) ------------- */

  function blocNavigateur(contenu, partage, erreur) {
    const carte = Coord.el("div", "carte");
    carte.appendChild(Coord.el("h2", null, "github.fichiersTitre"));
    const zone = Coord.el("div", "github-arbre");
    const filAriane = Coord.el("div", "aide");

    let cheminCourant = "";
    let charge = false;

    async function ouvrirDossier(chemin) {
      zone.textContent = "";
      filAriane.textContent = Coord.t("github.fichiersChemin", {
        chemin: chemin === "" ? "/" : "/" + chemin
      });
      const rep = await Coord.requete("GET",
        "/api/github/arbre?chemin=" + encodeURIComponent(chemin));
      if (rep.statut !== 200 || !rep.donnees || !rep.donnees.entrees) {
        /* Échec de lecture : non bloquant, message seul. */
        const p = Coord.el("p", "aide");
        p.textContent = messageCode(rep);
        zone.appendChild(p);
        return;
      }
      const ul = document.createElement("ul");
      ul.className = "github-liste";
      (rep.donnees.entrees || []).forEach(function (e) {
        const li = document.createElement("li");
        if (e.type === "dossier") {
          const b = document.createElement("button");
          b.className = "bouton discret";
          b.textContent = "📁 " + e.nom;
          b.addEventListener("click", function () {
            ouvrirDossier(chemin === "" ? e.nom : chemin + "/" + e.nom);
          });
          li.appendChild(b);
        } else {
          const span = document.createElement("span");
          span.textContent = "📄 " + e.nom + " (" + (e.taille_octets || 0) + " o)";
          li.appendChild(span);
          if (e.url) {
            li.appendChild(document.createTextNode(" "));
            li.appendChild(lien(e.url, "bouton discret", "github.voirFichier"));
          }
        }
        ul.appendChild(li);
      });
      zone.appendChild(ul);
      if (chemin !== "") {
        const bParent = document.createElement("button");
        bParent.className = "bouton discret";
        bParent.textContent = "⬑ " + Coord.t("github.fichiersParent");
        bParent.addEventListener("click", function () {
          const morceaux = chemin.split("/");
          morceaux.pop();
          ouvrirDossier(morceaux.join("/"));
        });
        zone.appendChild(bParent);
      }
    }

    const bVoir = Coord.bouton("github.fichiersBouton", async function () {
      if (!charge) {
        charge = true;
        await ouvrirDossier("");
      }
    });
    carte.appendChild(bVoir);
    carte.appendChild(filAriane);
    carte.appendChild(zone);
    contenu.appendChild(carte);
  }

  /* --- Suivi des missions + état PR (§2.1 C) ------------------------ */

  function blocSuivi(contenu, partage, erreur, champs) {
    const carte = Coord.el("div", "carte");
    carte.appendChild(Coord.el("h2", null, "github.suiviTitre"));
    const zone = Coord.el("div");

    const bCharger = Coord.bouton("github.suiviCharger", async function () {
      erreur.textContent = "";
      zone.textContent = "";
      bCharger.disabled = true;
      const rep = await Coord.requete("GET",
        "/api/github/arbre?chemin=" + encodeURIComponent("coord/missions"));
      bCharger.disabled = false;
      if (rep.statut !== 200 || !rep.donnees || !rep.donnees.entrees) {
        Coord.messageErreur(erreur, messageCode(rep));
        return;
      }
      const missions = (rep.donnees.entrees || []).filter(function (e) {
        return e.type === "dossier";
      });
      if (missions.length === 0) {
        const p = Coord.el("p", "aide");
        p.textContent = Coord.t("github.suiviVide");
        zone.appendChild(p);
        return;
      }
      const ul = document.createElement("ul");
      ul.className = "github-liste";
      for (let i = 0; i < missions.length; i++) {
        const m = missions[i];
        const li = document.createElement("li");
        const span = document.createElement("span");
        span.textContent = m.nom + " — " + Coord.t("github.brancheLabel") +
          " coord/missions/" + m.nom;
        li.appendChild(span);
        /* État de la PR de cette mission (par tête de branche). */
        const repPr = await Coord.requete("GET",
          "/api/github/pr?branche=" + encodeURIComponent("coord/missions/" + m.nom));
        const badge = Coord.el("span", "badge-etat");
        if (repPr.statut === 200 && repPr.donnees) {
          badge.textContent = repPr.donnees.etat;
          if (repPr.donnees.etat === "FUSIONNEE") { badge.classList.add("vert"); }
          else if (repPr.donnees.etat === "OUVERTE") { badge.classList.add("orange"); }
          else { badge.classList.add("rouge"); }
        } else {
          badge.textContent = Coord.t("github.etatIndisponible");
          badge.classList.add("rouge");
        }
        li.appendChild(document.createTextNode(" "));
        li.appendChild(badge);
        if (repPr.statut === 200 && repPr.donnees && repPr.donnees.url) {
          li.appendChild(document.createTextNode(" "));
          li.appendChild(lien(repPr.donnees.url, "bouton discret", "github.voirPr"));
        }
        /* Pré-remplir l'éditeur pour cette mission. */
        const bPublier = document.createElement("button");
        bPublier.className = "bouton discret";
        bPublier.textContent = Coord.t("github.suiviPublier");
        bPublier.addEventListener("click", function () {
          if (champs && champs.mission) { champs.mission.value = m.nom; }
          if (champs && champs.contenu && champs.contenu.value === "") {
            champs.contenu.value = contenuParDefaut(m.nom);
          }
        });
        li.appendChild(document.createTextNode(" "));
        li.appendChild(bPublier);
        ul.appendChild(li);
      }
      zone.appendChild(ul);
    });
    carte.appendChild(bCharger);
    carte.appendChild(zone);
    contenu.appendChild(carte);
  }

  /* --- Écran ------------------------------------------------------ */

  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", null, "github.titre"));
    const erreur = Coord.el("div");

    const etat = await Coord.requete("GET", "/api/github/partage");
    /* Session perdue : message explicite, formulaire jamais affiché. */
    if (etat.statut === 401) {
      Coord.messageErreur(contenu, "github.erreur.AUTH_REFUSEE");
      return;
    }
    /* Fail-closed (§2.1) : sans activer:true, aucun formulaire. */
    if (!etat.donnees || etat.donnees.activer !== true) {
      const carte = Coord.el("div", "carte");
      const msg = document.createElement("p");
      msg.className = "aide";
      msg.textContent = Coord.t("github.desactive");
      carte.appendChild(msg);
      contenu.appendChild(carte);
      return;
    }
    if (etat.donnees.partage) {
      blocEtat(contenu, etat.donnees.partage, erreur);
      return;
    }
    blocFormulaire(contenu, erreur);
  }
  Coord.ecrans.github = afficher;
})();
