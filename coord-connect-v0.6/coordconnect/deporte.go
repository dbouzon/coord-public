// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"

	coordcommun "github.com/dbouzon/coord-public/coord-commun-v0.3/coordcommun"
)

// Démon déporté (T4) : processus local servant l'application raccordée sur
// une socket Unix, en réutilisant EXACTEMENT la pile de la bibliothèque
// (Session T3 : journal fsync, reprise idempotente, verrou d'instance).
// Le démon est un adaptateur de la bibliothèque, jamais l'inverse.

// ErrSocketOccupee : le chemin de socket existe et répond — il appartient
// à un processus vivant ; le démon refuse de s'y installer et ne le
// supprime JAMAIS (SPEC v0.6.2 §4).
var ErrSocketOccupee = errors.New("coordconnect: SOCKET_OCCUPEE — le chemin de socket est détenu par un autre processus vivant")

// ConfigDeporte : installation locale du démon.
type ConfigDeporte struct {
	// CheminSocket : chemin de la socket Unix ( ignoré si le FD est
	// attribué par le mécanisme standard d'activation socket du système).
	CheminSocket string
	// CheminJetonClient : fichier jeton applicatif, permissions 0600
	// exactes (fail-closed, exigé à l'ouverture).
	CheminJetonClient string
	// ModeSocket : permissions de la socket créée (0600 par défaut).
	ModeSocket os.FileMode
}

// ServeurDeporte : démon sur socket Unix adossé à une Session.
type ServeurDeporte struct {
	session    *Session
	jeton      []byte
	identite   string
	ecouteur   net.Listener
	fdSysteme  *os.File // FD d'activation socket conservé ouvert
	chemin     string
	inode      uint64
	detenu     bool // socket créée par ce processus (nettoyage à l'arrêt)
	mu         sync.Mutex
	ferme      bool
	connexions map[net.Conn]struct{}
	wg         sync.WaitGroup
}

// OuvrirServeurDeporte : ouvre la session journalisée (T3) et la socket.
// Le chemin de la socket est attribué par le mécanisme standard du système
// (activation socket : LISTEN_PID/LISTEN_FDS, FD 3) ; à défaut, la socket
// est créée au chemin configuré. Une socket existante qui répond est
// refusée (ErrSocketOccupee) ; une socket morte (processus disparu) est
// nettoyée. Jeton client 0600 exigé.
func OuvrirServeurDeporte(cfg Config, c Carte, depart, journalChemin string, d ConfigDeporte) (*ServeurDeporte, error) {
	if d.CheminJetonClient == "" {
		return nil, fmt.Errorf("%w : chemin du jeton client requis", ErrConfig)
	}
	jeton, err := chargerJeton(d.CheminJetonClient)
	if err != nil {
		return nil, err
	}
	s, err := OuvrirSession(cfg, c, depart, journalChemin)
	if err != nil {
		return nil, err
	}
	mode := d.ModeSocket
	if mode == 0 {
		mode = 0o600
	}
	srv := &ServeurDeporte{session: s, jeton: jeton, identite: depart, chemin: d.CheminSocket,
		connexions: make(map[net.Conn]struct{})}
	if l, fd, err := socketSysteme(); err != nil {
		s.Fermer()
		return nil, err
	} else if fd != nil {
		// Socket attribuée par le système : le chemin et son nettoyage
		// appartiennent au gestionnaire, jamais au démon.
		srv.ecouteur, srv.fdSysteme, srv.detenu = l, fd, false
		return srv, nil
	}
	if d.CheminSocket == "" {
		s.Fermer()
		return nil, fmt.Errorf("%w : chemin de socket requis", ErrConfig)
	}
	l, ino, err := ecouterChemin(d.CheminSocket, mode)
	if err != nil {
		s.Fermer()
		return nil, err
	}
	srv.ecouteur, srv.chemin, srv.inode, srv.detenu = l, d.CheminSocket, ino, true
	return srv, nil
}

// socketSysteme : mécanisme standard d'attribution de la socket (activation
// socket, FD 3 hérité, LISTEN_PID conforme au processus). Rend nil si le
// démon doit créer la socket lui-même.
func socketSysteme() (net.Listener, *os.File, error) {
	pid, err := strconv.Atoi(os.Getenv("LISTEN_PID"))
	if err != nil || pid != os.Getpid() {
		return nil, nil, nil
	}
	n, err := strconv.Atoi(os.Getenv("LISTEN_FDS"))
	if err != nil || n < 1 {
		return nil, nil, nil
	}
	fd := os.NewFile(3, "coord-connect-socket-systeme")
	l, err := net.FileListener(fd)
	if err != nil {
		return nil, nil, fmt.Errorf("FD socket du système invalide : %w", err)
	}
	return l, fd, nil
}

