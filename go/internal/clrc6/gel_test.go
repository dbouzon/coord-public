// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"crypto/hmac"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Lot P8 : test de gel complet. Rejoue les scenarios historiques
// flow01 (cycle nominal), mvps01 (plafond et voûte) et oa81 (verdict,
// rejeu) SUR LE CODEC CLRC/6, avec sessions locale et distante
// concurrentes dans la meme mission. Hors reseau, aucune cle, 0 EUR.

// ---- pont de test : branchement codec -> hub/voûte/sidecar ----

// pontGel : dispatch d'une enveloppe validee vers le hub, la voûte et
// le sidecar pour un role fixe (une identite par session, spec v6
// section 9).
type pontGel struct {
	hub         *Hub
	vault       *Vault
	sc          *Sidecar
	participant string
	role        string
}

// valeurChamp : valeur de cle du payload, decodee.
func valeurChamp(p map[string]json.RawMessage, cle string) string {
	s, _ := valChaine(p[cle])
	return s
}

// entier : valeur de cle du payload, decodee.
func entier(p map[string]json.RawMessage, cle string) int64 {
	n, _ := valNombre(p[cle])
	return n
}

// dispatch : traite une enveloppe validee et retourne le payload de
// reponse. Rejet metier : payload ERR reject ; le code interne reste
// au hub, seule la reference d'erreur est retournee au participant.
func (g *pontGel) dispatch(op Opcode, e *Enveloppe) ([]byte, error) {
	mission := e.mission()
	// sidecar : resolution des placeholders (jamais de reparation).
	if op == OpMissionDec || op == OpPlanReq || op == OpExecDec || op == OpEvidObs {
		res, err := g.sc.Resoudre(op, e)
		if err != nil {
			return rejet(err)
		}
		e = res
	}
	champs, err := collecterObjet(e.P)
	if err != nil {
		return rejet(ErrPayload)
	}
	t := valeurChamp(champs, "t")
	switch op {
	case OpPresenceObs:
		return okPayload(t, nil)
	case OpMissionDec:
		switch t {
		case "open":
			if err := g.hub.OuvrirMission(mission, g.role, "exec-1"); err != nil {
				return rejet(err)
			}
			return okPayload(t, map[string]any{"mission": mission})
		case "recv_ack":
			if err := g.hub.RecvAck(mission, g.role, g.participant, valeurChamp(champs, "verdict_id"), int32(entier(champs, "f")), int32(entier(champs, "pf"))); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		case "close":
			if err := g.hub.CloreMission(mission, g.role, valeurChamp(champs, "decision_ref")); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		}
	case OpPlanReq:
		f, err := g.hub.SoumettrePlan(mission, g.role, g.participant, valeurChamp(champs, "plan"))
		if err != nil {
			return rejet(err)
		}
		return okPayload(t, map[string]any{"f": f})
	case OpCritObs:
		if err := g.hub.OuvrirCritique(mission, g.role); err != nil {
			return rejet(err)
		}
		return okPayload(t, nil)
	case OpCritDec:
		if err := g.hub.PasserPlan(mission, g.role, g.participant, int32(entier(champs, "f"))); err != nil {
			return rejet(err)
		}
		return okPayload(t, nil)
	case OpCritRej:
		if err := g.hub.RejeterPlan(mission, g.role, valeurChamp(champs, "reason_ref"), int32(entier(champs, "f"))); err != nil {
			return rejet(err)
		}
		return okPayload(t, nil)
	case OpExecDec:
		if err := g.hub.DeclarerExec(mission, g.role, int32(entier(champs, "f"))); err != nil {
			return rejet(err)
		}
		return okPayload(t, nil)
	case OpEvidObs:
		pf, err := g.hub.SoumettreEvid(mission, g.role, g.participant, valeurChamp(champs, "evidence"), int32(entier(champs, "f")))
		if err != nil {
			return rejet(err)
		}
		return okPayload(t, map[string]any{"pf": pf})
	case OpVerdDec:
		switch t {
		case "verdict_ok":
			if err := g.hub.EmmettreVerdict(mission, g.role, g.participant, valeurChamp(champs, "verdict_id"), int32(entier(champs, "f")), int32(entier(champs, "pf")), true); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		case "grant":
			if _, err := g.vault.AccorderGrant(mission, g.role, g.participant, valeurChamp(champs, "grant_id"),
				int32(entier(champs, "f")), int32(entier(champs, "pf")),
				entier(champs, "amount_minor"), valeurChamp(champs, "currency"),
				valeurChamp(champs, "scope"), entier(champs, "ttl_seconds"), valeurChamp(champs, "policy_id"), ""); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		}
	case OpVerdRej:
		switch t {
		case "verdict_nok":
			// le codec verdict_nok ne porte pas de verdict_id (schema
			// v6 section 6) : le hub le genere a "" pour l'audit.
			if err := g.hub.EmmettreVerdict(mission, g.role, g.participant, "", int32(entier(champs, "f")), int32(entier(champs, "pf")), false); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		case "deny":
			if err := g.vault.AnnulerGrant(mission, g.role, valeurChamp(champs, "grant_id"), valeurChamp(champs, "reason_ref")); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		case "abort":
			if err := g.hub.AborterMission(mission, g.role, valeurChamp(champs, "reason_ref")); err != nil {
				return rejet(err)
			}
			return okPayload(t, nil)
		}
	}
	return rejet(ErrPayload)
}

