// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package clrc6

import (
	"net"
	"os"
	"sync"
	"time"
)

// TraiteurLocal : traitement d'une trame ordinaire recue sur une
// session locale autorisee. Renvoie la trame de reponse a ecrire
// (Opcode nul = aucune reponse), ou une erreur : toute erreur ferme
// la session (fail-closed, jamais de reparation).
type TraiteurLocal func(t Trame) (Trame, error)

// ProfilLocal : profil de transport local du rail CLRC/6 (spec v6,
// section 4) : socket de domaine Unix, identification du pair par
// SO_PEERCRED (a la connexion, jamais apres), liste d'autorisation
// UID/GID. Fail-closed : listes vides = personne n'est autorise ;
// socket non Unix ou identite indisponible = rejet E_AUTH.
type ProfilLocal struct {
	Chemin  string
	UIDs    map[int]struct{}
	GIDs    map[int]struct{}
	journal *Journal
	traiter TraiteurLocal
	horloge func() time.Time

	mu    sync.Mutex
	ln    net.Listener
	conns map[net.Conn]struct{}
	ferme bool
	wg    sync.WaitGroup
}

// NewProfilLocal : profil local sur un chemin de socket Unix donne.
// uids et gids sont les listes d'autorisation exactes (vides = aucun
// droit) ; journal peut etre nil (aucune auditabilite, deconseillee).
func NewProfilLocal(chemin string, uids, gids []int, j *Journal, traiter TraiteurLocal) (*ProfilLocal, error) {
	if chemin == "" || traiter == nil {
		return nil, ErrProfile
	}
	p := &ProfilLocal{
		Chemin:  chemin,
		UIDs:    make(map[int]struct{}, len(uids)),
		GIDs:    make(map[int]struct{}, len(gids)),
		journal: j,
		traiter: traiter,
		horloge: time.Now,
		conns:   make(map[net.Conn]struct{}),
	}
	for _, u := range uids {
		p.UIDs[u] = struct{}{}
	}
	for _, g := range gids {
		p.GIDs[g] = struct{}{}
	}
	return p, nil
}

// Demarrer : ecoute sur le chemin du socket. Un fichier residuel du
// meme chemin est retire ; un chemin deja ecoute echoue.
func (p *ProfilLocal) Demarrer() error {
	p.mu.Lock()
	if p.ferme || p.ln != nil {
		p.mu.Unlock()
		return ErrState
	}
	p.mu.Unlock()
	if err := os.Remove(p.Chemin); err != nil && !os.IsNotExist(err) {
		return ErrState
	}
	ln, err := net.Listen("unix", p.Chemin)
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
func (p *ProfilLocal) Fermer() {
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
	p.auditer("session_locale_arret", "")
}

// boucleAccept : accepte, identifie, autorise ou rejette. L'identite
// est relevee une seule fois, a la connexion (spec v6 : jamais apres).
func (p *ProfilLocal) boucleAccept(ln net.Listener) {
	defer p.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		uid, gid, err := identifiantPair(conn)
		if err != nil || !p.autorise(uid, gid) {
			p.auditer("session_locale_refus", ErrAuth.Error())
			_ = conn.Close()
			continue
		}
		p.mu.Lock()
		if p.ferme {
			p.mu.Unlock()
			_ = conn.Close()
			return
		}
		p.conns[conn] = struct{}{}
		p.mu.Unlock()
		p.auditer("session_locale_ouverte", "")
		p.wg.Add(1)
		go p.servir(conn, uid, gid)
	}
}

// servir : boucle de lecture d'une session autorisee. HB : battement,
// aucun effet. Trame ordinaire : passee au traiteur ; reponse ecrite
// si l'opcode renvoye est non nul. Toute erreur de trame ou de
// traitement ferme la session sans reparation.
func (p *ProfilLocal) servir(conn net.Conn, uid, gid int) {
	defer p.wg.Done()
	defer func() {
		p.mu.Lock()
		delete(p.conns, conn)
		p.mu.Unlock()
		_ = conn.Close()
	}()
	for {
		t, err := LireTrame(conn)
		if err != nil {
			p.auditer("session_locale_trame_invalide", err.Error())
			return
		}
		if t.HB {
			continue
		}
		rep, err := p.traiter(t)
		if err != nil {
			p.auditer("session_locale_erreur", err.Error())
			return
		}
		if rep.Opcode != 0 {
			if err := EcrireTrame(conn, rep.Opcode, rep.Corps); err != nil {
				p.auditer("session_locale_ecriture", err.Error())
				return
			}
		}
	}
}

// autorise : UID dans la liste UID OU GID dans la liste GID.
// Listes vides = personne (fail-closed).
func (p *ProfilLocal) autorise(uid, gid int) bool {
	if _, ok := p.UIDs[uid]; ok {
		return true
	}
	if _, ok := p.GIDs[gid]; ok {
		return true
	}
	return false
}

// auditer : entree d'audit du profil local, role technique hub.
func (p *ProfilLocal) auditer(t, code string) {
	if p.journal == nil {
		return
	}
	_, _ = p.journal.Ajouter(Entree{
		DateUTC: p.horloge().UTC().Format(time.RFC3339),
		Type:    t,
		Mission: "",
		Role:    RoleHub,
		Code:    code,
		Ref:     p.Chemin,
	})
}
