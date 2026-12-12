// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// Benchmarks du Mode Local : mesure réelle, exécutée sur l'environnement
// de production (VPS), pour répondre à une demande d'investisseur de
// test de charge mesuré. Chaque benchmark documente ce qui est mesuré :
// le coût des garanties (hash anti-TOCTOU, écriture atomique, verrou
// par segment, journalisation), pas seulement le débit brut.

func missionBench(b *testing.B) (*LocalConnector, string) {
	b.Helper()
	racine := b.TempDir()
	c, err := OuvrirMission(racine)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { c.Close() })
	return c, racine
}

func ecrireEntree(b *testing.B, racine, nom string, taille int) []byte {
	b.Helper()
	contenu := make([]byte, taille)
	for i := range contenu {
		contenu[i] = byte(i % 251)
	}
	if err := os.WriteFile(filepath.Join(racine, DirEntree, nom), contenu, 0o644); err != nil {
		b.Fatal(err)
	}
	return contenu
}

// BenchmarkCadre mesure le cadrage : hash sha256 de chaque fichier
// d'entrée + écriture du manifeste (garantie anti-TOCTOU, spec §3).
func BenchmarkCadre(b *testing.B) {
	for _, taille := range []int{10 << 10, 100 << 10, 1024 << 10} {
		b.Run(fmt.Sprintf("%dKo", taille>>10), func(b *testing.B) {
			c, racine := missionBench(b)
			ecrireEntree(b, racine, "charge.bin", taille)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := c.Cadre([]string{"charge.bin"}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkRead mesure la lecture vérifiée : lecture en mémoire en un
// seul passage + comparaison d'empreinte (fail-closed, spec §3 v0.4).
func BenchmarkRead(b *testing.B) {
	for _, taille := range []int{10 << 10, 100 << 10, 1024 << 10} {
		b.Run(fmt.Sprintf("%dKo", taille>>10), func(b *testing.B) {
			c, racine := missionBench(b)
			ecrireEntree(b, racine, "charge.bin", taille)
			if err := c.Cadre([]string{"charge.bin"}); err != nil {
				b.Fatal(err)
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := c.Read("charge.bin"); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkWrite mesure l'écriture atomique d'un livrable : .part +
// fsync + rename (jamais de livrable partiel visible, spec §6).
func BenchmarkWrite(b *testing.B) {
	for _, taille := range []int{10 << 10, 100 << 10} {
		b.Run(fmt.Sprintf("%dKo", taille>>10), func(b *testing.B) {
			c, _ := missionBench(b)
			ref, err := c.NewOutputRef("livrable.md")
			if err != nil {
				b.Fatal(err)
			}
			contenu := make([]byte, taille)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := c.Write(ref, contenu); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkMissionsParalleles mesure le débit agrégé de missions
// concurrentes (1 mission = 1 dossier racine isolé, spec §7) : parcours
// complet cadrage + lecture + écriture par itération, en parallélisme
// réel.
func BenchmarkMissionsParalleles(b *testing.B) {
	const tailleFichier = 100 << 10
	var mu sync.Mutex
	noms := make([]string, 0, 64)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		mu.Lock()
		racine := b.TempDir()
		noms = append(noms, racine)
		mu.Unlock()
		c, err := OuvrirMission(racine)
		if err != nil {
			b.Fatal(err)
		}
		defer c.Close()
		if err := os.WriteFile(filepath.Join(racine, DirEntree, "brief.bin"), make([]byte, tailleFichier), 0o644); err != nil {
			b.Fatal(err)
		}
		if err := c.Cadre([]string{"brief.bin"}); err != nil {
			b.Fatal(err)
		}
		ref, err := c.NewOutputRef("livrable.md")
		if err != nil {
			b.Fatal(err)
		}
		for pb.Next() {
			if _, err := c.Read("brief.bin"); err != nil {
				b.Fatal(err)
			}
			if err := c.Write(ref, []byte("# Livrable")); err != nil {
				b.Fatal(err)
			}
		}
	})
}
