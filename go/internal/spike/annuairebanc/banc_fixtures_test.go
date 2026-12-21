// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Banc M-COORD-CI-ANNUAIRE-BANC-01 (#218) : le véritable service Coord
// Annuaire exercé sur sockets TCP loopback réelles, parcours Lang
// (coord.directory.v1 via le serveur HTTP du bus, écoute 127.0.0.1) et
// Rail (coord.directory.rail.v1 via CNET v2 + TCC profil RAIL), même
// registre, mêmes droits. Aucun appel direct à TraiterDemande hors tests
// unitaires : tout passe par les vrais listeners et codecs. Corrections
// du verdict 7896066564 intégrées : refus avec témoin sain, cadrage/CRC
// réservés à la couche qui les détecte, équivalence à identités et état
// initial équivalents, différences d'enveloppe documentées.

package annuairebanc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"coordengine/internal/annuaire"
	"coordengine/internal/coordlang"
	"coordengine/internal/coordrail"
)

// ---------------------------------------------------------------- harnais

type allocateurBanc struct {
	mu      sync.Mutex
	alloues int
	liberes int
	enCours int
}

func (f *allocateurBanc) AllouerListener(cible, profil, usage string) (annuaire.Endpoint, uint64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alloues++
	f.enCours++
	return annuaire.Endpoint{Host: "127.0.0.1", Port: 49153 + f.alloues}, uint64(f.alloues), nil
}

func (f *allocateurBanc) LibererListener(cible, profil, usage string, generation uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.liberes++
	f.enCours--
}

const (
	adrAgent   = "agent@process"          // identité Rail du banc
	adrLang    = "ia_critique@atelier-01" // identité Lang du banc
	adrService = "coord-annuaire@manager"
)

// droitsTémoins : droits strictement identiques pour les deux identités
// (correction 2 : équivalence à identités et droits équivalents).
func droitsTémoins() *annuaire.Droits {
	return &annuaire.Droits{
		Lecture:       true,
		Partage:       true,
		CreationDedie: true,
		Connexion: map[string]map[string]bool{
			adrService: {annuaire.ProfilLang: true, annuaire.ProfilRail: true},
		},
	}
}

// registreTémoin : annuaire partagé Lang/Rail, horloge contrôlée.
func registreTémoin(t *testing.T, horloge func() time.Time) (*annuaire.Annuaire, *allocateurBanc) {
	t.Helper()
	allo := &allocateurBanc{}
	a := annuaire.Nouveau().AvecAllocateur(allo)
	if horloge != nil {
		a = a.AvecHorloge(horloge)
	}
	pol := annuaire.NouvellePolitique()
	pol.Definir(adrAgent, droitsTémoins())
	pol.Definir(adrLang, droitsTémoins())
	pol.Definir("sans-droits@process", &annuaire.Droits{})
	a.DefinirPolitique(pol)
	for _, p := range [][3]string{
		{"service", adrService, "Annuaire"},
		{"application", adrLang, "atelier-01"},
		{"ai_connector", adrAgent, "process"},
	} {
		if err := a.Inscrire(p[0], p[1], p[2]); err != nil {
			t.Fatalf("Inscrire %s : %v", p[1], err)
		}
	}
	return a, allo
}

// ---------------------------------------------------------------- Lang (HTTP sur TCP loopback réel)

type serveurLang struct {
	base  string
	bus   *coordlang.Bus
	arrêt func()
}

func démarrerLang(t *testing.T, a *annuaire.Annuaire) *serveurLang {
	t.Helper()
	b, err := coordlang.NouveauBus(coordlang.Config{
		DB:         t.TempDir() + "/reg.db",
		Production: false,
		Versions:   map[string]string{"0.6": "frozen", "0.7": "draft"},
	})
	if err != nil {
		t.Fatalf("NouveauBus : %v", err)
	}
	b.InscrireProcess("atelier-01", []string{adrLang, "ia_verif@atelier-01"})
	b.InscrireProcess("systeme", []string{coordlang.AdresseTour})
	b.EmettreJeton("secret-critique", []string{adrLang}, time.Time{})
	b.AttacherAnnuaire(a)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: coordlang.NouveauServeur(b)}
	go func() { _ = srv.Serve(ln) }()
	done := make(chan struct{})
	t.Cleanup(func() { _ = srv.Close(); b.Fermer(); close(done) })
	return &serveurLang{base: "http://" + ln.Addr().String(), bus: b, arrêt: func() {}}
}

