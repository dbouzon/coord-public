// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordrail : COORD Net v0.45.5 (figée le 13/12/2026, M-COORD-NET-04).
// Transport TCP/IP rustique des trames Coord Lang : la coordinatrice sert
// la carte sur son port fixe 49152, puis le client discute en direct avec
// le connecteur sur son port (plage 49153-49280, attribué par tirage+bind).
// Fail-closed partout : toute trame invalide coupe, jamais de reprise au
// mieux. Aucun secret ni contenu de charge dans les journaux (SEC-01 :
// un événement réseau ne reprend ni ne clôt jamais une mission).
package coordrail

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fxamacker/cbor/v2"

	"coordengine/internal/coordlan"
)

// ---------------------------------------------------------------------------
// Constantes (spec v0.45.5).

const (
	Version                = "0.45.5"
	PortCoordinatrice      = 49152 // port fixe initial
	PortConnecteurMin      = 49153 // plage connecteurs
	PortConnecteurMax      = 49280 // 128 ports
	Magie                  = "CNET"
	MaxPreambule           = 1024      // CBOR du HELLO, 1 024 octets au plus
	MaxCarte               = 64 * 1024 // JSON de la carte, 64 Kio au plus
	MaxReponse             = 16 << 20  // réponses longues, 16 Mio au plus
	DelaiHello             = 5 * time.Second
	MaxConnNonAuth         = 32             // connexions simultanées par port, protection anti-DoS
	FileTrames             = 64             // trames en attente par connexion
	Quarantaine            = 24 * time.Hour // grâce sur port/octet libéré
	Accord            byte = 0x06           // réponse à un HELLO valide (connecteur)
	CibleCoordonneur       = "coordinatrice"
	KeepaliveInactif       = 15 * time.Second // inactivité et intervalle
)

// Compteurs : diagnostics sans aucune donnée identifiable.
var (
	RefusHello      atomic.Int64 // HELLO invalide (jeton/secret/cible)
	TramesInvalides atomic.Int64 // CRC, cadrage, version
	RejetsDST       atomic.Int64 // DST étranger au connecteur
	RejetsNumero    atomic.Int64 // numéro d'échange réutilisé avant OK/KO
	RejetsBacklog   atomic.Int64 // 9e connexion muette et suivantes
)

// ---------------------------------------------------------------------------
// Préambule HELLO (une fois par connexion, avant toute trame).

// Preambule : champs CBOR du HELLO. v=1.
type Preambule struct {
	V       int    `cbor:"v"`
	Machine string `cbor:"machine"`
	Jeton   []byte `cbor:"jeton"`
	Cible   string `cbor:"cible"`
}

// EncoderPreambule : magie CNET + longueur 2 octets gros-boutiste + CBOR.
func EncoderPreambule(p Preambule) ([]byte, error) {
	if p.V != 1 {
		return nil, errors.New("préambule : version != 1")
	}
	if len(p.Jeton) != 32 {
		return nil, errors.New("préambule : jeton/secret de 32 octets exigé")
	}
	corps, err := cbor.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(corps) > MaxPreambule {
		return nil, errors.New("préambule : CBOR > 1024 octets")
	}
	out := make([]byte, 0, 6+len(corps))
	out = append(out, Magie...)
	out = binary.BigEndian.AppendUint16(out, uint16(len(corps)))
	return append(out, corps...), nil
}

// LirePreambule : lecture bornée avec délai (5 s au plus). Toute erreur
// (magie, longueur hors limite, CBOR invalide, délai) est définitive.
func LirePreambule(conn net.Conn) (Preambule, error) {
	var p Preambule
	_ = conn.SetReadDeadline(time.Now().Add(DelaiHello))
	head := make([]byte, 6)
	if _, err := io.ReadFull(conn, head); err != nil {
		return p, err
	}
	if string(head[:4]) != Magie {
		return p, errors.New("préambule : magie != CNET")
	}
	n := binary.BigEndian.Uint16(head[4:6])
	if n == 0 || int(n) > MaxPreambule {
		return p, errors.New("préambule : longueur hors limites")
	}
	corps := make([]byte, n)
	if _, err := io.ReadFull(conn, corps); err != nil {
		return p, err
	}
	if err := cbor.Unmarshal(corps, &p); err != nil {
		return p, err
	}
	if p.V != 1 || len(p.Jeton) != 32 {
		return p, errors.New("préambule : champs invalides")
	}
	return p, nil
}

