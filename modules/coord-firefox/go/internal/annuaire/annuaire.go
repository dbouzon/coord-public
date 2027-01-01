// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Service annuaire (SPEC Coord Lang v0.7 §1, §4.6, §9) : carte du rail.
// Increments 1 a 5 : registre, hello/snapshots, heartbeat/TTL, defis, quotas,
// (registration_source local_inventory, rail_status registered), operation
// hello avec filtres, inclusions et pagination deterministe. La logique
// metier ne vit ni dans un fournisseur LLM ni dans le pilote (§9).
package annuaire

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

// PresenceDefaut : politique live par defaut (v0.7 §4.2).
const (
	IntervalleDefaut = 30
	TTLDefaut        = 90
)

// Logiciel : nom et version du connecteur ou de l'application (§3.2).
type Logiciel struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
}

// Compatibilite : versions Coord Lang acceptees (§3.2).
type Compatibilite struct {
	CoordLang []string `json:"coord_lang,omitempty"`
}

// Amont : fournisseur/modele si declare et verificable (§3.2).
type Amont struct {
	Provider string `json:"provider,omitempty"`
	Model    string `json:"model,omitempty"`
	Version  string `json:"version,omitempty"`
}

// Capacite : capacite publiee, declaration et non certification (§3.3).
type Capacite struct {
	ID          string   `json:"id"`
	Description string   `json:"description,omitempty"`
	Input       []string `json:"input,omitempty"`
	Output      []string `json:"output,omitempty"`
	Source      string   `json:"source,omitempty"`
	VerifiedAt  *string  `json:"verified_at"`
}

// PresenceVue : etat live d'un participant dans la reponse (§3.4).
type PresenceVue struct {
	RailStatus         string  `json:"rail_status"`
	UpstreamStatus     string  `json:"upstream_status"`
	LastSeenAt         *string `json:"last_seen_at"`
	StatusSince        *string `json:"status_since"`
	PresenceTTLSeconds int     `json:"presence_ttl_seconds"`
	StatusSource       string  `json:"status_source,omitempty"`
	StatusReason       string  `json:"status_reason,omitempty"`
}

// AccesVue : droits de l'emetteur sur le participant (§4.6).
type AccesVue struct {
	CanAddress     bool     `json:"can_address"`
	AllowedActions []string `json:"allowed_actions"`
}

// ParticipantVue : fiche rendue par hello (§4.6).
type ParticipantVue struct {
	ParticipantID      string         `json:"participant_id"`
	ParticipantType    string         `json:"participant_type"`
	DisplayName        string         `json:"display_name,omitempty"`
	CoordAddress       string         `json:"coord_address"`
	ProfileRevision    uint64         `json:"profile_revision"`
	Software           *Logiciel      `json:"software,omitempty"`
	Compatibility      *Compatibilite `json:"compatibility,omitempty"`
	Upstream           *Amont         `json:"upstream,omitempty"`
	Capabilities       []Capacite     `json:"capabilities,omitempty"`
	Presence           PresenceVue    `json:"presence"`
	AccessForRequester *AccesVue      `json:"access_for_requester,omitempty"`
}

// PageVue : pagination de la reponse (§4.6, §7).
type PageVue struct {
	PageSize   int     `json:"page_size"`
	NextCursor *string `json:"next_cursor"`
	Complete   bool    `json:"complete"`
}

// Reponse : payload hello.result (§4.6).
type Reponse struct {
	Extension      string `json:"extension"`
	Operation      string `json:"operation"`
	RequestID      string `json:"request_id"`
	Code           string `json:"code"`
	Motif          string `json:"motif,omitempty"`
	SnapshotID     string `json:"snapshot_id"`
	GeneratedAt    string `json:"generated_at"`
	PresencePolicy struct {
		IntervalSeconds int `json:"interval_seconds"`
		TTLSeconds      int `json:"ttl_seconds"`
	} `json:"effective_presence_policy"`
	Participants []ParticipantVue `json:"participants"`
	Evenements   []Evenement      `json:"events,omitempty"`
	Page         PageVue          `json:"page"`
	// SPEC-COORD-ANNUAIRE-01 §6 : reponses connection.request.
	AllocationID string    `json:"allocation_id,omitempty"`
	Target       string    `json:"target,omitempty"`
	Profile      string    `json:"profile,omitempty"`
	Usage        string    `json:"usage,omitempty"`
	Endpoint     *Endpoint `json:"endpoint,omitempty"`
	ExpiresAt    string    `json:"expires_at,omitempty"`
}

