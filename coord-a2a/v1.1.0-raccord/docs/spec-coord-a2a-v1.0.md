# SPEC-COORD-A2A-01 — Module coord-a2a : consolidation du rail et des agents A2A

**Version :** v1.0 FIGÉE
**Date :** 11/12/2026
**Auteur :** Mistral (Vibe) — relectures indépendantes OpenAI (PLAN_ACCEPTE tour 2) et Gemini (PLAN_ACCEPTE tour 1), relecture du pilote
**Statut :** **FIGÉE par le pilote le 11/12/2026.** Base : main `4c9a536` (vérifié : aucun changement de `a2a/`, `a2a-agent/` ni `go/internal/a2a/` depuis `a6ad38e`, sha critiques identiques). Codage délégué à **Vibe Code** sur la branche `mission/coord-a2a-consol-01`. Issue : https://github.com/dbouzon/coord/issues/73

Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only

## 1. Objet et motivation

COORD possède aujourd'hui DEUX modules Go autonomes liés au protocole A2A :

- `coord/a2a/` (M-COORD-RAIL-01, #50) : le **rail A2A client** — délégation, suivi, annulation, reprise, idempotence vers des agents A2A v1.0. 426 l. (`rail.go`) + 379 l. (`factices.go`) + tests. Ne dépend de RIEN du moteur. Dépendance SDK `a2a-go/v2` v2.9.0 confinée.
- `coord/a2a-agent/` (M-COORD-LLM-03 et suivantes) : le **socle serveur A2A** (`socle/`), le superviseur de sous-processus (`runner/`), l'agent Mistral deux voies (`mistral/`), l'agent Claude Code (`claudecode/`, registre de sessions), les agents d'inférence (`agents/`, dépend de l'API publique `coordengine/connecteursapi`), les CLI (`cmd/coord-agent`, `cmd/vibe-factice`, `cmd/claude-factice`). Environ 5 600 l.

Le pilote décide de les **unifier en un module unique `coord/a2a/`** (« coord-A2A ») : un seul point d'entrée pour tout ce qui parle A2A « en langage COORD », frontière publique claire, CI unique, documentation unifiée — tout en conservant strictement les invariants de sécurité déjà qualifiés.

**Hors périmètre :** aucun changement fonctionnel du rail, des agents ou du moteur ; aucun appel réel facturable ; pas de nouvel agent ; pas d'exposition réseau au-delà du loopback ; MCP inchangé ; pas de modification du protocole COORD (N-01..N-20).

## 2. Invariants de sécurité (repris à l'identique, non négociables)

1. Aucun second orchestrateur : le rail ne crée aucune mission, ne délivre aucun verdict, ne modifie aucun état mission. COORD reste l'autorité (SEC-01).
2. Identifiant de tâche A2A durable exigé (`TACHE_NON_DURABLE` au refus).
3. Résultat capturé à l'envoi, persisté avant retour ; registre durable atomique 0600, jeton jamais dans le registre.
4. Contrat d'artefact strict `{jetons, texte}` (`JETONS_INCONNUS`, `REPONSE_VIDE`).
5. Boucle locale uniquement (`APPEL_REEL_NON_AUTORISE` hors loopback) ; HTTPS distant documenté, non activé.
6. Jeton agent A2A DISTINCT du token console pilote ; tâches incertaines à la résolution du PILOTE exclusivement (`ResoudrePilote`), aucun retry automatique, jamais de second débit.
7. Liste blanche d'environnement du sous-processus, expurgation des secrets (`sk-`, `AIza`, `gh?_`, `xoxb-`), codes de sortie fermés 0/1/2/3, `export.json` fail-closed.
8. Aucune clé API dans le module ; configurations réelles hors repo.
9. 0 € sur toute la mission : tests et recettes en mode factice/loopback uniquement.

**Vérification des invariants APRÈS consolidation.** Les invariants ne reposent pas sur la seule relecture : ils sont vérifiés mécaniquement et contradictoirement :

