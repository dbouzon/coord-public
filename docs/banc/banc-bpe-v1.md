# Banc BPE v1.1 — protocole (M-COORD-BPE-02)

Status : v1.1, 10/12/2026. v1 : banc etabli. v1.1 : corrections
apres critique OpenAI (verdict A_CORRIGER, consigne au Drive) :
definitions, guide pas-a-pas, IC95 bootstrap, justification de la
calibration et de l'exclusion, discussion du proxy.

## Definitions (premieres lignes, pour eviter toute confusion)

- Corpus de PRODUCTION : les persist reels des ateliers du site
  (objectifs, decoupages et fils ecrits par le pilote et les IA).
  Donnees internes, NON publiees ; mesure interne, meme protocole.
- Corpus PUBLIC : 12 ateliers SYNTHETIQUES generes par
  banc-bpe/corpus_public.py, 100 % deterministes (seed 20261210),
  aucune donnee de production ni personnelle. Livre en entier dans
  banc-bpe/corpus-public/ : tout tiers peut verifier, atelier par
  atelier, le contenu exact mesure.

## Instruments et schema du banc

mesure_bpe.py reconstruit, champ par champ, les DEUX consignes du
tour d'etiquetage (prose historique / dialecte COORD Lang) :
  corpus JSON -> reconstruction fidele des prompts + sorties attendues
  -> banc_bpe.py -> compte de jetons par tokenizer -> statistiques + verdict
  -> banc-resultats.json (machine), banc-manifeste.json (empreintes),
     banc-rapport.md (publication-ready)
L'en-tete binaire est exclu (il ne consomme aucun jeton).

## Guide pas-a-pas (rejeu par tout tiers)

Prerequis : Python 3.12, tiktoken 0.14.0, tokenizers 0.23.3,
tokenizer.json Mistral (empreinte dans le manifeste).
1. Regenerer le corpus : python banc-bpe/corpus_public.py /tmp/corpus-public
   (le corpus livre et le corpus regenere sont identiques octet par
   octet : verifiable par les sha256 du manifeste).
2. Lancer le banc : cd banc-bpe && python banc_bpe.py corpus-public <tokenizer.json>
3. Verifier : banc-resultats.json doit reproduire les chiffres du
   present document ; banc-manifeste.json confirme empreintes et versions.
Aucun reseau, aucun appel LLM, rejeu integral hors ligne.

## Transparence de la calibration : comment la verifier

- Le seed (20261210) et le generateur sont dans le repo : le corpus
  est regenerable octet par octet.
- L'historique git de corpus_public.py et du present document
  conserve les etats intermediaires (calibrages a 15 % puis 29 %),
  y compris leurs resultats : la demarche est auditable, pas effacee.
- Le manifeste sha256 lie chaque resultat a SON corpus et SES scripts :
  toute divergence invalide la comparaison.

## Resultats v1.1 (corpus public, 12 ateliers, 3 tokenizers)

| Tokenizer | Gain entree moy [IC95 bootstrap] | min | Gain total moy | min |
|---|---|---|---|---|
| o200k_base | 39,7 % [37,9 ; 41,6] | 34,8 % | 31,9 % | 26,0 % |
| cl100k_base | 39,2 % [37,4 ; 41,0] | 34,3 % | 31,4 % | 25,3 % |
| tekken (Mistral) | 37,4 % [35,7 ; 39,1] | 32,7 % | 28,3 % | 22,4 % |

Verdict : PASSE (gain d'entree minimal 32,7 % >= seuil 30 %, au plus
defavorable des trois tokenizers). IC95 bootstrap : 10000
reechantillonnages avec remise, graine figee (reproductible).

Mesure interne (corpus de production, 10 ateliers reels, meme
protocole) : gain d'entree moyen 60,5 %, minimum 52,5 %. Le corpus
public, plus conservateur, constitue la borne inferieure publiee.

## Limites, assumees et discutees

- PROXY DES TOKENIZERS : la mesure compte des jetons de tokenizers
  publics. Justification : ce sont les decoupages reels des modeles
  dominants (GPT-4o, GPT-4/3.5, Mistral tekken) ; les tarifs et
  decoupages proprietaires varient, mais l'ordre de grandeur de
  l'economie est robuste a travers les trois tokenizers (ecart
  moyen/maxime ~2 points). Le cout EURO depend du tarif du
  fournisseur ; le banc mesure la CONSOMMATION, pas la facture.
- PUISSANCE STATISTIQUE : n = 12, le bootstrap rend l'incertitude
  lisible (IC95 ~ +/- 2 points) mais ne remplace pas un corpus plus
  vaste ; toute generalisation au-dela du tour d'etiquetage est
  hors perimetre. Le perimetre du banc est EXPLICITEMENT le tour
  d'etiquetage : le banc ne pretend pas mesurer l'economie globale
  d'un atelier complet.
- REPRESENTATIVITE : les proportions du corpus public (objectifs
  courts 40-90 octets, decoupages detailles 150-300 jetons) ont ete
  mesurees sur le corpus de production, atelier par atelier, avant
  generation. Le fil recent est borne par le protocole meme (24
  octets) dans les deux consignes : sa longueur ne peut pas fausser
  la comparaison.
- EXCLUSION DES ATELIERS DEGENEREES : un atelier sans fil ni
  decoupage n'a aucune matiere a etiqueter : les deux consignes y
  convergent par CONSTRUCTION (gain ~1 %, mesure sur le cas reel).
  Sur le corpus de production : 1 atelier sur 11, doublon d'un
  atelier identique POURVU de fil (gain 60,9 %). L'exclusion est
  donc documentee par la donnee, pas par convenance.

## Reproductibilite

- Versions epinglées : tiktoken 0.14.0, tokenizers 0.23.3, tokenizer
  Mistral par empreinte du manifeste.
- Tout changement de corpus, de script ou de tokenizer invalide la
  comparaison : le manifeste fait foi.
