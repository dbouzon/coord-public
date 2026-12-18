# coord-a2a v1.0 — notes de publication

Première publication autonome du module A2A de COORD.

## Contenu
- Rail A2A client : délégation, suivi, annulation, idempotence, résolution
  pilote exclusive (spec `docs/spec-coord-a2a-v1.0.md`).
- Socle serveur A2A mutualisable + superviseur de sous-processus.
- Agents : Mistral (deux voies), Claude Code, inférence fournisseurs
  (OpenAI, Anthropic, Azure, Gemini, Mistral) via la couche connecteurs
  fail-closed incluse.
- CLI : coord-agent, vibe-factice, claude-factice.
- Client annuaire live Coord Lang v0.7 (profil coord.directory.v1),
  inactif par défaut, erreurs E1..E4 jamais fatales.

## Qualification
go vet, go build, go test verts en isolation ; 0 EUR (factices/loopback).

## Origine
Extraction du monorepo COORD (main 87e7bfe) — voir PROVENANCE.md.
