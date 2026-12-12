// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net"
	"sync"
	"time"
)

// Constantes du profil distant (spec v6, section 9).
const (
	DirectionEntrante = "in"  // participant -> hub
	DirectionSortante = "out" // hub -> participant

	// preambuleHMAC : UTF-8 de "COORD-LANG-RAIL/6" suivi de l'octet nul.
	preambuleHMAC = "COORD-LANG-RAIL/6\x00"
)

// TraiteurDistant : traitement d'une enveloppe distante validee
// (HMAC verifie, sequence correcte), avec l'opcode reellement recu
// dans la trame : le traitement doit verifier la coherence opcode /
// sous-type et rejeter tout mismatch (E_OPCODE). Retourne le payload
// de reponse (nil = aucune reponse) ou une erreur : toute erreur ferme
// la session.
type TraiteurDistant func(op Opcode, e *Enveloppe) ([]byte, error)

// ProfilDistant : profil de transport distant du rail CLRC/6 (spec
// v6, section 9) : TLS 1.3 mutuel, secret HMAC distinct par
// participant (jamais transmis, jamais expose au LLM), sequence q
// par direction initiee a 1, deduplication (i, q), verification en
// temps constant. Fail-closed : sans certificat client valide, sans
// secret connu, HMAC invalide ou ecart de sequence → rejet et
// fermeture de session, sans ecriture partielle.
type ProfilDistant struct {
	Addr      string
	Secrets   map[string][]byte // CN du certificat client -> secret HMAC
	Cert      tls.Certificate   // certificat serveur
	ClientCAs *x509.CertPool    // CA validant les certificats clients
	Traiter   TraiteurDistant

	journal *Journal
	horloge func() time.Time

	mu    sync.Mutex
	ln    net.Listener
	conns map[net.Conn]struct{}
	ferme bool
	wg    sync.WaitGroup
}

// NewProfilDistant : profil distant sur une adresse TCP. journal
// optionnel (fortement recommande). horloge injectable (nil = temps
// reel).
func NewProfilDistant(addr string, secrets map[string][]byte, cert tls.Certificate, cas *x509.CertPool, traiter TraiteurDistant, j *Journal, horloge func() time.Time) (*ProfilDistant, error) {
	if addr == "" || traiter == nil || cas == nil || len(secrets) == 0 {
		return nil, ErrProfile
	}
	if horloge == nil {
		horloge = time.Now
	}
	return &ProfilDistant{
		Addr:      addr,
		Secrets:   secrets,
		Cert:      cert,
		ClientCAs: cas,
		Traiter:   traiter,
		journal:   j,
		horloge:   horloge,
		conns:     make(map[net.Conn]struct{}),
	}, nil
}

// Demarrer : ecoute TLS 1.3 mutuelle sur l'adresse donnee.
func (p *ProfilDistant) Demarrer() error {
	p.mu.Lock()
	if p.ferme || p.ln != nil {
		p.mu.Unlock()
		return ErrState
	}
	p.mu.Unlock()
	cfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    p.ClientCAs,
		Certificates: []tls.Certificate{p.Cert},
	}
	ln, err := tls.Listen("tcp", p.Addr, cfg)
	if err != nil {
		return ErrProfile
	}
	p.mu.Lock()
	p.ln = ln
	p.mu.Unlock()
	p.wg.Add(1)
	go p.boucleAccept(ln)
	return nil
}

// Fermer : ferme l'ecoute et toutes les sessions actives. Idempotent.
// Rotation de cle : appeler Fermer puis redemarrer avec les nouveaux
// secrets ; toutes les sessions sont fermees (spec v6, section 9).
func (p *ProfilDistant) Fermer() {
	p.mu.Lock()
	if p.ferme {
		p.mu.Unlock()
		return
	}
	p.ferme = true
	var ln net.Listener
	if p.ln != nil {
		ln = p.ln
		p.ln = nil
	}
	conns := make([]net.Conn, 0, len(p.conns))
	for c := range p.conns {
		conns = append(conns, c)
	}
	p.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	p.wg.Wait()
	p.auditer("session_distante_arret", "")
}

// AddrLocale : adresse reellement ecoute (utile quand l'adresse
// fournie utilisait le port 0).
func (p *ProfilDistant) AddrLocale() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ln == nil {
		return ""
	}
	return p.ln.Addr().String()
}

