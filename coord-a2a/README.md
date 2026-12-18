# coord-a2a — rail A2A et agents A2A de COORD

Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

*[Version anglaise](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENCE.md).*

**Position (18/12/2026, décision pilote) : ce module est la version courante du serveur agent A2A de COORD.** Le répertoire `a2a/` à la racine du dépôt devient une **old release** archivée (mode REEL Gemini conservé en héritage, voir le changelog).

**Version publique : v1.1.1** (édition du module coord-a2a v1.1.0-raccord) — raccord durci du rail (SPEC-COORD-A2A-RACCORD-01 v0.6, arbitrages du pilote du 15/12/2026). Voir VERSION et RELEASE-NOTES-v1.1-raccord.md.

## Répertoire module

Ce répertoire est le **répertoire module unique** du rail A2A de COORD sur `main` du dépôt privé : chaque nouvelle version du module coord-a2a y est publiée — code autonome du module Go (`github.com/dbouzon/coord-public/coord-a2a`), fichier `VERSION`, et `RELEASE-NOTES-<version>.md` par version. L'édition publique (`coord-public`) reçoit la même arborescence par propagation, après fusion privée, sur décision du pilote.

Versions publiées ici :

- **v1.1.1** (18/12/2026) — positionnement en version courante, documentation complète, CI dédiée : [CHANGELOG.md](CHANGELOG.md).