// ReponseErreur : payload INFO d'erreur fonctionnelle (§7).
type ReponseErreur struct {
	Extension string `json:"extension"`
	Operation string `json:"operation"`
	RequestID string `json:"request_id"`
	Code      string `json:"code"`
	Motif     string `json:"motif"`
}

// participant : fiche interne du registre.
type participant struct {
	id                string
	typeP             string
	profil            string // SPEC-COORD-ANNUAIRE-01 : "lang" (defaut) ou "rail" ; affectation administrative
	displayName       string
	coordAddress      string
	profileRevision   uint64
	software          *Logiciel
	compat            *Compatibilite
	amont             *Amont
	capacites         []Capacite
	railStatus        string
	upstreamStatus    string
	statusSince       time.Time
	lastSeenAt        time.Time
	statusSource      string
	statusReason      string
	defi              *defiEnVol
	tentativesDefi    int
	prochainDefi      time.Time
	arretDefis        bool
	injoignableDepuis time.Time
}

// Annuaire : registre local des participants du rail (§1).
type Annuaire struct {
	mu               sync.RWMutex
	part             map[string]*participant // coord_address -> fiche
	ordre            []string                // ordre d'inscription, pour un ordre stable
	next             int
	horloge          func() time.Time          // horloge du coordinateur (§5), injectable pour les tests
	journal          []Evenement               // journal borné des actions critiques (§6, incr. 3)
	sortants         []DefiSortant             // défis émis en attente de livraison (§4.3)
	compteurs        map[string]*compteurQuota // quotas par adresse authentifiée (§7)
	dernierHeartbeat map[string]time.Time      // dernier heartbeat accepté (§7)
	compteurDefis    int
	// Instantanés hello et curseurs opaques (§4.6, §7, incrément 5).
	instantanes         map[string]*instantane
	curseurs            map[string]*curseurInfo
	compteurInstantanes int
	compteurCurseurs    int
	parID               map[string]*participant // index id -> fiche
	store               *sql.DB                 // persistance directory_* (§6) ; nil = mémoire
	// Contrat commun (SPEC-COORD-ANNUAIRE-01 §4, §8, §10) : politique
	// administrée, baux et interface d'allocation injectée. Aucun import
	// de Net ni de Manager ici.
	politique        *Politique
	allocateur       AllocateurNet
	baux             map[string]*Bail           // allocation_id -> bail
	bauxParPrincipal map[string]map[string]bool // principal -> allocation_id -> true
	listeners        map[string]*listenerActif  // cible|profil|usage -> listener réutilisable
	requetesBail     map[string]*requeteBail    // principal|request_id -> décision (idempotence)
	epoch            uint64                     // génération serveur : les baux de l'ancienne génération sont invalidés au redémarrage
	// Clôture fail-closed (constat n°3 du banc #218) et idempotence announce
	// (constat n°2) ; prochaine échéance pour l'évaluation paresseuse (n°4).
	ferme         bool
	requetesFiche map[string]*requeteFiche
	prochainExpir time.Time
}

// Nouveau : annuaire vide, horloge systeme par defaut.
func Nouveau() *Annuaire {
	return &Annuaire{
		part:             map[string]*participant{},
		compteurs:        map[string]*compteurQuota{},
		dernierHeartbeat: map[string]time.Time{},
		instantanes:      map[string]*instantane{},
		curseurs:         map[string]*curseurInfo{},
		parID:            map[string]*participant{},
		politique:        NouvellePolitique(),
		baux:             map[string]*Bail{},
		bauxParPrincipal: map[string]map[string]bool{},
		listeners:        map[string]*listenerActif{},
		requetesBail:     map[string]*requeteBail{},
		requetesFiche:    map[string]*requeteFiche{},
		epoch:            1,
	}
}

