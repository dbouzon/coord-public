// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"errors"
	"testing"
	"time"
)

// horlogeTest : horloge injectable pour des tests deterministes.
type horlogeTest struct {
	maintenant time.Time
}

func (h *horlogeTest) now() time.Time { return h.maintenant }

func nouvelleHorloge() *horlogeTest {
	return &horlogeTest{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)}
}

// nouveauVaultTest : voute sur journal frais, horloge injectee.
func nouveauVaultTest() (*Vault, *Journal, *horlogeTest) {
	h := nouvelleHorloge()
	j := NewJournal()
	v := NewVault(j, h.now)
	return v, j, h
}

// accorder : grant call valide standard (500 centimes, EUR, ttl 3600).
func accorder(v *Vault, id string, amount int64) (*Grant, error) {
	return v.AccorderGrant("M-TEST", RolePilote, "pilote", id, 1, 0,
		amount, "EUR", ScopeCall, 3600, "coord-default-v1", "")
}

func TestVaultGrantValide(t *testing.T) {
	v, _, h := nouveauVaultTest()
	g, err := accorder(v, "g1", 500)
	if err != nil {
		t.Fatalf("grant valide refuse: %v", err)
	}
	if g.Etat != GrantActif || g.AmountMinor != 500 || g.Scope != ScopeCall {
		t.Fatalf("etat du grant inattendu: %+v", g)
	}
	want := h.maintenant.Add(3600 * time.Second)
	if !g.Expiration.Equal(want) {
		t.Fatalf("expiration %v attendue %v", g.Expiration, want)
	}
}

func TestVaultMontantNul(t *testing.T) {
	v, j, _ := nouveauVaultTest()
	if _, err := accorder(v, "g0", 0); !errors.Is(err, ErrPolicy) {
		t.Fatalf("montant nul sans derogation: %v attendu E_POLICY", err)
	}
	if n := len(j.Lignes()); n != 0 {
		t.Fatalf("rejet a mute le journal (%d lignes)", n)
	}
	g, err := v.AccorderGrant("M-TEST", RolePilote, "pilote", "g0b", 1, 0,
		0, "EUR", ScopeCall, 3600, "coord-default-v1", "derogation-ecrite-1")
	if err != nil {
		t.Fatalf("montant nul avec derogation refuse: %v", err)
	}
	if g.DerogationRef != "derogation-ecrite-1" {
		t.Fatalf("derogation non tracee")
	}
	if l := j.Lignes(); len(l) != 1 {
		t.Fatalf("journal attendu 1 ligne, %d", len(l))
	}
}

func TestVaultHorsPlafond(t *testing.T) {
	cas := []struct {
		scope   string
		montant int64
	}{
		{ScopeCall, 501},
		{ScopeCall, 0}, // min 1
		{ScopeMission, 10001},
		{ScopeSession, 20001},
	}
	for i, c := range cas {
		v, _, _ := nouveauVaultTest()
		_, err := v.AccorderGrant("M-TEST", RolePilote, "pilote", "g", 1, 0,
			c.montant, "EUR", c.scope, 3600, "coord-default-v1", "")
		if c.montant == 0 {
			continue // deja couvert : montant nul sans derogation
		}
		if !errors.Is(err, ErrPolicy) {
			t.Fatalf("cas %d (%s %d): %v attendu E_POLICY", i, c.scope, c.montant, err)
		}
	}
	v, _, _ := nouveauVaultTest()
	if _, err := v.AccorderGrant("M-TEST", RolePilote, "pilote", "gmin", 1, 0,
		1, "EUR", ScopeCall, 3600, "coord-default-v1", ""); err != nil {
		t.Fatalf("montant minimal 1 refuse: %v", err)
	}
}

func TestVaultPayloadInvalide(t *testing.T) {
	cas := []struct {
		nom     string
		montant int64
		devise  string
		portee  string
		ttl     int64
		policy  string
	}{
		{"devise USD", 500, "USD", ScopeCall, 3600, "coord-default-v1"},
		{"portee global", 500, "EUR", "global", 3600, "coord-default-v1"},
		{"ttl nul", 500, "EUR", ScopeCall, 0, "coord-default-v1"},
		{"policy inconnue", 500, "EUR", ScopeCall, 3600, "coord-unknown-v9"},
	}
	for _, c := range cas {
		v, j, _ := nouveauVaultTest()
		_, err := v.AccorderGrant("M-TEST", RolePilote, "pilote", "g", 1, 0,
			c.montant, c.devise, c.portee, c.ttl, c.policy, "")
		want := ErrPayload
		if c.nom == "policy inconnue" {
			want = ErrPolicy
		}
		if !errors.Is(err, want) {
			t.Fatalf("%s: %v attendu %v", c.nom, err, want)
		}
		if len(j.Lignes()) != 0 {
			t.Fatalf("%s: rejet a mute le journal", c.nom)
		}
	}
}

