// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Package coordrail : COORD Net v0.46 (patch SPEC-PATCH-COORD-NET-TCC-01).
// Transport TCP/IP des paquets Coord Lang en TCC v0.2 : la coordinatrice
// sert la carte sur son port fixe 49152, puis le client discute en direct
// avec le connecteur sur son port (plage 49153-49280, attribué par
// tirage+bind). Tous les points d'entrée de la livraison v0.46 négocient
// CNET v2 ; le cadrage historique v1 et sa boucle de données en sont
// retirés. Fail-closed partout : toute trame invalide coupe, jamais de
// reprise au mieux. Aucun secret ni contenu de charge dans les journaux
// (SEC-01 : un événement réseau ne reprend ni ne clôt jamais une mission).
package coordrail

import (
	"bytes"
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

	"coordengine/internal/coordlang"
)

// ---------------------------------------------------------------------------
// Constantes (spec v0.45.5).

const (
	Version                = "0.46"
	PortCoordinatrice      = 49152 // port fixe initial
	PortConnecteurMin      = 49153 // plage connecteurs
	PortConnecteurMax      = 49280 // 128 ports
	Magie                  = "CNET"
	MaxPreambule           = 1024      // CBOR du HELLO, 1 024 octets au plus
	MaxCarte               = 64 * 1024 // JSON de la carte, 64 Kio au plus
	MaxReponse             = 16 << 20  // réponses longues, 16 Mio au plus
	DelaiHello             = 5 * time.Second
	MaxConnNonAuth         = 32             // connexions en cours d'authentification par port (HELLO, accord)
	MaxConnServies         = 50             // sessions établies servies par port de connecteur (M-COORD-NET-STRESS-02)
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
// Cadrage v1 (trames coordlan) retiré des points d'entrée de la livraison
// v0.46 : la boucle de données v2 est en TCC (voir cnetv2.go).

// EtatRemise : état de remise (jamais un état mission, SEC-01).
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
	// Adaptateur : branche un Bus Lang derrière le connecteur (patch v0.46).
	Adaptateur *AdaptateurLang
	// AdaptateurAppel : branche le contrat d'appel et reprise (jalon 2,
	// SPEC-COORD-LANG-APPEL-01) ; prioritaire sur Adaptateur.
	AdaptateurAppel *AdaptateurAppel
	// AdaptateurActions : branche le contrat C d'actions Lang
	// (deposer_lot/boite_lot/ack, #290) ; prioritaire sur les autres.
	AdaptateurActions *AdaptateurActions
	// HandlerInfo : hook de test/developpeur pour un paquet INFO reçu
	// (charge de la demande -> charge du reçu, ok=false ferme sans reçu).
	// Inutilisé quand Adaptateur est posé.
	HandlerInfo func(payload []byte) (reçu []byte, ok bool)

	ln      net.Listener // socket attribuée, écoutée par le connecteur
	mu      sync.Mutex
	nonAuth int // connexions en cours d'authentification par port (max 32)
	servies int // sessions établies servies par port (max 50)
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

// servirConn : HELLO CNET v2 (jeton de la machine, cible "coordinatrice",
// capacité coord.net.discovery.v1) ; valide -> accord v2 puis carte servie
// puis fermeture ; invalide -> coupure sans réponse, refus compté (§5.7).
// Une version ou capacité incompatible ferme la connexion avant tout échange.
func (c *Coordinatrice) servirConn(conn net.Conn) {
	defer conn.Close()
	activerKeepalive(conn)
	p, err := LirePreambuleV2(conn)
	if err != nil {
		RefusHello.Add(1)
		return
	}
	if p.Cible != CibleCoordonneur || !contientCap(p.Caps, CapDécouverte) ||
		!hmacÉgal(c.Jetons[p.Machine], p.Jeton) {
		RefusHello.Add(1)
		return
	}
	accord, err := EncoderAccordDécouverte()
	if err != nil {
		return
	}
	// un client qui ne lit pas ne garde pas son créneau
	_ = conn.SetWriteDeadline(time.Now().Add(DelaiHello))
	if _, err := conn.Write(accord); err != nil {
		return
	}
	if err := écrireCarte(conn, c.Carte()); err != nil {
		return
	}
}

// contientCap : la capacité requise doit être déclarée ; une capacité
// inconnue n'active aucun mode.
func contientCap(caps []string, cap string) bool {
	for _, c := range caps {
		if c == cap {
			return true
		}
	}
	return false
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

// réserverConn : MaxConnNonAuth connexions en cours d'authentification par
// port au plus (§8). Le créneau couvre la phase HELLO jusqu'à l'accord :
// après l'accord, la session passe sur un créneau de service.
func réserverConn(e *Enregistrement) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.nonAuth >= MaxConnNonAuth {
		return false
	}
	e.nonAuth++
	return true
}

// réserverServie : MaxConnServies sessions établies par port au plus
// (M-COORD-NET-STRESS-02). Réservé avant l'écriture de l'accord : un port
// saturé ferme sans accord, le client n'apprend jamais une session inutilisable.
func réserverServie(e *Enregistrement) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.servies >= MaxConnServies {
		return false
	}
	e.servies++
	return true
}

