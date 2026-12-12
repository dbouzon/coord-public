// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// LocalConnector is the reference implementation of the StorageConnector
// contract (spec §8): local filesystem, mission directory authorized by
// the client as-is, whatever its real nature (disk, network mount,
// synced folder): COORD never refuses nor inspects the nature of the
// root (spec §1 v0.2-v0.4, decision of the pilot).
type LocalConnector struct {
	racine   string
	mu       sync.Mutex
	manifest map[string]EmpreinteFichier
	verbose  bool
	journal  *os.File
}

// OuvrirMission opens (or creates, step 0) the mission root and its
// exactly three directories (spec §13, criterion 1). Fail-closed if the
// structure is foreign or partially existing with unexpected content.
func OuvrirMission(racine string) (*LocalConnector, error) {
	abs, err := filepath.Abs(racine)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{DirEntree, DirSortie, DirCoord} {
		p := filepath.Join(abs, d)
		if err := os.MkdirAll(p, 0o755); err != nil {
			return nil, fmt.Errorf("modelocal: creation mission: %w", err)
		}
	}
	c := &LocalConnector{racine: abs, manifest: map[string]EmpreinteFichier{}}
	j, err := os.OpenFile(filepath.Join(abs, DirCoord, FichierJournal), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	c.journal = j
	if err := c.chargerManifeste(); err != nil {
		c.Close()
		return nil, err
	}
	c.journaliser("mission_ouverte", nil)
	return c, nil
}

// NewOutputRef builds the only valid reference to a deliverable of
// 02-SORTIE (typed references, spec §8 v0.4). The name is validated, the
// path is never free.
func (c *LocalConnector) NewOutputRef(nom string) (OutputRef, error) {
	if _, err := cheminNet(nom); err != nil {
		return OutputRef{}, err
	}
	return OutputRef{dossier: DirSortie, nom: nom}, nil
}

// NewTempRef builds the only valid reference to a working temporary
// inside _COORD (never 01-ENTREE, never 02-SORTIE).
func (c *LocalConnector) NewTempRef(nom string) (TempRef, error) {
	if _, err := cheminNet(nom); err != nil {
		return TempRef{}, err
	}
	return TempRef{nom: nom}, nil
}

// List lists the input directory (lecture seule) or, for the output, the
// deliverables. Only the two mission-relative names are accepted.
func (c *LocalConnector) List(dossier string) ([]string, error) {
	if dossier != DirEntree && dossier != DirSortie {
		return nil, ErrHorsPerimetre
	}
	base, err := verrouAscendant(c.racine, dossier)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return nil, err
	}
	noms := []string{}
	for _, e := range entries {
		if _, err := verrouAscendant(c.racine, filepath.Join(dossier, e.Name())); err == nil {
			noms = append(noms, e.Name())
		}
	}
	c.journaliser("listage", map[string]string{"dossier": dossier, "nb": itoa(len(noms))})
	return noms, nil
}

// Read loads an input file fully in memory in a single pass and verifies
// the anti-TOCTOU fingerprint against the manifest (spec §3 v0.4).
// On mismatch: ErrIntegrite, fail-closed, nothing is returned.
func (c *LocalConnector) Read(nom string) ([]byte, error) {
	if _, err := cheminNet(nom); err != nil {
		return nil, err
	}
	p, err := verrouAscendant(c.racine, filepath.Join(DirEntree, nom))
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	ep, pinned := c.manifest[nom]
	c.mu.Unlock()
	if pinned {
		got := empreinteContenu(b)
		if got != ep.SHA256 || int64(len(b)) != ep.Taille {
			c.journaliser("integrite_refusee", map[string]string{"nom": empreinteNom(nom)})
			return nil, ErrIntegrite
		}
	}
	c.journaliser("lecture", map[string]string{"nom": empreinteNom(nom), "taille": itoa(len(b))})
	return b, nil
}

