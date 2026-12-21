# Matrice des frontières — coord-commun T2 (v0.1.0)

Document de référence du lot T2 de la SPEC-COORD-COMMUN-01 v0.2 (arbitrages
A2/B2/C2/D2 actés, issue #146). SHA de référence au lancement du plan :
`f8db849e46b54b0c3ecdfa38e3b9378eb902882d`.

Principe : la bibliothèque commune porte uniquement ce qui concorde
sémantiquement entre modules. Tout ce qui est propre à un protocole reste
dans le module. Admission, exécution et résultat sont des étapes distinctes ;
aucun passage automatique entre LANG et RAIL ; aucun renvoi automatique d'un
effet incertain.

## 1. Les trois frontières

| Étape commune | Connect (CNET/TCC/LANG) | Bridge (HTTP/JSON coord.llm.v1) | A2A (client/serveur A2A) |
| --- | --- | --- | --- |
| **Admission** (profil, jeton, limites) | carte + jeton client 0600 (façade/protocole T4), limites du module | jeton d'API, bornes corps_max_octets / delai_backend_s | jeton dédié, bornes propres au rail |
| **Exécution** (émission) | `Raccord.Appel` (Session T3 : RESERVE puis EMIS) | requête backend LiteLLM/factice | phase de réservation puis émission durable |
| **Résultat** (réception) | `Recevoir` / consultation du registre, réponse corrélée | réponse JSON validée par le schéma | suivi puis résolution PILOTE |

## 2. Sémantiques concordantes → contrats communs (v0.1)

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

## 3. Ce qui reste propre à chaque protocole (jamais dans coord-commun)

- **Codecs et formats filaires** : paquets LANG/CNET (figés), JSON coord.llm.v1
  (schéma contractuel), trames A2A. Aucun changement sans décision du pilote.
- **Authentification** : mécanismes de jeton (fichier 0600, en-tête HTTP,
  protocole A2A). coord-commun ne manipule que des RÉFÉRENCES de jetons.
- **Codes d'erreur filaires** : normés par chaque protocole ; coord-commun ne
  fait que les transporter dans `ErreurTransport.Code`.
- **Stockages** (B2) : JSONL fsync (Connect), SQLite WAL (Bridge), tâches
  durables (A2A). Le contrat de reprise commun arrive en T3 (J2).
- **Cycle de vie** (C2) : contrat Instance en T4 (J3), mécanismes Connect réutilisés.
- **Conservation, quotas, secrets, rétention** : paramétrés par module.

## 4. Composants réutilisables identifiés pour les lots suivants

| Besoin | Réutilisable depuis | Jalon |
| --- | --- | --- |
| Réservation + empreinte + états observables | Connect `coordconnect/journal.go`, `session.go` | J2 (T3) |
| Verrou POSIX/Windows | Connect `verrou*.go`, A2A `claudecode/verrou_*.go` | J2 |
| Provisionnement déclaratif 0600/0700, socket Unix, systemd | Connect `cmd/coord-connect provision`, `deporte.go`, `systemd/` | J3 (T4) |
| HTTP loopback + jeton temps constant + `ValiderAdresseAPI` | Connect `protocole.go`, `facade.go` | J3 |
| Harnais d'interruption | Connect `session_test.go` (R5a-e) | J2/J3 |

## 5. Incompatibilités et risques couverts par la matrice

1. Stockages non interchangeables → aucun stockage dans coord-commun (B2).
2. Langues différentes (Go/Python) → contrats documentés + Go minimal ;
   Bridge qualifié sur son contrat, pas d'extraction imposée.
3. Protocoles figés → coord-commun ne touche aucun filaire.
4. Collisions d'identités/jetons/sockets → espaces de noms par module (J3).
5. Régression des garanties → invariants testés dans la bibliothèque AVANT
   toute extraction (R-T2-1..R-T2-10), comparaison avant/après en J4.