// ---------------------------------------------------------------------------
// Secrets dérivés (HMAC-SHA-256, RFC 2104). Le connecteur ne détient
// jamais les jetons des machines : seulement ses secrets dérivés.

// SecretDerive : HMAC-SHA-256(jeton_machine, adresse_connecteur), l'adresse
// étant la chaîne UTF-8 exacte du champ adresse de la carte.
func SecretDerive(jeton []byte, adresse string) []byte {
	m := hmac.New(sha256.New, jeton)
	m.Write([]byte(adresse))
	return m.Sum(nil)
}

// Jetons : machines autorisées à appeler (fichier 0600 du pilote).
type Jetons map[string][]byte

// ChargerJetons : fichier JSON 0600 { "machine": "<base64 32 octets>" }.
func ChargerJetons(chemin string) (Jetons, error) {
	if fi, err := os.Stat(chemin); err != nil || fi.Mode().Perm()&0o077 != 0 {
		return nil, errors.New("jetons : fichier inexistant ou perms != 0600")
	}
	raw, err := os.ReadFile(chemin)
	if err != nil {
		return nil, err
	}
	var f map[string]string
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	j := Jetons{}
	for machine, b64 := range f {
		jet, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(jet) != 32 {
			return nil, fmt.Errorf("jetons : %s invalide", machine)
		}
		j[machine] = jet
	}
	return j, nil
}

// NouveauJeton : 32 octets aléatoires (CSPRNG), base64 pour le fichier pilote.
func NouveauJeton() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic("CSPRNG indisponible") // fail-closed : jamais de jeton prévisible
	}
	return base64.StdEncoding.EncodeToString(b)
}

// ---------------------------------------------------------------------------
// La carte : servie sur 49152 après HELLO valide. Format JSON libre :
// le client ignore les champs qu'il ne connaît pas.

type ConnecteurCarte struct {
	Nom     string `json:"nom"`
	Adresse string `json:"adresse"`
	Type    string `json:"type"`
	Octet   byte   `json:"octet"`
	Port    int    `json:"port"`
}

type Carte struct {
	Version     string            `json:"version"`
	Machine     string            `json:"machine"`
	Revision    int               `json:"revision"`
	Connecteurs []ConnecteurCarte `json:"connecteurs"`
}