func (e *Enregistrement) libérerServie() {
	e.mu.Lock()
	e.servies--
	e.mu.Unlock()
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

// servirÉchange : HELLO CNET v2 (secret dérivé, cible = adresse du
// connecteur, capacité coord.lang.admission.v1), accord v2 avec session_id,
// puis boucle TCC : un échange à la fois, demande INFO puis reçu INFO sur la
// même connexion. Toute trame filaire invalide ou incomplète ferme sans reçu.
func servirÉchange(e *Enregistrement, conn net.Conn) {
	defer conn.Close()
	auth := true // créneau d'authentification pas encore libéré
	defer func() {
		if auth {
			e.libérerConn()
		}
	}()
	activerKeepalive(conn)
	p, err := LirePreambuleV2(conn)
	if err != nil {
		RefusHello.Add(1)
		return
	}
	if p.Cible != e.Adresse || !contientCap(p.Caps, CapAdmission) || !secretConnu(e, p.Jeton) {
		RefusHello.Add(1)
		return
	}
	if octetsPendents(conn) { // trame avant l'accord : coupure (R18)
		TramesInvalides.Add(1)
		return
	}
	session := make([]byte, TailleSession)
	if _, err := rand.Read(session); err != nil {
		return // fail-closed : jamais de session prévisible
	}
	accord, err := EncoderAccordDonnées(session)
	if err != nil {
		return
	}
	if !réserverServie(e) {
		RejetsBacklog.Add(1) // port saturé en sessions établies : fermeture sans accord
		return
	}
	defer e.libérerServie()
	if _, err := conn.Write(accord); err != nil {
		return
	}
	e.libérerConn() // authentification achevée : le créneau d'auth redevient libre
	auth = false
	// Dispatch de la demande : jalon 2 (appel) ou jalon 1 (INFO), selon le
	// branchement du connecteur. Chaque variante rend le reçu d'admission
	// et, pour un appel, l'éventuelle trame retour applicative.
	var traiter func(t TrameTCC) (reçu []byte, rep *RéponseAppel, ok bool)
	switch {
	case e.AdaptateurActions != nil:
		traiter = func(t TrameTCC) ([]byte, *RéponseAppel, bool) {
			return e.AdaptateurActions.traiter(t, p.Machine)
		}
	case e.AdaptateurAppel != nil:
		traiter = e.AdaptateurAppel.traiter
	case e.Adaptateur != nil:
		traiter = func(t TrameTCC) ([]byte, *RéponseAppel, bool) {
			if t.Opcode != OpInfo {
				return nil, nil, false
			}
			// concordance opcode INFO / intention INFO avant tout appel au bus
			var p coordlang.Paquet
			if err := décoderJSONStrict(t.Payload, &p); err != nil || p.Intention != coordlang.IntentionInfo {
				return nil, nil, false
			}
			r, ok := e.Adaptateur.Traiter(t.Payload)
			return r, nil, ok
		}
	case e.HandlerInfo != nil:
		traiter = func(t TrameTCC) ([]byte, *RéponseAppel, bool) {
			if t.Opcode != OpInfo {
				return nil, nil, false
			}
			r, ok := e.HandlerInfo(t.Payload)
			return r, nil, ok
		}
	default:
		return // aucun chemin Lang branché : fermeture sans échange
	}
	seqAttendue := uint32(1) // séquence en réception, démarre à 1 par sens
	seqEnvoi := uint32(1)    // séquence en émission, démarre à 1 par sens
	// un seul échange mémorisé par session (§9.1) : la demande et les trames
	// émises en retour (reçu d'admission, puis trame applicative si présente).
	// Garanties anti-rejeu effectives (mission #170) : SEQUENCE ordonne les
	// trames par sens et par session ; les controles d identite (ValiderEnveloppeTCC)
	// et d integrite (LireTrameTCC) precedent toute mise a jour de compteur ; une
	// trame invalide ferme la connexion sans effet metier ni consommation de
	// sequence. MESSAGE_ID n est pas deduplique en Go (registre hors perimetre) :
	// seule la retransmission octet pour octet de la derniere demande est servie
	// en cache (9.1), sans nouvel appel au bus ni au service.
	var dernièreDemande, dernierReçu, dernierRetour []byte
	for {
		t, raw, err := LireTrameTCC(conn)
		if err != nil {
			TramesInvalides.Add(1) // tronquée, CRC cassé, hors borne, délai : coupure
			return
		}
		if err := ValiderEnveloppeTCC(t, session); err != nil {
			TramesInvalides.Add(1) // session incohérente, SOURCE_ID/DST erronés
			return
		}
		if t.Sequence == seqAttendue {
			if t.Opcode != OpInfo && t.Opcode != OpDemande { // jalons 1 et 2 seuls
				TramesInvalides.Add(1)
				return
			}
			reçu, rep, ok := traiter(t)
			if !ok { // corrélation illisible : fermeture sans reçu (§9.2)
				return
			}
			trameReçu := TrameTCC{
				Sequence:  seqEnvoi,
				MessageID: t.MessageID, // corrélation par MESSAGE_ID
				SessionID: session,
				SourceID:  SourceConnecteur,
				DestID:    DestinationPair,
				Opcode:    OpInfo,
				Format:    FormatJSON,
				Payload:   reçu,
			}
			rawReçu, err := EncoderTrameTCC(trameReçu)
			if err != nil {
				TramesInvalides.Add(1)
				return
			}
			if _, err := conn.Write(rawReçu); err != nil {
				return
			}
			seqEnvoi++
			var rawRetour []byte
			if rep != nil {
				trameRep := TrameTCC{
					Sequence:  seqEnvoi,
					MessageID: t.MessageID,
					SessionID: session,
					SourceID:  SourceConnecteur,
					DestID:    DestinationPair,
					Opcode:    rep.Opcode,
					Format:    FormatJSON,
					Payload:   rep.Payload,
				}
				rawRetour, err = EncoderTrameTCC(trameRep)
				if err != nil {
					TramesInvalides.Add(1)
					return
				}
				if _, err := conn.Write(rawRetour); err != nil {
					return
				}
				seqEnvoi++
			} else if t.Opcode == OpDemande {
				// appel interrompu entre effet et résultat (recette §4) : reçu
				// seul puis fermeture, l'issue reste indéterminée côté client.
				seqAttendue++
				dernièreDemande, dernierReçu, dernierRetour = raw, rawReçu, nil
				return
			}
			seqAttendue++
			dernièreDemande, dernierReçu, dernierRetour = raw, rawReçu, rawRetour
			continue
		}
		if dernierReçu != nil && bytes.Equal(raw, dernièreDemande) {
			// §9.1 : retransmission exacte de la dernière demande et réponse
			// disponible -> mêmes octets renvoyés, aucune séquence consommée,
			// aucun nouvel appel au bus ni au service.
			if _, err := conn.Write(dernierReçu); err != nil {
				return
			}
			if dernierRetour != nil {
				if _, err := conn.Write(dernierRetour); err != nil {
					return
				}
			}
			continue
		}
		// ancienne séquence avec d'autres octets, échange hors mémoire ou saut
		// de séquence : coupure.
		RejetsNumero.Add(1)
		return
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

// DemanderCarte : connexion à host:49152, HELLO CNET v2 (jeton de la
// machine, capacité découverte), accord v2 validé en entier, lecture de la
// carte, fermeture. Échec : erreur, jamais de retry caché.
func DemanderCarte(host, machine string, jeton []byte) (Carte, error) {
	var carte Carte
	conn, err := net.DialTimeout("tcp",
		net.JoinHostPort(host, fmt.Sprint(PortCoordinatrice)), DelaiHello)
	if err != nil {
		return carte, err
	}
	defer conn.Close()
	p, err := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: machine,
		Jeton: jeton, Cible: CibleCoordonneur, Caps: []string{CapDécouverte}})
	if err != nil {
		return carte, err
	}
	if _, err := conn.Write(p); err != nil {
		return carte, err
	}
	accord, err := LireAccordV2(conn)
	if err != nil {
		return carte, err
	}
	if err := DécoderAccordDécouverte(accord); err != nil {
		return carte, err
	}
	return lireCarte(conn)
}

// Connecteur distant : une connexion persistante vers un connecteur, en
// CNET v2 / TCC v0.2, identifiée par sa session.
type Connexion struct {
	conn    net.Conn
	octet   byte
	session []byte
	mu      sync.Mutex
	seq     uint32 // séquence en émission, démarre à 1 par session
	seqReçu uint32 // séquence en réception attendue, démarre à 1 par session
	msgID   uint64 // MESSAGE_ID, non nul et distinct par émetteur dans la session
}

// Connecter : HELLO CNET v2 avec secret dérivé sur le port du connecteur,
// capacité admission ; l'accord v2 est validé en entier (session comprise)
// avant toute trame (§2.3, §6).
func Connecter(host, machine string, jeton []byte, c ConnecteurCarte) (*Connexion, error) {
	conn, err := net.DialTimeout("tcp",
		net.JoinHostPort(host, fmt.Sprint(c.Port)), DelaiHello)
	if err != nil {
		return nil, err
	}
	activerKeepalive(conn)
	p, err := EncoderPreambuleV2(PreambuleV2{V: CNETV2, Machine: machine,
		Jeton: SecretDerive(jeton, c.Adresse), Cible: c.Adresse,
		Caps: []string{CapAdmission}})
	if err != nil {
		conn.Close()
		return nil, err
	}
	if _, err := conn.Write(p); err != nil {
		conn.Close()
		return nil, err
	}
	accord, err := LireAccordV2(conn)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("connecter : %w", err)
	}
	session, err := DécoderAccordDonnées(accord)
	if err != nil {
		conn.Close()
		return nil, errors.New("connecter : accord v2 invalide")
	}
	return &Connexion{conn: conn, octet: c.Octet, session: session, seq: 1, seqReçu: 1, msgID: 1}, nil
}

