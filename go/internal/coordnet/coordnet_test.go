package coordnet

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
	"time"

	"coordengine/internal/coordlan"
)

func paquetValide() Paquet {
	return Paquet{
		Version:  Version,
		ID:       "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e6f",
		Passage:  "tour1",
		De:       Adresse{NetworkID: "net-a", OrganizationID: "org-1", NodeID: "noeud-x"},
		Vers:     Adresse{NetworkID: "net-a", OrganizationID: "org-2", NodeID: "noeud-y"},
		Genre:    "tour1",
		Consigne: "critiquer la spec",
		Corps:    strings.Repeat("x", 700),
	}
}

// A-T2 : round-trip Encoder/Decoder, charge utile intacte.
func TestPaquetRoundTrip(t *testing.T) {
	p := paquetValide()
	brut, err := Encoder(p)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Decoder(brut)
	if err != nil {
		t.Fatal(err)
	}
	if q.ID != p.ID || q.Genre != p.Genre || q.Vers.NodeID != p.Vers.NodeID || q.Corps != p.Corps {
		t.Fatal("paquet altere en round-trip")
	}
	if !bytes.Equal(brut, func() []byte { b, _ := Encoder(q); return b }()) {
		t.Fatal("reencodage non deterministe")
	}
}

// A-T1 : MTU fail-closed, pas de fragmentation implicite.
func TestPaquetMTURefus(t *testing.T) {
	p := paquetValide()
	p.Corps = strings.Repeat("y", 70000)
	if _, err := Encoder(p); err == nil {
		t.Fatal("paquet > MTU doit etre refuse")
	}
}

// A-T2 : UUID v7 obligatoire, genre connu, fail-closed.
func TestPaquetRejets(t *testing.T) {
	cas := map[string]func(p *Paquet){
		"version":   func(p *Paquet) { p.Version = 43 },
		"id":        func(p *Paquet) { p.ID = "pas-un-uuid" },
		"id-v4":     func(p *Paquet) { p.ID = "9c85872d-4a3a-4a29-87f4-b8c8c6ce0f44" },
		"genre":     func(p *Paquet) { p.Genre = "inconnu" },
		"de-vide":   func(p *Paquet) { p.De.NodeID = "" },
		"vers-vide": func(p *Paquet) { p.Vers.OrganizationID = "" },
	}
	for nom, muter := range cas {
		p := paquetValide()
		muter(&p)
		if _, err := Encoder(p); err == nil {
			t.Fatalf("paquet invalide (%s) doit etre refuse", nom)
		}
	}
}

// Decoder : CBOR invalide rejete sans panic.
func TestDecoderCBORInvalide(t *testing.T) {
	for _, brut := range [][]byte{{0xFF}, {0xC0, 0x01, 0x02}, bytes.Repeat([]byte{0xA5}, 32)} {
		if _, err := Decoder(brut); err == nil {
			t.Fatal("CBOR invalide doit etre rejete")
		}
	}
}

// A-T3 : table de resolution statique, 255 max, grace, rejet explicite.
func TestTableResolution(t *testing.T) {
	tbl := NouvelleTable(24 * time.Hour)
	// 255 unicast max, 256e refuse.
	for i := 0; i < 255; i++ {
		id := "018f6a1e-9c3b-7a2d-8e4f-" + fmt.Sprintf("%012x", i)
		if _, err := tbl.Enregistrer(id); err != nil {
			t.Fatalf("enregistrement %d refuse : %v", i, err)
		}
	}
	// 0xFF n'est jamais attribue : le premier octet libre apres 255 est... aucun.
	if _, err := tbl.Enregistrer("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e6a"); err == nil {
		t.Fatal("256e agent doit etre refuse (saturation)")
	}
	// Double enregistrement refuse.
	if _, err := tbl.Enregistrer("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e6a"); err == nil {
		t.Fatal("agent deja enregistre doit etre refuse")
	}
	// Resolution inconnue : rejet explicite, jamais au mieux.
	if _, err := tbl.Resoudre("018f6a1e-9c3b-7a2d-8e4f-0000000000ff"); err == nil {
		t.Fatal("destinataire inconnu doit etre rejete")
	}
	// Octet 0 en premier, 0xFF jamais attribue.
	o, err := tbl.Resoudre("018f6a1e-9c3b-7a2d-8e4f-" + fmt.Sprintf("%012x", 0))
	if err != nil {
		t.Fatalf("octet 0 attendu : %v", err)
	}
	_ = o
}

