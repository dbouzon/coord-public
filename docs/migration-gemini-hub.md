# Migration du chemin Gemini vers LLMBridge (M-COORD-HUB-GEM-01, issue #86)

Écart bloquant §11.1 de SPEC-ARCH-HUB-01 v0.6 : le connecteur Gemini réel
appelait le fournisseur en direct. Après cette mission, le connecteur
Gemini parle le contrat coord.llm.v1 (registre T0 : X-Coord-Mission,
Idempotency-Key, max_tokens explicite <= 2000, reasoning_effort transmis
tel quel, récupération du résultat au magasin sur 409
RESULTAT_DISPONIBLE). La recette Go TestGeminiCheminMigreHub prouve le
chemin migré sur bridge.py --factice --registre (0 €).

## Actions pilote (terminal root, hors dépôt)

1. **Clé fournisseur** : déplacer la clé Gemini du connecteur vers le hub :
   - llmbridge : config destinations `gemini/` = { api_base:
     https://generativelanguage.googleapis.com/v1beta, cle_env:
     COORD_CLE_GEMINI } + quotas §13.2 (T2 : 40 appels / 200 000 entrée /
     20 000 sortie / concurrence 1) et plafond agrégé §13.4 (50 / 220 000 /
     30 000 / 5 indéterminés) ;
   - exporter COORD_CLE_GEMINI dans l'environnement du service llmbridge
     (fichier de confiance 0600), puis RETIRER l'ancienne variable du
     connecteur (la clé fournisseur ne doit plus exister côté connecteur).
2. **Connecteur** : config fournisseur Gemini : endpoint =
     http://127.0.0.1:<port llmbridge>/v1/chat/completions, cle_env = le
     JETON CONSOMMATEUR t2 du hub (pas une clé fournisseur),
     jetons_sortie_max_par_tentative = 1000 (le hub exige un plafond
     explicite <= 2000, §13.3).
3. **Egress** : vérifier la restriction (test négatif actif) : depuis
     l'identité du connecteur, une connexion DIRECTE vers
     generativelanguage.googleapis.com doit échouer ; seul le hub sort.
4. **Recette** : une inférence Gemini de bout en bout via le hub, puis
     GET /v1/appels côté registre : appel terminé, usage réel consigné ;
     rapprocher les journaux (§12).
5. Consigner l'acte dans le Drive (02-Missions-et-decisions).

## Vérifications repo (faites)

- bridge.py : reasoning_effort validé (ensemble fermé) et transmis au SDK ;
  destination factice gemini/ en --factice.
- Contrat coord.llm.v1.md + schema JSON : champ facultatif
  reasoning_effort.
- connecteurs/gemini.go : max_tokens explicite, X-Coord-Mission,
  récupération 409 RESULTAT_DISPONIBLE au magasin ; revalidation au
  constructeur.
- agent (T2) : même récupération 409 au magasin (redélivrance bus).
- config.exemple.json : quotas alignés sur §13.2/§13.4.
- Recettes : 60 tests Python OK, connecteurs 100 % OK, agent 16/16 OK.
