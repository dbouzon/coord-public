# Spec du banc « protocole seul » — v0.1

Mission : M-COORD-SPIKE-PROTOCOLE-01 (issue #190, complément « protocole hors applications »).
Branche : `mission/spike-protocole-01`, base `origin/main` = 058978290fff002c83058a557cf3de1973ab50e6.
Répertoire : `go/internal/spike/protocole/`. Aucun codec ni package de production modifié.

## 1. Objet

Comparer, sur le VPS (1 vCPU / 2 Go), le transport COORD (LANG, RAIL Net, RAIL TCC) à HTTP/JSON direct (net/http + encoding/json, connexions réutilisées) sur les mêmes charges utiles et la même concurrence, applications, Annuaire et Mission hors de la boucle de messages.

## 2. Corrections intégrées (verdict PLAN_ACCEPTE_AVEC_CORRECTIONS)

1. **Échanges complets** : une mesure porte sur un échange complet (requête utile -> réponse utile vérifiée) ; les octets transmis sont comptés **dans les deux sens** (octets filaires envoyés + reçus, câble et encodages inclus). Le débit utile s'exprime en octets utiles vérifiés par seconde ; l'overhead en octets filaires / octets utiles.
2. **Grille de charge** : concurrence 1, 4, 16 et 50 connexions ; charges utiles de 64 o, 512 o, 4 Kio et 32 Kio (bornes basses/hautes consignées ; toute limite de trame rencontrée est documentée, pas contournée).
3. **Répétition et échauffement** : échauffement d'au moins une cellule complète avant mesures ; chaque cellule mesurée 3 fois (R1, R2, R3) ; **les résultats bruts des trois répétitions sont conservés** dans le rapport (pas seulement la médiane).
4. **Isolation de l'établissement** : ouverture/déclaration/clôture chronométrées séparément (S1) ; les rafales S2-S5 ne mesurent que des sessions déjà établies ; aucune consultation Annuaire, aucune transition Mission dans la boucle.

## 3. Fixtures

- **S1** — Établissement mesuré séparément : ouverture de session, déclaration, clôture ; médiane/p95 par opération ; répond à l'arbitrage D4 (ouvertures et hello comptés séparément avant toute politique figée).
- **S2** — Rafale LANG établie (coordlang sur coordnet, codec existant).
- **S3** — Rafale RAIL Net (coordrail, profil Net de cnetv2).
- **S4** — Rafale RAIL TCC (coordrail, profil TCC) + limites de trame et rejets CRC/profil : un rejet est fail-closed, compté, jamais rejoué silencieusement.
- **S5** — Référence HTTP/JSON : mêmes charges utiles (octets identiques encapsulés JSON), même concurrence, keep-alive ; garanties différentes documentées, non comparées terme à terme.
- **S6** — Verdict borné : LANG vs RAIL Net vs RAIL TCC vs HTTP/JSON sur les seules grandeurs communes (débit utile, latence médiane/p95, CPU, mémoire, pertes, doublons, overhead), à concurrence et taille égales ; bornage explicite de ce que le banc ne mesure pas.

## 4. Méthode de mesure commune

Horloge monotone ; latence par échange complet ; médiane et p95 ; CPU via runtime et /proc/self ; heap mesuré après forçage GC ; pertes et doublons détectés par séquence et vérification d'unicité ; fidélité par comparaison octet à octet des charges utiles reçues ; octets filaires comptés par accumulator dans le harnais (et par http.Response pour S5).

Chaque exécution consigne : SHA, grille (profil × concurrence × taille × répétition), durées, débits, overheads, CPU, heap, pertes, doublons, journal -v et code de sortie. Une suite à la fois, aucune fusion, aucun appel payant, aucun secret.

## 5. Livrables

Résultats consignés sur #190, PR de revue sans fusion, SHA livré, rapport Drive 02-Missions-et-decisions, réception indépendante, décision du pilote.
