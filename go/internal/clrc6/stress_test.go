// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"math/rand"
	"sync"
	"testing"
)

// opsStress : opcodes utilisables par EcrireTrame (HB exclu, octet seul).
var opsStress = []Opcode{
	OpPresenceObs, OpMissionDec, OpPlanReq, OpCritObs, OpCritDec,
	OpCritRej, OpExecDec, OpEvidObs, OpVerdDec, OpVerdRej, OpErrRej,
}

// TestStressFluxMillion : un million de trames mélangeées (tailles
// variées + heartbeats) écrites puis relues sans perte ni altération.
func TestStressFluxMillion(t *testing.T) {
	rng := rand.New(rand.NewSource(42))
	type attendu struct {
		op    Opcode
		corps []byte
		hb    bool
	}
	attendus := make([]attendu, 0, 1_000_000)
	var buf bytes.Buffer
	for i := 0; i < 1_000_000; i++ {
		if rng.Intn(10) == 0 {
			if err := EcrireHB(&buf); err != nil {
				t.Fatal(err)
			}
			attendus = append(attendus, attendu{OpHB, nil, true})
			continue
		}
		op := opsStress[rng.Intn(len(opsStress))]
		corps := make([]byte, 1+rng.Intn(64))
		rng.Read(corps)
		if err := EcrireTrame(&buf, op, corps); err != nil {
			t.Fatal(err)
		}
		attendus = append(attendus, attendu{op, corps, false})
	}
	if buf.Len() == 0 {
		t.Fatal("flux vide")
	}
	r := bytes.NewReader(buf.Bytes())
	for i, a := range attendus {
		tr, err := LireTrame(r)
		if err != nil {
			t.Fatalf("trame %d rejetée à tort : %v", i, err)
		}
		if a.hb {
			if !tr.HB {
				t.Fatalf("trame %d : heartbeat attendu", i)
			}
			continue
		}
		if tr.HB || tr.Opcode != a.op || !bytes.Equal(tr.Corps, a.corps) {
			t.Fatalf("trame %d altérée : %+v", i, tr)
		}
	}
}

