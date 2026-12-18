# Matrice des frontières — coord-commun T2+T3+T4 (v0.3.0)

Document de référence des lots T2, T3 et T4 de la SPEC-COORD-COMMUN-01 v0.2
(arbitrages A2/B2/C2/D2 actés, issue #146). SHA de référence au lancement du
plan : `f8db849e46b54b0c3ecdfa38e3b9378eb902882d` (J1, PR #147) ; J2 :
base `5a0f66500ae9740744528f9ea51f9137f91a82b0` (fusion PR #147) ; J3 :
base `ae5b47d89f270ec94e23140e198b037d2bf72243` (fusion PR #148 par le
pilote).

Principe : la bibliothèque commune porte uniquement ce qui concorde
sémantiquement entre modules. Tout ce qui est propre à un protocole reste
dans le module. Admission, exécution et résultat sont des étapes distinctes ;
aucun passage automatique entre LANG et RAIL ; aucun renvoi automatique d'un
effet incertain ; aucun redémarrage automatique d'un procédé défaillant.

## 1. Les trois frontières

| Étape commune | Connect (CNET/TCC/LANG) | Bridge (HTTP/JSON coord.llm.v1) | A2A (client/serveur A2A) |
| --- | --- | --- | --- |
| **Admission** (profil, jeton, limites) | carte + jeton client 0600 (façade/protocole T4), limites du module | jeton d'API, bornes corps_max_octets / delai_backend_s | jeton dédié, bornes propres au rail |
| **Exécution** (émission) | `Raccord.Appel` (Session T3 : RESERVE puis EMIS) | requête backend LiteLLM/factice | phase de réservation puis émission durable |
| **Résultat** (réception) | `Recevoir` / consultation du registre, réponse corrélée | réponse JSON validée par le schéma | suivi puis résolution PILOTE |
| **Cycle de vie** | provision `cmd/coord-connect provision` + gabarits systemd | démon Python + boucle service | raccord durable propre au rail |

## 2. Sémantiques concordantes → contrats communs (v0.1, T2)

| Contrat commun | Connect | Bridge | A2A | Statut v0.1 |
| --- | --- | --- | --- | --- |
| `Profil` (identité + référence de jeton, jamais le secret) | carte/jeton | jeton d'API | jeton dédié | interface documentée + validation `AdmettreProfil` |
| `Demande` (identifiant + empreinte + charge opaque) | paquet ID + empreinte charge d'état | id de requête + corps | clé de tâche + charge | interface documentée + `AdmettreDemande` |
| Corrélation identifiant + empreinte (`Correler`) | corrélée, divergences refusées | déduplication par empreinte | suivi par clé | commun, fail-closed (`ErrConflitIdentifiant`) |
| Limites de taille avant émission | limites du module | corps_max_octets | bornes du rail | commun (`Limites`, `ErrLimiteTaille`) |
| Erreurs de transport typées (`ErreurTransport`) | codes CNET locaux | codes HTTP | codes A2A | type commun, code PROPRE AU PROTOCOLE |
| Réponse perdue (`ErrReponsePerdue`) | INCERTAIN (T3) | quarantaine | tâche incertaine | sentinelle commune, décision = T3/pilote |
| Au plus une émission par identifiant | registre T3 | déduplication registre | réservation durable | invariante commune, testée sous concurrence |
| Mode service (`ServiceAppel`) | façade T5 | backend | serveur A2A | signature commune sémantique, demandeur obligatoire |

## 3. Sémantiques concordantes → contrats communs (v0.2, T3)

| Élément T3 | Connect (journal d'appels, `journal.go`/`session.go`) | Bridge (registre SQLite WAL) | A2A (raccord durable) | Contrat commun v0.2 |
| --- | --- | --- | --- | --- |
| Réservation avant émission | `reserver` fsync AVANT émission, clé (depart, request_id) | écriture WAL avant requête | réservation durable avant émission | `Reprise.Reserver` (clé + empreinte, fsync) |
| Conflit refusé | `REQUEST_CONFLICT` (même clé, empreinte divergente) | déduplication par empreinte | clé déjà émise refusée | `ErrConflitIdentifiant`, journal inchangé |
| Au plus une première émission | RESERVE -> EMIS, jamais deux fois | requêtes dédupliquées | émission unique par réservation | `MarquerEmis` : passage unique, un seul appel obtient nil |
| États observables | `RESERVE`, `EMIS`, `RESOLU`, `ECHEC`, `INCERTAIN` | états propres (quarantaine) | états du raccord A2A | mêmes CINQ états, AUCUN renommage dans les modules |
| Effet incertain après échéance | UNKNOWN -> INCERTAIN terminal (arbitrage applicatif) | quarantaine | tâche incertaine, arbitrage PILOTE | `EcheanceDepassee` + `Terminer(INCERTAIN)`, jamais automatique |
| Rejeu à l'identique | octets exacts du journal rejoués (même empreinte) | rejeu de la requête enregistrée | rejeu de la clé | `EntreeReprise.Charge` conservée octet pour octet |
| Journal non conforme | ouverture refusée, aucune réparation | base refusée si corrompue | registre refusé | `ErrJournalInvalide` fail-closed |
| Ligne tronquée (crash avant fsync) | dernière ligne ignorée | n/a (SQLite) | n/a | même exception déterministe, ignorée |
| Verrou d'instance | flock EX|NB, `ErrVerrouOccupe` | n/a (WAL) | flock EX|NB, refus fail-closed | `AcquerirVerrou` (voir §4) |

## 4. Preuve de similitude des verrous (arbitrage A2, extraction T3)

Extraction admise SEULEMENT après preuve de similitude. Comparaison des
candidats relevés dans les modules :

| Élément | Connect `coordconnect/verrou.go` (+ `verrou_windows.go`) | A2A `claudecode/verrou_posix.go` (+ `verrou_windows.go`) | `coordcommun` v0.2+ |
| --- | --- | --- | --- |
| Primitive POSIX | `syscall.Flock` LOCK_EX\|LOCK_NB | `syscall.Flock` LOCK_EX\|LOCK_NB | identique (`verrou_posix.go`) |
| Déjà tenu | refus `ErrVerrouOccupe` (fail-closed, jamais d'attente) | refus fail-closed (CC-CONCUR2) | `ErrVerrouOccupe` |
| Fichier de verrou | `<journal>.lock`, titulaire inscrit si vide | fichier du registre fourni par l'appelant | `<chemin>.lock`, titulaire inscrit si vide |
| Libération | idempotente | idempotente ( Unlock puis fermeture) | `Liberer` idempotente |
| Windows | refus explicite (pas de flock, fail-closed) | `LockFileEx` EXCLUSIF + FAIL_IMMEDIATELY (x/sys) | refus explicite `ErrVerrouNonSupporte` (stdlib uniquement) |

Conclusion : similitude PROUVÉE sur le noyau POSIX (même primitive, même
sémantique exclusive non bloquante, même refus fail-closed, même
idempotence). Divergence Windows documentée : Connect refuse, A2A
supporte via `golang.org/x/sys` (sur-ensemble). Décision v0.2 : le noyau
commun reste stdlib uniquement et refuse explicitement sur Windows ;
A2A claudecode CONSERVE son verrou LockFileEx local tant que l'adoption
n'est pas décidée (J4, décision pilote). Aucun module n'est modifié en T3.

## 5. Sémantiques concordantes → contrats communs (v0.3, T4)

| Élément T4 | Connect (provisionnement T4 + façade T5) | Bridge (démon Python) | A2A (raccord durable) | Contrat commun v0.3 |
| --- | --- | --- | --- | --- |
| Provisionnement déclaratif | `cmd/coord-connect provision` : config 0600, jeton client 0600 (32 octets hex), dossier journal 0700, AUCUN écrasement | configuration + secrets au démarrage | provisionnement du raccord | `PlanProvision`/`ProvisionnerPlan` (0700/0600, chmod forcé, écrasement refusé) |
| Permissions des secrets | fichiers 0600, umask ignorée | fichiers de secrets restreints | jetons dédiés restreints | `ProvisionnerPlan` (0600, `Lstat` avant écriture) |
| Nom d'instance injectif | `filepath.Base(*app) == *app`, `.`, `..` refusés | identifiant de service | nom de raccord | `NomInstanceValide` |
| Génération de jeton | `crypto/rand` 32 octets hex 0600 | secrets externes | jeton dédié | `GenererJeton` (16 octets minimum, hex) |
| API locale loopback | `ValiderAdresseAPI` (façade T5 : loopback UNIQUEMENT) | interface locale | rail propre | `ValiderAdresseLoopback` |
| Comparaison de jeton | temps constant (`subtle`), jeton vide refuse tout | comparaison de secret | vérification de jeton | `JetonValide` (temps constant, fail-closed) |
| Démarrage / arrêt propre | `run` : SIGTERM/SIGINT -> arrêt propre (journal fermé, verrou libéré) | arrêt du démon | arrêt du raccord | `Instance.Demarrer`/`Arreter` (transitions atomiques) |
| Défaillance du procédé | service en échec, arbitrage humain | démon en échec | raccord défaillant | état `DEFAILLANTE`, AUCUN redémarrage automatique, rangement explicite |
| Supervision | COORD Manager (gabarits systemd `coord-connect@<app>`) | supervision du service | supervision du raccord | `Instance.Etat` observable (le Manager supervise, le pilote décide) |

États du contrat : `ABSENTE` / `PRETE` / `DEMARREE` / `ARRETEE` /
`DEFAILLANTE`. Ils sont PROPRES au contrat commun : les états systemd ou
les états internes des modules restent locaux et correspondent à cette
table. Aucun module n'est modifié en T4 ; l'adoption
(remplacement du provisionnement/des mécanismes Connect) relève de J4,
décision pilote.

## 6. Ce qui reste propre à chaque protocole (jamais dans coord-commun)

- **Codecs et formats filaires** : paquets LANG/CNET (figés), JSON coord.llm.v1
  (schéma contractuel), trames A2A. Aucun changement sans décision du pilote.
- **Authentification** : mécanismes de jeton (fichier 0600, en-tête HTTP,
  protocole A2A). coord-commun ne manipule que des RÉFÉRENCES de jetons.
- **Codes d'erreur filaires** : normés par chaque protocole ; coord-commun ne
  fait que les transporter dans `ErreurTransport.Code`.
- **Stockages des modules** (B2) : JSONL fsync (Connect), SQLite WAL
  (Bridge), tâches durables (A2A). `JournalReprise` est une implémentation
  de référence du CONTRAT, pas un stockage imposé.
- **Procédés et supervision** (C2) : systemd/gabarits (Connect), démon
  Python (Bridge), rail (A2A). `InstanceMemoire` est une référence du
  CONTRAT : elle ne lance rien et n'impose aucun superviseur ; le
  redémarrage d'une instance DEFAILLANTE est une décision, jamais un
  réflexe.
- **Conservation, quotas, secrets, rétention** : paramétrés par module.
- **Verrou Windows** (x/sys LockFileEx) : reste local à A2A claudecode.

## 7. Composants réutilisables identifiés pour les lots suivants

| Besoin | Réutilisable depuis | Jalon |
| --- | --- | --- |
| Harnais d'interruption | Connect `session_test.go` (R5a-e) — repris en T3 (R-T3-6..R-T3-9) | fait (T3) |
| Comparaison avant/après + mesures aux seuils | recettes Connect v0.6 (30/30 -race) | J4 (T5) |
| Adoption des contrats communs (Raccord/Reprise/Instance, verrou, provision, loopback, jeton) par Connect | coord-commun v0.3 + modules | J4 (T5) |

## 8. Incompatibilités et risques couverts par la matrice

1. Stockages non interchangeables → aucun stockage imposé (B2),
   `JournalReprise` documenté comme référence du contrat.
2. Langues différentes (Go/Python) → contrats documentés + Go minimal ;
   Bridge qualifié sur son contrat, pas d'extraction imposée.
3. Protocoles figés → coord-commun ne touche aucun filaire.
4. Collisions d'identités/jetons/sockets → espaces de noms par module,
   noms d'instances injectifs (`NomInstanceValide`).
5. Régression des garanties → invariants testés dans la bibliothèque AVANT
   toute extraction (R-T2-1..R-T2-10, R-T3-1..R-T3-12,
   R-T4-1..R-T4-12), comparaison avant/après en J4.
6. Divergence des états entre modules → les cinq états T3 sont alignés sur
   Connect et aucun renommage n'a lieu ; les états T4 sont propres au
   contrat commun avec correspondance documenteé (§5) ; les états internes
   des modules restent locaux.
7. Redémarrage sauvage d'un procédé défaillant → interdit par
   construction (`DEFAILLANTE` ne redémarre jamais directement ; le
   rangement vers `ARRETEE` puis le redémarrage sont des décisions du
   superviseur ou du pilote).
