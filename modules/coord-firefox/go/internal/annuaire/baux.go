// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Baux d'allocation du contrat commun (SPEC-COORD-ANNUAIRE-01 §4, §6, §8) :
// un client reçoit une allocation temporaire liée à son principal
// authentifié, à la cible, au profil et à la génération du listener.
// L'allocation ne contient aucun secret ; un refus ne révèle aucun port ;
// une nouvelle allocation ne réutilise jamais l'identité d'une session
// existante. L'interface d'allocation est injectée (Net, étape C) : aucun
// import de Net ni de Manager ici, aucune dépendance circulaire.

package annuaire

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

// Bornes de TTL des baux (§6 : défaut 90 s, plafonné à 300 s ; le serveur
// fixe l'échéance, le client ne choisit pas le port).
const (
	TTLDefautBail = 90
	TTLMaxBail    = 300
)

// TailleIDAllocation : 16 octets = identifiant opaque de 128 bits minimum.
const TailleIDAllocation = 16

// Endpoint : point d'accès d'un listener réel (§6).
type Endpoint struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// AllocateurNet : interface d'allocation fournie par Net (étape C). Net
// choisit le port dans sa plage et effectue bind/listen ; aucun endpoint
// n'est publié avant succès.
type AllocateurNet interface {
	AllouerListener(cible, profil, usage string) (Endpoint, uint64, error)
}

// LiberateurNet : interface optionnelle de libération d'un listener dédié
// sans bail restant (§8). Si l'allocateur injecté l'implémente, l'annuaire
// lui demande la fermeture ; un listener partagé n'est jamais fermé ici.
type LiberateurNet interface {
	LibererListener(cible, profil, usage string, generation uint64)
}

// Bail : allocation temporaire (§8). L'epoch est la génération serveur :
// au redémarrage, les baux de l'ancienne génération sont invalidés.
type Bail struct {
	AllocationID string
	Principal    string
	Cible        string
	Profil       string
	Usage        string
	Endpoint     Endpoint
	Generation   uint64
	ExpiresAt    time.Time
	Epoch        uint64
	Libere       bool
}

// listenerActif : listener réutilisable en mode shared (§8 : deux demandes
// concurrentes ne créent pas deux listeners équivalents).
type listenerActif struct {
	cible      string
	profil     string
	usage      string
	endpoint   Endpoint
	generation uint64
	bauxActifs int
}

// requeteBail : décision mémorisée pour l'idempotence de request_id (§7 :
// répétition identique = même résultat encore valide ; contenu différent =
// CONFLICT ; après expiration du bail, nouvelle demande = nouvel identifiant).
type requeteBail struct {
	contenu string
	bailID  string
	expire  time.Time
}

// cleListener : clé de réutilisation d'un listener shared.
func cleListener(cible, profil, usage string) string {
	return cible + "|" + profil + "|" + usage
}

// cleRequete : request_id unique par principal et fenêtre de rétention.
func cleRequete(principal, requestID string) string {
	return principal + "|" + requestID
}

// nouveauIDAllocation : identifiant opaque aléatoire de 128 bits, jamais
// réutilisé tant qu'un bail ou une session existe (§4).
func (a *Annuaire) nouveauIDAllocation() string {
	for {
		var buf [TailleIDAllocation]byte
		if _, err := rand.Read(buf[:]); err != nil {
			panic("annuaire: crypto/rand indisponible : " + err.Error())
		}
		id := hex.EncodeToString(buf[:])
		if a.baux[id] == nil {
			return id
		}
	}
}