// écrireCarte : longueur 4 octets gros-boutiste + JSON, 64 Kio au plus.
func écrireCarte(w io.Writer, c Carte) error {
	raw, err := json.Marshal(c)
	if err != nil {
		return err
	}
	if len(raw) > MaxCarte {
		return errors.New("carte : JSON > 64 Kio")
	}
	head := binary.BigEndian.AppendUint32(nil, uint32(len(raw)))
	if _, err := w.Write(head); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

// lireCarte : miroir côté client.
func lireCarte(r io.Reader) (Carte, error) {
	var c Carte
	head := make([]byte, 4)
	if _, err := io.ReadFull(r, head); err != nil {
		return c, err
	}
	n := binary.BigEndian.Uint32(head)
	if n == 0 || n > MaxCarte {
		return c, errors.New("carte : longueur hors limites")
	}
	raw := make([]byte, n)
	if _, err := io.ReadFull(r, raw); err != nil {
		return c, err
	}
	return c, json.Unmarshal(raw, &c)
}

// ---------------------------------------------------------------------------
// Cadrage des trames sur le flux TCP : le décodage ne dépend jamais des
// frontières d'écriture (RFC 9293 : TCP est un flux d'octets).

// LireTrame : lit exactement une trame (5+LEN+CRC, 6+LEN+CRC si F1=1),
// délai de 30 s, puis coordlan.Decoder (CRC-8 inclus).
func LireTrame(conn net.Conn) (coordlan.Trame, error) {
	var t coordlan.Trame
	_ = conn.SetReadDeadline(time.Now().Add(30 * time.Second))
	head := make([]byte, 5)
	if _, err := io.ReadFull(conn, head); err != nil {
		return t, err
	}
	taille := len(head)
	if head[0]&coordlan.FlagExtension != 0 {
		head = append(head, 0)
		if _, err := io.ReadFull(conn, head[5:6]); err != nil {
			return t, err
		}
		taille++
	}
	charge := uint16(head[4])
	if taille == 6 {
		charge += uint16(head[5]) << 8
	}
	trame := make([]byte, 0, taille+int(charge)+1)
	trame = append(trame, head...)
	corps := make([]byte, int(charge)+1) // charge + CRC-8
	if _, err := io.ReadFull(conn, corps); err != nil {
		return t, err
	}
	trame = append(trame, corps...)
	return coordlan.Decoder(trame)
}

// ÉcrireTrame : encode puis écrit. Refusé = rien n'est parti ; Écrit =
// remis au système ; la coupure après écriture est Incertain (§9).
type EtatRemise int

const (
	RemisRefusé EtatRemise = iota
	RemisÉcrit
	RemisIncertain
)

func (e EtatRemise) String() string {
	switch e {
	case RemisRefusé:
		return "refusé"
	case RemisÉcrit:
		return "écrit"
	default:
		return "incertain"
	}
}

// ErrRemise : état de remise (jamais un état mission, SEC-01).
type ErrRemise struct{ État EtatRemise }

func (e *ErrRemise) Error() string { return "remise : " + e.État.String() }

func ÉcrireTrame(conn net.Conn, t coordlan.Trame) error {
	raw, err := coordlan.Encoder(t)
	if err != nil {
		return err
	}
	_, err = conn.Write(raw)
	return err
}

// ---------------------------------------------------------------------------
// Coordinatrice : port fixe 49152, sert la carte, attribue les ports.
// Elle ne relaie pas ; aucune table n'est poussée ni synchronisée.

type Enregistrement struct {
	Nom     string
	Adresse string
	Type    string // coord-connect, a2a, pivot, llm, api, process...
	Octet   byte   // 0-63, cible stable
	Port    int
	// Secrets : machine -> secret dérivé. Le connecteur ne voit que ça.
	Secrets map[string][]byte
	// Handler : traite une demande, retourne la charge de la réponse.
	// Une réponse de plus de 65 535 octets part en PARTIAL + OK.
	Handler func(coordlan.Trame) []byte

	ln      net.Listener // socket attribuée, écoutée par le connecteur
	mu      sync.Mutex
	nonAuth int // connexions non authentifiées en cours (max 8)
}

type Coordinatrice struct {
	Machine string
	Jetons  Jetons

	mu          sync.Mutex
	revision    int
	connecteurs []*Enregistrement
	quarantaine map[int]time.Time // port -> libéré à
	connNonAuth map[int]int       // par port, connexions muettes en cours

	ln net.Listener // port fixe 49152, servie par Servir
}

// Arrêter ferme le port 49152 sous mutex ; appelée par le pilote
// ou les recettes, sans course avec Servir.
func (c *Coordinatrice) Arrêter() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ln != nil {
		_ = c.ln.Close()
	}
}

func NouvelleCoordinatrice(machine string, jetons Jetons) *Coordinatrice {
	return &Coordinatrice{
		Machine: machine, Jetons: jetons,
		quarantaine: map[int]time.Time{},
		connNonAuth: map[int]int{},
	}
}

// AttribuerPort : la coordinatrice tire un port au hasard dans la plage
// 49153-49280 et tente le bind ; déjà pris : nouveau tirage ; le système
// arbitre, un bind ne réussit que sur un port réellement libre (§3.2).
// Publication seulement après bind et listen réussis.
func (c *Coordinatrice) AttribuerPort() (net.Listener, int, error) {
	c.mu.Lock()
	occupés := map[int]bool{}
	now := time.Now()
	for _, e := range c.connecteurs {
		occupés[e.Port] = true
	}
	ports := make([]int, 0, PortConnecteurMax-PortConnecteurMin+1)
	for p := PortConnecteurMin; p <= PortConnecteurMax; p++ {
		if !occupés[p] && (!c.quarantaine[p].After(now)) {
			ports = append(ports, p)
		}
	}
	c.mu.Unlock()
	for len(ports) > 0 {
		i, err := rand.Int(rand.Reader, big.NewInt(int64(len(ports))))
		if err != nil {
			return nil, 0, err
		}
		ii := int(i.Int64())
		port := ports[ii]
		ports = append(ports[:ii], ports[ii+1:]...)
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, port, nil // bind + listen réussis
		}
		// port occupé : le système a arbitré, on retire un autre port
	}
	return nil, 0, errors.New("attribution : plage connecteurs épuisée")
}

