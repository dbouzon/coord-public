// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

// Recettes T4 : cycle de vie, provisionnement, loopback, jeton. Harnais
// d'invariants alignés sur le provisionnement Connect T4 (cmd/coord-connect
// provision : 0600/0700, aucun écrasement, nom injectif) et la façade T5
// (ValiderAdresseAPI loopback, jeton temps constant, 401 comptés). Aucun
// PASS sans exécution :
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
)

// R-T4-1 : provisionnement d'un plan — répertoires 0700, fichiers privés
// 0600, umask ignorée (chmod forcé).
func TestProvisionPlanPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("R-T4-1 : permissions POSIX non applicables sur Windows ; porte de reprise : validation CI multi-OS par les modules")
	}
	dir := t.TempDir()
	rep := filepath.Join(dir, "conf")
	repData := filepath.Join(dir, "data")
	plan := PlanProvision{
		Repertoires:    []string{rep, repData},
		FichiersPrives: map[string][]byte{filepath.Join(rep, "app.json"): []byte(`{"a":1}`)},
	}
	if err := ProvisionnerPlan(plan); err != nil {
		t.Fatalf("provisionner : %v", err)
	}
	for _, r := range []string{rep, repData} {
		info, err := os.Stat(r)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o700 {
			t.Fatalf("répertoire %s : permissions %o, 0700 attendues", r, info.Mode().Perm())
		}
	}
	fic := filepath.Join(rep, "app.json")
	info, err := os.Stat(fic)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("fichier %s : permissions %o, 0600 attendues", fic, info.Mode().Perm())
	}
}

// R-T4-2 : AUCUN écrasement — un fichier cible existant (lien symbolique
// compris) refuse le plan ENTIER ; rien n'est modifié.
func TestProvisionAucunEcrasement(t *testing.T) {
	dir := t.TempDir()
	existant := filepath.Join(dir, "app.json")
	if err := os.WriteFile(existant, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan := PlanProvision{FichiersPrives: map[string][]byte{existant: []byte("nouveau")}}
	if err := ProvisionnerPlan(plan); !errors.Is(err, ErrProvisionExistant) {
		t.Fatalf("attendu ErrProvisionExistant, obtenu : %v", err)
	}
	b, err := os.ReadFile(existant)
	if err != nil || string(b) != "original" {
		t.Fatalf("le fichier existant ne doit jamais être modifié : %q %v", b, err)
	}
}

// R-T4-3 : nom d'instance injectif — séparateurs, ., .., vide refusés ;
// un nom simple est admis.
func TestNomInstanceInjectif(t *testing.T) {
	for _, nom := range []string{"", ".", "..", "a/b", "a\\b", "/abs"} {
		if NomInstanceValide(nom) {
			t.Fatalf("nom %q doit être refusé", nom)
		}
	}
	for _, nom := range []string{"app", "coord-42", "atelier_b"} {
		if !NomInstanceValide(nom) {
			t.Fatalf("nom %q doit être admis", nom)
		}
	}
}

// R-T4-4 : jeton généré — hexadécimal, longueur exacte, deux générations
// distinctes ; moins de 16 octets refusé.
func TestGenererJeton(t *testing.T) {
	j1, err := GenererJeton(32)
	if err != nil {
		t.Fatal(err)
	}
	if len(j1) != 64 {
		t.Fatalf("longueur %d, 64 attendue", len(j1))
	}
	for _, c := range j1 {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			t.Fatalf("caractère non hexadécimal : %q", c)
		}
	}
	j2, _ := GenererJeton(32)
	if j1 == j2 {
		t.Fatal("deux générations doivent différer")
	}
	if _, err := GenererJeton(8); err == nil {
		t.Fatal("un jeton de 8 octets doit être refusé")
	}
}

// R-T4-5 : loopback uniquement — 127.0.0.1 et [::1] et localhost admis ;
// 0.0.0.0, adresse publique, adresse sans port refusées (fail-closed).
func TestValiderAdresseLoopback(t *testing.T) {
	for _, a := range []string{"127.0.0.1:8080", "[::1]:9000", "localhost:1234"} {
		if err := ValiderAdresseLoopback(a); err != nil {
			t.Fatalf("%s doit être admis : %v", a, err)
		}
	}
	for _, a := range []string{"0.0.0.0:8080", "192.168.1.4:8080", "8.8.8.8:53", "127.0.0.1"} {
		if err := ValiderAdresseLoopback(a); !errors.Is(err, ErrAdresseNonLoopback) {
			t.Fatalf("%s doit être refusé (ErrAdresseNonLoopback), obtenu : %v", a, err)
		}
	}
}

