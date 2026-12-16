# Changelog COORD Rail

## Moteur v1.2.1 — 16/12/2026

Le dictionnaire filaire reste en v1.1, la TCC en v0.2, la spécification en v3.9 : la
v1.2.1 désigne le moteur seul.

- Reprise après rejet : le passage en `skipping` après un rejet `E_INTENTION` est
  restreint aux verbes reconnus de l'autre dictionnaire. Un rejet isolé (ex. une ligne
  de texte libre à verbe inconnu) n'absorbe plus la trame valide qui suit ; les en-têtes
  reconnus mais mal formés conservent leur traitement (corps ignoré jusqu'au point).
- Références collées : un token invalide en position de référence obligatoire
  (ANS/ADD/PATCH/VOTE, ex. `ANS #12abc`) est rejeté `E_REF` fail-closed, token consigné.
  Le texte libre commençant par `#` et un chiffre reste permis là où la grammaire
  l'autorise (REQ/INFO, corps).
- Plafond filaire : commentaire `RAIL_MAX` corrigé — la spécification (II.2, v3.8) fixe
  `RAIL_MAX` à 5 710 octets ; le calcul « 5 760 − 49 = 5 711 » était erroné, la valeur
  normative reste 5 710.
- 5 nouveaux tests de régression ; batteries moteur (68) et filaire (23) au vert,
  vecteurs byte-exact inchangés.


## Moteur v1.2 — 16/12/2026

Le dictionnaire filaire reste en v1.1, la TCC en v0.2, la spécification en v3.9 : la v1.2
désigne le moteur seul.

- Rééchappement des lignes à points à la sérialisation (`wire_text`), inverse exact du
  parseur : une ligne de corps `.` ou commençant par `..` est réémise préfixée d'un point
  (II.3). Aller-retour byte-exact garanti.
- Décodage CBOR minimal strict de LANG_ID (II.6) : un entier `0x18` suivi d'une valeur
  hors `0x18..0xFE` (non minimal ou hors registre) est rejeté, fail-closed.
- Reprise après rejet d'une ligne d'intention : le corps de la trame refusée est ignoré
  jusqu'au point de fermeture, le tour continue au délimiteur suivant, sans rejet en
  cascade (E_FORMAT/E_REF/E_INTENTION consignés une fois par trame).
- Ligne d'intention mal formée (verbe du dictionnaire suivi d'un format invalide, ex.
  `REQ: x`) signalée `E_FORMAT` au lieu de passer en texte libre silencieux.
- Validation PATCH séquentielle v1.1.1 conservée.
- 4 nouveaux tests (`TestCorrectifs`) ; batteries moteur (63) et filaire (23) au vert,
  vecteurs byte-exact inchangés.

## Moteur v1.1.1 — 15/12/2026

- Validation PATCH séquentielle sur copie de travail dans `_check_patch` + test de
  régression.

## Moteur v1.1 — 15/12/2026

- Livraison initiale du module : moteur de référence RAIL v1.1, couche filaire
  `coord_rail11_stack.py` (TCC v0.2), spécification v3.9 « Intégrale ».
