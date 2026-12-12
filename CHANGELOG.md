# Changelog

Suivi des versions du dépôt public `dbouzon/coord-public`. Les numéros de PR sont ceux de ce dépôt.

## clrc6-v1.0 — gel de COORD LANG CLRC/6 (12/12/2026)

Grammaire et schémas JSON figés, vérifiés par non-régression d'empreintes (test M1). Record du gel : [`docs/coord-lang/CLRC6-VERSION.md`](docs/coord-lang/CLRC6-VERSION.md).

- Publication du dossier de gel : `CLRC6-VERSION.md` + rapports P5-P8, octet-identiques à l'archive privée (PR #14).
- CI : toolchain Go 1.27.4 → 1.27.5, corrigeant 6 CVE de la bibliothèque standard détectées par govulncheck (GO-2026-7052/7051/7049/7039/7038/7037) (PR #13).
- Alignement canonique : en-têtes SPDX AGPL-3.0-only (8 fichiers), statut « v1.5 activée » consigné (l'identifiant `PROTOCOL_VERSION_V15` reste inchangé pour compatibilité avec les enregistrements réels), `save_record` v1.1 rendu réellement atomique (PR #12).
- Lot CLRC/6 complet (phases P1 à P9) : langage, moteur Go, vecteurs 72/72, schémas JSON 2020-12 + job CI, rapports de conformité (PR #9 à #11 et fusions de mission).
- Pages « limitations connues » ([`LIMITATIONS.md`](LIMITATIONS.md)) et matrice de conformité A2A ([`docs/CONFORMITE-A2A.md`](docs/CONFORMITE-A2A.md)).
- Corrections d'après la critique externe du 12/12/2026 : nettoyage de déchets JSON en fin de README, bilan de la batterie v1.5 aligné sur l'état activé, réserves du banc BPE explicitées (consigne historique réelle, qualité des réponses non mesurée), formules « premier logiciel » et « zéro paquet perdu » reformulées en termes vérifiables.
- README réécrit sans superlatif (avis externe) : structure objectif / problème / bénéfice attendu / business model / état / tests / reste à faire.

## Avant le dépôt public

- **v1.5 du moteur activée le 25/11/2026** (mission M-COORD-ACTIVATION-01) : batteries 53/53, vecteurs de conformité 25/25.
- v1.0 à v1.4 du moteur Python, moteur de référence Go, Coord Lang v0.7 (`go test -race`), rail A2A, connecteurs OpenAI/Mistral, voûte monétaire fail-closed : historique détaillé dans les rapports du dépôt (`docs/`, `pilot/`).