func TestVaultRoleNonPilote(t *testing.T) {
	v, _, _ := nouveauVaultTest()
	if _, err := v.AccorderGrant("M-TEST", RoleExecutant, "pilote", "g", 1, 0,
		500, "EUR", ScopeCall, 3600, "coord-default-v1", ""); !errors.Is(err, ErrRole) {
		t.Fatalf("grant par executant: %v attendu E_ROLE", err)
	}
}

func TestVaultIdempotence(t *testing.T) {
	v, j, _ := nouveauVaultTest()
	g1, err := accorder(v, "g1", 500)
	if err != nil {
		t.Fatalf("grant initial: %v", err)
	}
	g2, err := accorder(v, "g1", 500)
	if err != nil {
		t.Fatalf("doublon idempotent refuse: %v", err)
	}
	if g1 != g2 {
		t.Fatalf("doublon idempotent doit rendre le meme objet")
	}
	if n := len(j.Lignes()); n != 1 {
		t.Fatalf("idempotence a rejoue l'audit (%d lignes)", n)
	}
	if _, err := accorder(v, "g1", 400); !errors.Is(err, ErrConflict) {
		t.Fatalf("payload different meme id: %v attendu E_CONFLICT", err)
	}
	if n := len(j.Lignes()); n != 1 {
		t.Fatalf("conflit a mute le journal (%d lignes)", n)
	}
}

func TestVaultCumul(t *testing.T) {
	v, _, _ := nouveauVaultTest()
	// cumul mission : 6000 + 4001 > 10000
	if _, err := v.AccorderGrant("M-CUM", RolePilote, "p", "a", 1, 0,
		6000, "EUR", ScopeMission, 3600, "coord-default-v1", ""); err != nil {
		t.Fatalf("premier grant mission: %v", err)
	}
	if _, err := v.AccorderGrant("M-CUM", RolePilote, "p", "b", 1, 0,
		4001, "EUR", ScopeMission, 3600, "coord-default-v1", ""); !errors.Is(err, ErrPolicy) {
		t.Fatalf("cumul mission depasse: %v attendu E_POLICY", err)
	}
	if _, err := v.AccorderGrant("M-CUM", RolePilote, "p", "c", 1, 0,
		4000, "EUR", ScopeMission, 3600, "coord-default-v1", ""); err != nil {
		t.Fatalf("cumul mission exact autorise: %v", err)
	}
	// scope call : pas de cumul
	v2, _, _ := nouveauVaultTest()
	for i := 0; i < 3; i++ {
		if _, err := accorder(v2, "g", 500); err != nil {
			t.Fatalf("scope call repet%d: %v", i, err)
		}
	}
}

func TestVaultReserverRegler(t *testing.T) {
	v, _, _ := nouveauVaultTest()
	if _, err := accorder(v, "g1", 500); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := v.Reserver("M-TEST", "g1", 600); !errors.Is(err, ErrPolicy) {
		t.Fatalf("reservation > disponible: %v attendu E_POLICY", err)
	}
	if err := v.Reserver("M-TEST", "g1", 0); !errors.Is(err, ErrPayload) {
		t.Fatalf("cout maximal nul: %v attendu E_PAYLOAD", err)
	}
	if err := v.Reserver("M-TEST", "g1", 200); err != nil {
		t.Fatalf("reservation 200: %v", err)
	}
	// reservation partielle interdite : une reservation courante existe
	if err := v.Reserver("M-TEST", "g1", 100); !errors.Is(err, ErrState) {
		t.Fatalf("double reservation: %v attendu E_STATE", err)
	}
	if err := v.Regler("M-TEST", "g1", 50); err != nil {
		t.Fatalf("reglement 50: %v", err)
	}
	// solde libere : 500-50=450 disponibles
	if err := v.Reserver("M-TEST", "g1", 450); err != nil {
		t.Fatalf("reservation 450 apres liberation: %v", err)
	}
	if err := v.Reserver("M-TEST", "g1", 451); !errors.Is(err, ErrState) {
		t.Fatalf("reservation concurrente: %v attendu E_STATE", err)
	}
	if err := v.Regler("M-TEST", "g1", 451); !errors.Is(err, ErrPayload) {
		t.Fatalf("reglement > reservation: %v attendu E_PAYLOAD", err)
	}
	if err := v.Regler("M-TEST", "g1", -1); !errors.Is(err, ErrPayload) {
		t.Fatalf("reglement negatif: %v attendu E_PAYLOAD", err)
	}
	if err := v.Regler("M-TEST", "g1", 450); err != nil {
		t.Fatalf("reglement 450: %v", err)
	}
	g, err := v.GrantDe("M-TEST", "g1")
	if err != nil {
		t.Fatalf("lecture grant: %v", err)
	}
	if g.Etat != GrantEpuise || g.Consomme != 500 || g.Reserve != 0 {
		t.Fatalf("etat final inattendu: %+v", g)
	}
	if err := v.Reserver("M-TEST", "g1", 1); !errors.Is(err, ErrState) {
		t.Fatalf("reservation sur grant epuise: %v attendu E_STATE", err)
	}
}

