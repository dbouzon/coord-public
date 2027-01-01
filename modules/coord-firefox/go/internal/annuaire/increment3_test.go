// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package annuaire

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Recettes SPEC v0.7 §11 (incrément 3) : défis légers et retour direct
// depuis unreachable (6, 18, 19, 24), quotas RATE_LIMITED sans effet
// d'état (20), horloge du coordinateur réservée aux tests (22), journal
// des actions critiques (11). Horloge contrôlée partout, 0 appel réseau.

func heartbeatPayload(rid string) string {
	return `{"extension":"coord.directory.v1","operation":"heartbeat","request_id":"` + rid + `","participant_id":"app@atelier"}`
}

func reponseDefiPayload(rid, challenge string) string {
	return `{"extension":"coord.directory.v1","operation":"presence.response","request_id":"` + rid + `","challenge_id":"` + challenge + `"}`
}

func statutViaHello(t *testing.T, a *Annuaire, rid string) ParticipantVue {
	t.Helper()
	p, _ := a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"`+rid+`","page_size":10}`, rid, "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil {
		t.Fatal(p)
	}
	for _, v := range r.Participants {
		if v.CoordAddress == "app@atelier" {
			return v
		}
	}
	t.Fatalf("app@atelier absent : %+v", r.Participants)
	return ParticipantVue{}
}

func TestDefisStaleVersUnreachablePuisRetourDirect(t *testing.T) {
	base := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier")
	if _, ok := a.TraiterDemande(heartbeatPayload("p1"), "p1", "app@atelier"); !ok {
		t.Fatal("heartbeat initial non intercepté")
	}
	// TTL dépassé : stale + défi émis dès la même évaluation (recette 6).
	*now = base.Add(91 * time.Second)
	s := a.DefisEnAttente()
	if len(s) != 1 || s[0].CoordAddress != "app@atelier" {
		t.Fatalf("un défi attendu pour app : %+v", s)
	}
	id1 := s[0].ChallengeID
	// Défi expiré (5 s) : relance programmée à +30 s, pas d'effet immédiat.
	*now = base.Add(97 * time.Second)
	if s = a.DefisEnAttente(); len(s) != 0 {
		t.Fatalf("pas de défi avant la relance : %+v", s)
	}
	*now = base.Add(120 * time.Second)
	if s = a.DefisEnAttente(); len(s) != 0 {
		t.Fatalf("relance à +30 s seulement : %+v", s)
	}
	// Relance (§8 : au plus une), puis expiration -> unreachable.
	*now = base.Add(127 * time.Second)
	s = a.DefisEnAttente()
	if len(s) != 1 || s[0].ChallengeID == id1 {
		t.Fatalf("relance attendue avec un nouvel identifiant : %+v", s)
	}
	id2 := s[0].ChallengeID
	*now = base.Add(133 * time.Second)
	a.DefisEnAttente()
	*now = base.Add(140 * time.Second)
	v := statutViaHello(t, a, "p2")
	if v.Presence.RailStatus != "unreachable" || v.Presence.StatusSource != "challenge" || v.Presence.StatusReason != "CHALLENGE_EXPIRE" {
		t.Fatalf("app doit être unreachable/CHALLENGE_EXPIRE : %+v", v.Presence)
	}
	// unreachable sans perte de droits (recette 24) : adressable.
	if v.AccessForRequester == nil || !v.AccessForRequester.CanAddress {
		t.Fatalf("can_address doit rester vrai : %+v", v.AccessForRequester)
	}
	// Retour direct unreachable -> connected, une seule transition (recette 18).
	*now = base.Add(150 * time.Second)
	p, ok := a.TraiterDemande(heartbeatPayload("p3"), "p3", "app@atelier")
	if !ok {
		t.Fatal("heartbeat non intercepté")
	}
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK {
		t.Fatalf("heartbeat depuis unreachable : %s", p)
	}
	if r.Participants[0].Presence.RailStatus != "connected" || r.Participants[0].Presence.StatusReason != "HEARTBEAT_VALID" {
		t.Fatalf("connected attendu : %+v", r.Participants[0].Presence)
	}
	ev := a.Evenements()
	seenUnreachable, seenRestored := false, false
	for _, e := range ev {
		if e.Type == "presence.unreachable" {
			seenUnreachable = true
		}
		if e.Type == "presence.stale" && seenUnreachable {
			t.Fatal("passage par stale interdit après unreachable (retour direct)")
		}
		if e.Type == "presence.restored" && seenUnreachable {
			seenRestored = true
		}
	}
	if !seenUnreachable || !seenRestored {
		t.Fatalf("journal attendu presence.unreachable puis presence.restored : %+v", ev)
	}
	// Réponse tardive au défi : aucun effet (recette 19).
	*now = base.Add(152 * time.Second)
	p, _ = a.TraiterDemande(reponseDefiPayload("p4", id2), "p4", "app@atelier")
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeChallengeExpired {
		t.Fatalf("code attendu CHALLENGE_EXPIRED : %s", p)
	}
	if v = statutViaHello(t, a, "p5"); v.Presence.RailStatus != "connected" {
		t.Fatalf("la réponse tardive ne doit rien changer : %+v", v.Presence)
	}
}

func TestReponseDefiRevalideStale(t *testing.T) {
	base := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	a.TraiterDemande(heartbeatPayload("p1"), "p1", "app@atelier")
	*now = base.Add(91 * time.Second)
	s := a.DefisEnAttente()
	if len(s) != 1 {
		t.Fatalf("défi attendu : %+v", s)
	}
	// Réponse valide dans le délai : connected + presence.restored (recette 6).
	*now = base.Add(93 * time.Second)
	p, ok := a.TraiterDemande(reponseDefiPayload("p2", s[0].ChallengeID), "p2", "app@atelier")
	if !ok {
		t.Fatal("presence.response non interceptée")
	}
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK || r.Operation != "presence.result" {
		t.Fatalf("presence.result : %s", p)
	}
	v := r.Participants[0]
	if v.Presence.RailStatus != "connected" || v.Presence.StatusReason != "CHALLENGE_OK" || v.Presence.StatusSource != "challenge" {
		t.Fatalf("connected/CHALLENGE_OK attendu : %+v", v.Presence)
	}
	ls := v.Presence.LastSeenAt
	if ls == nil || *ls != base.Add(93*time.Second).UTC().Format(time.RFC3339) {
		t.Fatalf("last_seen_at = heure serveur : %v", ls)
	}
	okResult, okRestored := false, false
	for _, e := range a.Evenements() {
		if e.Type == "challenge.result" && e.Raison == "SUCCES" {
			okResult = true
		}
		if e.Type == "presence.restored" {
			okRestored = true
		}
	}
	if !okResult || !okRestored {
		t.Fatalf("journal challenge.result SUCCES + presence.restored : %+v", a.Evenements())
	}
}

func TestHeartbeatPrimeSurDefiEnVol(t *testing.T) {
	base := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier")
	a.TraiterDemande(heartbeatPayload("p1"), "p1", "app@atelier")
	*now = base.Add(91 * time.Second)
	s := a.DefisEnAttente()
	if len(s) != 1 {
		t.Fatalf("défi en vol attendu : %+v", s)
	}
	// Heartbeat valide pendant le défi : il prime (§4.2, correction n°8).
	*now = base.Add(92 * time.Second)
	p, _ := a.TraiterDemande(heartbeatPayload("p2"), "p2", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK || r.Participants[0].Presence.RailStatus != "connected" {
		t.Fatalf("heartbeat doit rétablir connected : %s", p)
	}
	supersede := false
	for _, e := range a.Evenements() {
		if e.Type == "challenge.superseded" {
			supersede = true
		}
	}
	if !supersede {
		t.Fatalf("challenge.superseded attendu : %+v", a.Evenements())
	}
	// Le résultat du défi arrivé ensuite est ignoré sans effet (§4.2).
	p, _ = a.TraiterDemande(reponseDefiPayload("p3", s[0].ChallengeID), "p3", "app@atelier")
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeChallengeExpired {
		t.Fatalf("code attendu CHALLENGE_EXPIRED : %s", p)
	}
	if v := statutViaHello(t, a, "p4"); v.Presence.RailStatus != "connected" {
		t.Fatalf("état inchangé attendu : %+v", v.Presence)
	}
}

func TestQuotasRateLimitedSansEffetEtat(t *testing.T) {
	base := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	accorderLecture(a, "app@atelier", "svc@atelier")
	if p, _ := a.TraiterDemande(heartbeatPayload("p1"), "p1", "app@atelier"); p == "" {
		t.Fatal("heartbeat initial")
	}
	// Recette 20 : heartbeat trop rapproché (< 7,5 s) -> RATE_LIMITED,
	// sans mise à jour de last_seen_at ni événement.
	*now = base.Add(1 * time.Second)
	p, _ := a.TraiterDemande(heartbeatPayload("p2"), "p2", "app@atelier")
	var e ReponseErreur
	if json.Unmarshal([]byte(p), &e) != nil || e.Code != CodeRateLimited {
		t.Fatalf("code attendu RATE_LIMITED : %s", p)
	}
	nbEv := len(a.Evenements())
	*now = base.Add(2 * time.Second)
	v := statutViaHello(t, a, "p3")
	if v.Presence.RailStatus != "connected" {
		t.Fatalf("état inchangé : %+v", v.Presence)
	}
	ls := v.Presence.LastSeenAt
	if ls == nil || *ls != base.UTC().Format(time.RFC3339) {
		t.Fatalf("last_seen_at ne doit pas être rafraîchi par un heartbeat throttled : %v", ls)
	}
	if len(a.Evenements()) != nbEv {
		t.Fatalf("aucun événement attendu pour un refus quota : %+v", a.Evenements())
	}
	// hello en rafale : au-delà de 60 par minute -> RATE_LIMITED (recette 20).
	refuse := false
	for i := 0; i < 60; i++ {
		p, _ = a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"rx","page_size":1}`, "rx", "app@atelier")
		if json.Unmarshal([]byte(p), &e) == nil && e.Code == CodeRateLimited {
			refuse = true
			break
		}
	}
	if !refuse {
		t.Fatal("hello au-delà du quota doit recevoir RATE_LIMITED")
	}
	// Aucun effet sur les autres participants : hello d'une autre adresse passe.
	p, _ = a.TraiterDemande(`{"extension":"coord.directory.v1","operation":"hello","request_id":"py","page_size":10}`, "py", "svc@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK {
		t.Fatalf("hello svc doit passer : %s", p)
	}
}