// okPayload : reponse de succes.
func okPayload(t string, extra map[string]any) ([]byte, error) {
	m := map[string]any{"t": t, "ok": true}
	for k, v := range extra {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	return b, nil
}

// rejet : payload ERR reject ; le code interne reste au hub, seule la
// reference (code du registre) est retournee.
func rejet(err error) ([]byte, error) {
	ref := ""
	if err != nil {
		ref = err.Error()
	}
	b, _ := json.Marshal(map[string]any{"t": "reject", "ref": ref})
	return b, nil
}

// lireRejet : code de rejet d'un payload de reponse.
func lireRejet(t *testing.T, corps []byte) string {
	t.Helper()
	champs, err := collecterObjet(corps)
	if err != nil {
		t.Fatalf("reponse illisible: %v", err)
	}
	if s, _ := valChaine(champs["t"]); s != "reject" {
		t.Fatalf("rejet attendu, reponse: %s", corps)
	}
	ref, _ := valChaine(champs["ref"])
	return ref
}

// okRecu : la reponse porte ok:true (booleen JSON).
func okRecu(corps []byte) bool {
	return strings.Contains(string(corps), `"ok":true`)
}

// ---- banc local : un socket par participant (UID unique) ----

// bancLocal : hub + voûte + sidecar partages par toutes les sessions
// du banc (locales et distantes).
type bancLocal struct {
	hub     *Hub
	vault   *Vault
	sc      *Sidecar
	journal *Journal
}

// nouveauBancLocal : hub, voûte (coord-default-v1 active par defaut)
// et sidecar frais, horloge figee pour des tests deterministes.
func nouveauBancLocal(t *testing.T) *bancLocal {
	t.Helper()
	j := NewJournal()
	horloge := func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) }
	h := NewHub(j, horloge)
	v := NewVault(j, horloge)
	sc, err := NewSidecar(func(m string) (string, error) { return "rev-1", nil }, nil, j, horloge)
	if err != nil {
		t.Fatalf("NewSidecar: %v", err)
	}
	return &bancLocal{hub: h, vault: v, sc: sc, journal: j}
}

// roleDe : role fixe d'un participant du banc.
func roleDe(participant string) string {
	switch participant {
	case "pilote-1":
		return RolePilote
	case "recep-1":
		return RoleReceptionnaire
	}
	return RoleExecutant
}

