// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordclient est le SDK Go de Coord-Connect (mission
// M-COORD-CONNECT-01, spec figée docs/spec-coord-connect-v0.5.md) :
// il permet à toute application tierce de participer au bus HTTP JSON
// COORD Lang v0.7 (spec figée docs/coord-lang-v0.7.md, sur base normative v0.6
// épinglée pour id/empreinte/ack/rejets) sans implémenter
// JCS, le polling, l'idempotence ni la gestion des rejets.
//
// Le connecteur est sans état métier propre : il ne conserve qu'un état
// technique limité au journal de reprise et d'idempotence (§5.3 de la spec).
// Toute la logique normative reste dans la tour de contrôle ; le SDK
// n'est qu'un client du bus. Fail-closed partout : jamais de perte
// silencieuse, jamais de ré-implémentation locale des grammaires du
// langage (coordlang.ValiderForme, coordlang.EmpreinteJCS, jcs.Canonical
// sont les sources uniques réutilisées).
//
// Licence : AGPL-3.0 + option commerciale (décision pilote 12/12/2026).
// Aucune clé ni secret dans le code ni les journaux ; le jeton n'est
// jamais passé en CLI et est expurgé par valeur ([EXPURGE]) avant toute
// écriture de journal et avant tout envoi au bus.
package coordclient

//
// Pivot v0.5 (décision pilote 12/12/2026) : Coord Lang v0.7 uniquement, atelier ;
// couche annuaire live §5.7 active par défaut (announce/heartbeat 30 s/withdraw,
// erreurs jamais fatales, SEC-01).
