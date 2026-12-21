// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"coordengine/internal/coordlang"
)

// ---------- factices ----------

// transportFactice : transport injecté (recette 16), scénario scripté.
type transportFactice struct {
	mu       sync.Mutex
	appels   int
	depots   [][]byte
	scenario func(appel int) (*ErreurRejet, error)
}

func (t *transportFactice) Deposer(ctx context.Context, octets []byte) (*ErreurRejet, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.appels++
	t.depots = append(t.depots, append([]byte(nil), octets...))
	if t.scenario != nil {
		return t.scenario(t.appels)
	}
	return nil, nil
}
func (t *transportFactice) Boite(ctx context.Context, adresse string) (*coordlang.Livre, *ErreurRejet, error) {
	return nil, nil, nil
}
func (t *transportFactice) Ack(ctx context.Context, id, adresse string) (int, *ErreurRejet, error) {
	return 200, nil, nil
}
func (t *transportFactice) Revalider() error { return nil }
func (t *transportFactice) nbAppels() int    { t.mu.Lock(); defer t.mu.Unlock(); return t.appels }

// horlogeFactice : tics immédiats, aucun sommeil réel (recette 16).
type horlogeFactice struct{ maintenant time.Time }

func (h horlogeFactice) Maintenant() time.Time { return h.maintenant }
func (h horlogeFactice) Ticker(d time.Duration) Ticker {
	ch := make(chan time.Time, 1)
	ch <- h.maintenant.Add(d)
	return tickFactice{c: ch}
}

type tickFactice struct{ c chan time.Time }

func (t tickFactice) C() <-chan time.Time { return t.c }
func (t tickFactice) Stop()               {}

type aleatoireFige struct{ v float64 }

func (a aleatoireFige) Float64() float64 { return a.v }

type jetonFactice struct{ v string }

func (j jetonFactice) Jeton() (string, error) { return j.v, nil }

func configTest(t *testing.T, tr Transport) Config {
	t.Helper()
	return Config{
		Adresse:   "test@atelier",
		BusURL:    "http://127.0.0.1:8787",
		Journal:   filepath.Join(t.TempDir(), "journal.jsonl"),
		Jeton:     jetonFactice{v: "SECRET-JETON-123"},
		Horloge:   horlogeFactice{maintenant: time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)},
		Aleatoire: aleatoireFige{v: 0.5},
		Transport: tr,
		// L'annuaire live 5.7 (actif par défaut) a ses tests dédiés
		// (annuaire_test.go, recette 17) ; désactivé ici pour ne pas
		// polluer les dépôts observés.
		Annuaire: ConfigAnnuaire{Desactive: true},
	}
}

func decoderDepot(t *testing.T, octets []byte) coordlang.Paquet {
	t.Helper()
	var p coordlang.Paquet
	if err := json.Unmarshal(octets, &p); err != nil {
		t.Fatalf("dépôt non décodable : %v", err)
	}
	return p
}

// ---------- auto-test (recette 1) ----------

func TestAutoTestVecteurConforme(t *testing.T) {
	if err := autoTestVecteur(); err != nil {
		t.Fatalf("auto-test §5.1 : %v", err)
	}
}

// ---------- verrou d'instance (recette 6) ----------

func TestVerrouOccupePuisLiberation(t *testing.T) {
	skipSiWindows(t)
	dir := t.TempDir()
	chemin := filepath.Join(dir, "j.jsonl")
	v1, err := acquerirVerrou(chemin, "a@p", "http://127.0.0.1:1")
	if err != nil {
		t.Fatalf("acquisition 1 : %v", err)
	}
	if _, err := acquerirVerrou(chemin, "a@p", "http://127.0.0.1:1"); !errors.Is(err, ErrVerrouOccupe) {
		t.Fatalf("acquisition 2 : err=%v, want ErrVerrouOccupe", err)
	}
	v1.liberer()
	v2, err := acquerirVerrou(chemin, "a@p", "http://127.0.0.1:1")
	if err != nil {
		t.Fatalf("acquisition après libération : %v", err)
	}
	v2.liberer()
}

// ---------- journal (recettes 5, 8) ----------