- **V-A (tests SEC-01 rejoués)** : les batteries contradictoires existantes du moteur — `sec01_attaque_test.go` (15 tests) et `sec01_pilot_test.go` (7 tests) — sont rejouées sur la branche consolidée. Elles couvrent le pont `go/internal/a2a`, qui est la SEULE surface par laquelle le rail touche au moteur : si la consolidation ne change pas le pont (C2, byte-identique), ces tests prouvent que le mandataire d'une IA ne peut pas créer/autoriser/reprendre/clôturer une mission au travers du rail consolidé.
- **V-B (recettes du rail inchangées)** : `rail_test.go` M1..M6 (idempotence, mapping fermé des états, sécurité jeton/loopback/registre 0600, reprise et résolution pilote) : rejouées PASS à l'identique (C3).
- **V-C (recettes agents inchangées)** : S11..S20 (socle/Mistral/Vibe CLI) et batterie Claude Code, y compris tests d'expurgation de secrets et de liste blanche d'environnement du `runner/`.
- **V-D (tests de non-import R1..R4)** : l'architecture en couches est un invariant testé (§3), pas une intention.
- **V-E (traçabilité)** : chaque contrôle V-A..V-D est consigné dans le rapport de qualification avec son empreinte sha256 ; la matrice invariants (§2) ⇔ preuves (V-A..V-D) figure dans le rapport de mission. Un invariant sans preuve mécanique exécutée est réputé NON VÉRIFIÉ (fail-closed).

## 3. Architecture cible

Module unique `coord/a2a/` (module Go `github.com/dbouzon/osnias-clearing/coord/a2a`), organisé en deux couches explicites :

| Couche | Contenu | Dépendances |
| --- | --- | --- |
| **Noyau (autonome)** | `rail.go` (rail client), `factices.go`, `socle/` (socle serveur A2A), `runner/` (superviseur de sous-processus) | SDK `a2a-go/v2` uniquement. RIEN du moteur. |
| **Agents (au-dessus)** | `mistral/`, `claudecode/`, `agents/` (inférence), `cmd/` (CLI) | Noyau coord-a2a + API publique `coordengine/connecteursapi` uniquement. |

Règles structurelles :

- **R1 — Le noyau n'importe JAMAIS** `coordengine/*` (test automatisé de non-import).
- **R2 — La couche agents n'importe JAMAIS** `coordengine/internal/*` (déjà le cas aujourd'hui : uniquement `connecteursapi`).
- **R3 — Le moteur `coord/go` n'importe que le noyau** : `go/internal/a2a` (pont) continue d'importer le rail à l'identique ; la couche agents reste inaccessible au moteur.
- **R4 — Dépendances croisées interdites entre paquets du noyau et paquets agents** (le SDK reste confiné au module, aucun type SDK re-exporté hors frontière publique actuelle : `Executable`, `NouveauRail`, etc.).

**Conséquence acceptée** : le module consolidé a un `go.mod` unique qui référence `coordengine` (via `replace coordengine => ../go`) pour la couche agents ; le moteur référence le module consolidé via `replace ... => ../a2a`. Les cycles de MODULES sont permis par Go (seuls les cycles de PAQUETS sont interdits) ; les règles R1..R3 garantissent qu'aucun cycle de paquets n'apparaît (test automatisé, V-D).

**Arbitrage Q1 — ACTÉ par le pilote le 11/12/2026 : module UNIQUE avec règles R1..R4 testées.** Motifs : (a) le SDK reste confiné, (b) l'autonomie du noyau est garantie par V-D et non par une frontière de go.mod, (c) un sous-module go.mod séparé dupliquerait go.sum et la CI pour un bénéfice d'isolation équivalent aux tests de non-import.

## 4. Plan de déplacement (fichiers)

