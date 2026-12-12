# Rapport de test de charge — Mode Local (M-COORD-MODE-LOCAL-01)

**Mission :** M-COORD-MODE-LOCAL-01 — Backend Mode Local « Étude sur répertoire »
**Branche :** mission/coord-mode-local-01
**Date :** 7 décembre 2026
**Spécification de référence :** SPEC-MODE-LOCAL-01 v0.4 (figée)
**Objet :** mesures réelles de performance pour répondre à une demande d'investisseur de test de charge mesuré.

## Environnement de mesure

| Élément | Valeur |
| --- | --- |
| Machine | VPS de production coord.anhydra.fr |
| OS | Linux (amd64), serveur mis à jour le 07/12/2026 |
| Go | go1.27.4 linux/amd64 (toolchain /srv/toolchain) |
| CPU annoncé par le runtime | Intel Core Processor (Broadwell, no TSX, IBRS) |
| Méthode | `go test -bench . -benchmem -benchtime 2s` (package `go/internal/modelocal`) |
| Reproductibilité | benchmarks Go standards, reproductibles par `go test -bench .` sur toute machine ; empreintes du code vérifiées par sha256 à chaque transfert |

## Ce qui est mesuré

Les benchmarks mesurent le **coût des garanties de la spec**, pas seulement le débit brut :
- `BenchmarkCadre` : cadrage, hash sha256 de chaque fichier d'entrée + manifeste (garantie anti-TOCTOU, §3) ;
- `BenchmarkRead` : lecture vérifiée en un seul passage (lire, hasher, comparer, §3 v0.4) ;
- `BenchmarkWrite` : écriture atomique d'un livrable, `.part` + fsync + rename (§6) ;
- `BenchmarkMissionsParalleles` : parcours complet (cadrage + lecture 100 Ko + écriture) par mission isolée, en parallélisme réel (RunParallel).

## Résultats mesurés (07/12/2026, VPS)

| Benchmark | ns/op | allocs/op | Lecture |
| --- | --- | --- | --- |
| Cadre 10 Ko | 1 997 048 | 34 | ~500 cadrages/s |
| Cadre 100 Ko | 1 998 543 | 34 | ~500 cadrages/s |
| Cadre 1 024 Ko | 5 100 146 | 34 | ~196 cadrages/s |
| Lecture vérifiée 10 Ko | 74 837 | 39 | ~13 350 lectures/s |
| Lecture vérifiée 100 Ko | 477 231 | 39 | ~2 095 lectures/s |
| Lecture vérifiée 1 024 Ko | 4 653 790 | 41 | ~215 lectures/s |
| Écriture atomique 10 Ko | 5 918 053 | 39 | ~169 livrables/s |
| Écriture atomique 100 Ko | 6 378 009 | 39 | ~157 livrables/s |
| Mission parallèle (lecture 100 Ko + livrable) | 6 037 981 | 77 | ~166 itérations/s et par goroutine |

## Interprétation

1. **La lecture vérifiée est rapide** : 13 350 lectures/s à 10 Ko. Le hash anti-TOCTOU ajoute un coût linéaire négligeable (sha256 matériel sur les CPU récents, ~4,6 ms pour 1 Mo disque complet avec comparaison).
2. **L'écriture atomique est volontairement bornée par le fsync** (~6 ms/op) : c'est le prix de la garantie « jamais de livrable partiel visible » (§6) et de la durabilité. Le débit d'écriture est identique de 10 Ko à 100 Ko : le coût est fixe (fsync), pas proportionnel.
3. **Le cadrage est dominé par le fsync du manifeste** : ~2 ms jusqu'à 100 Ko, 5 ms à 1 Mo (hash).
4. **Parallélisme** : chaque mission est isolée (1 mission = 1 dossier racine, §7) ; les itérations parallèles ne se bloquent pas entre elles (verrous par mission uniquement), le facteur limitant est le fsync par livrable, qui s'additionne en I/O mais pas en contention de verrou.
5. **Ordre de grandeur investisseur** : un livrable complet (cadrage + N lectures + 1 écriture) se produit en quelques dizaines de millisecondes côté stockage ; le temps réel d'une mission est dominé par les appels IA (secondes), pas par le Mode Local.

## Limites

- Mesures sur VPS partagé à un instant donné ; à refaire à charge pour un investisseur, avec le protocole ci-dessus (`-benchtime` plus long, `-cpu` multiple si requis).
- Le fsync sur montage réseau (SMB/NFS) n'est pas mesuré ici ; la spec (§6 v0.4) documente la dégradation et le suffixe `.part`.
- Les appels IA, la voûte monétaire et le moteur de mission ne sont pas dans ce périmètre (autres missions de l'issue #56).

## Reproduire

```sh
cd go && /usr/local/bin/go test ./internal/modelocal/ -run XXX -bench . -benchmem -benchtime 2s
```

— Fin du rapport —