// DemanderBail : opération connection.request (§6, §8). Ordre des contrôles :
// authentification/droits d'abord, cible invisible = NOT_FOUND, puis
// réutilisation d'un listener shared compatible, sinon allocation Net.
func (a *Annuaire) DemanderBail(requestID, principal, cible, profil, usage string, ttlSeconds int) (*Bail, *ErreurAnnuaire) {
	// Fail-closed sur clôture (constat n°3 du banc #218).
	if a.estFerme() {
		return nil, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "annuaire fermé"}
	}
	if requestID == "" {
		return nil, &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "request_id requis"}
	}
	if !profilsConnus[profil] {
		return nil, &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "profil inconnu : " + profil}
	}
	if !usagesConnus[usage] {
		return nil, &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "usage inconnu : " + usage}
	}
	if ttlSeconds <= 0 {
		ttlSeconds = TTLDefautBail
	}
	if ttlSeconds > TTLMaxBail {
		ttlSeconds = TTLMaxBail
	}
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.evalueBauxSiDû(now)
	// Idempotence de request_id (§7).
	contenu := fmt.Sprintf("%s|%s|%s|%d", cible, profil, usage, ttlSeconds)
	if rb, ok := a.requetesBail[cleRequete(principal, requestID)]; ok && now.Before(rb.expire) {
		if rb.contenu != contenu {
			return nil, &ErreurAnnuaire{Code: CodeConflict, Motif: "request_id réutilisé avec un contenu différent"}
		}
		if b, ok := a.baux[rb.bailID]; ok && !b.Libere && now.Before(b.ExpiresAt) {
			return b, nil
		}
		return nil, &ErreurAnnuaire{Code: CodeAllocationExpired, Motif: "bail expiré ; nouvelle demande avec un nouvel identifiant"}
	}
	// Visibilité de la cible, puis droits (§8.1). Une cible absente ou
	// invisible retourne NOT_FOUND ; la visibilité ne confère pas le droit.
	p, visible := a.part[cible]
	if !visible || p.railStatus == "revoked" {
		return nil, &ErreurAnnuaire{Code: CodeNotFound, Motif: "cible inconnue ou non visible"}
	}
	pol := a.politique
	if pol == nil {
		pol = NouvellePolitique()
	}
	if !pol.PeutConnecter(principal, cible, profil) {
		return nil, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "droit de connexion refusé pour cette cible et ce profil"}
	}
	if !pol.PeutUtiliser(principal, usage) {
		return nil, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "droit d'usage refusé : " + usage}
	}
	// Réutilisation d'un listener shared compatible (§8.2).
	var endpoint Endpoint
	var generation uint64
	if usage == UsageShared {
		if l, ok := a.listeners[cleListener(cible, profil, UsageShared)]; ok {
			endpoint, generation = l.endpoint, l.generation
		}
	}
	if generation == 0 {
		if a.allocateur == nil {
			return nil, &ErreurAnnuaire{Code: CodeResourceExhausted, Motif: "aucun allocateur de listener disponible"}
		}
		var err error
		endpoint, generation, err = a.allocateur.AllouerListener(cible, profil, usage)
		if err != nil {
			// Aucun endpoint publié avant succès (§8.3).
			return nil, &ErreurAnnuaire{Code: CodeResourceExhausted, Motif: "allocation de listener refusée par Net"}
		}
	}
	b := &Bail{
		AllocationID: a.nouveauIDAllocation(),
		Principal:    principal,
		Cible:        cible,
		Profil:       profil,
		Usage:        usage,
		Endpoint:     endpoint,
		Generation:   generation,
		ExpiresAt:    now.Add(time.Duration(ttlSeconds) * time.Second),
		Epoch:        a.epoch,
	}
	a.baux[b.AllocationID] = b
	if a.bauxParPrincipal[principal] == nil {
		a.bauxParPrincipal[principal] = map[string]bool{}
	}
	a.bauxParPrincipal[principal][b.AllocationID] = true
	l, ok := a.listeners[cleListener(cible, profil, usage)]
	if !ok {
		l = &listenerActif{cible: cible, profil: profil, usage: usage, endpoint: endpoint, generation: generation}
		a.listeners[cleListener(cible, profil, usage)] = l
	}
	l.bauxActifs++
	a.requetesBail[cleRequete(principal, requestID)] = &requeteBail{
		contenu: contenu, bailID: b.AllocationID, expire: b.ExpiresAt.Add(TTLMaxBail * time.Second),
	}
	// Évaluation paresseuse (constat n°4) : seule la plus proche échéance
	// déclenche le parcours des baux.
	if a.prochainExpir.IsZero() || b.ExpiresAt.Before(a.prochainExpir) {
		a.prochainExpir = b.ExpiresAt
	}
	a.journaliserBail("bail.granted", principal, cible, now)
	a.persisterBail(b)
	return b, nil
}

