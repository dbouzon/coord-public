# Coord Pivot — adaptateur interne du moteur vers une API LLM (M-COORD-PIVOT-01)

Documentation de l'adaptateur interne (lot P3, spec v0.5 §9). Le pivot est un
adaptateur **interne** : appelé par le hub uniquement, depuis des flux de
gouvernance habilités (`plan`, `preuve`). Il n'est pas un participant Coord Lang
adressable, il n'y a ni annuaire ni trame CLRC/6, le registre gelé v1.0 est
intouchable.

## Périmètre et invariants

- **Profil fermé `openai-chat-v1`** : la requête canonique n'accepte que
  `messages`, `temperature` (0-2) et `max_tokens` (>0). Le `model` est imposé
  par le profil de confiance, jamais par la requête ; `stream`, `tools`,
  `tool_choice`, `n`, `logprobs` et tout champ inconnu sont rejetés.
- **Sortie = donnée opaque** : le texte du modèle est une proposition. Aucun
  parseur n'en extrait d'instruction ; le pivot ne peut pas muter la machine
  d'états du hub ; seule une action explicitement autorisée du pilote ou de
  l'acteur prévu change l'état.
- **Fail-closed partout** : toute vérification échouée court-circuite les
  suivantes ; un registre, une voûte ou un manifeste d'autorisations corrompu
  interdit tout appel.
- **Aucun secret dans le dépôt** : les clés vivent dans des fichiers de
  confiance locaux (0600, liens symboliques refusés).

## Paquets

| Paquet | Rôle |
| --- | --- |
| `go/internal/pivot` | Adaptateur : fonction `P` (synchrone), `PFlux` (SSE, P2), validation de requête/réponse, sécurité HTTP |
| `go/internal/pivothub` | Raccordement réel : hub durable, voûte monétaire, verrou multi-processus, matrice de résolution |
| `go/internal/persist` | Écriture atomique avec points de crash normalisés |
| `go/internal/jcs` | Canonisation JSON (RFC 8785) |

## Fonction `P` (ordre fail-closed, spec §2)

1. Profil de confiance — `E_PROFIL_INCONNU`.
2. Registre interne : profil enregistré ET flux habilité pour le demandeur —
   `E_ANNEXE_REFUSEE`.
3. Idempotence (empreinte = sha256 de flux + profil + requête canonique) :
   rejeu identique → réponse enregistrée ; empreinte différente → `E_REJEU` ;
   en cours → `E_EN_COURS`.
4. Requête canonique — `E_PAYLOAD`.
5. Budget : entrée hors borne = rejet (jamais de plafonnement silencieux),
   plafond de sortie TOUJOURS envoyé au fournisseur, réservation conservative
   arrondie au centime supérieur — `E_POLICY`/`E_PAYLOAD`.
6. Appel HTTP unique (§4) ; notification `EMIS` durable AVANT l'appel.
7. Validation à deux niveaux (structurelle puis sémantique :
   `total = prompt + completion`, model conforme) — `E_PAYLOAD`.
8. Normalisation, enregistrement `RECU`, règlement au réel conservateur
   borné par la réservation.

## Hub et machine d'états (P1b)

États persistés : `RESERVE → EMIS → RECU → CLOTURE`, plus `ANNULE`
(échec prouvé avant émission, rejeu permis).

- `EMIS` est écrit durablement **avant** l'appel réseau (preuve d'envoi) : un
  crash ensuite laisse une issue inconnue conservée, jamais rejouée.
