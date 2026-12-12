"use strict";
/* Écran TARIFS (public) — M-COORD-TARIFS-02 (pilote 04/12/2026) :
 * intégration de la page « prix des tokens » DANS le site : même
 * entête (frame head), mêmes assets (/assets/logo-*.svg), même CSS
 * (assets/coord.css), i18n central 5 langues (Coord.t). Succède à la
 * page autonome tarifs.html (M-COORD-TARIFS-01), qui redirige
 * désormais vers /tarifs. Une seule requête GET /api/tarifs (jamais
 * bloquée par le réseau : le serveur sert depuis son cache).
 * Directive pilote 03/12 : tri du MOINS CHER au plus CHER (prix
 * d'entrée retenu, sortie en égalité ; indisponibles en fin). */
(function () {

  function fmt(x) {
    if (x === null || x === undefined) { return "—"; }
    var v = String(Number(x).toFixed(3));
    if (v.indexOf(".") !== -1) { v = v.replace(/0+$/, "").replace(/[.]$/, ""); }
    return v;
  }

  /* Directive pilote 03/12/2026 : prix d'entrée retenu (compte
   * prioritaire), sortie en égalité ; indisponibles en fin. */
  function prixEntree(e) {
    if (e.disponible !== true) { return Infinity; }
    var ec = e.entree_compte, em = e.entree_marche;
    var ev = (ec !== null && ec !== undefined) ? ec : em;
    return (ev === null || ev === undefined) ? Infinity : Number(ev);
  }
  function prixSortie(e) {
    var sc = e.sortie_compte, sm = e.sortie_marche;
    var sv = (sc !== null && sc !== undefined) ? sc : sm;
    return (sv === null || sv === undefined) ? Infinity : Number(sv);
  }

  function celluleIa(fournisseur) {
    var td = document.createElement("td");
    td.className = "tarif-ia";
    var logo = document.createElement("span");
    logo.className = "tarif-logo";
    var im = document.createElement("img");
    im.src = "/assets/logo-" + fournisseur + ".svg";
    im.alt = "";
    im.className = "tarif-logo-img";
    im.onerror = function () { im.remove(); logo.textContent = fournisseur.slice(0, 2).toUpperCase(); };
    logo.appendChild(im);
    td.appendChild(logo);
    td.appendChild(document.createTextNode(fournisseur));
    return td;
  }

  async function afficher(contenu) {
    contenu.appendChild(Coord.el("h1", "tarifs-titre", "tarifs.titre"));
    contenu.appendChild(Coord.el("p", "tarifs-sous", "tarifs.sous"));
    var rep;
    try {
      rep = await Coord.requete("GET", "/api/tarifs");
    } catch (e) { rep = { statut: 0, donnees: null }; }
    if (!rep || rep.statut !== 200) {
      contenu.appendChild(Coord.el("p", "tarifs-err", "tarifs.err"));
      return;
    }
    var donnees = (rep.donnees && typeof rep.donnees === "object") ? rep.donnees : {};
    var tarifs = donnees.tarifs || {};

    var table = document.createElement("table");
    table.className = "tarifs";
    var thead = document.createElement("thead");
    var trh = document.createElement("tr");
    ["tarifs.ia", "tarifs.etat", "tarifs.entree", "tarifs.sortie", "tarifs.source"].forEach(function (cle) {
      var th = document.createElement("th");
      th.setAttribute("data-i18n", cle);
      th.textContent = Coord.t(cle);
      trh.appendChild(th);
    });
    thead.appendChild(trh);
    table.appendChild(thead);
    var corps = document.createElement("tbody");
    Object.keys(tarifs).sort(function (a, b) {
      var d = prixEntree(tarifs[a]) - prixEntree(tarifs[b]);
      if (d !== 0) { return d; }
      d = prixSortie(tarifs[a]) - prixSortie(tarifs[b]);
      if (d !== 0) { return d; }
      return a < b ? -1 : (a > b ? 1 : 0);
    }).forEach(function (fournisseur) {
      var e = tarifs[fournisseur];
      var tr = document.createElement("tr");
      tr.appendChild(celluleIa(fournisseur));
      /* Pilote 04/12 : badge rectangulaire, comme /engine. */
      var tdEtat = document.createElement("td");
      tdEtat.className = "tarif-etat";
      var spanEtat = document.createElement("span");
      spanEtat.className = "agent-etat " + (e.actif === true ? "etat-actif" : "etat-inactif");
      spanEtat.textContent = Coord.t(e.actif === true ? "tarifs.actif" : "tarifs.inactif");
      tdEtat.appendChild(spanEtat);
      tr.appendChild(tdEtat);
      if (e.disponible !== true) {
        var td = document.createElement("td");
        td.setAttribute("colspan", "4");
        td.textContent = Coord.t("tarifs.indisponible");
        tr.appendChild(td);
      } else {
        var ec = e.entree_compte, sc = e.sortie_compte;
        var em = e.entree_marche, sm = e.sortie_marche;
        var ev = (ec !== null && ec !== undefined) ? ec : em;
        var sv = (sc !== null && sc !== undefined) ? sc : sm;
        var tdE = document.createElement("td"); tdE.textContent = fmt(ev); tr.appendChild(tdE);
        var tdS = document.createElement("td"); tdS.textContent = fmt(sv); tr.appendChild(tdS);
        var compteActif = (ec !== null && ec !== undefined) || (sc !== null && sc !== undefined);
        var marcheActif = (em !== null && em !== undefined) || (sm !== null && sm !== undefined);
        var src = compteActif && marcheActif ? Coord.t("tarifs.mixte")
                : compteActif ? Coord.t("tarifs.compte")
                : Coord.t("tarifs.marche");
        var tdSrc = document.createElement("td");
        tdSrc.className = "tarif-source";
        tdSrc.textContent = src;
        tr.appendChild(tdSrc);
      }
      corps.appendChild(tr);
    });
    table.appendChild(corps);
    contenu.appendChild(table);

    var pied = document.createElement("p");
    pied.className = "tarifs-pied";
    var txt = Coord.t("tarifs.indicatif");
    if (donnees.maj_marche) {
      txt += " " + Coord.t("tarifs.maj").split("{date}").join(donnees.maj_marche);
    }
    pied.textContent = txt;
    contenu.appendChild(pied);
  }
  Coord.ecrans.tarifs = afficher;
})();
