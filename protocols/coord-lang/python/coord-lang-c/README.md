# Coord Lang C — Python autonome

Prototype de discussion entre logiciels. Une grammaire de paquets LANG 0.8 et
trois opérations de lot passent par Coord Net/TCC. Python 3, bibliothèque
standard uniquement. Aucun gestionnaire de processus, SQLite ou service
supplémentaire n'est requis par ce module.

## Fichiers

- `coord_lang_c.py` fournit la grammaire, le client, l'adaptateur de réception et
  les aides Annuaire.
- `coord_net.py` et `coord_tcc.py` sont les sources autonomes existantes,
  reprises sans modification du dépôt privé. Leurs blobs sont respectivement
  `a8a6c24d70576eadba0c1108fb94efb699d23f09` et
  `4f8efbf35da39f1d0fcf25fe97b049c86262fc1c`.
- `test_coord_lang_c.py` vérifie la grammaire et un échange TCP réel en boucle
  locale avec un hôte de test.

## Essayer

Depuis ce dossier, lancer `python3 -m unittest -v`. Aucun compte ni clé externe
n'est nécessaire. Le test démarre un serveur local temporaire sur un port libre.

## Grammaire et opérations

Un paquet contient `id`, `lang_version`, `tour`, `depart`, `arrivee`,
`intention`, `horodatage`, `empreinte` et `payload`. Les intentions sont
CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE et GOUVERNANCE.
L'empreinte reprend le sous-ensemble LANG 0.8. `creer`, `encoder_paquet` et
`decoder_paquet` construisent et contrôlent les paquets.

Le client utilise les opérations expérimentales `deposer_lot`, `boite_lot`
et `ack`. Chaque acquittement reste individuel. Les demandes portent un
`request_id` corrélé à la réponse. Le lot est limité à 16 éléments et doit
tenir dans une charge TCC. Un refus de taille est émis avant envoi. Il n'y a
pas de fragmentation ni de rejeu automatique.

`decouvrir` délègue le HELLO de découverte à Coord Net. `connecter` utilise
une carte de connecteur et un jeton fournis par le déploiement.
`enregistrer_connecteur` délègue l'enregistrement local à la Coordinatrice.
`hello_annuaire` et `annoncer_annuaire` construisent les demandes applicatives
Annuaire. Elles doivent être acheminées par une boîte et un hôte compatibles.

## Intégration

L'application hôte fournit les fonctions de dépôt, retrait et acquittement
à `traiter_demande`, appelé depuis le callback de réception Net. Elle reste
responsable de l'authentification, des droits, des files, de la déduplication,
des bornes et du traitement atomique. Le test contient un exemple minimal
pour les vecteurs locaux. Ce stockage de test ne constitue pas un serveur de
production.

Ce contrat de lots est expérimental. Un serveur LANG 0.8 historique qui ne
comprend que les opérations unitaires ne le prend pas en charge automatiquement.
La qualification croisée sur VPS et l'intégration de l'hôte restent à réaliser
avant activation. Un transport interrompu peut laisser une remise incertaine.
L'appelant doit résoudre cette situation avant toute nouvelle émission.

Les fichiers propres à COORD sont sous AGPL-3.0-only. Les deux fichiers Net/TCC repris
conservent leurs notices AGPL-3.0-or-later du dépôt source. La distribution
combinée doit respecter les obligations applicables à ces composants.