- **Voûte monétaire** en centimes entiers : réservation avant émission,
  plafond global liant (la valeur du fichier n'est qu'une trace d'audit),
  règlement final idempotent, rapprochement à 72 h (défaut), l'incertitude
  est payée.
- **Verrou fichier exclusif** (flock) multi-processus ; verrou occupé =
  `E_EN_COURS`, jamais d'attente infinie, jamais d'appel hors verrou.
- **Matrice de résolution** : échec avant émission → libération ; émis sans
  réponse certaine → rapprochement (issue inconnue) ; réponse valide →
  règlement borné par le grant ; usage/relevé > réservation → plafonnement au
  grant + incident d'exposition.
- **Matrice de crashes** vérifiée point par point (`apres_reserve`,
  `apres_emis`, `apres_recu`, `avant_reglement`, `avant_cloture`).
- Journal `ndjson` sans contenu de requête ni secret.

## Flux SSE texte seul `PFlux` (P2)

- Habilitation explicite du profil (`flux_sse`), faux par défaut.
- Schémas des chunks **fixés avant lancement** (`schemas/chunk-*.schema.json`,
  empreintes au manifeste, vérifiées par test et en CI).
- Contrat fermé : chunks delta (texte seul) → UN chunk terminal → UN chunk
  d'usage (requis si facturable) → marqueur `[DONE]`. Champs `event:`,
  `id:`, `retry:` hors contrat rejetés ; commentaires ignorés.
- EOF prématuré = erreur ; `[DONE]` absent = rejet ; annulation coopérative
  par contexte (la progression ne transporte qu'un nombre d'octets, jamais de
  contenu) ; silence inter-chunk > `timeout_ms` = `E_TIMEOUT` ; texte accumulé
  hors borne = abandon.
- Le texte complet n'est publié qu'APRÈS validation intégrale : aucun
  fragment intermédiaire ne quitte le pivot.

## Sécurité HTTP (§4)

URL du profil seule (https, exception factices localhost, sans
query/userinfo/fragment) ; redirections interdites ; DNS épinglé
anti-rebinding/TOCTOU (toutes les réponses A/AAAA vérifiées, plages non
globales refusées y compris ULA IPv6 et IPv4-mappées, dialer épinglé, nom
conservé pour TLS/SNI) ; Content-Type exigé ; bornes appliquées après lecture ;
clé 0600 sans lien symbolique ; proxy système ignoré.

## Codes et `ref` (§7)

Codes internes uniquement (`E_PROFIL_INCONNU`, `E_ANNEXE_REFUSEE`,
`E_EN_COURS`, `E_REJEU`, `E_PAYLOAD`, `E_POLICY`, `E_TIMEOUT`,
`E_ISSUE_INCONNUE`), jamais transmis sur le fil. Le rejet CLRC/6 ne porte que
`t` et `ref` ; `ref` est opaque et stable, résolu par le journal local du hub
auprès d'un destinataire autorisé. Aucun nouveau code/opcode wire.

## Contrat de profil

Voir `contrat-profil.md` (même répertoire). **Aucun profil de confiance de
déploiement n'est publié dans ce dépôt** : la mise en service d'un profil réel
est une décision du pilote.

## Lotissement et statut

| Lot | Contenu | Statut |
| --- | --- | --- |
| P1a | Faisabilité, dépendances injectées, factices déterministes | Livré (PR #23), stress P1-P9 reçu jusqu'à P9 |
| P1b | Raccordement réel hub/voûte, verrou, matrice de crashes, multi-processus | Livré (PR #26) |
| P2 | Flux SSE texte seul, schémas de chunks fixés | Livré (PR #27) |
| P3 | CI, documentation, contrat de profil | Livré (PR #28) |

Vérification locale :

```sh
cd go
go vet ./internal/pivot/ ./internal/pivothub/ ./internal/persist/ ./internal/jcs/
go test -race -count=1 ./internal/pivot/ ./internal/pivothub/ ./internal/persist/ ./internal/jcs/
cd internal/pivot/schemas && sha256sum -c manifeste.json
```

Aucun test n'utilise le réseau externe : serveurs factices déterministes sur
127.0.0.1 uniquement. Licence : AGPL-3.0-only + option commerciale, copyright
Denis Bouzon (ORCID 0009-0007-8894-8902).
