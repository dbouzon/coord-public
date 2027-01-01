#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Construire une archive non signée et vérifier ses ressources."""
import argparse
from html.parser import HTMLParser
import json
from pathlib import Path, PurePosixPath
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent
FILES = ("manifest.json", "background.js", "core.js", "client.html", "client.css", "client.js",
         "github-content.js", "documents.js", "hash-worker.js", "livraison.js",
         "coord-livraison-spec.js", "validator.js", "transport.js", "storage-local.js", "schemas/mission-a-v2.schema.json",
         "schemas/coord-manifest.schema.json", "LICENSE", "LICENSE-COMMERCIALE.md")


class Scripts(HTMLParser):
    def __init__(self):
        super().__init__()
        self.sources = []

    def handle_starttag(self, tag, attrs):
        if tag == "script":
            src = dict(attrs).get("src")
            if src:
                self.sources.append(src)


def construire(destination):
    if len(set(FILES)) != len(FILES):
        raise ValueError("Ressource dupliquée dans FILES")
    scripts = Scripts()
    scripts.feed((ROOT / "client.html").read_text(encoding="utf-8"))
    manifest = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))
    requis = scripts.sources + manifest.get("background", {}).get("scripts", [])
    for name in requis:
        path = PurePosixPath(name)
        if path.is_absolute() or ".." in path.parts or name not in FILES:
            raise ValueError("Script absent de l’archive : " + name)
    destination = Path(destination)
    destination.mkdir(parents=True, exist_ok=True)
    archive_path = destination / ("coord-client-firefox-" + manifest["version"] + ".zip")
    with ZipFile(archive_path, "w", compression=ZIP_DEFLATED) as archive:
        for name in FILES:
            info = ZipInfo(name, (2026, 1, 1, 0, 0, 0))
            info.compress_type = ZIP_DEFLATED
            archive.writestr(info, (ROOT / name).read_bytes())
    return archive_path


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--output-dir", type=Path, default=ROOT / "dist")
    print(construire(parser.parse_args().output_dir))
