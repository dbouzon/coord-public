// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Recette §12 : vecteur §3.2, normalisation CRLF, ordre exact des rejets §6,
// id, diffusion, EN_RETARD, ack, persistance du registre, metrics sans id.

const vecteurID = "0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e"

// vecteur : le paquet de reference §3.2.
func vecteur() Paquet {
	return Paquet{
		ID:          vecteurID,
		LangVersion: "0.6",
		Tour:        14,
		Depart:      "ia_critique@atelier-01",
		Arrivee:     "atelier-01",
		Intention:   IntentionVerdict,
		Horodatage:  "2026-12-11T01:00:00Z",
		Payload:     "m1 : INTEGRE - <clair> & précis\n",
	}
}

// busDeTest : tour avec atelier-01 (2 membres), coord, systeme, et 2 jetons.
func busDeTest(t *testing.T, db string) *Bus {
	t.Helper()
	b, err := NouveauBus(Config{DB: db})
	if err != nil {
		t.Fatalf("NouveauBus : %v", err)
	}
	b.InscrireProcess("atelier-01", []string{"ia_critique@atelier-01", "ia_verif@atelier-01"})
	b.InscrireProcess("coord", []string{AdressePilote})
	b.InscrireProcess("systeme", []string{AdresseTour})
	b.EmettreJeton("secret-critique", []string{"ia_critique@atelier-01"}, time.Time{})
	b.EmettreJeton("secret-verif", []string{"ia_verif@atelier-01"}, time.Time{})
	b.EmettreJeton("secret-pilote", []string{AdressePilote}, time.Time{})
	return b
}

// signer calcule l'empreinte et la pose sur le paquet.
func signer(t *testing.T, p Paquet) Paquet {
	t.Helper()
	e, err := EmpreinteJCS(p)
	if err != nil {
		t.Fatalf("EmpreinteJCS : %v", err)
	}
	p.Empreinte = e
	return p
}

// TestVecteur3_2 : l'empreinte de reference, sha256-jcs, recalculee ici.
func TestVecteur3_2(t *testing.T) {
	p := vecteur()
	e, err := EmpreinteJCS(p)
	if err != nil {
		t.Fatalf("EmpreinteJCS : %v", err)
	}
	want := AlgoEmpreinte + ":38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff"
	if e != want {
		t.Fatalf("vecteur §3.2 : %s != %s", e, want)
	}
}

// TestCRLFNormalise : CRLF et LF donnent la meme empreinte (§3.2).
func TestCRLFNormalise(t *testing.T) {
	p := vecteur()
	p.Payload = "m1 : INTEGRE - <clair> & précis\r\n"
	e, err := EmpreinteJCS(p)
	if err != nil {
		t.Fatalf("EmpreinteJCS : %v", err)
	}
	if e != AlgoEmpreinte+":38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff" {
		t.Fatalf("CRLF non normalise : %s", e)
	}
}