func TestJournalEtatsEtRelecture(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "j.jsonl")
	h := horlogeFactice{maintenant: time.Unix(1000, 0)}
	a := nouvellesAlertes(h)
	j, err := ouvrirJournal(chemin, h, a, 24*time.Hour, 10000)
	if err != nil {
		t.Fatalf("ouvrir : %v", err)
	}
	if err := j.reserver("id-1", nil); err != nil {
		t.Fatalf("réserver : %v", err)
	}
	e := j.lire("id-1")
	if e == nil || e.Etat != EtatReserve || e.Tentatives != 1 {
		t.Fatalf("entrée RESERVE incorrecte : %+v", e)
	}
	e.Etat = EtatExecute
	e.ReponsePending = []byte(`{"paquet":true}`)
	if err := j.transition(e); err != nil {
		t.Fatalf("transition EXECUTE : %v", err)
	}
	e.Etat = EtatAcquitte
	e.ReponsePending = nil
	if err := j.transition(e); err != nil {
		t.Fatalf("transition ACQUITTE : %v", err)
	}
	j.fermer()
	// Relecture : le dernier état de id-1 doit être ACQUITTE.
	j2, err := ouvrirJournal(chemin, h, a, 24*time.Hour, 10000)
	if err != nil {
		t.Fatalf("relecture : %v", err)
	}
	defer j2.fermer()
	if e := j2.lire("id-1"); e == nil || e.Etat != EtatAcquitte {
		t.Fatalf("relecture : %+v", e)
	}
}

func TestJournalDerniereLigneTronqueeToleree(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "j.jsonl")
	ligne := `{"schema_version":1,"id":"x","etat":"ACQUITTE","tentatives":1,"created_at":123}` + "\n"
	os.WriteFile(chemin, []byte(ligne+`{"schema_version":1,"id":"y","etat":"ACQ`), 0o600)
	h := horlogeFactice{}
	if _, err := ouvrirJournal(chemin, h, nouvellesAlertes(h), 24*time.Hour, 10000); err != nil {
		t.Fatalf("dernière ligne tronquée doit être tolérée (§5.3) : %v", err)
	}
}

func TestJournalInvalideMilieuDeFichier(t *testing.T) {
	dir := t.TempDir()
	chemin := filepath.Join(dir, "j.jsonl")
	ligne := `{"schema_version":1,"id":"x","etat":"ACQUITTE","tentatives":1,"created_at":123}` + "\n"
	os.WriteFile(chemin, []byte(ligne+"{garbage}\n"+ligne), 0o600)
	h := horlogeFactice{}
	_, err := ouvrirJournal(chemin, h, nouvellesAlertes(h), 24*time.Hour, 10000)
	if !errors.Is(err, ErrJournalInvalide) {
		t.Fatalf("garbage en milieu de fichier : err=%v, want JOURNAL_INVALIDE", err)
	}
}

// ---------- client (recettes 2, 8b, 12) ----------

func TestNouveauClientDeposerOK(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	c, err := NouveauClient(configTest(t, tr))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	defer c.Close()
	p, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "atelier-01", "hello")
	if err != nil {
		t.Fatalf("Deposer : %v", err)
	}
	recu := decoderDepot(t, tr.depots[0])
	if recu.Depart != "test@atelier" || recu.Arrivee != "atelier-01" ||
		recu.LangVersion != "0.7" || recu.Intention != "CONTRIBUTION" || recu.Tour != 14 {
		t.Fatalf("paquet émis incorrect : %+v", recu)
	}
	if recu.Empreinte == "" || recu.ID != p.ID {
		t.Fatalf("empreinte/id manquants : %+v", recu)
	}
	// L'empreinte du paquet émis doit se vérifier (champ pour champ).
	if rejet := (&recu).VerifierEmpreinte(); rejet != nil {
		t.Fatalf("empreinte auto-référentielle invalide : %v", rejet)
	}
}

