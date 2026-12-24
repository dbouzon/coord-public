#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Create an unsigned, reproducible extension archive."""
import json
from pathlib import Path
from zipfile import ZipFile, ZipInfo, ZIP_DEFLATED

ROOT = Path(__file__).resolve().parent
FILES = ("manifest.json", "background.js", "core.js", "client.html", "client.css", "client.js",
         "github-content.js", "documents.js", "hash-worker.js", "schemas/coord-manifest.schema.json",
         "LICENSE", "LICENSE-COMMERCIALE.md")
out = ROOT / "dist"
out.mkdir(exist_ok=True)
version = json.loads((ROOT / "manifest.json").read_text(encoding="utf-8"))["version"]
with ZipFile(out / f"coord-client-firefox-{version}.zip", "w", compression=ZIP_DEFLATED) as archive:
    for name in FILES:
        info = ZipInfo(name, (2026, 1, 1, 0, 0, 0))
        info.compress_type = ZIP_DEFLATED
        archive.writestr(info, (ROOT / name).read_bytes())