// TestOrdreDesRejets : l'ordre exact du §6, arret au premier echec.
func TestOrdreDesRejets(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()

	p := signer(t, vecteur())
	// Le vecteur a tour 14 : on place atelier-01 au tour 14 pour l'accepter.
	for i := 0; i < 14; i++ {
		b.IncrementerTour("atelier-01")
	}

	// 1. Jeton absent -> 401.
	if _, r := b.Deposer(p, "", "0.6"); r == nil || r.Code != CodeEmetteurNonAutorise || r.HTTP != 401 {
		t.Fatalf("jeton absent : %+v", r)
	}
	// 1b. Depart non couvert -> 403.
	if _, r := b.Deposer(p, "secret-verif", "0.6"); r == nil || r.HTTP != 403 {
		t.Fatalf("depart non couvert : %+v", r)
	}
	// 2. Version header inconnue -> VERSION_LANG_INCONNUE.
	if _, r := b.Deposer(p, "secret-critique", "0.5.5"); r == nil || r.Code != CodeVersionLangInconnue {
		t.Fatalf("version inconnue : %+v", r)
	}
	// 3. Concordance paquet/header -> FORMAT_INVALIDE.
	p2 := p
	p2.LangVersion = "0.7"
	if _, r := b.Deposer(p2, "secret-critique", "0.6"); r == nil || r.Code != CodeFormatInvalide {
		t.Fatalf("concordance : %+v", r)
	}
	// 5a. Algo inconnu (sha256:) -> EMPREINTE_ALGO_INCONNU (r4).
	p3 := p
	p3.Empreinte = "sha256:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff"
	if _, r := b.Deposer(p3, "secret-critique", "0.6"); r == nil || r.Code != CodeEmpreinteAlgoInconnu {
		t.Fatalf("algo inconnu : %+v", r)
	}
	// 5b. Empreinte incorrecte -> EMPREINTE_INVALIDE.
	p4 := p
	p4.Empreinte = AlgoEmpreinte + ":0000000000000000000000000000000000000000000000000000000000000000"
	if _, r := b.Deposer(p4, "secret-critique", "0.6"); r == nil || r.Code != CodeEmpreinteInvalide {
		t.Fatalf("empreinte invalide : %+v", r)
	}
	// 4. Forme : id non UUID -> FORMAT_INVALIDE.
	p5 := p
	p5.ID = "pas-un-uuid"
	if _, r := b.Deposer(p5, "secret-critique", "0.6"); r == nil || r.Code != CodeFormatInvalide {
		t.Fatalf("forme id : %+v", r)
	}
	// Intention inconnue.
	p6 := p
	p6.Intention = "PIROUETTE"
	if _, r := b.Deposer(signer(t, p6), "secret-critique", "0.6"); r == nil || r.Code != CodeIntentionInconnue {
		t.Fatalf("intention : %+v", r)
	}
	// 10. Tour futur -> TOUR_INVALIDE.
	p7 := p
	p7.Tour = 15
	if _, r := b.Deposer(signer(t, p7), "secret-critique", "0.6"); r == nil || r.Code != CodeTourInvalide {
		t.Fatalf("tour futur : %+v", r)
	}
	// Adresse inconnue -> ADRESSE_INCONNUE.
	p8 := p
	p8.Arrivee = "ia_verif@atelier-99"
	if _, r := b.Deposer(signer(t, p8), "secret-critique", "0.6"); r == nil || r.Code != CodeAdresseInconnue {
		t.Fatalf("adresse inconnue : %+v", r)
	}

	// Le meme id, rejeté plusieurs fois, reste libre : l'original passe.
	if _, r := b.Deposer(p, "secret-critique", "0.6"); r != nil {
		t.Fatalf("depot valide rejeté : %+v", r)
	}
	// DUPLICATE_ID : meme id, meme empreinte.
	if _, r := b.Deposer(p, "secret-critique", "0.6"); r == nil || r.Code != CodeDuplicateID {
		t.Fatalf("duplicate : %+v", r)
	}
	// ID_CONFLIT : meme id, autre contenu.
	p9 := p
	p9.Payload = "m1 : INTEGRE - <clair> & précis\naltéré\n"
	if _, r := b.Deposer(signer(t, p9), "secret-critique", "0.6"); r == nil || r.Code != CodeIDConflit {
		t.Fatalf("conflit : %+v", r)
	}
}

// TestResoumissionApresRejet : un rejet ne laisse aucune trace negative (§6).
func TestResoumissionApresRejet(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()

	// Tour futur -> TOUR_INVALIDE.
	p := signer(t, vecteur())
	if _, r := b.Deposer(p, "secret-critique", "0.6"); r == nil || r.Code != CodeTourInvalide {
		t.Fatalf("tour futur attendu : %+v", r)
	}
	// Resoumis meme id, tour corrige, nouvelle empreinte : accepté.
	p.Tour = 0
	p = signer(t, p)
	if _, r := b.Deposer(p, "secret-critique", "0.6"); r != nil {
		t.Fatalf("resoumission rejetée : %+v", r)
	}
}