// DefinirPolitique : installe la politique administrée par Manager
// (SPEC-COORD-ANNUAIRE-01 §10). Appeler avant tout trafic, hors concurrence.
func (a *Annuaire) DefinirPolitique(p *Politique) *Annuaire {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p == nil {
		p = NouvellePolitique()
	}
	a.politique = p
	return a
}

// Politique : politique courante (refus par défaut si non définie).
func (a *Annuaire) Politique() *Politique {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.politique == nil {
		return NouvellePolitique()
	}
	return a.politique
}

// AvecAllocateur : injecte l'interface d'allocation de Net
// (SPEC-COORD-ANNUAIRE-01 §8, étape C). Appeler avant tout trafic.
func (a *Annuaire) AvecAllocateur(al AllocateurNet) *Annuaire {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.allocateur = al
	return a
}

// AvecHorloge : injecte l'horloge du coordinateur (§5, recette §11 :
// horloge controlee). Appeler avant tout trafic, hors concurrence.
func (a *Annuaire) AvecHorloge(h func() time.Time) *Annuaire {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.horloge = h
	return a
}

// maintenant : heure du coordinateur ; l'heure serveur fait foi, jamais
// reported_at du client (§4.2). Ne prend aucun verrou : l'appelant n'en
// detient pas ou l'acces est deja protege.
func (a *Annuaire) maintenant() time.Time {
	if a.horloge != nil {
		return a.horloge()
	}
	return time.Now()
}

// estFerme : registre clôturé par Fermer ; fail-closed côté fil et côté
// baux (constat n°3 du banc #218).
func (a *Annuaire) estFerme() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.ferme
}

// Inscrire : cree une fiche depuis l'inventaire local (registration_source
// local_inventory ; §3.1). L'adresse COORD est unique dans le perimetre du
// rail ; une re-inscription est refusee, pas silencieusement fusionnee.
func (a *Annuaire) Inscrire(typeP, coordAddress, displayName string) error {
	if !typesConnus[typeP] {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "participant_type inconnu : " + typeP}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, ok := a.part[coordAddress]; ok {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "adresse deja inscrite : " + coordAddress}
	}
	a.next++
	p := &participant{
		id:              fmt.Sprintf("inv-%06d", a.next),
		typeP:           typeP,
		displayName:     displayName,
		coordAddress:    coordAddress,
		profileRevision: 1,
		railStatus:      "registered",
		upstreamStatus:  "not_checked",
		statusSince:     a.maintenant(),
		statusSource:    "local_inventory",
	}
	a.part[coordAddress] = p
	a.parID[p.id] = p
	a.ordre = append(a.ordre, coordAddress)
	a.journaliser("participant.registered", p, "coordinatrice", "INVENTAIRE_LOCAL", a.maintenant())
	a.persister(p)
	return nil
}

// TraiterDemande : point d'entree du handler (§9). Payload non annuaire :
// ok=false, le paquet suit le traitement v0.6 inchange. Reponse : payload
// INFO a livrer a l'emetteur ; aucun effet partiel en cas de refus.
func (a *Annuaire) TraiterDemande(payload, requestID, requester string) (string, bool) {
	req, err := DecodeRequete(payload)
	if err != nil {
		if ea, ok := err.(*ErreurAnnuaire); ok {
			// payload annuaire invalide : refus fonctionnel, pas de repli v0.6
			return payloadErreur(requestID, ea.Code, ea.Motif), true
		}
		return "", false // pas-annuaire : comportement v0.6 inchange
	}
	if requestID != "" {
		req.RequestID = requestID
	}
	// Fail-closed sur clôture (constat n°3) : refus avant toute opération.
	if a.estFerme() {
		return payloadErreur(req.RequestID, CodeNotAuthorized, "annuaire fermé"), true
	}
	if ea := req.ValiderOperation(); ea != nil {
		return payloadErreur(req.RequestID, ea.Code, ea.Motif), true
	}
	var rep Reponse
	var ea *ErreurAnnuaire
	switch req.Operation {
	case OperationHeartbeat:
		rep, ea = a.heartbeat(requester, req)
	case OperationConnectionRequest:
		rep, ea = a.demandeConnexion(requester, req)
	case OperationConnectionRelease:
		rep, ea = a.libereConnexion(requester, req)
	case OperationPresenceResponse:
		rep, ea = a.reponseDefi(requester, req)
	case OperationAnnounce:
		rep, ea = a.annonce(requester, req)
	case OperationProfileUpdate:
		rep, ea = a.majProfilDirect(requester, req)
	case OperationWithdraw:
		rep, ea = a.retrait(requester, req)
	case OperationHistory:
		rep, ea = a.historique(requester, req)
	default:
		rep, ea = a.hello(requester, req)
	}
	if ea != nil {
		return payloadErreur(req.RequestID, ea.Code, ea.Motif), true
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return payloadErreur(req.RequestID, CodeInvalidRequest, "erreur interne de serialisation"), true
	}
	return string(raw), true
}

