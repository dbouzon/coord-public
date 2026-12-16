# Changelog COORD Rail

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
