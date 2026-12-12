# Recette réelle d'extension du rail coord.llm.v1 — RÉSULTATS (M-COORD-RAIL-EXT-01, exécutée)

Copyright © 2026 Denis Bouzon — ORCID : https://orcid.org/0009-0007-8894-8902 — SPDX : AGPL-3.0.

Exécutée le **02/12/2026** sur le VPS coord.anhydra.fr, sur **GO écrit du pilote** (chat Vibe, « Yes » à
l'étape « registre de qualification du rail étendu aux autres fournisseurs »). Objectif : étendre les
destinations du rail et acquérir la qualification réelle de transport pour chaque fournisseur, sur le
modèle de la recette J2 Gemini (connecteur/Gemini/recette-reelle-gemini-resultats.md).

## Environnement

- Rail : llmbridge, service systemd `coord-llmbridge.service`, loopback 127.0.0.1:8788, jeton Bearer
  `COORD_BRIDGE_JETON` (fichier 0600, hors repo). Backend LiteLLM 1.111.0, `num_retries: 0`, délai 60 s.
- Destinations AVANT : `gemini/` + `gemini-3.5-flash-lite` uniquement.
- Destinations APRÈS : + `openai/`, `mistral/`, `anthropic/`, `deepseek/` (liste fermée étendue).
- Backups prod horodatés : `llmbridge.json.avant-extension-registre-20261202`,
  `llmbridge.env.avant-extension-registre-20261202`. Clés copiées serveur→serveur depuis
  `gateway.json`, jamais affichées, jamais dans le repo ni les journaux.
- Aucun secret dans ce document ; les coûts sont < 1 centime par appel (plafond micro).

## Tests négatifs (0 €)

| Test | Attendu | Obtenu |
| --- | --- | --- |
| POST sans jeton Bearer | 401 JETON_INVALIDE | **401** |
| Modèle hors liste fermée (`inconnu/zzz`) | 400 DESTINATION_REFUSEE | **400 DESTINATION_REFUSEE** |
| GET /v1/models | liste fermée des destinations | **7 destinations servies** |

## Tests réels via le rail (requête fixe « Reponds exactement: PONG RAIL COORD », max_tokens 300)

| Destination | Écho model | Texte | finish | Jetons (entrée/sortie) | Verdict |
| --- | --- | --- | --- | --- | --- |
| `openai/gpt-4o-mini` | `gpt-4o-mini-2024-07-18` | « PONG RAIL COORD » | stop | 18/6 | **REUSSIE** (écart : alias daté) |
| `mistral/mistral-small-latest` | `mistral-small-latest` | PONG en markdown bavard | stop | 26/121 | **REUSSIE** (écart : non-verbatim) |
| `anthropic/claude-haiku-5-5` | `claude-haiku-5-5` | « PONG RAIL COORD » | stop | 26/12 | **REUSSIE** (exacte) |
| `deepseek/deepseek-flash` | `deepseek-flash` | « PONG RAIL COORD » | stop | 41/62 | **REUSSIE** (exacte) |

## Écarts documentés (non bloquants, même doctrine que D2/D3)

1. **OpenAI, écho alias daté** : l'identité demandée `gpt-4o-mini` renvoie l'écho `gpt-4o-mini-2024-07-18`
   (snapshot daté d'OpenAI). Le contrôle MODELE_DIVERGENT côté moteur doit tolérer l'alias daté de la
   même famille. La réponse du fournisseur est transmise telle quelle, jamais falsifiée.
2. **Mistral, sortie non-verbatim** : la consigne courte n'est pas recopiée à la lettre (markdown +
   commentaire). Le transport est sain (identité exacte, finish stop) ; le moteur ne doit PAS supposer
   un écho exact de Mistral sur consigne courte. Profil stop-only (D2) inchangé.
3. **DeepSeek, jetons de sortie élevés** : 62 jetons comptés pour une réponse courte (jetons de
   raisonnement facturés côté sortie) ; cohérent avec la grille deepseek-flash, sans impact transport.

## Décisions du registre (go/internal/pont/registre-fournisseurs.json)

- `anthropic` : `qualifie_reel: true`, `rail_modele: anthropic/claude-haiku-5-5` (identité testée ; la
  valeur déclarée initiale `claude-sonnet-4-5` n'a jamais été testée). La recette mission complète
  (critique de plan + réception, pilot/connecteurs/recette-anthropic-reelle.md) reste NON_EXÉCUTÉE :
  cette qualification couvre le TRANSPORT rail uniquement.
- `deepseek` : **nouvelle entrée**, `qualifie_reel: true`, `rail_modele: deepseek/deepseek-flash`.
- `openai`, `mistral` : ré-verifiés sur le rail déployé le 02/12, écarts notés dans le registre.
- `gemini` : inchangé (J2, qualifié le 02/12 au matin).

## Restent au pilote

- GO/NO-GO tool_calls (pass-through) via le rail, par fournisseur, avant tout usage tools réel
  (spec J1 §5.1).
- Recette mission complète Anthropic (critique de plan + réception + ACK) si usage binaire envisagé.
- Extension du registre aux autres connecteurs (zai, moonshot, groq, meta, xai…) sur le même modèle.
