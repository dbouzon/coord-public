# Changelog COORD Rail

## Moteur v1.2.2 - 19/12/2026

Ordre du pilote (issue #65, mission M-COORD-RAIL-FIX-01). Revue critique OpenAI,
verification executable Mistral sur le banc VPS. Le dictionnaire filaire reste en v1.1,
la TCC en v0.2, la specification en v3.9.

- VIA preserve : le groupe de l'expression d'intention est desormais capturant,
  Frame.via est renseigne a l'analyse et VIA est reemis a la reserialisation.
- tick() apres END : mark_fin_time() est appele des la proposition END ; plus
  d'AttributeError sur _fin_deadline, la cloture implicite fonctionne.
- ANS #n ferme le REQ vise : open_reqs est purge a l'ANS sur le numero racine
  (y compris apres PATCH, plus d'expiration
  fantome ni de recap() mensonger).
- REQ #n RESUME accepte : RESUME est reconnu en nature comme en libre
  (demande de resume sans corps).
- 4 tests de regression ajoutes (72 tests au total, tous verts).

## Documentation et packaging — non publié

- Ajout du paquet Python autonome et des textes de licence locaux.
- Liens de spécification corrigés et guide anglais complété.
- Moteur v1.2.1, dictionnaire v1.1, TCC v0.2 et spécification v3.9 inchangés.

## Moteur v1.2.1 — 16/12/2026

Ordre du pilote (issue #108, comment 7778474387). Base : main `ea07f89a0ace6813a9f53a38c6b35bf1f1dbc2e0`
(fusion PR #122). Le dictionnaire filaire reste en v1.1, la TCC en v0.2, la spécification en v3.9.

- Reprise après rejet (correctif du correctif v1.2) : le passage en `skipping` après un
  rejet `E_INTENTION` est restreint aux verbes reconnus de l'autre dictionnaire
  (`_MOTS_EXCLUSIFS_V10 | _MOTS_EXCLUSIFS_V11`). Un rejet isolé (`OK merci`,
  `INCONNU PLAN`) n'absorbe plus la trame valide qui suit ; les en-têtes reconnus mais
  mal formés conservent leur traitement (corps ignoré jusqu'au point).
- Références collées : un token invalide en position de référence obligatoire
  (ANS/ADD/PATCH/VOTE, ex. `ANS #12abc`) est rejeté `E_REF` fail-closed avec le token
  consigné. Le texte libre commençant par `#` et un chiffre reste permis là où la
  grammaire l'autorise (REQ/INFO, corps).
- Plafond filaire : commentaire `RAIL_MAX` corrigé — la spécification (II.2, v3.8) fixe
  `RAIL_MAX` à 5 710 octets ; le calcul « 5 760 − 49 = 5 711 » était erroné, la valeur
  normative publiée reste 5 710.
- 5 nouveaux tests de régression ; batteries moteur (68) et filaire (23) au vert,
  vecteurs byte-exact inchangés.


## Moteur v1.2 — 16/12/2026

Mission M-COORD-RAIL-P11-01 (issue #108). Base : main `0f4aee3a51d06c91464bae1972add651ad297775`.
Le dictionnaire filaire reste en v1.1, la TCC en v0.2, la spécification en v3.9 : la v1.2
désigne le moteur seul.

- Rééchappement des lignes à points à la sérialisation (`wire_text`), inverse exact du
  parseur : une ligne de corps `.` ou commençant par `..` est réémise préfixée d'un point
  (II.3). Aller-retour byte-exact garanti.
- Décodage CBOR minimal strict de LANG_ID (II.6) : un entier `0x18` suivi d'une valeur
  hors `0x18..0xFE` (non minimal ou hors registre) est rejeté, fail-closed.
- Reprise après rejet d'une ligne d'intention : le corps de la trame refusée est ignoré
  jusqu'au point de fermeture, le tour continue au délimiteur suivant, sans rejet en
  cascade (E_FORMAT/E_REF consignés une fois par trame).
- Ligne d'intention mal formée (verbe du dictionnaire suivi d'un format invalide, ex.
  `REQ: x`) signalée `E_FORMAT` au lieu de passer en texte libre silencieux.
- Validation PATCH séquentielle v1.1.1 (branche `mission/coord-rail-p11-01`,
  `b96f4065`) confirmée déjà fusionnée dans main et conservée sans modification.
- 4 nouveaux tests (`TestCorrectifs`) ; batteries moteur (63) et filaire (23) au vert,
  vecteurs byte-exact inchangés.

## Moteur v1.1.1 — 15/12/2026

- Validation PATCH séquentielle sur copie de travail dans `_check_patch` + test de
  régression (fusion `347a16a2`).

## Moteur v1.1 — 15/12/2026

- Livraison initiale du module : moteur de référence RAIL v1.1, couche filaire
  `coord_rail11_stack.py` (TCC v0.2), spécification v3.9 « Intégrale ».
