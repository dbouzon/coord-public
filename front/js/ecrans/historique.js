"use strict";
/* Ecran MON HISTORIQUE (M-COORD-USERS-01, spec section 3) : les
 * sessions du compte (heure de connexion, heure de fin, duree,
 * motif : SUCCES, DECONNEXION, EXPIRATION_INACTIVITE, LIEN_INVALIDE)
 * et les essais demo consommes, servis par GET /api/utilisateur/
 * historique. Le serveur limite la lecture a SON PROPRE compte et
 * la conservation est de 6 mois (purge 183 jours, cote serveur). */
(function () {
  function dateHeure(v) {
    if (!v) { return "-"; }
    const d = Date.parse(v);
    if (isNaN(d)) { return String(v); }
    return new Date(d).toLocaleString();
  }

  function duree(sec) {
    if (!sec || sec < 0) { return "-"; }
    const min = Math.round(sec / 60);
    return Coord.t("historique.dureeMin", { n: min });
  }

  function libelleMotif(m) {
    const cle = "historique.motif." + m;
    return Coord.t(cle) !== cle ? Coord.t(cle) : (m || "-");
  }

  /* Petite table accessible : en-tete thead + corps tbody, aucune
   * donnee injectee en HTML (textContent uniquement). */
  function table(entetes, lignes) {
    const t = document.createElement("table");
    t.className = "tableau table-historique";
    const head = document.createElement("thead");
    const trH = document.createElement("tr");
    entetes.forEach(function (e) {
      const th = document.createElement("th");
      th.setAttribute("scope", "col");
      th.textContent = e;
      trH.appendChild(th);
    });
    head.appendChild(trH);
    t.appendChild(head);
    const body = document.createElement("tbody");
    lignes.forEach(function (cells) {
      const tr = document.createElement("tr");
      cells.forEach(function (txt) {
        const td = document.createElement("td");
        td.textContent = txt;
        tr.appendChild(td);
      });
      body.appendChild(tr);
    });
    t.appendChild(body);
    return t;
  }

  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", null, "historique.titre"));
    const erreur = Coord.el("div");
    contenu.appendChild(erreur);
    const rep = await Coord.requete("GET", "/api/utilisateur/historique");
    if (rep.statut !== 200 || !rep.donnees) {
      Coord.messageErreur(erreur,
        (rep.donnees && rep.donnees.motif) || "app.erreurReseau");
      return;
    }
    /* Sessions : les plus recentes d'abord (le serveur trie deja). */
    contenu.appendChild(Coord.el("h2", null, "historique.sessions"));
    const sessions = rep.donnees.sessions || [];
    if (sessions.length === 0) {
      contenu.appendChild(Coord.el("p", "aide", "historique.vide"));
    } else {
      contenu.appendChild(table(
        [Coord.t("historique.debut"), Coord.t("historique.fin"),
         Coord.t("historique.duree"), Coord.t("historique.motif")],
        sessions.map(function (s) {
          return [dateHeure(s.DebutSession), dateHeure(s.FinSession),
            duree(s.DureeSecondes), libelleMotif(s.Resultat)];
        })));
    }
    /* Essais demo consommes (page Demo uniquement). */
    contenu.appendChild(Coord.el("h2", null, "historique.essais"));
    const essais = rep.donnees.essais_demo || [];
    if (essais.length === 0) {
      contenu.appendChild(Coord.el("p", "aide", "historique.vide"));
    } else {
      contenu.appendChild(table(
        [Coord.t("historique.debut"), Coord.t("historique.motif")],
        essais.map(function (e) {
          return [dateHeure(e.Moment), libelleMotif(e.Resultat)];
        })));
    }
  }

  Coord.ecrans.historique = afficher;
})();
