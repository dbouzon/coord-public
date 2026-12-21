# COORD LANG Python — spike mémoire

Prototype autonome expérimental, Python 3.12, bibliothèque standard. Parcours
INFO unicast sur HTTP loopback : dépôt, lecture de boîte, ACK. Le registre
des identifiants est volatil et borné. Aucun accès SQLite.

## Exécuter

    python3 -m unittest -v
    python3 coord_lang.py
    python3 bench.py --count 20 --workers 1,4,16,50 --sizes 64,512,4096,32768 --reps 3

Le serveur de démonstration écoute sur 127.0.0.1:8791. Arrêt avec Ctrl-C.
Le banc démarre ses propres serveurs sur des ports éphémères. Il préchauffe
les connexions avant le chronométrage. Les débits utiles comptent dépôt et
lecture, soit deux fois la taille métier. CPU et RSS concernent tout le
processus, client et serveur réunis. Le RSS maximal est cumulatif.

## Périmètre et limites

Référence de lecture Go : commit df62d93, paquet coordlang, en particulier
paquet.go, bus.go, tour.go et serveur.go. Le tableau JCS est limité aux
chaînes et à un entier sûr. Les octets de l’empreinte sont construits selon
le sous-ensemble décrit dans paquet.go, avec normalisation CRLF.

Ce prototype couvre les cas INFO unicast du banc. Il ne couvre pas les
diffusions, les changements de tour, la présence, l’expiration/révocation
des jetons, les autres intentions, les règles de gouvernance ni le rejeu
complet des livraisons. La limite du registre et le refus associé sont
propres au spike. Aucune reprise durable après redémarrage. Le serveur
HTTP est un harnais local de test, impropre à la production.

Les tests Python vérifient le parcours et plusieurs rejets, la concurrence
et la perte d’état. L’interopérabilité avec un serveur Go réel et les
vecteurs officiels complets restent à qualifier sur le VPS. Il faut une
mesure Go mémoire équivalente sur le même matériel avant de conclure
sur le gain dû au langage ou au stockage.

results.jsonl contient un essai local exploratoire, une répétition et dix
échanges par travailleur. Il ne s’agit pas de mesures du VPS COORD.