// ouvrirSession : un socket Unix dedie au participant, role fixe.
func (b *bancLocal) ouvrirSession(t *testing.T, participant string) *sessionLocaleTest {
	t.Helper()
	g := &pontGel{hub: b.hub, vault: b.vault, sc: b.sc, participant: participant, role: roleDe(participant)}
	chemin := t.TempDir() + "/rail-" + participant + ".sock"
	p, err := NewProfilLocal(chemin, []int{os.Getuid()}, nil, b.journal, func(tr Trame) (Trame, error) {
		if tr.HB {
			return Trame{}, nil
		}
		e, err := DecodeEnveloppe(tr.Corps, false)
		if err != nil {
			return Trame{Opcode: OpErrRej, Corps: rejetBytes(ErrPayload)}, nil
		}
		if err := ValiderPayload(tr.Opcode, e.P); err != nil {
			return Trame{Opcode: OpErrRej, Corps: rejetBytes(err)}, nil
		}
		rep, _ := g.dispatch(tr.Opcode, e)
		return Trame{Opcode: tr.Opcode, Corps: rep}, nil
	})
	if err != nil {
		t.Fatalf("NewProfilLocal: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	t.Cleanup(p.Fermer)
	return &sessionLocaleTest{chemin: chemin, t: t}
}

// rejetBytes : payload de rejet hors signature.
func rejetBytes(err error) []byte {
	b, _ := rejet(err)
	return b
}

// sessionLocaleTest : client du profil local.
type sessionLocaleTest struct {
	chemin string
	t      *testing.T
}

// envoyer : trame locale {m, p} -> reponse.
func (s *sessionLocaleTest) envoyer(op Opcode, mission, p string) Trame {
	s.t.Helper()
	conn, err := net.Dial("unix", s.chemin)
	if err != nil {
		s.t.Fatalf("dial: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := EcrireTrame(conn, op, []byte(fmt.Sprintf(`{"m":%q,"p":%s}`, mission, p))); err != nil {
		s.t.Fatalf("EcrireTrame: %v", err)
	}
	rep, err := LireTrame(conn)
	if err != nil {
		s.t.Fatalf("LireTrame: %v", err)
	}
	return rep
}

// envoyerHB : battement, aucune reponse attendue.
func (s *sessionLocaleTest) envoyerHB() {
	s.t.Helper()
	conn, err := net.Dial("unix", s.chemin)
	if err != nil {
		s.t.Fatalf("dial HB: %v", err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte{byte(OpHB)}); err != nil {
		s.t.Fatalf("HB: %v", err)
	}
}

// phaseDe : phase courante de la mission.
func (b *bancLocal) phaseDe(t *testing.T, mission string) Phase {
	t.Helper()
	ph, err := b.hub.PhaseDe(mission)
	if err != nil {
		t.Fatalf("PhaseDe: %v", err)
	}
	return ph
}

// ---- scenario flow01 : cycle nominal sur sessions locales ----

func TestGelFlow01(t *testing.T) {
	skipSiNonLinux(t)
	b := nouveauBancLocal(t)
	pilote := b.ouvrirSession(t, "pilote-1")
	exec := b.ouvrirSession(t, "exec-1")
	recep := b.ouvrirSession(t, "recep-1")
	const m = "M-GEL-FLOW01"

	// N : ouverture par le pilote
	rep := pilote.envoyer(OpMissionDec, m, `{"t":"open","issue":"97","objective":"gel"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("open refuse: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhaseOuverte {
		t.Fatalf("phase attendue OUVERTE, %s", ph)
	}
	// plan
	rep = exec.envoyer(OpPlanReq, m, `{"t":"submit","plan":"sha-plan-1","parent_f":1,"expected_state_rev":"__CURRENT__"}`)
	if !strings.Contains(string(rep.Corps), `"f":1`) {
		t.Fatalf("submit: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhasePlanCritique {
		t.Fatalf("phase attendue PLAN_CRITIQUE, %s", ph)
	}
	// declaration avant pass : refuse (spec section 17)
	rep = exec.envoyer(OpExecDec, m, `{"t":"declare","f":1,"progress":50,"expected_state_rev":1}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrState.Error() {
		t.Fatalf("declare sans pass: %s attendu E_STATE", ref)
	}
	// mismatch opcode / sous-type : trame CRIT:OBS portant un payload
	// pass -> E_OPCODE, rejet sans mutation.
	rep = exec.envoyer(OpCritObs, m, `{"t":"pass","f":1,"review_ref":"r"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrOpcode.Error() {
		t.Fatalf("mismatch attendu E_OPCODE: %s", ref)
	}
	if ph := b.phaseDe(t, m); ph != PhasePlanCritique {
		t.Fatalf("mismatch a mute la mission: %s", ph)
	}
	// revue : open puis pass par le receptionnaire
	if rep = recep.envoyer(OpCritObs, m, `{"t":"open","f":1}`); !okRecu(rep.Corps) {
		t.Fatalf("crit open: %s", rep.Corps)
	}
	// pass par l'auteur du plan : auto-jugement refuse
	rep = exec.envoyer(OpCritDec, m, `{"t":"pass","f":1,"review_ref":"r"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrRole.Error() {
		t.Fatalf("pass par executant: %s attendu E_ROLE", ref)
	}
	rep = recep.envoyer(OpCritDec, m, `{"t":"pass","f":1,"review_ref":"rev-1"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("pass: %s", rep.Corps)
	}
	// execution
	rep = exec.envoyer(OpExecDec, m, `{"t":"declare","f":1,"progress":50,"expected_state_rev":"__CURRENT__"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("declare: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhaseEnExecution {
		t.Fatalf("phase attendue EN_EXECUTION, %s", ph)
	}
	// preuves
	rep = exec.envoyer(OpEvidObs, m, `{"t":"submit","f":1,"evidence":"sha-evid-1","expected_state_rev":"__CURRENT__"}`)
	if !strings.Contains(string(rep.Corps), `"pf":1`) {
		t.Fatalf("evid: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhaseReceptionDemandee {
		t.Fatalf("phase attendue RECEPTION_DEMANDEE, %s", ph)
	}
	// verdict ok
	rep = recep.envoyer(OpVerdDec, m, `{"t":"verdict_ok","f":1,"pf":1,"verdict_id":"v1","verdict_ref":"ref-1"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("verdict_ok: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhaseDecisionApi {
		t.Fatalf("phase attendue DECISION_API, %s", ph)
	}
	// close avant recv_ack : refuse
	rep = pilote.envoyer(OpMissionDec, m, `{"t":"close","decision_ref":"dec-1"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrState.Error() {
		t.Fatalf("close sans recv_ack: %s attendu E_STATE", ref)
	}
	// recv_ack par l'executant
	rep = exec.envoyer(OpMissionDec, m, `{"t":"recv_ack","verdict_id":"v1","f":1,"pf":1}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("recv_ack: %s", rep.Corps)
	}
	// cloture par le pilote
	rep = pilote.envoyer(OpMissionDec, m, `{"t":"close","decision_ref":"dec-1"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("close: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhaseCloture {
		t.Fatalf("phase attendue CLOTURE, %s", ph)
	}
	// mission terminale : toute transition refuse
	rep = exec.envoyer(OpPlanReq, m, `{"t":"submit","plan":"sha-x","parent_f":1,"expected_state_rev":1}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrState.Error() {
		t.Fatalf("submit apres cloture: %s attendu E_STATE", ref)
	}
	// audit : chaque evenement est trace, notifications stables
	if n := len(b.journal.Lignes()); n < 12 {
		t.Fatalf("journal trop court: %d lignes", n)
	}
	if b.hub.DernierEventID() < 8 {
		t.Fatalf("event_id attendu >= 8, %d", b.hub.DernierEventID())
	}
	if err := b.journal.Verifier(); err != nil {
		t.Fatalf("chaine d'audit invalide: %v", err)
	}
}

// ---- scenario mvps01 : plafond et voûte ----

func TestGelMvps01(t *testing.T) {
	skipSiNonLinux(t)
	b := nouveauBancLocal(t)
	pilote := b.ouvrirSession(t, "pilote-1")
	exec := b.ouvrirSession(t, "exec-1")
	recep := b.ouvrirSession(t, "recep-1")
	const m = "M-GEL-MVPS01"

	if rep := pilote.envoyer(OpMissionDec, m, `{"t":"open","issue":"97","objective":"vault"}`); !okRecu(rep.Corps) {
		t.Fatalf("open: %s", rep.Corps)
	}
	if rep := exec.envoyer(OpPlanReq, m, `{"t":"submit","plan":"sha-p","parent_f":1,"expected_state_rev":1}`); !strings.Contains(string(rep.Corps), `"f":1`) {
		t.Fatalf("submit: %s", rep.Corps)
	}
	recep.envoyer(OpCritObs, m, `{"t":"open","f":1}`)
	recep.envoyer(OpCritDec, m, `{"t":"pass","f":1,"review_ref":"r"}`)

	// grant par le non-pilote : refuse
	rep := exec.envoyer(OpVerdDec, m, `{"t":"grant","grant_id":"g1","f":1,"pf":1,"amount_minor":1,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrRole.Error() {
		t.Fatalf("grant par executant: %s attendu E_ROLE", ref)
	}
	// plafond : call 600 > 500 : refuse, sans mutation
	rep = pilote.envoyer(OpVerdDec, m, `{"t":"grant","grant_id":"g1","f":1,"pf":1,"amount_minor":600,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrPolicy.Error() {
		t.Fatalf("hors plafond: %s attendu E_POLICY", ref)
	}
	if _, err := b.vault.GrantDe(m, "g1"); err == nil {
		t.Fatalf("grant hors plafond ne doit pas exister")
	}
	// grant dans les bornes
	rep = pilote.envoyer(OpVerdDec, m, `{"t":"grant","grant_id":"g1","f":1,"pf":1,"amount_minor":500,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("grant: %s", rep.Corps)
	}
	// reservation partielle interdite ; plafond avant envoi
	if err := b.vault.Reserver(m, "g1", 600); err != ErrPolicy {
		t.Fatalf("reservation 600: %v attendu E_POLICY", err)
	}
	if err := b.vault.Reserver(m, "g1", 200); err != nil {
		t.Fatalf("reservation 200: %v", err)
	}
	if err := b.vault.Reserver(m, "g1", 100); err != ErrState {
		t.Fatalf("double reservation: %v attendu E_STATE", err)
	}
	// reglement partiel, liberation, nouvelle reservation
	if err := b.vault.Regler(m, "g1", 50); err != nil {
		t.Fatalf("reglement 50: %v", err)
	}
	if err := b.vault.Reserver(m, "g1", 350); err != nil {
		t.Fatalf("reservation 350: %v", err)
	}
	if err := b.vault.Regler(m, "g1", 351); err != ErrPayload {
		t.Fatalf("reglement 351: %v attendu E_PAYLOAD", err)
	}
	if err := b.vault.Regler(m, "g1", 350); err != nil {
		t.Fatalf("reglement 350: %v", err)
	}
	if err := b.vault.Regler(m, "g1", 100); err != ErrState {
		t.Fatalf("reglement sans reservation: %v attendu E_STATE", err)
	}
	g, err := b.vault.GrantDe(m, "g1")
	if err != nil {
		t.Fatalf("GrantDe: %v", err)
	}
	if g.Etat != GrantActif || g.Consomme != 400 || g.Reserve != 0 {
		t.Fatalf("solde attendu: etat=%s consomme=%d reserve=%d", g.Etat, g.Consomme, g.Reserve)
	}
	// dernier troncon : epuisement exact du plafond
	if err := b.vault.Reserver(m, "g1", 100); err != nil {
		t.Fatalf("reservation 100: %v", err)
	}
	if err := b.vault.Regler(m, "g1", 100); err != nil {
		t.Fatalf("reglement 100: %v", err)
	}
	g, err = b.vault.GrantDe(m, "g1")
	if err != nil {
		t.Fatalf("GrantDe: %v", err)
	}
	if g.Etat != GrantEpuise || g.Consomme != 500 {
		t.Fatalf("voûte epuisee attendue: etat=%s consomme=%d", g.Etat, g.Consomme)
	}
	// grant epuise : plus aucune reservation
	if err := b.vault.Reserver(m, "g1", 1); err != ErrState {
		t.Fatalf("reservation sur grant epuise: %v attendu E_STATE", err)
	}
	// doublon idempotent : meme payload, meme objet, effet non rejoue
	rep = pilote.envoyer(OpVerdDec, m, `{"t":"grant","grant_id":"g1","f":1,"pf":1,"amount_minor":500,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`)
	if !okRecu(rep.Corps) {
		t.Fatalf("grant idempotent: %s", rep.Corps)
	}
	// payload different, meme id : conflit
	rep = pilote.envoyer(OpVerdDec, m, `{"t":"grant","grant_id":"g1","f":1,"pf":1,"amount_minor":400,"currency":"EUR","scope":"call","ttl_seconds":60,"policy_id":"coord-default-v1"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrConflict.Error() {
		t.Fatalf("conflit: %s attendu E_CONFLICT", ref)
	}
	// annulation par le pilote, rejet par le non-pilote
	rep = exec.envoyer(OpVerdRej, m, `{"t":"deny","grant_id":"g1","reason_ref":"r"}`)
	if ref := lireRejet(t, rep.Corps); ref != ErrRole.Error() {
		t.Fatalf("deny par executant: %s attendu E_ROLE", ref)
	}
}

// ---- scenario oa81 : verdict, rejeu, session distante TLS ----

// clientDistant : client du profil distant, sequence q par direction.
type clientDistant struct {
	t        *testing.T
	conn     *tls.Conn
	secret   []byte
	s        string
	i        string
	qSuivant uint64
}

// envoyer : enveloppe distante signee ; retourne le payload de
// reponse.
func (c *clientDistant) envoyer(op Opcode, mission, p string) []byte {
	c.t.Helper()
	c.qSuivant++
	e := &Enveloppe{V: VersionEnveloppe, S: c.s, I: c.i, Q: c.qSuivant, Distant: true}
	if mission != "" {
		e.M = &mission
	}
	e.P = []byte(p)
	e.K = base64URLEncode(hmacDistant(c.secret, DirectionEntrante, op, e))
	corps, err := encoderEnveloppeDistante(e)
	if err != nil {
		c.t.Fatalf("encoder: %v", err)
	}
	c.envoyerBrut(op, corps)
	tr, err := LireTrame(c.conn)
	if err != nil {
		c.t.Fatalf("LireTrame: %v", err)
	}
	rep, err := DecodeEnveloppe(tr.Corps, true)
	if err != nil {
		c.t.Fatalf("DecodeEnveloppe: %v", err)
	}
	mac, err := base64URL(rep.K)
	if err != nil || !hmac.Equal(mac, hmacDistant(c.secret, DirectionSortante, tr.Opcode, rep)) {
		c.t.Fatalf("HMAC sortant invalide")
	}
	if rep.Q != c.qSuivant {
		c.t.Fatalf("q reponse %d attendu %d", rep.Q, c.qSuivant)
	}
	return rep.P
}

// envoyerBrut : ecrit une trame distante deja encodee.
func (c *clientDistant) envoyerBrut(op Opcode, corps []byte) {
	c.t.Helper()
	c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	if err := EcrireTrame(c.conn, op, corps); err != nil {
		c.t.Fatalf("EcrireTrame: %v", err)
	}
}

// envoyerHB : battement distant, aucune reponse attendue.
func (c *clientDistant) envoyerHB() {
	c.t.Helper()
	c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.conn.Write([]byte{byte(OpHB)}); err != nil {
		c.t.Fatalf("HB distant: %v", err)
	}
}

// TestGelOa81 : cycle verdict_nok puis verdict_ok sur sessions
// distantes TLS 1.3 mutuelles, rejeu (i, q) a contenu identique.
func TestGelOa81(t *testing.T) {
	skipSiNonLinux(t)
	b := nouveauBancLocal(t)
	ca := nouvelleAutorite(t)
	certServeur := ca.certificatTest(t, "hub-gel", true)
	secrets := map[string][]byte{
		"pilote-1": []byte("secret-pilote"), "exec-1": []byte("secret-exec"), "recep-1": []byte("secret-recep"),
	}
	p, err := NewProfilDistant("127.0.0.1:0", secrets, certServeur, ca.pool, func(op Opcode, e *Enveloppe) ([]byte, error) {
		if err := ValiderPayload(op, e.P); err != nil {
			return nil, err
		}
		g := &pontGel{hub: b.hub, vault: b.vault, sc: b.sc, participant: e.I, role: roleDe(e.I)}
		return g.dispatch(op, e)
	}, b.journal, func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatalf("NewProfilDistant: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	t.Cleanup(p.Fermer)
	addr := p.AddrLocale()

	nouveauClient := func(nom string) *clientDistant {
		cert := ca.certificatTest(t, nom, false)
		conn, err := tls.Dial("tcp", addr, &tls.Config{
			MinVersion:         tls.VersionTLS13,
			Certificates:       []tls.Certificate{cert},
			InsecureSkipVerify: true, // banc : certificat ephemere de test
		})
		if err != nil {
			t.Fatalf("dial %s: %v", nom, err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		return &clientDistant{t: t, conn: conn, secret: secrets[nom], s: "01GEL", i: nom, qSuivant: 0}
	}
	pilote := nouveauClient("pilote-1")
	exec := nouveauClient("exec-1")
	recep := nouveauClient("recep-1")
	const m = "M-GEL-OA81"

	// cycle nominal jusqu'aux preuves
	if rep := pilote.envoyer(OpMissionDec, m, `{"t":"open","issue":"81","objective":"rejeu"}`); !okRecu(rep) {
		t.Fatalf("open: %s", rep)
	}
	if rep := exec.envoyer(OpPlanReq, m, `{"t":"submit","plan":"sha-p1","parent_f":1,"expected_state_rev":1}`); !strings.Contains(string(rep), `"f":1`) {
		t.Fatalf("submit: %s", rep)
	}
	recep.envoyer(OpCritObs, m, `{"t":"open","f":1}`)
	recep.envoyer(OpCritDec, m, `{"t":"pass","f":1,"review_ref":"r"}`)
	exec.envoyer(OpExecDec, m, `{"t":"declare","f":1,"progress":100,"expected_state_rev":1}`)
	if rep := exec.envoyer(OpEvidObs, m, `{"t":"submit","f":1,"evidence":"sha-e1","expected_state_rev":1}`); !strings.Contains(string(rep), `"pf":1`) {
		t.Fatalf("evid: %s", rep)
	}
	// verdict NOK : le cycle doit reprendre par un nouveau plan
	if rep := recep.envoyer(OpVerdRej, m, `{"t":"verdict_nok","f":1,"pf":1,"reason_ref":"livrable-a-corriger"}`); !okRecu(rep) {
		t.Fatalf("verdict_nok: %s", rep)
	}
	// recv_ack apres nok : refuse
	if rep := exec.envoyer(OpMissionDec, m, `{"t":"recv_ack","verdict_id":"v1","f":1,"pf":1}`); okRecu(rep) {
		t.Fatalf("recv_ack apres nok accepte: %s", rep)
	}
	// nouveau cycle : nouveau plan, nouvelle revue, nouvelles preuves
	if rep := exec.envoyer(OpPlanReq, m, `{"t":"submit","plan":"sha-p2","parent_f":1,"expected_state_rev":1}`); !strings.Contains(string(rep), `"f":2`) {
		t.Fatalf("second plan: %s", rep)
	}
	recep.envoyer(OpCritObs, m, `{"t":"open","f":2}`)
	recep.envoyer(OpCritDec, m, `{"t":"pass","f":2,"review_ref":"r2"}`)
	exec.envoyer(OpExecDec, m, `{"t":"declare","f":2,"progress":100,"expected_state_rev":1}`)
	if rep := exec.envoyer(OpEvidObs, m, `{"t":"submit","f":2,"evidence":"sha-e2","expected_state_rev":1}`); !strings.Contains(string(rep), `"pf":2`) {
		t.Fatalf("evid 2: %s", rep)
	}
	if rep := recep.envoyer(OpVerdDec, m, `{"t":"verdict_ok","f":2,"pf":2,"verdict_id":"v2","verdict_ref":"conforme"}`); !okRecu(rep) {
		t.Fatalf("verdict_ok: %s", rep)
	}
	// rejeu : doublon (i, q) a contenu identique, immediat, sur la
	// meme session → reponse enregistree renvoyee, effet non rejoue.
	e := &Enveloppe{V: VersionEnveloppe, S: recep.s, I: recep.i, Q: recep.qSuivant, Distant: true}
	mm := m
	e.M = &mm
	e.P = []byte(`{"t":"verdict_ok","f":2,"pf":2,"verdict_id":"v2","verdict_ref":"conforme"}`)
	e.K = base64URLEncode(hmacDistant(recep.secret, DirectionEntrante, OpVerdDec, e))
	corps, err := encoderEnveloppeDistante(e)
	if err != nil {
		t.Fatalf("encoder rejeu: %v", err)
	}
	recep.envoyerBrut(OpVerdDec, corps)
	tr, err := LireTrame(recep.conn)
	if err != nil {
		t.Fatalf("rejeu: reponse attendue, %v", err)
	}
	rep, err := DecodeEnveloppe(tr.Corps, true)
	if err != nil {
		t.Fatalf("rejeu: reponse illisible: %v", err)
	}
	if tr.Opcode != OpVerdDec || !okRecu(rep.P) {
		t.Fatalf("rejeu: reponse enregistree attendue, opcode=%s p=%s", tr.Opcode, rep.P)
	}
	if ph := b.phaseDe(t, m); ph != PhaseDecisionApi {
		t.Fatalf("rejeu a mute la mission: %s", ph)
	}
	// ack puis cloture
	if rep := exec.envoyer(OpMissionDec, m, `{"t":"recv_ack","verdict_id":"v2","f":2,"pf":2}`); !okRecu(rep) {
		t.Fatalf("recv_ack: %s", rep)
	}
	if rep := pilote.envoyer(OpMissionDec, m, `{"t":"close","decision_ref":"dec-1"}`); !okRecu(rep) {
		t.Fatalf("close: %s", rep)
	}
	if ph := b.phaseDe(t, m); ph != PhaseCloture {
		t.Fatalf("phase attendue CLOTURE, %s", ph)
	}
	// vecteur de mismatch : trame CRIT:OBS portant un payload pass.
	// Le handler distant recoit l'opcode reel de la trame : la
	// coherence opcode / sous-type est verifiee, rejet E_OPCODE,
	// session fermee, aucun effet sur la mission.
	intrus := nouveauClient("recep-1")
	ei := &Enveloppe{V: VersionEnveloppe, S: intrus.s, I: intrus.i, Q: 1, Distant: true}
	mmI := m
	ei.M = &mmI
	ei.P = []byte(`{"t":"pass","f":1,"review_ref":"r"}`)
	ei.K = base64URLEncode(hmacDistant(intrus.secret, DirectionEntrante, OpCritObs, ei))
	corpsI, err := encoderEnveloppeDistante(ei)
	if err != nil {
		t.Fatalf("encoder mismatch: %v", err)
	}
	intrus.envoyerBrut(OpCritObs, corpsI)
	if _, err := LireTrame(intrus.conn); err == nil {
		t.Fatalf("mismatch opcode/sous-type: session fermee attendue")
	}
	if ph := b.phaseDe(t, m); ph != PhaseCloture {
		t.Fatalf("mismatch a mute la mission: %s", ph)
	}
	if !strings.Contains(strings.Join(b.journal.Lignes(), "\n"), ErrOpcode.Error()) {
		t.Fatalf("rejet E_OPCODE attendu dans l'audit")
	}
	if err := b.journal.Verifier(); err != nil {
		t.Fatalf("chaine d'audit invalide: %v", err)
	}
}

// ---- sessions locale et distante concurrentes dans la meme mission ----

func TestGelSessionsConcurrentes(t *testing.T) {
	skipSiNonLinux(t)
	b := nouveauBancLocal(t)
	const m = "M-GEL-CONCUR"
	// sessions locales : pilote et executant
	pilote := b.ouvrirSession(t, "pilote-1")
	exec := b.ouvrirSession(t, "exec-1")
	// session distante : receptionnaire, TLS 1.3 mutuel
	ca := nouvelleAutorite(t)
	secrets := map[string][]byte{"recep-1": []byte("secret-recep")}
	p, err := NewProfilDistant("127.0.0.1:0", secrets, ca.certificatTest(t, "hub-gel", true), ca.pool, func(op Opcode, e *Enveloppe) ([]byte, error) {
		if err := ValiderPayload(op, e.P); err != nil {
			return nil, err
		}
		g := &pontGel{hub: b.hub, vault: b.vault, sc: b.sc, participant: e.I, role: roleDe(e.I)}
		return g.dispatch(op, e)
	}, b.journal, func() time.Time { return time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatalf("NewProfilDistant: %v", err)
	}
	if err := p.Demarrer(); err != nil {
		t.Fatalf("Demarrer: %v", err)
	}
	t.Cleanup(p.Fermer)
	cert := ca.certificatTest(t, "recep-1", false)
	conn, err := tls.Dial("tcp", p.AddrLocale(), &tls.Config{
		MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}, InsecureSkipVerify: true,
	})
	if err != nil {
		t.Fatalf("dial distant: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	recep := &clientDistant{t: t, conn: conn, secret: secrets["recep-1"], s: "01GEL", i: "recep-1", qSuivant: 0}

	// ouverture locale
	if rep := pilote.envoyer(OpMissionDec, m, `{"t":"open","issue":"97","objective":"concurrence"}`); !okRecu(rep.Corps) {
		t.Fatalf("open: %s", rep.Corps)
	}
	// plan local
	if rep := exec.envoyer(OpPlanReq, m, `{"t":"submit","plan":"sha-p","parent_f":1,"expected_state_rev":1}`); !strings.Contains(string(rep.Corps), `"f":1`) {
		t.Fatalf("plan: %s", rep.Corps)
	}
	// battements concurrents pendant la revue distante : les sessions
	// locale et distante vivent en parallele sur la meme mission.
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); exec.envoyerHB() }()
	go func() { defer wg.Done(); pilote.envoyerHB() }()
	go func() { defer wg.Done(); recep.envoyerHB() }()
	if rep := recep.envoyer(OpCritObs, m, `{"t":"open","f":1}`); !okRecu(rep) {
		t.Fatalf("crit distant: %s", rep)
	}
	wg.Wait()
	if rep := recep.envoyer(OpCritDec, m, `{"t":"pass","f":1,"review_ref":"r"}`); !okRecu(rep) {
		t.Fatalf("pass distant: %s", rep)
	}
	if rep := exec.envoyer(OpExecDec, m, `{"t":"declare","f":1,"progress":100,"expected_state_rev":1}`); !okRecu(rep.Corps) {
		t.Fatalf("declare: %s", rep.Corps)
	}
	if rep := exec.envoyer(OpEvidObs, m, `{"t":"submit","f":1,"evidence":"sha-e","expected_state_rev":1}`); !strings.Contains(string(rep.Corps), `"pf":1`) {
		t.Fatalf("evid: %s", rep.Corps)
	}
	if rep := recep.envoyer(OpVerdDec, m, `{"t":"verdict_ok","f":1,"pf":1,"verdict_id":"v1","verdict_ref":"r"}`); !okRecu(rep) {
		t.Fatalf("verdict distant: %s", rep)
	}
	if rep := exec.envoyer(OpMissionDec, m, `{"t":"recv_ack","verdict_id":"v1","f":1,"pf":1}`); !okRecu(rep.Corps) {
		t.Fatalf("ack local: %s", rep.Corps)
	}
	if rep := pilote.envoyer(OpMissionDec, m, `{"t":"close","decision_ref":"dec"}`); !okRecu(rep.Corps) {
		t.Fatalf("close local: %s", rep.Corps)
	}
	if ph := b.phaseDe(t, m); ph != PhaseCloture {
		t.Fatalf("phase attendue CLOTURE, %s", ph)
	}
	// audit : chaine verifiable a travers les deux profils
	if err := b.journal.Verifier(); err != nil {
		t.Fatalf("chaine d'audit invalide: %v", err)
	}
}
