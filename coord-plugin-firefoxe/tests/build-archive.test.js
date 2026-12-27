// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0
const test = require("node:test");
const assert = require("node:assert/strict");
const {spawnSync} = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const root = path.resolve(__dirname, "..");

test("le ZIP contient tous les scripts HTML et background", () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "coord-build-"));
  try {
    const build = spawnSync("python3", ["build.py", "--output-dir", tmp], {cwd: root, encoding: "utf8"});
    assert.equal(build.status, 0, build.stderr);
    const check = spawnSync("python3", ["-c", `
import json, sys, zipfile
from html.parser import HTMLParser
from pathlib import Path
class Scripts(HTMLParser):
    def __init__(self):
        super().__init__()
        self.names = []
    def handle_starttag(self, tag, attrs):
        if tag == 'script' and dict(attrs).get('src'):
            self.names.append(dict(attrs)['src'])
z = next(Path(sys.argv[1]).glob('*.zip'))
with zipfile.ZipFile(z) as f:
    p = Scripts()
    p.feed(f.read('client.html').decode())
    names = p.names + json.loads(f.read('manifest.json'))['background']['scripts']
    assert 'livraison.js' in names
    assert set(names) <= set(f.namelist()), set(names) - set(f.namelist())
`, tmp], {encoding: "utf8"});
    assert.equal(check.status, 0, check.stderr);
  } finally { fs.rmSync(tmp, {recursive: true, force: true}); }
});

test("la construction refuse un script oublié dans FILES", () => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "coord-build-invalid-"));
  try {
    const r = spawnSync("python3", ["-c", `
import build, sys
build.FILES = tuple(x for x in build.FILES if x != 'livraison.js')
try:
    build.construire(sys.argv[1])
except ValueError as e:
    assert 'livraison.js' in str(e)
else:
    raise AssertionError('archive incomplète acceptée')
`, tmp], {cwd: root, encoding: "utf8"});
    assert.equal(r.status, 0, r.stderr);
  } finally { fs.rmSync(tmp, {recursive: true, force: true}); }
});