| Source (aujourd'hui) | Cible |
| --- | --- |
| `a2a/rail.go`, `a2a/factices.go`, `a2a/rail_test.go`, `a2a/ti06b_test.go`, `a2a/README.md` | `a2a/` (racine du module consolidé) |
| `a2a-agent/socle/` | `a2a/socle/` |
| `a2a-agent/runner/` | `a2a/runner/` |
| `a2a-agent/mistral/` | `a2a/mistral/` |
| `a2a-agent/claudecode/` | `a2a/claudecode/` |
| `a2a-agent/agents/` | `a2a/agents/` |
| `a2a-agent/cmd/*` | `a2a/cmd/*` |
| `a2a-agent/README.md` | fusionné dans `a2a/README.md` (sections Rail / Socle / Agents) |

- Le chemin d'import du rail est INVARIANT (`github.com/dbouzon/osnias-clearing/coord/a2a`) : le pont moteur `go/internal/a2a` ne change pas d'un octet.
- **Vérification CI du chemin invariant** : un step CI dédié « invariance pont » compare `go/internal/a2a/adaptateur.go` au SHA-256 épinglé `e758d93689fde49352fba6c78a489036f5428258d90962bbc98c3c858928181e` (base main `a6ad38e`) ; tout écart échoue la CI. Complété en local par le contrôle C2 (diff byte à byte contre main avant push).
- Les paquets déplacés changent de chemin d'import (`coord/a2a-agent/X` → `coord/a2a/X`) : mise à jour des imports dans les fichiers concernés et dans les tests du module ; vérification `grep` exhaustive avant build (cf. §7).
- `go.mod` consolidé : `go 1.27`, dépendances `a2a-go/v2 v2.9.0`, `golang.org/x/sys`, `coordengine` (couche agents, replace local). Un seul `go.sum`.
- Le répertoire `a2a-agent/` est SUPPRIMÉ en fin de mission (aucun doublon laissé).
- CI : l'inventaire initial doit vérifier si `.github/workflows/coord-go-ci.yml` référence `a2a-agent` en dur (adaptation si oui, rien si non), et confirmer que le job couvre le module consolidé ET le moteur ET le pont.

## 5. Étapes de la mission

1. **Inventaire de référence** : HEAD main, batteries de base rejouées (Python historiques, Go vecteurs/démo, tests a2a et a2a-agent, tests SEC-01 du moteur) ; empreintes sha256 des sorties consignées. *(ACCOMPLI le 11/12/2026 sur main `a6ad38e` : a2a OK, a2a-agent OK, moteur build OK + tests 21 ok / 0 FAIL ; `go/internal/a2a/adaptateur.go` (185 l.) = `e758d93689fde49352fba6c78a489036f5428258d90962bbc98c3c858928181e` ; `a2a/rail.go` = `f51ce15b8125fd4d6bfccb741e0f7b26b17db47c78294d1b259f4391bcddfb88`.)*
2. **Déplacement consolidé** sur branche `mission/coord-a2a-consol-01` (depuis main) : déplacements purs, `go.mod`/`go.sum` consolidés, imports mis à jour, README unifié, règles R1..R4 + tests de non-import ajoutés, step CI « invariance pont » ajouté.
3. **Qualification** : `go vet/build/test` sur le module consolidé ET le moteur (dép. du rail) ; recettes `rail_test.go` (M1..M6), recette a2a-agent S11..S20 et agent Claude Code inchangées et PASS ; démos `-demo-local` (coord-agent, vibe-factice, claude-factice) exit 0 ; tests SEC-01 du moteur rejoués PASS (V-A) ; non-régression byte-identique des empreintes de l'étape 1.
4. **Vérification des invariants** : matrice §2 ⇔ preuves V-A..V-D dressée, chaque ligne pointée vers le test exécuté et son empreinte ; toute ligne sans preuve = NON VÉRIFIÉ, mission en échec (fail-closed). La matrice figure dans le rapport de qualification.
5. **PR + réception** : PR vers main, réception indépendante OpenAI ancrée au SHA (la relecture formelle C6 = vérification point par point de la matrice V-A..V-D par le réceptionnaire, avec verdict explicite par invariant), fusions/clôtures réservées au pilote.
6. **Comptes rendus** : Drive 02-Missions-et-decisions ; addendum issue GitHub.

## 6. Critères de réception

- C1 : un seul module `coord/a2a`, `a2a-agent/` supprimé, aucun fichier dupliqué.
- C2 : le pont moteur `go/internal/a2a` byte-identique (chemin d'import du rail inchangé), vérifié en local ET par le step CI « invariance pont ».
- C3 : toutes les recettes existantes PASS à l'identique (aucune sémantique modifiée) ; empreintes identiques à l'étape 1.
- C4 : règles R1..R4 vérifiées par tests automatisés permanents (non-régression durable).
- C5 : CI verte multi-OS + race detector + step « invariance pont ».
- C6 : invariants §2 vérifiés par la matrice V-A..V-D (preuves mécaniques + empreintes) et relus point par point par le réceptionnaire, verdict explicite par invariant dans la réception.
- C7 : README consolidé (frontière publique, invariants, isolation, qualification, cartographie complète agents/CLI y compris Claude Code), licence AGPL-3.0-only, mentions Copyright/ORCID.

## 7. Risques et mitigations

- **Cycle de paquets** latent lors du déplacement (agents ⇄ noyau) : règles R1..R4 + tests ; le build Go refuse tout cycle.
- **Divergence de fidélité** lors du déplacement (leçon des migrations précédentes) : déplacements par `git mv` sur le VPS (git y est disponible), pas de recopie manuelle ; contrôle sha256 avant/après ; aucun fichier réécrit de mémoire.
- **Erreurs de mise à jour des imports** : procédure fail-fast en trois contrôles : (1) `grep -rn 'a2a-agent'` AVANT le build — zéro référence résiduelle exigée ; (2) `go build ./...` sur le module consolidé ET le moteur échoue à la moindre référence manquante (aucun échec silencieux) ; (3) `go vet` relit les imports morts. Toute erreur d'import est corrigée à la racine (chemin source de vérité), jamais par `sed` aveugle multi-fichiers ; en cas d'échec répété, retour arrière du commit (le déplacement est un commit atomique unique, aisément revertible).
- **Oubli d'un référent** : balayage `grep -rn 'a2a-agent'` final exigé (code, workflows CI, documentation, scripts ops) avant PR.
- **go.sum consolidé** : régénéré par `go mod tidy` uniquement, diff relu (aucune dépendance ajoutée).
- **Reset sandbox** : tout l'état de travail vit sur le VPS (branche + bare), jamais uniquement en local sandbox.

## 8. Historique des relectures

- **Critique v0.1 — OpenAI (gpt-4o-2024-08-06, session `m-coord-a2a-consol-01`, relais VPS, 11/12/2026) : A_CORRIGER.** (1) BLOQUANT — vérification des invariants SEC-01 après consolidation non spécifiée → preuves V-A..V-E (§2) et étape 4 (§5) ; (2) NON_BLOQUANT — contrôle CI du chemin d'import invariant → step CI « invariance pont » (§4) ; (3) NON_BLOQUANT — étape de vérification des invariants dans le déroulé → étape 4 (§5) ; (4) NON_BLOQUANT — formalisation de la relecture C6 → verdict explicite par invariant dans la réception (§5, §6) ; (5) NON_BLOQUANT — gestion d'erreur des mises à jour d'imports → procédure fail-fast 3 contrôles (§7). Réponses aux questions ouvertes : Q1 les deux positions défendables ; Q2 socle distinct conservé ; Q3 cartographie complète documentée (C7).
- **Critique v0.2 — OpenAI, tour 2 : PLAN_ACCEPTE.** 5 points résiduels marqués NON_VERIFIABLE par nature (exécution future, à prouver à la qualification).
- **Relecture croisée v0.2 — Gemini (`gemini-3.5-flash-lite`, rail llmbridge du VPS, 11/12/2026) : PLAN_ACCEPTE tour 1, aucun point.** Avis d'architecture favorable (couches R1..R4 rigoureuses, preuves V-A..V-E, matrice SEC-01, exploitation VPS contraint couverte).
- **Relecture du pilote (11/12/2026)** : v0.2 cohérente et prête pour validation sous réserve d'un nettoyage éditorial léger avant figaison et de l'arbitrage final sur Q1 → **v0.3** : nettoyage éditorial et arbitrage Q1 ACTÉ (§3).
- **Figeage : v1.0 FIGÉE par le pilote le 11/12/2026** (« Ok 1 et 2, codage est pour Vibe Code »). Base main `4c9a536` (vérifiée sans changement des modules A2A depuis `a6ad38e`), branche `mission/coord-a2a-consol-01`, issue #73. Les fichiers du repo sont la source de vérité pour l'exécution ; la présente spec est le contrat à respecter.
