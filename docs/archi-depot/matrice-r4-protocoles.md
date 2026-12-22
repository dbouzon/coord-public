<!--
Copyright © 2026 Denis Bouzon | ORCID https://orcid.org/0009-0007-8894-8902 | SPDX-License-Identifier: AGPL-3.0-only
-->

# Matrice R4 — inventaire fichier des protocoles et schémas (lot 1, v2)

Mission M-COORD-ARCHI-DEPOT-01 (issue #241). Base : main `5286b07`. Une ligne par blob de l'arbre Git (`git ls-tree -r --name-only 5286b07 coord-rail coord-lang coord-net schemas`), chemin exact, classe, destination exacte unique ou exception motivée. Couverture contrôlée par `controle-couverture.py` (sortie : `controle-couverture-sortie.txt`).

| Chemin exact | Classe | Destination exacte |
|---|---|---|
| `coord-lang/CHANGELOG.md` | Documentation/Licence | protocols/coord-lang/CHANGELOG.md |
| `coord-lang/LICENSE.md` | Documentation/Licence | protocols/coord-lang/LICENSE.md |
| `coord-lang/README.en.md` | Documentation/Licence | protocols/coord-lang/README.en.md |
| `coord-lang/README.md` | Documentation/Licence | protocols/coord-lang/README.md |
| `coord-lang/v0.5.5/coord-lang-v0.5.5.md` | Documentation/Licence | protocols/coord-lang/spec/coord-lang-v0.5.5.md |
| `coord-lang/v0.5.5/rapports/rapport-stress-v0.5.5-2026-12-10.md` | Documentation/Licence | docs/rapports/coord-lang/rapport-stress-v0.5.5-2026-12-10.md |
| `coord-lang/v0.6/comparaison-coord-lang-v0.6-vs-a2a.md` | Documentation/Licence | protocols/coord-lang/spec/comparaison-coord-lang-v0.6-vs-a2a.md |
| `coord-lang/v0.6/coord-lang-v0.6-release-notes.en.md` | Documentation/Licence | protocols/coord-lang/spec/coord-lang-v0.6-release-notes.en.md |
| `coord-lang/v0.6/coord-lang-v0.6.md` | Documentation/Licence | protocols/coord-lang/spec/coord-lang-v0.6.md |
| `coord-lang/v0.6/rapports/rapport-stress-ab-v0.6-2026-12-11.md` | Documentation/Licence | docs/rapports/coord-lang/rapport-stress-ab-v0.6-2026-12-11.md |
| `coord-lang/v0.7/CHANGELOG.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/LICENSE.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/README.fr.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/README.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/annuaire.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/annuaire_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/defis.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/fiches.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/heartbeat_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/historique.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/increment3_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/increment4_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/increment5_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/instantanes.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/persistance.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/recettes_release_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/stress_test.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/annuaire/types.go` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/docs/LICENSING.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/docs/coord-lang-v0.7.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/docs/implementation.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/docs/release-notes-v0.7.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/docs/stress-test-report.md` | Documentation/Licence | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/go.mod` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.7/go.sum` | Go (module autonome) | EN PLACE (exception motivée : module Go autonome, arbitrage vers go/ en lot dédié, R2/R9) |
| `coord-lang/v0.8/README.md` | Documentation/Licence | protocols/coord-lang/README-v0.8.md |
| `coord-lang/v0.8/coord-lang-c/python/CLIENT-EXTERNE.md` | Documentation/Licence | docs/contrats/CLIENT-EXTERNE-coord-lang-c.md |
| `coord-lang/v0.8/coord-lang-c/python/README.md` | Documentation/Licence | protocols/coord-lang/python/coord-lang-c/README.md |
| `coord-lang/v0.8/coord-lang-c/python/client_lang_c.py` | Python | protocols/coord-lang/python/coord-lang-c/client_lang_c.py |
| `coord-lang/v0.8/coord-lang-c/python/coord_lang_c.py` | Python | protocols/coord-lang/python/coord-lang-c/coord_lang_c.py |
| `coord-lang/v0.8/coord-lang-c/python/coord_net.py` | Python | protocols/coord-lang/python/coord-lang-c/coord_net.py |
| `coord-lang/v0.8/coord-lang-c/python/coord_tcc.py` | Python | protocols/coord-lang/python/coord-lang-c/coord_tcc.py |
| `coord-lang/v0.8/coord-lang-c/python/fixtures_c.py` | Python | protocols/coord-lang/python/coord-lang-c/fixtures_c.py |
| `coord-lang/v0.8/coord-lang-c/python/hote_lang_c.py` | Python | protocols/coord-lang/python/coord-lang-c/hote_lang_c.py |
| `coord-lang/v0.8/coord-lang-c/python/mesures/spike_c.jsonl` | Mesure | preuves/mesures/coord-lang-c/spike_c.jsonl |
| `coord-lang/v0.8/coord-lang-c/python/spike.log` | Journal | preuves/mesures/coord-lang-c/spike.log |
| `coord-lang/v0.8/coord-lang-c/python/spike_c.py` | Python | protocols/coord-lang/python/coord-lang-c/spike_c.py |
| `coord-lang/v0.8/coord-lang-c/python/test_client_lang_c.py` | Python | protocols/coord-lang/python/coord-lang-c/test_client_lang_c.py |
| `coord-lang/v0.8/coord-lang-c/python/test_coord_lang_c.py` | Python | protocols/coord-lang/python/coord-lang-c/test_coord_lang_c.py |
| `coord-lang/v0.8/coord-lang-python/README.md` | Documentation/Licence | protocols/coord-lang/python/README.md |
| `coord-lang/v0.8/coord-lang-python/bench.py` | Python | protocols/coord-lang/python/bench.py |
| `coord-lang/v0.8/coord-lang-python/coord_lang.py` | Python | protocols/coord-lang/python/coord_lang.py |
| `coord-lang/v0.8/coord-lang-python/qualification.sh` | Autre | protocols/coord-lang/python/qualification.sh |
| `coord-lang/v0.8/coord-lang-python/test_coord_lang.py` | Python | protocols/coord-lang/python/test_coord_lang.py |
| `coord-lang/v0.8/coord-lang-python/test_correctifs_coord.py` | Python | protocols/coord-lang/python/test_correctifs_coord.py |
| `coord-net/CHANGELOG.md` | Documentation/Licence | protocols/coord-net/CHANGELOG.md |
| `coord-net/LICENSE.md` | Documentation/Licence | protocols/coord-net/LICENSE.md |
| `coord-net/README.en.md` | Documentation/Licence | protocols/coord-net/README.en.md |
| `coord-net/README.md` | Documentation/Licence | protocols/coord-net/README.md |
| `coord-net/v0.45.5/coord-net-v0.45.5.md` | Documentation/Licence | protocols/coord-net/spec/coord-net-v0.45.5.md |
| `coord-net/v0.45.5/rapports/coord-net-stress-p1-p9.md` | Documentation/Licence | docs/rapports/coord-net/coord-net-stress-p1-p9.md |
| `coord-net/v0.47/coord-net-v0.47.md` | Documentation/Licence | protocols/coord-net/spec/coord-net-v0.47.md |
| `coord-rail/CHANGELOG.md` | Documentation/Licence | protocols/coord-rail/CHANGELOG.md |
| `coord-rail/LICENSE` | Documentation/Licence | protocols/coord-rail/LICENSE |
| `coord-rail/LICENSE-COMMERCIALE.md` | Documentation/Licence | protocols/coord-rail/LICENSE-COMMERCIALE.md |
| `coord-rail/LICENSE.md` | Documentation/Licence | protocols/coord-rail/LICENSE.md |
| `coord-rail/README.en.md` | Documentation/Licence | protocols/coord-rail/README.en.md |
| `coord-rail/README.md` | Documentation/Licence | protocols/coord-rail/README.md |
| `coord-rail/banc/banc_rail_net.py` | Python | protocols/coord-rail/python/banc_rail_net.py |
| `coord-rail/banc/banc_rail_pile.py` | Python | protocols/coord-rail/python/banc_rail_pile.py |
| `coord-rail/banc/vecteurs_rail_net.json` | Vecteur | protocols/coord-rail/vectors/vecteurs_rail_net.json |
| `coord-rail/banc/vecteurs_rail_pile.json` | Vecteur | protocols/coord-rail/vectors/vecteurs_rail_pile.json |
| `coord-rail/coord_rail11.py` | Python | protocols/coord-rail/coord_rail11.py |
| `coord-rail/spec/coord-rail-v3-9-integrale.md` | Documentation/Licence | protocols/coord-rail/spec/coord-rail-v3-9-integrale.md |
| `schemas/call-error.schema.json` | Vecteur | docs/schemas/call-error.schema.json |
| `schemas/call-result.schema.json` | Vecteur | docs/schemas/call-result.schema.json |
| `schemas/call-state.schema.json` | Vecteur | docs/schemas/call-state.schema.json |
| `schemas/call.schema.json` | Vecteur | docs/schemas/call.schema.json |
| `schemas/habilitations.schema.json` | Vecteur | docs/schemas/habilitations.schema.json |
| `schemas/identity.schema.json` | Vecteur | docs/schemas/identity.schema.json |
| `schemas/message.schema.json` | Vecteur | docs/schemas/message.schema.json |
| `schemas/ordre.schema.json` | Vecteur | docs/schemas/ordre.schema.json |
| `schemas/vector-jcs.schema.json` | Vecteur | docs/schemas/vector-jcs.schema.json |
| `schemas/vector.schema.json` | Vecteur | docs/schemas/vector.schema.json |
| `schemas/verdict.schema.json` | Vecteur | docs/schemas/verdict.schema.json |

**Exception motivée (coord-lang/v0.7)** : module Go autonome (go.mod, go.sum, 14 sources + tests, docs). La cible protocols/coord-lang est Python autonome ; le module ne peut pas y être déplacé sans rompre ses imports. Conservation en place au lot 1, arbitrage de destination (go/ ou module séparé) en lot dédié après inventaire des consommateurs (R2/R9). Colision entre versions : aucune (chaque destination intègre le nom de version ou un nom de fichier unique).
**Vecteurs normatifs vs batterie** : les 2 fichiers vecteurs de banc Rail sont des vecteurs de batterie (tests), distincts des 25 vecteurs normatifs de docs/conformite-v15 ; la distinction est conservée dans le plan de lecture racine.