// LibererBail : opération connection.release (§6). Seul le propriétaire
// peut libérer ; répéter une libération déjà effectuée retourne OK durant la
// rétention ; libérer un bail n'interrompt pas une socket déjà établie.
func (a *Annuaire) LibererBail(principal, allocationID string) *ErreurAnnuaire {
	// Fail-closed sur clôture (constat n°3 du banc #218).
	if a.estFerme() {
		return &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "annuaire fermé"}
	}
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.evalueBauxSiDû(now)
	b, ok := a.baux[allocationID]
	if !ok {
		return &ErreurAnnuaire{Code: CodeNotFound, Motif: "allocation_id inconnu"}
	}
	if b.Principal != principal {
		return &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "seul le propriétaire peut libérer son bail"}
	}
	if b.Libere {
		if !now.Before(b.ExpiresAt) {
			return &ErreurAnnuaire{Code: CodeAllocationExpired, Motif: "bail expiré"}
		}
		return nil // libération déjà effectuée : OK durant la rétention
	}
	b.Libere = true
	a.journaliserBail("bail.released", principal, b.Cible, now)
	a.persisterBail(b)
	a.libererSiVide(b)
	return nil
}

// VerifierBail : contrôle au HELLO de données (§8.5) — principal, cible,
// profil, bail et droits actuels. Un bail expiré, libéré, révoqué ou d'une
// génération précédente est refusé.
func (a *Annuaire) VerifierBail(allocationID, principal, cible, profil string) (*Bail, *ErreurAnnuaire) {
	// Fail-closed sur clôture (constat n°3 du banc #218).
	if a.estFerme() {
		return nil, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "annuaire fermé"}
	}
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.evalueBauxSiDû(now)
	b, ok := a.baux[allocationID]
	if !ok {
		return nil, &ErreurAnnuaire{Code: CodeNotFound, Motif: "allocation_id inconnu"}
	}
	if b.Principal != principal || b.Cible != cible || b.Profil != profil {
		return nil, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "bail non correspondant au principal, à la cible ou au profil"}
	}
	if b.Epoch != a.epoch {
		return nil, &ErreurAnnuaire{Code: CodeAllocationExpired, Motif: "bail d'une génération précédente"}
	}
	if b.Libere || !now.Before(b.ExpiresAt) {
		return nil, &ErreurAnnuaire{Code: CodeAllocationExpired, Motif: "bail expiré ou libéré"}
	}
	if pol := a.politique; pol != nil && !pol.PeutConnecter(principal, cible, profil) {
		return nil, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "droit de connexion révoqué"}
	}
	return b, nil
}

// RevoquerParticipant : révocation opérateur (§10) — la fiche passe à
// revoked, les nouvelles admissions sont interdites et les baux du principal
// sont invalidés.
func (a *Annuaire) RevoquerParticipant(principal string) *ErreurAnnuaire {
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.part[principal]
	if !ok {
		return &ErreurAnnuaire{Code: CodeNotFound, Motif: "participant inconnu"}
	}
	p.railStatus = "revoked"
	p.statusSince = now
	p.statusSource = "operateur"
	p.statusReason = "REVOCATION"
	a.journaliser("participant.revoked", p, principal, "REVOCATION_OPERATEUR", now)
	a.persister(p)
	if a.politique != nil {
		a.politique.Revoquer(principal)
	}
	for id := range a.bauxParPrincipal[principal] {
		if b, ok := a.baux[id]; ok {
			b.Libere = true
			a.journaliserBail("bail.revoked", principal, b.Cible, now)
			a.persisterBail(b)
			a.libererSiVide(b)
		}
	}
	delete(a.bauxParPrincipal, principal)
	return nil
}

