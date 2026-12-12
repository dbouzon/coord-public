# SPEC ERGO-01 — Integration d'Amazon Ergo-1.0 comme moteur COORD

Mission : M-COORD-API-ERGO-01 (implementation). Version v0.4 figee (04/12/2026),
validee par le pilote. Source de reference : SPEC-ERGO-01-v0.4-figee.md dans le
dossier Drive coord/01-Specifications. Remplace la v0.3 candidate (relecture
croisee Vibe) : langues i18n corrigees (ES/ZH, pas DE/IT), gardes de cout/tokens
differees (mission-test bornee par le plafond d'appels existant), timeouts par
moteur explicitement un ajout de schema.

Resume des decisions D1-D11 :

- D1 : entree moteur ergo_codage, pas de nouveau fournisseur reseau (pattern
  mistral_codage/deepseek_codage).
- D2 : base https://openrouter.ai/api (adaptateur commun : /v1/chat/completions,
  Bearer).
- D3 : modele amazon/ergo-1.0 (a valider par appel reel).
- D4 : max_tokens configurable par moteur ; defaut Ergo 8192 (raisonnement debite
  sur le budget de sortie) ; montee par paliers apres revue humaine uniquement.
- D5 : fiche catalogue type codage.
- D6 : ne jamais envoyer reasoning_effort ("none" = erreur 400).
- D7 : timeouts configurables par moteur (timeout_cadrage_s/timeout_dialogue_s,
  defaut Ergo 120/90) ; autres moteurs inchanges (60/30 clamps).
- D8 : pas de reproductibilite de routage garantie ; consigner le provider
  retourne par appel.
- D9 : cle OpenRouter partagee avec l'entree openrouter (valeur repetee dans la
  section ergo_codage de gateway.json) ; fail-closed inchange.
- D10 : gardes de cout/tokens par mission DIFFEREES (mission dediee ulterieure) ;
  la mission-test est bornee par le plafond d'appels (50 appels, ~1,23 $ max
  theorique).
- D11 : jamais injecter le raisonnement separe dans les posts ; content vide +
  reasoning seul = echec vide, aucun post ; finish_reason length = signal de
  revue, aucune montee automatique du plafond.

Modifications :

- moteurs.go : champ ErgoCodage dans moteursConf, entree fournisseurs(), case
  base openrouter dans appelMoteur, champs optionnels MaxTokens /
  TimeoutCadrageS / TimeoutDialogueS dans fournisseurMoteurConf, plafond par
  appel transmis a l'adaptateur commun (defaut 4096 inchange).
- console.go : ergo_codage dans nomsMoteurs (test reseau sans cle), case
  baseFournisseur, verification echo du modele au test.
- catalogue.go : fiche i18n 5 langues (fr/en/de/es/zh), type codage :
  FR codage agentique, raisonnement long (Ergo-1.0)
  EN agentic coding, long reasoning (Ergo-1.0)
  DE agentives Codieren, langes Reasoning (Ergo-1.0)
  ES codificacion agentica, razonamiento largo (Ergo-1.0)
  ZH 智能体编码，长推理（Ergo-1.0）
- front/assets/logo-ergo_codage.svg : marque Ergo stylisee, pas de logo
  officiel Amazon. Aucune liste de moteurs en dur dans front/js/langues
  (verifie le 04/12).
- Configuration pilote (gateway.json, hors repo) :

  "ergo_codage": {
    "activer": false,
    "cle_api": "<meme cle OpenRouter que la section openrouter>",
    "url_api": "https://openrouter.ai/api",
    "modele": "amazon/ergo-1.0",
    "max_tokens": 8192,
    "timeout_cadrage_s": 120,
    "timeout_dialogue_s": 90
  }

Validation : fixtures go test (reponse valide, contenu vide, finish_reason
length, moteur desactive refuse sans requete facturable, moteurs existants
inchanges), tools/recette.sh complet, recette reelle bornee (test reseau sans
cle, appel court active/desactive, metriques par appel), comparaison a moteur
temoin, decision pilote.

Commits : 1) ajoute le moteur ergo_codage via openrouter ; 2) ajoute le logo
ergo. Fusion apres recette et relecture.

Sources : huggingface.co/Amazon-FMR/Ergo ; aws.amazon.com/products/ergo ;
aboutamazon.com/amazon-ergo ; fiche Bedrock model-card-amazon-ergo-1-0.html
(1 $/M entree, 3 $/M sortie, sortie max 128K, profils cross-region, verifies
04/12/2026) ; openrouter.ai/amazon/ergo-1.0 (tarifs a relever a la date de la
recette).

