# bus-v06 — mise en service (acte pilote, terminal root)

La spec v0.6 est FROZEN (§14). Ce dossier prépare l'instanciation du service.
L'installation d'une unité systemd exige root : elle se fait depuis un
terminal du pilote, jamais par une IA (SEC-01, droits vibemcp limités).

1. Construire le binaire depuis la release (depuis le VPS, utilisateur ubuntu) :
   cd ~/coord-main-v03/go && go build -o /tmp/bus-v06 ./cmd/bus-v06
2. (root) Déposer binaire et droits :
   install -o coord -g coord -m 0750 /tmp/bus-v06 /srv/coord/private/releases/<sha40>-bus-v06/bus-v06
   remplacer BUSV06_SHA40 dans coord-bus-v06.service par <sha40>.
3. (root) Config : copier bus-v06.config.json.exemple vers
   /srv/coord/private/config/bus-v06.json, remplacer TOUS les secrets
   « A_REMPLACER_PAR_LE_PILOTE_* » par des secrets choisis par le pilote
   (jamais dans le repo, jamais dans les journaux), puis :
   chown coord:coord /srv/coord/private/config/bus-v06.json && chmod 600 ...
4. (root) mkdir -p /srv/coord/private/state/bus-v06 && chown coord:coord ...
5. (root) install -m 644 coord-bus-v06.service /etc/systemd/system/coord-bus-v06.service
   systemctl daemon-reload && systemctl enable --now coord-bus-v06
6. Contrôles : systemctl status coord-bus-v06 ;
   curl -s 127.0.0.1:9790/metrics (labels process/tour/code/intention uniquement) ;
   curl -s -X POST 127.0.0.1:8790/v1/paquets (401 attendu sans jeton).

Le bus n'écoute QUE le loopback (refus au démarrage sinon, spec §5) et le
déploiement public (coord.anhydra.fr) n'expose rien de lui.
