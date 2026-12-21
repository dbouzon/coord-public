# Changelog — coord-commun

## 0.1.0 — 17/12/2026 — T2 raccordements

Première version (jalon J1 de la mission M-COORD-COMMUN-01, issue #146).

### Ajouté

- Paquet `coordcommun` (stdlib uniquement) : admission fail-closed
  (`Profil`, `Identite`, `Limites`, `AdmettreProfil`), corrélation
  (`Demande`, `Empreinte256`, `AdmettreDemande`, `Correler`), erreurs
  typées (`ErreurTransport` + 8 sentinelles), contrat `Raccord` à étapes
  distinctes (Admettre / Envoyer / Recevoir / Fermer) et sémantique
  `ServiceAppel` (demandeur obligatoire).
- Recette T2 factice : R-T2-1..R-T2-10 (profils/jetons invalides, limites,
  corrélation, erreurs de transport, réponse perdue, reconnexion sans
  nouvel effet, au plus une émission sous concurrence, mode service).
- `MATRICE-FRONTIERES.md` : frontières Connect (CNET/TCC/LANG), Bridge
  (HTTP/JSON coord.llm.v1), A2A ; sémantiques concordantes, éléments
  propres à chaque protocole, composants réutilisables J2–J4.
- `README.md`, `LICENCE.md`.

### Validé

- `go vet ./...` : 0 signalement. `gofmt -l .` : vide.
- `go test -race -count=1 ./coordcommun/` : voir README (attendu 10/10).
- Registre des tests sautés : aucun (banc factice autonome).

### Non livré (jalons suivants)

- T3 journal/reprise (J2), T4 cycle de vie (J3), T5 adoption (J4),
  qualifications Bridge et A2A (J5). Arbitrages A2/B2/C2/D2.
