// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pilot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"coordengine/internal/missions"
)

// empreinteJeton : propriétaire historique = SHA-256 hex du jeton.
func empreinteJeton(jeton string) string {
	s := sha256.Sum256([]byte(jeton))
	return hex.EncodeToString(s[:])
}

func ecrireFichier(t *testing.T, chemin, contenu string) {
	t.Helper()
	if err := os.WriteFile(chemin, []byte(contenu), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestRotationJetonPreserveIdentite : une rotation (nouveau jeton mappé vers
// le même owner_id) conserve le propriétaire ; l'ancien jeton révoqué est
// refusé (401 fail closed).
func TestRotationJetonPreserveIdentite(t *testing.T) {
	dir := t.TempDir()
	jetons := filepath.Join(dir, "jetons.txt")
	carte := filepath.Join(dir, "proprietaires.json")
	ancien, nouveau := "jeton-ancien-0123456789abcdef", "jeton-nouveau-0123456789abcdef"
	ecrireFichier(t, jetons, ancien+"\n")
	ecrireFichier(t, carte, "{}")

	ref, err := missions.Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NouveauService(ref, "", "token-test", "127.0.0.1:0",
		AvecJetonsClientFichier(jetons), AvecCarteProprietairesFichier(carte))
	if err != nil {
		t.Fatal(err)
	}

	// Avant rotation : propriétaire = empreinte de l'ancien jeton.
	if got := s.proprietaireStable(empreinteJeton(ancien)); got != empreinteJeton(ancien) {
		t.Fatalf("avant rotation: %v", got)
	}

	// Rotation atomique : nouvelle empreinte -> même owner_id, ancien jeton révoqué.
	owner := empreinteJeton(ancien)
	b, _ := json.Marshal(map[string]string{empreinteJeton(nouveau): owner})
	tmp := carte + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, carte); err != nil {
		t.Fatal(err)
	}
	ecrireFichier(t, jetons, nouveau+"\n")

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/client/v2/catalogue", nil)
	r.Header.Set("X-Coord-Client-Token", nouveau)
	got, ok := s.authClientV2(w, r)
	if !ok || got != owner {
		t.Fatalf("rotation: ok=%v got=%v want=%v", ok, got, owner)
	}

	// Ancien jeton révoqué : 401.
	w2 := httptest.NewRecorder()
	r2 := httptest.NewRequest(http.MethodGet, "/api/client/v2/catalogue", nil)
	r2.Header.Set("X-Coord-Client-Token", ancien)
	if _, ok := s.authClientV2(w2, r2); ok {
		t.Fatal("ancien jeton doit être refusé après révocation")
	}
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("statut attendu 401, obtenu %d", w2.Code)
	}
}

// TestSansCarteRepliEmpreinte : sans carte, le propriétaire reste l'empreinte
// (rétrocompatible).
func TestSansCarteRepliEmpreinte(t *testing.T) {
	s := &Service{}
	e := empreinteJeton("abc")
	if got := s.proprietaireStable(e); got != e {
		t.Fatalf("repli empreinte: %v", got)
	}
}

// TestCarteCorrompueFailClosed : carte configurée mais illisible -> fail
// closed (jamais de repli sur l'empreinte, qui changerait l'identité).
func TestCarteCorrompueFailClosed(t *testing.T) {
	dir := t.TempDir()
	jetons := filepath.Join(dir, "jetons.txt")
	carte := filepath.Join(dir, "proprietaires.json")
	ecrireFichier(t, jetons, "jeton-x\n")
	ecrireFichier(t, carte, "{ corrompu")

	ref, err := missions.Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NouveauService(ref, "", "token-test", "127.0.0.1:0",
		AvecJetonsClientFichier(jetons), AvecCarteProprietairesFichier(carte))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/api/client/v2/catalogue", nil)
	r.Header.Set("X-Coord-Client-Token", "jeton-x")
	if _, ok := s.authClientV2(w, r); ok {
		t.Fatal("carte corrompue : aucun repli silencieux autorisé")
	}
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("statut attendu 401, obtenu %d", w.Code)
	}
}

// TestPerteRegistrePasserelleLookupSansSecondLancement : après perte du
// registre passerelle (registre-v2.json supprimé, carte conservée), la
// recherche par (owner, clé) ne trouve rien localement -> la passerelle doit
// passer par mission-firefox.lookup côté Manager ; aucune reconstruction
// locale, donc zéro second lancement possible depuis la passerelle.
func TestPerteRegistrePasserelleLookupSansSecondLancement(t *testing.T) {
	dir := t.TempDir()
	jetons := filepath.Join(dir, "jetons.txt")
	carte := filepath.Join(dir, "proprietaires.json")
	ancien := "jeton-ancien-0123456789abcdef"
	ecrireFichier(t, jetons, ancien+"\n")
	ecrireFichier(t, carte, "{}")

	ref, err := missions.Ouvrir(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s, err := NouveauService(ref, "", "token-test", "127.0.0.1:0",
		AvecJetonsClientFichier(jetons), AvecCarteProprietairesFichier(carte))
	if err != nil {
		t.Fatal(err)
	}
	owner := s.proprietaireStable(empreinteJeton(ancien))

	// Simule la perte du registre passerelle : nouveau dossier vide, carte
	// conservée -> owner_id toujours résoluble, clés inconnues.
	p := &passerelleV2{dossier: t.TempDir()}
	if !p.charger() {
		t.Fatal("registre neuf lisible")
	}
	res := p.ChercherParCle(owner, "cle-1", "emp-1")
	if res.Trouve || res.Reconciliation {
		t.Fatalf("après perte du registre: lookup local doit être INCONNU, obtenu %+v", res)
	}
	// L'owner_id survit à la perte du registre (carte séparée).
	if got := s.proprietaireStable(empreinteJeton(ancien)); got != owner {
		t.Fatalf("owner_id non stable après perte du registre: %v != %v", got, owner)
	}
}

// TestChercherParCle : lookup lecture seule (propriétaire, clé) + conflit
// d'empreinte + réconciliation si métadonnées incomplètes.
func TestChercherParCle(t *testing.T) {
	p := &passerelleV2{dossier: t.TempDir()}
	p.registre = registreV2{
		Cles: map[string]cleIdempotenceV2{
			"owner-1:cle-1": {Empreinte: "emp-1", InstanceID: "inst-1"},
		},
		Instances: map[string]*instanceV2{
			"inst-1": {ID: "inst-1", Proprietaire: "owner-1", Etat: "TERMINEE",
				JobManager: "job-1", LivraisonEtat: "DISPONIBLE", Manifeste: []fichierV2{{ID: "f1", Nom: "livrable.txt", SHA256: "ab"}}},
		},
	}
	res := p.ChercherParCle("owner-1", "cle-1", "emp-1")
	if !res.Trouve || res.InstanceID != "inst-1" || res.JobManager != "job-1" {
		t.Fatalf("lookup: %+v", res)
	}
	if res := p.ChercherParCle("owner-1", "cle-1", "emp-2"); !res.Conflit {
		t.Fatalf("conflit attendu: %+v", res)
	}
	if res := p.ChercherParCle("owner-2", "cle-1", "emp-1"); res.Trouve {
		t.Fatalf("isolation owner violée: %+v", res)
	}
	// Instance manquante : réconciliation bloquante, pas de reconstruction.
	p.registre.Instances = map[string]*instanceV2{}
	if res := p.ChercherParCle("owner-1", "cle-1", "emp-1"); !res.Reconciliation {
		t.Fatalf("réconciliation attendue: %+v", res)
	}
}
