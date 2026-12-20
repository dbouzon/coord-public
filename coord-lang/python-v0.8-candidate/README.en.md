# Coord Lang Python memory — candidate 0.8

[Français](README.md) · [Changelog](CHANGELOG.md) · [Apache-2.0](LICENSE)

Standalone Python bus with bounded volatile state and no SQLite. Six intentions, host-controlled turns, presence, broadcast, ACK and reproposal. Clients must explicitly use version 0.8. Server session tokens are regenerated on restart.

```sh
python3 -m unittest test_coord_lang -v
python3 bench.py --workers 1,4 --tailles 64,512 --nombre 3 --repetitions 1
```

Experimental candidate. Twelve Python tests and four benchmark cells passed locally. Go/Python interoperability, Go race tests and VPS qualification remain pending. Turns are limited to 0..2^53−1. State is lost on restart; business idempotency belongs to the application. This candidate carries Apache-2.0; other components retain their own licenses.
