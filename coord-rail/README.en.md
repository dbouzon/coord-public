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

The package exposes `coord_rail11`, `coord_rail_grammar` and `coord_rail11_stack`. The tests stay out of the wheel and ship through the sdist (mission #172). The modules also run directly from the source directory without installation. Building the package requires setuptools. The TCC reference (formerly coord_rail11_stack.py) now lives in preuves/coord_rail11_stack/: same public import, unchanged test battery (mission #170).

## Contents and limits

- `coord_rail_grammar.py` implements the pure grammar layer (wire constants and regexes, error codes, presentation header II.10, LANG_ID CBOR, Ref/Frame/RejectReport/RailReject/EngineConfig types, pure turn parsing parse_turn, cross-version NACK, PATCH validation apply_op).
- `coord_rail11.py` implements the session engine (state machine, permissions, MESSAGE_ID replay checks, DATA channel) and re-exports the public API.
- `tests/test_coord_rail11.py` holds the full 68-test battery, moved out of the engine (mission #172).
- `preuves/coord_rail11_stack/` (formerly coord-rail/coord_rail11_stack.py, mission #170) implements the TCC envelope, HELLO negotiation and wire-level tests.
- `spec/` contains the frozen protocol specification.

The reference engine performs no network calls and does not invoke an LLM. Operational transport and provider integrations belong to the relevant COORD modules. Test results are local qualification evidence.

## License

Copyright © 2026 Denis Bouzon. [AGPL-3.0-only](LICENSE), with a separate [commercial licensing option](LICENSE-COMMERCIALE.md).
