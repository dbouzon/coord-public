<!-- Copyright © 2026 Denis Bouzon
ORCID: https://orcid.org/0009-0007-8894-8902
SPDX-License-Identifier: AGPL-3.0
-->

# COORD — Rapport de stress et de comparaison HTTP/JSON/TCP

**Périmètre** · Coord Lang C Python (#213) et Coord Rail sur Coord Net/TCC (#208). Rapport de synthèse des mesures déjà enregistrées sur VPS. Les bancs n’ont pas été relancés pour ce rapport. Les résultats décrivent les prototypes et leurs conditions de mesure.

## 1. Résumé pour le pilote

- **Rail natif sur Net/TCC** atteint 2 186 conversations/s contre 763 pour HTTP/JSON/TCP à 5 710 octets, un travailleur, sur le banc de conversation Rail. Le rapport est de **2,87×**.
- **Lang C sur Net/TCC**, lot de 8 messages de 5 710 octets, atteint 1 526 messages/s contre 1 178 sur le témoin HTTP du cycle Lang, soit **+30 %**. Le résultat varie avec le lot et la taille.
- Au plafond unitaire mesuré de Lang C, 65 133 octets, les deux témoins sont proches, 278 contre 270 messages/s. À forte concurrence et grande taille, le banc relève aussi des remises incertaines.
- Les deux mesures ne portent pas sur la même opération. Elles ne démontrent pas un avantage universel de COORD sur HTTP, ni une capacité réseau de production.

## 2. Versions et preuves

| Élément | Référence | Portée |
|---|---|---|
| Lang C | [PR #213], tête qualifiée `063ab113f0bf992430d691782611998d7f4f3da5` | [Rapport #212], [mesures brutes] |
| Rail et comparaisons | [PR #208], tête `79c414962e70cf44eb692229dbbf20514131ce45` | [Rapport #207], [grille Rail] |
| Lang C au plafond | Commit de qualification `3e6f841` | [Rapport #207], [grille dérivée] |
| Duel Lang indépendant de COORD côté HTTP | [Données du duel] | [Calcul et périmètre] |

La base privée indiquée dans ces travaux est `9fa61d4`. Les numéros de revue et SHA désignent les travaux de développement privés. Leur présence ne signifie pas que les bancs correspondants sont publiés ici. Le SHA de fusion GitHub privé de #213 est `9920f9ce0af6265bffaf66480f505c77597d0dc2`. L’état du VPS de production n’a pas été vérifié pour ce rapport. Les résultats doivent rester associés aux révisions des fichiers cités.

## 3. Ce qui est comparé

**Rail natif** transporte une conversation REQ/ANS avec moteur côté serveur sur une session Net/TCC de profil RAIL. Le témoin HTTP/JSON transporte la même conversation et vérifie la réponse côté client. Le moteur et les validations Rail restent présents dans les deux chemins. La liaison native applique en plus la négociation, le cadrage et les contrôles du transport COORD.

**Lang C** transporte un lot de messages, retire le lot et acquitte chaque message individuellement. Les contrôles portent sur le contenu, les identifiants, les empreintes, les droits et l’ordre. Le témoin HTTP du banc Lang reproduit le cycle observable en JSON sur HTTP/TCP. Un duel complémentaire emploie un serveur HTTP indépendant de COORD. Il ne fournit pas les mêmes garanties d’authentification, d’empreinte ou de cadrage. Les chiffres du témoin historique et ceux du duel indépendant ne sont donc pas interchangeables.

Le contrat C de lots est expérimental. Dans le harnais corrigé, un dépôt n’accorde aucun droit de lecture. Les droits sont provisionnés par l’hôte et l’identité est simulée. La découverte et l’annuaire ne constituent pas une recette d’interopérabilité d’un annuaire de production.

## 4. Méthode et unités

Les essais rapportés tournent sur un VPS à un vCPU, en boucle locale, avec client et serveur cohébergés. Le processeur est partagé par les deux côtés. Les connexions établies et les ouvertures sont mesurées séparément. La grille varie les tailles, les lots et le nombre de travailleurs. Les répétitions et l’échauffement sont consignés. Les résultats agrégés ci-dessous sont les médianes de débit enregistrées, pas des moyennes de débit réseau mesuré sur une interface.

- Un **cycle Lang** comprend le dépôt, le retrait groupé et les ACK individuels. Un lot de 8 correspond à 8 messages réussis par cycle.
- Un **cycle Rail** correspond à une conversation REQ/ANS complète.
- Le débit utile unidirectionnel vaut `8 × taille utile en octets × messages réussis/s ÷ 1 000 000` en Mbit/s. Pour Rail, il s’agit de conversations/s et de la taille utile retenue par le banc. Cette convention exclut les en-têtes et le trafic retour.
- Un Mo/s décimal vaut 8 Mbit/s. Les octets émis et reçus sur le fil constituent une autre mesure. Les compter dans les deux sens double la charge utile logique si la réponse a la même taille, ce qui doit être annoncé.
- Les p50/p95 du cycle ne sont pas des latences par message. Les centiles des répétitions ne sont pas un centile global recalculé sur tous les échantillons.
- Le CPU par message utilise les succès de l’échauffement et des répétitions, multipliés par le lot. Il couvre le processus du banc, client et serveur compris. La mémoire maximale est cumulative et ne permet pas une attribution indépendante aux piles.

## 5. Résultats Rail

Même conversation, connexions établies, un travailleur. Les chiffres proviennent de la grille historique Rail à cinq répétitions.

| Charge utile | Rail Net/TCC, cycles/s | HTTP/JSON/TCP, cycles/s | Rapport |
|---:|---:|---:|---:|
| 64 o | 3 768 | 1 352 | 2,79× |
| 512 o | 2 700 | 1 259 | 2,14× |
| 4 096 o | 2 688 | 1 148 | 2,34× |
| 5 709 o | 2 150 | 984 | 2,18× |
| 5 710 o | 2 186 | 763 | 2,87× |

À 5 710 o, le débit utile conventionnel est d’environ 99,9 contre 34,8 Mbit/s dans un sens. Le résultat HTTP est un témoin propre à ce banc, avec moteur Rail également présent. Les garanties de transport diffèrent. L’ouverture est plus coûteuse côté COORD, notamment à cause du préambule et de la négociation. La réutilisation de session compte donc beaucoup. Le profil RAIL refuse 5 711 octets au codec. Cette limite ne s’applique pas au profil LANG.

## 6. Résultats Lang C

### Cycle C au plafond compatible

Un travailleur, connexions réutilisées. Chaque ligne compare le même lot et la même taille utile. Les plafonds résultent du plus contraignant des deux sens, notamment de l’enveloppe de retrait.

| Lot | Octets/message | Net/TCC, msg/s | HTTP, msg/s | Net/TCC, Mbit/s | HTTP, Mbit/s |
|---:|---:|---:|---:|---:|---:|
| 1 | 65 133 | 278,0 | 270,3 | 144,86 | 140,84 |
| 2 | 32 409 | 469,4 | 460,0 | 121,70 | 119,27 |
| 4 | 16 047 | 664,0 | 708,8 | 85,24 | 90,99 |
| 8 | 7 866 | 1 395,2 | 1 106,4 | 87,80 | 69,62 |
| 8 | 5 710 | 1 525,6 | 1 177,6 | 69,69 | 53,79 |

À 5 710 o et lot 8, les p50 des cycles sont de 5,060 ms pour Net/TCC et 6,483 ms pour HTTP. La taille maximale seule ne maximise pas le nombre de messages par seconde. Le groupage amortit les échanges, avec une latence d’attente supplémentaire possible lorsque la file se remplit lentement.

### Banc indépendant HTTP

Le duel indépendant à la révision #208 mesure les deux piles avec un autre témoin HTTP. Ces valeurs illustrent la sensibilité au témoin et à la méthode.

| Lot | Octets/message | COORD, msg/s | HTTP indépendant, msg/s |
|---:|---:|---:|---:|
| 1 | 65 133 | 237,8 | 386,6 |
| 2 | 32 409 | 546,4 | 738,0 |
| 4 | 16 047 | 839,6 | 1 231,2 |
| 8 | 7 866 | 1 440,8 | 1 643,2 |
| 8 | 5 710 | 1 696,8 | 1 830,4 |

Ici HTTP est devant dans ces cellules. Le serveur indépendant n’offre pas les mêmes contrôles que COORD. Ces mesures n’invalident pas le gain observé face au premier témoin. Elles montrent que le choix du témoin modifie la conclusion. Une mesure à garanties égales serait nécessaire pour isoler le coût des garanties.

### Nouveau harnais #213

Les résultats ci-dessous viennent du fichier brut à `063ab11`, après correction des droits et distinction entre doublon et conflit. Le banc #213 utilise son propre témoin HTTP. Il ne doit pas être fusionné statistiquement avec #208.

| Lot | Taille | Travailleurs | Lang C, msg/s | HTTP, msg/s |
|---:|---:|---:|---:|---:|
| 1 | 64 o | 1 | 1 176,5 | 731,3 |
| 1 | 512 o | 1 | 740,7 | 629,9 |
| 1 | 4 096 o | 1 | 813,0 | 888,9 |
| 16 | 64 o | 50 | 1 952 | 1 904 |
| 16 | 512 o | 50 | 1 609,6 | 1 281,6 |

Sur la première ligne, les médianes des p50 par répétition sont de 0,771 et 1,446 ms. Les médianes des p95 sont de 1,245 et 1,684 ms. La variabilité est visible, notamment pour HTTP. Les lots 16 de ce contrat expérimental ne sont pas transportables dans une seule trame TCC pour toutes les tailles.

## 7. Charge, limites et erreurs

Le rapport #213 annonce 70/70 fixtures, 6/6 gardes, 154 cellules OK et 2/2 tests du client externe en sous-processus. Le fichier brut contient 154 lignes avec statut OK. Les tests de non-régression annoncés couvrent le module C, Lang Python, Rail et Net/TCC. Ces résultats proviennent de l’exécution publiée par l’équipe.

Le banc au plafond de #208 a aussi relevé des erreurs Net à 65 133 o et forte concurrence, avec `RemiseIncertaine` après expiration du délai de 30 s. Le comportement fail-closed évite un rejeu automatique. Les cellules avec erreurs doivent rester séparées des cellules OK. Le banc HTTP a connu des saturations à forte concurrence, variables selon les exécutions. Une médiane ne masque pas un échec.

La limite métier de 1 MiB ne rend pas une trame TCC de 1 MiB possible. Le profil LANG dispose de 65 486 octets de charge de trame avant enveloppe. Les plafonds de payload par lot dépendent des enveloppes aller et retour et des identifiants du banc. Le lot 1 atteint 65 133 o dans cette configuration. Le profil RAIL testé plafonne à 5 710 o. Toute fragmentation exige un contrat distinct.

## 8. Lecture et décisions

Rail convient aux conversations structurées compactes lorsque la session reste ouverte. Lang C fournit des fonctions de boîte et d’acquittement adaptées aux échanges de messages. Les deux chemins sont des usages distincts de Net/TCC. Une application choisit le contrat dont elle a besoin.

Les prochains essais utiles consistent à figer un serveur HTTP indépendant à garanties explicites, mesurer les deux piles sur le même matériel et répéter les scénarios avec plusieurs processus et machines. Il faut relever CPU client et serveur séparément, débit utile et octets réels, p50/p95, erreurs, délais et consommation mémoire. Les mesures sur un seul vCPU ne permettent pas de prédire une mise à l’échelle linéaire sur quatre cœurs.

## 9. Reproductibilité

Les mesures citées proviennent des révisions de développement indiquées dans le tableau. Les bancs et journaux complets de ces essais ne sont pas inclus dans cette édition publique. Leur exécution indépendante nécessite leur publication versionnée. Les résultats restent des mesures sur VPS en boucle locale.

## Licence

Ce rapport est distribué sous AGPL-3.0 conformément au fichier [LICENSE](LICENSE). Une licence commerciale est également proposée selon [LICENSE-COMMERCIALE.md](LICENSE-COMMERCIALE.md).

Copyright © 2026 Denis Bouzon · ORCID : https://orcid.org/0009-0007-8894-8902