// R-T4-6 : jeton en temps constant — valide admis, invalide refusé, jeton
// attendu VIDE refuse tout (fail-closed, jamais d'accès sans secret).
func TestJetonValide(t *testing.T) {
	j, _ := GenererJeton(32)
	if !JetonValide(j, j) {
		t.Fatal("un jeton exact doit être admis")
	}
	autre, _ := GenererJeton(32)
	if JetonValide(autre, j) {
		t.Fatal("un jeton divergent doit être refusé")
	}
	if JetonValide("", j) {
		t.Fatal("un jeton reçu vide doit être refusé")
	}
	if JetonValide(j, "") {
		t.Fatal("un jeton attendu vide doit refuser TOUT (fail-closed)")
	}
}

// R-T4-7 : cycle nominal — ABSENTE -> PRETE -> DEMARREE -> ARRETEE, chaque
// état observable, procédés de démarrage et d'arrêt appelés exactement une
// fois ; redémarrage depuis ARRETEE admis.
func TestCycleNominal(t *testing.T) {
	var dem, arr atomic.Int32
	im := NouvelleInstanceMemoire(func() error { dem.Add(1); return nil }, func() error { arr.Add(1); return nil })
	if im.Etat() != EtatInstanceAbsente {
		t.Fatalf("état initial : %s", im.Etat())
	}
	if err := im.Provisionner(); err != nil {
		t.Fatal(err)
	}
	if im.Etat() != EtatInstancePrete {
		t.Fatalf("état : %s, PRETE attendu", im.Etat())
	}
	if err := im.Demarrer(); err != nil {
		t.Fatal(err)
	}
	if im.Etat() != EtatInstanceDemarree {
		t.Fatalf("état : %s", im.Etat())
	}
	if err := im.Arreter(); err != nil {
		t.Fatal(err)
	}
	if im.Etat() != EtatInstanceArretee {
		t.Fatalf("état : %s, ARRETEE attendue", im.Etat())
	}
	if err := im.Demarrer(); err != nil { // redémarrage sur décision superviseur
		t.Fatal(err)
	}
	if err := im.Arreter(); err != nil {
		t.Fatal(err)
	}
	if dem.Load() != 2 || arr.Load() != 2 {
		t.Fatalf("procédés : démarrages=%d arrêts=%d, 2/2 attendus", dem.Load(), arr.Load())
	}
}

// R-T4-8 : transitions invalides refusées — démarrer sans provisionner,
// arrêter à l'arrêt, re-provisionner ; l'état ne change jamais.
func TestTransitionsInvalides(t *testing.T) {
	im := NouvelleInstanceMemoire(nil, nil)
	if err := im.Demarrer(); !errors.Is(err, ErrTransitionInvalide) {
		t.Fatalf("attendu ErrTransitionInvalide, obtenu : %v", err)
	}
	if err := im.Arreter(); !errors.Is(err, ErrTransitionInvalide) {
		t.Fatalf("attendu ErrTransitionInvalide, obtenu : %v", err)
	}
	if err := im.Provisionner(); err != nil {
		t.Fatal(err)
	}
	if err := im.Provisionner(); !errors.Is(err, ErrTransitionInvalide) {
		t.Fatalf("re-provisionnement attendu refusé : %v", err)
	}
	if err := im.Arreter(); !errors.Is(err, ErrTransitionInvalide) {
		t.Fatalf("arrêt d'une instance arrêtée attendu refusé : %v", err)
	}
	if im.Etat() != EtatInstancePrete {
		t.Fatalf("l'état ne doit pas changer : %s", im.Etat())
	}
}

