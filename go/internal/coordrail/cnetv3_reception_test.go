package coordrail

import (
	"bytes"
	"testing"
	"time"
)

// Reception A_CORRIGER de la PR #169 (reserve D, ba0b6bd) : le nonce est
// EMIS PAR LE SERVEUR pour la connexion TCP effective (machine +
// allocation_id + identifiant de connexion opaque attribue par le serveur
// a l acceptation) ; un nonce forge cote client est refuse meme avec une
// preuve valide ; usage unique ; liaison machine + allocation_id + connexion.

func TestNonceEmisParServeurSeulement(t *testing.T) {
	r := NouvelAntiRejeuV3()
	secret := bytes.Repeat([]byte{7}, 32)
	p := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "abc123",
		Nonce: 0xDEADBEEF, Ts: time.Now().Unix(), // nonce client forge
	}
	ps := SignerPreambuleV3(p, secret)
	if err := vérifierSansVerrou(r, secret, ps, "connexion-test"); err != ErrNonceInconnu {
		t.Fatalf("nonce client forge attendu refuse, reçu %v", err)
	}
	// fail-closed de l emission : machine, allocation_id ou connexion vides
	if _, err := r.EmettreNonce("", "abc123", "connexion-test"); err == nil {
		t.Fatal("emission sans machine doit etre refusee")
	}
	if _, err := r.EmettreNonce("machine-test", "", "connexion-test"); err == nil {
		t.Fatal("emission sans allocation_id doit etre refusee")
	}
	if _, err := r.EmettreNonce("machine-test", "abc123", ""); err == nil {
		t.Fatal("emission sans connexion doit etre refusee")
	}
}

func TestNonceLieALaConnexion(t *testing.T) {
	r := NouvelAntiRejeuV3()
	secret := bytes.Repeat([]byte{7}, 32)
	nonce, err := r.EmettreNonce("machine-test", "abc123", "connexion-A")
	if err != nil {
		t.Fatal(err)
	}
	// meme nonce, autre allocation : refuse
	p := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "autre-allocation",
		Nonce: nonce, Ts: time.Now().Unix(),
	}
	if err := vérifierSansVerrou(r, secret, SignerPreambuleV3(p, secret), "connexion-A"); err != ErrNonceInconnu {
		t.Fatalf("nonce d une autre allocation doit etre refuse, reçu %v", err)
	}
	// emprunt par une autre machine : refuse
	p2 := PreambuleV3{
		V: 3, Machine: "machine-autre", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "abc123",
		Nonce: nonce, Ts: time.Now().Unix(),
	}
	if err := vérifierSansVerrou(r, secret, SignerPreambuleV3(p2, secret), "connexion-A"); err != ErrNonceInconnu {
		t.Fatalf("emprunt de nonce par une autre machine doit etre refuse, reçu %v", err)
	}
	// consommation legitime par la connexion d emission
	p3 := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "abc123",
		Nonce: nonce, Ts: time.Now().Unix(),
	}
	if err := vérifierSansVerrou(r, secret, SignerPreambuleV3(p3, secret), "connexion-A"); err != nil {
		t.Fatalf("consommation legitime attendue, reçu %v", err)
	}
	// usage unique : rejeu
	if err := vérifierSansVerrou(r, secret, SignerPreambuleV3(p3, secret), "connexion-A"); err != ErrRejeu {
		t.Fatalf("usage unique attendu, reçu %v", err)
	}
}

// TestNonceRefuseSurAutreConnexionTCP : reserve D de la reception ba0b6bd.
// Deux connexions TCP distinctes peuvent partager la meme allocation ; un
// nonce emis pour la connexion A, presente sur la connexion B (meme machine,
// meme allocation_id, preuve valide), doit etre refuse AVANT toute
// consommation sur A. Le refus ne consomme pas le nonce.
func TestNonceRefuseSurAutreConnexionTCP(t *testing.T) {
	r := NouvelAntiRejeuV3()
	secret := bytes.Repeat([]byte{7}, 32)
	nonce, err := r.EmettreNonce("machine-test", "abc123", "connexion-A")
	if err != nil {
		t.Fatal(err)
	}
	p := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "abc123",
		Nonce: nonce, Ts: time.Now().Unix(),
	}
	ps := SignerPreambuleV3(p, secret)
	// meme machine, meme allocation, AUTRE connexion TCP : refuse
	if err := vérifierSansVerrou(r, secret, ps, "connexion-B"); err != ErrNonceInconnu {
		t.Fatalf("nonce emis pour la connexion A presente sur la connexion B doit etre refuse, reçu %v", err)
	}
	// le refus sur B ne consomme pas le nonce : A peut encore consommer
	if err := vérifierSansVerrou(r, secret, ps, "connexion-A"); err != nil {
		t.Fatalf("consommation par la connexion d emission attendue, reçu %v", err)
	}
	// rejeu ensuite sur A : refuse
	if err := vérifierSansVerrou(r, secret, ps, "connexion-A"); err != ErrRejeu {
		t.Fatalf("usage unique attendu, reçu %v", err)
	}
	// fail-closed : consommation sans identifiant de connexion refusee
	nonce2, err := r.EmettreNonce("machine-test", "abc123", "connexion-C")
	if err != nil {
		t.Fatal(err)
	}
	p2 := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "abc123",
		Nonce: nonce2, Ts: time.Now().Unix(),
	}
	if err := vérifierSansVerrou(r, secret, SignerPreambuleV3(p2, secret), ""); err == nil {
		t.Fatal("consommation sans identifiant de connexion doit etre refusee")
	}
}
