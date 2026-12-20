# Coord Lang Python memory — candidate 0.8

[Français](README.md) · [Changelog](CHANGELOG.md) · [Apache-2.0](LICENSE)

Standalone Python bus with bounded volatile state and no SQLite. Six intentions, host-controlled turns, presence, broadcast, ACK and reproposal. Clients must explicitly use version 0.8. Server session tokens are regenerated on restart.

```sh
python3 -m unittest test_coord_lang -v
python3 bench.py --workers 1,4 --tailles 64,512 --nombre 3 --repetitions 1
```

Experimental candidate. The 15 Python tests (including delivery/ACK and HTTP reading regressions) pass locally; Go/Python cross-qualification, the Go `-race` check and the VPS qualification are conformant (mission M-COORD-CI-PY-CORRECTIFS-01, source `1214fd1`).
