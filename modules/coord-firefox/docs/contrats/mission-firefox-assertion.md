# Assertion signée — mission-firefox (issue #299)

Décisions tranchées pour la PR (précisions pilote du 2026-12, sans nouvelle revue du plan).

## 1. Mécanisme de signature

**Nouveau mécanisme assumé : Ed25519 (Go stdlib `crypto/ed25519`).**

Pourquoi : aucun mécanisme de signature d'assertion n'existe déjà dans le dépôt
(les jetons du bus Lang sont des secrets partagés, pas des signatures). Ed25519
est déterministe, rapide, sans dépendance ajoutée (stdlib), et offre les
garanties requises : clé privée réservée à la passerelle, clé publique au
Manager, refus des assertions modifiées/expirées/inter-propriétaires.

- **Clé privée** : générée côté passerelle, stockée dans un fichier dédié mode
  `0600` hors racine web, jamais journalisée, jamais renvoyée au client.
- **Clé publique** : remise au Manager à la configuration (hors bande, jamais
  dans les logs).
- **Rotation des clés** : nouvelle paire Ed25519, déploiement de la nouvelle
  clé publique au Manager, puis révocation de l'ancienne paire côté passerelle.
  Les assertions signées par l'ancienne clé restent vérifiables tant que
  l'ancienne clé publique est connue du Manager (fenêtre de grâce), puis
  rejetées.
- Le Python léger local du module client `coord-plugin-firefoxe/coord_firefox.py`
  **relaye l'assertion sans aucune clé de signature** : un composant local ne
  signe pas au nom du serveur. Chaîne de confiance recalculée : la passerelle
  émet et signe, le client local (extension + Python) ne fait foi que pour le
  transport, le Manager vérifie identité, droits et propriétaire à chaque
  opération. Aucun champ libre du navigateur ou du client local n'est accepté.

## 2. Canonicalisation — une seule : JCS

La canonicalisation retenue est **JCS** (`coordengine/internal/jcs`), déjà
utilisée par `EmpreinteAppel` (`go/internal/coordlang/appel.go`) pour
l'empreinte `[operation, params]`. Aucune autre forme (JSON à clés triées
« maison ») n'est acceptée : l'assertion est canonicalisée en JCS avant
signature, identique côté passerelle (émission) et Manager (vérification).

## 3. Contenu de l'assertion

`owner_id`, `idempotency_key`, audience (`coordinatrice@systeme`), opération
(`mission-firefox.open` / `mission-firefox.lookup`), `request_id`, empreinte
de configuration, expiration RFC 3339 UTC. Une assertion répétée ne crée pas
un second job ; une consultation exige une nouvelle authentification HTTP.

## 4. Rétention du marqueur durable post-purge

Les **tombstones** (`appels_expires` côté Lang, marqueur de clé expirée côté
passerelle v2) sont conservés **sans limite de durée** : une clé expirée
rejouée est rejetée définitivement et ne peut **jamais** relancer un job.

## 5. Survie de la correspondance jeton -> owner_id

La carte `empreinte_jeton -> owner_id` est persistée dans son **propre fichier
atomique** (mode `0600`), distinct du registre passerelle `registre-v2.json` :
elle survit donc à la perte de ce registre. Si la carte est configurée mais
illisible/corrompue : **fail closed** (401), jamais de repli sur l'empreinte
(qui changerait l'identité). Test : perte du registre passerelle incluant la
scénario, répétition avec la même clé -> `mission-firefox.lookup` côté Manager,
zéro second lancement (`TestPerteRegistrePasserelleLookupSansSecondLancement`).



## 6. Registre métier et reprise du serveur

Le Manager ouvre uniquement un registre existant. Une absence ou un schéma
invalide bloque le démarrage. Pour une première installation, créer le
registre une seule fois avec `coord-manager -initialiser-registre-firefox`
et un chemin absolu dans `COORD_MISSION_FIREFOX_REGISTRE`. La commande
refuse d'écraser un fichier existant. Après perte, restaurer le registre
depuis une sauvegarde cohérente avant de reprendre le service. Ne pas
réinitialiser un registre perdu.

La passerelle doit accéder en lecture seule au même registre SQLite via
`COORD_MISSION_FIREFOX_REGISTRE` et disposer des permissions nécessaires
pour lire les fichiers SQLite/WAL. Elle refuse la signature si le registre
est indisponible, si la clé appartient à un autre propriétaire ou si
l'empreinte diffère d'une réservation existante. Une nouvelle clé est
autorisée uniquement pour `open`. La réservation atomique reste effectuée
par le Manager avant tout lancement.

Les métadonnées des jobs Mission A sont conservées sous `.jobs` dans le
répertoire de résultats configuré. Après redémarrage, un job précédemment
en cours est marqué `INTERROMPUE` et reste consultable avec ses fichiers
présents. Aucun processus n'est relancé automatiquement. Le superviseur
doit arrêter les processus enfants lors d'un arrêt du service.
