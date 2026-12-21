# Patch Coord Lang v4.4 — consigne d'étiquetage compacte (S+E2)

Status : FIGE, 10/12/2026. Verdict OpenAI : PLAN_ACCEPTE (gpt-4o-mini,
via rail llmbridge). Avis Gemini : FAVORABLE_AVEC_RESERVES obtenu sur
l'amendement, verdict final non rendu sur le patch (destination du rail
annonçant model gpt-4o-mini, anomalie consignée ; arbitrage pilote :
proceed sans). Toutes les réserves des deux IA sont intégrées.

## Amendements à la spec v4.3

1. SORTIE (S) : suppression du préfixe de pièce « ETIQ: » ; format
   attendu : <id> : INTEGRE|REJETE|RESERVE - motif court. Parseur
   strictement inchangé (il accepte déjà le format nu ; les deux
   formats restent décodables pendant la transition).
2. ENTREE (E2) : consigne compacte — une ligne de format unique,
   définitions complètes retirées, seule règle opérationnelle
   conservée : « REJETE exige un motif ». Exemple complet en
   documentation (ci-dessous), zéro token consommé.

## Garde-fous (réserves IA intégrées)

- Journal COORD_LANG_DERIVE : nombre de lignes hors format par tour
  (indicateur de dérive mesurable, tolérance conservée).
- A/B réel post-déploiement : 1-2 ateliers réels sous autorisation
  d'appels facturables du pilote.
- Résolution motivée : la « liste de motifs en annexe de consigne »
  (OpenAI) est déclinée — elle réintroduirait le coût supprimé.

## Exemple (documentation, zéro token)

    Objectif du pilote : concevoir le routage des paquets
    Fil de l atelier :
    (fil récent, budget 24 octets)
    Étiquette CHAQUE réponse de ce tour, UNE ligne par IA, format :
    <id> : INTEGRE|REJETE|RESERVE - motif court
    IA attendues : ia-a, ia-b, ia-c
    Aucune autre ligne. REJETE exige un motif.

Sortie attendue :

    ia-a : INTEGRE - proposition pertinente
    ia-b : REJETE - hors sujet
    ia-c : RESERVE - attend clarification du format

## Résultats mesurés (banc BPE v1.2, corpus public, 12 ateliers)

| Tokenizer | Gain entrée moy [IC95] | min | Gain total moy | min |
|---|---|---|---|---|
| o200k_base | 64,5 % [63,5 ; 65,6] | 61,9 % | 57,4 % | 52,7 % |
| cl100k_base | 63,3 % [62,2 ; 64,4] | 60,6 % | 55,7 % | 50,7 % |
| tekken (Mistral) | 62,0 % [60,9 ; 63,0] | 59,0 % | 54,4 % | 49,4 % |

Verdict : PASSE (gain d'entrée minimal 59,0 % >= 30 %). Comparé à
v1.1 : minimum d'entrée 32,7 % -> 59,0 % ; minimum total 22,4 % ->
49,4 %. Le corpus public rejoint le niveau de la production réelle.

## Impact code

- go/cmd/coord-front/debat_atelier.go : consigne compacte, compteur
  de lignes hors format, journal COORD_LANG_DERIVE.
- banc-bpe/mesure_bpe.py : miroir exact (prompt_dialecte,
  sortie_dialecte).
- Parseur, repli prose, journal COORD_LANG_METRICS : inchangés.
