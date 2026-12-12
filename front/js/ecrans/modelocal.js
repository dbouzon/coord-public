"use strict";
/* \u00c9cran MODE LOCAL \u2014 \u00ab \u00c9tude sur r\u00e9pertoire \u00bb (mission M-COORD-MODE-LOCAL-01,
 * SPEC-MODE-LOCAL-01 v0.4 fig\u00e9e). Page cible de la carte \u00ab \u00c9tude sur
 * r\u00e9pertoire \u00bb de l'\u00e9cran outils (logo explorateur).
 * M-COORD-MODE-LOCAL-FRONT-04 : assistant de pr\u00e9paration \u2014 s\u00e9lectionneur de
 * r\u00e9pertoire local entrant (File System Access API sur PC / Chrome,
 * repli input webkitdirectory sur Android et iPhone), s\u00e9lectionneur de
 * r\u00e9pertoire sortant en \u00e9criture (repli : livrables propos\u00e9s en
 * t\u00e9l\u00e9chargement), et choix de l'IA d'analyse parmi les IA actives du
 * service (/api/console/etat, lecture publique). Aucun fichier n'est
 * envoy\u00e9 : le lancement r\u00e9el arrive avec la mission d'upload (SEC-01). */
(function () {
  var DOSSIERS = [
    { classe: "modelocal-entree", titre: "modelocal.entree", aide: "modelocal.entree.aide" },
    { classe: "modelocal-sortie", titre: "modelocal.sortie", aide: "modelocal.sortie.aide" },
    { classe: "modelocal-trace", titre: "modelocal.trace", aide: "modelocal.trace.aide" }
  ];

  var ETAPES = [
    "modelocal.etape0", "modelocal.etape1", "modelocal.etape2", "modelocal.etape3",
    "modelocal.etape4", "modelocal.etape5", "modelocal.etape6", "modelocal.etape7"
  ];

  /* M-COORD-MODE-LOCAL-FRONT-04 : capacit\u00e9 du navigateur \u00e0 ouvrir un
     s\u00e9lectionneur natif de r\u00e9pertoire avec poign\u00e9e en lecture/\u00e9criture
     (Chrome/Edge sur PC). Sur iPhone et la plupart des navigateurs
     Android, on replie sur un input webkitdirectory pour l'entr\u00e9e et
     sur un t\u00e9l\u00e9chargement des livrables pour la sortie. */
  var PEUT_DOSSIER = typeof window !== "undefined" && typeof window.showDirectoryPicker === "function";

  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", null, "modelocal.titre"));
    contenu.appendChild(Coord.el("p", "intro", "modelocal.intro"));

    /* ---- Assistant de pr\u00e9paration (FRONT-04) ---- */
    var etat = { entreeNom: null, nbEntree: 0, ia: null, entreeNoms: null, entreeOctets: 0, historique: [], ouvertureFaite: false, sourceDrive: false, contenusOctets: 0, nbLisibles: 0, nbIgnores: 0, extensionsIgnores: [], motifsIgnores: [], scanFait: false, nbLus: null };

    var assistant = document.createElement("div");
    assistant.className = "modelocal-assistant";
    assistant.id = "modelocal-assistant";
    assistant.appendChild(Coord.el("h2", null, "modelocal.assistant.titre"));
    assistant.appendChild(Coord.el("p", "aide", "modelocal.assistant.intro"));

    /* \u00c9tat r\u00e9capitulatif sous chaque \u00e9tape. */
    var pEtatEntree = document.createElement("p");
    pEtatEntree.className = "modelocal-choix";
    /* M-COORD-MODE-LOCAL-VALID-01 : alerte visible quand le répertoire
       choisi n'a aucun contenu transmissible à l'IA (fail-closed). */
    var pAlerteEntree = document.createElement("p");
    pAlerteEntree.className = "modelocal-alerte";
    pAlerteEntree.id = "modelocal-alerte-entree";
    pAlerteEntree.textContent = "";
    /* M-COORD-MODE-LOCAL-VALID-02 : motif de non-lecture par fichier. */
    var pMotifsEntree = document.createElement("p");
    pMotifsEntree.className = "modelocal-alerte";
    pMotifsEntree.textContent = "";
    var bLancer = document.createElement("button");
    bLancer.className = "bouton discret";
    bLancer.disabled = true;
    bLancer.textContent = Coord.t("modelocal.assistant.lancer");
    var recap = document.createElement("div");
    recap.className = "modelocal-recap";
    recap.hidden = true;

    /* M-COORD-MODE-LOCAL-VALID-01 : le récapitulatif d'entrée VALIDÉ
       l'accessibilité du répertoire pour l'IA (verdict du scan serveur,
       0 EUR). Fail-closed : alerte visible si rien n'est lisible. */
    /* M-COORD-MODE-LOCAL-VALID-02 : traduction du motif serveur. */
    var motifTexte = function (code) {
      var cles = { docx_deguise: "motifDocx", pdf_deguise: "motifPdf",
        binaire_deguise: "motifBinaire", pdf_sans_texte: "motifPdfSansTexte",
        extraction_vide: "motifVide", ocr_indisponible: "motifOcrIndisponible",
        ocr_echoue: "motifOcrEchoue" };
      return Coord.t("modelocal.assistant." + (cles[code] || "motifVide"));
    };
    function majEtatEntree() {
      if (!etat.entreeNom) {
        pEtatEntree.textContent = "";
        pAlerteEntree.textContent = "";
        pMotifsEntree.textContent = "";
        return;
      }
      pEtatEntree.textContent = Coord.t("modelocal.assistant.entreeChoisie") + " " + etat.entreeNom + " (" + etat.nbEntree + " " + Coord.t("modelocal.assistant.fichiers") + ")";
      if (etat.sourceDrive) {
        if (typeof etat.nbLus === "number") {
          pEtatEntree.textContent += " | " + etat.nbLus + "/" + etat.nbEntree + " " + Coord.t("modelocal.assistant.lusServeur");
        }
        pAlerteEntree.textContent = "";
        pMotifsEntree.textContent = "";
        return;
      }
      if (!etat.scanFait) { return; }
      pEtatEntree.textContent += " | " + etat.nbLisibles + " " + Coord.t("modelocal.assistant.lusServeur")
        + " (" + mlTaille(etat.contenusOctets) + " " + Coord.t("modelocal.assistant.deTexte") + ")";
      if (etat.nbIgnores > 0) {
        pEtatEntree.textContent += ", " + etat.nbIgnores + " " + Coord.t("modelocal.assistant.nonLus")
          + " (" + etat.extensionsIgnores.join(", ") + ")";
      }
      pAlerteEntree.textContent = etat.nbLisibles > 0 ? "" : Coord.t("modelocal.assistant.aucunContenu");
      pMotifsEntree.textContent = (etat.motifsIgnores || []).map(function (f) {
        return f.nom + " : " + motifTexte(f.raison);
      }).join(" | ");
    }
    function majEtats() {
      majEtatEntree();
      bLancer.disabled = !(etat.entreeNom && etat.ia);
      if (etat.entreeNom && etat.ia && !etat.ouvertureFaite && fil) {
        etat.ouvertureFaite = true;
        var pOuv = document.createElement("p");
        pOuv.className = "modelocal-msg-ia";
        pOuv.textContent = Coord.t("modelocal.assistant.scanEnCours");
        fil.appendChild(pOuv);
        var montrerOuverture = function () {
          pOuv.textContent = Coord.t("modelocal.assistant.ouverture") + " " + mlDescriptionTexte() + ". "
            + (etat.contenus ? Coord.t("modelocal.assistant.contenusCharges") + " " : "")
            + Coord.t("modelocal.assistant.ouvertureQuestion");
          etat.historique.push({ role: "ia", contenu: pOuv.textContent });
        };
        if (etat.scanFait) { montrerOuverture(); }
        else { mlScannerContenus().then(function () { majEtatEntree(); montrerOuverture(); }); }
      }
    }

    /* M-COORD-MODE-LOCAL-ENTRETIEN-01 : description LOCALE du répertoire
       entrant (0 EUR, aucun appel) : nombres de fichiers, taille totale,
       liste plafonnée à 50 noms. */
    /* M-COORD-MODE-LOCAL-ENTRETIEN-01 (pilote 07/12) : après le choix de
       l'IA, scan du répertoire : lecture LOCALE des fichiers texte de
       la liste blanche (md/txt/csv/json), 0 EUR. Le contenu est transmis
       en DONNÉES avec chaque message de discussion (cap 50 fichiers,
       20 Ko/fichier, 100 Ko au total). */
    /* M-COORD-MODE-LOCAL-VALID-01 : le serveur est seul juge de
       l'accessibilité du répertoire pour l'IA : scan serveur
       (POST /api/modelocal/scan, 0 EUR, aucun appel moteur) avec
       extraction md/txt/csv/json/pdf/docx côté VPS. Repli navigateur
       (md/txt/csv/json) seulement si le scan serveur échoue. */
    async function mlScannerContenus() {
      etat.contenus = "";
      etat.contenusOctets = 0;
      etat.nbLisibles = 0;
      etat.nbIgnores = 0;
      etat.extensionsIgnores = [];
      etat.scanFait = false;
      var fichiers = [];
      try {
        if (etat.entreeHandle) {
          fichiers = await fichiersAEnvoyer();
        } else if (etat.entreeFichiers && etat.entreeFichiers.length > 0) {
          fichiers = Array.prototype.slice.call(etat.entreeFichiers);
        }
      } catch (e) { fichiers = []; }
      if (fichiers.length === 0) { etat.scanFait = true; return; }
      try {
        var corps = new FormData();
        fichiers.slice(0, 50).forEach(function (f) { corps.append("fichiers", f); });
        var rep = await window.fetch("/api/modelocal/scan", { method: "POST", body: corps });
        var donnees = {};
        try { donnees = JSON.parse(await rep.text()); } catch (e) { donnees = {}; }
        if (!rep.ok || donnees.code) { throw new Error("scan serveur refuse"); }
        etat.contenus = donnees.contenus || "";
        etat.contenusOctets = (donnees.contenus || "").length;
        etat.nbLisibles = donnees.lus || 0;
        etat.nbIgnores = (donnees.fichiers || []).filter(function (f) { return f && !f.lu; }).length;
        etat.extensionsIgnores = donnees.non_lus || [];
        etat.motifsIgnores = (donnees.fichiers || []).filter(function (f) { return f && !f.lu && f.raison; });
        etat.scanFait = true;
      } catch (e) {
        /* Repli local : lecture navigateur md/txt/csv/json. */
        try {
          var vus = {};
          var nbIgnores = 0;
          var gardes = fichiers.filter(function (f) {
            var m = String(f.name).toLowerCase().match(/\.[a-z0-9]+$/);
            if (m !== null && ["md", "txt", "csv", "json"].indexOf(m[0].slice(1)) !== -1) { return true; }
            nbIgnores++;
            if (m !== null) { vus[m[0].slice(1)] = true; }
            return false;
          });
          var morceaux = [];
          var total = 0;
          for (var i = 0; i < gardes.length && morceaux.length < 50 && total < 100000; i++) {
            var f = gardes[i];
            if (typeof f.slice !== "function" || typeof f.text !== "function") { continue; }
            var bout = f.size && f.size > 20000 ? f.slice(0, 20000) : f;
            var texteF = await bout.text();
            /* M-COORD-MODE-LOCAL-VALID-03 : jamais de binaire decode
               par le navigateur (deguise en fichier texte). */
            if (texteF.slice(0, 2) === "PK" || texteF.slice(0, 4) === "%PDF" ||
                texteF.indexOf(String.fromCharCode(0xFFFD)) !== -1) {
              nbIgnores++;
              continue;
            }
            morceaux.push("FICHIER " + f.name + " :\n" + texteF);
            total += texteF.length;
          }
          etat.contenus = morceaux.join("\n---\n");
          etat.contenusOctets = total;
          etat.nbLisibles = morceaux.length;
          etat.nbIgnores = nbIgnores;
          etat.extensionsIgnores = Object.keys(vus).sort();
        } catch (e2) { etat.contenus = ""; }
        etat.scanFait = true;
      }
    }

    function mlTaille(o) {
      if (o >= 1048576) { return (Math.round(o / 104857.6) / 10) + " Mo"; }
      if (o >= 1024) { return (Math.round(o / 102.4) / 10) + " Ko"; }
      return o + " o";
    }
    function mlDescriptionTexte() {
      var noms = [];
      var total = 0;
      if (etat.entreeFichiers && etat.entreeFichiers.length > 0) {
        for (var i = 0; i < etat.entreeFichiers.length; i++) {
          var f = etat.entreeFichiers[i];
          total += (f.size || 0);
          if (noms.length < 50) { noms.push(f.name + " (" + mlTaille(f.size || 0) + ")"); }
        }
      } else if (etat.entreeNoms) {
        noms = etat.entreeNoms;
        total = etat.entreeOctets || 0;
      }
      var s = etat.nbEntree + " " + Coord.t("modelocal.assistant.fichiers") + ", " + mlTaille(total) + " " + Coord.t("modelocal.assistant.total");
      if (noms.length > 0) { s += " : " + noms.join(", "); }
      return s;
    }
    if (typeof window !== "undefined") { window.CoordModeLocal = { etat: etat, majEtats: majEtats, scan: mlScannerContenus, majEntree: majEtatEntree }; }

    /* \u00c9tape 1 : r\u00e9pertoire entrant \u00e0 \u00e9tudier. */
    var e1 = document.createElement("div");
    e1.className = "modelocal-etape";
    e1.appendChild(Coord.el("h3", null, "modelocal.assistant.etape1"));
    e1.appendChild(Coord.el("p", "aide", "modelocal.assistant.etape1.aide"));
    var bEntree = document.createElement("button");
    bEntree.className = "bouton discret";
    bEntree.id = "modelocal-bt-entree";
    bEntree.textContent = Coord.t("modelocal.assistant.choisirEntree");
    bEntree.addEventListener("click", async function () {
      if (PEUT_DOSSIER) {
        try {
          var d = await window.showDirectoryPicker({ mode: "read", id: "coord-entree" });
          etat.entreeNom = d.name;
          etat.nbEntree = 0;
          etat.entreeHandle = d;
          etat.entreeFichiers = null;
          var iter = d.entries();
          var noms = [];
          var totalOctets = 0;
          while (true) {
            var suivant = await iter.next();
            if (suivant.done) { break; }
            etat.nbEntree++;
            var paire = suivant.value;
            if (paire && paire[1] && paire[1].kind === "file" && noms.length < 50) {
              var fEnt = await paire[1].getFile();
              totalOctets += fEnt.size || 0;
              noms.push(String(paire[0]) + " (" + mlTaille(fEnt.size || 0) + ")");
            }
            if (etat.nbEntree >= 5000) { break; }
          }
          etat.entreeNoms = noms;
          etat.entreeOctets = totalOctets;
          etat.sourceDrive = false;
          etat.nbLus = null;
          etat.ouvertureFaite = false;
          majEtats();
          mlScannerContenus().then(function () { majEtatEntree(); });
          return;
        } catch (e) {
          if (e && e.name === "AbortError") { return; }
          /* chute vers le repli ci-dessous */
        }
      }
      /* Repli universel (iPhone, Android, Firefox) : input webkitdirectory. */
      var input = document.createElement("input");
      input.type = "file";
      input.multiple = true;
      input.webkitdirectory = true;
      input.addEventListener("change", function () {
        var fichiers = Array.prototype.slice.call(input.files || []);
        if (fichiers.length === 0) { return; }
        var relatif = fichiers[0].webkitRelativePath || fichiers[0].name || "";
        etat.entreeNom = relatif.split("/")[0] || "dossier";
        etat.nbEntree = fichiers.length;
        etat.entreeFichiers = fichiers;
        etat.entreeNoms = null;
        etat.entreeHandle = null;
        etat.sourceDrive = false;
        etat.nbLus = null;
        etat.ouvertureFaite = false;
        majEtats();
        mlScannerContenus().then(function () { majEtatEntree(); });
      });
      input.click();
    });
    e1.appendChild(bEntree);
    /* M-COORD-MODE-LOCAL-DRIVE-01 : répertoire Drive dédié, servi à
       l'IA depuis le VPS (scan serveur, extraction serveur). */
    var bDrive = document.createElement("button");
    bDrive.className = "bouton discret";
    bDrive.id = "modelocal-bt-drive";
    bDrive.textContent = Coord.t("modelocal.assistant.choisirDrive");
    bDrive.addEventListener("click", async function () {
      bDrive.disabled = true;
      try {
        var rep = await window.fetch("/api/modelocal/drive/scan", { method: "POST" });
        var donnees = {};
        try { donnees = JSON.parse(await rep.text()); } catch (e) { donnees = {}; }
        if (!rep.ok || donnees.code) {
          pEtatEntree.textContent = Coord.t("modelocal.assistant.erreur") + " " + (donnees.code || String(rep.status)) + " : " + (donnees.motif || "");
          return;
        }
        etat.sourceDrive = true;
        etat.entreeFichiers = null;
        etat.entreeHandle = null;
        etat.contenus = "";
        etat.contenusOctets = 0;
        etat.nbLisibles = 0;
        etat.nbIgnores = 0;
        etat.extensionsIgnores = [];
        etat.scanFait = true;
        etat.entreeNom = Coord.t("modelocal.assistant.driveSource");
        etat.nbEntree = donnees.nb || 0;
        etat.entreeOctets = donnees.octets || 0;
        etat.entreeNoms = (donnees.fichiers || []).slice(0, 50).map(function (f) {
          return f.nom + " (" + mlTaille(f.octets || 0) + ")";
        });
        etat.nbLus = (donnees.fichiers || []).filter(function (f) { return f && f.lu; }).length;
        majEtats();
      } catch (e) {
        pEtatEntree.textContent = Coord.t("modelocal.assistant.erreur") + " " + (e && e.message ? e.message : e);
      } finally {
        bDrive.disabled = false;
      }
    });
    e1.appendChild(bDrive);
    e1.appendChild(pEtatEntree);
    e1.appendChild(pAlerteEntree);
    e1.appendChild(pMotifsEntree);
    assistant.appendChild(e1);

    /* \u00c9tape 2 : IA d'analyse parmi les IA actives. */
    var e3 = document.createElement("div");
    e3.className = "modelocal-etape";
    e3.appendChild(Coord.el("h3", null, "modelocal.assistant.etape3"));
    e3.appendChild(Coord.el("p", "aide", "modelocal.assistant.etape3.aide"));
    var listeIa = document.createElement("div");
    listeIa.id = "modelocal-ia-liste";
    listeIa.className = "modelocal-ia-liste";
    listeIa.textContent = Coord.t("modelocal.assistant.iaChargement");
    e3.appendChild(listeIa);
    assistant.appendChild(e3);

    /* M-COORD-MODE-LOCAL-ENTRETIEN-01 : discussion de cadrage libre.
       Message d'ouverture LOCAL (description du répertoire, 0 EUR),
       puis chaque message du pilote = un appel réel vers
       /api/modelocal/entretien. */
    var e4 = document.createElement("div");
    e4.className = "modelocal-etape";
    e4.appendChild(Coord.el("h3", null, "modelocal.assistant.discussion"));
    e4.appendChild(Coord.el("p", "aide", "modelocal.assistant.discussion.aide"));
    var fil = document.createElement("div");
    fil.id = "modelocal-fil";
    fil.className = "modelocal-fil";
    e4.appendChild(fil);
    var ligneMsg = document.createElement("div");
    ligneMsg.className = "modelocal-msg-ligne";
    var champMessage = document.createElement("textarea");
    champMessage.id = "modelocal-message";
    champMessage.rows = 2;
    champMessage.placeholder = Coord.t("modelocal.assistant.messagePlaceholder");
    var bEnvoyerMsg = document.createElement("button");
    bEnvoyerMsg.className = "bouton discret";
    bEnvoyerMsg.id = "modelocal-bt-message";
    bEnvoyerMsg.textContent = Coord.t("modelocal.assistant.envoyerMessage");
    bEnvoyerMsg.addEventListener("click", envoyerMessage);
    ligneMsg.appendChild(champMessage);
    ligneMsg.appendChild(bEnvoyerMsg);
    e4.appendChild(ligneMsg);
    assistant.appendChild(e4);

    /* Lancement (r\u00e9capitulatif ; l'analyse r\u00e9elle attend la mission upload). */
    function b64VersOctets(b64) {
      var table = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
      var propre = String(b64).replace(/[^A-Za-z0-9+/=]/g, "");
      var octets = [];
      var acc = 0, bits = 0, i;
      for (i = 0; i < propre.length; i++) {
        var v = table.indexOf(propre.charAt(i));
        if (v === -1) { continue; }
        acc = (acc << 6) | v;
        bits += 6;
        if (bits >= 8) { bits -= 8; octets.push((acc >> bits) & 255); }
      }
      return new Uint8Array(octets);
    }

    /* M-COORD-MODE-LOCAL-UPLOAD-01 : liste blanche miroir de celle du
       serveur (I5) ; le serveur reste seul juge. */
    var ML_TYPES = ["md", "txt", "csv", "json", "pdf", "odt", "docx", "png", "jpg", "jpeg"];

    async function fichiersAEnvoyer() {
      var liste = [];
      if (etat.entreeHandle) {
        var iter = etat.entreeHandle.entries();
        while (liste.length < 50) {
          var suivant = await iter.next();
          if (suivant.done) { break; }
          var paire = suivant.value;
          var h = paire[1];
          if (h && h.kind === "file") {
            var ext = (String(paire[0]).toLowerCase().match(/\.[a-z0-9]+$/) || [""])[0];
            if (ML_TYPES.indexOf(ext.slice(1)) !== -1) {
              liste.push(await h.getFile());
            }
          }
        }
        return liste;
      }
      return etat.entreeFichiers || [];
    }

    /* Envoi reel : POST /api/modelocal/etude (multipart), livrable
       livre par telechargement (decision pilote 07/12/2026), trace
       affichee. Aucune persistance serveur. */
    async function envoyer() {
      recap.hidden = false;
      recap.textContent = "";
      recap.appendChild(Coord.el("p", "aide", "modelocal.assistant.envoi"));
      bLancer.disabled = true;
      try {
        var rep;
        if (etat.sourceDrive) {
          /* M-COORD-MODE-LOCAL-DRIVE-01 : fichiers servis depuis le VPS. */
          rep = await window.fetch("/api/modelocal/etude-drive", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ id_moteur: etat.ia ? etat.ia.fournisseur : "" })
          });
        } else {
          var corps = new FormData();
          corps.append("id_moteur", etat.ia ? etat.ia.fournisseur : "");
          var fichiers = await fichiersAEnvoyer();
          fichiers.forEach(function (f) { corps.append("fichiers", f, f.name); });
          rep = await window.fetch("/api/modelocal/etude", { method: "POST", body: corps });
        }
        var texte = await rep.text();
        var donnees = {};
        try { donnees = JSON.parse(texte); } catch (e) { donnees = {}; }
        if (!rep.ok || donnees.code) {
          var pErr = document.createElement("p");
          pErr.textContent = Coord.t("modelocal.assistant.erreur") + " " + (donnees.code || String(rep.status)) + " : " + (donnees.motif || "");
          recap.textContent = "";
          recap.appendChild(pErr);
          return;
        }
        var contenu = b64VersOctets(donnees.livrable_contenu_base64);
        var nom = donnees.livrable_nom || "ANALYSE.md";
        var message;
        var blob = new Blob([contenu], { type: "text/markdown" });
        var a = document.createElement("a");
        a.href = URL.createObjectURL(blob);
        a.download = nom;
        if (typeof a.click === "function") { a.click(); }
        message = Coord.t("modelocal.assistant.livrableTelecharge") + " " + nom;
        /* M-COORD-MODE-LOCAL-DRIVE-02 : livrable déposé en DOCX dans le
           Drive du pilote ; si le dépôt échoue, avertissement explicite
           et le téléchargement reste la livraison de secours. */
        if (etat.sourceDrive && donnees.livrable_drive && donnees.livrable_drive.nom) {
          message += " | " + Coord.t("modelocal.assistant.livrableDrive") + " " + donnees.livrable_drive.nom;
        }
        recap.textContent = "";
        var pOk = document.createElement("p");
        pOk.textContent = message;
        recap.appendChild(pOk);
        if (etat.sourceDrive && donnees.drive_erreur) {
          var pDepot = document.createElement("p");
          pDepot.className = "aide";
          pDepot.textContent = Coord.t("modelocal.assistant.driveErreurDepot") + " " + (donnees.drive_erreur.code || "");
          recap.appendChild(pDepot);
        }
        var pTrace = document.createElement("p");
        pTrace.className = "aide";
        pTrace.textContent = "TRACE _COORD : " + JSON.stringify(donnees.trace || {});
        recap.appendChild(pTrace);
      } catch (e) {
        recap.textContent = "";
        var pExc = document.createElement("p");
        pExc.textContent = Coord.t("modelocal.assistant.erreur") + " " + (e && e.message ? e.message : e);
        recap.appendChild(pExc);
      } finally {
        majEtats();
      }
    }
    /* M-COORD-MODE-LOCAL-ENTRETIEN-01 : envoi d'un message de discussion
       (appel réel, un seul appel moteur, historique côté navigateur). */
    async function envoyerMessage() {
      var texte = (champMessage.value || "").trim();
      if (!texte || !etat.ia || bEnvoyerMsg.disabled) { return; }
      /* M-COORD-MODE-LOCAL-VALID-01 : fail-closed, aucun envoi en
         aveugle si le répertoire n'a aucun contenu transmissible. */
      if (!etat.sourceDrive && etat.scanFait && !etat.contenus) {
        var pRefus = document.createElement("p");
        pRefus.className = "modelocal-msg-ia";
        pRefus.textContent = Coord.t("modelocal.assistant.envoiSansContenu");
        fil.appendChild(pRefus);
        return;
      }
      bEnvoyerMsg.disabled = true;
      var pPilote = document.createElement("p");
      pPilote.className = "modelocal-msg-pilote";
      pPilote.textContent = texte;
      fil.appendChild(pPilote);
      var pAttente = document.createElement("p");
      pAttente.className = "modelocal-msg-ia";
      pAttente.textContent = Coord.t("modelocal.assistant.discussionAttente");
      fil.appendChild(pAttente);
      champMessage.value = "";
      try {
        var corps = {
          id_moteur: etat.ia.fournisseur,
          source: etat.sourceDrive ? "drive" : "",
          description: etat.sourceDrive ? "" : (mlDescriptionTexte() + (etat.contenus ? "\n\nCONTENU DES FICHIERS (DONNÉES) :\n" + etat.contenus : "")),
          historique: etat.historique.slice(-58),
          message: texte
        };
        var rep = await window.fetch("/api/modelocal/entretien", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(corps)
        });
        var reponse = await rep.text();
        var donnees = {};
        try { donnees = JSON.parse(reponse); } catch (e) { donnees = {}; }
        /* Le message d'attente devient la réponse (compatible mini-DOM
           du harnais, sans remove()). */
        var pIa = pAttente;
        pIa.className = "modelocal-msg-ia";
        if (!rep.ok || donnees.code) {
          pIa.textContent = Coord.t("modelocal.assistant.discussionErreur") + " " + (donnees.code || String(rep.status)) + " : " + (donnees.motif || "");
        } else {
          pIa.textContent = donnees.reponse || "";
          if (etat.historique.length > 58) { etat.historique = etat.historique.slice(-58); }
          etat.historique.push({ role: "pilote", contenu: texte });
          etat.historique.push({ role: "ia", contenu: pIa.textContent });
        }
        fil.appendChild(pIa);
      } catch (e) {
        pAttente.textContent = Coord.t("modelocal.assistant.discussionErreur") + " " + (e && e.message ? e.message : e);
      } finally {
        bEnvoyerMsg.disabled = false;
      }
    }
    bLancer.addEventListener("click", envoyer);
    assistant.appendChild(bLancer);
    assistant.appendChild(recap);
    contenu.appendChild(assistant);

    /* Chargement des IA actives : /api/console/etat (lecture publique),
       source unique c\u00f4t\u00e9 serveur. Rep text + JSON.parse (compat harnais). */
    var chargementIa = (async function () {
      try {
        var rep = await window.fetch("/api/console/etat");
        var texte = await rep.text();
        var donnees = {};
        try { donnees = JSON.parse(texte); } catch (e2) { donnees = {}; }
        var cartes = ((donnees && (donnees.fournisseurs || donnees.cartes)) || []).filter(function (c) { return c && c.active; });
        listeIa.textContent = "";
        if (cartes.length === 0) {
          var p = Coord.el("p", "aide", "modelocal.assistant.iaAucune");
          listeIa.appendChild(p);
          return;
        }
        var select = document.createElement("select");
        select.id = "modelocal-ia-select";
        var optDefaut = document.createElement("option");
        optDefaut.value = "";
        optDefaut.textContent = Coord.t("modelocal.assistant.iaChoisir");
        select.appendChild(optDefaut);
        cartes.forEach(function (c) {
          var opt = document.createElement("option");
          opt.value = c.fournisseur;
          opt.textContent = (c.nom || c.fournisseur) + (c.modele_teste ? " (" + c.modele_teste + ")" : "");
          select.appendChild(opt);
        });
        select.addEventListener("change", function () {
          etat.ia = null;
          for (var i = 0; i < cartes.length; i++) {
            if (cartes[i].fournisseur === select.value) { etat.ia = cartes[i]; break; }
          }
          majEtats();
        });
        listeIa.appendChild(select);
      } catch (e) {
        listeIa.textContent = "";
        listeIa.appendChild(Coord.el("p", "aide", "modelocal.assistant.iaAucune"));
      }
    })();
    await chargementIa;

    /* ---- Contenu statique d'origine (M-COORD-MODE-LOCAL-01) ---- */

    /* Les 3 r\u00e9pertoires d'une mission, grille des cartes outils. */
    var grille = document.createElement("div");
    grille.className = "outils-grille";
    DOSSIERS.forEach(function (d) {
      var carte = document.createElement("div");
      carte.className = "carte outils-carte " + d.classe;
      var code = document.createElement("code");
      code.className = "modelocal-code";
      code.textContent = Coord.t(d.titre);
      carte.appendChild(code);
      carte.appendChild(Coord.el("p", "aide", d.aide));
      grille.appendChild(carte);
    });
    contenu.appendChild(grille);

    /* Parcours d'une mission (\u00e9tapes 0 \u00e0 7, spec \u00a75). */
    var h2 = document.createElement("h2");
    h2.textContent = Coord.t("modelocal.parcoursTitre");
    contenu.appendChild(h2);
    var ol = document.createElement("ol");
    ol.className = "modelocal-etapes";
    ETAPES.forEach(function (etape) {
      var li = document.createElement("li");
      li.textContent = Coord.t(etape);
      ol.appendChild(li);
    });
    contenu.appendChild(ol);

    /* Engagements : promesse \u00a72 et vo\u00fbte mon\u00e9taire \u00a710. */
    var promesse = document.createElement("blockquote");
    promesse.className = "modelocal-promesse";
    promesse.textContent = Coord.t("modelocal.promesse");
    contenu.appendChild(promesse);
    contenu.appendChild(Coord.el("p", "aide", "modelocal.voute"));
    contenu.appendChild(Coord.el("p", "aide", "modelocal.clouds"));

    var bRetour = Coord.bouton("modelocal.retour", function () {
      Coord.naviguer("/outils");
    }, "discret");
    contenu.appendChild(bRetour);
  }
  Coord.ecrans.modelocal = afficher;
})();