func TestVaultReglerSansReservation(t *testing.T) {
	v, _, _ := nouveauVaultTest()
	if _, err := accorder(v, "g1", 500); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := v.Regler("M-TEST", "g1", 10); !errors.Is(err, ErrState) {
		t.Fatalf("reglement sans reservation: %v attendu E_STATE", err)
	}
}

func TestVaultGrantInconnu(t *testing.T) {
	v, _, _ := nouveauVaultTest()
	if err := v.Reserver("M-TEST", "inconnu", 1); !errors.Is(err, ErrReference) {
		t.Fatalf("grant inconnu: %v attendu E_REFERENCE", err)
	}
	if err := v.Regler("M-TEST", "inconnu", 1); !errors.Is(err, ErrReference) {
		t.Fatalf("reglement grant inconnu: %v attendu E_REFERENCE", err)
	}
}

func TestVaultExpiration(t *testing.T) {
	v, j, h := nouveauVaultTest()
	if _, err := accorder(v, "g1", 500); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := v.Reserver("M-TEST", "g1", 100); err != nil {
		t.Fatalf("reservation: %v", err)
	}
	// avancer l'horloge au-dela du ttl (3600 s)
	h.maintenant = h.maintenant.Add(3601 * time.Second)
	if err := v.Reserver("M-TEST", "g1", 100); !errors.Is(err, ErrState) {
		t.Fatalf("reservation sur grant expire: %v attendu E_STATE", err)
	}
	g, err := v.GrantDe("M-TEST", "g1")
	if err != nil {
		t.Fatalf("lecture apres expiration: %v", err)
	}
	if g.Etat != GrantExpire || g.Reserve != 0 {
		t.Fatalf("etat expire attendu: %+v", g)
	}
	if err := v.Regler("M-TEST", "g1", 50); !errors.Is(err, ErrState) {
		t.Fatalf("reglement apres expiration: %v", err)
	}
	types := ""
	for _, l := range j.Lignes() {
		if containsType(l, "grant_expire") {
			types = "expire"
		}
	}
	if types == "" {
		t.Fatalf("expiration non auditee")
	}
}

func TestVaultAnnulation(t *testing.T) {
	v, _, _ := nouveauVaultTest()
	if _, err := accorder(v, "g1", 500); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := v.Reserver("M-TEST", "g1", 100); err != nil {
		t.Fatalf("reservation: %v", err)
	}
	if err := v.AnnulerGrant("M-TEST", RoleExecutant, "g1", "raison"); !errors.Is(err, ErrRole) {
		t.Fatalf("annulation par non pilote: %v attendu E_ROLE", err)
	}
	if err := v.AnnulerGrant("M-TEST", RolePilote, "g1", "raison-1"); err != nil {
		t.Fatalf("annulation: %v", err)
	}
	g, _ := v.GrantDe("M-TEST", "g1")
	if g.Etat != GrantAnnule || g.Reserve != 0 {
		t.Fatalf("etat annule attendu: %+v", g)
	}
	if err := v.Reserver("M-TEST", "g1", 1); !errors.Is(err, ErrState) {
		t.Fatalf("reservation sur grant annule: %v attendu E_STATE", err)
	}
	if err := v.AnnulerGrant("M-TEST", RolePilote, "g1", "raison-2"); !errors.Is(err, ErrState) {
		t.Fatalf("double annulation: %v attendu E_STATE", err)
	}
}

// containsType : recherche grossiere du type dans une ligne JSONL.
func containsType(ligne, typ string) bool {
	return len(ligne) >= len(typ) && (ligne == typ ||
		(len(ligne) > len(typ)+2 &&
			(ligne[:len(typ)+2] == typ+"\"," ||
				containsType(ligne[1:], typ))))
}
