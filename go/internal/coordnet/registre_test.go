// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func paquetTest(de, vers, corps string) (Paquet, []byte) {
	p := Paquet{
		Version:  Version,
		ID:       "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e10",
		Passage:  "tour1",
		De:       Adresse{NetworkID: "coord", OrganizationID: "org", NodeID: de},
		Vers:     Adresse{NetworkID: "coord", OrganizationID: "org", NodeID: vers},
		Genre:    "tour1",
		Consigne: "critiquer",
		Corps:    corps,
	}
	brut, err := Encoder(p)
	if err != nil {
		panic(err)
	}
	return p, brut
}

func registreTest(t *testing.T) *Registre {
	t.Helper()
	r, err := OuvrirRegistre(filepath.Join(t.TempDir(), "hub.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Fermer() })
	return r
}

// T4 : cycle de vie complet EN_ATTENTE -> PRIS -> ACQUITTE -> TERMINE.
func TestRegistreCycleComplet(t *testing.T) {
	r := registreTest(t)
	if err := r.AjouterNoeud("noeud-a", "jeton-a"); err != nil {
		t.Fatal(err)
	}
	if err := r.AjouterNoeud("noeud-b", "jeton-b"); err != nil {
		t.Fatal(err)
	}
	p, brut := paquetTest("noeud-a", "noeud-b", "corps de test")
	if err := r.DeposerPaquet("noeud-a", p, brut); err != nil {
		t.Fatal(err)
	}
	// Le destinataire seul peut prendre le paquet.
	if _, ok, err := r.ProchainPaquet("noeud-a"); err != nil || ok {
		t.Fatal("le paquet n'est pas adresse a noeud-a")
	}
	got, ok, err := r.ProchainPaquet("noeud-b")
	if err != nil || !ok {
		t.Fatal("paquet EN_ATTENTE attendu pour noeud-b")
	}
	if string(got) != string(brut) {
		t.Fatal("CBOR altere par le registre")
	}
	if etat, _ := r.EtatPaquet(p.ID); etat != EtatPris {
		t.Fatalf("etat attendu PRIS, obtenu %s", etat)
	}
	// Double prise : le paquet n'est plus EN_ATTENTE.
	if _, ok, _ := r.ProchainPaquet("noeud-b"); ok {
		t.Fatal("paquet PRIS ne doit pas etre repris")
	}
	if err := r.AckPaquet("noeud-b", p.ID); err != nil {
		t.Fatal(err)
	}
	if etat, _ := r.EtatPaquet(p.ID); etat != EtatAcquitte {
		t.Fatalf("etat attendu ACQUITTE, obtenu %s", etat)
	}
	// Réponse : TERMINE.
	rep := p
	rep.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e11"
	rep.ReponseA = p.ID
	rep.Genre = "reponse"
	rep.De.NodeID = "noeud-b"
	rep.Corps = "reponse du modele"
	repBrut, err := Encoder(rep)
	if err != nil {
		t.Fatal(err)
	}
	etat, err := r.DeposerReponse("noeud-b", rep, repBrut)
	if err != nil || etat != EtatTermine {
		t.Fatalf("reponse attendu TERMINE, obtenu %s (err=%v)", etat, err)
	}
	// Idempotent : même réponse = OK ; différente = 409.
	if _, err := r.DeposerReponse("noeud-b", rep, repBrut); err != nil {
		t.Fatalf("reponse identique doit etre acceptee (200) : %v", err)
	}
	rep2 := rep
	rep2.Corps = "autre reponse"
	rep2Brut, _ := Encoder(rep2)
	if _, err := r.DeposerReponse("noeud-b", rep2, rep2Brut); err != ErrConflit {
		t.Fatalf("reponse différente doit etre refusee (409), obtenu %v", err)
	}
}

// T4 : PRIS sans accusé sous 30 s redevient EN_ATTENTE (délai court ici).
func TestRegistreRetourEnAttente(t *testing.T) {
	r := registreTest(t)
	r.Delais(50*time.Millisecond, time.Hour)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	r.DeposerPaquet("noeud-a", p, brut)
	if _, ok, _ := r.ProchainPaquet("noeud-b"); !ok {
		t.Fatal("paquet attendu")
	}
	time.Sleep(80 * time.Millisecond)
	if n, err := r.BalayerEcheances(); err != nil || n != 1 {
		t.Fatalf("1 paquet attendu retombe EN_ATTENTE, obtenu %d (err=%v)", n, err)
	}
	if etat, _ := r.EtatPaquet(p.ID); etat != EtatEnAttente {
		t.Fatalf("etat attendu EN_ATTENTE, obtenu %s", etat)
	}
	// Redistribué au prochain poll.
	if _, ok, _ := r.ProchainPaquet("noeud-b"); !ok {
		t.Fatal("paquet retombe EN_ATTENTE doit etre redonne")
	}
}

// T4 : ACQUITTE au-delà du délai de traitement -> ECHEC, passage INCOMPLET.
func TestRegistreEchecApresAccuse(t *testing.T) {
	r := registreTest(t)
	r.Delais(time.Hour, 50*time.Millisecond)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	r.DeposerPaquet("noeud-a", p, brut)
	r.ProchainPaquet("noeud-b")
	r.AckPaquet("noeud-b", p.ID)
	time.Sleep(80 * time.Millisecond)
	if _, err := r.BalayerEcheances(); err != nil {
		t.Fatal(err)
	}
	if etat, _ := r.EtatPaquet(p.ID); etat != EtatEchec {
		t.Fatalf("etat attendu ECHEC, obtenu %s", etat)
	}
}

// T4 : réponse avec Usage.Erreur -> ECHEC (arrêt brutal signalé, sans rappel).
func TestRegistreReponseErreurEchec(t *testing.T) {
	r := registreTest(t)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	r.DeposerPaquet("noeud-a", p, brut)
	r.ProchainPaquet("noeud-b")
	r.AckPaquet("noeud-b", p.ID)
	rep := p
	rep.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e12"
	rep.ReponseA = p.ID
	rep.Genre = "reponse"
	rep.De.NodeID = "noeud-b"
	rep.Usage = &Usage{Erreur: "arrêt brutal avant reponse", Tentatives: 1}
	repBrut, _ := Encoder(rep)
	etat, err := r.DeposerReponse("noeud-b", rep, repBrut)
	if err != nil || etat != EtatEchec {
		t.Fatalf("reponse avec erreur attendu ECHEC, obtenu %s (err=%v)", etat, err)
	}
}

// T3/T6 : auth Bearer, révocation, aucun jeton en clair en base.
func TestRegistreAuthEtRevoquation(t *testing.T) {
	r := registreTest(t)
	r.AjouterNoeud("noeud-a", "jeton-secret-a")
	if _, err := r.Authentifier("mauvais-jeton"); err != ErrNoeudInconnu {
		t.Fatalf("jeton inconnu attendu, obtenu %v", err)
	}
	nom, err := r.Authentifier("jeton-secret-a")
	if err != nil || nom != "noeud-a" {
		t.Fatalf("auth attendue noeud-a, obtenu %s (err=%v)", nom, err)
	}
	// Seule l'empreinte est stockée.
	var stocke string
	if err := r.db.QueryRow("SELECT jeton_sha256 FROM noeud WHERE nom='noeud-a'").Scan(&stocke); err != nil {
		t.Fatal(err)
	}
	if stocke == "jeton-secret-a" || stocke != EmpreinteJeton("jeton-secret-a") {
		t.Fatal("le jeton en clair ne doit jamais etre stocke")
	}
	if err := r.RevoquerNoeud("noeud-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Authentifier("jeton-secret-a"); err != ErrNoeudRevoque {
		t.Fatalf("noeud revoque attendu, obtenu %v", err)
	}
}

// T3 : le hub remplace De par l'identité du jeton et refuse toute différence.
func TestRegistreDeForce(t *testing.T) {
	r := registreTest(t)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	p, brut := paquetTest("noeud-c", "noeud-b", "corps")
	if err := r.DeposerPaquet("noeud-a", p, brut); err != ErrDeInterdit {
		t.Fatalf("De != identite jeton doit etre refuse (403), obtenu %v", err)
	}
}

// T3 : ack d'un paquet qui n'appartient pas au nœud ou état incompatible.
func TestRegistreAckRefus(t *testing.T) {
	r := registreTest(t)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	r.DeposerPaquet("noeud-a", p, brut)
	if err := r.AckPaquet("noeud-b", "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e99"); err != ErrPaquetInconnu {
		t.Fatalf("404 attendu, obtenu %v", err)
	}
	if err := r.AckPaquet("noeud-a", p.ID); err != ErrConflit {
		t.Fatalf("ack par un autre noeud attendu 409, obtenu %v", err)
	}
	if err := r.AckPaquet("noeud-b", p.ID); err != ErrConflit {
		t.Fatalf("ack sans PRIS attendu 409, obtenu %v", err)
	}
}

// T7 : redémarrage du hub = réouverture de la base, aucun paquet perdu.
func TestRegistreReprise(t *testing.T) {
	chemin := filepath.Join(t.TempDir(), "hub.db")
	r, err := OuvrirRegistre(chemin)
	if err != nil {
		t.Fatal(err)
	}
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	if err := r.DeposerPaquet("noeud-a", p, brut); err != nil {
		t.Fatal(err)
	}
	r.Fermer()
	// "Redémarrage" : réouverture du même fichier.
	r2, err := OuvrirRegistre(chemin)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Fermer()
	got, ok, err := r2.ProchainPaquet("noeud-b")
	if err != nil || !ok || string(got) != string(brut) {
		t.Fatal("paquet perdu apres reouverture de la base")
	}
	if nom, err := r2.Authentifier("jeton-b"); err != nil || nom != "noeud-b" {
		t.Fatal("noeuds perdus apres reouverture")
	}
}

// T3/T7 : blocs lisibles seulement si cités par un paquet du nœud.
func TestRegistreBlocs(t *testing.T) {
	r := registreTest(t)
	r.AjouterNoeud("noeud-a", "jeton-a")
	r.AjouterNoeud("noeud-b", "jeton-b")
	sha := strings.Repeat("ab", 32)
	if err := r.DeposerContenu(sha, "contenu du bloc"); err != nil {
		t.Fatal(err)
	}
	p, brut := paquetTest("noeud-a", "noeud-b", "")
	p.Blocs = []RefBloc{{Ref: "bloc-1", SHA256: sha}}
	brut, _ = Encoder(p)
	if err := r.DeposerPaquet("noeud-a", p, brut); err != nil {
		t.Fatal(err)
	}
	if txt, err := r.LireBloc("noeud-b", sha); err != nil || txt != "contenu du bloc" {
		t.Fatalf("bloc cite attendu lisible, obtenu %q (err=%v)", txt, err)
	}
	if _, err := r.LireBloc("noeud-a", sha); err != ErrBlocIntrouvable {
		t.Fatalf("bloc non adresse a noeud-a attendu 404, obtenu %v", err)
	}
	if _, err := r.LireBloc("noeud-b", strings.Repeat("cd", 32)); err != ErrBlocIntrouvable {
		t.Fatalf("bloc inconnu attendu 404, obtenu %v", err)
	}
}
