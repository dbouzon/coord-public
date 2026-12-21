# Qualifications J5 — Bridge puis A2A vis-à-vis du socle coord-commun

Mission M-COORD-COMMUN-01 (issue #146), jalon J5. Spécification
SPEC-COORD-COMMUN-01 v0.2 §4 T5 (« examiner Bridge et A2A séparément sur
leurs contrats et batteries »), arbitrages A2 (extraction seulement après
preuve de similitude), B2 (stockages propres), D2 (clause de sortie : un
module peut garder son implémentation si le contrat commun n'apporte pas
de bénéfice démontré).

Objet : qualifier, module par module, composant par composant, la
pertinence du socle coord-commun v0.3.1. **Aucune adoption n'est exécutée
dans ce jalon** : chaque adoption proposée est une décision distincte du
pilote (D3). Base d'examen : main `6ea98fdd` (coord-bridge v1.0, 23
fichiers ; coord-a2a v1.1.0-raccord, 79 fichiers).

## 1. Bridge v1.0 (Python) — qualification

Nature : pont local HTTP/JSON, contrat `coord.llm.v1`, backend LiteLLM ou
factice, registre SQLite WAL (`registre.py` : cycle
`ouvrir_appel` / `marquer` / `terminer` / `refuser` / `indeterminer` /
`resoudre`, quarantaine, résolution par valideur, audit chiffré).

| Composant | Contrat commun correspondant | Similitude | Verdict |
| --- | --- | --- | --- |
| Cycle de vie des appels (`Registre`) | `Reprise` (réservation durable, émission, états, résolution) | sémantique proche (états, indéterminé, résolution explicite) mais implémentation Python/SQLite : **non consommable** | **SORTIE (code)** |
| Stockage (SQLite WAL, quotas, quarantaine) | B2 stockage propre | garanti par B2, aucune extraction | **SORTIE (code)** |
| Verrou / concurrence | `Verrou` (Go/flock) | n/a (processus Python, sémantique WAL propre) | **SORTIE (code)** |

**Conclusion Bridge** : un module Go n'est pas consommable par un
processus Python ; l'option A3 (service commun exploité à distance) a
été écartée en T1 (justification chiffrée exigée, décision dédiée).
Application de la clause de sortie D2 : **pas d'adoption de code**.
Alignement conservé au niveau documentaire : le contrat `Reprise`
(réservation AVANT émission, au plus une émission par clé, états
terminaux jamais quittés, issue incertaine jamais renvoyée
silencieusement) est **déjà respecté par conception** par le registre T0
(ouvrir → marquer → terminer/indeterminer, résolution par valideur) ;
les garanties propres (quotas, quarantaine, conservation, audit chiffré)
restent sous l'autorité du module (B2). Réexamen uniquement si Bridge
migrait en Go.

## 2. A2A v1.1.0-raccord (Go) — qualification

Nature : rail A2A durci (`raccord.go` : `Rail.Reserver` /
`DeleguerDurci` / `VerifierDurete`, `RegistreParticipants` journalisé,
voûte AES-GCM, transport HTTP durci, contrôle d'auto-réception),
socle serveur/superviseur, agents et CLI.

| Composant A2A | Contrat commun | Preuve de similitude | Verdict |
| --- | --- | --- | --- |
| Verrou d'instance (`claudecode/verrou_posix.go`) | `Verrou` (flock EX\|NB, refus fail-closed) | **forte mais non identique** : A2A verrouille un fichier déjà ouvert, sans inscription de titulaire ; le contrat commun ouvre `<chemin>.lock` 0600 et inscrit le titulaire | **CANDIDAT adoption** (adaptateur local : conserver le fichier ouvert par A2A, déléguer l'acquisition/la libération) — gain réel : suppression du noyau dupliqué, risque faible |
| Réservation/émission durables (`Reserver`, `DeleguerDurci`, `Enregistrement`) | `Reprise` (réservation, empreinte, au plus une émission, états terminaux) | phases comparables, mais sémantique filaire A2A propre (id de tâche distant, `VerifierDurete`, erreurs E1..E4) ; stockage propre (B2) | **CANDIDAT différéré** : adaptateur possible comme pour Connect, mais bénéfice à démontrer (un seul consommateur ; la duplication est documentée) — décision pilote |
| Transport (`transportDurci`, `clientDurci`) | `Raccord`/`ServiceAppel` (T2) | **aucune** : HTTP/A2A vs rail CNET/TCC/LANG, frontières différentes documentées (MATRICE-FRONTIERES §1) | **SORTIE** |
| Voûte AES-GCM, registre participants | — | mécanismes propres au module (aucun équivalent commun) | **SORTIE** |
| Runner / superviseur (cycle de vie) | `Instance` (T4) | interfaces existantes conservées (C2) ; le superviseur A2A n'est pas piloté par COORD Manager aujourd'hui | **CANDIDAT documentaire** : documenter la conformité au contrat, adoption seulement si le Manager doit superviser les instances A2A |

**Conclusion A2A** : une seule adoption à bénéfice démontré et risque
faible, le **verrou** (le noyau flock EX|NB est le même que celui déjà
prouvé identique en T3, seule l'interface diffère). Les autres
composants relèvent de la clause de sortie D2 (bénéfice non démontré ou
frontières différentes). Toute adoption A2A reste une décision du
pilote, sur réception séparée.

## 3. Recommandations au pilote

1. **Bridge** : aucune action de code. Consigner la conformité
   documentaire au contrat `Reprise` (déjà effective par conception).
2. **A2A** : adoption possible du verrou uniquement, via adaptateur
   local préservant l'interface A2A (fichier ouvert par l'appelant) ;
   à commander comme jalon distinct si souhaité, avec mesures
   avant/après sur le modèle J4.
3. Les batteries de qualification existantes de chaque module
   (Bridge : suites factices/CI SDK ; A2A : R1-R9 et tests
   d'intégration monorepo) restent les références ; toute adoption
   future les rejouera au SHA soumis (R1) avec registre des sauts.

## 4. Registre des sauts de ce jalon

Examen documentaire et lecture de code uniquement : **aucun test
exécuté n'a été sauté** (aucune batterie modifiée, aucun code changé).
Coût fournisseur : 1 appel de réception OpenAI.
