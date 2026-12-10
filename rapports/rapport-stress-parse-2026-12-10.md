# Rapport de stress test — parse d'étiquette Coord Lang — 2026-12-10

**Pilote :** Denis Bouzon. **Environnement :** Go 1.27.4, parse v4.4.3 (production).

- Volume : 200 000 lignes, 8 formes variées en rotation : id accentué, étiquette accentuée en gras Markdown, REJETE avec motif multi-tirets, RESERVE sans motif, gras sur l'id collé au deux-points, prose hors format, espaces de tête.
- Durée : 35,5 s (~5 600 lignes/s).
- Résultat : 150 000 étiquettes décodées, 50 000 lignes hors format, comptages exacts. **PASS**.
- Fail-closed vérifié : aucune mauvaise étiquette ; les formes non tolérées sont ignorées, jamais devinées.

## Observation pour un futur amendement

La forme gras collé au deux-points (« **ia_archiviste**: ETIQUETTE ») décode l'id mais pas l'étiquette. Comportement fail-closed correct (comptée hors format), à couvrir dans un futur amendement en complément du séparateur étiquettes/prose.
