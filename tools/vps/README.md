<!-- Copyright © 2026 Denis Bouzon — ORCID: https://orcid.org/0009-0007-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only -->

# Outils VPS (minssh) — accès SSH minimaliste depuis le sandbox

Portés depuis la Knowledge `coord-projet/vps-tools` (écrits et éprouvés lors des
missions M-COORD-DEP-01, novembre 2026). Le sandbox Vibe n'a pas de client
`ssh` et ne peut pas installer de paquets : `minssh.js` est un client SSH-2
minimaliste en Node (crypto natif uniquement, aucune dépendance).

## Fichiers

- `minssh.js` : client SSH2 par CLÉ. Usage :
  `node minssh.js 200.234.70.137 ubuntu ~/.ssh/vps_key '<commande>'`
- `minssh-pwd.js` : variante par MOT DE PASSE (mode rescue du VPS) —
  le troisième argument est le mot de passe.
  Usage : `node minssh-pwd.js <hôte> <user> '<motdepasse>' '<commande>'`

## Algorithme

curve25519-sha256, clé hôte ssh-ed25519 (empreinte ÉPINGLÉE automatiquement
dans `~/.ssh/known_<hôte>` — TOFU strict), aes128-ctr + hmac-sha2-256,
auth rsa-sha2-256, canaux `exec`. Aucune interactive shell : une commande par
connexion.

## Sécurité

- **La clé privée du VPS ne vit JAMAIS dans ce repo.** Elle reste dans le
  magasin de confiance local (`vps-tools/vps_key` de la Knowledge
  coord-projet, installée par son `setup.sh` dans `~/.ssh/vps_key`, chmod
  600). Règle du projet : aucun secret dans le repo, même privé.
- L'empreinte épinglée de la clé hôte est un magasin local aussi : si le VPS
  est réinstallé, la replacer depuis `known_<hôte>.systeme-installe`.
- **fail2ban** : les connexions SSH répétées du sandbox déclenchent le jail
  sshd (bantime ~10 min). Ne jamais sonder en rafale ; espacer les
  tentatives après un échec ; whitelister l'IP du sandbox dans `jail.local`.

## Leçons d'exploitation (M-COORD-DEP-01, reprises de la Knowledge)

1. Les shells imbriqués `sudo sh -c` avec échappements de guillemets à
   travers minssh sont fragiles : envoyer les scripts par base64
   (`echo <b64> | base64 -d > /tmp/x.sh`), et expanser les globs seulement
   DANS un `sudo sh -c`.
2. `pkill -f` avec un motif citant la commande cible tue son propre
   processus : utiliser une classe de caractères (`coord[-]front`).
3. Vérifier deux fois toute commande contenant des variables : une
   expansion locale vide a déjà causé le incident DEP-01 (`chown /*`).