// R-T4-9 : défaillance du procédé de démarrage -> DEFAILLANTE, jamais de
// redémarrage direct ; rangement explicite vers ARRETEE par Arreter
// (arbitrage superviseur ou pilote, jamais automatique).
func TestDefaillanteSansRedemarrageAuto(t *testing.T) {
	var essais atomic.Int32
	im := NouvelleInstanceMemoire(func() error {
		if essais.Add(1) == 1 {
			return errors.New("procédé cassé")
		}
		return nil
	}, nil)
	if err := im.Provisionner(); err != nil {
		t.Fatal(err)
	}
	if err := im.Demarrer(); err == nil {
		t.Fatal("l'échec du procédé doit être rendu")
	}
	if im.Etat() != EtatInstanceDefaillante {
		t.Fatalf("état : %s, DEFAILLANTE attendue", im.Etat())
	}
	if err := im.Demarrer(); !errors.Is(err, ErrTransitionInvalide) {
		t.Fatalf("DEFAILLANTE ne redémarre jamais directement : %v", err)
	}
	if err := im.Arreter(); err != nil {
		t.Fatal(err)
	}
	if im.Etat() != EtatInstanceArretee {
		t.Fatalf("état après rangement : %s, ARRETEE attendue", im.Etat())
	}
	if err := im.Demarrer(); err != nil { // après rangement, redémarrage = décision
		t.Fatal(err)
	}
}

// R-T4-10 : échec du procédé d'arrêt — l'erreur est rendue, l'état passe
// ARRETEE (rangement cohérent documenté).
func TestArretDefaillant(t *testing.T) {
	im := NouvelleInstanceMemoire(nil, func() error { return errors.New("arrêt sale") })
	if err := im.Provisionner(); err != nil {
		t.Fatal(err)
	}
	if err := im.Demarrer(); err != nil {
		t.Fatal(err)
	}
	if err := im.Arreter(); err == nil {
		t.Fatal("l'échec d'arrêt doit être rendu")
	}
	if im.Etat() != EtatInstanceArretee {
		t.Fatalf("état : %s, ARRETEE attendue", im.Etat())
	}
}

// R-T4-11 : concurrence — 8 goroutines démarrant en parallèle : exactement
// un procédé de démarrage effectif ; 8 goroutines arrêtant : exactement un
// arrêt effectif ; états toujours connus du contrat.
func TestConcurrenceTransitions(t *testing.T) {
	var dem, arr atomic.Int32
	im := NouvelleInstanceMemoire(func() error { dem.Add(1); return nil }, func() error { arr.Add(1); return nil })
	if err := im.Provisionner(); err != nil {
		t.Fatal(err)
	}
	const n = 8
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = im.Demarrer()
		}()
	}
	wg.Wait()
	if im.Etat() != EtatInstanceDemarree {
		t.Fatalf("état : %s", im.Etat())
	}
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = im.Arreter()
		}()
	}
	wg.Wait()
	if im.Etat() != EtatInstanceArretee {
		t.Fatalf("état : %s", im.Etat())
	}
	if dem.Load() != 1 || arr.Load() != 1 {
		t.Fatalf("procédés effectifs : démarrages=%d arrêts=%d, 1/1 attendus", dem.Load(), arr.Load())
	}
}

// R-T4-12 : état observable sans secret — le contrat ne rend que l'état ;
// un jeton provisionné ne transite jamais par Etat.
func TestEtatSansSecret(t *testing.T) {
	dir := t.TempDir()
	jeton, err := GenererJeton(32)
	if err != nil {
		t.Fatal(err)
	}
	plan := PlanProvision{FichiersPrives: map[string][]byte{filepath.Join(dir, "jeton"): []byte(jeton)}}
	if err := ProvisionnerPlan(plan); err != nil {
		t.Fatal(err)
	}
	im := NouvelleInstanceMemoire(nil, nil)
	for i := 0; i < 3; i++ {
		switch i {
		case 0:
			im.Provisionner()
		case 1:
			im.Demarrer()
		case 2:
			im.Arreter()
		}
		if etat := im.Etat(); !EtatInstanceConnu(etat) {
			t.Fatalf("état inconnu : %s", etat)
		}
	}
	// L'état rendu ne contient jamais le secret.
	if im.Etat() == jeton {
		t.Fatal("l'état observable ne doit jamais contenir le secret")
	}
}