// boucleAccept : accepte, exige un certificat client valide, resout
// le secret HMAC du participant par le CN du certificat. Sans secret
// connu : fermeture immediate, E_AUTH (fail-closed).
func (p *ProfilDistant) boucleAccept(ln net.Listener) {
	defer p.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		tlsConn, ok := conn.(*tls.Conn)
		if !ok {
			_ = conn.Close()
			continue
		}
		if err := tlsConn.Handshake(); err != nil {
			_ = tlsConn.Close()
			continue
		}
		cn := ""
		etat := tlsConn.ConnectionState()
		if len(etat.PeerCertificates) > 0 {
			cn = etat.PeerCertificates[0].Subject.CommonName
		}
		p.mu.Lock()
		secret, ok := p.Secrets[cn]
		if !ok || len(secret) == 0 {
			p.mu.Unlock()
			p.auditer("session_distante_refus", ErrAuth.Error())
			_ = tlsConn.Close()
			continue
		}
		if p.ferme {
			p.mu.Unlock()
			_ = tlsConn.Close()
			return
		}
		p.conns[tlsConn] = struct{}{}
		p.mu.Unlock()
		p.auditer("session_distante_ouverte", cn)
		p.wg.Add(1)
		go p.servir(tlsConn, cn, secret)
	}
}

// sessionDistante : etat de sequence d'une session distant.
// q attendu cote entrant, dernier message accepte et sa reponse
// enregistree (deduplication a contenu identique sans rejou l'effet).
type sessionDistante struct {
	id           string // s du participant, fixe a partir du premier message
	participant  string // i du participant, fixe a partir du premier message
	qAttendu     uint64
	dernierQ     uint64
	dernierCorps []byte
	derniereRep  []byte
	commence     bool
}

// servir : boucle d'une session distante. HB : accepte uniquement sur
// session authentifiee, n'avance pas q, ne change aucun etat.
func (p *ProfilDistant) servir(conn *tls.Conn, cn string, secret []byte) {
	defer p.wg.Done()
	defer func() {
		p.mu.Lock()
		delete(p.conns, conn)
		p.mu.Unlock()
		_ = conn.Close()
	}()
	st := &sessionDistante{qAttendu: 1}
	for {
		t, err := LireTrame(conn)
		if err != nil {
			p.auditer("session_distante_trame_invalide", err.Error())
			return
		}
		if t.HB {
			continue
		}
		e, err := DecodeEnveloppe(t.Corps, true)
		if err != nil {
			p.auditer("session_distante_rejet", err.Error())
			return
		}
		// identite de session : s et i fixes a partir du premier message.
		if !st.commence {
			st.id, st.participant, st.commence = e.S, e.I, true
		} else if e.S != st.id || e.I != st.participant {
			p.auditer("session_distante_rejet", ErrPayload.Error())
			return
		}
		// HMAC en temps constant.
		mac, err := base64URL(e.K)
		if err != nil {
			p.auditer("session_distante_rejet", ErrProfile.Error())
			return
		}
		if !hmac.Equal(mac, hmacDistant(secret, DirectionEntrante, t.Opcode, e)) {
			p.auditer("session_distante_rejet", ErrAuth.Error())
			return
		}
		corps := jsonCanoniqueSansK(t.Opcode, e)
		// deduplication (i, q) : contenu identique → reponse deja
		// enregistree, sans rejouer l'effet ; contenu different → rejeu.
		if st.commence && st.dernierQ == e.Q {
			if bytes.Equal(corps, st.dernierCorps) {
				p.auditer("session_distante_doublon", "")
				if len(st.derniereRep) > 0 {
					if err := ecrireTrameDistante(conn, secret, t.Opcode, st.id, st.participant, st.dernierQ, st.derniereRep); err != nil {
						return
					}
				}
				continue
			}
			p.auditer("session_distante_rejet", ErrReplay.Error())
			return
		}
		// ecart de sequence : rejet puis fermeture de session.
		if e.Q != st.qAttendu {
			p.auditer("session_distante_rejet", ErrSeqGap.Error())
			return
		}
		rep, err := p.Traiter(t.Opcode, e)
		if err != nil {
			p.auditer("session_distante_rejet", err.Error())
			return
		}
		st.dernierQ = e.Q
		st.dernierCorps = corps
		st.derniereRep = rep
		st.qAttendu = e.Q + 1
		if len(rep) > 0 {
			if err := ecrireTrameDistante(conn, secret, t.Opcode, st.id, st.participant, st.dernierQ, rep); err != nil {
				p.auditer("session_distante_ecriture", err.Error())
				return
			}
		}
	}
}

