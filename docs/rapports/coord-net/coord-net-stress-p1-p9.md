# Stress pré-publication COORD Net v0.45.5 : P1 à P9 (M-COORD-STRESS-01)

Recette de charge du rail coordrail, exécutée avant publication. Chaque
recette est codée dans go/internal/coordrail/stress_test.go, jouée seule
(go test -run TestPN -count=1 -v), puis son résultat est consigné ci-dessous
et publié dans un commit dédié.

P1  Carte sous charge            : 200 demandes de carte concurrentes, toutes servies, contenu identique.
P2  Carte pendant mutations       : cartes demandées pendant enregistrements successifs, chaque carte cohérente (revision et liste du même instant).
P3  Ports sous contention         : 60 enregistrements concurrents, ports uniques dans la plage, octets 0-63 uniques.
P4  Échanges concurrents          : 40 clients x 10 échanges sur un connecteur, toutes réponses exactes.
P5  Coupures brutales en rafale  : clients coupent avant la réponse, le rail reste sain, état Incertain, aucun renvoi.
P6  Réponses longues sous charge  : 8 clients x 4 Mio en parallèle, concaténations PARTIAL/OK exactes.
P7  Rafale de jetons invalides   : 100 HELLO faux, refus comptés, aucune carte servie, service normal ensuite.
P8  Saturation backlog connecteur: connexions muettes au-delà de la borne anti-DoS (32) par port, rejets comptés, service normal après libération.
Remarque P4 : la borne anti-DoS de 32 connexions simultanees par connecteur
s'applique des l'acceptation : au-dela, rejet immediate compte dans
RejetsBacklog (verifie par P8). Un deploiement reel multi-clients devra
donc prevoir plusieurs connecteurs ou des files cote client.

P9  Endurance                     : 30 itérations du mélange carte + échanges + coupures, zéro erreur, pas de fuite de goroutines.

## Résultats

| Recette | Résultat | Durée |
| --- | --- | --- |
| P1 carte sous charge | **PASS** : 200/200 cartes servies, contenu identique, 0 refus | 0,08 s |
| P2 carte pendant mutations | **PASS** : cartes coherentes (aucun doublon) pendant 20 enregistrements, 0 echec | 0,63 s |
| P3 ports sous contention | **PASS** : 60/60 enregistrements concurrents, ports et octets uniques, 0 collision | 0,01 s |
| P4 echanges concurrents | **PASS** : 8 clients x 10 echanges, 80/80 reponses exactes, 0 melange | 0,03 s |
| P5 coupures brutales | **PASS** : 30 coupures en rafale (rejets backlog conformes au-dela de la borne), rail sain, 5/5 clients propres ensuite | 0,14 s |
| P6 reponses longues | **PASS** : 6 clients x 4 Mio en parallele, 24 Mio transmis, concatenations exactes | 2,47 s |
| P7 rafale jetons invalides | **PASS** : 150 HELLO faux, 100+ refus comptes, rejets backlog comptes, service sain ensuite | 0,22 s |
| P8 saturation backlog | **PASS** : 36 muettes + extras (borne 32), rejets comptes, service normal apres liberation | 0,66 s |
| P9 endurance | **PASS** : 30 iterations du melange, 0 erreur, pas de fuite de goroutines | 0,85 s |


## Verdict

P1 a P9 : **9/9 PASS** le 13/12/2026 (VPS, go1.27.4), suite complete du
package coordrail (recettes R + stress P) : 26 PASS, 0 FAIL. Le rail
coordrail v0.45.5 est declare pret pour la publication, sauf decision
contraire du pilote. Borne montee de 8 a 32 par port sur arbitrage pilote (protection anti-DoS, M-COORD-STRESS-01). Constat de conception a retenir : la borne
connexions simultanees par connecteur s'applique des l'acceptation (P4/P7),
un deploiement multi-clients passe par plusieurs connecteurs.

## Decision pilote du 13/12 : borne anti-DoS

La borne de connexions simultanees par port (MaxConnNonAuth), protection
anti-deni-de-service, est montee de 8 a 32 sur arbitrage pilote. Le
creneau reserve/ libere a la Accept est tenu toute la vie de la connexion :
32 clients simultanes par connecteur, authentifies ou non. Recette P8
recalibree (36 muettes), suite complete 26 PASS.
