package coordrail

import (
	"bytes"
	"testing"
	"time"
)

// Lot D : codec CNET v3 + dispatch + annexe sécurité (SPEC §9).
// L admission v3 est INACTIVE (ActivationV3 = false) : le verrou fail-closed
// est teste tel quel ; le pilot seul active.

func préambuleTest(em ...*AntiRejeuV3) (PreambuleV3Signé, []byte) {
	secret := bytes.Repeat([]byte{7}, 32)
	e := NouvelAntiRejeuV3()
	if len(em) > 0 && em[0] != nil {
		e = em[0]
	}
	nonce, nerr := e.EmettreNonce("machine-test", "abc123", "connexion-test")
	if nerr != nil {
		panic(nerr)
	}
	p := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "abc123",
		Nonce: nonce, Ts: time.Now().Unix(),
	}
	return SignerPreambuleV3(p, secret), secret
}

func TestCodecPreambuleV3AllerRetour(t *testing.T) {
	ps, _ := préambuleTest()
	trame, err := EncoderPreambuleV3(ps)
	if err != nil {
		t.Fatal(err)
	}
	if string(trame[:4]) != "CNET" {
		t.Fatal("magique CNET attendu")
	}
	corps := trame[6:]
	if int(trame[4])<<8|int(trame[5]) != len(corps) {
		t.Fatal("longueur u16 incohérente")
	}
	dec, err := DécoderPreambuleV3(corps)
	if err != nil {
		t.Fatalf("décodage strict : %v", err)
	}
	if dec.Machine != ps.Machine || dec.AllocationID != ps.AllocationID || dec.Nonce != ps.Nonce {
		t.Fatal("aller-retour incomplet")
	}
	if dec.V != 3 {
		t.Fatal("version v3 attendue")
	}
}

func TestDécoderPreambuleV3ChampsInvalides(t *testing.T) {
	ps, _ := préambuleTest()
	ps.Jeton = bytes.Repeat([]byte{1}, 8) // jeton != 32 octets
	trame, _ := EncoderPreambuleV3(ps)
	if _, err := DécoderPreambuleV3(trame[6:]); err == nil {
		t.Fatal("jeton court doit être refusé")
	}
	ps2, _ := préambuleTest()
	ps2.Nonce = 0
	trame2, _ := EncoderPreambuleV3(ps2)
	if _, err := DécoderPreambuleV3(trame2[6:]); err == nil {
		t.Fatal("nonce nul doit être refusé")
	}
}

func TestDispatchVersion(t *testing.T) {
	ps, _ := préambuleTest()
	trame, _ := EncoderPreambuleV3(ps)
	v, err := DispatchVersion(trame[6:])
	if err != nil || v != CNETV3 {
		t.Fatalf("dispatch v3 attendu : %d %v", v, err)
	}
	p2 := PreambuleV2{V: 2, Machine: "m", Jeton: bytes.Repeat([]byte{2}, 32), Cible: "c", Caps: []string{CapDécouverte}}
	trame2, _ := EncoderPreambuleV2(p2)
	v2, err2 := DispatchVersion(trame2[6:])
	if err2 != nil || v2 != CNETV2 {
		t.Fatalf("dispatch v2 attendu : %d %v", v2, err2)
	}
	if _, err := DispatchVersion([]byte{0xA2, 0x63, 0x76, 0x64, 0x19, 0x27, 0x10}); err == nil {
		t.Fatal("version inconnue (10000) doit être refusée, aucun repli")
	}
}

func TestVérifierPreuveAntiRejeu(t *testing.T) {
	r2 := NouvelAntiRejeuV3()
	ps, secret := préambuleTest(r2)
	r := NouvelAntiRejeuV3()
	// admission inactive : fail-closed AVANT toute crypto
	if err := r.Vérifier(secret, ps, "connexion-test"); err != ErrV3Inactive {
		t.Fatalf("v3 inactive attendue, reçu %v", err)
	}
	// les tests suivants contournent le verrou d activation pour qualifier la
	// mécanique (le verrou est la premiere ligne de Vérifier)
	orig := ActivationV3
	_ = orig
	if err := vérifierSansVerrou(r2, secret, ps, "connexion-test"); err != nil {
		t.Fatalf("preuve valide attendue : %v", err)
	}
	if err := vérifierSansVerrou(r2, secret, ps, "connexion-test"); err != ErrRejeu {
		t.Fatalf("rejeu attendu, reçu %v", err)
	}
	// preuve falsifiée
	faux, _ := préambuleTest(r2)
	faux.Preuve = bytes.Repeat([]byte{9}, 32)
	if err := vérifierSansVerrou(r2, secret, faux, "connexion-test"); err != ErrPreuve {
		t.Fatalf("preuve invalide attendue, reçu %v", err)
	}
	// horloge hors fenêtre
	vieux, _ := préambuleTest(r2)
	vieux.Ts = time.Now().Add(-2 * FenêtreHorlogeV3).Unix()
	vieux.Preuve = PreuveV3(secret, vieux.PreambuleV3)
	if err := vérifierSansVerrou(r2, secret, vieux, "connexion-test"); err != ErrHorloge {
		t.Fatalf("horloge hors fenêtre attendue, reçu %v", err)
	}
	// un paramètre modifié APRÈS signature invalide la preuve (liaison des
	// paramètres de négociation, annexe sécurité v1)
	modifié, _ := préambuleTest(r2)
	modifié.AllocationID = "autre" // falsification sans re-signature
	if err := vérifierSansVerrou(r2, secret, modifié, "connexion-test"); err != ErrPreuve {
		t.Fatalf("liaison allocation_id attendue, reçu %v", err)
	}
}

func TestAccordV3Encodage(t *testing.T) {
	lang := uint(0x01)
	a := AccordV3Données{V: 3, Wire: WireTCC, Profile: 0x02, Cap: CapRail, SessionID: bytes.Repeat([]byte{3}, 16), SourceID: 42, Lang: &lang}
	trame, err := EncoderAccordV3(a)
	if err != nil {
		t.Fatal(err)
	}
	if trame[0] != AccordV3 {
		t.Fatal("opcode accord v3 = 0x06 attendu")
	}
	if int(trame[1])<<8|int(trame[2]) != len(trame)-3 {
		t.Fatal("longueur accord incohérente")
	}
}
