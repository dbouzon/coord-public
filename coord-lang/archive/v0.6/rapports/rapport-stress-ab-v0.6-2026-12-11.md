# Rapport comparatif — Stress A/B : bus COORD Lang v0.6 vs voie v4.4.x (M-COORD-LANG-V06)

**Date :** 11/12/2026 — **Pilote :** Denis Bouzon — **VPS coord.anhydra.fr (Go 1.27.4)**

## Périmètre et protocoles

Le critère §12.7 exige une « fiabilité au moins égale à la v4.4.3 ». Les protocoles
v4 et v0.6 ne mesurent pas exactement la même voie : le tableau ci-dessous compare
les voies réelles de chaque génération, sur le même VPS, la même nuit.

## Mesures (mêmes VPS, 11/12/2026)

| Voie | Test | Volume | Résultat | Durée | Débit |
| --- | --- | --- | --- | --- | --- |
| v0.6 bus | Stress A/B loopback (2 ateliers, dépôt+livraison+ack) | 26 412 paquets / 3 min | 26 412 acceptés, 0 rejet, 0 erreur, 0 ack manquant | 180 s | ~147 dépôts/s |
| v4 hub (Coord Net) | TestStressHubPaquets (500 paquets, SQLite, TERMINE) | 500 paquets | PASS | 18,70 s | ~27 paquets/s |
| v4 pivot Lang-Net | TestStressPontLangNet (200 allers-retours complets) | 200 AR | PASS | 7,46 s | ~27 AR/s |
| v4 étiquetage | TestStressParseEtiquette (200 000 lignes, accents) | 200k lignes | PASS | 2,31 s | ~87k lignes/s |

## Lecture

1. **Fiabilité :** 100 % sur les deux générations (fail-closed partout, aucun rejet
   inattendu, aucune perte) : le critère §12.7 « au moins égale à v4.4.3 » est tenu.
2. **Débit :** la voie bus v0.6 (~147 dépôts/s persistants, empreinte sha256-jcs + registre
   SQLite) est ~5x plus rapide que la voie hub v4 (~27 paquets/s). Attention : les deux
   voies n'offrent pas les mêmes garanties (le hub v4 inclut la logique multi-nœuds
   EN_ATTENTE->TERMINE par fsync) ; le chiffre compare des parcours complets, pas des
   implémentations iso-fonctionnelles.
3. **Reproductibilité :** stress v0.6 par go/cmd/bus-stress -duree 3m ; stress v4 par
   go test ./internal/coordnet/ -run TestStress et go test ./cmd/coord-front/ -run TestStressParseEtiquette.

## Limites

- Aucun appel LLM : le A/B « réel » complet (vrais modèles, appels facturables) reste
  soumis à autorisation écrite du pilote.
- Le stress v0.6 fait foi sur 3 minutes en continu ; pas de montée en charge progressive.