// TestENRetard : statut immediat, sans modification ni relance (r2/r4).
func TestENRetard(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()
	b.IncrementerTour("atelier-01") // tour 1

	p := Paquet{
		ID: "11111111-2222-3333-4444-555555555555", LangVersion: "0.6",
		Tour: 0, Depart: "ia_critique@atelier-01", Arrivee: "ia_verif@atelier-01",
		Intention: IntentionEchecTechnique, Horodatage: "2026-12-11T01:00:00Z",
		Payload: "panne disque",
	}
	statut, r := b.Deposer(signer(t, p), "secret-critique", "0.6")
	if r != nil || statut != StatutEnRetard {
		t.Fatalf("EN_RETARD attendu : statut=%q r=%+v", statut, r)
	}
	// Livre tel quel, avec ce statut, a l'adresse de livraison.
	l, rj := b.Boite("ia_verif@atelier-01", "secret-verif")
	if rj != nil || l.Statut != StatutEnRetard || l.Paquet.ID != p.ID {
		t.Fatalf("boite EN_RETARD : %+v %+v", l, rj)
	}
}

// TestGouvernanceEtDemande : pilote toujours accepté, DEMANDE annuaire ok.
func TestGouvernanceEtDemande(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()

	g := Paquet{
		ID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee", LangVersion: "0.6",
		Tour: 99, Depart: AdressePilote, Arrivee: "ia_critique@atelier-01",
		Intention: IntentionGouvernance, Horodatage: "2026-12-11T01:00:00Z",
		Payload: "decision du pilote",
	}
	b.EmettreJeton("secret-pilote", []string{AdressePilote}, time.Time{})
	if _, r := b.Deposer(signer(t, g), "secret-pilote", "0.6"); r != nil {
		t.Fatalf("gouvernance pilote : %+v", r)
	}
	// GOUVERNANCE d'un non-pilote, tour futur -> TOUR_INVALIDE (seul le pilote gouverne).
	g2 := g
	g2.ID = "aaaaaaaa-bbbb-cccc-dddd-ffffffffffff"
	g2.Depart = "ia_critique@atelier-01"
	g2.Arrivee = "ia_verif@atelier-01"
	if _, r := b.Deposer(signer(t, g2), "secret-critique", "0.6"); r == nil || r.Code != CodeTourInvalide {
		t.Fatalf("gouvernance non pilote : %+v", r)
	}

	d := Paquet{
		ID: "abcdefab-cdef-abcd-efab-cdefabcdefab", LangVersion: "0.6",
		Tour: 0, Depart: "ia_critique@atelier-01", Arrivee: AdresseTour,
		Intention: IntentionDemande, Horodatage: "2026-12-11T01:00:00Z",
		Payload: "ou en est le tour ?",
	}
	if _, r := b.Deposer(signer(t, d), "secret-critique", "0.6"); r != nil {
		t.Fatalf("demande annuaire : %+v", r)
	}
}

// TestDiffusion : limite d'un paquet de diffusion par tour et emetteur (§7).
func TestDiffusion(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()

	p := vecteur()
	p.Tour = 0
	p = signer(t, p)
	if _, r := b.Deposer(p, "secret-critique", "0.6"); r != nil {
		t.Fatalf("diffusion 1 : %+v", r)
	}
	p2 := p
	p2.ID = "fedcba98-7654-3210-fedc-ba9876543210"
	p2.Intention = IntentionInfo
	if _, r := b.Deposer(signer(t, p2), "secret-critique", "0.6"); r == nil || r.Code != CodeDiffusionLimitee || r.HTTP != 429 {
		t.Fatalf("diffusion 2 : %+v", r)
	}
	// Chaque membre non emetteur a recu la copie.
	l, rj := b.Boite("ia_verif@atelier-01", "secret-verif")
	if rj != nil || l.Paquet.ID != p.ID {
		t.Fatalf("livraison diffusion : %+v", l)
	}
}

