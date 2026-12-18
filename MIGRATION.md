# Migration des chemins de modules (M-COORD-PUBLIC-RENOMMAGE-01)

Le dépôt public adopte des répertoires racine sans suffixe de version : une seule
version en vie par module, anciennes éditions sous `archive/`.

## Correspondance des chemins

| Ancien chemin | Nouveau chemin |
| --- | --- |
| `coord-lang/v0.7/` | `coord-lang/` |
| `coord-lang/v0.5.5`, `coord-lang/v0.6` | `coord-lang/archive/` |
| `coord-commun-v0.3/` | `coord-commun/` |
| `coord-connect-v0.6/` | `coord-connect/` (moteur à la racine, `sdk/` inchangé) |
| `coord-connect/v0.5` | `coord-connect/archive/v0.5` |

## Identités de modules Go

| Module | Avant | Après |
| --- | --- | --- |
| Coord Lang | `github.com/dbouzon/coord-public/coord-lang/v0.7` | `github.com/dbouzon/coord-public/coord-lang` |
| Coord Commun | `github.com/dbouzon/coord-public/coord-commun-v0.3` | `github.com/dbouzon/coord-public/coord-commun` |
| Coord Connect | `github.com/dbouzon/coord-public/coord-connect-v0.6` | `github.com/dbouzon/coord-public/coord-connect` |
| Coord Connect SDK | `github.com/dbouzon/coord-public/coord-connect/sdk` | inchangé |

## Pour les consommateurs

- Les imports Go doivent être réécrits vers les nouveaux chemins de module ci-dessus.
- Les tags historiques (`coord-lang/v0.7.*`, `coord-commun-v0.3/v0.3.1`,
  `coord-connect-v0.6/v0.6.6`, `coord-a2a/v1.1.1`) ne sont PAS réécrits : les
  anciens chemins restent résolus sur leurs commits d'origine via le proxy Go.
- Pour travailler hors réseau dans ce dépôt, les `replace` relatifs pointent
  désormais vers les nouveaux répertoires (`../coord-commun`, `../coord-connect`).
- Les archives de preuve et les moteurs Python (`coord06*.py`) ne sont pas
  concernés : octets et empreintes inchangés.

Spécification : SPEC-COORD-PUBLIC-RENOMMAGE-01 v0.2 (critique OpenAI PLAN_ACCEPTE).
Issue : #61.
