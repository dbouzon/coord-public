// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

// Recettes T3 : journal de reprise, états observables, conflits, verrou.
// Harnais d'invariants repris des recettes Connect T3 (session_test.go,
// R5a-e) transposés au contrat commun : réservation durable AVANT
// émission, coupures simulées (RESERVE orphelin, EMIS après admission),
// ré-émission de la même clé sans double exécution du moteur factice,
// INCERTAIN après échéance, journal non conforme refusé fail-closed.
// Aucun PASS sans exécution :
//
//	go test -race -count=1 ./coordcommun/
package coordcommun

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// moteurFactice : moteur d'émission factice comptant les exécutions
// effectives par clé (le service déduplique par clé : une ré-émission de
// la même clé rend le résultat enregistré, sans ré-exécuter).
type moteurFactice struct {
	mu         sync.Mutex
	executions map[string]int
	resultats  map[string]string
}

func nouveauMoteurFactice() *moteurFactice {
	return &moteurFactice{executions: map[string]int{}, resultats: map[string]string{}}
}

// emettre : exécute la charge si la clé n'a jamais été émise, sinon rend
// le résultat enregistré. Rend le nombre d'exécutions effectives.
func (m *moteurFactice) emettre(cle, charge string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if n, ok := m.executions[cle]; ok && n > 0 {
		return m.resultats[cle] // jamais de seconde exécution pour la même clé
	}
	m.executions[cle] = 1
	m.resultats[cle] = "résultat(" + cle + ":" + charge + ")"
	return m.resultats[cle]
}

func (m *moteurFactice) executionsDe(cle string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.executions[cle]
}

// ouvrir : journal de test dans un répertoire temporaire.
func ouvrirJournalTest(t *testing.T, plafond int, retention time.Duration) (*JournalReprise, string) {
	t.Helper()
	chemin := filepath.Join(t.TempDir(), "journal.jsonl")
	j, err := OuvrirJournalReprise(chemin, plafond, retention)
	if err != nil {
		t.Fatalf("ouvrir journal : %v", err)
	}
	return j, chemin
}

// réserverÀ : écrit directement une entrée datée (simulation d'un crash à
// un état donné, harnais repris de session_test.go).
func réserverÀ(t *testing.T, j *JournalReprise, cle, etat string, creeLe int64, echeance string) {
	t.Helper()
	j.mu.Lock()
	defer j.mu.Unlock()
	e := &EntreeReprise{
		SchemaVersion: schemaReprise, Cle: cle,
		Empreinte: Empreinte256([]byte("charge-" + cle)), Etat: etat,
		Tentatives: 1, CreeLe: creeLe, Charge: []byte("charge-" + cle), Echeance: echeance,
	}
	if err := j.ecrire(e); err != nil {
		t.Fatal(err)
	}
}

// R-T3-1 : réservation durable — RESERVE survit à une réouverture
// (fsync), charge et empreinte conservées octet pour octet.
func TestReserveSurvitReouverture(t *testing.T) {
	j, chemin := ouvrirJournalTest(t, 4096, 24*time.Hour)
	charge := []byte(`{"x":1}`)
	e, err := j.Reserver("cle-1", Empreinte256(charge), charge, "")
	if err != nil {
		t.Fatalf("réserver : %v", err)
	}
	if e.Etat != EtatReserve || e.Tentatives != 1 {
		t.Fatalf("entrée inattendue : %+v", e)
	}
	if err := j.Fermer(); err != nil {
		t.Fatal(err)
	}
	j2, err := OuvrirJournalReprise(chemin, 4096, 24*time.Hour)
	if err != nil {
		t.Fatalf("réouvrir : %v", err)
	}
	defer j2.Fermer()
	lue, err := j2.Consulter("cle-1")
	if err != nil {
		t.Fatal(err)
	}
	if lue.Etat != EtatReserve || string(lue.Charge) != string(charge) || lue.Empreinte != Empreinte256(charge) {
		t.Fatalf("entrée réouverte divergente : %+v", lue)
	}
}

