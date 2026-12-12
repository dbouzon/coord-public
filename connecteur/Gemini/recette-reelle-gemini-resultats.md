# Recette réelle Gemini — RÉSULTATS (J2, exécutée)

Copyright © 2026 Denis Bouzon — ORCID : https://orcid.org/0009-0007-8894-8902 — SPDX : AGPL-3.0.

Exécutée le **02/12/2026** sur le VPS coord.anhydra.fr, sur **autorisation écrite du pilote** (chat Vibe, « ok, 1 & 2 », la demande citant la réactivation + la qualification J2). Procédure : `recette-reelle-gemini.md` (M-COORD-LLM-02, réserve unique du plan v2). La qualification passe par le **rail HTTP/JSON coord.llm.v1** (llmbridge, mission M-COORD-LLMBRIDGE-01 + pont M-COORD-BRIDGES-01 J1/J2), premier flux réel bus ⇄ Gemini.

## Environnement

- Rail : llmbridge (`bridge.py`/`backend.py` du repo, copiés dans `/srv/coord/private/llmbridge-app`), service systemd `coord-llmbridge.service`, loopback 127.0.0.1:8788, jeton Bearer `COORD_BRIDGE_JETON` (fichier 0600, hors repo), destinations FERMÉES : `gemini/` uniquement.
- Backend : LiteLLM 1.111.0 (venv dédié), `num_retries: 0`, timeout 60 s.
- Clé : `COORD_CLE_GEMINI` (production, format AQ.), jamais dans le repo ni les journaux.
- Modèle exact : `gemini-3.5-flash-lite` (préfixe SDK `gemini/`).

## Tests négatifs (0 €)

| Test | Attendu | Obtenu |
| --- | --- | --- |
| Jeton Bearer invalide | 401 JETON_INVALIDE | **401** |
| Modèle hors liste fermée (`openai/gpt-4o-mini`) | 400 DESTINATION_REFUSEE | **400 DESTINATION_REFUSEE** |

## Test réel via le rail (requête fixe empreintée)

Corps (sha256 `e19ffcecefc7aa9bf0a692a213f21d389b9b335d1df63a30aa7840387cfe7962`) :

`{"model":"gemini/gemini-3.5-flash-lite","max_tokens":300,"messages":[{"role":"user","content":"Reponds exactement: PONG RAIL COORD"}]}`

Réponse : `"content": "PONG RAIL COORD"`, **finish_reason "stop"** (a ✔), **echo model `gemini-3.5-flash-lite` = identité exacte demandée** (b ✔), usage **10 entrée / 5 sortie** cohérent (c ✔), coût < 1 centime (d ✔, plafond micro autorisé par le pilote).

## Test réel via le pont moteur (coord-pont, J1)

`coord-pont -mission j2-gemini-qualif-20261202 -fournisseur gemini -modele gemini/gemini-3.5-flash-lite` → **« PONG PONT COORD »**. Journal de session isolé `~/.pont/j2-gemini-qualif-20261202/` (mission-id seul, aucune clé).

## Écart documenté (non bloquant)

L'echo `model` du rail renvoie l'identité **sans le préfixe SDK** (`gemini-3.5-flash-lite`) alors que le modèle demandé au rail est `gemini/gemini-3.5-flash-lite` (préfixe exigé par LiteLLM, D2). Le contrôle MODELE_DIVERGENT côté moteur doit donc comparer l'identité exacte **préfixe retiré**. À l'identique de la décision D2 mistral (M-COORD-MISTRAL-VPS-01) : la réponse du fournisseur est transmise telle quelle, jamais falsifiée.

## Statut

**J2 Gemini : REUSSIE.** Registre mis à jour (`rail_modele` figé, `qualifie_reel: true`). Restent au pilote : fusion de la branche `fix/j2-gemini-rail-20261202`, réception OpenAI éventuelle, GO/NO-GO tool_calls (spec J1 §5.1, pass-through via le rail) pour Gemini si usage tools réel envisagé.
