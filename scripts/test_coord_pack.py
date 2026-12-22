# Copyright © 2026 Denis Bouzon
# ORCID: https://orcid.org/0009-0007-8894-8902
# SPDX-License-Identifier: AGPL-3.0-only
import importlib.util
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

spec = importlib.util.spec_from_file_location("coord_pack", Path(__file__).with_name("coord-pack.py"))
pack = importlib.util.module_from_spec(spec)
spec.loader.exec_module(pack)


class PackagingTests(unittest.TestCase):
    def test_catalogue(self):
        modules = pack.catalog()
        self.assertIn("coord-front", modules)
        self.assertIn("coord-net", modules)
        self.assertEqual(modules["coord-net"]["kind"], "go-library")
        for module in modules.values():
            if module["language"] == "go":
                self.assertTrue((pack.relative(module["source"]) / "go.mod").is_file())

    def test_reject_paths(self):
        for value in ("../outside", "/etc/passwd"):
            with self.assertRaises(ValueError):
                pack.relative(value)

    def test_destination_requires_explicit_system_install(self):
        with patch.dict(os.environ, {"PREFIX": "/usr/local", "DESTDIR": "", "ALLOW_SYSTEM_INSTALL": "0"}):
            with self.assertRaises(ValueError):
                pack.destination()
        with tempfile.TemporaryDirectory() as stage:
            with patch.dict(os.environ, {"PREFIX": "/opt/coord", "DESTDIR": stage}):
                self.assertEqual(pack.destination()[1], Path(stage) / "opt/coord")

    def test_port_range(self):
        with patch.object(pack.socket, "socket") as sock:
            result = pack.port_status(["127.0.0.1:49153-49155/tcp", "loopback:automatique/tcp"])
            self.assertEqual([x["port"] for x in result[:3]], [49153, 49154, 49155])
            self.assertEqual(result[-1]["state"], "dynamic")
            self.assertEqual(sock.return_value.__enter__.return_value.bind.call_count, 3)
        with self.assertRaises(ValueError):
            pack.port_status(["0.0.0.0:80/tcp"])


if __name__ == "__main__":
    unittest.main()
