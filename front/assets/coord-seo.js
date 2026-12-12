/* coord-seo.js — M-COORD-SEO-03 : fichier SEO UNIQUE du site.
 *
 * La table ROUTES_SEO ci-dessous (bloc JSON delimite par
 * DEBUT_SEO_JSON / FIN_SEO_JSON) est la SOURCE UNIQUE des titres
 * et descriptions : le serveur Go (seo.go) l'extraite et l'injecte
 * dans la coquille a chaque entree directe, et ce script la
 * reutilise pour maintenir les balises pendant la navigation
 * INTERNE de la SPA (history.pushState / popstate). Toute
 * modification passe par CE fichier, jamais par ailleurs.
 *
 * Fail-closed : aucune erreur de ce script ne doit casser la SPA,
 * tout est enveloppe en silence. Vanilla JS, zero dependance. */

(function () {
  "use strict";

  /*DEBUT_SEO_JSON*/
  var ROUTES_SEO = {
    "/": {
      "titre": "COORD by COORD — l'orchestrateur multi-IA sous gouvernance humaine",
      "description": "COORD by COORD : l'orchestrateur multi-IA sous gouvernance humaine. Orchestration multi-agents : un binôme d'IA, une exécutante et une réviseuse, 25 API connectées, un parcours de mission vérifiable."
    },
    "/presentation": {
      "titre": "Orchestration multi-agents sous gouvernance humaine — COORD by COORD",
      "description": "L'orchestration multi-agents de COORD : Mistral et OpenAI en agents IA spécialisés — une exécutante, une réviseuse — sous gouvernance humaine. Chaque livrable est conçu par une IA, critiqué par l'autre, arbitré par le pilote."
    },
    "/apropos": {
      "titre": "À propos — COORD by COORD",
      "description": "Orchestration multi-IA open source : COORD est conçu et vérifié par un binôme d'IA — Mistral ⇄ OpenAI. Gouvernance humaine : Denis Bouzon. Licence AGPL-3.0, code source public sur GitHub."
    },
    "/mentions-legales": {
      "titre": "Mentions légales — COORD by COORD",
      "description": "Mentions légales du site coord.anhydra.fr : éditeur, hébergement, licence AGPL-3.0, données des missions."
    },
    "/engine": {
      "titre": "Engine — supervision des connecteurs IA | COORD by COORD",
      "description": "Orchestration multi-agents : les connecteurs IA de COORD (Mistral, OpenAI, Anthropic, Gemini, DeepSeek, Z.AI, Moonshot, Groq, OpenRouter, Together, Fireworks, Hugging Face, Ollama), rails MCP et A2A, par métier : raisonnement textuel, codage, généraliste. État d'activation en direct."
    },
    "/tarifs": {
      "titre": "Prix des tokens multi-LLM — COORD by COORD",
      "description": "Prix indicatifs des tokens multi-LLM par connecteur IA (Mistral, OpenAI, Gemini, Anthropic, DeepSeek et plus), en dollars par million de tokens, du moins cher au plus cher."
    }
  };
  /*FIN_SEO_JSON*/

  var BASE = "https://coord.anhydra.fr";
  var PAR_DEFAUT = ROUTES_SEO["/"];

  /* page : metadonnees de la route, repli sur la coquille generique. */
  function page(chemin) {
    return ROUTES_SEO[chemin] || PAR_DEFAUT;
  }

  /* upsert : cree ou met a jour une balise <meta> identifiee par
   * un couple attribut=valeur (name ou property). */
  function setMeta(attr, cle, valeur) {
    var el = document.querySelector("meta[" + attr + '="' + cle + '"]');
    if (!el) {
      el = document.createElement("meta");
      el.setAttribute(attr, cle);
      document.head.appendChild(el);
    }
    el.setAttribute("content", valeur);
  }

  function setDescription(valeur) {
    setMeta("name", "description", valeur);
  }

  function setCanonical(chemin) {
    var el = document.querySelector('link[rel="canonical"]');
    if (!el) {
      el = document.createElement("link");
      el.setAttribute("rel", "canonical");
      document.head.appendChild(el);
    }
    el.setAttribute("href", BASE + chemin);
  }

  /* JSON-LD : une entite WebPage liee au WebSite, remplacee a
   * chaque navigation (id fixe pour le remplacement). */
  function setJsonLd(chemin, p) {
    var donnees = {
      "@context": "https://schema.org",
      "@graph": [
        {
          "@type": "WebSite",
          "@id": BASE + "/#site",
          "name": "COORD by COORD",
          "url": BASE + "/"
        },
        {
          "@type": "WebPage",
          "@id": BASE + chemin + "#page",
          "name": p.titre,
          "description": p.description,
          "url": BASE + chemin,
          "inLanguage": "fr",
          "isPartOf": { "@id": BASE + "/#site" }
        }
      ]
    };
    var el = document.getElementById("coord-jsonld");
    if (!el) {
      el = document.createElement("script");
      el.id = "coord-jsonld";
      el.type = "application/ld+json";
      document.head.appendChild(el);
    }
    el.textContent = JSON.stringify(donnees);
  }

  /* appliquer : resynchronise toutes les balises SEO de la page
   * courante. Expose (window.CoordSEO) pour les tests UI. */
  function appliquer(chemin) {
    try {
      var p = page(chemin);
      document.title = p.titre;
      setDescription(p.description);
      setCanonical(chemin);
      setMeta("property", "og:type", "website");
      setMeta("property", "og:site_name", "COORD by COORD");
      setMeta("property", "og:title", p.titre);
      setMeta("property", "og:description", p.description);
      setMeta("property", "og:url", BASE + chemin);
      setMeta("property", "og:image", BASE + "/logo.jpg");
      setMeta("property", "og:locale", "fr_FR");
      setMeta("name", "twitter:card", "summary");
      setJsonLd(chemin, p);
    } catch (e) {
      /* Fail-closed silencieux : le SEO n'entrave jamais la SPA. */
    }
  }

  /* Branchement : interception de history.pushState (la SPA ne
   * declenche jamais popstate en interne) et ecoute popstate
   * (retour / avant). Pas d'appel au chargement : le serveur a
   * deja servi les bonnes balises pour l'entree directe. */
  var pushStateOrig = history.pushState;
  history.pushState = function () {
    var r = pushStateOrig.apply(this, arguments);
    appliquer(window.location.pathname || "/");
    return r;
  };
  window.addEventListener("popstate", function () {
    appliquer(window.location.pathname || "/");
  });

  window.CoordSEO = { appliquer: appliquer, routes: ROUTES_SEO };
})();