// hello : photographie horodatée filtrée ; autorisation avant filtre,
// comptage et pagination (§4.6). Sémantique de snapshot (correction n°5) :
// la première page fixe un snapshot_id et fige la liste ordonnée des
// participant_id visibles avec leurs données de profil ; les pages suivantes
// servent le même instantané jusqu'à expiration (défaut 5 minutes, §7).
// Par exception, la présence est lue à l'heure de service de chaque page ;
// la révocation est prioritaire : le participant est omis sans mention.
func (a *Annuaire) hello(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	pol := a.politique
	if pol == nil {
		pol = NouvellePolitique()
	}
	// Droit Lecture requis (constat n°1) : autorisation avant quota,
	// filtre, comptage et pagination (§4.6).
	if !pol.PeutLire(requester) {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "droit de lecture requis"}
	}
	a.evaluePresence(now)
	if eaQuota := a.quotaHello(requester, now); eaQuota != nil {
		return Reponse{}, eaQuota
	}
	var inst *instantane
	offset := 0
	if req.Cursor != "" {
		c, ok := a.curseurs[req.Cursor]
		if !ok || c.requester != requester || !now.Before(c.expire) {
			return Reponse{}, &ErreurAnnuaire{Code: CodeCursorExpired, Motif: "curseur inconnu, expire ou d un autre emetteur"}
		}
		inst = a.instantanes[c.instantane]
		if inst == nil || !now.Before(inst.expire) {
			return Reponse{}, &ErreurAnnuaire{Code: CodeCursorExpired, Motif: "instantane expire"}
		}
		offset = c.offset
	} else {
		inst = a.creerInstantane(requester, req.Filtres, now)
	}
	taille := req.PageSize
	if taille <= 0 {
		taille = 100
	}
	var page []ParticipantVue
	complete := true
	for i, id := range inst.ids {
		if i < offset {
			continue // position dans le snapshot d'origine, independante des omissions
		}
		p := a.parID[id]
		if p == nil || p.railStatus == "revoked" {
			continue // revocation prioritaire sur la stabilite du snapshot
		}
		if len(page) >= taille {
			complete = false
			break
		}
		page = append(page, inst.rendre(id, p, req.Include))
	}
	rep := Reponse{
		Extension:    Extension,
		Operation:    "hello.result",
		RequestID:    req.RequestID,
		Code:         CodeOK,
		SnapshotID:   inst.id,
		GeneratedAt:  now.UTC().Format(time.RFC3339),
		Participants: page,
		Page:         PageVue{PageSize: taille, NextCursor: nil, Complete: complete},
	}
	rep.PresencePolicy.IntervalSeconds = IntervalleDefaut
	rep.PresencePolicy.TTLSeconds = TTLDefaut
	if !complete {
		suivant := a.nouveauCurseur(inst, offset+taille, now)
		rep.Page.NextCursor = &suivant
	}
	return rep, nil
}