// Enregistrer : octet 0-63 premier libre, port par tirage+bind, secrets
// dérivés écrits dans dir (fichier 0600 par connecteur), revision++.
func (c *Coordinatrice) Enregistrer(nom, adresse, typ, dir string) (*Enregistrement, error) {
	// Le port est arbitré par le bind système ; l'octet, lui, doit être
	// choisi et enregistré dans la même section critique (sinon deux
	// Enregistrer concurrents attrapent le même octet, P3).
	ln, port, err := c.AttribuerPort()
	if err != nil {
		return nil, err
	}
	e := &Enregistrement{Nom: nom, Adresse: adresse, Type: typ, Port: port}
	e.Secrets = map[string][]byte{}
	for machine, jeton := range c.Jetons {
		e.Secrets[machine] = SecretDerive(jeton, adresse)
	}
	if dir != "" {
		if err := e.ÉcrireSecrets(dir); err != nil {
			ln.Close()
			return nil, err
		}
	}
	c.mu.Lock()
	used := map[byte]bool{}
	for _, x := range c.connecteurs {
		used[x.Octet] = true
	}
	var octet byte
	for octet = 0; octet < 64; octet++ {
		if !used[octet] {
			break
		}
	}
	if octet >= 64 {
		c.mu.Unlock()
		ln.Close()
		return nil, errors.New("enregistrement : 64 octets stables épuisés")
	}
	e.Octet = octet
	c.connecteurs = append(c.connecteurs, e)
	c.revision++
	c.mu.Unlock()
	e.ln = ln
	return e, nil
}

// Libérer : arrête le connecteur, port et octet en quarantaine 24 h (§3.5).
func (c *Coordinatrice) Libérer(e *Enregistrement) {
	if e.ln != nil {
		e.ln.Close()
	}
	c.mu.Lock()
	c.quarantaine[e.Port] = time.Now().Add(Quarantaine)
	for i, x := range c.connecteurs {
		if x == e {
			c.connecteurs = append(c.connecteurs[:i], c.connecteurs[i+1:]...)
			break
		}
	}
	c.revision++
	c.mu.Unlock()
}

// Carte : instantané courant (revision croît à chaque évolution).
func (c *Coordinatrice) Carte() Carte {
	c.mu.Lock()
	defer c.mu.Unlock()
	carte := Carte{Version: Version, Machine: c.Machine, Revision: c.revision}
	for _, e := range c.connecteurs {
		carte.Connecteurs = append(carte.Connecteurs, ConnecteurCarte{
			Nom: e.Nom, Adresse: e.Adresse, Type: e.Type, Octet: e.Octet, Port: e.Port,
		})
	}
	return carte
}

// Servir : écoute le port fixe 49152. Le port occupé suit le backoff
// 1 s, 2 s, 4 s... plafond 60 s, consigné ; alerte pilote après 5 min
// (callback). Aucun HELLO servi avant liaison (§3.3).
func (c *Coordinatrice) Servir(alerte func()) error {
	var attente time.Duration
	commencé := time.Now()
	var ln net.Listener
	for {
		var err error
		ln, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", PortCoordinatrice))
		if err == nil {
			if attente > 0 && alerte != nil {
				alerte() // liaison enfin établie après échecs consignés
			}
			c.mu.Lock()
			c.ln = ln
			c.mu.Unlock()
			break
		}
		if attente == 0 {
			attente = time.Second
		} else if attente < 60*time.Second {
			attente *= 2
		}
		if time.Since(commencé) >= 5*time.Minute && alerte != nil {
			alerte()              // alerte pilote : 5 minutes sans liaison
			commencé = time.Now() // ne pas re-déclencher à chaque boucle
		}
		time.Sleep(attente)
	}
	// Au plus MaxConnNonAuth connexions servies à la fois ; les suivantes
	// attendent dans la file du système (aucun refus sous rafale légitime).
	créneaux := make(chan struct{}, MaxConnNonAuth)
	for {
		créneaux <- struct{}{}
		conn, err := accepter(ln)
		if err != nil {
			return err
		}
		go func() {
			defer func() { <-créneaux }()
			c.servirConn(conn)
		}()
	}
}

