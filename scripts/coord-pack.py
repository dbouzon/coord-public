#!/usr/bin/env python3
# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
"""Construction et installation locale des composants COORD, sans activation."""
import argparse
import json
import os
from pathlib import Path
import re
import shutil
import socket
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
MANIFESTS = ROOT / "packaging/modules"
BUILD = ROOT / "build/coord-pack"
KINDS = {"executable", "python", "python-library", "go-library"}


def relative(value):
    p = Path(value)
    if not value or p.is_absolute() or ".." in p.parts:
        raise ValueError(f"Chemin relatif invalide : {value}")
    resolved = (ROOT / p).resolve()
    if not resolved.is_relative_to(ROOT):
        raise ValueError(f"Chemin hors dépôt : {value}")
    return resolved


def catalog():
    modules = {}
    for file in sorted(MANIFESTS.glob("*.json")):
        m = json.loads(file.read_text())
        if m["schema"] != 1 or m["id"] != file.stem or not re.fullmatch(r"[a-z0-9-]+", m["id"]):
            raise ValueError(f"Identifiant ou schéma invalide : {file}")
        if m["kind"] not in KINDS or m["language"] not in {"go", "python"}:
            raise ValueError(f"Type invalide : {file}")
        source = relative(m["source"])
        if not source.is_dir():
            raise ValueError(f"Source absente : {source}")
        for asset in m["assets"]:
            path = relative(m["source"] + "/" + asset) if m["language"] == "python" else relative(asset)
            if not path.exists():
                raise ValueError(f"Ressource absente : {asset}")
        if m["language"] == "go" and (not re.fullmatch(r"\./[a-zA-Z0-9_./-]+", m["target"]) or ".." in Path(m["target"]).parts):
            raise ValueError(f"Cible Go invalide : {file}")
        if m["kind"] == "executable" and not re.fullmatch(r"[a-z0-9-]+", m["binary"]):
            raise ValueError(f"Nom de binaire invalide : {file}")
        modules[m["id"]] = m
    return modules


def run(args, cwd=ROOT):
    print("+", " ".join(map(str, args)), flush=True)
    subprocess.run(args, cwd=cwd, check=True)


def git_sha():
    p = subprocess.run(["git", "rev-parse", "HEAD"], cwd=ROOT, text=True, capture_output=True)
    return p.stdout.strip() if p.returncode == 0 else None


def git_dirty():
    p = subprocess.run(["git", "status", "--porcelain"], cwd=ROOT, text=True, capture_output=True)
    return bool(p.stdout.strip()) if p.returncode == 0 else None


def destination(installing=True):
    prefix = os.environ.get("PREFIX", "/usr/local")
    if not re.fullmatch(r"/[A-Za-z0-9_./-]+", prefix) or ".." in Path(prefix).parts:
        raise ValueError("PREFIX doit être un chemin absolu simple")
    prefix = str(Path(prefix))
    destdir = os.environ.get("DESTDIR", "")
    if destdir:
        if not Path(destdir).is_absolute() or Path(destdir).resolve() == Path("/"):
            raise ValueError("DESTDIR doit désigner un répertoire absolu distinct de /")
        base = Path(destdir).resolve() / prefix.lstrip("/")
    else:
        if installing and os.environ.get("ALLOW_SYSTEM_INSTALL") != "1":
            raise ValueError("Installation système désactivée. Fournir DESTDIR ou ALLOW_SYSTEM_INSTALL=1.")
        base = Path(prefix)
    return prefix, base


def build(m):
    if m["language"] == "go":
        source = relative(m["source"])
        if m["kind"] == "executable":
            out = BUILD / m["id"] / m["binary"]
            out.parent.mkdir(parents=True, exist_ok=True)
            run(["go", "build", "-mod=readonly", "-trimpath", "-buildvcs=false", "-o", str(out), m["target"]], source)
        else:
            run(["go", "build", "-mod=readonly", m["target"]], source)
    else:
        for asset in m["assets"]:
            p = relative(m["source"]) / asset
            if not p.is_file():
                raise ValueError(f"Fichier absent : {p}")
            compile(p.read_bytes(), str(p), "exec")


def install(m, prefix, base):
    if m["kind"] == "go-library":
        raise ValueError(f'{m["id"]} est une bibliothèque Go, sans service autonome')
    build(m)
    installed = []

    def copy(src, dest):
        dest.parent.mkdir(parents=True, exist_ok=True)
        if src.is_dir():
            shutil.copytree(src, dest, dirs_exist_ok=True,
                            ignore=shutil.ignore_patterns("test-*", "__pycache__", "*.pyc"))
            installed.extend(str(p.relative_to(base)) for p in dest.rglob("*") if p.is_file())
        else:
            shutil.copy2(src, dest)
            installed.append(str(dest.relative_to(base)))

    if m["kind"] == "executable":
        copy(BUILD / m["id"] / m["binary"], base / "bin" / m["binary"])
        for asset in m["assets"]:
            target = "front" if asset == "front" else asset
            copy(relative(asset), base / "share/coord" / target)
    else:
        folder = base / "lib/coord" / m["id"]
        for asset in m["assets"]:
            src = relative(m["source"]) / asset
            copy(src, folder / src.name)
        if m["kind"] == "python":
            launcher = base / "bin" / ("coord-" + m["id"])
            launcher.parent.mkdir(parents=True, exist_ok=True)
            launcher.write_text('#!/bin/sh\nexec python3 "$(dirname "$0")/../lib/coord/' +
                                m["id"] + '/' + m["target"] + '" "$@"\n')
            launcher.chmod(0o755)
            installed.append(str(launcher.relative_to(base)))
    if m["id"] == "coord-front":
        unit = base / "share/coord/systemd/coord-front.service"
        unit.parent.mkdir(parents=True, exist_ok=True)
        unit.write_text((ROOT / "packaging/systemd/coord-front.service.in").read_text().replace("@PREFIX@", prefix))
        installed.append(str(unit.relative_to(base)))
    receipt = base / "share/coord/installed" / (m["id"] + ".json")
    receipt.parent.mkdir(parents=True, exist_ok=True)
    receipt.write_text(json.dumps({"schema": 1, "id": m["id"], "source_sha": git_sha(),
                                   "source_dirty": git_dirty(), "version": m["version"], "files": sorted(installed)}, indent=2) + "\n")