func TestArretDefisApres24hEnUnreachable(t *testing.T) {
	base := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	a.TraiterDemande(heartbeatPayload("p1"), "p1", "app@atelier")
	*now = base.Add(91 * time.Second)
	a.DefisEnAttente()
	*now = base.Add(97 * time.Second)
	a.DefisEnAttente()
	*now = base.Add(127 * time.Second)
	a.DefisEnAttente()
	*now = base.Add(133 * time.Second)
	a.DefisEnAttente()
	// unreachable ; les défis cessent après 24 h (§3.5, recette 24).
	*now = base.Add(133*time.Second + 25*time.Hour)
	s := a.DefisEnAttente()
	for _, d := range s {
		if d.CoordAddress == "app@atelier" {
			t.Fatalf("aucun défi ne doit être émis après 24 h en unreachable : %+v", d)
		}
	}
	arret := false
	for _, e := range a.Evenements() {
		if e.Type == "challenge.stopped" {
			arret = true
		}
	}
	if !arret {
		t.Fatalf("challenge.stopped attendu : %+v", a.Evenements())
	}
	// Et le retour reste possible par heartbeat (sortie uniquement volontaire).
	*now = base.Add(133*time.Second + 25*time.Hour + time.Minute)
	p, _ := a.TraiterDemande(heartbeatPayload("p2"), "p2", "app@atelier")
	var r Reponse
	if json.Unmarshal([]byte(p), &r) != nil || r.Code != CodeOK || r.Participants[0].Presence.RailStatus != "connected" {
		t.Fatalf("heartbeat depuis unreachable après arrêt des défis : %s", p)
	}
}

