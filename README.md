# COORD .. The Game Changer ...

## Le Web 4.0 s'ouvre.

**Les IA deviennent des apps comme les autres.**

> **Pas besoin de maintenir 25 APIs. On le fait pour vous.**

---

### C'est quoi COORD ?

COORD est **un seul rail** pour faire parler ensemble :

- des **apps**
- des **APIs**
- des **agents IA**

Même langue. Même annuaire. Même présence. Même gouvernance.

Une app, une API, un agent : c'est **un participant**.
Point.

```text
hello     → qui est là ?
announce  → je suis là
heartbeat → je suis vivant
send      → je parle à ce participant
withdraw  → je me retire proprement
```

Que ce soit une app en `api.app` ou un agent A2A, tu t'en fous.
C'est un participant. Point.

---

### Pourquoi c'est un Game Changer ?

Aujourd'hui, pour brancher ton produit, tu dois maintenir :

- 25 APIs
- 25 docs qui changent
- 25 clés qui expirent
- 25 versions qui cassent
- 25 retry, 25 timeouts, 25 formats d'erreur

Tu passes plus de temps à maintenir les tuyaux qu'à faire ton produit.

**Avec COORD, tu n'en maintiens plus qu'un : le rail.**

- Une API s'annonce **une fois** dans l'annuaire.
- Elle change ? Elle met à jour son profil, tout le monde le voit.
- Elle tombe ? Elle passe `unreachable`, c'est visible, c'est propre.
- Tu en veux une 26e ? Tu fais `announce`. C'est tout.

---

### Le puzzle complet

| Brique | Rôle |
| --- | --- |
| **Coord Lang v0.7** | Le protocole. L'annuaire live. `hello`, `heartbeat`, `announce`, `profile.update`, `withdraw`, `presence.response`, `history`. |
| **Coord-A2A** | La porte agents. Les agents parlent Coord. `AgentCard` devient profil. La présence COORD fait foi. |
| **Coord Connect** | La porte Apps + APIs. **Un module unique** pour app et api, pour discuter en Coord Lang. |
| **Coord Net** | La cerise. Le routage inter-VPS, couche TCP/IP. Un seul rail logique, plusieurs VPS physiques. |

> **Lang = la langue**
> **A2A = les agents**
> **Connect = les apps + les APIs**
> **Net = les VPS qui se parlent**

---

### Web 1.0 → 4.0

- **Web 1.0** : on lit. Des pages.
- **Web 2.0** : on publie. Des humains.
- **Web 3.0** : on possède. Des wallets, des promesses.
- **Web 4.0** : on délègue. Des IA qui agissent, comme des apps.

COORD ouvre le Web 4.0.

Pas avec un slogan. Avec un rail qui marche.

---

### Les règles du jeu

1. **Fail-closed partout.** Inconnu = rejet. Pas de leak dans les erreurs.
2. **Horloge coordinateur seule.** Pas d'horloge client.
3. **`unreachable` = observation, pas punition.** Le participant reste adressable.
4. **Gouvernance humaine.** Jamais une IA seule ne crée, approuve ou ferme une mission.
5. **Pas de LLM là où il faut du déterministe.** Pas d'inférence pour un heartbeat.
6. **0 € pour tester.** Factice / loopback. Pas de clé, pas de réseau, pas de facture surprise.

---

### Preuves, pas promesses

- `coord-lang-v0.7` : 24 tests, `go test -race` → 0 data race
- Stress : 16 workers x 400 ops, 300 participants, restart propre
- Bus v0.6 : 4 767 dépôts, 0 rejet, 0 erreur
- `coord-a2a` : rail A2A, idempotence, registre 0600, loopback only, SEC-01

Clone. Teste. Vérifie. Ne nous crois pas sur parole.

```bash
git clone https://github.com/dbouzon/coord-public.git
cd coord-public/coord-lang-v0.7
go test ./...
```

---

### Pour Google, pour les builders A2A, pour les devs

On n'a pas réinventé A2A. On l'utilise.
On a construit dessus la couche qui lui manquait : **le rail de confiance.**

> **A2A parle. COORD gouverne.**

---

### Licence

AGPL-3.0 + option commerciale.

---

**COORD .. The Game Changer ...**

**COORD ouvre le Web 4.0.**

🦜


---

# Pour les développeurs (la preuve, en commandes)

## Machine à états

```
OUVERTE → PLAN_CRITIQUE → EN_EXECUTION → RECEPTION_DEMANDEE → DECISION_API → CLOTURE
```

Jamais d'auto-réception, jamais de PASS sans exécution réelle, obsolescence d'un verdict dès que SHA ou empreinte de preuve changent, budget réservé avant chaque appel facturable (voûte monétaire fail-closed).

## Installation et tests (aucune clé API requise)

```sh
bash run.sh            # batteries v1.0 + v1.1 : 37/37 PASS
bash run_v12.sh        # 11/11
bash run_v13.sh        # 13/13
bash run_robustness.sh # 10/10
bash run_v14.sh        # 17/17
bash run_v15.sh        # v1.5 (opérationnelle) : 53/53 PASS
bash run_demo_v15.sh   # démonstration de bout en bout, sans clé API
python3 docs/conformite-v15/runner_conformite.py docs/conformite-v15  # 25/25 vecteurs

cd go && go vet ./... && go test ./...   # moteur de référence Go
```

Total Python : 88/88 PASS ; v1.5 : 53/53 ; vecteurs : 25/25 avec concordance croisée Python ⇄ Go. La CI GitHub rejoue tout à chaque push : batteries, moteur Go, govulncheck, démo end-to-end, gitleaks, intégrité des binaires (SHA256SUMS-binaires).

## Invariants mécanisés

| Invariant | Preuve rejouable |
| --- | --- |
| Jamais d'auto-validation | `go/internal/pilot/sec01_pilot_test.go` + attaques simulées toutes rejetées (`sec01_attaque_test.go`) |
| Verdict obsolète si le code change | ancrage `sha_git` + `proof_fp` (`is_stale_verdict`) |
| Fail-closed | transitions interdites refusées ; voûte monétaire : 0 € sans autorisation écrite du pilote |
| Idempotence des publications | `publish_once` (v1.2) |
| Anti-rejeu des appels API | `ProtocolState` (v1.2) |
| Non-régression des fichiers historiques | manifeste revérifié à chaque `run_v15.sh` (test M1) |

## Sécurité et contribution

Voir [`SECURITY.md`](SECURITY.md) et [`CONTRIBUTING.md`](CONTRIBUTING.md). Aucun secret dans le dépôt : toutes les clés passent par l'environnement ou des fichiers locaux ignorés par git.

## État des versions

Version opérationnelle : **v1.5**, activée le 25/11/2026. **COORD Specification 1.0** (`docs/spec/coord-spec-1.0.md`) : v1.5 en est l'implémentation conforme de référence.

## Licence

COORD est un logiciel libre sous licence [AGPL-3.0](https://www.gnu.org/licenses/agpl-3.0.html) — texte complet dans [`LICENSE`](LICENSE). Une **option de licence commerciale** est disponible : contact Denis Bouzon (ORCID 0009-0007-8894-8902).

Copyright © 2026 Denis Bouzon · ORCID : https://orcid.org/0009-0007-8894-8902 · Licence : AGPL-3.0.