// Session : session_id négociée pour cette connexion.
func (x *Connexion) Session() []byte { return x.session }

// échangerTrame : envoie une charge en trame INFO TCC (SOURCE_ID=1,
// DESTINATION_ID=0, séquence puis MESSAGE_ID croissants) et lit le reçu sur
// la même connexion, enveloppe validée (session, source, destination, opcode,
// séquence, format). La coupure après écriture laisse l'issue indéterminée :
// ErrRemise{Incertain}, aucun renvoi automatique (R11, §9.2). La réémission
// après reconnexion se fait sur une nouvelle session.
func (x *Connexion) échangerTrame(payload []byte, opcode byte) (TrameTCC, error) {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.échangerVerrouillé(payload, opcode)
}

// échangerVerrouillé : envoie une trame et lit le reçu, x.mu étant tenu par
// l'appelant. Les échanges à deux trames (Appeler, ConsulterÉtat) déroulent
// l'échange COMPLET sous le même verrou, de l'envoi à la lecture du résultat.
func (x *Connexion) échangerVerrouillé(payload []byte, opcode byte) (TrameTCC, error) {
	t := TrameTCC{
		Sequence:  x.seq,
		MessageID: x.msgID,
		SessionID: x.session,
		SourceID:  SourceInitiateur,
		DestID:    DestinationPair,
		Opcode:    opcode,
		Format:    FormatJSON,
		Payload:   payload,
	}
	raw, err := EncoderTrameTCC(t)
	if err != nil {
		return TrameTCC{}, err
	}
	if _, err := x.conn.Write(raw); err != nil {
		// connexion établie puis coupure : rien ne garantit que
		// la trame n'est pas partie (R11), aucun renvoi.
		return TrameTCC{}, &ErrRemise{État: RemisIncertain}
	}
	x.seq++
	x.msgID++
	r, _, err := LireTrameTCC(x.conn)
	if err != nil {
		return TrameTCC{}, &ErrRemise{État: RemisIncertain} // coupure après écriture
	}
	if r.Opcode != OpInfo || r.SourceID != SourceConnecteur || r.DestID != DestinationPair ||
		r.MessageID != t.MessageID || !bytes.Equal(r.SessionID, x.session) ||
		r.Sequence != x.seqReçu || r.Format != FormatJSON {
		TramesInvalides.Add(1)
		return TrameTCC{}, &ErrRemise{État: RemisIncertain}
	}
	x.seqReçu++
	return r, nil
}