def port_status(ports):
    result = []
    for spec in ports:
        if spec.startswith("loopback:"):
            result.append({"port": spec, "state": "dynamic"})
            continue
        match = re.fullmatch(r"127\.0\.0\.1:(\d+)(?:-(\d+))?/tcp", spec)
        if not match:
            raise ValueError(f"Plage TCP invalide : {spec}")
        first, last = int(match[1]), int(match[2] or match[1])
        if not 1 <= first <= last <= 65535 or last - first > 1024:
            raise ValueError(f"Plage TCP invalide : {spec}")
        for port in range(first, last + 1):
            try:
                with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as sock:
                    sock.bind(("127.0.0.1", port))
                state = "available"
            except OSError:
                state = "unavailable"
            result.append({"port": port, "state": state})
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["catalog", "status", "ports", "doctor", "build", "test", "install"])
    parser.add_argument("--module", default=os.environ.get("MODULE", "all"))
    args = parser.parse_args()
    modules = catalog()
    if args.module != "all" and args.module not in modules:
        raise ValueError(f"Module inconnu : {args.module}")
    selected = list(modules.values()) if args.module == "all" else [modules[args.module]]
    if args.action == "catalog":
        print(json.dumps({"schema": 1, "source_sha": git_sha(), "source_dirty": git_dirty(), "modules": selected}, ensure_ascii=False, indent=2))
    elif args.action == "status":
        _, base = destination(installing=False)
        result = []
        for m in selected:
            receipt = base / "share/coord/installed" / (m["id"] + ".json")
            data = json.loads(receipt.read_text()) if receipt.is_file() else None
            result.append({"id": m["id"], "receipt": data,
                           "missing_files": [f for f in data["files"] if not (base / f).exists()] if data else []})
        print(json.dumps(result, ensure_ascii=False, indent=2))
    elif args.action == "ports":
        print(json.dumps({m["id"]: port_status(m["tcp"]) for m in selected}, indent=2))
    elif args.action == "doctor":
        print("Python", sys.version.split()[0])
        if any(m["language"] == "go" for m in selected):
            run(["go", "version"])
        print(f"Catalogue valide : {len(selected)} module(s)")
    elif args.action == "build":
        for m in selected:
            build(m)
    elif args.action == "test":
        for m in selected:
            if m["language"] == "go":
                target = "./..." if m["source"] in {"a2a", "coord-a2a"} else m["target"]
                run(["go", "test", "-mod=readonly", "-buildvcs=false", target], relative(m["source"]))
            elif m["id"] == "coord-rail":
                run(["env", "PYTHONPATH=coord-rail", sys.executable, "-m", "unittest", "discover", "-s", "coord-rail/tests"], ROOT)
                run(["env", "PYTHONPATH=coord-rail:preuves", sys.executable, "-m", "coord_rail11_stack.batterie"], ROOT)
            elif m["id"] == "llmbridge":
                run([sys.executable, "-m", "unittest", "test_llmbridge", "test_registre", "test_pont_registre"], relative(m["source"]))
            elif m["id"].startswith("coord-python-v"):
                version = m["id"].rsplit("v", 1)[1]
                run([sys.executable, "tests_coord06_v" + version + ".py"], ROOT)
            elif m["id"] == "coord-rail":
                run(["env", "PYTHONPATH=coord-rail", sys.executable, "-m", "unittest", "discover", "-s", "coord-rail/tests"])
                run(["env", "PYTHONPATH=coord-rail:preuves", sys.executable, "-m", "coord_rail11_stack.batterie"])
            else:
                run([sys.executable, "-m", "unittest", "coord_rail11", "coord_rail11_stack"], relative(m["source"]))
    elif args.action == "install":
        prefix, base = destination()
        if args.module != "all" and selected[0]["kind"] == "go-library":
            raise ValueError(f'{selected[0]["id"]} est une bibliothèque Go, sans service autonome')
        for m in selected:
            if m["kind"] == "go-library":
                print("Bibliothèque sans installation autonome :", m["id"])
            else:
                install(m, prefix, base)
        print("Installation terminée dans", base, "(aucun service activé)")


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, subprocess.CalledProcessError, SyntaxError) as exc:
        print("Erreur :", exc, file=sys.stderr)
        sys.exit(1)
