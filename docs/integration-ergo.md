# Integration technique d'Ergo dans COORD (voie A : OpenRouter)

Mission M-COORD-API-ERGO-01, phase 2. Suite directe de docs/etude-ergo.md
(voie A retenue par le pilote le 04/12/2026). Ce document decrit le plan de
patch precis, fichier par fichier, pour exposer Amazon Ergo-1.0 comme
moteur COORD via l'entree OpenRouter existante.

## 1. Principe

Ergo NE devient PAS un nouveau fournisseur reseau : c'est un modele de plus
derriere l'agregateur OpenRouter deja branche (M-COORD-API-OPENROUTER-01).
On cree une entree moteur dediee "ergo_codage", sur le meme pattern que
"mistral_codage" / "deepseek_codage" : meme base API que le fournisseur
generique, entree distincte pour la fonction codage, avec son propre
modele, sa propre cle (possiblement la meme) et sa fiche catalogue.

- modele OpenRouter : amazon/ergo-1.0 (a verifier sur /api/v1/models au
  moment du test, l'identifiant exact peut evoluer vers amazon/ergo-1.0:free
  ou une variante cross-region).
- base : https://openrouter.ai/api (l'adaptateur commun ajoute
  /v1/chat/completions et /v1/models, auth Bearer : rien a ecrire).
- pas d'image : Ergo est texte uniquement, aucun impact front hors fiche.

## 2. Patches Go (go/cmd/coord-front/)

### 2.1 moteurs.go

a) Champ de structure moteursConf (apres OpenRouter, avant Together) :

    ErgoCodage fournisseurMoteurConf `json:"ergo_codage"`

b) Entree dans fournisseurs() :

    "ergo_codage": mc.ErgoCodage,

c) Case dans le switch base (a cote de case "openrouter") :

    case "ergo_codage":
        // M-COORD-API-ERGO-01 : modele Amazon Ergo-1.0 servi par
        // l'agregateur OpenRouter (meme base que "openrouter").
        base = "https://openrouter.ai/api"

### 2.2 console.go

a) Ajouter "ergo_codage" a nomsMoteurs (ligne ~398), apres "openrouter".
   La console ping alors automatiquement le serveur (TCP+TLS, sans cle).

b) Case dans baseFournisseur() (~ligne 914), a cote du case "openrouter" :

    case "ergo_codage":
        // M-COORD-API-ERGO-01 : meme base OpenRouter que "openrouter".
        return "https://openrouter.ai/api"

c) Verifier le traitement d'echo du modele (~ligne 539-580, zone
   "deepseek_codage" : l'API renvoie l'echo "deepseek-flash") : OpenRouter
   renvoie en echo le modele demande ("amazon/ergo-1.0"), donc
   l'affichage attendu par modeleAffiche passe sans patch si la conf
   porte modele = "amazon/ergo-1.0". A verifier au test de connexion.

### 2.3 catalogue.go

Fiche i18n 5 langues, pattern des fiche existantes :

    f("ergo_codage", "Amazon Ergo Codage", "openrouter.ai", "codage",
        "codage agentique a bas cout (Ergo-1.0)", ... EN ...,
        ... DE ..., ... ES ..., "... (Ergo-1.0)" ZH)

Type "codage" (pas "generaliste") : c'est le positionnement retenu par
l'etude ; le libelle EN : "agentic coding at low cost (Ergo-1.0)".

## 3. Front

- front/assets/logo-ergo_codage.svg : nouveau logo (marque "Ergo" simple,
  typographie + accent, pas de logo Amazon officiel pour eviter tout
  probleme de marque : on suit la convention des logos stylises deja
  presentes). Le front charge logo-<cle>.svg par convention.