// R-T3-2 : réservation idempotente — même clé, même empreinte : une seule
// entrée, aucune nouvelle ligne, l'entrée existante est rendue.
func TestReservationIdempotente(t *testing.T) {
	j, _ := ouvrirJournalTest(t, 4096, 24*time.Hour)
	defer j.Fermer()
	charge := []byte(`{"x":1}`)
	emp := Empreinte256(charge)
	if _, err := j.Reserver("cle-2", emp, charge, ""); err != nil {
		t.Fatal(err)
	}
	e, err := j.Reserver("cle-2", emp, charge, "")
	if err != nil {
		t.Fatalf("réservation répétée : %v", err)
	}
	if e.Etat != EtatReserve {
		t.Fatalf("état inattendu : %s", e.Etat)
	}
	if len(j.EnAttente()) != 1 {
		t.Fatalf("entrées en attente : %d, 1 attendue", len(j.EnAttente()))
	}
}

// R-T3-3 : conflit refusé — même clé, empreinte divergente :
// ErrConflitIdentifiant, journal inchangé.
func TestConflitEmpreinteRefuse(t *testing.T) {
	j, _ := ouvrirJournalTest(t, 4096, 24*time.Hour)
	defer j.Fermer()
	if _, err := j.Reserver("cle-3", Empreinte256([]byte("a")), []byte("a"), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := j.Reserver("cle-3", Empreinte256([]byte("b")), []byte("b"), ""); !errors.Is(err, ErrConflitIdentifiant) {
		t.Fatalf("attendu ErrConflitIdentifiant, obtenu : %v", err)
	}
	if e, _ := j.Consulter("cle-3"); string(e.Charge) != "a" {
		t.Fatalf("le journal ne doit pas changer : %+v", e)
	}
}

// R-T3-4 : états terminaux immuables — Terminer refusé sur une entrée
// terminale ; Reserver rend l'entrée terminale telle quelle (aucune
// nouvelle émission possible).
func TestTerminalImmuable(t *testing.T) {
	j, _ := ouvrirJournalTest(t, 4096, 24*time.Hour)
	defer j.Fermer()
	charge := []byte(`{"x":1}`)
	if _, err := j.Reserver("cle-4", Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.Terminer("cle-4", EtatResolu, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.Terminer("cle-4", EtatEchec, ""); !errors.Is(err, ErrEntreeTerminale) {
		t.Fatalf("attendu ErrEntreeTerminale, obtenu : %v", err)
	}
	if err := j.MarquerEmis("cle-4"); !errors.Is(err, ErrEntreeTerminale) {
		t.Fatalf("attendu ErrEntreeTerminale, obtenu : %v", err)
	}
	e, err := j.Reserver("cle-4", Empreinte256(charge), charge, "")
	if err != nil {
		t.Fatalf("réservation après terminal : %v", err)
	}
	if e.Etat != EtatResolu {
		t.Fatalf("l'entrée terminale doit être rendue telle quelle : %s", e.Etat)
	}
}

// R-T3-5 : chemin nominal RESERVE -> EMIS -> RESOLU ; EnAttente vide.
func TestCheminNominalResolu(t *testing.T) {
	j, _ := ouvrirJournalTest(t, 4096, 24*time.Hour)
	defer j.Fermer()
	charge := []byte(`{"x":1}`)
	if _, err := j.Reserver("cle-5", Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.MarquerEmis("cle-5"); err != nil {
		t.Fatal(err)
	}
	if err := j.Terminer("cle-5", EtatResolu, ""); err != nil {
		t.Fatal(err)
	}
	if restants := j.EnAttente(); len(restants) != 0 {
		t.Fatalf("entrées en attente : %d, 0 attendues", len(restants))
	}
}

// R-T3-6 : reprise d'un RESERVE orphelin (coupure AVANT émission) : les
// octets exacts du journal sont rejoués, le moteur factice n'exécute
// qu'une fois, l'entrée passe RESOLU.
func TestRepriseReserveOrphelin(t *testing.T) {
	j, chemin := ouvrirJournalTest(t, 4096, 24*time.Hour)
	charge := []byte(`{"operation":"demo.echo","x":1}`)
	if _, err := j.Reserver("cle-6", Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.Fermer(); err != nil { // coupure simulée avant émission
		t.Fatal(err)
	}
	// Redémarrage : le consommateur consulte puis rejoue la même clé.
	j2, err := OuvrirJournalReprise(chemin, 4096, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	defer j2.Fermer()
	m := nouveauMoteurFactice()
	for _, e := range j2.EnAttente() {
		if err := j2.MarquerEmis(e.Cle); err != nil {
			t.Fatalf("marquer émis : %v", err)
		}
		m.emettre(e.Cle, string(e.Charge)) // octets exacts du journal
		if err := j2.Terminer(e.Cle, EtatResolu, ""); err != nil {
			t.Fatal(err)
		}
	}
	if n := m.executionsDe("cle-6"); n != 1 {
		t.Fatalf("exécutions : %d, 1 attendue", n)
	}
	e, _ := j2.Consulter("cle-6")
	if e.Etat != EtatResolu || string(e.Charge) != string(charge) {
		t.Fatalf("entrée divergente : %+v", e)
	}
}

// R-T3-7 : EMIS au-delà de l'échéance -> INCERTAIN terminal explicite
// (arbitrage applicatif, jamais automatique), sans ré-exécution.
func TestIncertainApresEcheance(t *testing.T) {
	j, _ := ouvrirJournalTest(t, 4096, 24*time.Hour)
	defer j.Fermer()
	passé := time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	charge := []byte(`{"x":1}`)
	if _, err := j.Reserver("cle-7", Empreinte256(charge), charge, passé); err != nil {
		t.Fatal(err)
	}
	if err := j.MarquerEmis("cle-7"); err != nil {
		t.Fatal(err)
	}
	e, _ := j.Consulter("cle-7")
	if !EcheanceDepassee(e) {
		t.Fatal("l'échéance passée doit être dépassée")
	}
	if err := j.Terminer("cle-7", EtatIncertain, "échéance dépassée"); err != nil {
		t.Fatal(err)
	}
	if e, _ := j.Consulter("cle-7"); e.Etat != EtatIncertain || !e.Terminal() {
		t.Fatalf("attendu INCERTAIN terminal : %+v", e)
	}
}

// R-T3-8 : journal non conforme -> ouverture refusée (fail-closed, aucune
// réparation automatique).
func TestJournalInvalideRefuse(t *testing.T) {
	_, chemin := ouvrirJournalTest(t, 4096, 24*time.Hour)
	if err := os.WriteFile(chemin, []byte("pas du json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OuvrirJournalReprise(chemin, 4096, 24*time.Hour); !errors.Is(err, ErrJournalInvalide) {
		t.Fatalf("attendu ErrJournalInvalide, obtenu : %v", err)
	}
}

// R-T3-9 : dernière ligne tronquée (crash avant fsync) ignorée ;
// l'entrée complète d'avant survit.
func TestLigneTronqueeIgnoree(t *testing.T) {
	j, chemin := ouvrirJournalTest(t, 4096, 24*time.Hour)
	charge := []byte(`{"x":1}`)
	if _, err := j.Reserver("cle-9", Empreinte256(charge), charge, ""); err != nil {
		t.Fatal(err)
	}
	j.Fermer()
	f, err := os.OpenFile(chemin, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"schema_version":1,"cle":"tr`); err != nil { // sans \n
		t.Fatal(err)
	}
	f.Close()
	j2, err := OuvrirJournalReprise(chemin, 4096, 24*time.Hour)
	if err != nil {
		t.Fatalf("la ligne tronquée doit être ignorée : %v", err)
	}
	defer j2.Fermer()
	if got := len(j2.EnAttente()); got != 1 {
		t.Fatalf("entrées en attente : %d, 1 attendue", got)
	}
	if e, _ := j2.Consulter("cle-9"); e == nil || e.Etat != EtatReserve {
		t.Fatalf("l'entrée complète doit survivre : %+v", e)
	}
}

// R-T3-10 : verrou d'instance — deuxième acquisition sur le même chemin
// refusée ; libération idempotente. Sur Windows le refus est explicite
// (ErrVerrouNonSupporte, fail-closed) : aucun saut, l'invariant est
// testé sur les deux plateformes.
func TestVerrouOccupe(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "journal.jsonl")
	v, err := AcquerirVerrou(chemin, "session-a")
	if runtime.GOOS == "windows" {
		if !errors.Is(err, ErrVerrouNonSupporte) {
			t.Fatalf("attendu ErrVerrouNonSupporte, obtenu : %v", err)
		}
		return
	}
	if err != nil {
		t.Fatalf("acquérir : %v", err)
	}
	if _, err := AcquerirVerrou(chemin, "session-b"); !errors.Is(err, ErrVerrouOccupe) {
		t.Fatalf("attendu ErrVerrouOccupe, obtenu : %v", err)
	}
	if err := v.Liberer(); err != nil {
		t.Fatal(err)
	}
	if err := v.Liberer(); err != nil { // idempotente
		t.Fatalf("libération répétée : %v", err)
	}
	v2, err := AcquerirVerrou(chemin, "session-b")
	if err != nil {
		t.Fatalf("ré-acquisition après libération : %v", err)
	}
	v2.Liberer()
}

// R-T3-11 : concurrence — 8 goroutines réservent la même clé avec la même
// empreinte puis tentent l'émission : exactement une entrée, un seul
// passage RESERVE -> EMIS, une seule exécution du moteur.
func TestConcurrenceAuPlusUneEmission(t *testing.T) {
	j, _ := ouvrirJournalTest(t, 4096, 24*time.Hour)
	defer j.Fermer()
	charge := []byte(`{"x":1}`)
	emp := Empreinte256(charge)
	m := nouveauMoteurFactice()
	const n = 8
	var wg sync.WaitGroup
	var emis atomic.Int32
	var echecs atomic.Int32
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := j.Reserver("cle-11", emp, charge, ""); err != nil {
				t.Error(err)
				return
			}
			if err := j.MarquerEmis("cle-11"); err == nil {
				emis.Add(1)
				m.emettre("cle-11", string(charge))
				if err := j.Terminer("cle-11", EtatResolu, ""); err != nil {
					t.Error(err)
				}
			} else if !errors.Is(err, ErrTransitionInvalide) && !errors.Is(err, ErrEntreeTerminale) {
				echecs.Add(1)
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if echecs.Load() != 0 {
		t.Fatal("des appels ont échoué pour une autre cause que la transition")
	}
	if got := emis.Load(); got != 1 {
		t.Fatalf("émissions armées : %d, 1 attendue", got)
	}
	if got := m.executionsDe("cle-11"); got != 1 {
		t.Fatalf("exécutions : %d, 1 attendue", got)
	}
	if restants := len(j.EnAttente()); restants != 0 {
		t.Fatalf("entrées en attente : %d, 0 attendues", restants)
	}
}

// R-T3-12 : compaction — plafond dépassé : seules des entrées TERMINALES
// plus anciennes que la rétention sont purgées ; les non-terminales
// survivent ; le journal compacté se réouvre.
func TestCompactionPlafond(t *testing.T) {
	j, chemin := ouvrirJournalTest(t, 2, time.Nanosecond)
	base := time.Now().UnixNano()
	// 4 entrées datées : a, b, c deviendront terminales ; d restera non
	// terminale (RESERVE) et doit survivre à toute compaction.
	for _, c := range []struct {
		cle  string
		cleD int64
	}{
		{"a", base + 1}, {"b", base + 2}, {"c", base + 3}, {"d", base + 4},
	} {
		réserverÀ(t, j, c.cle, EtatReserve, c.cleD, "")
	}
	if err := j.Terminer("a", EtatResolu, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.Terminer("b", EtatEchec, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.Terminer("c", EtatIncertain, ""); err != nil {
		t.Fatal(err)
	}
	if err := j.Fermer(); err != nil {
		t.Fatal(err)
	}
	j2, err := OuvrirJournalReprise(chemin, 2, time.Nanosecond)
	if err != nil {
		t.Fatalf("réouverture après compaction : %v", err)
	}
	defer j2.Fermer()
	if _, err := j2.Consulter("a"); !errors.Is(err, ErrEntreeInconnue) {
		t.Fatalf("a (terminal ancien) doit être purgé : %v", err)
	}
	if e, err := j2.Consulter("d"); err != nil || e.Etat != EtatReserve {
		t.Fatalf("d (non terminal) doit survivre : %+v %v", e, err)
	}
	attente := j2.EnAttente()
	if len(attente) != 1 || attente[0].Cle != "d" {
		t.Fatalf("en attente : %+v, [d] attendu", attente)
	}
}
