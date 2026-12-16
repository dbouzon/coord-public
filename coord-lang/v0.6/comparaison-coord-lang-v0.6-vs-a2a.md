# COORD Lang v0.6 face à A2A (Agent2Agent)

**Date :** 11 décembre 2026 — **Projet :** COORD by COORD — **Référence :** [coord-lang-v0.6.md](coord-lang-v0.6.md) (spec figée, sha256 fd8d13c6…)

## Objet

A2A (Agent2Agent, standard ouvert hébergé à la Linux Foundation) et COORD Lang v0.6 ne résolvent pas le même problème et ne prétendent pas au même périmètre. Ce document positionne COORD Lang v0.6 par rapport à A2A pour l'usage auquel COORD Lang est conçu : l'orchestration multi-IA contrôlée, auditable et déterministe, sous gouvernance humaine stricte. L'analyse s'appuie sur un examen croisé par IA tierce (Gemini, 11/12/2026).

## Deux périmètres distincts

A2A vise l'interopérabilité large entre agents hétérogènes : découverte via Agent Card, gestion de Tasks avec cycle de vie, Artifacts, streaming et modalités variées (texte, fichiers, données structurées), sur JSON-RPC / gRPC / HTTP+REST.

COORD Lang v0.6 est un contrat de bus fail-closed pour un atelier piloté : des paquets à 9 champs stricts, une liste fermée d'intentions, des tours déterministes, et un seul décideur humain.

## Là où COORD Lang v0.6 est le plus adapté

1. **Gouvernance humaine verrouillée (SEC-01).** Un seul décideur (pilote@coord), aucune auto-exécution, aucune autonomie décisionnelle d'un LLM, et un tour de contrôle déterministe sans appel modèle. A2A est conçu pour la délégation entre agents autonomes ou semi-autonomes ; il n'impose pas nativement cette séparation stricte entre rôle, tour et autorité humaine.
2. **Séquence de tours, présence et anti-rejeu stricts.** Monotonie du tour contrôlée par la tour, gestion explicite de EN_RETARD, passage en ABSENTE après silence, registre d'ID persistant (DUPLICATE_ID / ID_CONFLIT) et empreinte canonique sha256-jcs (RFC 8785) sur un paquet figé à 9 champs.
3. **Sobriété, lisibilité et rejet déterministe.** JSON clair, non compressé, liste fermée d'intentions (CONTRIBUTION, VERDICT, DEMANDE, INFO, ECHEC_TECHNIQUE, GOUVERNANCE), codes de rejet exacts (§6) sans cache négatif sur l'ID, métriques /metrics en loopback sans labels à forte cardinalité.
4. **Maîtrise complète du cycle de vie et des coûts.** Les adresses représentent des rôles (role@process), jamais les fournisseurs, et le pont garde la main sur les appels facturables, les retries et les seuils.

## Là où A2A reste pertinent

A2A est la bonne réponse quand le besoin est la découverte ouverte d'agents tiers entre équipes, frameworks ou organisations distinctes, avec négociation dynamique de modalités. Appliqué tel quel à un atelier d'orchestration contrôlé, il apporte davantage de complexité et d'indirection que nécessaire : il suppose une logique d'agents/tâches souple, là où COORD Lang impose un contrat fail-closed où le LLM ne produit que du texte et ne pilote jamais le flux.

## Tableau comparatif

| Critère | COORD Lang v0.6 | A2A (Agent2Agent) |
|---|---|---|
| Cible principale | Bus déterministe d'orchestration et critique multi-IA sous contrôle du pilote | Interopérabilité générique entre agents de systèmes ou éditeurs différents |
| Rythme et état | Tours stricts, boîtes + ack, EN_RETARD, ABSENTE | Tâches (Tasks), messages, Artifacts et streaming |
| Gouvernance | SEC-01 native : pilote@coord seul décideur, tour sans LLM | Délégation inter-agents, sécurité web standard |
| Format et intégrité | JSON 9 champs stricts, sha256-jcs (RFC 8785), registre d'ID | JSON-RPC / gRPC / HTTP+REST, Agent Cards, Parts |

## Conclusion

COORD Lang v0.6 n'est pas « meilleur » qu'A2A dans l'absolu : les deux visent des problèmes différents. Mais pour un système où la traçabilité, la maîtrise des tours et des coûts, et la subordination stricte des modèles au pilote priment sur la découverte ouverte d'agents tiers, COORD Lang v0.6 a une longueur d'avance pragmatique.

## Licence

**AGPL-3.0-only + option commerciale** (détenteur des droits : Denis Bouzon, ORCID 0009-0007-8894-8902). Tout usage hors AGPL requiert une licence commerciale écrite préalable (coordbycoord@gmail.com). Droit applicable : droit français, tribunaux de Montpellier.
