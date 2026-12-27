# Contrat client COORD v2 (M-COORD-MISSIONS-LIVRAISON-01, issue #266) — livraison locale

Spécification de travail v0.2 (document Drive référencé sur #266). Implémentation :
passerelle `/api/client/v2/*` du service coord-pilot (`go/internal/pilot/clientv2.go`),
raccordement loopback vers COORD Manager (`go/cmd/coord-manager`), client Firefox
(`coord-plugin-firefoxe`). `/api/client/v1` reste servie en lecture seule, inchangée.

## 0. Principes

- Authentification par jeton client dédié, en-tête `X-Coord-Client-Token`, vérifié à
  chaque requête (comparaison à longueur fixe). Le jeton client est distinct du jeton
  de console du pilote et du jeton du pont LLM (gardé côté serveur). Aucun secret
  embarqué dans l'extension. Plusieurs pilotes : fichier de jetons (un par ligne,
  `COORD_CLIENT_JETONS_FILE`), relu à chaque requête — révocation par pilote
  immédiate, sans redémarrage. Chaque instance est liée à l'empreinte SHA-256
  du jeton de son créateur : un pilote ne voit ni ne touche les instances des
  autres (404).
- La passerelle assure seule le raccordement autorisé à Manager sur loopback
  (adresse + jeton Manager fournis au démarrage, jamais exposés au client).
- Le serveur ne reçoit jamais de chemin local ; le client ne relance jamais le LLM
  pour réparer une livraison.
- Registre persistant (JSON atomique) : instances, clés d'idempotence, manifestes, états
  de livraison, reçus. Au redémarrage, toute instance encore en cours devient
  `INTERROMPUE` (aucune relance automatique). **Fail closed** : un registre présent
  mais corrompu n'arme pas la passerelle v2 (jamais de second lancement par
  registre vide oublié).
- La matérialisation du manifeste est atomique : une erreur réseau pendant la
  récupération des fichiers ne publie jamais de manifeste partiel ; le prochain
  poll réessaie.
- Fichiers temporaires hors racine web, accès limité au service. Rétention par défaut
  24 h après `available_at` (paramètre `COORD_CLIENT_RETENTION_H`). Côté Manager,
  les dossiers de jobs terminaux sont également purgés au-delà de 24 h
  (`COORD_MISSIONA_RETENTION_H`) : aucun fichier de mission n'est conservé
  au-delà de la rétention sur le VPS.

## 1. Conventions communes

- JSON UTF-8. Réponses dynamiques : `Cache-Control: no-store`.
- Horodatages RFC 3339 UTC (`available_at`, `expires_at`, `created_at`, `recu_at`).
- Enveloppe d'erreur : `{"error":{"code","message","request_id"}}`, codes stables :
  `AUTH_REQUIS` 401, `REQUETE_INVALIDE` 400, `RESSOURCE_INCONNUE` 404,
  `CONFLIT`/`RESULTAT_NON_PRET`/`ACCUSE_INVALIDE` 409, `EXPIRE`/`LIVRAISON_CONFIRMEE` 410,
  `MANAGER_INDISPONIBLE`/`SERVICE_INDISPONIBLE` 503.
- États d'instance : `EN_COURS`, `TERMINEE`, `ECHEC`, `INTERROMPUE`.
- États de livraison : `DISPONIBLE`, `CONFIRMEE`, `EXPIREE`.

## 2. Routes

### `GET /api/client/v2/catalogue`
`{"contract_version":"2","matrices":[{"id":"mission-a","version","description","definition","valeurs_par_defaut","execution_disponible"}]}`

### `POST /api/client/v2/instances`
Corps : `{"matrice_id":"mission-a","matrice_version":"1","configuration":{...}}`.
En-tête `Idempotency-Key` (1–128 caractères `[A-Za-z0-9._-]`).
- Même clé + même empreinte de configuration → même instance (202), même en parallèle.
- Même clé + configuration différente → 409. Clé, empreinte et ID enregistrés
  atomiquement avant tout lancement ; une réponse perdue ne provoque jamais un
  second lancement.
- Réponse 202 : `{"instance_id","etat","resultats_disponibles","created_at",...}`.

### `GET /api/client/v2/instances/{id}`
`{"instance_id","matrice_id","version","etat","code_fin?","resultats_disponibles","livraison_etat?","available_at?","expires_at?","created_at"}`.
Le poll déclenche la matérialisation de la livraison quand le job Manager est terminal.

### `GET /api/client/v2/instances/{id}/manifest`
Quand le résultat est prêt : `{"contract_version","instance_id","livraison_etat","available_at","expires_at","fichiers":[{"id","nom","type_mime","taille_octets","sha256"}]}`.
En cas d'échec, seuls les fichiers réellement disponibles sont exposés.
Résultat non prêt → 409. Expiré/confirmé → 410.

### `GET /api/client/v2/instances/{id}/files/{file_id}`
Octets du fichier autorisé et immuable (`Content-Type`, `Content-Length`).
Vérification du propriétaire, de l'état et de l'expiration à chaque requête.
Expiration stricte : à `expires_at`, nouvelles lectures refusées, transferts
interrompus, fichiers purgés → 410.

### `POST /api/client/v2/instances/{id}/ack`
Corps : `{"fichiers":[{"id","sha256"}],"accusant_id"}`.
Exige exactement tous les fichiers du manifeste publié, sans doublon, empreintes
identiques. Liste incomplète ou divergente → 409, aucune purge.
Succès → livraison `CONFIRMEE`, purge des fichiers, reçu minimal conservé ;
accusé répété (même `accusant_id`) → 200 idempotent.

## 3. Rétention et purge

Fichiers conservés jusqu'à confirmation ou `available_at + retention` (24 h par
défaut), au premier événement. La durée d'exécution ne consomme pas la fenêtre de
livraison. À expiration : purge, 410. Reçu technique minimal + clés d'idempotence
conservés 24 h supplémentaires. Les métadonnées expirées ne permettent aucune
relance automatique.
