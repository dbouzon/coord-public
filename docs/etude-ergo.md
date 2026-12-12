# Étude : Amazon Ergo et son intégration dans COORD

Mission M-COORD-API-ERGO-01 (étude) — pilote Denis Bouzon/Lamalice, 04/12/2026.
Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

## 1. Identification

Amazon Ergo-1.0 est le premier modèle open-weights d'Amazon (Frontier Model
Research), publié le 01/12/2026. C'est un MoE de 1 100 Md de paramètres
totaux, 55 Md actifs par token, fenêtre de contexte de 1 M tokens, entrée
sortie texte uniquement (pas d'images). Positionnement : génie logiciel
agentic et charges professionnelles longues. Annoncé comme l'un des modèles
les plus rapides et les moins chers de sa catégorie : > 400 tokens/s en
sortie sur Bedrock.

Points d'entrée officiels (correction : le dépôt HF est sous l'organisation
Amazon-FMR, pas « amazon ») :

- Poids : https://huggingface.co/Amazon-FMR/Ergo (MXFP4, ~626 Go),
  Amazon-FMR/Ergo-bf16, Amazon-FMR/Ergo-mxfp8
- API managée : AWS Bedrock (fiche modèle Ergo-1.0), aussi exposé par
  OpenRouter (amazon/ergo-1.0)
- Annonce : https://www.aboutamazon.com/amazon-ergo

## 2. Business model

Modèle « open weights pour capter la valeur sur l'hébergement » :

1. Les poids sont gratuits et réutilisables : licence Amazon Ergo
   Open-Weights, usage commercial autorisé (exécution, quantification,
   fine-tuning, revente intégrée dans un produit), en dehors d'AWS.
   Seule limite notable : un fournisseur MaaS qui revend l'accès au modèle
   via API et dépasse 20 M$ de revenu brut sur 12 mois doit signer un
   accord séparé avec Amazon (verrou anti-concurrence frontale sur la
   revente massive).
2. La monétisation est sur AWS : facturation au token via Bedrock
   (Standard, Flex et Batch au même tarif), fine-tuning/hébergement via
   SageMaker AI, prompt caching à 0,03 $/M tokens en entrée.
3. Différenciation opérationnelle : Zero Data Retention + Zero Operator
   Access (Nitro), argument souveraineté pour les entreprises ; intégrations
   natives dans les outils de code (Claude Code via proxy LiteLLM, Codex CLI,
   OpenCode, Kiro) pour occuper le créneau agentique.
4. Stratégie : Amazon ne chasse pas la couronne de capacité (Artificial
   Analysis le note 38 contre 47 pour Kimi K3.1 Pro) mais le rapport
   vitesse/coût : +50 % plus rapide et -10 % de coût par tâche que Kimi
   K3.1 Pro sur ses benchmarks internes, 3,5x plus rapide et 10x moins
   cher qu'Opus 5.5 (chiffres AWS, à lire avec prudence : les bases de
   comparaison ne sont pas publiées intégralement).

Tarifs Bedrock (décembre 2026) : 1 $/M tokens en entrée, 3 $/M en sortie,
0,03 $/M pour l'entrée en cache. Benchmarks : 74,2 % DeepSWE, 31,5 %
FrontierSWE v2, 46,2 % Terminal-Bench 4.0, 65,4 % FMR-Bench AI SWE.

## 3. APIs disponibles (ce qui compte pour COORD)

Bedrock expose pour Ergo quatre surfaces : Converse, InvokeModel, Responses,
et surtout Chat Completions compatible OpenAI :

- Point de terminaison : https://bedrock-runtime.<region>.amazonaws.com/openai/v1
- Authentification : Bearer avec une Bedrock API key (variable
  AWS_BEARER_TOKEN_BEDROCK) — pas de signature SigV4 pour ce chemin