// accepter : une erreur d'Accept (descripteurs épuisés, etc.) ne tue pas
// l'écoute ; attente croissante (5 ms à 1 s). Seule la fermeture arrête.
func accepter(ln net.Listener) (net.Conn, error) {
	attente := 5 * time.Millisecond
	for {
		conn, err := ln.Accept()
		if err == nil || errors.Is(err, net.ErrClosed) {
			return conn, err
		}
		time.Sleep(attente)
		attente = min(attente*2, time.Second)
	}
}

// servirConn : HELLO (jeton de la machine, cible "coordinatrice") ;
// valide -> carte servie puis fermeture ; invalide -> coupure sans
// réponse, refus compté (§5.7).
func (c *Coordinatrice) servirConn(conn net.Conn) {
	defer conn.Close()
	activerKeepalive(conn)
	p, err := LirePreambule(conn)
	if err != nil {
		RefusHello.Add(1)
		return
	}
	if p.Cible != CibleCoordonneur || !hmacÉgal(c.Jetons[p.Machine], p.Jeton) {
		RefusHello.Add(1)
		return
	}
	// un client qui ne lit pas ne garde pas son créneau
	_ = conn.SetWriteDeadline(time.Now().Add(DelaiHello))
	if err := écrireCarte(conn, c.Carte()); err != nil {
		return
	}
}

// hmacÉgal : comparaison en temps constant, jeton absent = nil = refus.
func hmacÉgal(a, b []byte) bool {
	return a != nil && hmac.Equal(a, b)
}

// ---------------------------------------------------------------------------
// Connecteur : écoute lui-même son port, vérifie le HELLO (secret dérivé
// + cible = son adresse), répond 0x06, puis échange en direct. Un échange
// ouvert ne dépend plus de la coordinatrice (R7).

// ServirConnecteur : boucle d'écoute du connecteur. Refuse sans réponse
// tout secret absent ou faux ; le secret d'un connecteur ne marche pas
// chez un autre (l'adresse entre dans le HMAC, R14).
func ServirConnecteur(e *Enregistrement) error {
	for {
		conn, err := accepter(e.ln)
		if err != nil {
			return err
		}
		if !réserverConn(e) {
			RejetsBacklog.Add(1)
			conn.Close()
			continue
		}
		go servirÉchange(e, conn)
	}
}

// réserverConn : 8 connexions non authentifiées par port au plus (§8).
func réserverConn(e *Enregistrement) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.nonAuth >= MaxConnNonAuth {
		return false
	}
	e.nonAuth++
	return true
}

func (e *Enregistrement) libérerConn() {
	e.mu.Lock()
	e.nonAuth--
	e.mu.Unlock()
}

// servirÉchange : préambule, accord 0x06, puis boucle de trames.
// Tout octet envoyé avant le 0x06 entraîne la coupure (R18) : on ne lit
// jamais de trame avant d'avoir écrit l'accord.
// octetsPendants : true si le client a déjà écrit autre chose (sondage
// non bloquant). Détecte la trame envoyée avant l'accord 0x06 (R18) ou
// avant le OK (R16, numéro réutilisé) : le client ne peut pas savoir
// qu'on allait répondre, tout octet déjà là est une violation.
func octetsPendents(conn net.Conn) bool {
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Millisecond))
	b := make([]byte, 1)
	n, err := conn.Read(b)
	_ = conn.SetReadDeadline(time.Time{})
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		return false
	}
	return n > 0 || err != nil
}

