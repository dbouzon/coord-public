#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Vérifie une installation de recette du front, sans compte ni clé API."""
import json
from pathlib import Path
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request


def main():
    prefix = Path(sys.argv[1]).resolve()
    with tempfile.TemporaryDirectory() as tmp:
        tmp = Path(tmp)
        config = json.loads((Path(__file__).resolve().parents[1] / "packaging/gateway.example.json").read_text())
        config["secret_session"] = "secret-de-recette-uniquement-0123456789"
        config["comptes"][0]["dossier_drive"] = str(tmp / "drive")
        config_file = tmp / "gateway.json"
        config_file.write_text(json.dumps(config))
        config_file.chmod(0o600)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1", 0))
            port = sock.getsockname()[1]
        args = [str(prefix / "bin/coord-front"), "-addr", f"127.0.0.1:{port}",
                "-config", str(config_file), "-front", str(prefix / "share/coord/front")]
        opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))
        with (tmp / "front.log").open("w+") as log:
            proc = subprocess.Popen(args, stdout=log, stderr=log)
            try:
                deadline = time.monotonic() + 10
                while time.monotonic() < deadline and proc.poll() is None:
                    try:
                        with opener.open(f"http://127.0.0.1:{port}/", timeout=1) as response:
                            if response.status == 200 and b"<html" in response.read().lower():
                                print("PASS : front installé, HTTP 200")
                                return
                    except (OSError, urllib.error.URLError):
                        time.sleep(0.05)
                log.flush()
                log.seek(0)
                raise RuntimeError("Front indisponible : " + log.read())
            finally:
                proc.terminate()
                try:
                    proc.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    proc.kill()
                    proc.wait()


if __name__ == "__main__":
    main()
