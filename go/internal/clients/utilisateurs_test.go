// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0004-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests M-COORD-USERS-01 : rôles, journal masqué, quota démo atomique,
// historique, purge 6 mois (spec v0.2, section 8).
package clients

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func baseUsersTest(t *testing.T) *Base {
	t.Helper()
	b, err := Ouvrir(filepath.Join(t.TempDir(), "clients.db"))
	if err != nil {
		t.Fatalf("ouverture base : %v", err)
	}
	t.Cleanup(func() { b.Fermer() })
	return b
}

func TestRoleFailClosed(t *testing.T) {
	b := baseUsersTest(t)
	// Sub inconnu : jamais gestionnaire par défaut.
	if r, err := b.Role("inconnu"); err != nil || r != RoleUtilisateur {
		t.Fatalf("sub inconnu : role %q err %v", r, err)
	}
	// Client existant sans rôle : utilisateur.
	if err := b.Creer(&Client{Sub: "email:a@tld.fr", Compte: "test", Cree: "2026-12-09T00:00:00Z"}); err != nil {
		t.Fatalf("creation client : %v", err)
	}
	if r, err := b.Role("email:a@tld.fr"); err != nil || r != RoleUtilisateur {
		t.Fatalf("role attendu utilisateur, reçu %q err %v", r, err)
	}
	// Promotion en gestionnaire, puis lecture.
	if err := b.FixerRole("email:a@tld.fr", RoleGestionnaire); err != nil {
		t.Fatalf("fixer role : %v", err)
	}
	if r, err := b.Role("email:a@tld.fr"); err != nil || r != RoleGestionnaire {
		t.Fatalf("role attendu gestionnaire, reçu %q err %v", r, err)
	}
	// Rôle hors liste fermée : refusé.
	if err := b.FixerRole("email:a@tld.fr", "superadmin"); !errors.Is(err, ErrRoleInconnu) {
		t.Fatalf("role hors liste attendu ErrRoleInconnu, reçu %v", err)
	}
	// Sub inconnu : fixer role refuse (fail-closed).
	if err := b.FixerRole("email:absent@tld.fr", RoleGestionnaire); err == nil {
		t.Fatalf("fixer role sur sub inconnu doit echouer")
	}
}

func TestJournalMasque(t *testing.T) {
	b := baseUsersTest(t)
	e := EntreeConnexion{
		Moment: "2026-12-09T10:00:00Z", Sub: "email:a@tld.fr",
		EmailMasque: "alice@tld.fr", Role: RoleUtilisateur, IP: "203.0.113.9",
		Resultat: "SUCCES", DebutSession: "2026-12-09T10:00:00Z",
		FinSession: "2026-12-09T11:00:00Z", DureeSecondes: 3600,
	}
	if err := b.JournaliserConnexion(e); err != nil {
		t.Fatalf("journaliser : %v", err)
	}
	entries, err := b.JournalConnexions(10)
	if err != nil || len(entries) != 1 {
		t.Fatalf("journal : %d entrees err %v", len(entries), err)
	}
	if entries[0].EmailMasque != "a***@tld.fr" {
		t.Fatalf("email attendu a***@tld.fr, reçu %q", entries[0].EmailMasque)
	}
	if entries[0].DebutSession != e.DebutSession || entries[0].DureeSecondes != 3600 {
		t.Fatalf("heures login/logout non conservees : %+v", entries[0])
	}
}

func TestQuotaDemoFailClosed(t *testing.T) {
	b := baseUsersTest(t)
	sub := "email:demo@tld.fr"
	// Sans provision : aucun essai (fail-closed).
	if err := b.ConsommerEssaiDemo(sub); !errors.Is(err, ErrQuotaDemoEpuise) {
		t.Fatalf("quota absent doit echouer, reçu %v", err)
	}
	if n, c, _ := b.EtatQuotaDemo(sub); n != 0 || c != 0 {
		t.Fatalf("etat attendu (0,0), reçu (%d,%d)", n, c)
	}
	// Provision 3 : trois essais OK, le quatrième refusé.
	if err := b.ProvisionnerQuotaDemo(sub, 3); err != nil {
		t.Fatalf("provision : %v", err)
	}
	for i := 0; i < 3; i++ {
		if err := b.ConsommerEssaiDemo(sub); err != nil {
			t.Fatalf("essai %d : %v", i, err)
		}
	}
	if err := b.ConsommerEssaiDemo(sub); !errors.Is(err, ErrQuotaDemoEpuise) {
		t.Fatalf("4e essai doit etre refuse, reçu %v", err)
	}
	// Cible bornée à 20.
	if err := b.ProvisionnerQuotaDemo(sub, 21); err == nil {
		t.Fatalf("cible 21 doit etre refusee")
	}
	// Réinitialisation : retour à 0 consommé.
	if err := b.ReinitialiserQuotaDemo(sub); err != nil {
		t.Fatalf("reinitialisation : %v", err)
	}
	if n, _, _ := b.EtatQuotaDemo(sub); n != 0 {
		t.Fatalf("apres reinit : consomme attendu 0, reçu %d", n)
	}
}

func TestHistoriqueEtPurge(t *testing.T) {
	b := baseUsersTest(t)
	sub := "email:h@tld.fr"
	if err := b.ProvisionnerQuotaDemo(sub, 20); err != nil {
		t.Fatalf("provision : %v", err)
	}
	if err := b.ConsommerEssaiDemo(sub); err != nil {
		t.Fatalf("essai : %v", err)
	}
	if err := b.JournaliserConnexion(EntreeConnexion{Moment: "2026-12-09T10:00:00Z",
		Sub: sub, EmailMasque: "henri@tld.fr", Resultat: "SUCCES"}); err != nil {
		t.Fatalf("journaliser : %v", err)
	}
	sessions, essais, err := b.HistoriqueUtilisateur(sub, 10)
	if err != nil || len(sessions) != 1 || len(essais) != 1 {
		t.Fatalf("historique : %d sessions %d essais err %v", len(sessions), len(essais), err)
	}
	// Historique limité à son propre sub.
	s2, e2, err := b.HistoriqueUtilisateur("email:autre@tld.fr", 10)
	if err != nil || len(s2) != 0 || len(e2) != 0 {
		t.Fatalf("historique d autrui doit etre vide, reçu %d/%d err %v", len(s2), len(e2), err)
	}
	// Purge : les entrées plus vieilles que la fenêtre disparaissent.
	if err := b.JournaliserConnexion(EntreeConnexion{Moment: "2025-01-01T00:00:00Z",
		Sub: sub, EmailMasque: "henri@tld.fr", Resultat: "SUCCES"}); err != nil {
		t.Fatalf("journaliser vieux : %v", err)
	}
	if err := b.PurgerUtilisateurs(183 * 24 * time.Hour); err != nil {
		t.Fatalf("purge : %v", err)
	}
	sessions, _, err = b.HistoriqueUtilisateur(sub, 10)
	if err != nil || len(sessions) != 1 {
		t.Fatalf("apres purge : 1 session attendue, %d err %v", len(sessions), err)
	}
}

func TestMasquerEmail(t *testing.T) {
	if m := MasquerEmail("alice@example.fr"); m != "a***@example.fr" {
		t.Fatalf("masquage attendu a***@example.fr, reçu %q", m)
	}
	if m := MasquerEmail(""); m != "" {
		t.Fatalf("email vide attendu vide, reçu %q", m)
	}
}
