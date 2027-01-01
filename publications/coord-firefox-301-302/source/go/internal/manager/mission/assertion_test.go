// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package mission

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
	"time"
)

func paireTest(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return pub, priv
}

func chargeValide(owner string) ChargeAssertion {
	return ChargeAssertion{
		OwnerID: owner, Cle: "cle-1", Empreinte: "emp-1",
		Audience: "coordinatrice@systeme", Operation: "mission-firefox.lookup",
		RequestID: "3f6b2c8e-1a2b-4c5d-8e9f-0a1b2c3d4e5f",
		ExpireLe: time.Now().UTC().Add(time.Hour).Format(time.RFC3339),
	}
}

func TestAssertionSigneeVerifiee(t *testing.T) {
	pub, priv := paireTest(t)
	brut, err := SignerAssertion(priv, chargeValide("owner-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifierAssertion(pub, brut, "owner-1", "mission-firefox.lookup", time.Now()); err != nil {
		t.Fatalf("assertion valide refusée: %v", err)
	}
}

func TestAssertionAltereeRefusee(t *testing.T) {
	pub, priv := paireTest(t)
	// Chaîne arbitraire ou altérée : refus cryptographique.
	if err := VerifierAssertion(pub, "sig", "owner-1", "mission-firefox.lookup", time.Now()); err != ErrAssertionMalformee {
		t.Fatalf("chaîne arbitraire: %v", err)
	}
	c := chargeValide("owner-1")
	c.Empreinte = "emp-2"
	altere, _ := SignerAssertion(priv, c)
	// Signature valide mais empreinte modifiée après coup -> re-signée avec
	// mauvaise clé = refus ; ici on vérifie surtout le contrôle propriétaire.
	if err := VerifierAssertion(pub, altere, "owner-2", "mission-firefox.lookup", time.Now()); err != ErrAssertionProprietaire {
		t.Fatalf("mauvais propriétaire: %v", err)
	}
}

func TestAssertionExpireeRefusee(t *testing.T) {
	pub, priv := paireTest(t)
	c := chargeValide("owner-1")
	c.ExpireLe = time.Now().UTC().Add(-time.Minute).Format(time.RFC3339)
	brut, _ := SignerAssertion(priv, c)
	if err := VerifierAssertion(pub, brut, "owner-1", "mission-firefox.lookup", time.Now()); err != ErrAssertionExpiree {
		t.Fatalf("expirée: %v", err)
	}
}

func TestAssertionMauvaiseCleRefusee(t *testing.T) {
	pub, _ := paireTest(t)
	_, privAutre := paireTest(t)
	brut, _ := SignerAssertion(privAutre, chargeValide("owner-1"))
	if err := VerifierAssertion(pub, brut, "owner-1", "mission-firefox.lookup", time.Now()); err != ErrAssertionSignature {
		t.Fatalf("mauvaise clé: %v", err)
	}
}

func TestClePubliqueDepuisHex(t *testing.T) {
	pub, _ := paireTest(t)
	h := hex.EncodeToString(pub)
	got, err := ClePubliqueDepuisHex(h)
	if err != nil || string(got) != string(pub) {
		t.Fatalf("clé publique hex: %v", err)
	}
	if _, err := ClePubliqueDepuisHex("zz"); err == nil {
		t.Fatal("hex invalide accepté")
	}
}
