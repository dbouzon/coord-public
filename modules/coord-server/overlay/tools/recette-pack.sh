#!/bin/bash
# recette-pack.sh — recette du pack COORD Server autonome (M-COORD-SERVER-01).
# Copyright 2026 Denis Bouzon — ORCID 0009-0000-8894-8902 — SPDX-License-Identifier: AGPL-3.0-only
#
# Usage : tools/recette-pack.sh
# Construit les binaires Linux et Windows du pack, génère le manifeste SHA-256,
# démarre le Manager en loopback, vérifie le port 8790 et l'absence de port
# externe, puis arrête proprement. Aucune clé API utilisée, aucun appel payant.
# Sortie : un tableau une ligne par contrôle ; exit 1 si un seul ECHEC.

set -uo pipefail

# Un contrôle absent ne doit jamais être compté comme réussi.
for outil in go curl ss sha256sum; do
  if ! command -v "$outil" >/dev/null 2>&1; then
    echo "Contrôle impossible : $outil requis" >&2
    exit 1
  fi
done
# Certaines versions de ss signalent un refus netlink sur stderr avec exit 0.
inspect_sockets() {
  local err output status=0
  err=$(mktemp) || return 1
  output=$(ss -H -ltn 2>"$err") || status=$?
  if [ "$status" -ne 0 ] || [ -s "$err" ]; then
    cat "$err" >&2
    rm -f "$err"
    return 1
  fi
  rm -f "$err"
  printf '%s\n' "$output"
}
if ! sockets_initial=$(inspect_sockets); then
  echo "Inspection réseau indisponible" >&2
  exit 1
fi
if echo "$sockets_initial" | grep -qE ':8790[[:space:]]'; then
  echo "Port 8790 déjà occupé : recette isolée requise" >&2
  exit 1
fi
cd "$(dirname "$0")/.."

ECHECS=0
ligne() { printf "%-34s %s\n" "$1" "$2"; }
ok()   { ligne "$1" "OK"; }
ec()  { ligne "$1" "ECHEC"; ECHECS=$((ECHECS + 1)); }

TMP=$(mktemp -d)
trap 'rm -rf "$TMP"; [ -n "${PID_MGR:-}" ] && kill "$PID_MGR" 2>/dev/null' EXIT

echo "=== recette pack COORD Server ==="

cd go

if go build -o "$TMP/coord-manager-linux" ./cmd/coord-manager; then
  ok "build linux amd64"
else
  ec "build linux amd64"
fi

if GOOS=windows GOARCH=amd64 go build -o "$TMP/coord-manager-windows.exe" ./cmd/coord-manager; then
  ok "build windows amd64 (compilation croisée)"
else
  ec "build windows amd64 (compilation croisée)"
fi

if (cd "$TMP" && sha256sum coord-manager-linux coord-manager-windows.exe > SHA256SUMS && sha256sum --quiet -c SHA256SUMS); then
  ok "manifeste SHA-256"
else
  ec "manifeste SHA-256"
fi

export COORD_MISSION_FIREFOX_REGISTRE="$TMP/registre-firefox.sqlite"
export COORD_MISSION_FIREFOX_EXECUTION="simulee"
export COORD_FIREFOX_ASSERTION_PUBKEY="0000000000000000000000000000000000000000000000000000000000000000"

usage=""
for tentative in 1 2 3; do
  if usage=$("$TMP/coord-manager-linux" -h 2>&1); then break; fi
  sleep 0.5
done
if printf '%s\n' "$usage" | grep -q 'initialiser-registre-firefox'; then
  if "$TMP/coord-manager-linux" -initialiser-registre-firefox >"$TMP/init.log" 2>&1; then
    ok "initialisation du registre mission-firefox (commande dédiée)"
  else
    ec "initialisation du registre mission-firefox (commande dédiée)"
    sed 's/^/  init: /' "$TMP/init.log" >&2
  fi
else
  ec "initialisation registre : flag requis absent pour cette révision"