// evalueBaux : expiration à l'horloge serveur (§10) et rétention bornée :
// un bail expiré ou libéré est conservé jusqu'à ExpiresAt + TTLMaxBail pour
// que la libération reste idempotente (OK) et que le HELLO distingue
// ALLOCATION_EXPIRED de NOT_FOUND ; sa référence sur le listener n'est
// libérée qu'une fois. Appelé sous verrou.
// evalueBauxSiDû : évaluation paresseuse des échéances (constat n°4 du banc
// #218) : le verrou unique du registre est le goulot de contention, le
// parcours complet des baux et requêtes ne se fait que lorsqu'une
// échéance est atteinte, jamais à chaque demande. Appelé sous verrou.
func (a *Annuaire) evalueBauxSiDû(now time.Time) {
	if len(a.baux) == 0 && len(a.requetesBail) == 0 && len(a.requetesFiche) == 0 {
		return
	}
	if !a.prochainExpir.IsZero() && now.Before(a.prochainExpir) {
		return
	}
	a.evalueBaux(now)
}

func (a *Annuaire) evalueBaux(now time.Time) {
	for id, b := range a.baux {
		if !b.Libere && !now.Before(b.ExpiresAt) {
			a.journaliserBail("bail.expired", b.Principal, b.Cible, now)
			b.Libere = true
			a.persisterBail(b)
			a.libererSiVide(b)
		}
		if now.After(b.ExpiresAt.Add(TTLMaxBail * time.Second)) {
			a.supprimerBailPersistant(id)
			delete(a.baux, id)
			if m := a.bauxParPrincipal[b.Principal]; m != nil {
				delete(m, id)
			}
		}
	}
	for cle, rb := range a.requetesBail {
		if !now.Before(rb.expire) {
			delete(a.requetesBail, cle)
		}
	}
	for cle, rf := range a.requetesFiche {
		if !now.Before(rf.expire) {
			delete(a.requetesFiche, cle)
		}
	}
	// Recalcul de la plus proche échéance ; zéro si plus rien à évaluer.
	var prochain time.Time
	for _, b := range a.baux {
		d := b.ExpiresAt
		if b.Libere {
			d = b.ExpiresAt.Add(TTLMaxBail * time.Second)
		}
		if prochain.IsZero() || d.Before(prochain) {
			prochain = d
		}
	}
	for _, rb := range a.requetesBail {
		if prochain.IsZero() || rb.expire.Before(prochain) {
			prochain = rb.expire
		}
	}
	for _, rf := range a.requetesFiche {
		if prochain.IsZero() || rf.expire.Before(prochain) {
			prochain = rf.expire
		}
	}
	a.prochainExpir = prochain
}

// libererSiVide : ferme un listener dédié sans bail restant via Net
// (LiberateurNet optionnel) ; un listener partagé n'est jamais fermé ici (§8.6).
func (a *Annuaire) libererSiVide(b *Bail) {
	cle := cleListener(b.Cible, b.Profil, b.Usage)
	l, ok := a.listeners[cle]
	if !ok {
		return
	}
	l.bauxActifs--
	if l.bauxActifs <= 0 {
		delete(a.listeners, cle)
		if b.Usage == UsageDedie {
			if lib, ok := a.allocateur.(LiberateurNet); ok && lib != nil {
				lib.LibererListener(b.Cible, b.Profil, b.Usage, b.Generation)
			}
		}
	}
}

// journaliserBail : journal des décisions de baux (§10). Appelé sous verrou.
func (a *Annuaire) journaliserBail(typeE, acteur, cible string, now time.Time) {
	ev := Evenement{
		Type:          typeE,
		ParticipantID: acteur,
		Acteur:        acteur,
		Horodatage:    now.UTC().Format(time.RFC3339),
		Raison:        strings.ToUpper(cible),
	}
	a.journal = append(a.journal, ev)
	a.persisterEvenement(ev)
	if len(a.journal) > TailleJournalMax {
		a.journal = append([]Evenement(nil), a.journal[len(a.journal)-TailleJournalMax:]...)
	}
}