// heartbeat : presence periodique authentifiee (§4.2, §5). L'identite fait
// foi : l'adresse authentifiee de l'enveloppe doit etre celle de la fiche.
// last_seen_at est l'heure serveur ; reported_at du client n'est jamais
// utilise pour dater la presence. Revocation prioritaire : aucun heartbeat
// ne reactive une fiche revoquee ou desactivee.
func (a *Annuaire) heartbeat(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	now := a.maintenant()
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.part[requester]
	if !ok {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "adresse non inscrite : " + requester}
	}
	if p.railStatus == "revoked" || p.railStatus == "disabled" {
		return Reponse{}, &ErreurAnnuaire{Code: CodeNotAuthorized, Motif: "participant " + p.railStatus}
	}
	if ea := a.quotaHeartbeat(requester, now); ea != nil {
		return Reponse{}, ea // RATE_LIMITED : aucun effet d'etat (§7)
	}
	ancien := p.railStatus
	if p.defi != nil {
		// le heartbeat prime sur le defi en vol (§4.2, correction n.8)
		a.journaliser("challenge.superseded", p, requester, "HEARTBEAT_VALIDE", now)
		p.defi = nil
	}
	if req.UpstreamStatus != "" {
		p.upstreamStatus = req.UpstreamStatus // observation explicite (§5)
	}
	p.lastSeenAt = now
	p.statusSource = "heartbeat"
	p.statusReason = "HEARTBEAT_VALID"
	a.dernierHeartbeat[requester] = now
	a.persister(p)
	if ancien != "connected" {
		p.railStatus = "connected"
		p.statusSince = now
		switch ancien {
		case "registered":
			a.journaliser("presence.first", p, requester, "HEARTBEAT_VALID", now)
		case "stale", "unreachable":
			// retour direct depuis unreachable : pas de passage par stale (§5)
			a.journaliser("presence.restored", p, requester, "HEARTBEAT_VALID", now)
		}
	}
	v := vue(p, nil)
	v.AccessForRequester = &AccesVue{CanAddress: true, AllowedActions: []string{"send"}}
	rep := Reponse{
		Extension:    Extension,
		Operation:    "heartbeat.result",
		RequestID:    req.RequestID,
		Code:         CodeOK,
		GeneratedAt:  now.UTC().Format(time.RFC3339),
		Participants: []ParticipantVue{v},
		Page:         PageVue{PageSize: 1, NextCursor: nil, Complete: true},
	}
	rep.PresencePolicy.IntervalSeconds = IntervalleDefaut
	rep.PresencePolicy.TTLSeconds = TTLDefaut
	return rep, nil
}

