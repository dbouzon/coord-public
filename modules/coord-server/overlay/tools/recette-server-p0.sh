#!/bin/bash
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
# Linux amd64. Set P0_URL to measure a real download of the Linux archive.
# Without P0_URL, the local archive is copied and reported as a local trial.
# Set P0_EXPECT_COMMIT to require the full clean Git SHA in /health.
set -euo pipefail
cd "$(dirname "$0")/.."
ROOT=$PWD
if [[ ! -f dist-p0/SHA256SUMS ]]; then
  bash deploy/pack/build-server-p0.sh
fi
DIST="$ROOT/dist-p0"
(cd "$DIST" && sha256sum -c SHA256SUMS)
TMP=$(mktemp -d)
PID=
cleanup() {
  if [[ -n "$PID" ]] && kill -0 "$PID" 2>/dev/null; then
    kill -TERM "$PID" 2>/dev/null || true
    sleep 1
    kill -KILL "$PID" 2>/dev/null || true
    wait "$PID" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
# Inspect every file of both archives without extracting untrusted paths.
python3 - "$DIST" <<'PYSCAN'
import pathlib, re, sys, tarfile, zipfile
d = pathlib.Path(sys.argv[1])
patterns = re.compile(rb'AKIA[0-9A-Z]{16}|ghp_[A-Za-z0-9]{36}|-----BEGIN (?:[A-Z ]+ )?PRIVATE KEY-----')
for name, prefix in [('coord-server-linux-amd64.tar.gz', 'linux'),
                     ('coord-server-windows-amd64.zip', 'windows')]:
    expected = {prefix + '/' + n for n in [
        'coord-server' + ('.exe' if prefix == 'windows' else ''),
        'README-DEMARRAGE.md', 'README-START.md', 'LICENSE']}
    if prefix == 'linux':
        with tarfile.open(d / name) as archive:
            members = archive.getmembers()
            if any(not (m.isfile() or m.isdir()) for m in members):
                raise SystemExit('P0-08 FAIL: archive entry type')
            entries = [(m.name, archive.extractfile(m).read()) for m in members if m.isfile()]
    else:
        with zipfile.ZipFile(d / name) as archive:
            entries = [(m.filename, archive.read(m)) for m in archive.infolist() if not m.is_dir()]
    if len(entries) != len(expected) or {n for n, _ in entries} != expected:
        raise SystemExit('P0-08 FAIL: unexpected archive content')
    if any(patterns.search(data) for _, data in entries):
        raise SystemExit('P0-08 FAIL: possible secret (value withheld)')
print('P0-08 PASS: archive file list and known secret patterns checked')
PYSCAN
now_ms() { date +%s%3N; }
START=$(now_ms)
if [[ -n "${P0_URL:-}" ]]; then
  curl -fLsS "$P0_URL" -o "$TMP/pack.tar.gz"
  SOURCE=download
else
  cp "$DIST/coord-server-linux-amd64.tar.gz" "$TMP/pack.tar.gz"
  SOURCE=local-copy
fi
DOWN=$(now_ms)
# Verify downloaded bytes against the reference manifest before extraction.
EXPECTED=$(awk '$2=="coord-server-linux-amd64.tar.gz"{print $1}' "$DIST/SHA256SUMS")
[[ "$EXPECTED" =~ ^[0-9a-f]{64}$ ]]
[[ "$(sha256sum "$TMP/pack.tar.gz" | cut -d' ' -f1)" == "$EXPECTED" ]]
tar -xzf "$TMP/pack.tar.gz" -C "$TMP"
EXTRACT=$(now_ms)
cd "$TMP/linux"
PORT=$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1",0)); print(s.getsockname()[1]); s.close()')
URL="http://127.0.0.1:$PORT"
start_server() {
  "$PWD/coord-server" --port "$PORT" >"$TMP/$1.log" 2>&1 &
  PID=$!
  for _ in $(seq 1 300); do
    kill -0 "$PID" 2>/dev/null || { echo "Server exited"; return 1; }
    if curl -fsS --max-time 1 "$URL/health" -o "$TMP/health.json" 2>/dev/null; then
      kill -0 "$PID" 2>/dev/null || return 1
      return 0
    fi
    sleep 0.1
  done
  return 1
}
stop_server() {
  kill -TERM "$PID"
  for _ in $(seq 1 100); do
    if ! kill -0 "$PID" 2>/dev/null; then
      wait "$PID"
      PID=
      return 0
    fi
    sleep 0.1
  done
  echo 'P0-05 FAIL: process did not stop'; return 1
}
start_server run1
READY=$(now_ms)
python3 - "$TMP/health.json" <<'PYHEALTH'
import json, sys
d = json.load(open(sys.argv[1]))
assert d['status'] == 'ok' and 'demo' in d['missions'] and d['version']
import os
expected = os.environ.get('P0_EXPECT_COMMIT')
if expected:
    assert len(expected) == 40 and d['version'] == expected, 'embedded commit mismatch'
PYHEALTH
(( READY - START < 60000 )) || { echo 'P0-01 FAIL: over 60s'; exit 1; }
echo "P0-01 source=$SOURCE download_or_copy_ms=$((DOWN-START)) extraction_and_verify_ms=$((EXTRACT-DOWN)) startup_ms=$((READY-EXTRACT)) total_ms=$((READY-START))"
[[ -s config.toml && -d data ]]
[[ "$(stat -c %a config.toml)" == 600 && "$(stat -c %a data)" == 700 ]]
TOKEN1=$(sed -n 's/^token = "\(.*\)"/\1/p' config.toml)
[[ -n "$TOKEN1" ]]
curl -fsS "$URL/missions/demo" -o "$TMP/demo1.json"
python3 - "$TMP/demo1.json" <<'PYDEMO'
import json, sys
d = json.load(open(sys.argv[1]))
assert d["ok"] and d["ecarts"] == 0 and d["conformes"] > 0
PYDEMO
curl -fsS "$URL/" -o /dev/null
grep -q 'COORD Server prêt' "$TMP/run1.log"
echo 'P0-03 PASS'
stop_server
grep -q 'COORD Server arrêté proprement' "$TMP/run1.log"
if curl -fsS --max-time 1 "$URL/health" >/dev/null 2>&1; then
  echo 'P0-05 FAIL: port still responding'; exit 1
fi
echo 'P0-05 PASS'
start_server run2
TOKEN2=$(sed -n 's/^token = "\(.*\)"/\1/p' config.toml)
[[ "$TOKEN1" == "$TOKEN2" ]]
# /missions/demo runs a fresh in-memory scenario and removes its temporary
# files. It does not insert a reservation in the Firefox business registry.
curl -fsS "$URL/missions/demo" -o "$TMP/demo2.json"
python3 - "$TMP/demo1.json" "$TMP/demo2.json" <<'PYREPEAT'
import json, sys
a, b = (json.load(open(p)) for p in sys.argv[1:])
assert a == b and b["ok"] and b["ecarts"] == 0
PYREPEAT
echo 'P0-04 PASS: token retained and stateless demo repeatable; persistent business registry not tested for duplicates'
stop_server
# Only remove files inside the isolated temporary extraction.
rm -rf -- data config.toml
start_server run3
[[ -s config.toml && -d data ]]
TOKEN3=$(sed -n 's/^token = "\(.*\)"/\1/p' config.toml)
[[ -n "$TOKEN3" && "$TOKEN3" != "$TOKEN1" ]]
stop_server
echo 'P0-06 PASS'
