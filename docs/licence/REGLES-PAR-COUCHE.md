# Règles par couche

Propositions à valider par le juriste avant toute activation.

| Couche | Proposition | Condition |
|---|---|---|
| Prose des spécifications Lang, Net, profils | CC-BY-4.0 | attribution, modifications signalées, périmètre explicite |
| Schémas, vecteurs, suite de conformité | Apache-2.0 | distinguer code, données et extraits normatifs |
| SDK, clients, connecteurs indépendants | Apache-2.0 | audit des droits et dépendances, y compris code importé |
| Serveur Core et Commun identifiés par le pilote | AGPL-3.0-only avec option commerciale distincte | titularité suffisante et périmètre documenté |
| Front | client autonome Apache envisageable | séparer bibliothèques, serveur, visuels et marques |
| Bibliothèques tierces | licence d'origine | conserver notices et obligations |

CC BY 4.0 n'accorde pas de droits de brevet ou de marque. L'engagement séparé envisagé doit identifier le titulaire, les revendications couvertes, la version de la spécification, les bénéficiaires, la portée et les conditions de terminaison. Éviter de conditionner l'accès au protocole à une certification payante. Examiner une portée couvrant également les implémentations de bonne foi en cours de conformité.

## Frontière AGPL

Un échange HTTP/JSON entre programmes indépendants peut soutenir une analyse de séparation. Il n'existe pas de garantie automatique liée au seul transport réseau. Examiner les imports, l'édition de liens, le partage de structures internes, la distribution et l'indépendance fonctionnelle. Une modification du programme AGPL accessible à distance soulève les obligations de la section 13 envers ses utilisateurs. Les obligations de distribution doivent aussi être examinées. Un client indépendant parlant au serveur ne devient pas automatiquement AGPL. Faire valider les cas réels par le juriste.

Utiliser les identifiants SPDX exacts après décision, notamment AGPL-3.0-only, Apache-2.0 et CC-BY-4.0. Ne pas remplacer les notices tiers. Pour une double licence véritablement offerte, examiner l'expression SPDX avec le juriste, sans inventer d'identifiant pour le contrat commercial. Maintenir les obligations NOTICE de chaque distribution.