// ecouterChemin : crée la socket au chemin configuré. Fail-closed : un
// chemin existant non-socket est refusé ; une socket vivante d'un autre
// processus est refusée (sonde de connexion) et jamais supprimée ; une
// socket morte est nettoyée. L'inode rendu atteste la propriété du chemin
// pour le nettoyage à l'arrêt.
func ecouterChemin(chemin string, mode os.FileMode) (net.Listener, uint64, error) {
	if dir := filepath.Dir(chemin); dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, 0, fmt.Errorf("dossier de socket inaccessible : %w", err)
		}
	}
	if li, err := os.Lstat(chemin); err == nil {
		if li.Mode()&os.ModeSocket == 0 {
			return nil, 0, fmt.Errorf("%w : %s existe et n'est pas une socket", ErrConfig, chemin)
		}
		if probe, derr := net.Dial("unix", chemin); derr == nil {
			probe.Close()
			return nil, 0, ErrSocketOccupee
		}
		if err := os.Remove(chemin); err != nil {
			return nil, 0, fmt.Errorf("socket morte non nettoyable : %w", err)
		}
	}
	l, err := net.Listen("unix", chemin)
	if err != nil {
		return nil, 0, fmt.Errorf("écoute impossible sur %s : %w", chemin, err)
	}
	if err := os.Chmod(chemin, mode); err != nil {
		l.Close()
		return nil, 0, fmt.Errorf("permissions de socket inapplicables : %w", err)
	}
	ino, err := inodeDe(chemin)
	if err != nil {
		l.Close()
		return nil, 0, err
	}
	return l, ino, nil
}

// inodeDe : inode du chemin (preuve de propriété pour le nettoyage).
func inodeDe(chemin string) (uint64, error) {
	var st syscall.Stat_t
	if err := syscall.Lstat(chemin, &st); err != nil {
		return 0, fmt.Errorf("inode de %s illisible : %w", chemin, err)
	}
	return st.Ino, nil
}

// Servir : boucle d'acceptation, une goroutine par connexion. Retourne
// nil à l'arrêt propre (Arreter).
func (s *ServeurDeporte) Servir() error {
	for {
		conn, err := s.ecouteur.Accept()
		if err != nil {
			s.mu.Lock()
			ferme := s.ferme
			s.mu.Unlock()
			if ferme {
				return nil
			}
			return fmt.Errorf("acceptation : %w", err)
		}
		s.mu.Lock()
		if s.ferme {
			s.mu.Unlock()
			conn.Close()
			return nil
		}
		s.connexions[conn] = struct{}{}
		s.mu.Unlock()
		s.wg.Add(1)
		go func() {
			defer func() {
				s.mu.Lock()
				delete(s.connexions, conn)
				s.mu.Unlock()
				s.wg.Done()
			}()
			s.servirConnexion(conn)
		}()
	}
}

// Arreter : arrêt propre — fermeture de l'écoute ET des connexions servies
// (un client local silencieux ne peut pas bloquer l'arrêt ; toute requête
// en vol perdue relève de la reprise journalisée), NETTOYAGE du chemin
// détenu (uniquement la socket créée par ce processus, inode vérifié ;
// jamais une socket du système ni d'autrui), puis fermeture de la session
// (journal, verrou, connexion).
func (s *ServeurDeporte) Arreter() {
	s.mu.Lock()
	if s.ferme {
		s.mu.Unlock()
		return
	}
	s.ferme = true
	actives := make([]net.Conn, 0, len(s.connexions))
	for c := range s.connexions {
		actives = append(actives, c)
	}
	s.mu.Unlock()
	s.ecouteur.Close()
	for _, c := range actives {
		_ = c.Close()
	}
	s.wg.Wait()
	if s.detenu {
		if ino, err := inodeDe(s.chemin); err == nil && ino == s.inode {
			_ = os.Remove(s.chemin)
		}
	}
	s.session.Fermer()
}

// lecteurLimite : lecture ligne par ligne sans jamais accumuler au-delà
// de LimiteRequete octets (fail-closed, R6).
var errLigneTropLongue = errors.New("ligne au-delà de la limite d'octets")

func ligneLimitee(br *bufio.Reader) ([]byte, error) {
	rest := LimiteRequete + 1
	var buf []byte
	for rest > 0 {
		chunk, err := br.ReadSlice('\n')
		buf = append(buf, chunk...)
		rest -= len(chunk)
		if err == bufio.ErrBufferFull {
			continue
		}
		return buf, err
	}
	return buf, errLigneTropLongue
}