// idBanc : le paquet exige un UUID ; les identifiants courts du banc
// sont projetés de façon déterministe (même id -> même UUID, rejeu stable).
func idBanc(id string) string {
	if len(id) == 36 {
		return id
	}
	n := uint32(0)
	for _, r := range id {
		n = n*31 + uint32(r)
	}
	return fmt.Sprintf("%08x-0000-4000-8000-%012x", n, n)
}

// paquetLang : DEMANDE v0.7 signée vers la tour.
func paquetLang(t *testing.T, id, payload string) coordlang.Paquet {
	t.Helper()
	p := coordlang.Paquet{
		ID:          idBanc(id),
		LangVersion: coordlang.LangVersion07,
		Tour:        0,
		Depart:      adrLang,
		Arrivee:     coordlang.AdresseTour,
		Intention:   coordlang.IntentionDemande,
		Horodatage:  "2026-12-20T22:30:00Z",
		Payload:     payload,
	}
	e, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		t.Fatalf("EmpreinteJCS : %v", err)
	}
	p.Empreinte = e
	return p
}

func (s *serveurLang) déposer(t *testing.T, secret string, p coordlang.Paquet) (int, string) {
	t.Helper()
	corps, _ := json.Marshal(p)
	req, _ := http.NewRequest("POST", s.base+"/v1/paquets", strings.NewReader(string(corps)))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Coord-Lang-Version", "0.7")
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST /v1/paquets : %v", err)
	}
	defer rep.Body.Close()
	b, _ := io.ReadAll(rep.Body)
	return rep.StatusCode, string(b)
}

func (s *serveurLang) déposerBrut(t *testing.T, secret, corps string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", s.base+"/v1/paquets", strings.NewReader(corps))
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("X-Coord-Lang-Version", "0.7")
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST brut : %v", err)
	}
	defer rep.Body.Close()
	b, _ := io.ReadAll(rep.Body)
	return rep.StatusCode, string(b)
}

func (s *serveurLang) boîte(t *testing.T, secret, adresse string) (int, coordlang.Livre) {
	t.Helper()
	req, _ := http.NewRequest("GET", s.base+"/v1/boite?adresse="+adresse, nil)
	req.Header.Set("Authorization", "Bearer "+secret)
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /v1/boite : %v", err)
	}
	defer rep.Body.Close()
	if rep.StatusCode == http.StatusNoContent {
		return rep.StatusCode, coordlang.Livre{}
	}
	var l coordlang.Livre
	if err := json.NewDecoder(rep.Body).Decode(&l); err != nil {
		t.Fatalf("boîte illisible (%d) : %v", rep.StatusCode, err)
	}
	return rep.StatusCode, l
}

