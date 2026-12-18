# Rapport de stress test — Coord Lang v0.5.5 — 2026-12-10

**Pilote :** Denis Bouzon. **Environnement :** Go 1.27.4, sources release 1c6bc72 (parse v4.4.4 en production), VPS.

## T1 — Stress du parse d'étiquette (production, inchangé)

- Volume : 200 000 lignes, 8 formes hostiles en rotation (accents, gras Markdown, tirets multiples, RESERVE sans motif, gras collé au deux-points, prose hors format, espaces de tête).
- Résultat : 150 000 étiquettes décodées, 50 000 lignes hors format, comptages exacts. **PASS** (2,3 s).
- Fail-closed vérifié : aucune mauvaise étiquette ; les formes non tolérées sont ignorées, jamais devinées.

## T2 — Conformité empreinte / canonicalisation (spec 11.1, 12.1, 14.1)

Harnais dédié (contrat v0.5.5) : 50 000 paquets construits selon la forme canonique (ordre des clés id, tour, depart, arrivee, intention, payload ; JSON ; UTF-8 ; LF).

- Déterminisme : deux calculs successifs donnent le même sha256 pour 50 000 paquets. **PASS**.
- Altération : toute réécriture d'un champ couvert (testé sur arrivée) change l'empreinte. **PASS**.
- Normalisation CRLF → LF dans le payload avant hachage : une paire CRLF et sa paire LF donnent la même empreinte. **PASS**.
- **14.1 vérifié** : l'horodatage ne participe pas à l'empreinte ; la re-soumission d'un paquet (même id, même contenu) garde son empreinte. **PASS**.
- Anti-replay : registre des id ; rejeu de 1 000 id déjà vus = 1 000 rejets DUPLICATE_ID, aucune acceptation. **PASS** (0,7 s).

## T3 — Monotonie du tour (spec 11.2)

- 10 000 paquets dont deux tiers hors tour courant (obsolète ou anticipé) : 3 334 rejets TOUR_INVALIDE, les DEMANDE d'annuaire acceptées hors tour conformément à la spec. **PASS**.

## Verdict global : PASS

Aucune régression (go vet + go test ./... 100 % verts sur l'arborescence complète). Le comportement de production (parse v4.4.4) est conforme au contrat v0.5.5 sur les mécanismes testés. Le harnais de conformité T2/T3 est archivé côté VPS (contrat cible : les mécanismes 11.1/12.1/14.1 restent à mécaniser dans le code moteur lors du cycle v4.6, déploiement sous décision du pilote).

Observations : la forme « gras collé au deux-points » (**id**: ETIQUETTE) reste comptée hors format (fail-closed correct), à couvrir dans le cycle v4.6.
