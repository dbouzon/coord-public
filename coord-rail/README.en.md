# COORD Rail — standalone reference module

[Français](README.md) · [Changelog](CHANGELOG.md) · [License](LICENSE.md)

COORD Rail provides the Python reference engine for the RAIL grammar and state machine, plus an independent implementation of the TCC wire envelope. Runtime dependencies are limited to the Python standard library. No network access or API keys are required for the tests.

## Versions

The engine is v1.2.1, the wire dictionary v1.1, TCC v0.2, and the frozen specification v3.9. These versions identify separate components. See [the specification](spec/coord-rail-v3-9-integrale.md) and [the changelog](CHANGELOG.md).

## Install and test

From this directory, using Python 3.10 or later:

```sh
python3 -m pip install .
python3 coord_rail11.py
python3 coord_rail11_stack.py
```

The package exposes `coord_rail11` and `coord_rail11_stack`. The two scripts also run directly from the source directory without installation. Building the package requires setuptools.

## Contents and limits

- `coord_rail11.py` implements parsing, serialization, session state, replay checks and sequential PATCH validation.
- `coord_rail11_stack.py` implements the TCC envelope, HELLO negotiation and wire-level tests.
- `spec/` contains the frozen protocol specification.

The reference engine performs no network calls and does not invoke an LLM. Operational transport and provider integrations belong to the relevant COORD modules. Test results are local qualification evidence.

## License

Copyright © 2026 Denis Bouzon. [AGPL-3.0-only](LICENSE), with a separate [commercial licensing option](LICENSE-COMMERCIALE.md).