// réponseLang : dépose la demande et attend la réponse INFO corrélée.
func réponseLang(t *testing.T, s *serveurLang, id, payload string) map[string]any {
	t.Helper()
	statut, corps := s.déposer(t, "secret-critique", paquetLang(t, id, payload))
	if statut != http.StatusAccepted {
		t.Fatalf("dépôt rejeté (%d) : %s", statut, corps)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		code, l := s.boîte(t, "secret-critique", adrLang)
		if code == http.StatusOK && l.Paquet.ID != "" {
			var rep map[string]any
			if err := json.Unmarshal([]byte(l.Paquet.Payload), &rep); err != nil {
				t.Fatalf("réponse non JSON : %s", l.Paquet.Payload)
			}
			if l.Paquet.Intention != coordlang.IntentionInfo || l.Paquet.Depart != coordlang.AdresseTour {
				t.Fatalf("réponse attendue INFO de la tour : %+v", l.Paquet)
			}
			if rid, _ := rep["request_id"].(string); rid != idBanc(id) {
				t.Fatalf("corrélation request_id : %v != %s", rep["request_id"], id)
			}
			if _, err := s.déposerAck(t, adrLang, l.Paquet.ID); err != nil {
				t.Fatalf("ack : %v", err)
			}
			return rep
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("aucune réponse INFO dans le délai")
	return nil
}

func (s *serveurLang) déposerAck(t *testing.T, adresse, id string) (int, error) {
	t.Helper()
	req, _ := http.NewRequest("POST", s.base+"/v1/paquets/"+id+"/ack?adresse="+adresse, nil)
	req.Header.Set("Authorization", "Bearer secret-critique")
	rep, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer rep.Body.Close()
	io.Copy(io.Discard, rep.Body)
	return rep.StatusCode, nil
}

// ---------------------------------------------------------------- Rail (CNET v2 + TCC RAIL sur TCP réel)

// SIMULATION CONSIGNÉE : le harnais Rail fixe l'identité du demandeur
// (adrAgent) et négocie une session de test par connexion ; chaque réponse
// est validée par corrélation stricte (validerRéponse : opcode, session,
// message_id, destinataire). Une réponse mal corrélée est rejetée.
type serveurRail struct {
	addr       string
	ln         net.Listener
	préambules int
	trames     int
	mu         sync.Mutex
	refus      map[string]int
	erreurs    chan error
	fermer     func()
}

// démarrerRail : listener CNET v2 + boucle TCC RAIL ; chaque trame RAIL
// porte une demande directory (extension coord.directory.rail.v1) traitée
// par l'adaptateur réel. Différence d'enveloppe documentée : CNET v2 ne
// transporte pas d'identité authentifiée ; l'identité du demandeur est
// fixée par le banc (adrAgent) et vaut les mêmes droits que l'identité Lang.
func démarrerRail(t *testing.T, a *annuaire.Annuaire) *serveurRail {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &serveurRail{addr: ln.Addr().String(), ln: ln, refus: map[string]int{}, erreurs: make(chan error, 64)}
	var wg sync.WaitGroup
	acceptErr := make(chan error, 1)
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				select {
				case acceptErr <- err:
				default:
				}
				return
			}
			wg.Add(1)
			go func(c net.Conn) {
				defer wg.Done()
				defer c.Close()
				if _, err := coordrail.LirePreambuleV2(c); err != nil {
					// CNET v3 ou préambule invalide : refus, sans session ni état.
					select {
					case s.erreurs <- fmt.Errorf("préambule refusé : %w", err):
					default: // journal borné : l'erreur est abandonnée si le test ne lit pas
					}
					return
				}
				s.mu.Lock()
				s.préambules++
				s.mu.Unlock()
				if _, err := c.Write(must(coordrail.EncoderAccordDécouverte())); err != nil {
					select {
					case s.erreurs <- err:
					default: // journal borné : l'erreur est abandonnée si le test ne lit pas
					}
					return
				}
				session := make([]byte, coordrail.TailleSession)
				for i := range session {
					session[i] = byte(i + 1)
				}
				if _, err := c.Write(must(coordrail.EncoderAccordDonnées(session))); err != nil {
					select {
					case s.erreurs <- err:
					default: // journal borné : l'erreur est abandonnée si le test ne lit pas
					}
					return
				}
				for {
					tr, _, err := coordrail.LireTrameTCCRail(c)
					if err != nil {
						select {
						case s.erreurs <- fmt.Errorf("trame refusée : %w", err):
						default: // journal borné : l'erreur est abandonnée si le test ne lit pas
						}
						return
					}
					var sonde struct {
						RequestID string `json:"request_id"`
					}
					_ = json.Unmarshal(tr.Payload, &sonde)
					ans, _ := coordrail.TraiterDirectory(a, string(tr.Payload), sonde.RequestID, adrAgent)
					s.mu.Lock()
					s.trames++
					var rep struct {
						Code string `json:"code"`
					}
					if json.Unmarshal([]byte(ans), &rep) == nil && rep.Code != "" && rep.Code != annuaire.CodeOK {
						s.refus[rep.Code]++
					}
					s.mu.Unlock()
					retour := coordrail.TrameTCC{
						Sequence:  tr.Sequence + 1,
						MessageID: tr.MessageID,
						SessionID: session,
						SourceID:  tr.DestID,
						DestID:    tr.SourceID,
						Opcode:    coordrail.OpRailRecu,
						Format:    tr.Format,
						Payload:   []byte(ans),
					}
					if _, err := c.Write(must(coordrail.EncoderTrameTCCRail(retour))); err != nil {
						select {
						case s.erreurs <- err:
						default: // journal borné : l'erreur est abandonnée si le test ne lit pas
						}
						return
					}
				}
			}(conn)
		}
	}()
	t.Cleanup(func() { ln.Close(); wg.Wait() })
	_ = acceptErr
	return s
}

