# coord-a2a — rail A2A et agents A2A de COORD (module consolidé)

[English](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

> **OLD RELEASE (18/12/2026).** Ce répertoire est une ancienne édition archivée du serveur agent A2A de COORD. La version courante est le module autonome [`coord-a2a/v1.1.0-raccord/`](../coord-a2a/v1.1.0-raccord/) (chemin Go `github.com/dbouzon/coord-a2a`). Ce répertoire reste compilé et testé en CI pour la non-régression ; il conserve en héritage le mode REEL Gemini (mission M-COORD-A2A-GEMINI-01, issue #77) qui dépend du connecteur moteur. Aucun développement nouveau ici.


Module Go **unique** rassemblant tout ce qui parle A2A « en langage COORD » :
le **rail client** (M-COORD-RAIL-01, #50) et le **socle serveur + agents**
(M-COORD-LLM-03/04/05), consolidés par M-COORD-A2A-CONSOL-01 (#73, spec
`docs/spec-coord-a2a-v1.0.md` FIGÉE). Un seul point d'entrée, une frontière
publique claire, une CI unique, une documentation unifiée.

## Architecture en deux couches

| Couche | Contenu | Dépendances |
| --- | --- | --- |
| **Noyau (autonome)** | `rail.go`, `factices.go`, `socle/`, `runner/` | SDK `a2a-go/v2` v2.9.0 uniquement. RIEN du moteur. |
| **Agents (au-dessus)** | `mistral/`, `claudecode/`, `agents/`, `cmd/` | Noyau coord-a2a + API publique `coordengine/connecteursapi` uniquement. |

Règles structurelles **testées** (`regles_imports_test.go`, preuve V-D) :

- **R1** — le noyau n'importe JAMAIS `coordengine/*` ;
- **R2** — la couche agents n'importe JAMAIS `coordengine/internal/*` ;
- **R3** — le moteur (`coord/go`) n'importe que le noyau : le pont
  `go/internal/a2a` importe uniquement le paquet racine du rail ;
- **R4** — aucun import croisé noyau → agents.

Le SDK `a2a-go` reste confiné à ce module : aucun type SDK n'est re-exporté
hors de la frontière publique (`Executable`, `NouveauRail`, etc.).

## Rail (couche noyau)

Le rail A2A DIRECT de COORD : délégation, suivi, annulation, reprise et
idempotence vers des agents A2A v1.0 (issu de M-COORD-LLM-02 #48, consolidé
par M-COORD-RAIL-01 #50).

Frontière publique :

- `NouveauRail(ctx, baseURL, jeton, cheminRegistre) (*Rail, error)` — agent
  A2A loopback UNIQUEMENT (fail closed), jeton local DISTINCT du token
  console pilote, registre durable atomique 0600 requis.
- `(*Rail) Deleguer(ctx, action, charge, cle)` — UNE délégation par clé
  d'idempotence (`ErrDoublon` au second appel, SANS réseau).
- `(*Rail) Suivre`, `Annuler`, `ResultatDurable`, `ResultatParCle`,
  `NonResolues` — suivi borné ; les tâches incertaines restent à la
  résolution du PILOTE exclusivement (`ResoudrePilote`, SEC-01) : aucun
  retry automatique, jamais de second débit.
- États fermés : `EtatSoumise/EnCours/SaisieAttendue/Achevee/Annulee/Echouee`
  (`EtatDepuisA2A` : tout état inconnu est refusé).
- Agents factices de qualification : `DemarrerAgentFactice`,
  `ExecEchoFactice` (neutre), `ExecGeminiFactice`/`PartageGemini` (Gemini
  simulé), `CompteurEnvois` (observatoire d'envois), alias `Executable`.

## Socle serveur et superviseur (couche noyau)

- `socle/` — enveloppe du rail en serveur A2A mutualisable : jeton
  obligatoire, carte d'agent, écoute loopback.
- `runner/` — superviseur de sous-processus : environnement en liste
  blanche, expurgation des secrets (`sk-`, `AIza`, `gh?_`, `xoxb-`), codes
  de sortie fermés 0/1/2/3, récolte `export.json` en échec fermé.

## Agents et CLI (couche agents)

| Paquet / CLI | Rôle |
| --- | --- |
| `mistral/` | Agent A2A Mistral deux voies : voie API (verdicts ancrés, mode factice) + voie Vibe (Vibe CLI en sous-processus supervisé) |
| `claudecode/` | Agent Claude Code : voie `VOIE:CODE`, registre de sessions verrouillé, `settings.json` validé, budget local `--max-budget-usd` |
| `agents/` | Agents d'inférence par fournisseur (Mistral, Anthropic, OpenAI, Gemini) via l'API publique `coordengine/connecteursapi` |
| `cmd/coord-agent` | Serveur agent A2A + démonstration locale (`-demo-local`, 0 €) |
| `cmd/vibe-factice` | CLI simulée rejouant les scénarios S11..S20 sans clé, sans réseau |
| `cmd/claude-factice` | CLI simulée Claude Code pour la qualification simulée |

## Invariants de sécurité (spec §2, non négociables)

1. Aucun second orchestrateur : le rail ne crée AUCUNE mission, ne délivre
   AUCUN verdict, ne modifie AUCUN état mission. COORD reste l'autorité
   (SEC-01).
2. Identifiant de tâche A2A DURABLE exigé (`TACHE_NON_DURABLE` au refus).
3. Résultat capturé À L'ENVOI, persisté avant retour ; registre durable
   atomique 0600, jeton jamais dans le registre.
4. Contrat d'artefact strict `{jetons, texte}` (`JETONS_INCONNUS`,
   `REPONSE_VIDE`).
5. Boucle locale uniquement (`APPEL_REEL_NON_AUTORISE` hors loopback) ;
   HTTPS distant documenté, non activé.
6. Jeton agent A2A DISTINCT du token console pilote ; résolution pilote
   exclusive, aucun retry automatique, jamais de second débit.
7. Liste blanche d'environnement du sous-processus, expurgation des
   secrets, codes de sortie fermés, `export.json` fail-closed.
8. Aucune clé API dans le module ; configurations réelles hors repo.
9. 0 € : tests et recettes en mode factice/loopback uniquement.

## Isolation

Le `go.mod` du moteur (`coord/go`) référence ce module par
`replace github.com/dbouzon/osnias-clearing/coord/a2a => ../a2a` ;
l'isolation est de PÉRIMÈTRE source/CI (churn du SDK confiné, CI et go.sum
propres), PAS du binaire. Le module consolidé référence `coordengine` via
`replace coordengine => ../go` pour la seule couche agents (les cycles de
modules sont permis par Go ; R1..R3 garantissent l'absence de cycle de
paquets).

## Qualification

```sh
cd a2a
go vet ./...
go build ./...
go test ./...                          # M1..M6, S11..S20, Claude Code, règles R1..R4
go run ./cmd/coord-agent -demo-local   # cycle complet factice, 0 €
```

- Recette du rail : `rail_test.go` (M1..M6 : idempotence, mapping fermé des
  états, sécurité jeton/loopback/registre 0600, reprise + résolution pilote).
- Recette d'intégration moteur : `coordengine/internal/a2a` (pont, tests
  SEC-01 inclus) dans `coord/go`.
- CI : `.github/workflows/coord-go-ci.yml` — job `a2a` (module consolidé),
  job `go` multi-OS + `race` (moteur et pont), job `invariance-pont`
  (sha256 épinglé de `go/internal/a2a/adaptateur.go`).

Aucune clé API ne figure dans ce module : les configurations réelles vivent
dans des fichiers locaux hors repo. La qualification sur infrastructure
réelle (binaires réels, réseau fournisseur) n'est PAS exécutée ici et
nécessite une autorisation distincte du pilote.


## Pont annuaire live Coord Lang v0.7 (M-COORD-A2A-LANG07-01)

Le paquet `annuaire` fait du serveur agent un participant visible de
l'annuaire live Coord Lang v0.7 (profil `coord.directory.v1`) via le bus
v0.6 en loopback. Stdlib seule, aucun import du moteur (regles R1..R4).

### Activation

Pont **inactif par defaut** ; trois options de `coord-agent` l'activent :

    coord-agent -jeton <rail> -ecouter \
      -bus-url http://127.0.0.1:8790 \
      -bus-jeton <jeton bus> \
      -coord-adresse agent@atelier

Au demarrage : `announce` (fiche derivee de la config : participant
`ai_connector`, capacite `coord.agent.text` en `text/plain`, aucun
secret). Puis `heartbeat` toutes les 30 s (`upstream_status` =
`healthy`), et `withdraw` volontaire a l arret (SIGINT/SIGTERM).
La reactivation d'une fiche `disabled` reste reservee a l operateur
(SPEC v0.7 par. 4.5, SEC-01) : le pont ne la tente jamais.

### Erreurs : categories E1..E4 (journalisees, jamais fatales)

L'observation n'est pas une autorisation (SPEC v0.7 par. 3.5) : aucune erreur
d'annuaire n'interrompt le serveur A2A. Chaque echec est journalise au
niveau avertissement avec la structure `{evenement, categorie, code_http?, details}`
et compte par categorie (expose par `Client.Compteurs()`).

| Categorie | Cause | Comportement |
| --- | --- | --- |
| E1_reseau_timeout | reseau, timeout 5 s, INFO corrélé non reçu | abandon du cycle, cycle suivant normal |
| E2_http | statut HTTP non 2xx du bus | code + corps tronque a 512 o, jeton expurge |
| E3_reponse_invalide | JSON INFO indecodable | abandon du cycle |
| E4_conflit_logique | code fonctionnel non OK (RATE_LIMITED, NOT_AUTHORIZED, ...) | aucun effet d etat local |

### Reproduire la qualification atelier (0 EUR, loopback)

1. Construire et lancer le bus avec la config d exemple :
   `cd go && go build -o /tmp/bus-v06 ./cmd/bus-v06` puis, apres avoir
   fixe le jeton : `/tmp/bus-v06 -config a2a/annuaire/testdata/config-bus-atelier.json`
   (l adresse `coordinatrice@systeme` doit figurer a l inventaire des
   adresses du process atelier).
2. `go test ./annuaire/ -run TestE2EAtelier -v` depuis `a2a/` : compile
   le vrai bus, enchaine announce, heartbeat (`connected`), hello filtre,
   RATE_LIMITED reel (saturation du quota d ecriture 10/min, sans horloge
   patchee), withdraw (`disabled`) et verifie SEC-01 (reactivation solo
   refusee). La transition `connected` -> `stale` exige le TTL reel de
   90 s : couverte cote moteur par les recettes release, pas en E2E.
3. Prerequis : toolchain Go (1.27.x). Aucune cle, aucun appel facturable.


## Mode REEL Gemini (M-COORD-A2A-GEMINI-01)

L'agent Gemini peut être servi en mode REEL : le VRAI connecteur moteur
(profil applicatif `gemini` : raisonnement borné, politique STOP-ONLY,
vérification du modèle exact, voûte monétaire) remplace le rail
llmbridge pour l'agent A2A :

    coord-agent -fournisseur gemini -reel -config <chemin> -jeton <jeton> [-ecouter]

Fail closed intégral : configuration locale exigée (jamais de secret en
fichier, clé lue dans l'environnement `cle_env`), mode REEL exigé
(SIMULE refusé), exactement UN fournisseur de profil `gemini`,
autorisation du pilote complète (fournisseurs, plafonds, date) validée
au chargement, triple verrou `COORD_MODE_REEL=1` opposé par le
connecteur avant tout octet émis. Le mode factice par défaut
(`-fournisseur gemini` sans `-reel`) est INCHANGÉ. La qualification
réelle (premier appel facturable) reste un acte du pilote, par écrit
(SEC-01). Exemple de configuration : `connecteur/Gemini/config-reel.exemple.json`.
