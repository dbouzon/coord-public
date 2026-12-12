# coord-agent : agent d'inférence permanent (SPEC-ARCH-HUB-01 §9 T2, issue #85)

## Rôle

`coord-agent` consomme les DEMANDE déposées par la facade `coord-connectd`
(coord.facade.v1) sur le bus COORD Lang, vérifie l'échéance (marge de
sécurité avant `expire_at`), appelle LLMBridge (contrat coord.llm.v1, jeton
consommateur T2) avec un `Idempotency-Key` déterministe
(SHA-256 hex de mission|paquet|empreinte|modele|tentative), publie le
résultat ou l'échec vers la facade, puis traite les résolutions de
quarantaine non acquittées toutes les 60 s (GET /v1/appels?notifie=false,
POST /v1/appels/{id}/acquitter).

Codes d'échec stables publiés : LLM_TIMEOUT, LLM_RATE_LIMIT,
LLM_INVALID_RESPONSE, LLM_INDETERMINE, LLM_ABANDONNE, QUOTA_DEPASSE,
DESTINATION_SUSPENDUE, DEMANDE_EXPIREE, AUTRE.

Mapping des verdicts hub :

- 200 + choices[0].message.content non vide : publication du résultat ;
- 200 invalide : LLM_INVALID_RESPONSE ;
- 429 QUOTA_DEPASSE / DESTINATION_SUSPENDUE : échec immédiat ; autre 429 :
  LLM_RATE_LIMIT ;
- 504 DELAI_DEPASSE (indéterminé, quarantaine) : pas d'échec immédiat,
  attente de la résolution du pilote via la boucle de notifications ;
- transport coupé : LLM_TIMEOUT (l'appel est idempotent : une redélivrance
  bus rejoue la même cle et récupère le résultat conservé) ;
- autre : AUTRE.

Résolutions (`resolu_*`) :

- `resolu_consomme` : lecture du résultat (GET /v1/appels/{id}/resultat),
  publication, acquittement `deposee` ; résultat purgé (410) : AUTRE ;
- `resolu_relance` : nouvelle tentative (tentative+1, même empreinte,
  Idempotency-Key distinct), acquittement `deposee` ;
- `resolu_abandonne` : LLM_ABANDONNE, acquittement `deposee` ;
- empreinte inconnue (redémarrage de l'agent) : acquittement
  `non_executee`, aucune publication (fail-closed).

## Lancement

```
coord-agent \
  --adresse agent@coord-agent \
  --bus http://127.0.0.1:8787 \
  --journal /var/lib/coord-agent/journal.jsonl \
  --facade facade@coord-connectd \
  --hub http://127.0.0.1:8790 \
  --modele gemini/flash-lite \
  --max-tokens 1000 \
  --etats /var/lib/coord-agent/etats.json
```

Le modèle doit être couvert par la liste fermée des destinations du hub
(config llmbridge), sinon l'appel est refusé.

Jetons : par fichier 0600 (`--jeton-bus-fichier`, `--jeton-hub-fichier`,
prioritaires) ou par variable d'environnement (`COORD_JETON_BUS_T2`,
`COORD_JETON_HUB_T2`) ; jamais la valeur en argument CLI ni en journal.
Le registre d'appels en attente (`--etats`, JSON, écriture atomique) survit
aux redémarrages. Hub et bus loopback uniquement (refus au démarrage sinon).
Fail-closed : démarrage impossible si jetons absents.

## Déploiement (ACTIONS PILOTE, terminal root)

Chaîne de mise en service (binaire) :

```bash
# 1. Dépôt reproductible depuis le bare (vet + tests + build -trimpath) :
sudo bash ops/coord-agent-deposit.sh <sha40>   # -> /srv/coord/private/agents/<sha8>/
# 2. Mise en place du binaire (action pilote) :
sudo install -m 0755 /srv/coord/private/agents/<sha8>/coord-agent /usr/local/bin/coord-agent
# 3. Installation durcie (une commande, M-COORD-HUB-OPS-01, issue #88) :
sudo bash ops/coord-agent-install.sh \
  http://127.0.0.1:8787 http://127.0.0.1:8790 \
  facade@coord-connectd gemini/flash-lite \
  --binaire /usr/local/bin/coord-agent
```

Le script (idempotent, fail-closed) : utilisateur dédié, secrets générés
0600 (fichiers passés par --jeton-bus-fichier / --jeton-hub-fichier,
jamais par variable d'environnement contenant un chemin), unité systemd
durcie, règles egress iptables owner-match, test egress négatif actif.
Les étapes manuelles ci-dessous restent la référence.

AVERTISSEMENT : chaque jeton généré doit être enregistré côté services
(jeton_bus dans l'entrée jetons[] de la config du bus, jeton_hub dans
COORD_T2_JETON de l'environnement llmbridge) ; sans cette synchronisation,
l'authentification échoue (fail closed).


L'installation de l'unité systemd, de l'utilisateur dédié et du filtrage
egress sont des actions du pilote depuis un terminal root ; vibemcp n'a
jamais ces privilèges.

1. Utilisateur dédié sans shell :

```bash
useradd --system --home /var/lib/coord-agent --shell /usr/sbin/nologin coord-agent
```

2. Unité durcie /etc/systemd/system/coord-agent.service :

```ini
[Unit]
Description=COORD agent d'inference (T2)
After=network.target coord-llmbridge.service

[Service]
User=coord-agent
Group=coord-agent
ExecStart=/usr/local/bin/coord-agent --adresse agent@coord-agent --bus http://127.0.0.1:8787 --journal /var/lib/coord-agent/journal.jsonl --facade facade@coord-connectd --hub http://127.0.0.1:8790 --modele gemini/flash-lite --jeton-bus-fichier /var/lib/coord-agent/secrets/jeton_bus --jeton-hub-fichier /var/lib/coord-agent/secrets/jeton_hub --etats /var/lib/coord-agent/etats.json
Restart=on-failure
RestartSec=5
NoNewPrivileges=yes
ProtectSystem=strict
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictSUIDSGID=yes
RestrictNamespaces=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallFilter=@system-service
RestrictAddressFamilies=AF_UNIX AF_INET
CapabilityBoundingSet=
AmbientCapabilities=
ReadWritePaths=/var/lib/coord-agent

[Install]
WantedBy=multi-user.target
```

3. Restriction egress (les fournisseurs d'inférence accessibles seulement
via LLMBridge) : coord-agent ne doit joindre que le loopback. Avec nftables,
une chaîne dédiée ogroup/sadresse comme suit (à adapter à la configuration
existante du VPS) :

```
# coord-agent (uid dédié) : loopback uniquement
iptables -A OUTPUT -m owner --uid-owner coord-agent -o lo -j ACCEPT
iptables -A OUTPUT -m owner --uid-owner coord-agent -d 127.0.0.0/8 -j ACCEPT
iptables -A OUTPUT -m owner --uid-owner coord-agent -j REJECT
```

Seul llmbridge (sortie autorisée vers les fournisseurs) franchit
l'extérieur ; coord-agent est confiné loopback, défense en profondeur en
plus du refus interne des URLs hors loopback.

4. Secrets : fichiers 0600 root:coord-agent sous
/var/lib/coord-agent/secrets/, jamais dans le dépôt.

## Écart bloqué (hors T2)

Spec §11.1 : la migration du chemin Gemini direct (MCP) vers le hub reste
à traiter après décision du pilote.

