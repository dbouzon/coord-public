# Rapport du banc-bpe v1.0

**Verdict : PASSE** (seuil 30.0 % au plus defavorable, 12 ateliers, 3 tokenizers).

## Methode

Comparaison, tour d'etiquetage par tour d'etiquetage, de la consigne PROSE historique et de la consigne DIALECTE COORD Lang, reconstruites fidelement (memees libelles, meme fil recent, memes listes d'IA) par mesure_bpe.py. L'en-tete binaire est exclu (ne consomme aucun jeton). Gain d'entree = consigne ; gain total = consigne + sortie attendue. Verdict sur le gain d'entree MINIMAL du tokenizer le plus defavorable.

## Resultats

| Tokenizer | Gain entree (moy [IC95] / min / max) | Gain total (moy / min / max) | Mediane entree | Ecart-type |
|---|---|---|---|---|
| o200k_base (GPT-4o) | 64.5 [63.5 ; 65.6] / 61.9 / 68.4 % | 57.4 / 52.7 / 60.5 % | 64.6 % | 1.9 |
| cl100k_base (GPT-4/3.5) | 63.3 [62.2 ; 64.4] / 60.6 / 67.4 % | 55.7 / 50.7 / 59.1 % | 63.4 % | 1.9 |
| tekken (Mistral) | 62.0 [60.9 ; 63.0] / 59.0 / 65.1 % | 54.4 / 49.4 / 58.0 % | 62.3 % | 1.8 |

## Limites

- La mesure compte des jetons de tokenizers publics (proxy du cout reel ; les tarifs et decoupages proprietaires varient).
- Le corpus public est synthetique mais deterministe (seed fige) ; la mesure sur corpus de production reste interne, meme protocole, et concorde.
- Le gain depend de la longueur du fil ; les ateliers degenerees (fil et decoupage vides) sont exclus du verdict par construction (les deux consignes y convergent).

## Reproductibilite

- Corpus : 12 fichiers, empreintes sha256 dans banc-manifeste.json.
- tiktoken 0.14.0, tokenizers 0.23.3.
- Aucun reseau, aucun LLM : rejeu hors ligne integral.