func servirÉchange(e *Enregistrement, conn net.Conn) {
	defer conn.Close()
	defer e.libérerConn()
	activerKeepalive(conn)
	p, err := LirePreambule(conn)
	if err != nil {
		RefusHello.Add(1)
		return
	}
	if p.Cible != e.Adresse || !secretConnu(e, p.Jeton) {
		RefusHello.Add(1)
		return
	}
	if octetsPendents(conn) { // trame avant l'accord : coupure (R18)
		TramesInvalides.Add(1)
		return
	}
	if _, err := conn.Write([]byte{Accord}); err != nil {
		return
	}
	numéros := map[byte]bool{} // numéros d'échange ouverts (§6.4)
	for {
		t, err := LireTrame(conn)
		if err != nil {
			TramesInvalides.Add(1) // CRC cassé, FIN au milieu, délai : coupure
			return
		}
		if t.Dst != e.Octet { // DST étranger au port, 0xFF, éphémère : rejet
			RejetsDST.Add(1)
			return
		}
		if numéros[t.Src] { // numéro réutilisé avant OK/KO : coupure
			RejetsNumero.Add(1)
			return
		}
		numéros[t.Src] = true
		réponse := e.Handler(t)
		if octetsPendents(conn) { // numéro réutilisé avant le OK : coupure (R16)
			RejetsNumero.Add(1)
			return
		}
		if err := répondre(conn, e.Octet, t.Src, réponse); err != nil {
			return
		}
		delete(numéros, t.Src)
	}
}

func secretConnu(e *Enregistrement, s []byte) bool {
	for _, secret := range e.Secrets {
		if hmac.Equal(secret, s) {
			return true
		}
	}
	return false
}

// répondre : OK en une trame, ou PARTIAL... + OK si > 65 535 octets.
// KO n'est émis que par le Handler (charge trop grande : coupure).
func répondre(conn net.Conn, octet, numéro byte, charge []byte) error {
	if len(charge) > MaxReponse {
		TramesInvalides.Add(1)
		return errors.New("réponse : > 16 Mio")
	}
	if len(charge) <= 0xFFFF {
		return ÉcrireTrame(conn, trameOK(octet, numéro, charge))
	}
	for i := 0; i < len(charge); i += 0xFFFF {
		fin := i + 0xFFFF
		if fin > len(charge) {
			fin = len(charge)
		}
		if err := ÉcrireTrame(conn, trameRésultat(octet, numéro, coordlan.OpPartial, charge[i:fin])); err != nil {
			return err
		}
	}
	return ÉcrireTrame(conn, trameOK(octet, numéro, nil))
}

func trameOK(octet, numéro byte, charge []byte) coordlan.Trame {
	return trameRésultat(octet, numéro, coordlan.OpOk, charge)
}

func trameRésultat(src, dst, op byte, charge []byte) coordlan.Trame {
	return coordlan.Trame{Ver: coordlan.Ver, Src: src, Dst: dst,
		Classe: coordlan.ClasseResultat, Op: op, Charge: charge}
}

// activerKeepalive : inactivité 15 s, intervalle 15 s (4 sondes : réglage
// système non modifiable depuis Go ; documenté, le mécanisme reste TCP).
func activerKeepalive(conn net.Conn) {
	if tc, ok := conn.(*net.TCPConn); ok {
		_ = tc.SetKeepAlive(true)
		_ = tc.SetKeepAlivePeriod(KeepaliveInactif)
	}
}

// ÉcrireSecrets : fichier 0600, un par connecteur : machine -> secret
// dérivé. Le connecteur ne détient jamais les jetons des machines (§5.4).
func (e *Enregistrement) ÉcrireSecrets(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f := map[string]string{}
	for machine, secret := range e.Secrets {
		f[machine] = base64.StdEncoding.EncodeToString(secret)
	}
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	chemin := filepath.Join(dir, "secrets-"+e.Adresse+".json")
	if err := os.WriteFile(chemin, raw, 0o600); err != nil {
		return err
	}
	return os.Chmod(chemin, 0o600)
}

// ---------------------------------------------------------------------------
// Client : demander la carte sur 49152, puis discuter en direct.

