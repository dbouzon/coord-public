# Client Python externe

`client_lang_c.py` utilise uniquement Coord Lang C et ses dépendances Net/TCC.
Il n'importe pas le harnais. Python 3 et sa bibliothèque standard suffisent.
Le serveur doit prendre en charge le contrat de lots expérimental et autoriser
les opérations de la session.

Le jeton machine de 32 octets est fourni en hexadécimal par la variable
`COORD_JETON_HEX` ou par un fichier protégé indiqué avec `--jeton-fichier`.
Ne pas placer le jeton dans le code ou les journaux.

```sh
python3 client_lang_c.py --host 127.0.0.1 --machine cli \
  --connecteur langc@vps --jeton-fichier /chemin/jeton.hex \
  envoyer --depart alice@cli --arrivee bob@vps --texte "Bonjour"

python3 client_lang_c.py --host 127.0.0.1 --machine cli \
  --connecteur langc@vps --jeton-fichier /chemin/jeton.hex \
  recevoir --adresse bob@vps --n 8
```

Les valeurs sont des exemples à remplacer par celles du déploiement.
`--port-decouverte` permet de choisir le port de découverte. Le port du
connecteur vient de la carte Net. `recevoir` retire des messages de la boîte.
Ajouter `--ack` acquitte chaque livraison reçue. Sans cette option, aucun ACK
n'est envoyé. Une interruption peut rendre la remise incertaine. Le client
ne rejoue pas automatiquement la demande.

Les droits de lecture sont définis par l'hôte. Un jeton machine ne suffit pas
à prouver le droit d'un logiciel sur une boîte. Le harnais de #213 présente
encore un défaut d'isolation signalé dans #212. Ne pas l'utiliser comme
service de production.

Depuis ce dossier, `python3 -m unittest -v test_client_lang_c` vérifie le
client en sous-processus sur TCP local, le refus de lecture sans droit et le
rejet d'un jeton invalide. Le serveur du test reste simulé.
