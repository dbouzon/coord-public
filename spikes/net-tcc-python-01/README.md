# COORD Net et TCC en Python

Implémentation autonome expérimentale, sans dépendance externe ni base de données.

- `coord_tcc.py` : cadrage TCC 0x01, en-tête 45 octets, CRC-32 IEEE, limites et lecture bornée. Le codec accepte explicitement les profils LANG et RAIL, avec leurs plafonds respectifs.
- `coord_net.py` : CNET v2, CBOR des messages de négociation, découverte, authentification HMAC, admission, sessions TCP et échanges TCC. Le chemin réseau implémenté correspond au profil LANG du code Go consulté. Le traitement des paquets applicatifs est fourni par un callback.

## Utilisation

Importer les deux modules depuis le même répertoire. `Coordinatrice` expose
`demarrer`, `enregistrer`, `liberer` et `fermer`. Un connecteur fournit une fonction
`traiter(trame)` retournant les octets du reçu et éventuellement un couple
(opcode, octets) pour le résultat. Le connecteur doit valider les paquets Lang
et leurs droits. Côté client, utiliser `demander_carte` puis `connecter` et fermer
la connexion après usage.

## État de livraison

SHA livré : `14b8a3053d8d6fac917ef4de7359e917359e6efc` (branche
`mission/ci-net-tcc-python-01`, PR #199). Trois revues indépendantes
OpenAI : deux verdicts A_CORRIGER traités (rejet des retours opcode 99 et
request_id non corrélatés, suppression du rm -rf, chemins exportés et
délais bornés), verdict final ACCEPTEE_AVEC_RESERVES_NON_BLOQUANTES dont
la réserve de portabilité (chemin de repli du répertoire du spike) est
corrigée. La qualification est rejouable par `./qualifier.sh` : tests
unitaires, vecteurs croisés octet par octet dans les deux sens, deux
sessions réseau Go/Python sur TCP local ; échec au premier défaut, sans
saut silencieux. Recettes au vert consignées dans l'issue #197. La prise
en charge complète des échanges applicatifs RAIL et les adaptations Lang
des reçus et résultats restent à raccorder. Aucun déploiement ; les
secrets sont fournis par le pilote.

Licence : AGPL-3.0-or-later avec option commerciale (voir LICENSE et
LICENSE-COMMERCIALE.md), décision du pilote pour cette traduction issue des
références Go AGPL-3.0-only.

## Correctif JSON/CBOR — après la réception de la PR #199

Le lecteur JSON rejette NaN, Infinity, -Infinity et les clés répétées, y compris dans les cartes. L’encodeur CBOR de négociation applique les bornes du décodeur Python : 16 éléments par collection, profondeur 8 et 1 024 octets au total. Ces bornes concernent le module Python.

50 tests Python réussis localement. Rejouer bash qualifier.sh sur le VPS pour la qualification croisée du correctif.
