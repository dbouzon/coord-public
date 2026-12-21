package coordrail

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

// Preuve d integration demandee par la reception ac90483 : deux connexions
// TCP REELLES (loopback uniquement) partageant la meme machine et la meme
// allocation ; les identifiants de connexion sont attribues par le serveur
// a l acceptation (jamais negocies avec le client) ; le nonce emis pour la
// connexion A, presente sur la connexion B, doit etre refuse AVANT toute
// consommation sur A. Admission v3 fermee (ActivationV3 = false) : la
// verification passe par le pont de test vérifierSansVerrou, borne aux
// tests du Lot D (le verrou d admission est la premiere ligne de Vérifier).

const délaiIntégrationV3 = 5 * time.Second

// lireTrameV3 : lit une trame CNET (magique + u16 + corps) sur la connexion.
func lireTrameV3(conn net.Conn) ([]byte, error) {
	tête := make([]byte, 6)
	if _, err := io.ReadFull(conn, tête); err != nil {
		return nil, err
	}
	if string(tête[:4]) != "CNET" {
		return nil, fmt.Errorf("magique CNET attendu")
	}
	taille := binary.BigEndian.Uint16(tête[4:6])
	corps := make([]byte, taille)
	if _, err := io.ReadFull(conn, corps); err != nil {
		return nil, err
	}
	return append(tête, corps...), nil
}

// lireNonceV3 : lit le nonce de 8 octets emis par le serveur sur la connexion.
func lireNonceV3(conn net.Conn) (uint64, error) {
	b := make([]byte, 8)
	if _, err := io.ReadFull(conn, b); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(b), nil
}

func TestIntegrationNonceDeuxConnexionsTCPReelles(t *testing.T) {
	r := NouvelAntiRejeuV3()
	secret := bytes.Repeat([]byte{7}, 32)
	srv, err := net.Listen("tcp", "127.0.0.1:0") // loopback uniquement
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	résultats := make(chan error, 8)

	// handler : le serveur attribue un identifiant OPAQUE a l acceptation
	// (compteur d acceptation ; jamais choisi ni transporte par le client),
	// emet le nonce pour CETTE connexion, puis verifie chaque preambule
	// recu SUR cette connexion avec cet identifiant.
	handler := func(conn net.Conn, idConn string) {
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(délaiIntégrationV3))
		nonce, err := r.EmettreNonce("machine-test", "allocation-partagee", idConn)
		if err != nil {
			résultats <- err
			return
		}
		if err := binary.Write(conn, binary.BigEndian, nonce); err != nil {
			résultats <- err
			return
		}
		for {
			trame, err := lireTrameV3(conn)
			if err != nil {
				return // connexion fermee par le client : fin du handler
			}
			ps, err := DécoderPreambuleV3(trame[6:])
			if err != nil {
				résultats <- err
				return
			}
			résultats <- vérifierSansVerrou(r, secret, ps, idConn)
		}
	}

	// connexion A puis connexion B : deux sockets TCP distinctes, meme
	// machine, meme allocation ; identifiants attribues par le serveur.
	clientA, err := net.Dial("tcp", srv.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	connA, err := srv.Accept()
	if err != nil {
		t.Fatal(err)
	}
	go handler(connA, "tcp-A")
	clientB, err := net.Dial("tcp", srv.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	connB, err := srv.Accept()
	if err != nil {
		t.Fatal(err)
	}
	go handler(connB, "tcp-B")
	_ = clientA.SetDeadline(time.Now().Add(délaiIntégrationV3))
	_ = clientB.SetDeadline(time.Now().Add(délaiIntégrationV3))

	nonceA, err := lireNonceV3(clientA)
	if err != nil {
		t.Fatal(err)
	}
	nonceB, err := lireNonceV3(clientB)
	if err != nil {
		t.Fatal(err)
	}

	pA := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "allocation-partagee",
		Nonce: nonceA, Ts: time.Now().Unix(),
	}
	trameA, err := EncoderPreambuleV3(SignerPreambuleV3(pA, secret))
	if err != nil {
		t.Fatal(err)
	}
	pB := PreambuleV3{
		V: 3, Machine: "machine-test", Jeton: secret, Cible: "coord-annuaire@manager",
		Caps: []string{"coord.directory.v1"}, AllocationID: "allocation-partagee",
		Nonce: nonceB, Ts: time.Now().Unix(),
	}
	trameB, err := EncoderPreambuleV3(SignerPreambuleV3(pB, secret))
	if err != nil {
		t.Fatal(err)
	}

	envoyer := func(conn net.Conn, trame []byte) {
		t.Helper()
		if _, err := conn.Write(trame); err != nil {
			t.Fatal(err)
		}
	}
	attendre := func(attendu error, message string) {
		t.Helper()
		select {
		case reçu := <-résultats:
			if reçu != attendu {
				t.Fatalf("%s : attendu %v, reçu %v", message, attendu, reçu)
			}
		case <-time.After(délaiIntégrationV3):
			t.Fatalf("%s : aucun verdict du serveur", message)
		}
	}

	// 1. nonce de A presente sur la connexion B : refuse SANS consommer.
	envoyer(clientB, trameA)
	attendre(ErrNonceInconnu, "nonce de A sur la connexion B doit etre refuse")
	// 2. le meme nonce presente sur sa connexion d emission : accepte.
	envoyer(clientA, trameA)
	attendre(nil, "nonce de A sur la connexion A doit etre accepte")
	// 3. rejeu sur A : refuse.
	envoyer(clientA, trameA)
	attendre(ErrRejeu, "rejeu sur la connexion A doit etre refuse")
	// 4. nonce de B sur sa propre connexion : accepte (l autre connexion
	// reste utilisable malgre le refus anterieur sur B).
	envoyer(clientB, trameB)
	attendre(nil, "nonce de B sur la connexion B doit etre accepte")
	// 5. rejeu croise : nonce B deja consomme presente sur A : refuse.
	envoyer(clientA, trameB)
	attendre(ErrRejeu, "nonce consomme de B presente sur A doit etre refuse")

	clientA.Close()
	clientB.Close()
}