func TestJournalHorodatageServeurEtPasDeLigneParHeartbeat(t *testing.T) {
	base := time.Date(2026, 12, 11, 11, 0, 0, 0, time.UTC)
	a, now := nouvelAnnuaireHorloge(t, base)
	if nb := len(a.Evenements()); nb != 2 { // 2 Inscrire = 2 participant.registered
		t.Fatalf("journal initial attendu : %+v", a.Evenements())
	}
	a.TraiterDemande(heartbeatPayload("p1"), "p1", "app@atelier")
	nb := len(a.Evenements())
	// Heartbeat ordinaire connecté -> connecté : aucune ligne par heartbeat (§5).
	*now = base.Add(30 * time.Second)
	a.TraiterDemande(heartbeatPayload("p2"), "p2", "app@atelier")
	if len(a.Evenements()) != nb {
		t.Fatalf("pas de ligne par heartbeat ordinaire : %+v", a.Evenements())
	}
	// Tous les horodatages du journal sont l'heure du coordinateur (recette 22).
	for _, e := range a.Evenements() {
		if _, err := time.Parse(time.RFC3339, e.Horodatage); err != nil {
			t.Fatalf("horodatage serveur invalide : %+v", e)
		}
	}
}

func TestHorlogeInjectableReserveeAuxTests(t *testing.T) {
	// Recette 22 : aucun chemin de production n'injecte d'horloge
	// alternative ; le code de production ne fournit qu'une source unique.
	a := Nouveau()
	if a.horloge != nil {
		t.Fatal("Nouveau() ne doit pas fournir d'horloge alternative")
	}
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, ent := range ents {
		nom := ent.Name()
		if !strings.HasSuffix(nom, ".go") || strings.HasSuffix(nom, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", nom))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), ".AvecHorloge(") {
			t.Fatalf("%s appelle AvecHorloge : injection réservée aux tests", nom)
		}
	}
}
