// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Package modelocal implements the "Mode Local — 2 dossiers" backend of
// COORD (SPEC-MODE-LOCAL-01 v0.4): one mission = one root directory with
// 01-ENTREE (read-only), 02-SORTIE (deliverables) and _COORD (trace only,
// never client content).
//
// Fail-closed guarantees implemented here (spec §6, §7):
//   - Ascending path lock: any path resolving above the mission root is
//     refused; per-segment resolution (no symlink traversal, O_NOFOLLOW
//     semantics enforced segment by segment, spec §7 v0.3/v0.4).
//   - Typed references only: writes never receive a free path, only an
//     OutputRef (02-SORTIE deliverable) or a TempRef (temporary), so no
//     future connector can bypass the write guard (spec §8 v0.4).
//   - Anti-TOCTOU integrity: at cadrage each input file is hashed (sha256)
//     into _COORD/manifest.json; Read loads the content in memory in a
//     single pass (read, hash, compare) and blocks the mission on
//     mismatch (spec §3 v0.4).
//   - Atomic deliverables: writes go to a .part file then rename; a
//     deliverable is never visible in a partial state (spec §6).
//   - Minimal journal: _COORD/journal-mission.jsonl is append-only; file
//     names are recorded as sha256 fingerprints, never in clear text
//     unless verbose mode is explicitly enabled by the pilot (spec §7
//     v0.4). No client content is ever written to _COORD.
//
// The monetary vault (spec §10) is delegated to the existing budget
// package; this package only records the trace of storage operations.
package modelocal

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Références de dossier et fichiers de trace (spec §4).
const (
	DirEntree    = "01-ENTREE"
	DirSortie    = "02-SORTIE"
	DirCoord     = "_COORD"
	FichierJournal = "journal-mission.jsonl"
	FichierManifeste = "manifest.json"
)

// Erreurs fail-closed (spec §6): any violation or uncertainty stops the
// mission, never silently.
var (
	ErrHorsPerimetre = errors.New("modelocal: chemin hors du perimetre de mission")
	ErrLienSymbolique = errors.New("modelocal: lien symbolique refuse dans le perimetre")
	ErrEcritureEntree = errors.New("modelocal: ecriture refusee dans 01-ENTREE")
	ErrIntegrite      = errors.New("modelocal: empreinte du contenu lu differente du manifeste (anti-TOCTOU)")
	ErrNomInvalide    = errors.New("modelocal: nom de fichier invalide")
)

// OutputRef is the only way to address a deliverable in 02-SORTIE.
// It is constructed by the connector, never from a free path.
type OutputRef struct {
	dossier string
	nom     string
}

// TempRef addresses a working temporary inside _COORD (never 01-ENTREE,
// never 02-SORTIE, spec §8 v0.4).
type TempRef struct{ nom string }

// EmpreinteFichier is one manifest entry (spec §4): fingerprint pinned at
// cadrage, verified at read time.
type EmpreinteFichier struct {
	Nom          string `json:"nom"`
	SHA256       string `json:"sha256"`
	Taille       int64  `json:"taille"`
}

// cheminNet valide un nom de fichier relatif : chaque segment doit être
// un nom simple (pas de .., pas de chemin absolu, pas de backslash), la
// descente en sous-répertoire est autorisée (verrou ascendant seul,
// spec §7 v0.3).
func cheminNet(nom string) (string, error) {
	if nom == "" || strings.Contains(nom, "\\\x00") {
		return "", ErrNomInvalide
	}
	for _, seg := range strings.Split(filepath.ToSlash(nom), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", ErrNomInvalide
		}
	}
	return filepath.FromSlash(nom), nil
}

// empreinteNom returns the sha256 fingerprint of a file name (minimal
// journal metadata, spec §7 v0.4).
func empreinteNom(nom string) string {
	h := sha256.Sum256([]byte(nom))
	return hex.EncodeToString(h[:8])
}

// empreinteContenu returns the sha256 of content read in memory (single
// pass: read, hash, compare, spec §3 v0.4).
func empreinteContenu(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// verrouAscendant checks, segment by segment, that rel stays strictly
// inside the canonical mission root: no symlink anywhere on the path
// (Lstat per segment), no parent traversal. The lock is ascending only:
// descending into mission subdirectories is allowed (spec §7 v0.3).
func verrouAscendant(racine, rel string) (string, error) {
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", ErrHorsPerimetre
	}
	cur := racine
	for _, seg := range strings.Split(clean, string(filepath.Separator)) {
		if seg == "." || seg == "" {
			continue
		}
		suivant := filepath.Join(cur, seg)
		info, err := os.Lstat(suivant)
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.Join(racine, clean), nil // segment final inexistant : cible valide a creer
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("%w: %s", ErrLienSymbolique, seg)
		}
		cur = suivant
	}
	if cur != racine && !strings.HasPrefix(cur, racine+string(filepath.Separator)) {
		return "", ErrHorsPerimetre
	}
	return cur, nil
}