// TestAck : 403 hors jeton, 404 id jamais livré, ACK idempotent (décision
// pilote #288 : un paquet deja acquitte repond succes, 200, meme si le
// premier retour reseau de l'ACK a ete perdu).
func TestAck(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()

	p := Paquet{
		ID: "12345678-1234-1234-1234-123456789abc", LangVersion: "0.6",
		Tour: 0, Depart: "ia_critique@atelier-01", Arrivee: "ia_verif@atelier-01",
		Intention: IntentionVerdict, Horodatage: "2026-12-11T01:00:00Z",
		Payload: "verdict ok",
	}
	if _, r := b.Deposer(signer(t, p), "secret-critique", "0.6"); r != nil {
		t.Fatalf("depot : %+v", r)
	}
	// Jamais livre a cette adresse : id inconnu -> 404.
	if r := b.Ack("ia_critique@atelier-01", p.ID, "secret-critique"); r == nil || r.Code != CodeAckIdInconnu || r.HTTP != 404 {
		t.Fatalf("ack adresse sans livraison : %+v", r)
	}
	// La livraison est consignee dans la boite durable des le depot : la
	// lecture est repetable et l'ACK est accepte meme avant toute lecture.
	l1, rj := b.Boite("ia_verif@atelier-01", "secret-verif")
	if rj != nil || l1.Paquet.ID != p.ID {
		t.Fatalf("boite : %+v %+v", l1, rj)
	}
	l2, _ := b.Boite("ia_verif@atelier-01", "secret-verif")
	if l2.Paquet.ID != p.ID {
		t.Fatalf("lecture non repetable avant ACK : %+v", l2)
	}
	if r := b.Ack("ia_verif@atelier-01", p.ID, "secret-verif"); r != nil {
		t.Fatalf("ack : %+v", r)
	}
	// ACK idempotent : second ACK -> succes (plus de 409).
	if r := b.Ack("ia_verif@atelier-01", p.ID, "secret-verif"); r != nil {
		t.Fatalf("ack 2 doit etre idempotent (succes) : %+v", r)
	}
	// Apres ACK, la boite ne rend plus le paquet.
	if l, rj := b.Boite("ia_verif@atelier-01", "secret-verif"); rj != nil || l.Paquet.ID != "" {
		t.Fatalf("boite apres ACK doit etre vide : %+v %+v", l, rj)
	}
	// Jeton d'un autre emetteur -> 403.
	if r := b.Ack("ia_verif@atelier-01", p.ID, "secret-critique"); r == nil || r.HTTP != 403 {
		t.Fatalf("ack jeton tiers : %+v", r)
	}
}

// TestBoiteDurable : la boite survit au redemarrage (simule par
// fermeture/reouverture du registre) jusqu'a ACK ; rejoue sans doublon.
func TestBoiteDurable(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	p := Paquet{
		ID: "aaaaaaaa-bbbb-cccc-dddd-eeeeeeee0001", LangVersion: "0.6",
		Tour: 0, Depart: "ia_critique@atelier-01", Arrivee: "ia_verif@atelier-01",
		Intention: IntentionVerdict, Horodatage: "2026-12-11T01:00:00Z",
		Payload: "reponse mission",
	}
	if _, r := b.Deposer(signer(t, p), "secret-critique", "0.6"); r != nil {
		t.Fatalf("depot : %+v", r)
	}
	// "Crash" : fermeture du bus (le registre SQLite ferme).
	if err := b.Fermer(); err != nil {
		t.Fatal(err)
	}
	// Redemarrage sur la meme base : la lecture redevient possible et
	// retourne la meme livraison (repeatable apres crash).
	b2 := busDeTest(t, db)
	defer b2.Fermer()
	l, rj := b2.Boite("ia_verif@atelier-01", "secret-verif")
	if rj != nil || l.Paquet.ID != p.ID {
		t.Fatalf("reprise apres crash : %+v %+v", l, rj)
	}
	// ACK persiste : nouveau "crash" puis relecture -> plus rien.
	if r := b2.Ack("ia_verif@atelier-01", p.ID, "secret-verif"); r != nil {
		t.Fatalf("ack : %+v", r)
	}
	if err := b2.Fermer(); err != nil {
		t.Fatal(err)
	}
	b3 := busDeTest(t, db)
	defer b3.Fermer()
	if l, rj := b3.Boite("ia_verif@atelier-01", "secret-verif"); rj != nil || l.Paquet.ID != "" {
		t.Fatalf("apres ACK persiste, boite vide attendue : %+v %+v", l, rj)
	}
	// ACK repete apres redemarrage -> toujours idempotent.
	if r := b3.Ack("ia_verif@atelier-01", p.ID, "secret-verif"); r != nil {
		t.Fatalf("ack repete apres redemarrage doit reussir : %+v", r)
	}
	// Rejeu du meme paquet (meme id, meme empreinte) : aucun doublon.
	if _, r := b3.Deposer(signer(t, p), "secret-critique", "0.6"); r == nil || r.Code != CodeDuplicateID {
		t.Fatalf("rejeu meme id : DUPLICATE attendu, %+v", r)
	}
}