// passeFiltres : application des filtres facultatifs (§4.6).
func passeFiltres(p *participant, f *Filtres) bool {
	if f == nil {
		return true
	}
	if len(f.ParticipantType) > 0 && !contient(f.ParticipantType, p.typeP) {
		return false
	}
	if len(f.Profiles) > 0 && !contient(f.Profiles, profilDe(p)) {
		return false
	}
	if len(f.RailStatus) > 0 && !contient(f.RailStatus, p.railStatus) {
		return false
	}
	if len(f.Capability) > 0 {
		ok := false
		for _, c := range p.capacites {
			if contient(f.Capability, c.ID) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// vue : fiche autorisee pour l'emetteur (§4.6, §8 : l'enumeration ne confere
// aucun droit ; chaque paquet reste controle au depot et a la livraison).
func vue(p *participant, inc *Inclusions) ParticipantVue {
	v := ParticipantVue{
		ParticipantID:   p.id,
		ParticipantType: p.typeP,
		DisplayName:     p.displayName,
		CoordAddress:    p.coordAddress,
		ProfileRevision: p.profileRevision,
	}
	if inc == nil || inc.Versions {
		v.Software = p.software
		v.Compatibility = p.compat
		v.Upstream = p.amont
	}
	if inc == nil || inc.Capabilities {
		v.Capabilities = p.capacites
	}
	depuis := p.statusSince.UTC().Format(time.RFC3339)
	vu := p.lastSeenAt.UTC().Format(time.RFC3339)
	var dernier *string
	if !p.lastSeenAt.IsZero() {
		dernier = &vu
	}
	v.Presence = PresenceVue{
		RailStatus:         p.railStatus,
		UpstreamStatus:     p.upstreamStatus,
		LastSeenAt:         dernier,
		StatusSince:        &depuis,
		PresenceTTLSeconds: TTLDefaut,
		StatusSource:       p.statusSource,
		StatusReason:       p.statusReason,
	}
	if inc == nil || inc.AccessForRequester {
		v.AccessForRequester = &AccesVue{CanAddress: true, AllowedActions: []string{"send"}}
	}
	return v
}

// profilDe : profil declare du participant ; vide = lang (v0.7 historique).
func profilDe(p *participant) string {
	if p.profil == "" {
		return "lang"
	}
	return p.profil
}

// EstInscrit : existence d une adresse dans le registre (assemblage idempotent).
func (a *Annuaire) EstInscrit(coordAddress string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	_, ok := a.part[coordAddress]
	return ok
}

// DefinirProfil : affectation administrative du profil (SPEC-COORD-ANNUAIRE-01
// §6/§10). Le fil Lang v0.7 announce reste fige : le profil ne transite jamais
// sur ce fil, il est defini par le Manager (D1 : assemblage).
func (a *Annuaire) DefinirProfil(id, profil string) error {
	if profil != "lang" && profil != "rail" {
		return &ErreurAnnuaire{Code: CodeInvalidRequest, Motif: "profil inconnu"}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.part[id] // cle : coord_address (identifiant public)
	if !ok {
		p, ok = a.parID[id] // repli : identifiant interne inv-NNNNNN
	}
	if !ok {
		return &ErreurAnnuaire{Code: CodeNotFound, Motif: "participant inconnu"}
	}
	p.profil = profil
	return nil
}

// demandeConnexion : adaptateur Lang de DemanderBail (SPEC-COORD-ANNUAIRE-01
// §6, Lot B). Reponse : allocation_id, target, profile, usage, endpoint,
// expires_at. Le TTL est fixe par le serveur (defaut 90 s, plafond 300 s).
func (a *Annuaire) demandeConnexion(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	b, ea := a.DemanderBail(req.RequestID, requester, req.Target, req.Profile, req.Usage, req.RequestedTTLSeconds)
	if ea != nil {
		return Reponse{}, ea
	}
	return Reponse{
		Code:         CodeOK,
		RequestID:    req.RequestID,
		AllocationID: b.AllocationID,
		Target:       req.Target,
		Profile:      req.Profile,
		Usage:        req.Usage,
		Endpoint:     &b.Endpoint,
		ExpiresAt:    b.ExpiresAt.UTC().Format(time.RFC3339),
	}, nil
}

// libereConnexion : adaptateur Lang de LibererBail (§6). Idempotent pour le
// proprietaire durant la retention.
func (a *Annuaire) libereConnexion(requester string, req Requete) (Reponse, *ErreurAnnuaire) {
	if ea := a.LibererBail(requester, req.AllocationID); ea != nil {
		return Reponse{}, ea
	}
	return Reponse{Code: CodeOK, RequestID: req.RequestID}, nil
}

func contient(liste []string, v string) bool {
	for _, s := range liste {
		if s == v {
			return true
		}
	}
	return false
}

func decodageCurseur(c string) (int, *ErreurAnnuaire) {
	if c == "" {
		return 0, nil
	}
	raw, err := base64.StdEncoding.DecodeString(c)
	if err != nil {
		return 0, &ErreurAnnuaire{Code: CodeCursorExpired, Motif: "curseur illisible"}
	}
	var n int
	if _, err := fmt.Sscanf(string(raw), "%d", &n); err != nil || n < 0 {
		return 0, &ErreurAnnuaire{Code: CodeCursorExpired, Motif: "curseur invalide"}
	}
	return n, nil
}

func payloadErreur(requestID, code, motif string) string {
	raw, _ := json.Marshal(ReponseErreur{
		Extension: Extension,
		Operation: "error",
		RequestID: requestID,
		Code:      code,
		Motif:     motif,
	})
	return string(raw)
}
