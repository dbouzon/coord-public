# Coord Lang v0.7 — Annuaire live

**Coord Lang v0.7 « Annuaire live »** — [English](README.md) · [Changelog](CHANGELOG.md) · [Licence](LICENSE.md)

**Coord Lang v0.7 « Annuaire live »** est l'annuaire temps réel des participants du rail d'orchestration multi-agents COORD. Ce répertoire publie la SPEC figée, l'implémentation Go de référence, la suite complète de recettes d'acceptation et le rapport de stress de cette release.

> Statut : SPEC **figée** (v0.3, décision pilote) ; release **enregistrée frozen** au registre des versions (§14 de la SPEC v0.6, 11/12/2026). L'activation en production des paquets v0.7 est une décision pilote distincte : les registres d'exécution n'admettent v0.7 qu'en mode atelier pour l'instant. Licence : GNU AGPL-3.0.
> Provenance de l'implémentation de référence : merge commit `28aae6f6…34c4ff`, harnais de stress `bc716fc2…cda90`.

---

## Pourquoi v0.7

Avant v0.7, un développeur connectant une application à COORD ne pouvait pas demander : *qui est sur ce rail, et qui est réellement joignable maintenant ?* La v0.7 répond avec un annuaire live : applications et connecteurs IA publient un profil, maintiennent une présence authentifiée, et tout membre du rail peut consulter une carte cohérente et filtrée par permissions.

Tout est fail-closed : opérations, champs, filtres et types d'événements inconnus sont refusés ; les charges d'erreur ne divulguent jamais d'adresses, d'enregistrements cachés ni d'internes du système ; aucun secret, aucune charge de mission, aucun appel LLM, jamais.

## Opérations (profil `coord.directory.v1`)

| Opération | Rôle | Points clés |
|---|---|---|
| `hello` | Carte du rail | Filtres, options d'inclusion, pagination stable par snapshot (curseurs de 5 min liés au demandeur) |
| `heartbeat` | Présence périodique | Horloge serveur autoritaire, intervalle minimal d'un quart, 10/min par adresse |
| `announce` | Créer/modifier son profil | Adresses préprovisionnées uniquement, `participant_id` et révisions assignés par le serveur |
| `profile.update` | Modifier un profil | Verrou optimiste via `expected_profile_revision` |
| `withdraw` | Retrait volontaire | `disabled`, défis interrompus, historique conservé, réactivation opérateur uniquement |
| `presence.response` | Répondre à un défi | Léger, local, jamais facturable |
| `history` | Journal d'événements | Filtres période/participant/type, pagination |

Codes fonctionnels : `OK`, `PARTIAL`, `INVALID_REQUEST`, `NOT_AUTHORIZED`, `RATE_LIMITED`, `CURSOR_EXPIRED`, `PROFILE_REJECTED`, `STALE_PROFILE_REVISION`, `CHALLENGE_EXPIRED`, `NOT_FOUND`.

## Sémantique (points normatifs)

- **Machine de présence déterministe** : `registered → connected → stale → unreachable`, plus `disabled` / `revoked` réservés à l'opérateur. Restauration directe de `unreachable` vers `connected` sur tout signal authentifié valide — `stale` n'est jamais une quarantaine.
- **`unreachable` est une observation, pas une autorisation** : le participant reste adressable et ses opérations de profil restent permises ; les défis s'arrêtent après 24 h.
- **Défis légers** : fenêtre de réponse 5 s, une nouvelle tentative après 30 s, 2 tentatives max ; aucune inférence LLM, aucune action métier, aucun appel facturable.
- **Le heartbeat supplante un défi en cours** ; les actions opérateur supplantent toujours les heartbeats.
- **`RATE_LIMITED` n'a aucun effet d'état** : un heartbeat bridé ne rafraîchit jamais la présence.
- **`hello` stable par snapshot** : la première page fige la liste ordonnée et les profils ; la présence est servie fraîche par page ; les participants révoqués sont omis sans divulgation d'existence ; les curseurs sont liés au demandeur et expirent après 5 minutes.
- **Horloge coordinateur uniquement** : chaque transition et horodatage utilise l'horloge du coordinateur ; l'injection d'horloge est réservée aux tests et garantie par un test de non-régression.

## Démarrage rapide

```bash
git clone https://github.com/dbouzon/coord.git
cd coord-lang/v0.7
go test ./...     # 24 tests : unitaires + recettes d'acceptation SPEC + stress (hors ligne)
```

Le module est autonome : une seule dépendance (`modernc.org/sqlite`), aucun accès réseau, aucun appel LLM, aucune configuration requise pour lancer la suite.

Points d'entrée (paquet `annuaire`) :

- `annuaire.Nouveau()` — registre en mémoire ;
- `annuaire.Ouvrir(path)` — registre persistant (SQLite, tables `directory_*`, migrations idempotentes, durabilité write-through) ;
- `(a *Annuaire).TraiterDemande(payload, requestID, requester)` — point d'entrée du gestionnaire : les charges hors annuaire sont retournées intactes, le bus v0.6 conserve son comportement ;
- `(a *Annuaire).DefisEnAttente()` — évacue les défis sortants pour le runtime coordinateur.

## Contenu

| Chemin | Description |
|---|---|
| `docs/coord-lang-v0.7.md` | SPEC figée (v0.3, texte normatif français, validée par deux revues IA indépendantes) |
| `annuaire/` | Implémentation de référence + tests (recettes d'acceptation SPEC §11, stress) |
| `docs/stress-test-report.md` | Rapport de stress (concurrence, persistance, race detector, charge bus) |
| `docs/implementation.md` | Notes d'implémentation : provenance, périmètre, vérification de la suite |
| `docs/release-notes-v0.7.md` | Notes de release |

## Preuves de test

- `go test -race` sur tout le paquet : **24 tests, zéro data race** ;
- stress : 16 travailleurs concurrents × 400 opérations mixtes sur 300 participants, persistance SQLite concurrente avec redémarrage propre, 8 paginateurs en parallèle — tout vert (détails dans le rapport de stress) ;
- régression du bus v0.6 : 30 s de charge, 4 767 dépôts, 0 rejet, 0 erreur, ~160 dépôts/s — aucune régression.

## Gouvernance

COORD fonctionne sous gouvernance humaine : une IA ne crée, n'approuve ni ne clôture une mission seule ; fusions, immatriculation au registre des versions et activation en production sont des décisions du pilote. Cette release v0.7 est **figée** et enregistrée au registre des versions (§14 de la SPEC v0.6) par décision pilote, après recettes d'acceptation complètes (SPEC §11), campagnes de stress concurrentes et revues croisées par OpenAI et Gemini. L'activation en production des paquets v0.7 reste une décision pilote distincte (SPEC §13-14) : le registre d'exécution de chaque déploiement n'admet v0.7 qu'en mode atelier.

## Licence

Double licence : **GNU AGPL-3.0** — utilisation, étude, modification, redistribution ; toute œuvre dérivée servie sur un réseau doit publier ses sources — plus une **option de licence commerciale** pour une intégration à source fermée sans l'obligation de publication. Détails dans [LICENSE.md](LICENSE.md) ; contact : Denis Bouzon (ORCID 0009-0007-8894-8902) · coordbycoord@gmail.com.

Aucun secret, aucune donnée personnelle, aucune donnée client dans ce répertoire.