// TestDestinataireAbsent : membre ABSENTE -> rejet, pas de livraison perdue.
func TestDestinataireAbsent(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()
	for i := 0; i < SilenceSeuilDefaut; i++ {
		b.IncrementerTour("atelier-01") // ia_verif muette -> ABSENTE
	}
	p := Paquet{
		ID: "99999999-9999-9999-9999-999999999999", LangVersion: "0.6",
		Tour: 3, Depart: "ia_critique@atelier-01", Arrivee: "ia_verif@atelier-01",
		Intention: IntentionVerdict, Horodatage: "2026-12-11T01:00:00Z",
		Payload: "pour absent",
	}
	if _, r := b.Deposer(signer(t, p), "secret-critique", "0.6"); r == nil || r.Code != CodeDestinataireAbsent {
		t.Fatalf("absent : %+v", r)
	}
}

// TestRegistrePersiste : le registre survit au redemarrage (§6).
func TestRegistrePersiste(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	p := vecteur()
	p.Tour = 0
	p = signer(t, p)
	if _, r := b.Deposer(p, "secret-critique", "0.6"); r != nil {
		t.Fatalf("depot : %+v", r)
	}
	b.Fermer()

	b2 := busDeTest(t, db)
	defer b2.Fermer()
	if _, r := b2.Deposer(p, "secret-critique", "0.6"); r == nil || r.Code != CodeDuplicateID {
		t.Fatalf("apres redemarrage : %+v", r)
	}
}

// TestMetrics : labels process/tour/code/intention, jamais d'id ni d'adresse.
func TestMetrics(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()
	p := vecteur()
	p.Tour = 0
	p = signer(t, p)
	// Rejet 403 via le serveur : les compteurs de rejets y sont alimentes.
	s := NouveauServeur(b)
	code, corps := POST(s, "/v1/paquets", p, "secret-verif", "0.6")
	if code != 403 || !strings.Contains(corps, CodeEmetteurNonAutorise) {
		t.Fatalf("403 attendu : %d %s", code, corps)
	}
	m := b.Compteurs().MetricsText()
	if !strings.Contains(m, "rejets_total") || !strings.Contains(m, "code="+CodeEmetteurNonAutorise) {
		t.Fatalf("metrics incomplets : %s", m)
	}
	if strings.Contains(m, vecteurID) || strings.Contains(m, "ia_critique") {
		t.Fatalf("metrics exposent un id ou une adresse : %s", m)
	}
}