// A-T3.4 : delai de grace avant reutilisation d'octet.
func TestTableGrace(t *testing.T) {
	tbl := NouvelleTable(50 * time.Millisecond)
	uid := "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e6f"
	o1, err := tbl.Enregistrer(uid)
	if err != nil {
		t.Fatal(err)
	}
	if err := tbl.Revoquer(uid); err != nil {
		t.Fatal(err)
	}
	// Pendant le delai de grace : l'octet n'est pas reattribuable.
	o2, err := tbl.Enregistrer("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e70")
	if err != nil {
		t.Fatal(err)
	}
	if o2 == o1 {
		t.Fatal("octet reattribue pendant le delai de grace")
	}
	// Apres le delai : le premier octet redevient le plus bas libre.
	time.Sleep(60 * time.Millisecond)
	o3, err := tbl.Enregistrer("018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e71")
	if err != nil {
		t.Fatal(err)
	}
	if o3 != o1 {
		t.Fatalf("apres grace, octet %d attendu, obtenu %d", o1, o3)
	}
}

// T0.1 + B : round-trip complet paquet -> trame TRANSIT -> paquet,
// via le codec coordlan (l'inversion de l'empilement).
func TestTransitRoundTripComplet(t *testing.T) {
	p := paquetValide()
	tr, err := Envelopper(p, 0x01, 0x02)
	if err != nil {
		t.Fatal(err)
	}
	if !coordlan.EstTransit(tr.Classe, tr.Op) {
		t.Fatal("la trame doit etre TRANSIT")
	}
	if tr.Flags&coordlan.FlagExtension == 0 {
		t.Fatal("la trame TRANSIT doit etre etendue (F1=1)")
	}
	brut, err := coordlan.Encoder(tr)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := coordlan.Decoder(brut)
	if err != nil {
		t.Fatal(err)
	}
	q, err := Decharger(dec)
	if err != nil {
		t.Fatal(err)
	}
	if q.ID != p.ID || q.Corps != p.Corps {
		t.Fatal("paquet Net alter a la traverse du rail local")
	}
}

// B-3.1 : trame non TRANSIT refusee, CBOR invalide -> compteur coordlan.
func TestDechargerRejets(t *testing.T) {
	if _, err := Decharger(coordlan.Trame{Classe: coordlan.ClasseControle, Op: coordlan.OpPing}); err == nil {
		t.Fatal("trame non TRANSIT doit etre refusee")
	}
	avant := coordlan.RejetsTransit.CBOR.Load()
	bidon := coordlan.Trame{Classe: coordlan.ClasseControle, Op: coordlan.OpTransit, Flags: coordlan.FlagExtension, Charge: []byte{0xFF, 0x00}}
	if _, err := Decharger(bidon); err == nil {
		t.Fatal("CBOR invalide doit etre rejete")
	}
	if coordlan.RejetsTransit.CBOR.Load() != avant+1 {
		t.Fatal("compteur TransitRejectedCBOR non incremente")
	}
}

// B-3.2 : jamais de TRANSIT vers 0xFF (le codec coordlan fait barriere).
func TestTransitVersDiffusionRefuse(t *testing.T) {
	p := paquetValide()
	tr, err := Envelopper(p, 0x01, 0x02)
	if err != nil {
		t.Fatal(err)
	}
	tr.Dst = 0xFF
	if _, err := coordlan.Encoder(tr); err == nil {
		t.Fatal("TRANSIT vers 0xFF doit etre refuse par coordlan")
	}
}