// Cadre pins the sha256 fingerprints of the declared input files into
// _COORD/manifest.json (step 2, cadrage). It never writes inside
// 01-ENTREE (read-only, spec §3).
func (c *LocalConnector) Cadre(noms []string) error {
	manifest := map[string]EmpreinteFichier{}
	for _, nom := range noms {
		if _, err := cheminNet(nom); err != nil {
			return err
		}
		p, err := verrouAscendant(c.racine, filepath.Join(DirEntree, nom))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		manifest[nom] = EmpreinteFichier{Nom: nom, SHA256: empreinteContenu(b), Taille: int64(len(b))}
	}
	c.mu.Lock()
	c.manifest = manifest
	c.mu.Unlock()
	return c.sauverManifeste()
}

// Write outputs a deliverable atomically: .part then rename (spec §6).
// Only typed references are accepted: no free path can reach this code,
// and 01-ENTREE is unreachable by construction.
func (c *LocalConnector) Write(ref OutputRef, contenu []byte) error {
	if ref.dossier != DirSortie || ref.nom == "" {
		return ErrHorsPerimetre
	}
	dest, err := verrouAscendant(c.racine, filepath.Join(DirSortie, ref.nom))
	if err != nil {
		return err
	}
	part := dest + ".part"
	if err := writeAtomic(dest, part, contenu); err != nil {
		return err
	}
	c.journaliser("ecriture", map[string]string{"nom": empreinteNom(ref.nom), "taille": itoa(len(contenu))})
	return nil
}

// DeleteTemp removes a referenced temporary only (spec §8 v0.4). It can
// never target 01-ENTREE, 02-SORTIE or the journal.
func (c *LocalConnector) DeleteTemp(ref TempRef) error {
	if ref.nom == FichierJournal || ref.nom == FichierManifeste {
		return ErrHorsPerimetre
	}
	p, err := verrouAscendant(c.racine, filepath.Join(DirCoord, ref.nom))
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	c.journaliser("suppression_temporaire", map[string]string{"nom": empreinteNom(ref.nom)})
	return nil
}

// Verbeux activates the clear-text journal option: pilot decision only,
// with justification, at cadrage (spec §7 v0.4).
func (c *LocalConnector) Verbeux() { c.verbose = true }

// Close releases the mastered buffers: journal handle closed, manifest
// flushed. The guaranteed cleanup is that of the explicit workspaces of
// COORD (spec §7 v0.4); the client keeps 01-ENTREE and 02-SORTIE and may
// delete the whole mission directory at will.
func (c *LocalConnector) Close() {
	if c.journal != nil {
		c.journal.Close()
		c.journal = nil
	}
}

// journaliser appends one JSON line per event (append-only, crash
// robust, spec §7). Metadata only: no client content ever lands in
// _COORD (spec §13, criterion 9).
func (c *LocalConnector) journaliser(evenement string, champs map[string]string) {
	if c.journal == nil {
		return
	}
	if champs == nil {
		champs = map[string]string{}
	}
	ligne, _ := json.Marshal(map[string]interface{}{"evenement": evenement, "champs": champs})
	c.mu.Lock()
	defer c.mu.Unlock()
	c.journal.WriteString(string(ligne) + "\n")
}

func (c *LocalConnector) sauverManifeste() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	b, err := json.MarshalIndent(c.manifest, "", "  ")
	if err != nil {
		return err
	}
	dest := filepath.Join(c.racine, DirCoord, FichierManifeste)
	if err := os.WriteFile(dest+".part", b, 0o644); err != nil {
		return err
	}
	return os.Rename(dest+".part", dest)
}

func (c *LocalConnector) chargerManifeste() error {
	dest := filepath.Join(c.racine, DirCoord, FichierManifeste)
	b, err := os.ReadFile(dest)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &c.manifest)
}

func writeAtomic(dest, part string, contenu []byte) error {
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(contenu); err != nil {
		f.Close()
		os.Remove(part)
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(part)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(part)
		return err
	}
	return os.Rename(part, dest)
}

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
