# Coord Connect — SDK Go v0.6 (module autonome)

*[Version anglaise](README.en.md) · [Changelog](CHANGELOG.md) · [Licence](LICENCE.md).*

Module Go autonome `github.com/dbouzon/coord-public/coord-connect-v0.6` : il permet à une application de se raccorder au bus COORD (infos, demandes, consultation d'état) **sans dépendre du module Go du dépôt**. La pile protocolaire est figée et embarquée dans le module.

## Pile figée embarquée

- **CoordNet v0.47 / CNET v2 / TCC v0.2** (`internal/coordrail/`) : transport, en-tête 45 o + CRC 4 o, charge max 65 486 o.
- **CoordLang v0.7 figée** (`internal/coordlang/`) : les paquets admis par le bus sont déposés en **Lang v0.6** (v0.7 rejetée `VERSION_LANG_NON_FIGEE` ; l'activation relève du pilote).
- **Annuaire** (`internal/annuaire/`) et **JCS** (`internal/jcs/`).

Ces copies sont conformes octet à octet aux sources `go/internal/` du dépôt (seuls les import paths sont réécrits vers le module).

## Façade publique `coordconnect`

| Élément | Rôle |
| --- | --- |
| `Config{Host, Machine, JetonChemin}` | Hôte du bus, identité de l'app, chemin du jeton (permissions **0600** exigées, fail-closed) |
| `DemanderCarte()` | Demander une carte au pilote du bus |
| `Ouvrir(cfg, Carte, depart)` | Ouvrir la session CNET et s'annoncer |
| `Info(arrivee, payload)` | Déposer une information |
| `Appel(arrivee, operation, params, delai)` | Déposer une demande ; `request_id` UUID généré et rendu |
| `État(arrivee, requestID)` | Consulter l'état d'une demande (corrélé au `request_id`) |
| `Fermer()` | Fermeture propre (withdraw) |

Les identifiants de paquet et les `request_id` sont des **UUID obligatoires**, générés par la façade.

## Vérification

```sh
cd coord-connect-v0.6
go build ./...
go vet ./...
go test -race -count=1 ./...
```

Recettes exécutées sur banc réel in-process (R1 INFO admission corrélée, R2 DEMANDE SUCCEEDED + résultat, R3 état corrélé, R4 jeton 0644 refusé).

### Session journalisée (T3) : reprise sans double effet

`OuvrirSession(cfg, carte, depart, journalChemin)` ouvre un raccord **journalisé** (append-only JSONL, fsync, verrou flock) :

- `Appel` réserve l'entrée (fsync) AVANT émission ; en cas d'interruption du transport, `ErreurIncertaine` expose le `request_id` et la charge exacte.
- `Reprendre` rejoue chaque entrée non terminale avec la même clé (depart, request_id) : le service ne ré-exécute jamais (réponse enregistrée du contrat d'appel), `UNKNOWN` au-delà de l'échéance devient `INCERTAIN` terminal explicite (l'arbitrage appartient à l'application).
- états du journal : `RESERVE` → `EMIS` → `RESOLU` / `ECHEC` / `INCERTAIN`.

### Démon déporté (T4) : socket Unix et contrôle d'accès

- `OuvrirServeurDeporte(cfg, carte, depart, journalChemin, ConfigDeporte{CheminSocket, CheminJetonClient, ModeSocket})` : le démon réutilise EXACTEMENT la pile de la bibliothèque (Session T3 : journal fsync, reprise idempotente, verrou d'instance). Le chemin de la socket est attribué par le mécanisme standard du système (activation socket : `LISTEN_PID`/`LISTEN_FDS`, FD 3) ; à défaut, la socket est créée au chemin configuré, permissions 0600. Une socket vivante d'un autre processus n'est JAMAIS supprimée (refus `ErrSocketOccupee`) ; une socket morte est nettoyée ; le chemin détenu est retiré à l'arrêt, inode vérifié. L'arrêt ferme l'écoute et les connexions servies : un client silencieux ne peut pas bloquer l'arrêt, une requête en vol perdue relève de la reprise journalisée.
- Interface locale (cadrée dans `protocole.go`) : un objet JSON par ligne, **65 535 octets max** (`E_LIMITE`, connexion fermée) ; authentification obligatoire en premier — jeton client (fichier **0600**, fail-closed, comparaison en temps constant) et identité servie (une identité applicative ne peut jamais émettre pour une autre) ; opérations `auth`, `appel`, `info`, `etat`, `reprendre`, `en_attente`, `fermer`. Codes locaux `E_AUTH`, `E_IDENTITE`, `E_REQUETE`, `E_LIMITE`, `E_TRANSPORT`, `E_INCERTAIN` — **aucun nouveau code filaire** ; le jeton n'apparaît jamais dans une réponse (R6).
- CLI `cmd/coord-connect` : `run -config <app>.json` (démon jusqu'à SIGTERM/SIGINT, arrêt propre) et `provision -app <nom> ...` (configuration déclarative JSON 0600, jeton client généré 0600, dossier journal 0700, **aucun écrasement**, fail-closed). C'est l'interface de pilotage attendue par COORD Manager : autant de démons que d'applications raccordées.
- Gabarits systemd `systemd/coord-connect@.service` et `coord-connect@.socket` : une instance `coord-connect@<app>` par application, socket Unix attribuée et permissionnée par le système (0600, dossier 0700), service durci (NoNewPrivileges, ProtectSystem=strict…).

### Façade MCP coord-connectd (T5) : portage sur la pile v0.6

- `NouvelleFaçadeMCP(session, adresse, jeton, delai)` : portage de la façade MCP (PR #82) sur la pile CNET/TCC/LANG. La façade sert UNE adresse Lang (identité de la session T3, isolation des identités) et son `Service()` se branche comme `ServiceAppel` du connecteur servant cette adresse (mode service, option 1 du CR T1) : chaque DEMANDE admise est présentée à l'agent et BLOQUE jusqu'à décision, jamais deux appels à la fois, aucune ré-exécution côté appelant (registre d'appels).
- API locale de compatibilité v0.2 sur loopback TCP dédié : `/etat`, `/paquets`, `/deposer`, `/repondre`, `/signal`. Codes d'échec `LLM_TIMEOUT`, `LLM_RATE_LIMIT`, `LLM_INVALID_RESPONSE`, `AUTRE` ; jeton façade local **0600** distinct du jeton machine ; 401 comptés ; JSON strict borné (1 Mio) ; délai dépassé → `LLM_TIMEOUT` rendu au demandeur ; arrêt propre (`Arreter`) : appels en attente rendus `AUTRE`.
- CLI `cmd/coord-connectd` : `run -config <mcp>.json` (session T3 + façade loopback + SIGTERM propre). Un démon par serveur MCP : interface de pilotage attendue par COORD Manager. Ruptures et correspondances documentées dans [MIGRATION-coord-connectd.md](MIGRATION-coord-connectd.md) (journal v0.5 incompatible, réception entrante standalone non livrée).

### Adoption du socle commun coord-commun (T5, M-COORD-COMMUN-01)

Depuis la v0.6.4, le module consomme le socle commun `coord-commun`
(v0.3.1) : verrou d'instance, validation loopback de l'API façade et
comparaison du jeton du mode déporté sont délégués au contrat commun ;
le contrat de reprise `coordcommun.Reprise` est exposé sur le journal
d'appels par un adaptateur local, sans changement de stockage — les
journaux existants restent lisibles et le retour arrière est possible.
Mesures avant/après aux seuils du plan (démarrage +0,6 %, p95 −14 %,
mémoire +2,0 %, batteries ±1 %) : [ADOPTION-COMMUN.md](ADOPTION-COMMUN.md).

Depuis la v0.6.5, `coord-connect provision` délègue lui aussi au socle :
nom d'application (`NomInstanceValide`), jeton client (`GenererJeton`)
et layout déclaratif (`ProvisionnerPlan` : répertoires 0700, fichiers
0600 chmod forcés, aucun écrasement). Recette R-PROV-1..3, batteries
39/39 `-race`, mesures à périmètre constant −2,6 % :
[ADOPTION-COMMUN.md](ADOPTION-COMMUN.md) § « Deuxième adoption ».

## Limites actuelles

- Livraison **sortante** uniquement (requête/réponse) : pas de réception entrante événementielle côté client.
- Journal/reprise idempotence : **livré (T3)** ; démon déporté (socket Unix, contrôle d'accès, CLI provision, gabarits systemd) : **livré (T4)** ; portage de `coord-connectd` : **livré (T5)**.
- Le bus n'admet que Lang v0.6 ; l'activation de v0.7 est une décision du pilote.
- L'activation socket systemd réelle en production (FD hérité) est qualifiée par gabarit ; sa mise en service relève d'une qualification de déploiement du pilote.

## Références

- [Point d'entrée coord-connect](../README.md) — versions et périmètres.
- [SDK Go v0.5](../v0.5/README.md) — SDK historique lié au module du dépôt.
- Spécifications : dossier Drive `coord` (01-Specifications) — SPEC-COORD-CONNECT v0.6 révisée et v0.6.2 « prêt à coder ».

## Licence

[LICENCE.md](LICENCE.md) — AGPL-3.0 + option commerciale, voir la [LICENSE](../../LICENSE) du dépôt.

*[Version anglaise](README.en.md).*
