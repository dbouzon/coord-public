# COORD Lang Python mémoire — candidat filaire 0.8

Implémentation autonome expérimentale du bus Lang en Python 3.12, sans dépendance externe ni SQLite. La version 0.8 annonce explicitement la volatilité. Le code Go 0.6 reste inchangé. Aucun raccordement Annuaire v0.7 ni changement de production.

## Contrat

- Six intentions, adresses et diffusion limitée par émetteur/destination/tour, présence, boîte, ACK et reproposition.
- Le dépôt vérifie le jeton, la version, la forme, l’empreinte, les identifiants, la diffusion puis le tour et la destination. Le premier rejet prévaut. La réservation mémoire est atomique avant tout effet.
- 401 pour jeton absent, inconnu, expiré ou révoqué au dépôt ; 403 pour départ non couvert. Boîte et ACK refusent par 403 si le jeton ne couvre pas l’adresse.
- Le tour avance exclusivement par `Bus.incrementer_tour`, appelé par l’hôte autorisé. L’ordonnanceur HTTP repropose les livraisons en attente toutes les 30 secondes. `EN_RETARD` est un statut de livraison immédiat.
- Tours entiers de 0 à 2^53−1. Au-delà, rejet de forme. Go 0.6 accepte des int64 plus grands. L’empreinte suit le sous-ensemble JCS utilisé par Lang et normalise CRLF en LF pour le hachage.
- Limites par défaut : 100 000 identifiants, 200 000 réservations de livraison cumulées, 10 000 membres, 10 000 jetons et 64 connexions HTTP. La limite de livraison inclut files et ACK protégés ; les réservations ne sont pas recyclées avant redémarrage. Cette politique conservatrice peut saturer un bus longtemps actif. Aucun identifiant protégé n’est évincé silencieusement. Réponse 503 `REGISTRE_MEMOIRE_PLEIN`.
- Une alerte bornée signale ID_CONFLIT sans secret. La limitation de diffusion n’est engagée qu’après validation complète : un refus ne consomme aucune place.

## Démarrage local

Créer un fichier privé de configuration (permissions 0600) avec par exemple

```json
{"process":{"atelier":["alice@atelier","bob@atelier"]},"jetons":[{"nom":"alice","departs":["alice@atelier"]},{"nom":"bob","departs":["bob@atelier"]}]}
```

```sh
python3 coord-lang/v0.8/coord-lang-python/coord_lang.py --config /chemin/prive/config.json --sessions-file /chemin/prive/sessions-nouvelles.json --port 8791
```

Le fichier de sessions doit être absent. Il est créé en 0600, avec des jetons aléatoires propres à chaque démarrage. Il doit être distribué par l’hôte via un canal privé puis supprimé quand il n’est plus utile. Aucun secret n’est écrit dans les journaux. Écoute loopback uniquement. Les méthodes Python d’administration sont réservées à l’hôte de confiance.

## Vérification

Depuis la racine du dépôt

```sh
python3 -m unittest discover -s coord-lang/v0.8/coord-lang-python -p 'test_*.py' -v
cd go
go test -count=1 -timeout 10m ./internal/spike/langpythonmem
go test -race -count=1 -timeout 10m ./internal/spike/langpythonmem
```

Les tests Go comparent les empreintes et exercent Go vers Python, puis Python vers Go 0.6 avec version explicitement choisie. Ils vérifient également le rejet de 0.8 par le serveur Go historique. Les tests Python couvrent notamment les frontières, l’ordre des rejets, la concurrence, la saturation et le redémarrage avec une application témoin persistante.

Le plafond `capacite` borne les identifiants acceptés depuis le démarrage.
À saturation, un nouvel identifiant est refusé avec
`REGISTRE_MEMOIRE_PLEIN`, même si les messages précédents ont été acquittés.
Les ACK libèrent uniquement les places de `max_livraisons`. Aucun identifiant
accepté n’est évincé avant l’arrêt du bus.

```sh
python3 coord-lang/v0.8/coord-lang-python/bench.py --workers 1,4,16,50 --tailles 64,512,4096,32768 --nombre 20 --repetitions 3 > /tmp/coord-lang-mesures.jsonl
```

Le banc lance un serveur neuf par cellule, échauffe chaque travailleur puis mesure dépôt, boîte et ACK. Il consigne latence médiane/p95, débit, CPU client/serveur et pic RSS Linux échantillonné. Les tailles désignent le payload utile ; le débit utile compte deux traversées. Les mesures CPU sont limitées par la résolution de /proc. Comparer à conditions matérielles identiques.

## Migration et retour arrière

Déployer d’abord en environnement isolé sur un autre port. Adapter explicitement les clients au header et au champ 0.8, réémettre les jetons et vérifier la capacité. Aucun échange automatique avec 0.6. Une perte d’ACK peut provoquer une nouvelle livraison. Après arrêt, files, tours, jetons et déduplication disparaissent. L’application doit conserver l’idempotence métier si nécessaire. Au redémarrage, renouveler les sessions et reconstruire les inscriptions.

Pour revenir à Go 0.6, arrêter le service candidat, invalider ses sessions, restaurer le service Go et ses paramètres, puis reconnecter les clients 0.6. Traiter les opérations en vol avec l’application métier avant toute répétition. Aucun état de bus 0.8 n’est transféré. Cette procédure ne constitue pas une autorisation de déploiement.