// EnvoyerBrut : échange brut (charge opaque), pour les hooks écho et les
// recettes de transport. Aucune corrélation Lang.
func (x *Connexion) EnvoyerBrut(payload []byte) ([]byte, error) {
	r, err := x.échangerTrame(payload, OpInfo)
	if err != nil {
		return nil, err
	}
	return r.Payload, nil
}

// EnvoyerInfo : dépose un paquet Lang INFO et lit le reçu d'admission.
// Outre l'enveloppe TCC, le client vérifie que la charge est bien un reçu
// coord.lang.admission.v1 et que packet_id / packet_fingerprint correspondent
// au paquet émis : un reçu au bon MESSAGE_ID TCC mais à l'empreinte Lang
// différente n'est pas une réponse valide.
func (x *Connexion) EnvoyerInfo(p coordlang.Paquet) (ReçuAdmission, error) {
	var r ReçuAdmission
	payload, err := json.Marshal(p)
	if err != nil {
		return r, err
	}
	tr, err := x.échangerTrame(payload, OpInfo)
	if err != nil {
		return r, err
	}
	if err := décoderJSONStrict(tr.Payload, &r); err != nil {
		TramesInvalides.Add(1)
		return r, &ErrRemise{État: RemisIncertain}
	}
	if r.Type != TypeAdmission || r.PacketID != p.ID || r.PacketFingerprint != p.Empreinte {
		TramesInvalides.Add(1)
		return ReçuAdmission{}, &ErrRemise{État: RemisIncertain}
	}
	return r, nil
}

