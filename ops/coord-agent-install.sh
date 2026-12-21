#!/usr/bin/env bash
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
#
# Installation durcie de coord-agent (M-COORD-HUB-OPS-01, issue #88,
# suite T2 #85). ACTION PILOTE : exécuter en ROOT depuis un terminal.
# Fail-closed : chaque étape est vérifiée, le script s'arrête au premier
# échec, aucun secret n'est imprimé. Idempotent : chaque étape saute si
# déjà en place. Le déploiement du binaire passe par coord-deploy.
#
# Usage : sudo bash ops/coord-agent-install.sh <bus_url> <hub_url> \
#            <facade_adresse> <modele> [--max-tokens N] [--binaire CHEMIN]
set -euo pipefail

usage() { echo "usage: sudo bash $0 <bus_url> <hub_url> <facade_adresse> <modele> [--max-tokens N] [--binaire CHEMIN]" >&2; exit 2; }

[ "$(id -u)" -eq 0 ] || { echo "NON_EXECUTE : root requis (action pilote)" >&2; exit 1; }
[ $# -ge 4 ] || usage
BUS_URL="$1"; HUB_URL="$2"; FACADE="$3"; MODELE="$4"
MAX_TOKENS=1000
shift 4
while [ $# -gt 0 ]; do
  case "$1" in
    --max-tokens) MAX_TOKENS="$2"; shift 2;;
    --binaire) BIN="$2"; shift 2;;
    *) usage;;
  esac
done
case "$MAX_TOKENS" in
  ''|*[!0-9]*) echo "NON_EXECUTE : max_tokens entier requis" >&2; exit 1;;
esac
[ "$MAX_TOKENS" -ge 1 ] && [ "$MAX_TOKENS" -le 2000 ] || { echo "NON_EXECUTE : max_tokens hors bornes (1..2000)" >&2; exit 1; }

UTIL=coord-agent
RACINE=/var/lib/coord-agent
SECRETS=$RACINE/secrets
UNIT=/etc/systemd/system/coord-agent.service
BIN="${BIN:-/usr/local/bin/coord-agent}"

[ -x "$BIN" ] || { echo "NON_EXECUTE : binaire $BIN absent." >&2;
  echo "Chaîne de mise en service : ops/coord-agent-deposit.sh <sha40> (dépôt /srv/coord/private/agents/<sha8>/), puis : sudo install -m 0755 /srv/coord/private/agents/<sha8>/coord-agent $BIN" >&2
  exit 1; }
for url in "$BUS_URL" "$HUB_URL"; do
  case "$url" in
    http://127.0.0.1*|http://localhost*|http://[::1]*) ;;
    *) echo "NON_EXECUTE : $url hors loopback (fail closed)" >&2; exit 1;;
  esac
done

echo "== utilisateur dédié =="
if id "$UTIL" >/dev/null 2>&1; then
  echo "déjà présent"
else
  useradd --system --home "$RACINE" --shell /usr/sbin/nologin "$UTIL"
fi
install -d -m 0750 -o "$UTIL" -g "$UTIL" "$RACINE"
install -d -m 0700 -o "$UTIL" -g "$UTIL" "$SECRETS"

echo "== secrets (0600, jamais dans le dépôt) =="
secret() { # secret <chemin> : génère si absent, 0600 $UTIL:$UTIL (lisible par le service)
  if [ ! -s "$1" ]; then
    umask 077
    python3 -c "import secrets;print(secrets.token_urlsafe(32))" > "$1.new"
    mv "$1.new" "$1"
    echo "généré : $1"
  fi
  chown "$UTIL":"$UTIL" "$1"
  chmod 0600 "$1"
}
secret "$SECRETS/jeton_bus"
secret "$SECRETS/jeton_hub"
echo "RAPPEL PILOTE : chaque jeton généré DOIT être enregistré côté services :"
echo "- jeton_bus : entrée jetons[] de la config du bus (adresse agent@coord-agent) ;"
echo "- jeton_hub : COORD_T2_JETON de l'environnement llmbridge."
echo "Sans cette synchronisation, l'authentification échoue (fail closed)."

echo "== unité systemd durcie =="
if [ -f "$UNIT" ]; then
  echo "unité déjà présente (non écrasée ; relire et comparer)"
else
  cat > "$UNIT" <<EOF
[Unit]
Description=COORD agent d'inference (T2, M-COORD-HUB-T2-01)
After=network.target

[Service]
User=$UTIL
Group=$UTIL
ExecStart=$BIN --adresse agent@coord-agent --bus $BUS_URL --journal $RACINE/journal.jsonl --facade $FACADE --hub $HUB_URL --modele $MODELE --max-tokens $MAX_TOKENS --jeton-bus-fichier $SECRETS/jeton_bus --jeton-hub-fichier $SECRETS/jeton_hub --etats $RACINE/etats.json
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
ReadWritePaths=$RACINE

[Install]
WantedBy=multi-user.target
EOF
  echo "unité écrite : $UNIT"
fi
systemctl daemon-reload
systemctl enable --now coord-agent

echo "== restriction egress (iptables owner-match) =="
regle_presente() { iptables -C OUTPUT "$@" 2>/dev/null; }
if ! regle_presente -m owner --uid-owner "$UTIL" -o lo -j ACCEPT; then
  iptables -A OUTPUT -m owner --uid-owner "$UTIL" -o lo -j ACCEPT
fi
if ! regle_presente -m owner --uid-owner "$UTIL" -d 127.0.0.0/8 -j ACCEPT; then
  iptables -A OUTPUT -m owner --uid-owner "$UTIL" -d 127.0.0.0/8 -j ACCEPT
fi
if ! regle_presente -m owner --uid-owner "$UTIL" -j REJECT; then
  iptables -A OUTPUT -m owner --uid-owner "$UTIL" -j REJECT
fi

echo "== test egress négatif actif (§9 T2) =="
if runuser -u "$UTIL" -- bash -c 'exec 3<>/dev/tcp/1.1.1.1/443' 2>/dev/null; then
  echo "ECHEC : l'identité $UTIL joint l'extérieur : egress NON restreint" >&2
  exit 1
fi
echo "OK : connexion directe vers l'extérieur refusée"

echo "== état =="
systemctl --no-pager --lines 5 status coord-agent || true
echo "Installation terminée. Le modele ($MODELE) doit être couvert par la"
echo "liste fermée des destinations du hub (config llmbridge), sinon refus."
echo "Recette pilote : cycle complet demande -> agent -> hub -> facade,"
echo "puis rapprochement des journaux."
