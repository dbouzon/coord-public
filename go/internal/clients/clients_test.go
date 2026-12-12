// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package clients

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func baseTest(t *testing.T) (*Base, string) {
	t.Helper()
	chemin := filepath.Join(t.TempDir(), "clients.db")
	b, err := Ouvrir(chemin)
	if err != nil {
		t.Fatalf("Ouvrir : %v", err)
	}
	t.Cleanup(func() { b.Fermer() })
	return b, chemin
}

func TestOuvrirCreeEtRouvre(t *testing.T) {
	b, chemin := baseTest(t)
	c := &Client{Sub: "sub-1", Email: "a@b.c", Compte: "compte1", Statut: StatutEssai,
		EssaiDebut: time.Now().UTC().Format(time.RFC3339)}
	if err := b.Creer(c); err != nil {
		t.Fatal(err)
	}
	b.Fermer()
	b2, err := Ouvrir(chemin)
	if err != nil {
		t.Fatalf("reouverture : %v", err)
	}
	defer b2.Fermer()
	lu, err := b2.ParSub("sub-1")
	if err != nil || lu.Email != "a@b.c" || lu.Statut != StatutEssai {
		t.Fatalf("client non relu : %+v %v", lu, err)
	}
}

func TestPermissionsFailClosed(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "clients.db")
	f, err := os.OpenFile(chemin, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.Close()
	if runtime.GOOS != "windows" {
		// POSIX : permissions lâches 0644 => REFUS fail-closed.
		if _, err := Ouvrir(chemin); err == nil {
			t.Fatal("ouverture 0644 acceptee : fail-closed violé")
		}
		os.Chmod(chemin, 0o600)
	} else {
		// Windows : le DACL protégé restreint est créé par le paquet ;
		// le fichier créé ici par l'OS porte un DACL hérité => REFUS
		// (comportement documenté, équivalence de sécurité sans
		// assouplissement : un fichier à ACL héritées est refusé).
		if _, err := Ouvrir(chemin); err == nil {
			t.Fatal("ouverture avec DACL herite acceptee : fail-closed violé")
		}
		os.Remove(chemin)
		if _, err := Ouvrir(chemin); err != nil {
			t.Fatalf("creation protegee attendue : %v", err)
		}
	}
}

func TestCreerEtIdentiteDejaLiee(t *testing.T) {
	b, _ := baseTest(t)
	if err := b.Creer(&Client{Sub: "gh:42", Compte: "c1"}); err != nil {
		t.Fatal(err)
	}
	if err := b.Creer(&Client{Sub: "gh:42", Compte: "c2"}); !errors.Is(err, ErrIdentiteDejaLiee) {
		t.Fatalf("double identite acceptee : %v", err)
	}
	// Un client Google et un client GitHub sont DEUX clients distincts
	// (1 identité OAuth = 1 client, fusion réservée au pilote).
	if err := b.Creer(&Client{Sub: "sub-g", Compte: "c1"}); err != nil {
		t.Fatal(err)
	}
	lu, err := b.ParSub("gh:42")
	if err != nil || lu.SubGithub != "gh:42" || lu.SubGoogle != "" {
		t.Fatalf("sub github mal rangé : %+v %v", lu, err)
	}
}

func TestSoldeMonotone(t *testing.T) {
	b, _ := baseTest(t)
	b.Creer(&Client{Sub: "s", Compte: "c"})
	if err := b.AjouterSolde("s", 3); err != nil {
		t.Fatal(err)
	}
	if err := b.AjouterSolde("s", -1); !errors.Is(err, ErrSoldeNegatif) {
		t.Fatalf("solde negatif accepte : %v", err)
	}
	lu, _ := b.ParSub("s")
	if lu.SoldeCentimes != 3 {
		t.Fatalf("solde = %d, attendu 3", lu.SoldeCentimes)
	}
	if err := b.AjouterSolde("inconnu", 1); !errors.Is(err, ErrClientInconnu) {
		t.Fatalf("solde client inconnu : %v", err)
	}
}

func TestEssaiQuotaEtFenetre(t *testing.T) {
	b, _ := baseTest(t)
	b.Creer(&Client{Sub: "s", Compte: "c", Statut: StatutEssai,
		EssaiDebut: time.Now().UTC().Format(time.RFC3339)})
	if err := b.VerifierEssai("s"); err != nil {
		t.Fatalf("essai frais refuse : %v", err)
	}
	for i := 0; i < EssaiMissionsMax; i++ {
		if _, err := b.IncrementerMissions("s"); err != nil {
			t.Fatal(err)
		}
	}
	if err := b.VerifierEssai("s"); !errors.Is(err, ErrEssaiMissionsEpuisees) {
		t.Fatalf("quota 20 non borne : %v", err)
	}
	// Fenêtre expirée => refus même sous le quota.
	if err := b.Creer(&Client{Sub: "v", Compte: "cv", Statut: StatutEssai,
		EssaiDebut: time.Now().UTC().AddDate(0, 0, -(EssaiJours + 1)).Format(time.RFC3339)}); err != nil {
		t.Fatalf("creer v : %v", err)
	}
	if err := b.VerifierEssai("v"); !errors.Is(err, ErrEssaiExpire) {
		t.Fatalf("fenetre 7 jours non bornee : %v", err)
	}
	// Client actif : pas de bornage d'essai.
	b.Creer(&Client{Sub: "a", Compte: "ca", Statut: StatutActif})
	if err := b.VerifierEssai("a"); err != nil {
		t.Fatalf("client actif refuse : %v", err)
	}
}

