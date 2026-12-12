"use strict";
/* Écran MISSION — M-COORD-CHAT-01 (T2, spec v0.4 + directives D1..D8).
 *
 * Deux flux distincts, détectés par GET /chat/messages (200 = chat) :
 *  - flux CHAT (nouveau, D1..D8) : premier encart « Dialogue avec votre
 *    directeur » (D2), échanges en bulles type SMS (D7) avec couleur
 *    par rôle pilote / directeur / rédacteur (D8), aucun mot « ordre »
 *    (D1), retour au dialogue jamais conditionné (D3), journal absent
 *    (D4), dialogue sans limite d'échanges : il ne s'arrête que sur
 *    décision du pilote (D5), et la mission n'est RÉDIGÉE en dessous
 *    du dialogue qu'une fois acceptée par le pilote (D6).
 *  - flux HISTORIQUE : les anciennes missions restent consultables
 *    (spec v0.4 §4.8) avec les sections d'origine, aux libellés
 *    « mission » près (D1), sans journal (D4). */
(function () {
  let projet = null;
  let journalBrut = [];
  /* État du flux chat (T1 serveur : GET /chat/messages?curseur=). */
  let chatEtat = null;
  /* Pilote 04/12 : lancement auto du debat document, une seule fois par mission et par session. */
  const debatAutoLance = {};
  /* NOTE-FRONT-RESOLUTION-01 v0.2 : horodatage de la derniere
   * actualisation manuelle (bouton Rafraichir) par mission. */
  const derniereMAJ = {};
  /* M-COORD-ATELIER-DIRECT-02 (pilote 06/12) : un seul re-rendu
   * automatique par débat EN_COURS — si le re-rendu retombe encore
   * sur EN_COURS (débat orphelin sans activité), pas de second
   * minuteur : sinon re-rendu en boucle et page figée. */
  const debatRafraichiAuto = {};
  let chatMessages = [];

  /* Pilote 04/12 : aerer les textes denses de la synthese et du
     livrable — un bloc de plus de 240 caracteres est decoupe en
     paragraphes d au plus 2 phrases. */
  function paragraphesAeres(texte) {
    var sortie = [];
    (texte || "").split(/\n+/).forEach(function (bloc) {
      var t = (bloc || "").trim();
      if (!t) { return; }
      if (t.length < 240) { sortie.push(t); return; }
      var phrases = t.split(/(?<=[.!?…])\s+/);
      var courant = "";
      phrases.forEach(function (ph) {
        if (courant && (courant + " " + ph).length > 240) {
          sortie.push(courant); courant = ph;
        } else {
          courant = courant ? courant + " " + ph : ph;
        }
      });
      if (courant) { sortie.push(courant); }
    });
    return sortie;
  }

  const CHAT_DEF = "EN_DEFINITION";
  const CHAT_EXE = "EN_EXECUTION";
  const CHAT_CLO = "CLOTUREE";

  async function charger(id) {
    const rep = await Coord.requete("GET", "/api/projets/" + encodeURIComponent(id));
    if (rep.statut !== 200) {
      return { erreur: rep.statut === 0 ? Coord.t("app.erreurReseau") :
        ((rep.donnees && rep.donnees.motif) || "HTTP " + rep.statut) };
    }
    projet = rep.donnees;
    /* Détection du flux chat : le serveur répond 200 avec le fil et
     * l'état chat, sinon 409 CHAT_ABSENT (mission historique). */
    chatEtat = null;
    chatMessages = [];
    const c = await Coord.requete("GET", "/api/projets/" + encodeURIComponent(id) +
      "/chat/messages?curseur=0");
    if (c.statut === 200 && c.donnees && c.donnees.etat &&
        typeof c.donnees.etat === "object" && typeof c.donnees.etat.etat === "string") {
      chatEtat = c.donnees.etat;
      chatMessages = c.donnees.messages || [];
    }
    /* Journal : consultations du fil historique uniquement (D4 : le
     * journal n'apparaît jamais à l'écran du flux chat, aucun appel
     * n'est même émis dans ce cas, ni pour une mission INTENTION
     * qui n'a encore aucun fil). */
    journalBrut = [];
    if (!chatEtat && projet.etat !== "INTENTION") {
      const j = await Coord.requete("GET", "/api/projets/" + encodeURIComponent(id) + "/journal");
      if (j.statut === 200) {
        j.texte.split("\n").forEach(function (ligne) {
          if (ligne.trim()) {
            try { journalBrut.push(JSON.parse(ligne)); } catch (e) { /* ligne hors JSON ignorée */ }
          }
        });
      }
    }
    return projet;
  }

  /* ---- entête mission (S2) : nom, pastille et libellé du statut
   * CLIENT (jaune/vert/orange), badge d'état, version, dossiers. ---- */
  function entete(contenu) {
    const carte = Coord.el("div", "carte bandeau-mission");
    const rangée = Coord.el("div", "rangée");
    const titre = Coord.el("span", "mission-titre mono");
    titre.textContent = projet.id;
    rangée.appendChild(titre);
    rangée.appendChild(document.createTextNode(" — "));
    const lib = Coord.el("span", "etat-libelle");
    if (chatEtat) {
      lib.textContent = Coord.t(chatEtat.etat === CHAT_DEF ? "chat.etatDefinition" :
        (chatEtat.etat === CHAT_EXE ? "chat.etatExecution" : "chat.etatCloturee"));
    } else {
      lib.textContent = Coord.libelleStatutClient(projet.etat);
    }
    rangée.appendChild(lib);
    /* Directive pilote 01/12/2026 (« Vire ça ») : écran épuré — plus
     * aucun badge (machine, version, niveau, appels), ni alerte, ni
     * empreinte, ni ligne dossiers sur l'écran de mission. */
    carte.appendChild(rangée);
    contenu.appendChild(carte);
  }

  /* ---- vérification d'accès à la réouverture (S4) ---- */
  async function bandeauDossiers(contenu) {
    if (!projet.cadrage) { return; }
    const entree = projet.cadrage.dossier_entree;
    const sortie = projet.cadrage.dossier_sortie;
    if (!entree || !sortie) { return; }
    const verif = await Coord.requete("POST", "/api/drive/verifier", {
      dossier_entree: entree,
      dossier_sortie: sortie
    });
    if (verif.statut !== 200 || !verif.donnees) { return; }
    const accesEntree = verif.donnees.entree || {};
    const accesSortie = verif.donnees.sortie || {};
    if (accesEntree.ok !== true && entree) {
      const bandeau = Coord.el("div", "erreur");
      bandeau.textContent = Coord.t("verif.bandeauKo", { motif: accesEntree.motif || "?" });
      contenu.insertBefore(bandeau, contenu.firstChild);
    } else if (accesSortie.ok !== true && sortie) {
      const bandeau = Coord.el("div", "erreur");
      bandeau.textContent = Coord.t("verif.bandeauKo", { motif: accesSortie.motif || "?" });
      contenu.insertBefore(bandeau, contenu.firstChild);
    }
  }

  /* ================================================================
   * FLUX CHAT (M-COORD-CHAT-01) — directives D1..D8 du pilote.
   * ================================================================ */

  /* heure : HH:MM locale à partir de l'horodatage UTC du serveur. */
  function heure(instantUTC) {
    if (!instantUTC) { return ""; }
    try {
      const d = new Date(instantUTC);
      const p = function (n) { return (n < 10 ? "0" : "") + n; };
      return p(d.getHours()) + ":" + p(d.getMinutes());
    } catch (e) { return ""; }
  }

  /* NOTE-FRONT-RESOLUTION-01 v0.2 : tri-canal couleur + symbole +
   * texte pour les etiquettes BLOQUANT / NON_BLOQUANT / TRAITE /
   * REJETE des missions resolution (une etiquette par ligne, en tete). */
  function corpsResolution(texte) {
    const span = Coord.el("span", "cc-texte");
    const lignes = String(texte || "").split("\n");
    for (let i = 0; i < lignes.length; i++) {
      if (i > 0) { span.appendChild(document.createElement("br")); }
      const m = /^(\s*)(NON_BLOQUANT|BLOQUANT|TRAITE|REJETE)\s*:\s*(.*)$/i
        .exec(lignes[i].normalize ? lignes[i].normalize("NFD").replace(/[̀-ͯ]/g, "") : lignes[i]);
      if (!m) {
        span.appendChild(document.createTextNode(lignes[i]));
        continue;
      }
      let cls = "", symb = "", cle = "";
      const e = m[2].toUpperCase();
      if (e.indexOf("NON_BLOQUANT") === 0) { cls = "cc-nonbloquant"; symb = "○"; cle = "chat.cc.nonBloquant"; }
      else if (e.indexOf("BLOQUANT") === 0) { cls = "cc-bloquant"; symb = "⚠"; cle = "chat.cc.bloquant"; }
      else if (e.indexOf("TRAITE") === 0) { cls = "cc-traite"; symb = "✓"; cle = "chat.cc.traite"; }
      else { cls = "cc-rejete"; symb = "✗"; cle = "chat.cc.rejete"; }
      const et = Coord.el("span", "cc-etiquette " + cls);
      et.textContent = symb + " " + Coord.t(cle);
      span.appendChild(et);
      span.appendChild(document.createTextNode(" " + (m[3] || "").trim()));
    }
    return span;
  }

  /* bulle : une entrée du fil en style SMS (D7), couleur par rôle
   * (D8) — pilote à droite (bleu), directeur (gris) et rédacteur
   * (vert) à gauche ; le VPS parle sous le nom « Coord », bulle
   * pleine violet, participant a part entiere (pilote 09/12). */
  /* M-COORD-ATELIER-01b (pilote 06/12/2026) : une COULEUR par
   * connecteur IA — le nom (mistral, gemini...) est hache de facon
   * stable pour choisir une teinte dans la palette CSS ; la meme IA
   * garde toujours la meme couleur, deux IA differentes se
   * distinguent d un coup d oeil dans le fil de l atelier. */
  function couleurIA(nom) {
    var h = 0;
    var n = String(nom || "");
    for (var i = 0; i < n.length; i++) {
      h = (h * 31 + n.charCodeAt(i)) % 997;
    }
    return "chat-ia-" + (h % 6);
  }

  /* Pilote 09/12/2026 : nom d'affichage d'un auteur pour l'annexe
   * (meme logique que bulle(), factored ici pour reutilisation). */
  function nomAuteurMessage(auteur) {
    if (auteur === "PILOTE") { return Coord.t("chat.pilote"); }
    if (auteur === "DIRECTEUR") { return Coord.t("dlg.directeur"); }
    if (auteur === "REDACTEUR") { return Coord.t("chat.redacteur"); }
    if (auteur === "SYSTEME") { return "Coord"; }
    return (auteur || "?").charAt(0).toUpperCase() + (auteur || "?").slice(1);
  }

  function bulle(m) {
    /* Pilote 04/12 : chaque post IA est identifie par le NOM de son
     * connecteur (mistral, gemini...) — pas par un role generique. */
    let nomAuteur = null;
    const classe = m.auteur === "PILOTE" ? "chat-pilote" :
      (m.auteur === "DIRECTEUR" ? "chat-directeur" :
        (m.auteur === "REDACTEUR" ? "chat-redacteur" :
          (m.auteur === "SYSTEME" ? "chat-systeme" :
            ("chat-ia " + couleurIA(m.auteur)))));
    if (m.auteur === "PILOTE") { nomAuteur = Coord.t("chat.pilote"); }
    else if (m.auteur === "DIRECTEUR") { nomAuteur = Coord.t("dlg.directeur"); }
    else if (m.auteur === "REDACTEUR") { nomAuteur = Coord.t("chat.redacteur"); }
    else if (m.auteur === "SYSTEME") { nomAuteur = Coord.t("chat.systeme"); }
    else {
      nomAuteur = (m.auteur || "?").charAt(0).toUpperCase() +
        (m.auteur || "?").slice(1);
    }
    const b = Coord.el("div", "message " + classe);
    const a = Coord.el("span", "auteur");
    /* Directive pilote du 01/12/2026 : le nom apparait TOUJOURS,
     * en clair, AVANT le texte du message. */
    a.textContent = nomAuteur + " : " + (m.instant_utc ? heure(m.instant_utc) + " — " : "");
    b.appendChild(a);
    const corps = (projet && projet.type === "resolution") ?
      corpsResolution(m.texte || "") : (function () {
        /* M-COORD-ATELIER-V03-01 : etiquettes tri-canal INTEGRE / REJETE /
         * RESERVE de la coordinatrice, colorees ligne par ligne. */
        const lignes = (m.texte || "").split(String.fromCharCode(10));
        let etiquete = false;
        for (let i = 0; i < lignes.length; i++) {
          if (/^[A-Za-z0-9_ -]+ : (INTEGRE|REJETE|RESERVE) - /.test(lignes[i])) {
            etiquete = true;
            break;
          }
        }
        const s = Coord.el("span");
        if (!etiquete) {
          s.textContent = m.texte || "";
          return s;
        }
        lignes.forEach(function (l) {
          const mm = l.match(/^([A-Za-z0-9_ -]+) : (INTEGRE|REJETE|RESERVE) - (.*)$/);
          if (mm) {
            const e = Coord.el("span", "etq etq-" + mm[2]);
            e.textContent = l;
            s.appendChild(e);
            s.appendChild(document.createElement("br"));
          } else if (l) {
            const t = Coord.el("span");
            t.textContent = l;
            s.appendChild(t);
            s.appendChild(document.createElement("br"));
          }
        });
        return s;
      }());
    b.appendChild(corps);
    return b;
  }

  function libelleRoleChat(role) {
    return role === "REDACTEUR" ? Coord.t("chat.redacteur") : Coord.t("dlg.directeur");
  }

  /* sectionDialogueChat : le PREMIER encart de l'écran (D2), bulles
   * SMS (D7), couleurs par rôle (D8), saisie unique avec destinataire
   * explicite, aucune limite d'échanges (D5 : le dialogue continue
   * tant que le pilote ne clôture pas ; une synthèse proposée ne
   * bloque jamais : valider OU continuer, sans condition). */
  function sectionDialogueChat(contenu, id) {
    const section = Coord.el("div", null);
    /* Pilote 04/12 : plus de titre « Dialogue avec votre directeur ». */

    /* Ouverture du flux chat depuis une mission INTENTION sans
     * conversation : bouton d'ouverture avec le binôme désigné. */
    if (!chatEtat) {
      const carte = Coord.el("div", "carte");
      const aide = Coord.el("div", "aide");
      aide.textContent = Coord.t("dlg.ouvrirAide");
      carte.appendChild(aide);
      carte.appendChild(Coord.bouton("chat.ouvrir", async function () {
        const corps = {
          directeur: projet.controleur_id || projet.directeur_id || "",
          redacteur: projet.redacteur_id || projet.executant_id || ""
        };
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/ouvrir", corps);
        if (rep.statut !== 201 && rep.statut !== 200) {
          Coord.messageErreur(carte, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      }, "principal"));
      section.appendChild(carte);
      contenu.appendChild(section);
      return;
    }

    const fil = Coord.el("div", "fil");
    const chat = Coord.el("div", "chat");
    chat.setAttribute("role", "log");
    chat.setAttribute("aria-live", "polite");
    fil.appendChild(chat);
    chatMessages.forEach(function (m) { chat.appendChild(bulle(m)); });
    /* Pilote 04/12 : le fil demarre sur le dernier message. */
    chat.scrollTop = chat.scrollHeight;

    /* Directive pilote 01/12/2026 : « Générer la mission » — plus
     * aucune carte de validation intermédiaire ; la génération EST
     * la transmission au rédacteur. */
    const definition = chatEtat.etat === CHAT_DEF;

    /* Directive pilote 01/12/2026 (parcours débat) : pour une mission
     * de type chat, le cadrage par questions est remplacé par le
     * DÉBAT automatique : le directeur donne son avis (moins de 200
     * caractères), le rédacteur répond (moins de 200 mots), le
     * directeur affine jusqu'au rapport de discussion (moins de 1500
     * mots). Un seul clic lance tout le cycle. */
    /* NOTE-FRONT-RESOLUTION-01 v0.2 : statut de la chambre COORD-C,
     * calcule tot car il conditionne aussi la REPRISE apres escalade. */
    const statutResolution = (projet.type === "resolution" && chatEtat.debat) ?
      (function () {
        if (chatEtat.debat === "EN_COURS") { return "statutEnCours"; }
        for (let i = chatMessages.length - 1; i >= 0; i--) {
          const t = (chatMessages[i].texte || "").toUpperCase();
          if (t.indexOf("FICHE SOLUTION VALIDEE") !== -1) { return "statutValidee"; }
          if (t.indexOf("ATTENTE_PILOTE") !== -1) { return "statutAttente"; }
          if (t.indexOf("INCOMPLET") !== -1) { return "statutIncomplet"; }
        }
        return null;
      }()) : null;
    const repriseCC = statutResolution === "statutAttente";
    const debatChat = definition && (projet.type === "chat" || projet.type === "document" ||
      projet.type === "resolution" || projet.type === "atelier") &&
      (chatEtat.debat !== "TERMINE" || repriseCC);
    if (debatChat) {
      /* M-COORD-ATELIER-LEGENDE-01 (pilote 06/12) : rappel des connecteurs
       * participants avec leur code couleur, en tete du fil atelier. */
      if (projet.type === "atelier" && projet.atelier &&
          Array.isArray(projet.atelier.participants) && projet.atelier.participants.length > 0) {
        const carteLegende = Coord.el("div", "carte");
        carteLegende.appendChild(Coord.el("h2", null, "atelier.legendeTitre"));
        const listeLegende = document.createElement("ul");
        listeLegende.className = "atelier-legende";
        /* M-COORD-ATELIER-V03-01 (pilote 09/12) : la coordinatrice anime
         * l atelier et livre le rapport ; les autres IA sont clientes. */
        const coordoAtelier = (projet.atelier.coordinatrice ||
          projet.atelier.synthese || "");
        projet.atelier.participants.forEach(function (part) {
          const li = document.createElement("li");
          const pastille = document.createElement("span");
          pastille.className = "pastille-ia " + couleurIA(part);
          li.appendChild(pastille);
          const nomIa = document.createElement("span");
          nomIa.textContent = part.charAt(0).toUpperCase() + part.slice(1);
          li.appendChild(nomIa);
          if (coordoAtelier === part) {
            const etiquette = document.createElement("em");
            etiquette.textContent = " (" + Coord.t("atelier.legendeCoordinatrice") + ")";
            li.appendChild(etiquette);
          }
          listeLegende.appendChild(li);
        });
        if (coordoAtelier &&
            projet.atelier.participants.indexOf(coordoAtelier) === -1) {
          const li = document.createElement("li");
          const pastille = document.createElement("span");
          pastille.className = "pastille-ia " + couleurIA(coordoAtelier);
          li.appendChild(pastille);
          const nomIa = document.createElement("span");
          nomIa.textContent = coordoAtelier.charAt(0).toUpperCase() + coordoAtelier.slice(1);
          li.appendChild(nomIa);
          const etiquette = document.createElement("em");
          etiquette.textContent = " (" + Coord.t("atelier.legendeCoordinatrice") + ")";
          li.appendChild(etiquette);
          listeLegende.appendChild(li);
        }
        carteLegende.appendChild(listeLegende);
        fil.insertBefore(carteLegende, fil.firstChild);
      }
      const carteDebat = Coord.el("div", "carte");
      /* M-COORD-ATELIER-ENCOURS-01 (pilote 06/12) : débat EN_COURS —
       * plus d"intro statique ni de bouton de lancement sous un fil
       * déjà lancé : statut + actualisation (le POST continue côté
       * serveur même si le réseau du pilote a coupé). */
      if (chatEtat.debat === "EN_COURS") {
        /* M-COORD-ATELIER-DIRECT-01 (pilote 06/12) : arrivee sur un
         * debat DEJA en cours (rechargement, retour, atelier lance
         * par la creation) — les posts arrivent EN DIRECT via le meme
         * sondage que lancerDebat ; quand en_cours passe a faux, on
         * arrete et on re rend la mission terminee. */
        const carteEncours = Coord.el("div", "carte");
        carteEncours.appendChild(Coord.el("div", "info", "chat.debatEnCours"));
        /* M-COORD-ATELIER-V03-01 (pilote 09/12) : le BROUILLON du rapport
         * reste cache jusqu a la cloture ; les clientes peuvent le
         * demander (VOIR_BROUILLON). */
        if (projet.type === "atelier") {
          carteEncours.appendChild(Coord.el("div", "info", "atelier.brouillonCache"));
        }
        if (debatRafraichiAuto[id]) {
          /* M-COORD-ATELIER-DIRECT-02 : re-rendu automatique déjà tenté
           * pour ce débat : plus de minuteur (anti-boucle), seule
           * l'actualisation manuelle reste. */
          carteEncours.appendChild(Coord.bouton("chat.debatActualiser", async function () {
            contenu.textContent = "";
            await afficher(contenu, id, true);
          }, "principal"));
          fil.appendChild(carteEncours);
        } else {
          debatRafraichiAuto[id] = true;
          let curseurDirect = 0;
        chatMessages.forEach(function (m) { if (m.id > curseurDirect) { curseurDirect = m.id; } });
        const arreterDirect = { ok: false };
        const arreterEtRafraichir = async function () {
          arreterDirect.ok = true;
          if (typeof clearInterval === "function") {
            clearInterval(minuteurDirect);
          }
          contenu.textContent = "";
          await afficher(contenu, id, true);
        };
        const minuteurDirect = setInterval(function () {
          if (arreterDirect.ok) { return; }
          Coord.requete("GET", "/api/projets/" + encodeURIComponent(id) +
            "/chat/debat/avancement?curseur=" + curseurDirect).then(function (rep) {
            const recents = (rep.statut === 200 && rep.donnees &&
              rep.donnees.messages) || [];
            recents.forEach(function (m) {
              if (m.id > curseurDirect) {
                curseurDirect = m.id;
                chat.appendChild(bulle(m));
                chat.scrollTop = chat.scrollHeight;
              }
            });
            if (rep.statut === 200 && rep.donnees &&
                rep.donnees.en_cours === false) {
              arreterEtRafraichir();
            }
          }).catch(function () {});
        }, 1000);
          carteEncours.appendChild(Coord.bouton("chat.debatActualiser", arreterEtRafraichir, "principal"));
          fil.appendChild(carteEncours);
        }
      }
      /* Directive pilote 01/12/2026 (tour 5) : mission document — le
       * débat s'appuie sur le PDF (URL donnée à la création). */
      carteDebat.appendChild(Coord.el("div", "aide",
        chatEtat.debat === "INTERROMPU" ? "chat.debatInterrompu" :
        (projet.type === "resolution" ? "chat.resolutionIntro" :
        (projet.type === "document" ? "chat.debatIntroDoc" :
        (projet.type === "atelier" ? "chat.debatIntroAtelier" : "chat.debatIntro")))));
      /* M-COORD-DEBAT-COUT-01 (pilote 07/12/2026) : coût INDICATIF du
       * débat, calculé depuis /api/tarifs (prix $/million de jetons,
       * compte sinon marché) et le nombre d'appels prévus par type
       * de mission (chat : avis + affinage + rapport ; atelier :
       * propositions + confrontations + rapport). Silencieux si les
       * prix sont indisponibles, jamais bloquant. */
      (async function () {
      try {
        const tr = await Coord.requete("GET", "/api/tarifs");
        if (tr.statut === 200 && tr.donnees && tr.donnees.tarifs) {
          let total = 0, appels = 0, connu = false;
          const listeIA = (projet.type === "atelier" && projet.atelier &&
            Array.isArray(projet.atelier.participants) && projet.atelier.participants.length > 0) ?
            projet.atelier.participants :
            ((projet.controleur_id && projet.redacteur_id) ?
              [projet.controleur_id, projet.redacteur_id] : []);
          const toursConfrontation = (projet.type === "atelier" &&
            listeIA.length > 3) ? 1 : 2;
          listeIA.forEach(function (f) {
            const e = tr.donnees.tarifs[f];
            if (!e || e.disponible !== true) { return; }
            const pin = (e.entree_compte !== null && e.entree_compte !== undefined) ?
              e.entree_compte : e.entree_marche;
            const pout = (e.sortie_compte !== null && e.sortie_compte !== undefined) ?
              e.sortie_compte : e.sortie_marche;
            if (pin === null || pin === undefined || pout === null || pout === undefined) { return; }
            let n;
            if (projet.type === "atelier") {
              n = 1 + toursConfrontation +
                (projet.atelier && projet.atelier.synthese === f ? 1 : 0);
            } else {
              n = (f === projet.controleur_id) ? 5 : 4;
            }
            const entree = projet.type === "atelier" ? 2200 : 1300;
            const sortie = projet.type === "atelier" ? 350 : 400;
            total += n * (entree * pin + sortie * pout) / 1000000;
            appels += n;
            connu = true;
          });
          if (connu && total > 0) {
            const ligneCout = document.createElement("div");
            ligneCout.className = "info";
            ligneCout.textContent = Coord.t("chat.debatCout") + " : ~" +
              total.toFixed(3) + " $ (" + appels + " " + Coord.t("chat.debatAppels") + ")";
            carteDebat.appendChild(ligneCout);
          }
        }
      } catch (e) { /* silencieux */ }
      })();
      const statutDebat = Coord.el("div", "info cache", null);
      const lancerDebat = async function (mode) {
        if (boutonDebat) { boutonDebat.disabled = true; }
        statutDebat.classList.remove("cache");
        statutDebat.textContent = Coord.t("chat.debatEnCours");
        /* Directive pilote 01/12/2026 (tour 4) : retours des
         * connecteurs affichés EN DIRECT — le fil est interrogé
         * pendant que POST /chat/debat joue le débat côté serveur.
         * Best-effort : sans minuteur, le fil complet arrive à la
         * fin (re rendu complet). */
        let curseur = 0;
        chatMessages.forEach(function (m) { if (m.id > curseur) { curseur = m.id; } });
        const arreter = { ok: false };
        let minuteur = null;
        if (typeof setInterval === "function") {
          minuteur = setInterval(function () {
            if (arreter.ok) { return; }
            Coord.requete("GET", "/api/projets/" + encodeURIComponent(id) +
              "/chat/debat/avancement?curseur=" + curseur).then(function (rep) {
              const recents = (rep.statut === 200 && rep.donnees &&
                rep.donnees.messages) || [];
              recents.forEach(function (m) {
                if (m.id > curseur) { curseur = m.id; chat.appendChild(bulle(m)); 
                  /* Pilote 04/12 : la vue suit le dernier post arrive. */
                  chat.scrollTop = chat.scrollHeight; }
              });
            }).catch(function () {});
          }, 1000);
        }
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/debat" + (mode ? "?mode=" + encodeURIComponent(mode) : ""), {});
        arreter.ok = true;
        if (minuteur !== null && typeof clearInterval === "function") {
          clearInterval(minuteur);
        }
        if (rep.statut !== 200) {
          /* M-COORD-ATELIER-DIRECT-03 (pilote 06/12) : POST coupé par
           * le réseau ou le proxy pendant que le serveur CONTINUE le
           * débat (minutes d'appels IA) — pas d'erreur mensongère :
           * on re rend, l'état réel prend le relais (débat EN_COURS
           * suivi en direct, ou débat terminé avec son rapport). */
          if (rep.statut === 0 || rep.statut === 502 ||
              rep.statut === 503 || rep.statut === 504) {
            contenu.textContent = "";
            await afficher(contenu, id, true);
            return;
          }
          if (boutonDebat) { boutonDebat.disabled = false; }
          statutDebat.classList.add("cache");
          Coord.messageErreur(carteDebat, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      };
      let boutonDebat = null;
      if (chatEtat.debat === "INTERROMPU") {
        /* M-COORD-DEBAT-REPRISE-01 : débat interrompu par un
         * redémarrage — reprise d'un clic, le fil déjà reçu fait
         * foi, aucune phase n'est rejouée. */
        boutonDebat = Coord.bouton("chat.debatReprendre", function () {
          lancerDebat("reprise");
        }, "principal");
        carteDebat.appendChild(boutonDebat);
        carteDebat.appendChild(statutDebat);
        fil.appendChild(carteDebat);
      } else if (chatEtat.debat !== "EN_COURS") {
        boutonDebat = Coord.bouton(projet.type === "resolution" ?
          (repriseCC ? "chat.relayer" : "chat.connecter") : "chat.lancerDebat",
          lancerDebat, "principal");
        carteDebat.appendChild(boutonDebat);
        carteDebat.appendChild(statutDebat);
        fil.appendChild(carteDebat);
      }
      /* NOTE-FRONT-RESOLUTION-01 v0.2 : bouton Rafraichir EXPLICITE
       * avec horodatage de la derniere actualisation. */
      if (projet.type === "resolution") {
        const carteMaj = Coord.el("div", "carte");
        const infoMaj = Coord.el("div", "info");
        if (derniereMAJ[id]) { infoMaj.textContent = Coord.t("chat.derniereMaj", { heure: derniereMAJ[id] }); }
        carteMaj.appendChild(Coord.bouton("chat.rafraichir", async function () {
          derniereMAJ[id] = new Date().toLocaleTimeString();
          contenu.textContent = "";
          await afficher(contenu, id, true);
        }, "principal"));
        carteMaj.appendChild(infoMaj);
        fil.appendChild(carteMaj);
      }
      /* M-COORD-DEBAT-02 (pilote 04/12/2026) : mission document SANS
       * source (ni URL à la création, ni PDF déposé) — zone de dépôt
       * du PDF étudié depuis la machine du pilote (POST /source,
       * 20 Mo max, refusé après le début du débat côté serveur). */
      if (projet.type === "document" && !projet.pdf_url && !projet.pdf_fichier &&
          chatEtat.debat !== "TERMINE") {
        const carteSource = Coord.el("div", "carte");
        carteSource.appendChild(Coord.el("div", "aide", "chat.sourceAbsente"));
        const champSource = document.createElement("input");
        champSource.type = "file";
        champSource.accept = "application/pdf,.pdf";
        champSource.className = "champ-source-pdf";
        carteSource.appendChild(champSource);
        carteSource.appendChild(Coord.bouton("chat.deposerSource", async function () {
          const f = (champSource.files && champSource.files[0]) || null;
          if (!f) { Coord.messageErreur(carteSource, "chat.sourceChoisir"); return; }
          let repSource = null;
          try {
            const fd = new FormData();
            fd.append("pdf", f);
            repSource = await window.fetch("/api/projets/" + encodeURIComponent(id) + "/source",
              { method: "POST", body: fd });
          } catch (e) { repSource = null; }
          if (!repSource || !repSource.ok) {
            let motif = "";
            if (repSource) {
              try { motif = (JSON.parse(await repSource.text()).motif) || ""; } catch (e) { /* corps non JSON */ }
            }
            Coord.messageErreur(carteSource, motif || "chat.sourceDepotEchec");
            return;
          }
          contenu.textContent = "";
          await afficher(contenu, id, true);
        }, "principal"));
        carteSource.appendChild(Coord.el("div", "note-source", "creation.pdfNote"));
        fil.appendChild(carteSource);
      }
    /* Pilote 04/12 : LANCEMENT AUTOMATIQUE du debat document des
     * que la source est disponible et que le debat n a jamais ete
     * lance (un seul clic pilote : Demarrer l analyse). */
    /* M-COORD-ATELIER-01 : l'atelier se lance automatiquement dès
     * l'arrivée sur la mission (chat ouvert d'emblée côté serveur,
     * support PDF optionnel). */
    if (projet.type === "atelier" && !chatEtat.debat && !debatAutoLance[id]) {
      debatAutoLance[id] = true;
      lancerDebat();
    }
    if (projet.type === "document" && !chatEtat.debat &&
        (projet.pdf_url || projet.pdf_fichier) && !debatAutoLance[id]) {
      debatAutoLance[id] = true;
      lancerDebat();
    }
    }
    /* M-COORD-DEBAT-REPRISE-01 : débat TERMINÉ (chat ou atelier) —
       prolongation d'un tour : un échange supplémentaire entre les
       IA puis le rapport est régénéré (décision pilote 07/12/2026). */
    if ((projet.type === "chat" || projet.type === "atelier") &&
        chatEtat.debat === "TERMINE") {
      const carteProlong = Coord.el("div", "carte");
      carteProlong.appendChild(Coord.el("div", "aide", "chat.debatProlongIntro"));
      const statutProlong = Coord.el("div", "info cache", null);
      const boutonProlong = Coord.bouton("chat.debatProlonger", async function () {
        boutonProlong.disabled = true;
        statutProlong.classList.remove("cache");
        statutProlong.textContent = Coord.t("chat.debatEnCours");
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/debat?mode=prolongation", {});
        if (rep.statut !== 200) {
          if (rep.statut === 0 || rep.statut === 502 ||
              rep.statut === 503 || rep.statut === 504) {
            contenu.textContent = "";
            await afficher(contenu, id, true);
            return;
          }
          boutonProlong.disabled = false;
          statutProlong.classList.add("cache");
          Coord.messageErreur(carteProlong, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      }, "principal");
      carteProlong.appendChild(boutonProlong);
      carteProlong.appendChild(statutProlong);
      fil.appendChild(carteProlong);
    }

    /* M-COORD-ATELIER-RELANCE-01 (Q2, pilote 09/12) : atelier en
       ATTENTE_PILOTE — budget épuisé avec exigences non couvertes ;
       le pilote seul peut forcer la clôture (livrable incomplet). */
    if (projet.type === "atelier" &&
        projet.atelier && projet.atelier.etat === "ATTENTE_PILOTE") {
      const carteForce = Coord.el("div", "carte");
      carteForce.appendChild(Coord.el("div", "aide", "atelier.attentePilote"));
      const boutonForce = Coord.bouton("atelier.forceCloture", async function () {
        if (!window.confirm(Coord.t("atelier.forceClotureConfirm"))) { return; }
        boutonForce.disabled = true;
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/debat?mode=force_cloture", {});
        if (rep.statut !== 200) {
          boutonForce.disabled = false;
          Coord.messageErreur(carteForce, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      }, "principal");
      carteForce.appendChild(boutonForce);
      fil.appendChild(carteForce);
    }

      /* M-COORD-ATELIER-V03-01 (pilote 09/12) : passe de correction
       * UNIQUE du livrable, aux consignes du pilote (spec §5). */
      if (projet.type === "atelier" &&
          !(projet.atelier && projet.atelier.corrections >= 1)) {
        const carteCorrig = Coord.el("div", "carte");
        /* Pilote 09/12/2026 : l'encart « Une seule passe... » est
         * SUPPRIME (il ne sert a rien) ; la carte garde son champ et
         * son bouton. */
        const champConsignes = document.createElement("input");
        champConsignes.type = "text";
        champConsignes.className = "champ-consignes";
        champConsignes.maxLength = 500;
        carteCorrig.appendChild(champConsignes);
        const statutCorrig = Coord.el("div", "info cache", null);
        const boutonCorrig = Coord.bouton("chat.correctionLancer", async function () {
          const consignes = (champConsignes.value || "").trim();
          if (!consignes) {
            Coord.messageErreur(carteCorrig, "chat.correctionConsignesVides");
            return;
          }
          boutonCorrig.disabled = true;
          statutCorrig.classList.remove("cache");
          statutCorrig.textContent = Coord.t("chat.debatEnCours");
          const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
            "/chat/debat?mode=correction&consignes=" + encodeURIComponent(consignes), {});
          if (rep.statut !== 200) {
            if (rep.statut === 0 || rep.statut === 502 ||
                rep.statut === 503 || rep.statut === 504) {
              contenu.textContent = "";
              await afficher(contenu, id, true);
              return;
            }
            boutonCorrig.disabled = false;
            statutCorrig.classList.add("cache");
            Coord.messageErreur(carteCorrig, rep.donnees && rep.donnees.motif ?
              rep.donnees.motif : "app.erreurReseau");
            return;
          }
          contenu.textContent = "";
          await afficher(contenu, id, true);
        }, "principal");
        carteCorrig.appendChild(boutonCorrig);
        carteCorrig.appendChild(statutCorrig);
        fil.appendChild(carteCorrig);
      }

    /* Saisie : une seule zone, destinataire explicite (spec v0.4 §5 ;
     * v0.6 : le rédacteur est aussi joignable EN DÉFINITION — discussion
     * commune à trois rôles, sans privilège). Défaut : directeur en
     * définition, rédacteur en exécution. Clôturée : le fil reste
     * consultable, plus de saisie (spec §4.4). */
    /* Pilote 04/12 : le journal du debat est SUPPRIME ; a la place,
     * une simple invitation « Des remarques ? » sous le fil. */
    /* NOTE-FRONT-RESOLUTION-01 v0.2 : bandeau de statut de la chambre
     * COORD-C — EN_COURS / VALIDEE / INCOMPLET / ATTENTE_PILOTE, avec
     * definition et action ; le bandeau INCOMPLET — CRASH est
     * totalement absent de COORD-C. */
    if (statutResolution) {
      const bandeauCC = Coord.el("div", "carte bandeau-statut " + statutResolution);
      bandeauCC.textContent = Coord.t("chat." + statutResolution);
      fil.appendChild(bandeauCC);
    }
    if ((projet.type === "document" || projet.type === "resolution") && chatEtat.debat) {
      const remarques = Coord.el("div", "note-remarques");
      remarques.textContent = Coord.t("chat.remarques");
      fil.appendChild(remarques);
    }
    if ((definition && !debatChat) || chatEtat.etat === CHAT_EXE) {
      const saisie = Coord.el("div", "saisie");
      const champ = document.createElement("input");
      champ.type = "text";
      champ.placeholder = Coord.t("chat.placeholder");
      saisie.appendChild(champ);
      /* Directive pilote 01/12/2026 (5e tour) : plus de sélecteur
       * rédacteur/directeur — en exécution, le bandeau du pilote est
       * une INTERVENTION dans la discussion pour recadrer : le message
       * apparaît dans le fil, le directeur recadre, le rédacteur
       * répond. */
      let destinataire = "DIRECTEUR";
      if (chatEtat.etat === CHAT_EXE) {
        destinataire = "INTERVENTION";
        champ.placeholder = Coord.t("chat.recadrer");
      }
      const envoyer = async function () {
        const texte = champ.value.trim();
        if (!texte) { return; }
        champ.value = "";
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/messages", { texte: texte, destinataire: destinataire });
        if (rep.statut !== 200) {
          Coord.messageErreur(section, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      };
      champ.addEventListener("keydown", function (ev) {
        if (ev && ev.key === "Enter") { envoyer(); }
      });
      saisie.appendChild(Coord.bouton("dlg.envoyer", envoyer, "principal"));
      fil.appendChild(saisie);
      /* Directive pilote 01/12/2026 : le pilote clique sur « Générer
       * la mission » quand le cadrage lui suffit — la mission en prose
       * est générée et envoyée au rédacteur. Hors parcours débat
       * (missions codage/document). */
      if (definition && !debatChat) {
        const actionsSynthese = Coord.el("div", "actions");
        actionsSynthese.appendChild(Coord.bouton("chat.genererMission", async function () {
          const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
            "/chat/synthese", {});
          if (rep.statut !== 200) {
            Coord.messageErreur(section, rep.donnees && rep.donnees.motif ?
              rep.donnees.motif : "app.erreurReseau");
            return;
          }
          contenu.textContent = "";
          await afficher(contenu, id, true);
        }));
        /* Directive pilote 01/12/2026 (5e tour) : le bouton
         * « Envoyer au rédacteur » a déménagé EN DESSOUS de la mission
         * rédigée (sectionMissionChat). */
        fil.appendChild(actionsSynthese);
      }
    }
    if (chatEtat.etat === CHAT_CLO) {
      const note = Coord.el("div", "aide");
      note.textContent = Coord.t("chat.fermee");
      fil.appendChild(note);
    }
    section.appendChild(fil);

    contenu.appendChild(section);
  }

  /* sectionMissionChat : la mission RÉDIGÉE en dessous du dialogue,
   * uniquement une fois ACCEPTÉE par le pilote (D6) — jamais avant. */
function sectionMissionChat(contenu, id) {
    if (!chatEtat || !chatEtat.synthese) { return; }
    const section = Coord.el("div", null);
    section.appendChild(Coord.el("h2", null, "chat.missionTitre"));
    const carte = Coord.el("div", "carte");
    const annonce = Coord.el("div", "aide");
    /* Directive pilote 01/12/2026 (2e tour) : la mission générée se lit
     * AVANT l'envoi ; l'envoi au rédacteur est un bouton explicite. */
    if (chatEtat.validee) {
      annonce.textContent = Coord.t("chat.missionValidee", { version: chatEtat.version_validee });
    } else {
      annonce.textContent = Coord.t("chat.missionGeneree", { version: chatEtat.version_synthese });
    }
    carte.appendChild(annonce);
    /* Directive pilote 01/12/2026 (mission Roswell) : une fois la
     * mission envoyée au rédacteur, la section Mission se réduit à un
     * bandeau — PAS de nouvelle fenêtre de mission en dessous : la
     * place en dessous est pour le livrable. */
    if (chatEtat.validee) {
      section.appendChild(carte);
      contenu.appendChild(section);
      return;
    }
    const s = (typeof chatEtat.synthese === "string") ?
      safeJSON(chatEtat.synthese) : chatEtat.synthese;
    if (s && typeof s === "object" && typeof s.texte_redige === "string" &&
        s.texte_redige.trim()) {
      /* Directive pilote 01/12/2026 : la mission proposée se lit en
       * PROSE (texte rédigé), jamais en champs techniques JSON. */
      s.texte_redige.split(/\n\s*\n/).forEach(function (para) {
        const p = document.createElement("p");
        p.textContent = para.trim();
        carte.appendChild(p);
      });
      section.appendChild(carte);
      if (!chatEtat.validee && chatEtat.version_synthese > 0) {
        const actions = Coord.el("div", "actions");
        actions.appendChild(Coord.bouton("chat.envoyerRedacteur", async function () {
          const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
            "/chat/valider", { version: chatEtat.version_synthese });
          if (rep.statut !== 200) {
            Coord.messageErreur(section, rep.donnees && rep.donnees.motif ?
              rep.donnees.motif : "app.erreurReseau");
            return;
          }
          contenu.textContent = "";
          await afficher(contenu, id, true);
        }, "principal"));
        section.appendChild(actions);
      }
      contenu.appendChild(section);
      return;
    }
    if (s && typeof s === "object") {
      ajouterChamp(carte, "ord.objectif", s.objectif);
      ajouterChamp(carte, "ord.livrable", s.livrable);
      if (Array.isArray(s.etapes)) {
        ajouterChamp(carte, "ord.etapes", s.etapes.map(function (e) {
          return typeof e === "string" ? e :
            ((e && e.nom) ? e.nom + (e.controle_intermediaire ?
              " (" + Coord.t("ord.etapeControle", { controle: e.controle_intermediaire }) + ")" : "") : "");
        }).filter(Boolean).join(" → "));
      }
      if (Array.isArray(s.limites)) { ajouterChamp(carte, "ord.limites", s.limites.join(" ; ")); }
      if (Array.isArray(s.criteres_reception)) {
        ajouterChamp(carte, "ord.criteres", s.criteres_reception.join(" ; "));
      }
      if (s.etat_des_lieux) { ajouterChamp(carte, "ord.etatDesLieux", s.etat_des_lieux); }
    }
    section.appendChild(carte);
    if (!chatEtat.validee && chatEtat.version_synthese > 0) {
      const actions = Coord.el("div", "actions");
      actions.appendChild(Coord.bouton("chat.envoyerRedacteur", async function () {
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/valider", { version: chatEtat.version_synthese });
        if (rep.statut !== 200) {
          Coord.messageErreur(section, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      }, "principal"));
      section.appendChild(actions);
    }
    contenu.appendChild(section);
  }

  function safeJSON(texte) {
    try { return JSON.parse(texte); } catch (e) { return null; }
  }

  /* ================================================================
   * FLUX HISTORIQUE — consultable, libellés « mission » (D1),
   * sans journal (D4).
   * ================================================================ */

  function sectionDialogue(contenu, id, lectureSeule) {
    const section = Coord.el("div", null);
    /* M-COORD-CREATION-V11-01 (spec v1.1 §7.3) : cadrage clôturé à la
     * validation du pilote ; le chat reste consultable en lecture
     * seule, réouverture uniquement sur demande explicite. */
    if (lectureSeule) {
      const cloture = Coord.el("div", "info");
      cloture.textContent = Coord.t("mission.cadrageCloture");
      section.appendChild(cloture);
    }
    /* Le fil : conteneur unique (fil + saisie) pour que la barre de
     * saisie reste accessible sous le fil pendant le défilement. */
    const fil = Coord.el("div", "fil");
    const chat = Coord.el("div", "chat");
    fil.appendChild(chat);

    function messageDirecteur(auteur, texte) {
      const m = Coord.el("div", "message directeur");
      const a = Coord.el("span", "auteur");
      a.textContent = auteur;
      m.appendChild(a);
      m.appendChild(document.createTextNode(texte));
      chat.appendChild(m);
    }
    function messageClient(texte) {
      const m = Coord.el("div", "message client");
      const a = Coord.el("span", "auteur");
      a.textContent = Coord.t("dlg.vous");
      m.appendChild(a);
      m.appendChild(document.createTextNode(texte));
      chat.appendChild(m);
    }
    function evenementBinome(type) {
      const m = Coord.el("div", "message evenement-binome");
      m.textContent = Coord.t("dlg.evenementBinome", { type: type });
      chat.appendChild(m);
    }

    journalBrut.forEach(function (e) {
      if (e.type === "TOUR_CLIENT" && e.entree !== undefined) { messageClient(e.entree); }
      else if (e.type === "TOUR_DIRECTEUR" && e.contenu) {
        messageDirecteur(Coord.t("dlg.directeur") +
          (e.reponse ? " (" + Coord.t(e.reponse === "CLARIFICATION" ? "dlg.clarification" : "dlg.question") + ")" : ""),
          e.contenu);
      }
      else if (Coord.colonneMissions.evenementsBinome.indexOf(e.type) !== -1) {
        evenementBinome(e.type);
      }
    });
    if (chat.childNodes.length === 0) {
      messageDirecteur(Coord.t("dlg.directeur"), Coord.t("dlg.ouvrirAide"));
    }

    if (!lectureSeule) {
    const saisie = Coord.el("div", "saisie");
    const champ = document.createElement("input");
    champ.type = "text";
    champ.placeholder = Coord.t("dlg.placeholder");
    saisie.appendChild(champ);
    saisie.appendChild(Coord.bouton("dlg.envoyer", async function () {
      const texteSaisi = champ.value.trim();
      if (!texteSaisi) { return; }
      champ.value = "";
      const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/tour", { entree: texteSaisi });
      if (rep.statut !== 200) {
        messageDirecteur(Coord.t("dlg.directeur"),
          rep.donnees && rep.donnees.motif ? rep.donnees.motif : Coord.t("app.erreurReseau"));
        return;
      }
      messageClient(texteSaisi);
      const r = rep.donnees.reponse || {};
      if (r.action === "QUESTION" || r.action === "CLARIFICATION") {
        messageDirecteur(Coord.t("dlg.directeur") + " (" + Coord.t(r.action === "QUESTION" ? "dlg.question" : "dlg.clarification") + ")", r.contenu || "");
      } else if (r.action === "PROPOSITION_ORDRE") {
        evenementBinome("PROPOSITION_ORDRE");
        Coord.naviguer("/mission/" + encodeURIComponent(id));
      } else if (r.action === "VERDICT") {
        messageDirecteur(Coord.t("dlg.directeur"), r.verdict || "");
      }
    }, "principal"));
    fil.appendChild(saisie);
    }

    /* M-COORD-CREATION-V11-01 : réouverture du cadrage uniquement
     * sur demande explicite et motivée du pilote. */
    if (lectureSeule && projet.etat === "ORDRE_QUALIFIE") {
      const actionsCloture = Coord.el("div", "actions");
      actionsCloture.appendChild(Coord.bouton("dlg.demandeModification", async function () {
        const motif = window.prompt(Coord.t("dlg.motifRetour"));
        if (!motif || !motif.trim()) {
          Coord.messageErreur(section, "dlg.errMotif");
          return;
        }
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/retour-dialogue", { motif: motif.trim() });
        if (rep.statut !== 200) {
          Coord.messageErreur(section, rep.donnees && rep.donnees.motif ? rep.donnees.motif : "app.erreurReseau");
          return;
        }
        await afficher(contenu, id, true);
      }));
      section.appendChild(actionsCloture);
    }
    section.appendChild(fil);

    /* Directive pilote du 01/12/2026 : l'encadré « Documents déposés »
     * est retiré de l'écran mission. Le dépôt reste possible par
     * l'API (POST /documents), inchangé côté serveur. */
    contenu.appendChild(section);
  }

  function sectionOrdre(contenu, id) {
    const o = projet.ordre;
    const propose = projet.etat === "ORDRE_PROPOSE";
    const section = Coord.el("div", null);
    section.appendChild(Coord.el("h2", null, propose ? "ord.titre" : "ord.qualifie"));

    const carte = Coord.el("div", "carte");
    if (o) {
      const idn = o.identification || {};
      if (idn.version) {
        const v = Coord.el("div", "badge");
        v.textContent = Coord.t("projet.version", { version: idn.version });
        carte.appendChild(v);
      }
      ajouterChamp(carte, "ord.objectif", o.objectif);
      ajouterChamp(carte, "ord.livrable", o.livrable);
      const etapes = (o.etapes || []).map(function (e) {
        return e.nom + (e.controle_intermediaire ? " (" + Coord.t("ord.etapeControle", { controle: e.controle_intermediaire }) + ")" : "");
      }).join(" → ");
      ajouterChamp(carte, "ord.etapes", etapes);
      ajouterChamp(carte, "ord.limites", (o.limites || []).join(" ; "));
    }
    section.appendChild(carte);

    if (propose) {
      const actions = Coord.el("div", "actions");
      actions.appendChild(Coord.bouton("ord.qualifier", async function () {
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/qualifier");
        if (rep.statut !== 200) {
          Coord.messageErreur(section, rep.donnees && rep.donnees.motif ? rep.donnees.motif : "app.erreurReseau");
          return;
        }
        await afficher(contenu, id, false);
      }, "principal"));
      actions.appendChild(Coord.bouton("dlg.retour", async function () {
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/retour-dialogue", { motif: "reprise depuis l'écran mission" });
        if (rep.statut !== 200) {
          Coord.messageErreur(section, rep.donnees && rep.donnees.motif ? rep.donnees.motif : "app.erreurReseau");
          return;
        }
        await afficher(contenu, id, false);
      }));
      section.appendChild(actions);
    }
    contenu.appendChild(section);
  }

  function ajouterChamp(carte, cle, valeur) {
    if (valeur === undefined || valeur === null || valeur === "") { return; }
    const etiquette = Coord.el("div", "aide");
    etiquette.textContent = Coord.t(cle) + " : ";
    const corps = Coord.el("div");
    corps.textContent = valeur;
    carte.appendChild(etiquette);
    carte.appendChild(corps);
  }

  function sectionDevis(contenu, id) {
    if (projet.etat !== "ORDRE_QUALIFIE" && projet.etat !== "VALIDE" &&
        projet.etat !== "PUBLIE" && projet.etat !== "TRANSMIS") { return; }
    const section = Coord.el("div", null);
    section.appendChild(Coord.el("h2", null, "ord.devis"));
    const carte = Coord.el("div", "carte");
    if (!projet.devis) {
      const fixer = Coord.bouton("ord.devis", async function () {
        await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/devis");
        await afficher(contenu, id, false);
      });
      carte.appendChild(fixer);
    } else {
      ajouterChamp(carte, "ord.etapes", (projet.devis.etapes || []).join(" → "));
      ajouterChamp(carte, "ord.livrable", projet.devis.livrable);
      const paiement = Coord.el("div", "aide");
      paiement.textContent = Coord.t("ord.paiement");
      carte.appendChild(paiement);
      const accord = Coord.el("span", "badge " + (projet.accord_devis ? "accord" : "refus"));
      accord.textContent = projet.accord_devis ? Coord.t("ord.accord") : Coord.t("ord.refus");
      carte.appendChild(accord);
    }
    section.appendChild(carte);

    if (projet.etat === "ORDRE_QUALIFIE" && projet.devis && !projet.accord_devis) {
      const avert = Coord.el("div", "erreur");
      avert.textContent = Coord.t("ord.avertissement");
      section.appendChild(avert);
      const decision = Coord.el("div", "rangée");
      decision.appendChild(Coord.el("span", "aide", "ord.decision"));
      decision.appendChild(Coord.bouton("ord.accord", async function () {
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/accord-devis", { decision: "ACCORD" });
        if (rep.statut === 200) {
          const info = Coord.el("div", "info");
          info.textContent = Coord.t("ord.accordOk");
          section.appendChild(info);
          await afficher(contenu, id, false);
        }
      }, "principal"));
      decision.appendChild(Coord.bouton("ord.refus", async function () {
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/accord-devis", { decision: "REFUS" });
        if (rep.statut === 200) {
          const info = Coord.el("div", "info");
          info.textContent = Coord.t("ord.refusOk");
          section.appendChild(info);
        }
      }, "danger"));
      section.appendChild(decision);
    }
    contenu.appendChild(section);
  }

  function sectionPilote(contenu, id) {
    if (projet.etat === "ORDRE_QUALIFIE" && projet.accord_devis) {
      const section = Coord.el("div", null);
      section.appendChild(Coord.el("h2", null, "ord.actionsPilote"));
      const carte = Coord.el("div", "carte");
      carte.appendChild(Coord.el("label", null, "ord.jeton"));
      const jeton = document.createElement("input");
      jeton.type = "password";
      jeton.id = "jeton-action";
      carte.appendChild(jeton);
      carte.appendChild(Coord.el("div", "aide", "ord.jetonAide"));
      carte.appendChild(Coord.bouton("ord.valider", async function () {
        if (!window.confirm(Coord.t("ord.confirmValider"))) { return; }
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/valider", {
          jeton_action: jeton.value
        });
        if (rep.statut !== 200) {
          Coord.messageErreur(carte, rep.donnees && rep.donnees.motif ? rep.donnees.motif : "app.erreurReseau");
          return;
        }
        await afficher(contenu, id, false);
      }, "principal"));
      section.appendChild(carte);
      contenu.appendChild(section);
    }
    if (projet.etat === "VALIDE") {
      const actions = Coord.el("div", "actions");
      actions.appendChild(Coord.bouton("ord.publier", async function () {
        if (!window.confirm(Coord.t("ord.confirmPublier"))) { return; }
        await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/publier");
        await afficher(contenu, id, false);
      }, "principal"));
      contenu.appendChild(actions);
    }
    if (projet.etat === "PUBLIE") {
      const actions = Coord.el("div", "actions");
      actions.appendChild(Coord.bouton("ord.transmettre", async function () {
        if (!window.confirm(Coord.t("ord.confirmTransmettre"))) { return; }
        await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) + "/transmettre");
        await afficher(contenu, id, false);
      }, "principal"));
      contenu.appendChild(actions);
    }
  }

  /* ---- section suivi : mission fille + export sortie.
   * D4 : le journal NE PARAÎT PLUS sur l'écran mission. ---- */
  async function sectionSuivi(contenu, id) {
    const section = Coord.el("div", null);
    section.appendChild(Coord.el("h2", null, "sui.titre"));
    if (projet.etat === "TRANSMIS") {
      const fille = await Coord.requete("GET", "/api/projets/" + encodeURIComponent(id) + "/fille");
      if (fille.statut === 200 && fille.donnees) {
        const carte = Coord.el("div", "carte");
        ajouterChamp(carte, "sui.filleIssue", fille.donnees.issue);
        ajouterChamp(carte, "sui.filleExecutant", fille.donnees.executant);
        if (projet.devis) { ajouterChamp(carte, "sui.livrable", projet.devis.livrable); }
        section.appendChild(carte);
      }
      const exp = await Coord.requete("GET", "/api/drive/export/" + encodeURIComponent(id));
      if (exp.statut === 200 && exp.donnees && exp.donnees.export_sortie) {
        const e = exp.donnees.export_sortie;
        if (e.etat === "echec") {
          const bandeau = Coord.el("div", "erreur");
          bandeau.textContent = Coord.t("export.echec", { motif: e.motif || "?" });
          section.appendChild(bandeau);
          const actions = Coord.el("div", "actions");
          actions.appendChild(Coord.bouton("export.relancer", async function () {
            const relance = await Coord.requete("POST", "/api/drive/export/" + encodeURIComponent(id));
            if (relance.statut === 200 && relance.donnees && relance.donnees.export_sortie) {
              Coord.naviguer("/mission/" + encodeURIComponent(id));
            }
          }));
          section.appendChild(actions);
        } else {
          const bandeau = Coord.el("div", "info");
          bandeau.textContent = Coord.t("export.ok", { dossier: e.dossier || "?" });
          section.appendChild(bandeau);
        }
      }
    } else if (!chatEtat) {
      const absence = Coord.el("div", "aide");
      absence.textContent = Coord.t("sui.filleAbsente");
      section.appendChild(absence);
    }
    contenu.appendChild(section);
  }

async function sectionBar(contenu, id) {
    const base = "/api/projets/" + encodeURIComponent(id) + "/bar";
    const rep = await Coord.requete("GET", base);
    if (rep.statut !== 200 || !rep.donnees) {
      /* Repli fail-closed : serveur sans bar (mode réel, proxy). */
      const repli = Coord.el("div", "carte");
      repli.appendChild(Coord.el("h2", null, "bar.titre"));
      repli.appendChild(Coord.el("p", "aide", "bar.repli"));
      contenu.appendChild(repli);
      return;
    }
    let bar = rep.donnees;
    let enCourse = false;
    /* M-COORD-BAR-02 : saisie pilote conservée entre les re-rendus. */
    let avisMemo = { type: "avis", cible: "", texte: "" };

    const carte = Coord.el("div", "carte");
    /* Pilote 08/12 (M-COORD-BAR-MOBILE-01) : une fois la mission lancee,
     * l image de Huang tenant son bar reste en tete de la page mission. */
    const barHero = document.createElement("img");
    barHero.src = "/assets/bar-huang.jpg";
    barHero.alt = "Bar chez Huang, accueil des IA";
    barHero.className = "bar-hero";
    contenu.appendChild(barHero);
    carte.id = "bar-carte";
    contenu.appendChild(carte);

    function textePoste(p) {
      let t = "n°" + p.n + " — " + p.fournisseur + " [" +
        Coord.t("bar.type." + p.type) + "]";
      if (p.type === "CONTRADICTION" && p.cible) {
        t += Coord.t("bar.contredit", { n: p.cible });
      }
      if (p.tronque) { t += Coord.t("bar.tronque"); }
      return t;
    }

    function rendre() {
      carte.textContent = "";
      carte.appendChild(Coord.el("h2", null, "bar.titre"));
      const enteteBar = Coord.el("div", "rangée");
      /* Pilote 04/12 : rectangle vert (en cours) ou orange (ferme). */
      const etatBar = Coord.el("span", "badge badge-bar " +
        (bar.etat === "FERME" ? "badge-ferme" : "badge-encours"));
      etatBar.textContent = Coord.t("bar.etat." + bar.etat);
      enteteBar.appendChild(etatBar);
      const compte = Coord.el("span", "aide");
      compte.textContent = Coord.t("bar.postes", { n: bar.postes ? bar.postes.length : 0 }) +
        " / " + bar.plafond + " · " +
        Coord.t("bar.restants", { n: Math.max(0, bar.plafond - (bar.postes ? bar.postes.length : 0)) });
      enteteBar.appendChild(compte);
      carte.appendChild(enteteBar);
      const theme = Coord.el("p", null);
      theme.appendChild(document.createTextNode(Coord.t("bar.theme") + " : "));
      const gras = Coord.el("strong");
      gras.textContent = bar.theme;
      theme.appendChild(gras);
      carte.appendChild(theme);
      /* Pilote 04/12 : sous le theme, « Avec : » puis chaque IA
         nommee dans un petit cadre de SA couleur (celle de ses
         postes, classes bulle-f-*). */
      const participants = Coord.el("p", "bar-participants");
      participants.appendChild(document.createTextNode(Coord.t("bar.avec") + " "));
      (bar.participants || []).forEach(function (f, i) {
        if (i > 0) { participants.appendChild(document.createTextNode(", ")); }
        const cadre = Coord.el("span", "bar-participant bulle-f-" + (f || ""));
        cadre.textContent = f;
        participants.appendChild(cadre);
      });
      carte.appendChild(participants);
      /* M-COORD-BAR-SRC-01 : sources URL soumises au débat (état du
       * téléchargement + extrait borné affichés). */
      (bar.sources || []).forEach(function (src) {
        const item = Coord.el("div", "bar-source");
        const lien = document.createElement("a");
        lien.href = src.url;
        lien.target = "_blank";
        lien.rel = "noopener noreferrer";
        lien.textContent = src.url;
        item.appendChild(lien);
        const st = Coord.el("span", "aide");
        if (src.statut === "OK") {
          st.textContent = src.titre ? " — " + src.titre : "";
        } else {
          st.textContent = " — " + Coord.t("bar.sourceErreur") +
            " (" + (src.erreur || "?") + ")";
        }
        item.appendChild(st);
        if (src.extrait) {
          const ex = Coord.el("div", "aide bar-source-extrait");
          ex.textContent = src.extrait.slice(0, 250) +
            (src.extrait.length > 250 ? "…" : "");
          item.appendChild(ex);
        }
        carte.appendChild(item);
      });
      const fil = Coord.el("div", "bar-fil");
      (bar.postes || []).forEach(function (p) {
        /* Pilote 04/12 : fond clair propre a chaque IA. */
        const bulle = Coord.el("div", "message bar-bulle bulle-f-" + (p.fournisseur || ""));
        const tete = Coord.el("div", "bar-tete");
        tete.textContent = textePoste(p);
        bulle.appendChild(tete);
        bulle.appendChild(document.createTextNode(p.texte));
        fil.appendChild(bulle);
      });
      (bar.evenements || []).forEach(function (e) {
        if (e.type === "TOUR_PASSE" || e.type === "POSTE_REFUSE") {
          const info = Coord.el("div", "aide");
          info.textContent = e.type === "TOUR_PASSE" ?
            Coord.t("bar.tourPasse", { f: e.fournisseur || "?" }) :
            Coord.t("bar.posteRefuse", { f: e.fournisseur || "?" });
          fil.appendChild(info);
        }
      });
      carte.appendChild(fil);
      if (bar.synthese) {
        const syn = Coord.el("div", "message bar-synthese");
        const tete = Coord.el("div", "bar-tete");
        tete.textContent = Coord.t("bar.type.SYNTHESE");
        syn.appendChild(tete);
        /* Pilote 04/12 : la synthese est mise en paragraphes
           (un bloc par ligne), **gras** parsé, texte justifié. */
        var paraSyn = function (texte) {
          var p = document.createElement("p");
          texte.split("**").forEach(function (morceau, i) {
            if (!morceau) { return; }
            if (i % 2 === 1) {
              var f = document.createElement("strong");
              f.textContent = morceau;
              p.appendChild(f);
            } else {
              p.appendChild(document.createTextNode(morceau));
            }
          });
          return p;
        };
        paragraphesAeres(bar.synthese.texte).forEach(function (t) {
          syn.appendChild(paraSyn(t));
        });
        carte.appendChild(syn);
      }
      /* M-COORD-BAR-02 : zone d'intervention du pilote dans le fil.
       * OUVERT seulement ; 100 caractères max (maxLength + compteur) ;
       * les valeurs saisies survivent aux re-rendus de la boucle. */
      if (bar.etat === "OUVERT") {
        const zone = Coord.el("div", "bar-avis");
        zone.id = "bar-avis";
        zone.appendChild(Coord.el("h3", null, "bar.avisTitre"));
        zone.appendChild(Coord.el("p", "aide", "bar.avisAide"));
        const sel = document.createElement("select");
        sel.id = "bar-avis-type";
        ["avis", "contradiction", "question"].forEach(function (tp) {
          const opt = document.createElement("option");
          opt.value = tp;
          opt.textContent = Coord.t("bar.type." + tp.toUpperCase());
          sel.appendChild(opt);
        });
        sel.value = avisMemo.type;
        sel.addEventListener("change", function () { avisMemo.type = sel.value; rendreCible(); });
        zone.appendChild(sel);
        const champCible = document.createElement("input");
        champCible.type = "number";
        champCible.min = "1";
        champCible.id = "bar-avis-cible";
        champCible.placeholder = Coord.t("bar.avisCible");
        champCible.value = avisMemo.cible;
        champCible.addEventListener("input", function () { avisMemo.cible = champCible.value; });
        zone.appendChild(champCible);
        const champ = document.createElement("textarea");
        champ.id = "bar-avis-texte";
        champ.maxLength = 100;
        champ.rows = 2;
        champ.placeholder = Coord.t("bar.avisPlaceholder");
        champ.value = avisMemo.texte;
        champ.addEventListener("input", function () {
          avisMemo.texte = champ.value;
          compte.textContent = champ.value.length + "/100";
        });
        zone.appendChild(champ);
        const compte = Coord.el("span", "aide");
        compte.id = "bar-avis-compte";
        compte.textContent = champ.value.length + "/100";
        zone.appendChild(compte);
        zone.appendChild(Coord.bouton("bar.avisEnvoyer", async function () {
          const corps = { type: sel.value, texte: champ.value };
          const c = parseInt(champCible.value, 10);
          if (sel.value === "contradiction" && !isNaN(c) && c > 0) { corps.cible = c; }
          const rep = await Coord.requete("POST", base + "/avis", corps);
          if (rep.statut === 201 && rep.donnees && rep.donnees.bar) {
            bar = rep.donnees.bar;
            avisMemo.texte = ""; avisMemo.cible = "";
            rendre();
            return;
          }
          /* Refus serveur (AVIS_TROP_LONG, POSTE_REFUSE, ACTION_INTERDITE) :
           * le texte saisi est conservé, l'erreur affichée dans la zone. */
          const motif = (rep.donnees && rep.donnees.motif) ? rep.donnees.motif : "bar.avisErreur";
          Coord.messageErreur(zone, motif);
        }, "principal"));
        function rendreCible() {
          if (champCible.style) { champCible.style.display = sel.value === "contradiction" ? "" : "none"; }
        }
        rendreCible();
        carte.appendChild(zone);
      }
      const actions = Coord.el("div", "actions");
      actions.id = "bar-actions";
      if (bar.etat === "FERME") {
        actions.appendChild(Coord.bouton("bar.ouvrir", async function () {
          const ou = await Coord.requete("POST", base + "/ouvrir");
          if (ou.statut === 200 && ou.donnees) { bar = ou.donnees; }
          rendre();
          boucle();
        }, "principal"));
      }
      if (bar.etat === "OUVERT") {
        if (!enCourse) {
          actions.appendChild(Coord.bouton("bar.enCours", async function () {
            boucle();
          }, "principal"));
        }
        actions.appendChild(Coord.bouton("bar.pause", function () {
          enCourse = false;
          rendre();
        }));
        actions.appendChild(Coord.bouton("bar.fermer", async function () {
          enCourse = false;
          const fe = await Coord.requete("POST", base + "/fermer");
          if (fe.statut === 200 && fe.donnees) { bar = fe.donnees; }
          rendre();
        }));
      }
      if (bar.etat === "FERMETURE" && !bar.synthese) {
        actions.appendChild(Coord.bouton("bar.synthese", async function () {
          const sy = await Coord.requete("POST", base + "/synthese");
          if (sy.statut === 201 && sy.donnees && sy.donnees.bar) { bar = sy.donnees.bar; }
          rendre();
        }, "principal"));
      }
      carte.appendChild(actions);
    }

    async function boucle() {
      if (enCourse) { return; }
      enCourse = true;
      rendre();
      while (enCourse) {
        const t = await Coord.requete("POST", base + "/tour");
        if (t.statut === 201 || t.statut === 200) {
          if (t.donnees && t.donnees.bar) { bar = t.donnees.bar; }
          rendre();
          if (bar.etat !== "OUVERT") { break; }
          continue;
        }
        /* Erreur (409, réseau) : rafraîchissement et arrêt propre
         * de la boucle locale. */
        const r2 = await Coord.requete("GET", base);
        if (r2.statut === 200 && r2.donnees) { bar = r2.donnees; }
        break;
      }
      enCourse = false;
      rendre();
    }

    rendre();
  }

  async function afficher(contenu, id, recharger) {
    if (recharger !== false) {
      const p = await charger(id);
      if (p && p.erreur) {
        contenu.appendChild(Coord.el("h1", null, "accueil.titre"));
        Coord.messageErreur(contenu, "ui.erreurChargementMission",
          { motif: p.erreur });
        const actions = Coord.el("div", "actions");
        actions.appendChild(Coord.bouton("ui.reessayer", async function () {
          contenu.textContent = "";
          await afficher(contenu, id, true);
        }, "principal"));
        actions.appendChild(Coord.bouton("app.retour", function () { Coord.naviguer("/accueil"); }));
        contenu.appendChild(actions);
        return;
      }
    }
    entete(contenu);
    await bandeauDossiers(contenu);
    /* M-COORD-BAR-01 : mission de type bar - le bar remplace le reste
     * de l'ecran (ni chat, ni livrable, ni cloture). */
    if (projet.type === "bar") {
      await sectionBar(contenu, id);
      return;
    }
    /* Pilote 07/12 : rappel de la question (objectif) en haut de
     * l ecran atelier, bandeau colle toujours visible pendant le fil. */
    /* Pilote 08/12 (M-COORD-ATELIER-FUSEE-01) : une fois l atelier
     * lance, l image de l atelier (fusee) reste en tete de la page mission. */
    if (projet.type === "atelier") {
      const atelierHero = document.createElement("img");
      atelierHero.src = "/assets/atelier-fusee.jpg";
      atelierHero.alt = "Atelier des IA";
      atelierHero.className = "bar-hero";
      contenu.appendChild(atelierHero);
    }
    if (projet.type === "atelier" && projet.intention) {
      const rappelAtelier = Coord.el("div", "atelier-rappel");
      rappelAtelier.appendChild(document.createTextNode(Coord.t("atelier.objectif") + " : "));
      const grasAtelier = Coord.el("strong");
      grasAtelier.textContent = projet.intention;
      rappelAtelier.appendChild(grasAtelier);
      contenu.appendChild(rappelAtelier);
    }
    /* Directive pilote 01/12/2026 (unification) : le chat est le
     * SEUL écran de cadrage — le flux historique n'est plus rendu.
     * Dialogue au-dessus (D2), mission acceptée rédigée en dessous
     * (D6, en prose), suivi sans journal (D4). */
    sectionDialogueChat(contenu, id);
    sectionMissionChat(contenu, id);
    /* Directive pilote 01/12/2026 (mission Olivier) : le livrable du
     * rédacteur apparaît dans sa propre section, EN DESSOUS de la
     * mission (le chat reste chronologique). */
    if (chatEtat && chatEtat.livrable) {
      const sLivrable = Coord.el("div", null);
      /* Pilote 04/12 : rappel de la source (NOM du document, pas
       * l URL) puis la demande, au-dessus du livrable. */
      if (projet.type === "document") {
        const nomDoc = (projet.pdf_fichier ||
          decodeURIComponent(String(projet.pdf_url || "").split("?")[0].split("/").pop() || "")
        ).trim();
        const carteSrc = Coord.el("div", "carte carte-source");
        if (nomDoc) {
          const l1 = Coord.el("div", "source-nom");
          l1.textContent = Coord.t("chat.sourceDoc") + " " + nomDoc;
          carteSrc.appendChild(l1);
        }
        if (projet.intention) {
          const l2 = Coord.el("div", "source-demande");
          l2.textContent = Coord.t("chat.demande") + " " + projet.intention;
          carteSrc.appendChild(l2);
        }
        sLivrable.appendChild(carteSrc);
      }
      sLivrable.appendChild(Coord.el("h2", null, "chat.livrableTitre"));
            /* Pilote 04/12 : le livrable utilise le rendu LLM (llm-content). */
const carteL = Coord.el("div", "carte carte-livrable llm-content");
      /* M-COORD-DEBAT-03 (pilote 04/12/2026) : mise en page du
       * livrable — titres #, puces, **gras**, paragraphes aérés. */
      var livrableGras = function (noeud, texte) {
        texte.split("**").forEach(function (morceau, i) {
          if (!morceau) { return; }
          if (i % 2 === 1) {
            var f = document.createElement("strong");
            f.textContent = morceau;
            noeud.appendChild(f);
          } else {
            noeud.appendChild(document.createTextNode(morceau));
          }
        });
      };
      var ulCourant = null;
      chatEtat.livrable.split("\n").forEach(function (ligne) {
        var t = (ligne || "").trim();
        if (!t) { ulCourant = null; return; }
        var mt = /^(#{1,6})\s+(.*)$/.exec(t);
        if (mt) {
          ulCourant = null;
          var niv = Math.min(mt[1].length, 3);
          var h = document.createElement("h" + niv);
          livrableGras(h, mt[2]);
          carteL.appendChild(h);
          return;
        }
        var mp = /^[-*•]\s+(.*)$/.exec(t);
        if (mp) {
          if (!ulCourant) { ulCourant = document.createElement("ul"); carteL.appendChild(ulCourant); }
          var li = document.createElement("li");
          livrableGras(li, mp[1]);
          ulCourant.appendChild(li);
          return;
        }
        ulCourant = null;
        /* Pilote 04/12 : les blocs longs sont aeres en plusieurs
           paragraphes (2 phrases max). */
        paragraphesAeres(t).forEach(function (morc) {
          var pp = document.createElement("p");
          livrableGras(pp, morc);
          carteL.appendChild(pp);
        });
      });
      sLivrable.appendChild(carteL);
      /* Pilote 09/12/2026 (M-COORD-ATELIER-COORD) : ANNEXE — tous
       * les postes de l'echange, chronologiques, sous le livrable.
       * Chaque poste est attribue a son auteur (IA, Coord, pilote),
       * texte integral, meme mise en page que le livrable. */
      if (chatMessages && chatMessages.length > 0) {
        sLivrable.appendChild(Coord.el("h2", null, "chat.annexeTitre"));
        const carteAnnexe = Coord.el("div", "carte carte-livrable annexe-posts");
        chatMessages.forEach(function (m) {
          const p = document.createElement("p");
          p.className = "annexe-poste";
          const nom = Coord.el("strong", "annexe-auteur");
          nom.textContent = nomAuteurMessage(m.auteur) + " — ";
          p.appendChild(nom);
          p.appendChild(document.createTextNode(m.texte || ""));
          carteAnnexe.appendChild(p);
        });
        sLivrable.appendChild(carteAnnexe);
      }
      /* M-COORD-DEBAT-03 : téléchargement du livrable en .docx
       * (généré par le serveur, GET /livrable.docx). */
      const zoneTel = Coord.el("div", "zone-telechargement");
      const lienDocx = document.createElement("a");
      lienDocx.className = "bouton";
      lienDocx.href = "/api/projets/" + encodeURIComponent(id) + "/livrable.docx";
      lienDocx.setAttribute("download", id + "-livrable.docx");
      lienDocx.textContent = Coord.t("chat.telechargerLivrable");
      zoneTel.appendChild(lienDocx);
      sLivrable.appendChild(zoneTel);
      contenu.appendChild(sLivrable);
    }
    /* Directive pilote 01/12/2026 : le bouton « Clôturer la mission »
     * est EN DESSOUS du livrable (action du pilote seul, avec
     * confirmation, spec §4.4). */
    if (chatEtat && chatEtat.etat === CHAT_EXE) {
      const actionsCloture = Coord.el("div", "actions");
      actionsCloture.appendChild(Coord.bouton("chat.cloturer", async function () {
        if (!window.confirm(Coord.t("chat.confirmCloturer"))) { return; }
        const rep = await Coord.requete("POST", "/api/projets/" + encodeURIComponent(id) +
          "/chat/fermer", { confirmation: true });
        if (rep.statut !== 200) {
          Coord.messageErreur(actionsCloture, rep.donnees && rep.donnees.motif ?
            rep.donnees.motif : "app.erreurReseau");
          return;
        }
        contenu.textContent = "";
        await afficher(contenu, id, true);
      }, "danger"));
      contenu.appendChild(actionsCloture);
    }
    return;
  }
  Coord.ecrans.mission = afficher;
})();
