# PROVENANCE — coord-a2a (publication autonome)

Ce dépôt est la publication AUTONOME du module `a2a/` du monorepo
COORD, extraite du main `87e7bfe` (bare `/home/ubuntu/repos/coord.git`,
post-fusions PR #74 et #75). Licence : AGPL-3.0-only.

## Empreinte de licence
- LICENSE : texte canonique GNU AGPL-3.0 (34 523 octets),
  sha256 `0d96a4ff68ad6d4b6f1f30f713b18d5184912ba8dd389f86aa7710db079abcb0`
  (identique au LICENSE du dépôt coord-lang-v0.7 déjà publié).

## Méthode d'extraction
1. Copie intégrale de `a2a/` à la racine du dépôt.
2. Fermeture minimale de la couche connecteurs du moteur, COPIÉE :
   - `internal/adaptateurs/adaptateurs.go` + `adaptateurs_test.go`
   - `internal/connecteurs/{connecteurs,commun,anthropic,azure,gemini,mistral}.go`
     + `connecteurs_test.go` (le seul test de la couche sans
     dépendance moteur ; les autres importent spec/missions/budget)
   - `connecteursapi/pont.go` (en-tête réécrit : dans le monorepo ce
     fichier est un fichier d'aliases au sein du module moteur ; ici la
     couche aliasée est la copie locale)
   Exclusions vérifiées non référencées : orchestre.go, operations.go,
   snapshot.go, outils/. La voûte monétaire TX1/TX2 (orchestrateur) n'est
   PAS publiée.
3. Remplacements de chemins (seule modification du code copié) :
   - `github.com/dbouzon/osnias-clearing/coord/a2a` → `github.com/dbouzon/coord-a2a`
   - `coordengine/connecteursapi` → `github.com/dbouzon/coord-a2a/connecteursapi`
   - `coordengine/internal/{adaptateurs,connecteurs}` →
     `github.com/dbouzon/coord-a2a/internal/...`
4. Adaptations minimales, chacune justifiée (diff exhaustif disponible) :
   - `regles_imports_test.go` : TestR3 SKIP si `../go/internal/a2a`
     absent (repo isolé) ; gardes R1/R2 inchangées (préfixes `coordengine`
     conservés volontairement : le dépôt ne doit jamais importer le moteur).
   - `agents/inference_test.go` : TestConfigurationsSansSecret SKIP si
     les configs d'exemple du monorepo (`connecteur/`, hors périmètre)
     sont absentes.
   - Commentaires rewordés (rail_test.go, annuaire.go, en-tête pont.go).
   - `go.mod` : module public, suppression du `replace`, go.sum régénéré.
   - `README.md` : adaptation publication (overview EN, section
     « Différences vs monorepo COORD », notices tierces).

## Reproduire la qualification (Go 1.27+)

    go vet ./...
    go build ./...
    go test ./...        # R1/R2/R4 PASS ; R3 et E2E bus SKIP (hors monorepo)

Résultat au moment de la préparation : 0 FAIL, gofmt propre, aucun secret
(les chaînes `sk-...` présentes sont des pseudo-secrets FACTICE
prouvant l'expurgation fail-closed).

## Statut
Dépôt de pré-publication : le push vers GitHub est réservé au pilote humain.

## Suivi de consolidation

La source de développement COORD a regroupé le code vivant dans `coord-a2a/` et retiré son ancien arbre `a2a/`. Le dossier `a2a/` de ce dépôt public reste historique. Les empreintes et méthodes d’extraction ci-dessus décrivent les releases déjà publiées.

Le module vivant du monorepo utilise l’API du moteur par un remplacement local. Sa distribution autonome exige de résoudre cette dépendance et celles du socle commun. La qualification de l’extraction reste ouverte. Aucune nouvelle release de code autonome n’est annoncée par cette mise à jour documentaire.