func must(b []byte, err error) []byte {
	if err != nil {
		panic(err)
	}
	return b
}

// clientRail : connexion réelle, négociation CNET v2, une session pour
// toutes les demandes (aucune redécouverte par message).
type clientRail struct {
	conn    net.Conn
	session []byte
	srcID   uint32
	dstID   uint32
	mid     uint64
}

// couper : panne injectée — fermeture du listener ; plus aucune admission,
// le fil doit être fail-closed pour toute NOUVELLE connexion.
func (s *serveurRail) couper() { _ = s.ln.Close() }

func (s *serveurRail) connecter(t *testing.T) *clientRail {
	t.Helper()
	conn, err := net.Dial("tcp", s.addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	jeton := make([]byte, 32)
	for i := range jeton {
		jeton[i] = byte(i + 1)
	}
	pre := coordrail.PreambuleV2{V: coordrail.CNETV2, Machine: "banc-cli", Jeton: jeton, Cible: adrService, Caps: []string{"directory"}}
	if _, err := conn.Write(must(coordrail.EncoderPreambuleV2(pre))); err != nil {
		t.Fatal(err)
	}
	if err := coordrail.DécoderAccordDécouverte(must(coordrail.LireAccordV2(conn))); err != nil {
		t.Fatalf("accord découverte : %v", err)
	}
	session, err := coordrail.DécoderAccordDonnées(must(coordrail.LireAccordV2(conn)))
	if err != nil {
		t.Fatalf("accord données : %v", err)
	}
	return &clientRail{conn: conn, session: session, srcID: 1, dstID: 2, mid: 1000}
}

func (c *clientRail) demander(corps string) (string, error) {
	c.mid++
	tr := coordrail.TrameTCC{Sequence: 1, MessageID: c.mid, SessionID: c.session, SourceID: c.srcID, DestID: c.dstID, Opcode: coordrail.OpRailTrame, Format: 0x01, Payload: []byte(corps)}
	if _, err := c.conn.Write(must(coordrail.EncoderTrameTCCRail(tr))); err != nil {
		return "", err
	}
	rep, _, err := coordrail.LireTrameTCCRail(c.conn)
	if err != nil {
		return "", err
	}
	if err := c.validerRéponse(rep); err != nil {
		return "", err
	}
	return string(rep.Payload), nil
}

// validerRéponse : corrélation stricte de la trame reçue (opcode RAIL recu,
// session identique, message_id écho de la demande, destinataire = émetteur).
// Toute réponse mal corrélée est rejetée avant lecture du contenu.
func (c *clientRail) validerRéponse(rep coordrail.TrameTCC) error {
	if rep.Opcode != coordrail.OpRailRecu {
		return fmt.Errorf("réponse : opcode %#x inattendu, recu attendu", rep.Opcode)
	}
	if !bytes.Equal(rep.SessionID, c.session) {
		return fmt.Errorf("réponse : session mal corrélée")
	}
	if rep.MessageID != c.mid {
		return fmt.Errorf("réponse : message_id mal corrélé (%d != %d)", rep.MessageID, c.mid)
	}
	if rep.DestID != c.srcID {
		return fmt.Errorf("réponse : destinataire mal corrélé (%d != %d)", rep.DestID, c.srcID)
	}
	return nil
}

func corpsDirectory(requestID, operation string) string {
	return `{"extension":"coord.directory.rail.v1","request_id":"` + requestID + `","operation":"` + operation + `"}`
}

// codeDe : code fonctionnel d'une réponse DÉJÀ validée par ailleurs.
// Fail-closed (verdict 7897140039) : un payload sans code lisible ne
// renvoie JAMAIS OK ("{}" et "null" -> SANS_CODE, illisible -> ILLISIBLE).
// revisionDe : profile_revision du premier participant d une réponse announce.
func revisionDe(t *testing.T, ans string) int {
	t.Helper()
	var rep struct {
		Participants []struct {
			ProfileRevision int `json:"profile_revision"`
		} `json:"participants"`
	}
	if err := json.Unmarshal([]byte(ans), &rep); err != nil || len(rep.Participants) == 0 {
		return 0
	}
	return rep.Participants[0].ProfileRevision
}

func codeDe(réponse string) string {
	var rep struct {
		Code string `json:"code"`
	}
	if json.Unmarshal([]byte(réponse), &rep) != nil {
		return "ILLISIBLE"
	}
	if rep.Code == "" {
		return "SANS_CODE"
	}
	return rep.Code
}

// refusAutorisés : codes de refus FONCTIONNELS du contrat annuaire. Tout
// code hors de cette liste est une erreur de protocole : le banc échoue.
var refusAutorisés = map[string]bool{
	annuaire.CodeInvalidRequest:       true,
	annuaire.CodeNotAuthorized:        true,
	annuaire.CodeRateLimited:          true,
	annuaire.CodeCursorExpired:        true,
	annuaire.CodeChallengeExpired:     true,
	annuaire.CodeNotFound:             true,
	annuaire.CodePartial:              true,
	annuaire.CodeProfileRejected:      true,
	annuaire.CodeStaleProfileRevision: true,
	annuaire.CodeResourceExhausted:    true,
	annuaire.CodeAllocationExpired:    true,
	annuaire.CodeConflict:             true,
}

// vérifierRéponse (verdict 7897140039) : validation d'enveloppe stricte
// AVANT tout comptage. Réponse vide, illisible, sans code, d'extension
// inattendue, non corrélée au request_id émis ou d'opération inattendue :
// erreur de protocole, le banc échoue ; jamais un succès, jamais un refus
// de quota. Opérations légitimes : "<op>.result" (succès du service commun),
// "error" (refus fonctionnel du service commun), vide (enveloppe
// ErreurDirectory de l'adaptateur Rail, code de refus connu exigé).
// opérationRésultat : opération de résultat émise par le contrat réel
// pour une opération demandée : hello/heartbeat portent "<op>.result",
// les autres sont émises avec une opération vide (annuaire.go:385,450).
func opérationRésultat(opération string) string {
	if opération == "hello" || opération == "heartbeat" {
		return opération + ".result"
	}
	return ""
}

func vérifierRéponse(réponse, requestID, opération, extension string) (string, error) {
	var rep struct {
		Extension string `json:"extension"`
		Operation string `json:"operation"`
		RequestID string `json:"request_id"`
		Code      string `json:"code"`
	}
	if strings.TrimSpace(réponse) == "" {
		return "", fmt.Errorf("réponse vide")
	}
	if err := json.Unmarshal([]byte(réponse), &rep); err != nil {
		return "", fmt.Errorf("réponse illisible : %v", err)
	}
	if rep.Extension != extension {
		return "", fmt.Errorf("extension %q inattendue (%q attendue)", rep.Extension, extension)
	}
	if rep.RequestID != requestID {
		return "", fmt.Errorf("request_id %q non corrélé (%q émis)", rep.RequestID, requestID)
	}
	// Verdict 7897684951 : cohérence opération/code selon le contrat réel.
	// hello/heartbeat portent une opération de résultat ; les autres
	// opérations (connection.request, connection.release) sont émises avec
	// une opération vide, tout comme les enveloppes ErreurDirectory de
	// l'adaptateur Rail. "error" exige un refus autorisé ; une opération
	// de résultat exige OK ; une opération vide (hors hello/heartbeat)
	// exige OK ou un refus autorisé. Toute autre combinaison est
	// incohérente et fait échouer le banc.
	attendue := opérationRésultat(opération)
	switch rep.Operation {
	case "error":
		if !refusAutorisés[rep.Code] {
			return "", fmt.Errorf("opération error incohérente avec le code %q (refus attendu)", rep.Code)
		}
	case attendue:
		if attendue != "" && rep.Code != annuaire.CodeOK {
			return "", fmt.Errorf("opération de résultat %q incohérente avec le code %q (OK attendu)", rep.Operation, rep.Code)
		}
		if attendue == "" && rep.Code != annuaire.CodeOK && !refusAutorisés[rep.Code] {
			return "", fmt.Errorf("opération vide incohérente avec le code inconnu %q", rep.Code)
		}
	default:
		return "", fmt.Errorf("opération %q inattendue (%q demandée, %q attendue)", rep.Operation, opération, attendue)
	}
	if rep.Code == "" {
		return "", fmt.Errorf("code absent")
	}
	return rep.Code, nil
}