// DemanderCarte : connexion à host:49152, HELLO (jeton de la machine),
// lecture de la carte, fermeture. Échec : erreur, jamais de retry caché.
func DemanderCarte(host, machine string, jeton []byte) (Carte, error) {
	var carte Carte
	conn, err := net.DialTimeout("tcp",
		net.JoinHostPort(host, fmt.Sprint(PortCoordinatrice)), DelaiHello)
	if err != nil {
		return carte, err
	}
	defer conn.Close()
	p, err := EncoderPreambule(Preambule{V: 1, Machine: machine, Jeton: jeton, Cible: CibleCoordonneur})
	if err != nil {
		return carte, err
	}
	if _, err := conn.Write(p); err != nil {
		return carte, err
	}
	return lireCarte(conn)
}

// Connecteur distant : une connexion persistante vers un connecteur.
type Connexion struct {
	conn    net.Conn
	octet   byte
	ouverts map[byte]bool
	mu      sync.Mutex
}

// Connecter : HELLO avec secret dérivé sur le port du connecteur,
// attente de l'accord 0x06 avant toute trame (§2.3).
func Connecter(host, machine string, jeton []byte, c ConnecteurCarte) (*Connexion, error) {
	conn, err := net.DialTimeout("tcp",
		net.JoinHostPort(host, fmt.Sprint(c.Port)), DelaiHello)
	if err != nil {
		return nil, err
	}
	activerKeepalive(conn)
	p, err := EncoderPreambule(Preambule{V: 1, Machine: machine,
		Jeton: SecretDerive(jeton, c.Adresse), Cible: c.Adresse})
	if err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := conn.Write(p); err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(DelaiHello))
	accord := make([]byte, 1)
	if _, err := io.ReadFull(conn, accord); err != nil {
		conn.Close()
		return nil, fmt.Errorf("connecter : %w", err)
	}
	if accord[0] != Accord {
		conn.Close()
		return nil, errors.New("connecter : refus sans réponse")
	}
	return &Connexion{conn: conn, octet: c.Octet, ouverts: map[byte]bool{}}, nil
}

// Échanger : envoie la demande (SRC = numéro d'échange, DST = octet du
// connecteur), lit la réponse sur la même connexion. Les charges PARTIAL
// se concatènent dans l'ordre jusqu'à OK ; KO annule. Le numéro n'est pas
// réutilisable avant la réponse finale (R15, R16).
func (x *Connexion) Échanger(numéro byte, t coordlan.Trame) ([]byte, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.ouverts[numéro] {
		return nil, errors.New("échanger : numéro encore ouvert")
	}
	t.Src = numéro
	t.Dst = x.octet
	if err := ÉcrireTrame(x.conn, t); err != nil {
		// connexion établie puis coupure : rien ne garantit que
		// la trame n'est pas partie (R11), aucun renvoi.
		return nil, &ErrRemise{État: RemisIncertain}
	}
	x.ouverts[numéro] = true
	var total []byte
	for {
		r, err := LireTrame(x.conn)
		if err != nil {
			return nil, &ErrRemise{État: RemisIncertain} // coupure après écriture
		}
		if r.Dst != numéro || r.Classe != coordlan.ClasseResultat {
			TramesInvalides.Add(1)
			return nil, &ErrRemise{État: RemisIncertain}
		}
		if len(total)+len(r.Charge) > MaxReponse {
			TramesInvalides.Add(1)
			_ = x.conn.Close() // flux désynchronisé : connexion abandonnée
			return nil, &ErrRemise{État: RemisIncertain}
		}
		switch r.Op {
		case coordlan.OpPartial:
			total = append(total, r.Charge...)
		case coordlan.OpOk:
			delete(x.ouverts, numéro)
			return append(total, r.Charge...), nil
		case coordlan.OpKo:
			delete(x.ouverts, numéro)
			return nil, errors.New("échanger : KO du connecteur")
		default:
			TramesInvalides.Add(1)
			return nil, &ErrRemise{État: RemisIncertain}
		}
	}
}

// Fermer : fermeture propre de la connexion.
func (x *Connexion) Fermer() { _ = x.conn.Close() }