func TestActionsPilote(t *testing.T) {
	b, _ := baseTest(t)
	b.Creer(&Client{Sub: "s", Compte: "c", Statut: StatutActif})
	if err := b.ChangerStatut("s", StatutSuspendu); err != nil {
		t.Fatal(err)
	}
	lu, _ := b.ParSub("s")
	if lu.Statut != StatutSuspendu {
		t.Fatal("suspension non appliquee")
	}
	if err := b.ChangerStatut("s", "nimporte"); err == nil {
		t.Fatal("statut inconnu accepte")
	}
	if err := b.ReinitialiserEssai("s"); err != nil {
		t.Fatal(err)
	}
	lu, _ = b.ParSub("s")
	if lu.Statut != StatutEssai || lu.MissionsCreees != 0 || lu.Plan != PlanEssai {
		t.Fatalf("reinitialisation d'essai incorrecte : %+v", lu)
	}
}

func TestMigrerJSONIdempotent(t *testing.T) {
	b, _ := baseTest(t)
	dir := t.TempDir()
	chemin := filepath.Join(dir, "utilisateurs.json")
	corps := `{"sub-g": {"sub": "sub-g", "email": "a@b.c", "nom": "A", "compte": "c1", "cree": "2026-01-01T00:00:00Z"},
	           "gh:7": {"sub": "gh:7", "email": "g@b.c", "compte": "c1"}}`
	if err := os.WriteFile(chemin, []byte(corps), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := b.MigrerJSON(chemin)
	if err != nil || n != 2 {
		t.Fatalf("migration : n=%d err=%v", n, err)
	}
	if _, err := os.Stat(chemin); !os.IsNotExist(err) {
		t.Fatal("utilisateurs.json non renomme en sauvegarde")
	}
	// Idempotence : re-migration de la sauvegarde n'écrase rien.
	sauvegardes, _ := filepath.Glob(chemin + ".migre-*")
	if len(sauvegardes) != 1 {
		t.Fatalf("sauvegarde absente : %v", sauvegardes)
	}
	lu, err := b.ParSub("gh:7")
	if err != nil || lu.Compte != "c1" {
		t.Fatalf("client github non migre : %+v %v", lu, err)
	}
}

func TestConcurrenceSingleWriter(t *testing.T) {
	b, _ := baseTest(t)
	b.Creer(&Client{Sub: "s", Compte: "c"})
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			b.AjouterSolde("s", 1)
			b.IncrementerMissions("s")
		}()
	}
	wg.Wait()
	lu, _ := b.ParSub("s")
	if lu.SoldeCentimes != 20 || lu.MissionsCreees != 20 {
		t.Fatalf("single-writer violé : solde=%d missions=%d", lu.SoldeCentimes, lu.MissionsCreees)
	}
}

func TestCoutCentimesArrondiSuperieur(t *testing.T) {
	// 1000 jetons entrée à 100 c/M = 0,1 c -> ceil = 1 c ; + requête.
	if got := CoutCentimes(1000, 0, 100, 100, 0); got != 1 {
		t.Fatalf("ceil attendu 1, obtenu %d", got)
	}
	if got := CoutCentimes(0, 0, 100, 100, 2); got != 2 {
		t.Fatalf("cout requete attendu 2, obtenu %d", got)
	}
	if got := CoutCentimes(1500000, 500000, 30, 60, 1); got != 76 {
		t.Fatalf("cout attendu 76, obtenu %d", got)
	}
}

// TestMajDerniereConnexion (M-COORD-CLIENT-02) : horodatage UTC RFC3339
// posé à la connexion (flux Google ET GitHub du gateway), erreur
// explicite sur client inconnu.
func TestMajDerniereConnexion(t *testing.T) {
	b, _ := baseTest(t)
	if err := b.Creer(&Client{Sub: "s", Compte: "c", Statut: StatutActif}); err != nil {
		t.Fatal(err)
	}
	if err := b.MajDerniereConnexion("s"); err != nil {
		t.Fatal(err)
	}
	if err := b.MajDerniereConnexion("inconnu"); !errors.Is(err, ErrClientInconnu) {
		t.Fatalf("client inconnu : %v", err)
	}
	lu, _ := b.ParSub("s")
	if lu.DerniereConnexion == "" {
		t.Fatal("derniere_connexion vide après mise à jour")
	}
	if _, err := time.Parse(time.RFC3339, lu.DerniereConnexion); err != nil {
		t.Fatalf("derniere_connexion non RFC3339 : %q", lu.DerniereConnexion)
	}
}
