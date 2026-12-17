# Comparaison des modèles

Appréciations qualitatives proposées, à valider par le juriste. Les horizons sont des choix de politique, sans prévision d'adoption.

| Modèle | Adoption | Protection commerciale | Contributions et gestion | Dépendances | Risque principal |
|---|---|---|---|---|---|
| Séparation par couche | élevée pour clients Apache | serveur AGPL avec option commerciale si droits disponibles | classification initiale et CLA ciblé | audit par composant | frontière et provenance ambiguës |
| Tout AGPL | friction accrue pour intégrations liées | copyleft et double licence possible sous conditions | politique uniforme, CLA si double licence | incompatibilités possibles avec certains assemblages | effets réseau et couplage |
| Open core fermé | adoption du noyau ouvert variable | extensions privées conservées | frontière fonctionnelle et maintenance de deux éditions | dépendances des parties fermées à vérifier | dépendance à des extensions indisponibles |
| FSL puis Apache | adoption initiale plus restrictive | restrictions concurrentielles temporaires | suivi des dates par version et termes FSL | redistribution et intégration à examiner | passage différé et qualification non open source pendant restriction |

## Décisions proposées

| Décision | Recommandation | Alternative | Conséquence observable |
|---|---|---|---|
| L1 | séparation par couche | tout AGPL | au prochain lot, classifier 1 066 fichiers de base ; tout AGPL réduit les frontières de licence mais impose revue des intégrations |
| L2 | CC BY 4.0 pour prose originale | Apache pour documentation mêlée au code | avant prochaine publication, ajouter attribution et périmètre à chaque document concerné |
| L3 | engagement de brevets séparé, limité aux revendications nécessaires contrôlées | Apache pour les éléments d'implémentation sans engagement supplémentaire | aucune promesse activée avant avis juridique ; revue à chaque nouvelle version du protocole |
| L4 | licence large non exclusive pour contributions serveur | cession documentée | signature avant première intégration externe ; audit à chaque changement de titulaire |
| L5 | garder Core et Commun privés en attendant la cartographie | publier une référence minimale séparée | décision après inventaire privé et avant tout prochain tag |
| L6 | recherche d'antériorités puis dépôt ciblé | différer le dépôt | lancer la recherche avant usage du label ; calendrier de dépôt fixé après avis |

Le modèle « open core fermé » désigne ici un noyau ouvert avec extensions propriétaires. La séparation recommandée permet aussi un serveur ouvert sous AGPL avec offre commerciale facultative. FSL prévoit typiquement une conversion après deux ans pour chaque version selon le texte choisi. Les droits après conversion doivent être compatibles avec la stratégie de distribution.
