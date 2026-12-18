# Migration coord-connectd v0.5 → v0.6

Portage de la façade MCP (PR #82, `M-COORD-CONNECT-MCP-01`, spec v0.2) sur la
pile CNET/TCC/LANG de Coord-Connect v0.6. Ce document consigne les
correspondances, les conservations et les ruptures pour la réception.

## Ce qui est conservé (régression PR #82)

- Fonctions utiles de la façade : `/etat`, `/paquets`, `/deposer`,
  `/repondre`, `/signal` ; file mono-consommateur, blocage du service
  jusqu'à la décision de l'agent (jamais deux paquets présentés à la fois) ;
  codes d'échec applicatif `LLM_TIMEOUT`, `LLM_RATE_LIMIT`,
  `LLM_INVALID_RESPONSE`, `AUTRE` ; jeton façade local 0600 distinct du jeton
  machine ; 401 comptés ; JSON strict borné (1 Mio, `DisallowUnknownFields`) ;
  fail-closed partout.
- Isolation des identités : la façade sert UNE adresse Lang (le `depart` de
  sa session) et ne peut jamais déposer pour une autre.

## Changement de transport

- La boucle HTTP v0.5 (boîte/ack) est remplacée par le branchement du
  `ServiceAppel` du connecteur qui sert l'adresse MCP (mode service, option 1
  du CR T1). Chaque DEMANDE admise est présentée à l'agent via la façade ;
  le registre d'appels garantit l'absence de double effet côté appelant.
- **Qui branche le `ServiceAppel` au déploiement réel** : le démon
  coord-connectd n'écoute pas d'appels entrants ; le branchement est réalisé
  CÔTÉ COORDINATRICE, par la configuration du connecteur qui sert l'adresse
  Lang du démon (`e.AdaptateurAppel = rail.NouveauAdaptateurAppel(bus, reg,
  façade.Service(), secret)`). Le banc de test (`facade_test.go`) montre le
  branchement exact. En production, ce connecteur est instancié par la
  coordinatrice (à terme via COORD Manager) : le démon lui fournit son
  `facade.Service()` au moment de l'enrôlement ; sans ce branchement, aucune
  DEMANDE n'atteint la façade et l'agent ne voit jamais de paquet.
- Le dépôt sortant passe par la session T3 (journal fsync, reprise
  idempotente) : `ErreurIncertaine` avec `RequestID` remplace le transport
  v0.5 sans journal.
- `/paquets` rend les champs du contrat d'appel : `id` (request_id),
  `demandeur`, `operation`, `params`, `deadline_at`, `depuis`.
- L'API locale est exposée sur un loopback TCP dédié (exposition séparée de
  la socket Unix du mode déporté T4). **Loopback uniquement** : le démon
  refuse au démarrage toute adresse non loopback
  (`coordconnect.ValiderAdresseAPI`, fail-closed).

## Durcissements (retour de réception pilote)

- **Jeton façade vide refusé** : le démon refuse un fichier jeton vide ou ne
  contenant que des espaces, ET la façade refuse toute requête tant que le
  jeton est vide (fail-closed des deux côtés ; jamais d'accès sans secret).
- **Décision atomique** : `/repondre` et `/signal` retirent l'appel de la
  file sous verrou (`prélever`) : la première décision gagne, toute décision
  concurrente ou ultérieure sur le même `id` rend 404. Une double décision ne
  peut plus être acceptée ni bloquer de goroutine.

## Ruptures assumées

1. **Journal v0.5 incompatible** : le journal boîte v0.5 de coord-connectd
   n'est pas repris ; le démon v0.6 repart sur un journal d'appels T3 vide
   (états RESERVE/EMIS/RESOLU/ECHEC/INCERTAIN). Les paquets non traités de
   l'ancien journal doivent être traités avant la bascule.
2. **Annuaire live client non repris** : la cartographie des clients
   connectés n'est pas reprise ; l'annuaire de référence est la carte Net.
3. **Réception entrante autonome impossible** : coord-connectd v0.6 ne peut
   pas recevoir de connexions entrantes seul ; le branchement `ServiceAppel`
   est réalisé par le connecteur qui sert son adresse, côté coordinatrice.
   Une réception entrante standalone exigerait une évolution de Net
   (option 2 du CR T1), non livrée.

## Interface de pilotage COORD Manager

Un démon par serveur MCP : configuration déclarative JSON (`run -config`),
jeton machine 0600, jeton façade 0600 non vide, journal d'appels dédié, API
loopback dédiée, arrêt propre sur SIGTERM (appels en attente rendus `AUTRE`).