- Identifiants de modèle : profil d'inférence cross-région uniquement,
  global.amazon.ergo-1.0 ou us.amazon.ergo-1.0 (l'inférence intra-région
  n'est PAS supportée)
- Limite de sortie recommandée : >= 8 192 tokens
- OpenRouter propose amazon/ergo-1.0 au même tarif catalogue, API
  OpenAI-compatible standard.

## 4. Intégration dans COORD

L'Engine de COORD raisonne en fournisseurs OpenAI-compatibles
(go/cmd/coord-front/moteurs.go : appelOpenAICompatible ajoute
/v1/chat/completions, auth Bearer) avec une configuration par entrée
{ activer, cle_api, url_api, modele } et une typologie métier
(raisonnement / codage / généraliste). Trois voies :

### Voie A — via OpenRouter (recommandée pour démarrer)
Le fournisseur openrouter existe DÉJÀ dans l'Engine. Il suffit de déclarer
une entrée ergo pointant sur OpenRouter avec le modèle amazon/ergo-1.0.
Coût nul en développement, une seule clé à gérer, tarif identique au
catalogue Bedrock. Idéal pour évaluer le modèle dans les débats COORD avant
d'investir dans un compte AWS.

### Voie B — direct Bedrock (recommandée à terme)
Nouvelle entrée fournisseur « amazon » : base
https://bedrock-runtime.us-east-1.amazonaws.com/openai (l'adaptateur commun
ajoute /v1/chat/completions), clé = Bedrock API key, modèle par défaut
global.amazon.ergo-1.0. Différences à traiter :
- l'authentification Bearer (et non SigV4) sur le chemin /openai/v1 est
  conforme à notre adaptateur commun ;
- forcer max_tokens >= 8192 ;
- la fiche « dispo » du test de connexion utilise GET /models : à vérifier
  sur ce chemin (testReel passe déjà par Chat Completions).

### Voie C — auto-hébergement (écartée)
Poids MXFP4 ~626 Go, multi-GPU obligatoire : hors de portée du VPS, aucune
valeur ajoutée pour COORD aujourd'hui.

### Positionnement métier dans COORD
Ergo est un modèle de CODAGE et de workflows agentiques, texte uniquement,
noté sous les meilleurs raisonneurs en capability générale. Proposition :
- fonction codage : candidat direct, à prix d'entrée très bas
  (1 $/M en entrée) ;
- fonction raisonnement (débats de document) : à évaluer en mission-test
  avant exposition aux pilotes — la garde anti-boucle Jaccard et l'exigence
  de citations exactes de la source sont exigeantes pour un modèle orienté
  code ; le contexte 1 M tokens est en revanche un atout (le plafond source
  de 12 Ko de COORD est très en deçà).
- Page tarifs : entrée à ajouter (1 $/M entrée, 3 $/M sortie, 0,03 $/M cache).

### Plan de mission proposé (M-COORD-API-ERGO-01, implémentation)
1. Entrée fournisseur « ergo » (voie A OpenRouter pour l'évaluation).
2. Logo, i18n (5 langues), grille de tarifs.
3. Test de connexion réel puis mission-test de débat document avec Ergo
   en binôme avec un raisonneur (ex. Mistral).
4. Décision pilote : exposition sur la page création ou retrait.

## 5. Sources

- https://huggingface.co/Amazon-FMR/Ergo — fiche modèle et licence
- https://aws.amazon.com/products/ergo/ — produit et FAQ licence
- https://www.aboutamazon.com/amazon-ergo — annonce
- https://docs.aws.amazon.com/bedrock/latest/userguide/model-card-amazon-ergo-1-0.html — fiche Bedrock (tarifs, APIs, ZDR)
- https://www.theregister.com/ai-and-ml/2026/12/02/amazon-is-back-in-the-llm-race-with-open-weights-ergo/5313855 — analyse indépendante
- https://flaviocopes.com/amazon-ergo/ — configuration OpenAI-compatible et LiteLLM
- https://www.datastudios.org/post/amazon-ergo-bedrock-pricing-1-input-3-output-open-weights — analyse tarifaire
