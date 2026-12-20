# Coord Net and TCC in Python

[Français](README.md) · [Changelog](CHANGELOG.md) · [License](../../LICENSE)

Standalone TCC v0.2 and CNET v2 implementation. The network path covers LANG; the TCC codec supports LANG and RAIL. Applications supply a callback. No database is required.

Run from this directory

```sh
python3 -m unittest test_tcc test_net -v
```

47 tests are expected. Cross-language Go/Python qualification was reported on the development VPS. The command above runs the public Python tests. Final independent acceptance: ACCEPTED WITH NON-BLOCKING RESERVATIONS (third review); the portability reservation was corrected before the merge into the development repository's main (merge SHA `9fc730bba8625a2433d0ba4b98eec9eb9673f339`). The modules published here are byte-for-byte identical to the merged source (verified by blob SHA).

AGPL-3.0-or-later with a commercial option. See [license](../../LICENSE) and [commercial terms](../../LICENSE-COMMERCIALE.md). Denis Bouzon · [ORCID](https://orcid.org/0009-0007-8894-8902).

## JSON/CBOR fix — 20/12/2026

The JSON parser rejects NaN, infinities and duplicate keys, including in maps returned by discovery. The negotiation CBOR encoder enforces the Python decoder’s limits: 16 items per collection, depth 8 and 1,024 bytes total.

50 Python tests passed locally. Cross-language Go/Python qualification of this fix remains to be rerun on the VPS.
