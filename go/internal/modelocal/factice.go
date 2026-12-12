// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"os"
	"path/filepath"
	"sync"
)

// ConnecteurFactice est le connecteur de recette du contrat
// StorageConnector (critère §13-12 v0.4) : il vit sur disque dans un
// répertoire temporaire, exactement comme LocalConnector, et le même
// parcours de mission doit passer sur les deux. Il servira de gabarit
// pour vérifier les futurs connecteurs cloud : le critère sera rejoué
// tel quel.
type ConnecteurFactice struct {
	racine   string
	mu       sync.Mutex
	manifest map[string]EmpreinteFichier
	journal  *os.File
	ferme    bool
}

// OuvrirMissionFactice ouvre une mission factice de recette.
func OuvrirMissionFactice(racine string) (*ConnecteurFactice, error) {
	abs, err := filepath.Abs(racine)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{DirEntree, DirSortie, DirCoord} {
		if err := os.MkdirAll(filepath.Join(abs, d), 0o755); err != nil {
			return nil, err
		}
	}
	j, err := os.OpenFile(filepath.Join(abs, DirCoord, FichierJournal), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	return &ConnecteurFactice{racine: abs, manifest: map[string]EmpreinteFichier{}, journal: j}, nil
}

func (c *ConnecteurFactice) chemin(nom string) (string, error) {
	return verrouAscendant(c.racine, nom)
}

func (c *ConnecteurFactice) List(dossier string) ([]string, error) {
	if dossier != DirEntree && dossier != DirSortie {
		return nil, ErrHorsPerimetre
	}
	base, err := c.chemin(dossier)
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
	return noms, nil
}

func (c *ConnecteurFactice) Read(nom string) ([]byte, error) {
	if _, err := cheminNet(nom); err != nil {
		return nil, err
	}
	p, err := c.chemin(filepath.Join(DirEntree, nom))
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
	if pinned && (empreinteContenu(b) != ep.SHA256 || int64(len(b)) != ep.Taille) {
		return nil, ErrIntegrite
	}
	return b, nil
}

func (c *ConnecteurFactice) Cadre(noms []string) error {
	m := map[string]EmpreinteFichier{}
	for _, nom := range noms {
		if _, err := cheminNet(nom); err != nil {
			return err
		}
		p, err := c.chemin(filepath.Join(DirEntree, nom))
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		m[nom] = EmpreinteFichier{Nom: nom, SHA256: empreinteContenu(b), Taille: int64(len(b))}
	}
	c.mu.Lock()
	c.manifest = m
	c.mu.Unlock()
	return nil
}

func (c *ConnecteurFactice) Write(ref OutputRef, contenu []byte) error {
	if ref.dossier != DirSortie || ref.nom == "" {
		return ErrHorsPerimetre
	}
	dest, err := c.chemin(filepath.Join(DirSortie, ref.nom))
	if err != nil {
		return err
	}
	part := dest + ".part"
	if err := writeAtomic(dest, part, contenu); err != nil {
		return err
	}
	return nil
}

func (c *ConnecteurFactice) DeleteTemp(ref TempRef) error {
	if ref.nom == FichierJournal || ref.nom == FichierManifeste {
		return ErrHorsPerimetre
	}
	p, err := c.chemin(filepath.Join(DirCoord, ref.nom))
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (c *ConnecteurFactice) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ferme {
		c.ferme = true
		if c.journal != nil {
			c.journal.Close()
			c.journal = nil
		}
	}
}

var _ StorageConnector = (*ConnecteurFactice)(nil)

// NewOutputRef construit la référence typée d'un livrable factice.
func (c *ConnecteurFactice) NewOutputRef(nom string) (OutputRef, error) {
	if _, err := cheminNet(nom); err != nil {
		return OutputRef{}, err
	}
	return OutputRef{dossier: DirSortie, nom: nom}, nil
}

// NewTempRef construit la référence typée d'un temporaire factice.
func (c *ConnecteurFactice) NewTempRef(nom string) (TempRef, error) {
	if _, err := cheminNet(nom); err != nil {
		return TempRef{}, err
	}
	return TempRef{nom: nom}, nil
}
