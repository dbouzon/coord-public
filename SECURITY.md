# Politique de sécurité

## Versions concernées

Toutes les versions publiées de COORD (v1.0 à v1.5, moteur de référence Go,
COORD Specification 1.0).

## Principes de conception

- **Fail-closed** : en cas d'erreur, de configuration incomplète ou de jeton
  absent, COORD refuse l'opération plutôt que de la tenter.
- **Aucun secret en dépôt** : les clés API passent exclusivement par des
  variables d'environnement ou des fichiers locaux ignorés par git. Les
  journaux expurgent automatiquement les motifs `sk-`, `AIza`, `ghp_`,
  `github_pat_` (remplacés par `[EXPURGE]`).
- **Gouvernance humaine** : aucune IA ne peut créer, autoriser ou clôturer
  une mission seule ; les fusions et activations sont réservées au pilote
  humain (audit M-COORD-SEC-01 : 22 tests contradictoires, aucun défaut).
- **Budgets réservés avant tout appel facturable** (voûte monétaire
  fail-closed), jamais de clé transmise à un tiers.

## Signaler une vulnérabilité

Écrivez à Denis Bouzon (ORCID 0009-0007-8894-8902) en décrivant le problème,
les étapes de reproduction et l'impact. Merci de ne pas ouvrir d'issue
publique pour une faille non corrigée. Un accusé de réception sera envoyé ;
les corrections seront publiées avec un crédit sauf demande contraire.

## Périmètre

Le moteur, les connecteurs, le serveur MCP et les modules A2A. Sont hors
périmètre : la compromission du système hôte, les clés exposées par
l'opérateur lui-même, et les services tiers.
