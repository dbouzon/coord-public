# Recette — Campagne de stress P1-P9 du pivot (M-COORD-PIVOT-01) — 13/12/2026

Reception pilote jusqu'a P9 incluse. Depots : dbouzon/coord-public, PR #23 (P1a conforme v0.5, fusionne b45c7fa) puis PR #24 (stress P1-P9, fusionne d35625f). VPS coord.anhydra.fr, go1.27.4. Fidelite VPS->GitHub prouvee par empreintes (P1a : 8/8 blobs ; stress : blob 06bbbe9e).

## Resultats (31 tests PASS au total, -race PASS, vet 0, gofmt clean)

| Panel | Epreuve | Resultat | Duree |
| --- | --- | --- | --- |
| P1 | Volume nominal : 1000 appels distincts | 1000/1000 conformes, 1000 appels HTTP exacts | 0,54 s |
| P2 | Concurrence : 200 goroutines | 200/200, aucune erreur | 0,10 s |
| P3 | Rejeu concurrent massif : meme echange, 100 goroutines | 1 seul appel HTTP, E_EN_COURS pour les concurrents | 0,06 s |
| P4 | Bornes limites | a la borne accepte, +1 octet rejete AVANT emission (comptage HTTP prouve) | 0,00 s |
| P5 | Timeout sous charge : 50 appels simultanes | 50/50 E_TIMEOUT, aucun faux succes | 0,31 s |
| P6 | Tombstones a l'echelle : 500 echanges + purge + rejeu | 0 second appel facturable | 0,26 s |
| P7 | Budget sature : 100 appels concurrents, plafond bas | 100/100 E_POLICY, 0 appel emis sans reservation | 0,00 s |
| P8 | Rafale hors schema : 200 reponses invalides | 200/200 E_PAYLOAD, aucune reponse non valide au flux | 0,10 s |
| P9 | Issue inconnue sous charge : transport coupe, 60 appels | 60/60 E_ISSUE_INCONNUE, jamais de faux succes | 0,02 s |

## Constat de recette
Tous les chemins fail-closed de la spec v0.5 tiennent sous volume et sous concurrence : idempotence sans effet rejoue, rejet avant emission, plafond envoye, budget verrouille, tombstones, issue inconnue jamais confondue avec un succes. Batterie rejouable sans cle ni reseau externe (serveurs factices deterministes).

## Statut
- P1a : RECU ET FUSIONNE (b45c7fa). Stress P1-P9 : RECU ET FUSIONNE (d35625f).
- Prochaine etape : P1b (raccordement reel hub + voute, etats persistes, matrice de crashes verifiee), apres decision du pilote.
- Branches obsoletes a supprimer par le pilote : mission/pivot-01-p1 (souillee), mission/pivot-01-p1b (nom historique), mission/pivot-01-p1a (nulle et non avenue) ; PR #22 a fermer.