func TestNouveauClientVerrouOccupe(t *testing.T) {
	skipSiWindows(t)
	cfg := configTest(t, &transportFactice{})
	c1, err := NouveauClient(cfg)
	if err != nil {
		t.Fatalf("client 1 : %v", err)
	}
	defer c1.Close()
	cfg2 := cfg
	cfg2.Transport = &transportFactice{} // même journal = même verrou
	if _, err := NouveauClient(cfg2); !errors.Is(err, ErrVerrouOccupe) {
		t.Fatalf("client 2 : err=%v, want VERROU_OCCUPE", err)
	}
}

func TestDeposerRefusLocalSansReseau(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	ctx := context.Background()
	cas := []struct {
		nom       string
		tour      string
		intention string
		arr       string
		pl        string
		want      string
	}{
		{nom: "tour vide", tour: "", intention: "CONTRIBUTION", arr: "atelier-01", pl: "p", want: coordlang.CodeFormatInvalide},
		{nom: "tour non entier", tour: "abc", intention: "CONTRIBUTION", arr: "atelier-01", pl: "p", want: coordlang.CodeFormatInvalide},
		{nom: "intention vide", tour: "14", intention: "", arr: "atelier-01", pl: "p", want: coordlang.CodeFormatInvalide},
		{nom: "arrivee vide", tour: "14", intention: "CONTRIBUTION", arr: "", pl: "p", want: coordlang.CodeFormatInvalide},
		{nom: "payload trop gros", tour: "14", intention: "CONTRIBUTION", arr: "atelier-01", pl: "gros", want: coordlang.CodePayloadTropGros},
	}
	for _, c_ := range cas {
		payload := c_.pl
		if c_.nom == "payload trop gros" {
			payload = strings.Repeat("a", coordlang.TailleMaxPaquet+1)
		}
		_, err := c.Deposer(ctx, c_.tour, c_.intention, c_.arr, payload)
		var rejet *ErreurRejet
		if !errors.As(err, &rejet) || rejet.Code != c_.want {
			t.Fatalf("%s : err=%v, want rejet %s sans réseau", c_.nom, err, c_.want)
		}
	}
	if tr.nbAppels() != 0 {
		t.Fatalf("refus locaux : %d appels réseau, want 0", tr.nbAppels())
	}
}

func TestDeposerRetentesOctetsIdentiques(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	tr.scenario = func(appel int) (*ErreurRejet, error) {
		if appel == 1 {
			return nil, errors.New("transport interrompu") // incertain
		}
		return nil, nil // 202
	}
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	if _, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "atelier-01", "p"); err != nil {
		t.Fatalf("Deposer avec retente : %v", err)
	}
	if tr.nbAppels() != 2 {
		t.Fatalf("appels = %d, want 2", tr.nbAppels())
	}
	if string(tr.depots[0]) != string(tr.depots[1]) {
		t.Fatalf("rejeu non identique octet à octet (recette 8b)")
	}
	// Nouvel appel logique = nouvel id.
	if _, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "atelier-01", "p"); err != nil {
		t.Fatalf("2e dépôt : %v", err)
	}
	p1 := decoderDepot(t, tr.depots[0])
	p3 := decoderDepot(t, tr.depots[2])
	if p1.ID == p3.ID {
		t.Fatalf("nouvel appel logique doit générer un nouvel id")
	}
}

func TestDeposerIncertaineApresEpuisement(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	tr.scenario = func(int) (*ErreurRejet, error) { return nil, errors.New("bus muet") }
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	_, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "atelier-01", "p")
	var inc *ErreurIncertaine
	if !errors.As(err, &inc) {
		t.Fatalf("err=%v, want ErreurIncertaine", err)
	}
	if inc.ID == "" || len(inc.Paquet) == 0 {
		t.Fatalf("ErreurIncertaine doit exposer id et paquet sérialisé (§4)")
	}
	want := 1 + c.cfg.RetentesIncertaines
	if tr.nbAppels() != want {
		t.Fatalf("appels = %d, want %d (1 + %d retentes)", tr.nbAppels(), want, c.cfg.RetentesIncertaines)
	}
}

func TestDeposerDuplicateIDSuccesIdempotent(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	tr.scenario = func(int) (*ErreurRejet, error) {
		return &ErreurRejet{Code: coordlang.CodeDuplicateID, HTTP: 409}, nil
	}
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	if _, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "atelier-01", "p"); err != nil {
		t.Fatalf("DUPLICATE_ID doit être un succès-idempotent : %v", err)
	}
}

