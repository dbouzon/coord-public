# Revue croisée de la licence (validation finale)

Ce document est le dossier de validation soumis aux IA partenaires (ChatGPT, Gemini, Meta IA) avant la publication de la licence BSL 1.1 de ce dépôt. Il contient le contexte, le texte intégral de la LICENSE et les questions posées, tel que transmis.

Verdicts reçus : A_CORRIGER (ChatGPT, deux tours), A_CORRIGER (Meta IA), puis **PLAN_ACCEPTE** (Gemini, revue finale) après application des corrections.

---

CONTEXTE : Projet COORD (coord.anhydra.fr), orchestration multi-agents sous gouvernance humaine, auteur Denis Bouzon. Le depot public GitHub dbouzon/coord-public est une archive de preuve (moteurs Python v1.4/v1.5, tests, demo, guide). Apres trois rounds de critique croisee (Gemini, ChatGPT, Meta IA), la licence finale est la BSL 1.1 ci-dessous. Objectifs : source-visible pour preuve de paternite et evaluation par des clients potentiels, MAIS verrou commercial : aucun usage en production ni service a des tiers sans licence privee. Le moteur Go de production et le front ne sont pas publies. Versions <= v1.0.0 restent AGPL-3.0 pour leurs copies. Moteur Go/front : proprietaires. Marque : depot INPI planifie. Soleau : planifie.

===== DOCUMENT 1 : LICENSE (texte integral, commit 6910cf1) =====

License text copyright (c) 2020 MariaDB Corporation Ab, All Rights Reserved.
"Business Source License" is a trademark of MariaDB Corporation Ab.

Parameters

Licensor:             Denis Bouzon (ORCID 0009-0007-8894-8902)
Licensed Work:        COORD, versions 1.4 and 1.5, as published in the
                      repository https://github.com/dbouzon/coord-public at
                      each tagged release, consisting of the Python
                      orchestration engines, their test batteries, run
                      scripts, demo and documentation contained in that
                      repository at the tagged release. This License does not
                      cover any other version, the Go production engine, the
                      front-end, the COORD trademark or logos, or any private
                      repository.
                      The Licensed Work is (c) 2026 Denis Bouzon.
Additional Use Grant:  You may use the Licensed Work for evaluation, study,
                      review, testing and personal experimentation, provided
                      such use is strictly non-production and does not
                      provide, directly or indirectly, a product or service
                      to any third party. "Production" means any environment
                      other than a local, isolated, single-user development
                      environment; staging, pre-production, pilot,
                      customer-facing and revenue-generating environments are
                      production. Without a separate written commercial
                      license from the Licensor, the Licensed Work may not
                      be used: (i) in any production environment, even if
                      labelled as a test, demo, POC, trial or evaluation;
                      (ii) to host, operate, demonstrate or support a product
                      or service for any third party, whether paid or free;
                      (iii) to develop, train, fine-tune, benchmark or
                      improve a competing product or service.
                      Contact for commercial licensing: coordbycoord@gmail.com
Change Date:          Four years from the date the specific version of the
                      Licensed Work is first published under this License.
Change License:       GNU Affero General Public License v3.0 only (AGPL-3.0
                      only), as published by the Free Software Foundation.

For information about commercial licensing arrangements for the Licensed
Work, please contact coordbycoord@gmail.com.

Notice

Business Source License 1.1

Terms

The Licensor hereby grants you the right to copy, modify, create derivative
works, redistribute, and make non-production use of the Licensed Work. The
Licensor may make an Additional Use Grant, above, permitting limited production use.

Effective on the Change Date, or the fourth anniversary of the first publicly
available distribution of a specific version of the Licensed Work under this
License, whichever comes first, the Licensor hereby grants you rights under
the terms of the Change License, and the rights granted in the paragraph
above terminate.

If your use of the Licensed Work does not comply with the requirements
currently in effect as described in this License, you must purchase a
commercial license from the Licensor, its affiliated entities, or authorized
resellers, or you must refrain from using the Licensed Work.

