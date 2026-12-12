// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Harnais de recette Coord Net : deux coordnodes simules sur la meme
// machine (v0.44, recette par defaut) et scenario bout-en-bout multi-noeuds
// v0.41 (sous-commande « v041 ») : hub en loopback (httptest), registre
// SQLite, noeud sortant, cycle EN_ATTENTE -> PRIS -> ACQUITTE -> TERMINE.
// Journal en francais, echec non nul au premier ecart.
package main

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"coordengine/internal/coordlan"
	"coordengine/internal/coordnet"
)

func verifier(ok bool, motif string) {
	if !ok {
		fmt.Println("[ECHEC]", motif)
		os.Exit(1)
	}
	fmt.Println("[OK]", motif)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "v041" {
		recetteV041()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "v042" {
		recetteV042()
		return
	}

	if len(os.Args) > 1 && os.Args[1] == "v042" {
		recetteV042()
		return
	}
	recetteV044()
}

// recetteV041 : bout-en-bout multi-noeuds v0.41, hub en loopback.
func recetteV041() {
	fmt.Println("== Recette COORD Net v0.41 : hub loopback + 2 noeuds (bout-en-bout) ==")
	dir, err := os.MkdirTemp("", "harnais-v041")
	verifier(err == nil, "repertoire temporaire")
	defer os.RemoveAll(dir)

	reg, err := coordnet.OuvrirRegistre(filepath.Join(dir, "hub.db"))
	verifier(err == nil, "registre SQLite ouvert (WAL)")
	defer reg.Fermer()
	verifier(reg.AjouterNoeud("noeud-a", "jeton-a") == nil, "noeud-a enregistre (empreinte SHA-256 seule en base)")
	verifier(reg.AjouterNoeud("noeud-b", "jeton-b") == nil, "noeud-b enregistre")

	hub := coordnet.NouveauHub(reg, 300*time.Millisecond)
	srv := httptest.NewServer(hub.Handler()) // loopback uniquement
	defer srv.Close()

	var appels int32
	modele := func(ctx context.Context, p coordnet.Paquet) (coordnet.Paquet, error) {
		atomic.AddInt32(&appels, 1)
		rep := p
		rep.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e50"
		rep.ReponseA = p.ID
		rep.Genre = "reponse"
		rep.Corps = "reponse factice du modele"
		return rep, nil
	}
	noeudB, err := coordnet.OuvrirNoeud("noeud-b", "jeton-b", srv.URL, filepath.Join(dir, "noeud-b.db"), modele)
	verifier(err == nil, "noeud-b ouvert (client sortant, aucun port)")
	defer noeudB.Fermer()

	// La coordinatrice (noeud-a) depose un paquet vers noeud-b.
	p := coordnet.Paquet{
		Version:  coordnet.Version,
		ID:       "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e0f",
		Passage:  "tour1",
		De:       coordnet.Adresse{NetworkID: "coord", OrganizationID: "org", NodeID: "noeud-a"},
		Vers:     coordnet.Adresse{NetworkID: "coord", OrganizationID: "org", NodeID: "noeud-b"},
		Genre:    "tour1",
		Consigne: "critiquer le paquet de test",
		Corps:    string(bytes.Repeat([]byte("x"), 700)),
	}
	brut, err := coordnet.Encoder(p)
	verifier(err == nil, "paquet encode en CBOR (MTU respectee)")
	verifier(reg.DeposerPaquet("noeud-a", p, brut) == nil, "paquet depose EN_ATTENTE vers noeud-b")

	// noeud-b traite le paquet de bout en bout.
	ctx := context.Background()
	fait, err := noeudB.TraiterUn(ctx)
	verifier(err == nil && fait, "noeud-b : poll + ack + appel + depot reponse")
	etat, _ := reg.EtatPaquet(p.ID)
	verifier(etat == coordnet.EtatTermine, "paquet TERMINE cote hub")
	verifier(atomic.LoadInt32(&appels) == 1, "modele appele exactement 1 fois")

	// Panne : PRIS sans accusé -> retombe EN_ATTENTE puis redonne (T4).
	reg.Delais(50*time.Millisecond, time.Hour)
	p2 := p
	p2.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e51"
	brut2, _ := coordnet.Encoder(p2)
	verifier(reg.DeposerPaquet("noeud-a", p2, brut2) == nil, "second paquet depose")
	_, ok, _ := reg.ProchainPaquet("noeud-b")
	verifier(ok, "second paquet PRIS par noeud-b")
	time.Sleep(80 * time.Millisecond)
	n, _ := reg.BalayerEcheances()
	verifier(n == 1, "PRIS sans accusé sous 30 s -> retombe EN_ATTENTE")
	_, ok, _ = reg.ProchainPaquet("noeud-b")
	verifier(ok, "paquet redonne au poll suivant (redistribution)")

	fmt.Println("== RECETTE COORD NET v0.41 (bout-en-bout, hub loopback) : CONFORME ==")
}

func recetteV044() {
	fmt.Println("== Recette Coord Net v0.44 : deux coordnodes sur la meme machine ==")

	// Coordnode A (emetteur) et B (recepteur) : chacun sa table locale.
	grace := 24 * time.Hour
	tblA := coordnet.NouvelleTable(grace)
	tblB := coordnet.NouvelleTable(grace)
	uidA := "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e01"
	uidB := "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e02"
	octA, err := tblA.Enregistrer(uidA)
	verifier(err == nil, fmt.Sprintf("coordnode A : agent %s enregistre, octet local 0x%02X", uidA, octA))
	// Simulation une machine = un registre local partage : les deux agents
	// de A et B y occupent des octets distincts.
	octB, err := tblA.Enregistrer(uidB)
	verifier(err == nil, fmt.Sprintf("coordnode B : agent %s enregistre, octet local 0x%02X", uidB, octB))

	// Capacites : A et B annoncent le bit 5 TRANSIT ; un troisieme noeud
	// C ne l'annonce pas (retrocompatibilite B-4).
	err = coordlan.RegisterNode(coordlan.NodeProfile{ID: octA, Classe: coordlan.ClasseOrdre, Caps: []string{"cbor", "transit"}})
	verifier(err == nil, "registre : noeud A declare (cbor+transit)")
	err = coordlan.RegisterNode(coordlan.NodeProfile{ID: octB, Classe: coordlan.ClasseControle, Caps: []string{"cbor", "transit"}})
	verifier(err == nil, "registre : noeud B declare (cbor+transit)")
	if _, err := tblB.Enregistrer(uidB); err != nil {
		fmt.Println("[ECHEC] enregistrement local B :", err)
		os.Exit(1)
	}
	capsAB, err := coordlan.HandshakeNodes(octA, octB)
	verifier(err == nil && capsAB.Retenues&coordlan.CapTransit != 0,
		fmt.Sprintf("handshake A-B : masque retenu %08b, TRANSIT negocie", capsAB.Retenues))

	// Paquet Net reel : tour1 de A vers B, corps 700 octets.
	p := coordnet.Paquet{
		Version:  coordnet.Version,
		ID:       "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e0f",
		Passage:  "tour1",
		De:       coordnet.Adresse{NetworkID: "coord", OrganizationID: "org-a", NodeID: "coordnode-a"},
		Vers:     coordnet.Adresse{NetworkID: "coord", OrganizationID: "org-b", NodeID: "coordnode-b"},
		Genre:    "tour1",
		Consigne: "critiquer le paquet de test",
		Corps:    string(bytes.Repeat([]byte("x"), 700)),
	}
	verifier(p.Valider() == nil, "paquet Net valide (UUID v7, adresses canoniques, genre tour1)")

	// Emission : A enveloppe le paquet dans une trame TRANSIT vers B.
	tr, err := coordnet.Envelopper(p, octA, octB)
	verifier(err == nil, "paquet enveloppe en trame TRANSIT (charge CBOR)")
	brut, err := coordlan.Encoder(tr)
	verifier(err == nil, fmt.Sprintf("trame encodee par le rail local : %d octets", len(brut)))

	// Traversee du rail (simulee ici : les deux coordnodes sont sur la
	// meme machine, le rail est le canal).
	dec, err := coordlan.Decoder(brut)
	verifier(err == nil && coordlan.EstTransit(dec.Classe, dec.Op), "trame recue et identifiee TRANSIT par B")

	// Reception : B ne JAMAIS ouvrir la charge conversationnellement :
	// il decharge le paquet Net et le remet au module routage.
	q, err := coordnet.Decharger(dec)
	if err != nil {
		fmt.Println("[ECHEC] Decharger :", err)
		os.Exit(1)
	}
	verifier(q.ID == p.ID && q.Corps == p.Corps && q.Vers.NodeID == p.Vers.NodeID,
		"paquet Net decharge cote B : intact, non interprete par la couche locale")
	verifier(q.Vers.NodeID == "coordnode-b", "paquet bien adresse au coordnode B (champ Vers)")
	octRecu, err := tblB.Resoudre(uidB)
	verifier(err == nil,
		fmt.Sprintf("remise a l agent local : %s -> octet 0x%02X (destination finale)", uidB, octRecu))

	// Fail-closed : destinataire non resolu -> rejet, jamais au mieux.
	_, err = tblB.Resoudre("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e99")
	verifier(err != nil, "rejet : destinataire inconnu de la table B")

	// Fail-closed : noeud non capable (sans bit 5) -> jamais de TRANSIT.
	err = coordlan.RegisterNode(coordlan.NodeProfile{ID: 0x03, Classe: coordlan.ClasseResultat, Caps: []string{"cbor"}})
	verifier(err == nil, "registre : noeud C declare (cbor seul, non TRANSIT)")
	capsAC, err := coordlan.HandshakeNodes(octA, 0x03)
	verifier(err == nil && capsAC.Retenues&coordlan.CapTransit == 0,
		fmt.Sprintf("handshake A-C : masque retenu %08b, bit 5 absent, emission TRANSIT interdite", capsAC.Retenues))

	// Comptabilite (A-T5.7) : une trame cote rail, un paquet cote Net.
	fmt.Printf("== Bilan : trame TRANSIT emise = 1 ; paquet Net livre = 1 ; compteurs de rejet : F1=%d F2=%d DST=%d CRC=%d CBOR=%d ==\n",
		coordlan.RejetsTransit.F1.Load(), coordlan.RejetsTransit.F2.Load(),
		coordlan.RejetsTransit.DST.Load(), coordlan.RejetsTransit.CRC.Load(),
		coordlan.RejetsTransit.CBOR.Load())

	fmt.Println("== RECETTE COORD NET v0.44 (2 coordnodes, 1 machine) : CONFORME ==")
}

// recetteV042 : pont Lang <-> Net, deux instances (M-COORD-NET-03).
// Instance A (coord-a) emet un paquet du bus local, le pont le resout
// via l'annuaire et le depose sur le hub ; l'instance B (coord-b) le
// recoit, le redepose sur son bus local (DepotLocal), construit la
// reponse locale et la renvoie a travers le pont (SortieLocale).
func recetteV042() {
	fmt.Println("== Recette COORD Net v0.42 : pont Lang <-> Net, 2 instances ==")
	dir, err := os.MkdirTemp("", "harnais-v042")
	verifier(err == nil, "repertoire temporaire")
	defer os.RemoveAll(dir)

	reg, err := coordnet.OuvrirRegistre(filepath.Join(dir, "hub.db"))
	verifier(err == nil, "registre SQLite ouvert (WAL)")
	defer reg.Fermer()
	verifier(reg.AjouterNoeud("coord-a", "jeton-a") == nil, "instance A enregistree")
	verifier(reg.AjouterNoeud("coord-b", "jeton-b") == nil, "instance B enregistree")
	hub := coordnet.NouveauHub(reg, 300*time.Millisecond)
	srv := httptest.NewServer(hub.Handler())
	defer srv.Close()

	// Annuaire : resolution role@process <-> adresse canonique.
	ann := coordnet.NouvelAnnuaire()
	verifier(ann.Enregistrer("ia_redactrice@atelier-01", coordnet.Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"}) == nil, "annuaire : ia_redactrice@atelier-01 -> coord-a")
	verifier(ann.Enregistrer("ia_critique@atelier-01", coordnet.Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b", ServiceID: "ia_critique@atelier-01"}) == nil, "annuaire : ia_critique@atelier-01 -> coord-b")

	// Instance A : paquet local -> paquet Net (sortie du noeud).
	h := time.Now().UTC().Format(time.RFC3339)
	charge := "ia_redactrice : INTEGRE - essai v042" + "\n" + "\nProse libre de l essai."
	loc, err := coordnet.NouveauPaquetLocal("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d6e01", "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", coordnet.IntentionContribution, charge, h)
	verifier(err == nil, "paquet local construit (empreinte canonique)")
	emisA, err := coordnet.SortieLocale(loc, ann, coordnet.Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-a", ServiceID: "ia_redactrice@atelier-01"}, "tour1", "")
	verifier(err == nil, "sortie locale : resolu vers coord-b (ServiceID=role@process)")
	verifier(emisA.Vers.NodeID == "coord-b", "routage inter-instances vers B")
	brut, err := coordnet.Encoder(emisA)
	verifier(err == nil, "paquet Net encode (CBOR, MTU respectee)")
	verifier(reg.DeposerPaquet("coord-a", emisA, brut) == nil, "depose EN_ATTENTE vers coord-b")

	// Securite : GOUVERNANCE IA -> IA refusee (SEC-01).
	_, err = coordnet.NouveauPaquetLocal("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d6e02", "tour-1", "ia_redactrice@atelier-01", "ia_critique@atelier-01", coordnet.IntentionGouvernance, "activation", h)
	verifier(err == coordnet.ErrGouvernanceInterdit, "GOUVERNANCE inter-IA refusee (fail-closed)")

	// Instance B : noeud sortant, modele traversant le pont dans les deux sens.
	var appels int32
	modele := func(ctx context.Context, p coordnet.Paquet) (coordnet.Paquet, error) {
		atomic.AddInt32(&appels, 1)
		arrive, err := coordnet.DepotLocal(p, coordnet.IntentionContribution, h)
		if err != nil {
			return coordnet.Paquet{}, err
		}
		if arrive.Depart != "ia_redactrice@atelier-01" || arrive.Arrivee != "ia_critique@atelier-01" || arrive.Payload != charge {
			return coordnet.Paquet{}, fmt.Errorf("depot local incoherent")
		}
		if arrive.Empreinte != coordnet.EmpreinteLocale(arrive.ID, arrive.Tour, arrive.Depart, arrive.Arrivee, arrive.Intention, arrive.Payload) {
			return coordnet.Paquet{}, fmt.Errorf("empreinte locale incoherente")
		}
		repLoc, err := coordnet.NouveauPaquetLocal("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d6e03", "tour-1", "ia_critique@atelier-01", "ia_redactrice@atelier-01", coordnet.IntentionVerdict, "ia_critique : REJETE - essai v042", h)
		if err != nil {
			return coordnet.Paquet{}, err
		}
		return coordnet.SortieLocale(repLoc, ann, coordnet.Adresse{NetworkID: "coord", OrganizationID: "anhydra", NodeID: "coord-b", ServiceID: "ia_critique@atelier-01"}, "reponse", arrive.ID)
	}
	noeudB, err := coordnet.OuvrirNoeud("coord-b", "jeton-b", srv.URL, filepath.Join(dir, "coord-b.db"), modele)
	verifier(err == nil, "instance B ouverte (client sortant, aucun port)")
	defer noeudB.Fermer()

	ctx := context.Background()
	fait, err := noeudB.TraiterUn(ctx)
	verifier(err == nil && fait, "instance B : poll + ack + pont + reponse")
	etat, _ := reg.EtatPaquet(emisA.ID)
	verifier(etat == coordnet.EtatTermine, "paquet TERMINE cote hub")
	verifier(atomic.LoadInt32(&appels) == 1, "modele appele exactement 1 fois")
	fmt.Println("== RECETTE COORD NET v0.42 (pont Lang <-> Net, 2 instances) : CONFORME ==")
}
