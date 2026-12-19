# COORD Rail — standalone reference module

[Français](README.md) · [Changelog](CHANGELOG.md) · [License](LICENSE.md)

COORD Rail provides the Python reference engine for the RAIL grammar and state machine, plus an independent implementation of the TCC wire envelope. Runtime dependencies are limited to the Python standard library. No network access or API keys are required for the tests.

## Versions

The engine is v1.2.1, the wire dictionary v1.1, TCC v0.2, and the frozen specification v3.9. These versions identify separate components. See [the specification](spec/coord-rail-v3-9-integrale.md) and [the changelog](CHANGELOG.md).

## Install and test

From the repository root (mission #170: pyproject.toml and the build command live at the root), using Python 3.10 or later:

```sh
python3 -m pip install .
PYTHONPATH=coord-rail python3 -m unittest discover -s coord-rail/tests
PYTHONPATH=coord-rail:preuves python3 -m coord_rail11_stack.batterie
```

The engine is the single-file `coord_rail11` module; the TCC reference lives in `preuves/coord_rail11_stack`. The tests stay out of the wheel and ship through the sdist (mission #172). The modules also run directly from the source directory without installation. Building the package requires setuptools. The TCC reference (formerly coord_rail11_stack.py) now lives in preuves/coord_rail11_stack/: same public import, unchanged test battery (mission #170).

## Contents and limits

- `coord_rail11.py` is the single-file, self-contained and self-tested reference engine v1.2.2 (grammar, session, wire constants, all in one file; single-file generation restored by pilot decision after mission #172; M-COORD-RAIL-FIX-01 fixes included). Run the full battery with `python3 coord_rail11.py` (74 tests, all green, byte-exact spec vectors included).
- `preuves/coord_rail11_stack/` (formerly coord-rail/coord_rail11_stack.py, mission #170) implements the TCC envelope, HELLO negotiation and wire-level tests.
- `spec/` contains the frozen protocol specification.
- `preuves/coord_rail11_stack/` (formerly coord-rail/coord_rail11_stack.py, mission #170) implements the TCC envelope, HELLO negotiation and wire-level tests.
- `spec/` contains the frozen protocol specification.

The reference engine performs no network calls and does not invoke an LLM. Operational transport and provider integrations belong to the relevant COORD modules. Test results are local qualification evidence.

## License

Copyright © 2026 Denis Bouzon. [AGPL-3.0-only](LICENSE), with a separate [commercial licensing option](LICENSE-COMMERCIALE.md).