fi

"$TMP/coord-manager-linux" -addr 127.0.0.1:8790 -api-catalogue ../docs/catalogue/api.json >"$TMP/mgr.log" 2>&1 &
PID_MGR=$!

attente_http() {
  local i reponse
  for i in $(seq 1 20); do
    reponse=$( { printf 'GET / HTTP/1.0\r\nHost: 127.0.0.1:8790\r\nConnection: close\r\n\r\n' >&3; IFS= read -t 3 -r ligne <&3; printf '%s' "$ligne"; } 3<>/dev/tcp/127.0.0.1/8790 2>/dev/null )
    if echo "$reponse" | grep -q '^HTTP/'; then
      echo "$reponse"
      return 0
    fi
    sleep 0.5
  done
  return 1
}

if reponse=$(attente_http); then
  ok "Manager à l'écoute et répond en HTTP sur 127.0.0.1:8790 (loopback) — $reponse"
else
  ec "Manager à l'écoute et répond en HTTP sur 127.0.0.1:8790 (loopback)"
  sed 's/^/  mgr: /' "$TMP/mgr.log" >&2
fi

# Parcours Manager réel : la page UI doit être servie (200 + HTML)
ui=$(curl -fsS --max-time 5 http://127.0.0.1:8790/ 2>/dev/null || true)
if kill -0 "$PID_MGR" 2>/dev/null && echo "$ui" | grep -qi '<html\|<!doctype'; then
  ok "parcours Manager : UI servie sur /"
else
  ec "parcours Manager : UI servie sur /"
fi

# Catalogue API : 401 sans jeton, 200 avec jeton et contenu attendu
jeton=$(sed -n 's/.*Jeton local de session : \([0-9a-f]*\).*/\1/p' "$TMP/mgr.log" | head -1)
code_sans=$(curl -s -o /dev/null -w '%{http_code}' --max-time 5 http://127.0.0.1:8790/api/openapi/catalogue 2>/dev/null || echo 000)
if [ "$code_sans" = "401" ]; then
  ok "catalogue API : 401 sans jeton (fail-closed)"
else
  ec "catalogue API : 401 sans jeton (obtenu $code_sans)"
fi
if [ -n "$jeton" ]; then
  code_avec=$(curl -s -o "$TMP/cat.json" -w '%{http_code}' --max-time 5 -H "X-Coord-Manager-Token: $jeton" http://127.0.0.1:8790/api/openapi/catalogue 2>/dev/null || echo 000)
  if [ "$code_avec" = "200" ] && grep -q 'mistral' "$TMP/cat.json" 2>/dev/null; then
    ok "catalogue API : 200 avec jeton, fournisseurs présents"
  else
    ec "catalogue API : 200 avec jeton (obtenu $code_avec)"
  fi
else
  ec "jeton de session lisible dans le journal du Manager"
fi

if ! sockets=$(inspect_sockets); then
  echo "Inspection des sockets impossible" >&2
  exit 1
elif echo "$sockets" | grep -qE '0.0.0.0:8790|\[::\]:8790'; then
  ec "aucun port 8790 exposé hors loopback"
else
  ok "aucun port 8790 exposé hors loopback"
fi

if [ -z "${sockets+x}" ]; then
  ec "inspection plage Net impossible"
elif echo "$sockets" | grep -qE ':4915[2-9]|:49(1[6-9][0-9]|2[0-7][0-9]|280)'; then
  ec "plage 49152-49280 libre avant démarrage Net"
else
  ok "plage 49152-49280 libre avant démarrage Net"
fi

kill "$PID_MGR" 2>/dev/null
wait "$PID_MGR" 2>/dev/null
PID_MGR=""

echo "=== bilan ==="
if [ "$ECHECS" -eq 0 ]; then
  echo "RECETTE PACK : 100 % VERT"
  exit 0
fi
echo "RECETTE PACK : $ECHECS ECHEC(S)" >&2
exit 1