- Aucune cle i18n front nouvelle a priori : les libelles du catalogue sont
  servis par le Go (5 langues dans la fiche). Verifier dans
  front/js/langues/*.js si une cle fournisseurs.* liste les moteurs en dur
  (auquel cas ajouter la meme entree dans les 5 fichiers).

## 4. Configuration (action pilote, hors repo)

Section moteurs de gateway.json :

    "ergo_codage": {
      "activer": false,
      "cle_api": "<cle OpenRouter, possiblement la meme que openrouter>",
      "url_api": "https://openrouter.ai/api",
      "modele": "amazon/ergo-1.0"
    }

Fail-closed : validerMoteurs refuse activer=true sans cle reelle ; la
relecture a chaud prend la modification sans redemarrage. Cout de test :
1 $/M entree, 3 $/M sortie ; un debat-test complet coute quelques centimes.

Rattachement aux niveaux : aucune modification de niveaux obligatoire.
Option d'evaluation : creer un niveau "essai" pointant cadrage/redaction/
critique/revision sur ergo_codage pour un debat document test, puis
retour aux moteurs habituels. Le moteur n'apparait dans la grille que si
la conf l'active.

## 5. Tests et recette

1. go test ./go/cmd/coord-front/ : ajouter ergo_codage aux fixtures des
   tests moteurs (moteurs_test.go : validation, fournisseurs, base).
2. tools/recette.sh complet (9 batteries + i18n + go test) avant fusion.
3. Test de connexion reel : console COORD, bouton test du fournisseur
   (ping sans cle), puis un appel reel plafonne (activer=true,
   1 requete, desactiver). Verifier l'echo du modele et le tarif affiche.
4. Debat document test en binome avec un modele connu (ex. deepseek) pour
   comparer posts, garde Jaccard et citations exactes.

## 6. Estimation et ordre des commits

Ordre propose (un commit par tache, conventions repo) :

1. "ajoute le moteur ergo_codage via openrouter" (moteurs.go, console.go,
   catalogue.go + fixtures de test).
2. "ajoute le logo ergo" (front/assets/logo-ergo_codage.svg, i18n front
   si besoin).
3. recette, puis PR/merge apres relecture.
4. config gateway.json par le pilote, test reel, decision de maintenir.

Risque faible : ajout purement additif, zero changement des moteurs
existants ; si la section n'est pas active, le comportement est identique
a la release precedente (fail-closed deja en place).

## 7. Sources

- Hugging Face : huggingface.co/Amazon-FMR/Ergo
- Amazon : aws.amazon.com/products/ergo, aboutamazon.com/amazon-ergo
- Fiche Bedrock : docs.aws.amazon.com/bedrock/latest/userguide/model-card-amazon-ergo-1-0.html
- OpenRouter : openrouter.ai/amazon/ergo-1.0
- The Register 02/12/2026 : theregister.com


## 8. Parametres specifiques Ergo (complement apres relecture croisee)

Revue croisee avec une analyse externe (Gemini) et la fiche Bedrock AWS.
Trois points s'appliquent reellement a COORD :

1. max_tokens : appelOpenAICompatible envoie "max_tokens": 4096 en dur
   (moteurs.go, corps commun). Ergo recommande >= 8192 car les tokens de
   raisonnement sont debites sur le budget de sortie : a 4096, une reponse
   longue peut sortir tronquee ou vide. Action du patch ergo_codage :
   monter le plafond a 8192 pour CE moteur (parametrage par appel ou case
   dediee), sans toucher aux autres moteurs.

2. reasoning_effort : COORD n'envoie jamais ce parametre (grep : aucun
   envoi dans le code), donc le risque d'erreur 400 signale (refus de
   reasoning_effort="none") ne nous concerne pas. A ne pas introduire.

3. Timeouts : regime.timeout est clampé cadrage 60 s / dialogue 30 s,
   deja configurables (timeout_cadrage/timeout_dialogue dans la section
   moteurs). Ergo tourne a >400 tok/s mais raisonne avant de repondre :
   si le test reel montre des coupures, augmenter timeout_dialogue dans
   gateway.json suffit, sans patch.

Texte uniquement (aucune image dans les payloads COORD), tarifs confirmes
par la fiche Bedrock (1 $/M entree, 3 $/M sortie, sortie max 128K,
profils cross-region us./global.amazon.ergo-1.0). Remarque : sur l'endpoint
Bedrock OpenAI-compatible, l'auth est Bearer AWS_BEARER_TOKEN_BEDROCK,
pas SigV4 (SigV4 concerne l'API InvokeModel classique) ; sans impact voie A.

Garde-fou cout (recommandation pertinente) : ne pas brancher Ergo sur les
taches triviales ; le garder en fonction codage, repli sur un moteur leger
restant gere par niveaux/repli existants.