func TestDeposerAvecID(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	ctx := context.Background()
	if _, err := c.DeposerAvecID(ctx, "pas-un-uuid", "14", "CONTRIBUTION", "atelier-01", "p"); err == nil {
		t.Fatalf("id non UUIDv7 doit être refusé localement")
	}
	// Un UUID v4, bien formé, doit aussi être refusé (v7 strict).
	if _, err := c.DeposerAvecID(ctx, "0183f2a1-7c21-4abc-8f3d-2e9a1b4c5d6e", "14", "CONTRIBUTION", "atelier-01", "p"); err == nil {
		t.Fatalf("UUID v4 doit être refusé (v7 strict)")
	}
	if tr.nbAppels() != 0 {
		t.Fatalf("refus locaux : %d appels réseau", tr.nbAppels())
	}
	id, _ := uuid.NewV7()
	p, err := c.DeposerAvecID(ctx, id.String(), "14", "CONTRIBUTION", "atelier-01", "p")
	if err != nil {
		t.Fatalf("DeposerAvecID valide : %v", err)
	}
	recu := decoderDepot(t, tr.depots[0])
	if recu.ID != id.String() || p.ID != id.String() {
		t.Fatalf("id imposé non respecté")
	}
}

func TestSignalerEchecHorsBoucle(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	err := c.SignalerEchec(context.Background(), AppErreur{
		Code:   "AUTRE",
		Detail: "échec applicatif, jeton SECRET-JETON-123 visible",
	})
	if err != nil {
		t.Fatalf("SignalerEchec : %v", err)
	}
	recu := decoderDepot(t, tr.depots[0])
	if recu.Intention != coordlang.IntentionEchecTechnique {
		t.Fatalf("intention = %s, want ECHEC_TECHNIQUE", recu.Intention)
	}
	if strings.Contains(recu.Payload, "SECRET-JETON-123") {
		t.Fatalf("secret non expurgé du payload (§5.3) : %s", recu.Payload)
	}
	if !strings.Contains(recu.Payload, "[EXPURGE]") {
		t.Fatalf("expurgation attendue : %s", recu.Payload)
	}
	var pl struct {
		CoutEstimeJetons int    `json:"cout_estime_jetons"`
		Tentatives       int    `json:"tentatives"`
		DerniereErreur   string `json:"derniere_erreur"`
	}
	json.Unmarshal([]byte(recu.Payload), &pl)
	if pl.CoutEstimeJetons <= 0 || pl.Tentatives != 1 || pl.DerniereErreur == "" {
		t.Fatalf("payload ECHEC_TECHNIQUE incorrect : %s", recu.Payload)
	}
}

func TestSignalerEchecPendantBoucleRefuse(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	c, _ := NouveauClient(configTest(t, tr))
	defer c.Close()
	c.boucleActive.Store(true)
	defer c.boucleActive.Store(false)
	if err := c.SignalerEchec(context.Background(), AppErreur{Code: "AUTRE"}); !errors.Is(err, ErrHorsBoucleRequis) {
		t.Fatalf("err=%v, want ErrHorsBoucleRequis", err)
	}
	if tr.nbAppels() != 0 {
		t.Fatalf("aucun appel réseau attendu")
	}
}

func TestCloseIdempotentEtTerminal(t *testing.T) {
	skipSiWindows(t)
	tr := &transportFactice{}
	c, err := NouveauClient(configTest(t, tr))
	if err != nil {
		t.Fatalf("NouveauClient : %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close : %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close 2x doit être idempotent : %v", err)
	}
	if _, err := c.Deposer(context.Background(), "14", "CONTRIBUTION", "atelier-01", "p"); !errors.Is(err, ErrBoucleTerminee) {
		t.Fatalf("Deposer après Close : err=%v, want ErrBoucleTerminee", err)
	}
	// Le verrou doit être libéré : un nouveau client doit démarrer.
	if _, err := NouveauClient(configTest(t, tr)); err != nil {
		t.Fatalf("nouveau client après Close : %v", err)
	}
}
