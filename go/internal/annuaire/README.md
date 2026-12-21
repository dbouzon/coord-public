# Annuaire — registre et contrat commun (étape B, SPEC-COORD-ANNUAIRE-01)

[English](README.en.md) · Licence : [AGPL-3.0-only](LICENSE) (identique à la racine du dépôt).

Ce paquet est le registre local des participants (`coord.directory.v1`, SPEC Coord Lang v0.7) **plus** le service commun du contrat Manager/Annuaire (SPEC-COORD-ANNUAIRE-01) : politique d'accès et baux d'allocation.

## Contrat commun ajouté (branche `vibe/coder-annuaire-58fb3c`, PR #156)

- `politique.go` — droits par principal administrés par Manager, **refus par défaut** : lecture, connexion par cible et profil, partage (`shared`) et création dédiée (`dedicated`, droit supplémentaire distinct).
- `baux.go` — baux d'allocation : identifiant opaque de 128 bits lié au principal authentifié, à la cible, au profil et à la génération du listener ; TTL de 90 s par défaut, plafonné à 300 s, fixé par le serveur ; réutilisation du listener `shared` ; idempotence de `request_id` (`CONFLICT` si contenu différent) ; libération idempotente réservée au propriétaire ; `VerifierBail` pour le contrôle au HELLO ; révocation opérateur. L'interface `AllocateurNet` est **injectée** par Net : aucun import de Net ni de Manager, aucune dépendance circulaire.
- `persistance.go` — tables `directory_bail` et `directory_meta`, `schema_version=2` ; à l'ouverture, l'epoch est incrémenté et **les baux de l'ancienne génération sont invalidés** (un port persisté ne prouve pas qu'un listener existe).
- Aucun secret n'est stocké ni journalisé ; un refus ne révèle aucun port.

## Hors périmètre (volontairement)

Le raccord filaire CNET v3 (découverte et HELLO de données) n'est **pas** implémenté ici : il reste bloqué par la validation sécurité de l'addendum A (liaison cryptographique des paramètres du HELLO et anti-rejeu) par les responsables Net et Rail. Le décodeur Lang v0.7 est inchangé.

## Vérification

```
cd go
go test -race -count=1 ./internal/annuaire/
go vet ./internal/annuaire
```