- **v1.1.0-raccord** (15/12/2026) — raccord durci (SPEC-COORD-A2A-RACCORD-01 v0.6, arbitrages pilote) : [RELEASE-NOTES-v1.1-raccord.md](RELEASE-NOTES-v1.1-raccord.md). Base : merge `a242beae` (PR #32).
- **v1.0** — socle initial consolidé (M-COORD-A2A-CONSOL-01, spec `docs/spec-coord-a2a-v1.0.md` figée) : [RELEASE-NOTES-v1.0.md](RELEASE-NOTES-v1.0.md).

La relation entre ce module autonome et les sources de développement du monorepo (`a2a/`) est documentée dans [PROVENANCE.md](PROVENANCE.md) : toute divergence doit être corrigée dans la source, jamais ici, et chaque version publiée est vérifiée byte-exact.

## Overview (English)

**coord-a2a** is the standalone, self-contained Go module of the COORD
multi-agent orchestration project that speaks A2A: a client rail
(delegation, follow-up, idempotence, pilot-only resolution), a mutualisable
A2A server socle, a supervised subprocess runner, provider inference agents
(Mistral, Anthropic, OpenAI, Gemini), the `coord-agent` CLI, and a
live-directory client for Coord Lang v0.7. It builds and passes its full
test suite with **Go 1.27+ alone**: no engine, no keys, no network
(fakes/loopback only, zero cost). See `PROVENANCE.md` for the exact
relationship with the COORD monorepo. Documentation below is in French.

## Le module (français)

Module Go **unique** rassemblant tout ce qui parle A2A « en langage COORD » :
le **rail client** (M-COORD-RAIL-01, #50) et le **socle serveur + agents**
(M-COORD-LLM-03/04/05), consolidés par M-COORD-A2A-CONSOL-01 (#73, spec
`docs/spec-coord-a2a-v1.0.md` FIGÉE). Un seul point d'entrée, une frontière
publique claire, une CI unique, une documentation unifiée. Depuis v1.1, le module embarque
en outre le RACCORD DURCI (limites chiffrées, phases d'émission, durabilité vérifiée,
auto-réception OU, registres des participants D-1/D-2) — voir la section dédiée.

## Architecture en deux couches

| Couche | Contenu | Dépendances |
| --- | --- | --- |
| **Noyau (autonome)** | `rail.go`, `factices.go`, `socle/`, `runner/` | SDK `a2a-go/v2` v2.9.0 uniquement. RIEN du moteur. |
| **Agents (au-dessus)** | `mistral/`, `claudecode/`, `agents/`, `cmd/` | Noyau coord-a2a + API publique `connecteursapi` uniquement. |

Règles structurelles **testées** (`regles_imports_test.go`, preuve V-D) :

- **R1** — le noyau n'importe JAMAIS `coordengine/*` ;
- **R2** — la couche agents n'importe JAMAIS `coordengine/internal/*` ;
- **R3** — dans le monorepo COORD, le moteur (`coord/go`) n'importe que
  le noyau : le pont `go/internal/a2a` importe uniquement le paquet
  racine du rail. Dans ce dépôt public isolé (pas de moteur à côté), R3 est
  automatiquement SKIP par le test ;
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

## Raccord durci v1.1 (M-COORD-A2A-RACCORD-01)

Spécification : SPEC-COORD-A2A-RACCORD-01 v0.6 candidate (Drive 10-Coord-A2A),
arbitrages du pilote du 15/12/2026 intégrés. Ajouts ADDITIFS uniquement : aucun
comportement existant modifié, frontière publique inchangée.

Frontière publique ajoutée (fichier raccord.go) :

- NouveauRailDurci(ctx, baseURL, jeton, cheminRegistre, identite) — rail au client HTTP
  durci : délai 30 s, redirections 3x REFUSÉES (REDIRECTION_REFUSEE), réponses
  plafonnées 1 MiB sans troncature silencieuse (REPONSE_TROP_GRANDE), contrôle
  d'auto-réception à la construction.
- DeleguerDurci(ctx, action, charge, cle) — réservation durable AVANT le réseau
  (phase RESERVATION_OUVERTE, 0600 atomique), émission consignée au moment exact de
  l'émission (phase APPEL_EMIS), requestId de rattachement sur chaque délégation ;
  après crash, diagnostic exact remonté au pilote via NonResolues, résolution
  pilote uniquement, aucun renvoi automatique.
- VerifierDurete(ctx, idTache) — durabilité : GetTask immédiat, identifiant stable
  exigé (TACHE_NON_DURABLE fail-closed), validée AVANT toute projection d'état.
- VerifierAutoReception(destURL, agentID, identite) — critère OU : même URL de
  service, même agentId ou même identité TLS, chacun suffisant au
  REFUS_AUTO_RECEPTION.
- RegistreParticipants — arbitrages D-1/D-2 du pilote : classification
  FACTURABLE / NON_FACTURABLE à champ libre (bascule FACTURABLE REFUSÉE sans
  voûte armée, champ vide signalé CLASSIFICATION_IMPLICITE), conservation des
  corps opt-in à justification obligatoire, chiffrés AES-GCM au repos, nommés
  par empreinte SHA-256, journal des bascules (avant/après/horodatage).

Batterie dédiée : raccord_test.go (R1..R9). Factices et boucle locale uniquement, 0 EUR.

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
| `agents/` | Agents d'inférence par fournisseur (Mistral, Anthropic, OpenAI, Gemini) via l'API publique `connecteursapi` |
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
10. (v1.1) Phases d'émission distinctes et durables : réservation avant réseau,
    émission consignée au moment de l'émission ; diagnostic exact après crash.
11. (v1.1) Durabilité vérifiée par GetTask immédiat AVANT toute projection
    d'état ; auto-réception critère OU refusée.
12. (v1.1) Paramètres D-1/D-2 : bascules réservées au pilote, journalisées,
    fail-closed (FACTURABLE exige la voûte armée ; conservation exige
    justification).

## Différences vs monorepo COORD

Ce dépôt est la publication AUTONOME du module `a2a/` du monorepo COORD
(main `87e7bfe`). Différences explicites :

1. **Chemin de module** : `github.com/dbouzon/coord-public/coord-a2a` (racine), imports
   en conséquence ; aucun `replace` — le module se compile seul.
2. **Couche connecteurs** : la fermeture minimale de la couche connecteurs
   du moteur (fail-closed : bornes, tarifs, expurgation des secrets,
   idempotence) est COPIÉE ici (`internal/connecteurs` +
   `internal/adaptateurs`, stdlib seule) et exposée par le pont local
   `connecteursapi`. La voûte monétaire TX1/TX2 de l'orchestrateur n'est
   PAS incluse. Voir `PROVENANCE.md`.
3. **Bus serveur absent** : le bus Coord Lang (`cmd/bus-v06`) et
   l'orchestrateur vivent dans le moteur COORD, non publié ici.
4. **Tests E2E auto-sautés** : `annuaire/e2e_bus_test.go` (contre le vrai
   bus) et R3 (pont moteur) se SKIPENT proprement quand le monorepo n'est
   pas présent à côté ; dans le monorepo complet ils s'exécutent.
5. **CI** : les workflows GitHub du monorepo ne sont pas republiés.

Pour un usage en production AVEC le moteur COORD (missions, verdicts,
gouvernance humaine), se référer au projet COORD.

## Qualification

```sh
go vet ./...
go build ./...
go test ./...                          # M1..M6, S11..S20, Claude Code, règles R1..R4
go run ./cmd/coord-agent -demo-local   # cycle complet factice, 0 €
```

- Recette du rail : `rail_test.go` (M1..M6 : idempotence, mapping fermé des
  états, sécurité jeton/loopback/registre 0600, reprise + résolution pilote).
- Recette d'intégration moteur et CI : dans le monorepo COORD (non republiés).
- Le test E2E annuaire contre le vrai bus se SKIP dans ce dépôt isolé
  (comportement affiché SKIP) ; la couverture du client reste assurée par
  `annuaire/annuaire_test.go`.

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


## Adoption du socle commun coord-commun (17/12/2026)

Dans le cadre de M-COORD-COMMUN-01 (qualification J5), le verrou POSIX du
paquet claudecode (flock EXCLUSIF NON BLOQUANT) est délégué au noyau
commun `coordcommun.VerrouillerFichier` / `DeverrouillerFichier`
(coord-commun v0.3.2). Sémantique inchangée : un registre déjà tenu est
REFUSÉ fail-closed, jamais une attente indéterminée (CC-CONCUR2). Le
verrou Windows LockFileEx reste local (sur-ensemble documenté ; son
adoption relève d'une décision du pilote). Le `go.mod` du module
requiert `github.com/dbouzon/coord-public/coord-commun-v0.3` avec un `replace`
monorepo local.

## Notices de licences tierces

| Dépendance | Version | Licence |
| --- | --- | --- |
| `github.com/a2aproject/a2a-go/v2` | v2.9.0 | Apache-2.0 |
| `golang.org/x/sys` | v0.49.0 | BSD-3-Clause |

Ce module est distribué sous **AGPL-3.0-only** (voir `LICENSE`).