All copies of the original and modified Licensed Work, and derivative works
of the Licensed Work, are subject to this License. This License applies
separately for each version of the Licensed Work and the Change Date may vary
for each version of the Licensed Work released by Licensor.

You must conspicuously display this License on each original or modified copy
of the Licensed Work. If you receive the Licensed Work in original or
modified form from a third party, the terms and conditions set forth in this
License apply to your use of that work.

Any use of the Licensed Work in violation of this License will automatically
terminate your rights under this License for the current and all other
versions of the Licensed Work.

This License does not grant you any right in any trademark or logo of
Licensor or its affiliates (provided that you may use a trademark or logo of
Licensor as expressly required by this License).

TO THE EXTENT PERMITTED BY APPLICABLE LAW, THE LICENSED WORK IS PROVIDED ON
AN "AS IS" BASIS. LICENSOR HEREBY DISCLAIMS ALL WARRANTIES AND CONDITIONS,
EXPRESS OR IMPLIED, INCLUDING (WITHOUT LIMITATION) WARRANTIES OF
MERCHANTABILITY, FITNESS FOR A PARTICULAR PURPOSE, NON-INFRINGEMENT, AND
TITLE.

Additional Terms (annex to, and not a modification of, the Business Source
License 1.1 text above)

1. Non-retroactivity. Versions of this repository up to and including release
   v1.0.0 were published under the GNU Affero General Public License v3.0
   (AGPL-3.0) as originally published and remain so licensed for the copies
   obtained under that license. Rights already acquired under AGPL-3.0 for
   those versions are not revoked by this file. This Business Source License
   1.1 applies to versions of this repository published after v1.0.0.

2. Change License scope. The Change License applies only to the specific
   version of the Licensed Work first published under this License whose
   Change Date has occurred. It does not grant any right to later versions,
   to the Go production engine, or to the front-end, which remain
   proprietary. The Licensor may release later versions under different
   terms.

3. Patents. No patent license is granted by implication under this License,
   except as strictly necessary to use the Licensed Work as expressly
   permitted above.

4. Governing law. This License is governed by French law. Any dispute shall
   be submitted to the competent courts of Montpellier, France.


===== DOCUMENT 2 : section Licence du README.md (pour coherrence) =====

## Licence (en clair)


Ce dépôt est **source-available** sous la **Business Source License 1.1** (voir [`LICENSE`](LICENSE)) :

- ✅ Vous pouvez **lire, étudier, copier, modifier et tester** le code pour un usage strictement **hors production**, dans un environnement de développement local isolé (y compris évaluation en entreprise).
- ❌ Vous ne pouvez **pas**, sans licence commerciale écrite : l'utiliser **en production** (staging, pilote, pré-production et tout environnement orienté client ou générateur de revenus sont de la production) ; héberger, opérer ou démontrer un produit ou service pour un tiers, même gratuit ; développer, entraîner ou évaluer un produit concurrent.
- 📅 Chaque version bascule en **AGPL-3.0 (version 3 only)** au bout de **4 ans** après sa première publication sous cette licence.
- 📐 Périmètre : le contenu du dépôt à chaque tag publié. Les versions jusqu'à v1.0.0 incluse restent sous AGPL-3.0 pour les copies déjà obtenues. Le moteur Go de production et le front ne sont pas couverts (propriétaires).
- ⚖️ Droit applicable : droit français (tribunaux de Montpellier).

**Toute licence commerciale, partenariat ou question : coordbycoord@gmail.com**



===== QUESTIONS FINALES =====
1. Le parametrage BSL 1.1 est-il desormais coherent et sans echappatoire majeure (production definie strictement, interdictions (i)-(iii), perimetre par tag, non-retroactivite v1.0.0) ?
2. Les Additional Terms (brevets, droit francais, tribunaux de Montpellier) sont-ils correctement separes du corps BSL sans le modifier ?
3. La Change Date 'Four years from the date the specific version is first published' est-elle la bonne lecture du mecanisme 'whichever comes first' ?
4. Voyez-vous un blocage restant avant la publication de la release v1.1.0 ?

Donnez un verdict final : PLAN_ACCEPTE ou A_CORRIGER (corrections precises uniquement si bloque).