// TestStressCorpsMaximaux : 64 trames d'exactement 1 Mio bout à bout,
// lecture intégrale sans rejet ni altération.
func TestStressCorpsMaximaux(t *testing.T) {
	corps := make([]byte, TailleMaxCorps)
	for i := range corps {
		corps[i] = byte(i)
	}
	var buf bytes.Buffer
	for i := 0; i < 64; i++ {
		if err := EcrireTrame(&buf, OpVerdDec, corps); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 64; i++ {
		tr, err := LireTrame(&buf)
		if err != nil {
			t.Fatalf("trame %d rejetée : %v", i, err)
		}
		if tr.Opcode != OpVerdDec || !bytes.Equal(tr.Corps, corps) {
			t.Fatalf("trame %d altérée", i)
		}
	}
}

// TestStressCorruptionDeterministe : mutations aléatoires d'octets sur
// des trames valides. Le décodeur ne doit jamais paniquer et ne rendre
// que nil, E_FRAME, E_VERSION ou E_OPCODE. Une trame mutée acceptée
// doit rester ré-encodable et relire à l'identique (aller-retour).
func TestStressCorruptionDeterministe(t *testing.T) {
	rng := rand.New(rand.NewSource(1337))
	tramesValides := [][]byte{
		{0x00, 0x37, 0x01, 0x61},
		{0x00, 0x2B, 0x03, 'a', 'b', 'c'},
		{0x13},
		{0x00, 0x43, 0x01, 0xFF},
	}
	// une trame valide à ULEB128 sur 2 octets (corps de 200 octets)
	var grand bytes.Buffer
	grandCorps := make([]byte, 200)
	for i := range grandCorps {
		grandCorps[i] = byte(i)
	}
	if err := EcrireTrame(&grand, OpVerdDec, grandCorps); err != nil {
		t.Fatal(err)
	}
	tramesValides = append(tramesValides, grand.Bytes())
	muets := 0
	for iter := 0; iter < 100_000; iter++ {
		base := tramesValides[rng.Intn(len(tramesValides))]
		m := append([]byte(nil), base...)
		switch rng.Intn(3) {
		case 0: // inversion d'un bit aléatoire
			if len(m) > 0 {
				i := rng.Intn(len(m))
				m[i] ^= 1 << rng.Intn(8)
			}
		case 1: // troncature aléatoire
			if len(m) > 1 {
				m = m[:rng.Intn(len(m))]
			}
		case 2: // octet aléatoire inséré
			i := rng.Intn(len(m) + 1)
			m = append(m[:i], append([]byte{byte(rng.Intn(256))}, m[i:]...)...)
		}
		tr, err := LireTrame(bytes.NewReader(m))
		if err != nil {
			if err != ErrFrame && err != ErrVersion && err != ErrOpcode {
				t.Fatalf("erreur hors registre : %v", err)
			}
			continue
		}
		muets++
		if tr.HB {
			continue
		}
		var buf bytes.Buffer
		if err := EcrireTrame(&buf, tr.Opcode, tr.Corps); err != nil {
			t.Fatalf("ré-encodage rejeté : %v", err)
		}
		tr2, err := LireTrame(&buf)
		if err != nil {
			t.Fatalf("aller-retour rejeté : %v", err)
		}
		if tr2.Opcode != tr.Opcode || !bytes.Equal(tr2.Corps, tr.Corps) {
			t.Fatal("aller-retour altéré")
		}
	}
	if muets == 0 {
		t.Fatal("aucune trame mutée acceptée : test non discriminant")
	}
}

// TestStressConcurrent : 8 goroutines × 20 000 aller-retours, à
// passer avec -race.
func TestStressConcurrent(t *testing.T) {
	const goroutines = 8
	const iterations = 20_000
	var wg sync.WaitGroup
	errs := make(chan error, goroutines)
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func(seed int64) {
			defer wg.Done()
			rng := rand.New(rand.NewSource(seed))
			for i := 0; i < iterations; i++ {
				op := opsStress[rng.Intn(len(opsStress))]
				corps := make([]byte, 1+rng.Intn(256))
				rng.Read(corps)
				var buf bytes.Buffer
				if err := EcrireTrame(&buf, op, corps); err != nil {
					errs <- err
					return
				}
				if rng.Intn(4) == 0 {
					if err := EcrireHB(&buf); err != nil {
						errs <- err
						return
					}
				}
				for buf.Len() > 0 {
					if _, err := LireTrame(&buf); err != nil {
						errs <- err
						return
					}
				}
			}
		}(int64(g) + 1)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
}

// FuzzLireTrame : jamais de panique sur une entrée arbitraire ; toute
// trame acceptée doit survivre à un aller-retour canonique.
func FuzzLireTrame(f *testing.F) {
	f.Add([]byte{0x13})
	f.Add([]byte{0x00, 0x37, 0x01, 0x61})
	f.Add([]byte{0x00, 0x7B, 0x80, 0x80, 0x40})
	f.Add([]byte{0x00, 0x42, 0x02, 0x61, 0x62})
	f.Fuzz(func(t *testing.T, data []byte) {
		tr, err := LireTrame(bytes.NewReader(data))
		if err != nil {
			if err != ErrFrame && err != ErrVersion && err != ErrOpcode {
				t.Fatalf("erreur hors registre : %v", err)
			}
			return
		}
		if tr.HB {
			return
		}
		var buf bytes.Buffer
		if err := EcrireTrame(&buf, tr.Opcode, tr.Corps); err != nil {
			t.Fatalf("ré-encodage rejeté : %v", err)
		}
		tr2, err := LireTrame(&buf)
		if err != nil {
			t.Fatalf("aller-retour rejeté : %v", err)
		}
		if tr2.Opcode != tr.Opcode || !bytes.Equal(tr2.Corps, tr.Corps) {
			t.Fatal("aller-retour altéré")
		}
	})
}

// Benchmarks de débit et d'allocation.
func BenchmarkEcrireTrame1Ko(b *testing.B) {
	corps := make([]byte, 1024)
	var buf bytes.Buffer
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buf.Reset()
		if err := EcrireTrame(&buf, OpPlanReq, corps); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLireTrame1Ko(b *testing.B) {
	corps := make([]byte, 1024)
	var buf bytes.Buffer
	if err := EcrireTrame(&buf, OpPlanReq, corps); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := LireTrame(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLireTrame1Mio(b *testing.B) {
	corps := make([]byte, TailleMaxCorps)
	var buf bytes.Buffer
	if err := EcrireTrame(&buf, OpPlanReq, corps); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	b.SetBytes(int64(TailleMaxCorps))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := LireTrame(bytes.NewReader(data)); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkHB(b *testing.B) {
	var buf bytes.Buffer
	for i := 0; i < b.N; i++ {
		if err := EcrireHB(&buf); err != nil {
			b.Fatal(err)
		}
	}
}