// servirConnexion : protocole local (voir protocole.go). Une requête par
// ligne, une réponse par ligne. Auth obligatoire en premier (E_AUTH,
// fermeture), jeton en temps constant, identité servie exigée.
func (s *ServeurDeporte) servirConnexion(conn net.Conn) {
	defer conn.Close()
	br := bufio.NewReaderSize(conn, 64*1024)
	bw := bufio.NewWriter(conn)
	authentifie := false
	for {
		ligne, err := ligneLimitee(br)
		if len(ligne) > LimiteRequete {
			ecrireReponse(bw, reponseLocale{OK: false, Erreur: ErrLocaleLimite,
				Detail: fmt.Sprintf("requête au-delà de %d octets", LimiteRequete)})
			bw.Flush()
			return
		}
		if len(ligne) == 0 || (len(ligne) == 1 && ligne[0] == '\n') {
			if err != nil {
				return
			}
			continue
		}
		if err != nil && len(ligne) == 0 {
			return
		}
		var req requeteLocale
		if jerr := json.Unmarshal(ligne, &req); jerr != nil {
			ecrireReponse(bw, reponseLocale{OK: false, Erreur: ErrLocaleRequete, Detail: "requête illisible"})
			bw.Flush()
			continue
		}
		rep, fermer := s.traiter(&req, &authentifie)
		ecrireReponse(bw, rep)
		bw.Flush()
		if fermer {
			return
		}
		if err != nil {
			return
		}
	}
}

// traiter : aiguillage d'une requête authentifiée (ou de l'auth elle-même).
// Rend la réponse et true si la connexion doit être fermée (fail-closed).
func (s *ServeurDeporte) traiter(req *requeteLocale, authentifie *bool) (reponseLocale, bool) {
	if req.Op == "auth" {
		// Adoption M-COORD-COMMUN-01 J4/T5 : délégation au contrat commun
		// (temps constant, jeton vide refuse TOUT, fail-closed).
		if !coordcommun.JetonValide(req.Jeton, string(s.jeton)) {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleAuth, Detail: "jeton client invalide"}, true
		}
		if req.Identite != s.identite {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleIdentite,
				Detail: "identité non servie par ce démon"}, true
		}
		*authentifie = true
		return reponseLocale{ID: req.ID, OK: true}, false
	}
	if !*authentifie {
		return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleAuth, Detail: "authentification requise"}, true
	}
	switch req.Op {
	case "appel":
		if req.Arrivee == "" || req.Operation == "" {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleRequete,
				Detail: "arrivee et operation requis"}, false
		}
		delai := time.Duration(req.DelaiMs) * time.Millisecond
		if req.DelaiMs <= 0 {
			delai = 30 * time.Second
		}
		res, err := s.session.Appel(req.Arrivee, req.Operation, req.Params, delai)
		if err != nil {
			var inc *ErreurIncertaine
			if errors.As(err, &inc) {
				return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleIncertain,
					Detail: "émission interrompue, reprise requise", RequestID: inc.RequestID}, false
			}
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleTransport, Detail: err.Error()}, false
		}
		return reponseLocale{ID: req.ID, OK: true, RequestID: res.RequestID, Statut: res.Status,
			Code: res.Code, Resultat: json.RawMessage(res.Result)}, false
	case "info":
		if req.Arrivee == "" {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleRequete,
				Detail: "arrivee requise"}, false
		}
		rec, err := s.session.Info(req.Arrivee, req.Payload)
		if err != nil {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleTransport, Detail: err.Error()}, false
		}
		return reponseLocale{ID: req.ID, OK: true, Statut: rec.Statut, Code: rec.Code}, false
	case "etat":
		if req.Arrivee == "" || req.RequestID == "" {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleRequete,
				Detail: "arrivee et request_id requis"}, false
		}
		_, etat, err := s.session.État(req.Arrivee, req.RequestID)
		if err != nil {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleTransport, Detail: err.Error()}, false
		}
		return reponseLocale{ID: req.ID, OK: true, RequestID: etat.RequestID, Statut: etat.Status}, false
	case "reprendre":
		resultats, err := s.session.Reprendre()
		if err != nil {
			return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleTransport, Detail: err.Error()}, false
		}
		reps := make([]resultatReprise, 0, len(resultats))
		for _, r := range resultats {
			reps = append(reps, resultatReprise{RequestID: r.RequestID, Statut: r.Status,
				Code: r.Code, Resultat: json.RawMessage(r.Result)})
		}
		return reponseLocale{ID: req.ID, OK: true, Reprises: reps}, false
	case "en_attente":
		return reponseLocale{ID: req.ID, OK: true, EnAttente: s.session.EnAttente()}, false
	case "fermer":
		return reponseLocale{ID: req.ID, OK: true}, true
	}
	return reponseLocale{ID: req.ID, OK: false, Erreur: ErrLocaleRequete, Detail: "op inconnue"}, false
}

// ecrireReponse : une réponse JSON par ligne. Le jeton client ne figure
// jamais dans une réponse (R6).
func ecrireReponse(w *bufio.Writer, r reponseLocale) {
	b, err := json.Marshal(r)
	if err != nil {
		b = []byte(`{"ok":false,"erreur":"E_REQUETE","detail":"réponse illisible"}`)
	}
	w.Write(b)
	w.WriteByte('\n')
}