// TestServeurDepot : 202 sans corps, rejets JSON {"code":...} (§5).
func TestServeurDepot(t *testing.T) {
	db := filepath.Join(t.TempDir(), "reg.db")
	b := busDeTest(t, db)
	defer b.Fermer()
	s := NouveauServeur(b)
	p := vecteur()
	p.Tour = 0
	p = signer(t, p)

	// Jeton absent -> 401 JSON.
	code, corps := POST(s, "/v1/paquets", p, "", "0.6")
	if code != 401 || !strings.Contains(corps, CodeEmetteurNonAutorise) {
		t.Fatalf("401 : %d %s", code, corps)
	}
	// Version header inconnue -> 400 VERSION_LANG_INCONNUE.
	code, corps = POST(s, "/v1/paquets", p, "secret-critique", "0.5.5")
	if code != 400 || !strings.Contains(corps, CodeVersionLangInconnue) {
		t.Fatalf("version : %d %s", code, corps)
	}
	// Depot valide -> 202 sans corps.
	code, corps = POST(s, "/v1/paquets", p, "secret-critique", "0.6")
	if code != 202 || corps != "" {
		t.Fatalf("202 : %d %q", code, corps)
	}
	// Boite : 200 {paquet,statut} ; lecture REPEATABLE jusqu'a ACK (#288).
	code, corps = GET(s, "/v1/boite?adresse=ia_verif@atelier-01", "secret-verif")
	if code != 200 || !strings.Contains(corps, `"statut":"NORMAL"`) {
		t.Fatalf("boite : %d %s", code, corps)
	}
	code, corps = GET(s, "/v1/boite?adresse=ia_verif@atelier-01", "secret-verif")
	if code != 200 || !strings.Contains(corps, p.ID) {
		t.Fatalf("boite : lecture repetable attendue avant ACK : %d %s", code, corps)
	}
	// Boite d'un autre jeton -> 403.
	code, _ = GET(s, "/v1/boite?adresse=ia_verif@atelier-01", "secret-critique")
	if code != 403 {
		t.Fatalf("boite jeton tiers : %d", code)
	}
	// Ack -> 200, puis ACK idempotent -> 200 aussi (#288).
	code, _ = POSTVIDE(s, "/v1/paquets/"+p.ID+"/ack?adresse=ia_verif@atelier-01", "secret-verif")
	if code != 200 {
		t.Fatalf("ack : %d", code)
	}
	code, _ = POSTVIDE(s, "/v1/paquets/"+p.ID+"/ack?adresse=ia_verif@atelier-01", "secret-verif")
	if code != 200 {
		t.Fatalf("ack 2 idempotent : %d", code)
	}
	// Apres ACK, boite vide -> 204.
	code, corps = GET(s, "/v1/boite?adresse=ia_verif@atelier-01", "secret-verif")
	if code != 204 {
		t.Fatalf("boite vide apres ACK : %d %s", code, corps)
	}
	// Metrics : handler separe, sans id ni adresse.
	reqM := httptest.NewRequest("GET", "/metrics", nil)
	recM := httptest.NewRecorder()
	s.MetricsHandler().ServeHTTP(recM, reqM)
	if !strings.Contains(recM.Body.String(), "rejets_total") || strings.Contains(recM.Body.String(), vecteurID) {
		t.Fatalf("metrics : %s", recM.Body.String())
	}
}

// POST : depot JSON signe.
func POST(s *Serveur, chemin string, p Paquet, secret, version string) (int, string) {
	corps, _ := json.Marshal(p)
	req := httptest.NewRequest("POST", chemin, bytes.NewReader(corps))
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	if version != "" {
		req.Header.Set("X-Coord-Lang-Version", version)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// POSTVIDE : POST sans corps (ack).
func POSTVIDE(s *Serveur, chemin, secret string) (int, string) {
	req := httptest.NewRequest("POST", chemin, nil)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// GET : boite.
func GET(s *Serveur, chemin, secret string) (int, string) {
	req := httptest.NewRequest("GET", chemin, nil)
	if secret != "" {
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// TestLang08AdmissionExplicite verifie que 0.8 reste reservee a l'atelier.
func TestLang08AdmissionExplicite(t *testing.T) {
    for _, tc := range []struct {
        nom string
        production bool
        versions map[string]string
        admis bool
    }{
        {"absente", false, nil, false},
        {"draft", false, map[string]string{LangVersion08: "draft"}, true},
        {"production", true, map[string]string{LangVersion08: "draft"}, false},
        {"non_figee", false, map[string]string{LangVersion08: "pending"}, false},
    } {
        t.Run(tc.nom, func(t *testing.T) {
            b, err := NouveauBus(Config{DB: filepath.Join(t.TempDir(), "bus.db"), Production: tc.production, Versions: tc.versions})
            if err != nil { t.Fatal(err) }
            defer b.Fermer()
            if got := b.versionAdmise(LangVersion08) == nil; got != tc.admis {
                t.Fatalf("admission 0.8 = %v, attendu %v", got, tc.admis)
            }
        })
    }
    p := vecteur()
    p.LangVersion = LangVersion08
    if r := p.ValiderForme(); r != nil { t.Fatalf("forme 0.8 : %v", r) }
}
