# Changelog COORD Rail

## Moteur v1.2.2 - 19/12/2026

Mission M-COORD-RAIL-ALIGN-01 (issue #176). Alignement du prive sur la generation mono-fichier corrigee du public (PR #66/#68 fusionnees).

- Retablissement du moteur fichier unique coord_rail11.py v1.2.2 (correctifs M-COORD-RAIL-FIX-01 : VIA preserve, mark_fin_time des END, cloture REQ sur ANS a la racine de la chaine PATCH, REQ RESUME accepte ; batterie integree 74 tests).
- Suppression du decoupage #172 : coord_rail_grammar.py, tests/ externes, conftest, egg-info retires. Arbitrage du pilote : le decoupage est ecarte.
- Banc d'integration coord-rail x coord-net (M-COORD-RAIL-NET-BANC-01) : banc/banc_rail_net.py (dialogues nominal et mission, reprise locale), tests Go TestBancRail* (transport TCP loopback profil RAIL 0x02, retransmission sans double traitement, falsification refusee, VIA, plafond 5710/5711).
- CI : pas moteur fichier unique (74 tests), pile TCC (23), job banc-rail-net.

## Découpage en grammaire, moteur et tests — mission M-COORD-RAIL-NET-MIN-01 (#172)

Base : `0b8693f` (tête de #171 après correctif A_CORRIGER), branche
`mission/rail-net-min-01`. Comportement métier et payload filaire inchangés
(dictionnaire v1.1, moteur v1.2.1, TCC v0.2, spec v3.9 figés).

- `coord-rail/coord_rail_grammar.py` : grammaire pure (~16,6 Ko) — constantes
  filaires, regex, ErrorCode, en-tête II.10 (CRC inchangé), CBOR LANG_ID,
  Ref/Frame/RejectReport/RailReject/EngineConfig, `parse_turn` (parsing pur
  d'un tour), `nack_intention` (NACK cross-version), `apply_op` (PATCH).
- `coord-rail/coord_rail11.py` : moteur de session (~21,5 Ko) — Session,
  transitions, permissions, anti-rejeu MESSAGE_ID, DataChannel, `mk_session` ;
  réexport de l'API publique (imports existants inchangés).
- `coord-rail/tests/test_coord_rail11.py` : les 68 tests + `first_frame` +
  `codes`, hors du wheel, livrés via le sdist (MANIFEST.in).
- Octets transmis par rôle : grammaire seule ~16,6 Ko (produire/lire une
  trame) ; grammaire + moteur ~38,1 Ko (session complète) — contre 66,8 Ko
  avant découpage.
- Commande de batterie : `PYTHONPATH=coord-rail python3 -m unittest discover -s coord-rail/tests`. Le moteur n'est plus auto-testé en exécution directe.
- Version de distribution 1.4.0 (`py-modules` : coord_rail_grammar,
  coord_rail11).

## Frontière Rail/Net et déplacement de la référence TCC — mission M-COORD-RAIL-NET-ALLEGE-01 (#170)

Base : main `6a23680c3fdc9d086102b9386f39c1e8807b46a8`, branche `mission/rail-net-allege-01`.
Décisions et recettes détaillées : `docs/frontiere-rail-net-170.md`.

- La référence TCC (ex `coord-rail/coord_rail11_stack.py`) vit désormais dans
  `preuves/coord_rail11_stack/` (paquet Python) : même import public
  `coord_rail11_stack`, batterie inchangée (23 tests, vecteurs historiques
  intacts), coord-rail/ devient moteur seul.
- `pyproject.toml` et la commande de construction déplacés à la racine du dépôt
  (`python3 -m build` depuis la racine) : seul layout validé pour un sdist
  auto-suffisant. L installation depuis coord-rail/ disparaît (transition
  documentée). Version de distribution 1.3.0.
- Net Go : `LireTrameTCC` rejette tout profil != LANG (fail-closed, premier
  jalon), ordre des rejets et garanties anti-rejeu documentés (SEQUENCE par sens
  et par session, pas de déduplication MESSAGE_ID en Go).
- Vecteur V2 LANG comparé octet pour octet entre Python et Go ; V1, V1b, V3
  (RAIL) restent en batterie Python.
- Le moteur v1.2.1, le dictionnaire v1.1, la TCC v0.2 et la spécification v3.9
  sont inchangés.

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