// ecrireTrameDistante : construit l'enveloppe reponse (v=6, s, i, q
// du message accepte), calcule k sortant, ecrit la trame.
func ecrireTrameDistante(w net.Conn, secret []byte, op Opcode, s, i string, q uint64, reponse []byte) error {
	e := &Enveloppe{
		V:       VersionEnveloppe,
		S:       s,
		I:       i,
		Q:       q,
		P:       reponse,
		Distant: true,
	}
	e.K = base64URLEncode(hmacDistant(secret, DirectionSortante, op, e))
	corps, err := encoderEnveloppeDistante(e)
	if err != nil {
		return err
	}
	return EcrireTrame(w, op, corps)
}

// hmacDistant : HMAC-SHA-256 du message (spec v6, section 9) :
// UTF8("COORD-LANG-RAIL/6\0") || direction || opcode || JSON canonique
// sans k. Le secret n'est jamais transmis.
func hmacDistant(secret []byte, direction string, op Opcode, e *Enveloppe) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(preambuleHMAC))
	h.Write([]byte(direction))
	h.Write([]byte{byte(op)})
	h.Write(jsonCanoniqueSansK(op, e))
	return h.Sum(nil)
}

// jsonCanoniqueSansK : JSON canonique de l'enveloppe sans k (RFC 8785
// sur le sous-ensemble strict du codec : cles triees, sans echappement
// HTML). m nul → null ; p embarque tel que valide.
func jsonCanoniqueSansK(op Opcode, e *Enveloppe) []byte {
	m := map[string]any{
		"m": nil,
		"p": json.RawMessage(e.P),
		"v": e.V,
		"s": e.S,
		"i": e.I,
		"q": e.Q,
	}
	if e.M != nil {
		m["m"] = *e.M
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

// encoderEnveloppeDistante : JSON canonique de l'enveloppe complete
// (avec k), champs distants dans l'ordre alphabetique.
func encoderEnveloppeDistante(e *Enveloppe) ([]byte, error) {
	m := map[string]any{
		"m": nil,
		"p": json.RawMessage(e.P),
		"v": e.V,
		"s": e.S,
		"i": e.I,
		"q": e.Q,
		"k": e.K,
	}
	if e.M != nil {
		m["m"] = *e.M
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// base64URLEncode : base64url sans padding.
func base64URLEncode(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

// base64URL : decodage base64url sans padding.
func base64URL(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

// ulidDistant : identifiant ULID (48 bits horodatage + 80 bits
// aleatoires, base32 Crockford, 26 caracteres).
func ulidDistant(t time.Time) string {
	ms := uint64(t.UnixMilli())
	var b [16]byte
	b[0] = byte(ms >> 40)
	b[1] = byte(ms >> 32)
	b[2] = byte(ms >> 24)
	b[3] = byte(ms >> 16)
	b[4] = byte(ms >> 8)
	b[5] = byte(ms)
	if _, err := rand.Read(b[6:]); err != nil {
		return ""
	}
	const alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	var out [26]byte
	// decodage 128 bits -> 26 x 5 bits
	var bits [130]byte
	for i := 0; i < 16; i++ {
		for j := 0; j < 8; j++ {
			bits[i*8+j] = (b[i] >> (7 - j)) & 1
		}
	}
	for i := 0; i < 26; i++ {
		v := 0
		for j := 0; j < 5; j++ {
			v = v<<1 | int(bits[i*5+j])
		}
		out[i] = alphabet[v]
	}
	return string(out[:])
}

// auditer : entree d'audit du profil distant, role technique hub.
func (p *ProfilDistant) auditer(t, code string) {
	if p.journal == nil {
		return
	}
	_, _ = p.journal.Ajouter(Entree{
		DateUTC: p.horloge().UTC().Format(time.RFC3339),
		Type:    t,
		Role:    RoleHub,
		Code:    code,
	})
}