// Appeler : dépose un appel (intention DEMANDE, charge coord.lang.call.v1)
// et lit le reçu d'admission puis la trame retour applicative (CONTRIBUTION
// ou ECHEC_TECHNIQUE) sur la même connexion. L'échange complet — envoi, reçu,
// trame retour — est sérialisé sous un même verrou : deux appels concurrents
// sur la même Connexion ne se mélangent pas. La trame retour est corrélée
// au paquet émis (MESSAGE_ID) et à la clé d'appel (request_id). Un reçu
// REJECTED rend le reçu seul (aucune trame retour, aucune exécution). Une
// coupure après le dépôt laisse l'issue indéterminée : aucun renvoi automatique.
func (x *Connexion) Appeler(p coordlang.Paquet, c coordlang.ChargeAppel) (ReçuAdmission, RéponseAppel, error) {
	var r ReçuAdmission
	var rep RéponseAppel
	charge, err := json.Marshal(c)
	if err != nil {
		return r, rep, err
	}
	p.Intention = coordlang.IntentionDemande
	p.Payload = string(charge)
	payload, err := json.Marshal(p)
	if err != nil {
		return r, rep, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	tr, err := x.échangerVerrouillé(payload, OpDemande)
	if err != nil {
		return r, rep, err
	}
	if err := décoderJSONStrict(tr.Payload, &r); err != nil ||
		r.Type != TypeAdmission || r.PacketID != p.ID || r.PacketFingerprint != p.Empreinte {
		TramesInvalides.Add(1)
		return ReçuAdmission{}, rep, &ErrRemise{État: RemisIncertain}
	}
	if r.Status != StatutAccepté {
		// paquet rejeté : reçu seul, aucune trame retour attendue
		return r, rep, nil
	}
	// trame retour applicative (peut manquer si la connexion tombe :
	// l'issue reste indéterminée côté client, §3).
	r2, err := x.lireRetourAppelVerrouillé(c.RequestID)
	if err != nil {
		return r, rep, err
	}
	rep.Opcode = r2.Opcode
	rep.Payload = r2.Payload
	return r, rep, nil
}

// lireRetourAppelVerrouillé : lit et valide la trame retour d'un appel,
// x.mu étant tenu par l'appelant (échange complet sérialisé).
func (x *Connexion) lireRetourAppelVerrouillé(requestID string) (TrameTCC, error) {
	attendu := x.msgID - 1 // le MESSAGE_ID de la demande qui vient d'être envoyée
	r, _, err := LireTrameTCC(x.conn)
	if err != nil {
		return TrameTCC{}, &ErrRemise{État: RemisIncertain}
	}
	if r.SourceID != SourceConnecteur || r.DestID != DestinationPair ||
		r.MessageID != attendu || !bytes.Equal(r.SessionID, x.session) ||
		r.Sequence != x.seqReçu || r.Format != FormatJSON ||
		(r.Opcode != OpContribution && r.Opcode != OpEchec && r.Opcode != OpInfo) {
		TramesInvalides.Add(1)
		return TrameTCC{}, &ErrRemise{État: RemisIncertain}
	}
	// Correction A_CORRIGER (#171) : toute validation — enveloppe puis corrélation
	// applicative JSON — précède la mise à jour du compteur. Un retour JSON invalide
	// ne consomme pas la séquence et ferme la connexion (fail-closed, cohérent avec
	// le serveur : trame invalide -> coupure, aucun état ne survit au rejet).
	var m map[string]any
	if err := décoderJSONStrict(r.Payload, &m); err != nil || m["request_id"] != requestID {
		TramesInvalides.Add(1)
		_ = x.conn.Close()
		return TrameTCC{}, &ErrRemise{État: RemisIncertain}
	}
	x.seqReçu++
	return r, nil
}

// ConsulterÉtat : consultation d'état d'un appel (INFO + call.state.v1),
// rendue dans le sens retour par une trame INFO. Échange complet sérialisé
// sous le même verrou que Appeler.
func (x *Connexion) ConsulterÉtat(p coordlang.Paquet, requestID string) (ReçuAdmission, coordlang.ChargeÉtatAppel, error) {
	var r ReçuAdmission
	var etat coordlang.ChargeÉtatAppel
	charge, _ := json.Marshal(coordlang.ChargeÉtatAppel{
		Type: coordlang.TypeCallStateV1, RequestID: requestID, Status: ""})
	p.Intention = coordlang.IntentionInfo
	p.Payload = string(charge)
	payload, err := json.Marshal(p)
	if err != nil {
		return r, etat, err
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	tr, err := x.échangerVerrouillé(payload, OpInfo)
	if err != nil {
		return r, etat, err
	}
	if err := décoderJSONStrict(tr.Payload, &r); err != nil ||
		r.Type != TypeAdmission || r.PacketID != p.ID || r.PacketFingerprint != p.Empreinte {
		TramesInvalides.Add(1)
		return ReçuAdmission{}, etat, &ErrRemise{État: RemisIncertain}
	}
	if r.Status != StatutAccepté {
		return r, etat, nil // paquet rejeté : reçu seul
	}
	rep, err := x.lireRetourAppelVerrouillé(requestID)
	if err != nil {
		return r, etat, err
	}
	if rep.Opcode != OpInfo || json.Unmarshal(rep.Payload, &etat) != nil || etat.RequestID != requestID {
		TramesInvalides.Add(1)
		return r, etat, &ErrRemise{État: RemisIncertain}
	}
	return r, etat, nil
}

// Fermer : fermeture propre de la connexion.
func (x *Connexion) Fermer() { _ = x.conn.Close() }
