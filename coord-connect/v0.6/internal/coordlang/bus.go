// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"github.com/dbouzon/coord-public/coord-connect/v0.6/internal/annuaire"
	"log"
	"strconv"
	"sync"
	"time"
)

// Bus : la tour de controle v0.6. Depots dans l'ordre exact du §6,
// registre des id acceptes, tours, presence, diffusion, compteurs.

const (
	AdressePilote      = "pilote@coord"
	AdresseTour        = "coordinatrice@systeme"
	SilenceSeuilDefaut = 3
)

// Config du bus.
type Config struct {
	DB           string            // chemin SQLite du registre (obligatoire)
	SilenceSeuil int               // tours de silence avant ABSENTE (defaut 3)
	Production   bool              // en production, seules les versions frozen passent (§14)
	Versions     map[string]string // registre des versions : draft/pending/frozen
}

// Bus : structure centrale. Toutes les methodes sont protegees par mu.
type Bus struct {
	mu         sync.Mutex
	auth       *Auth
	procs      map[string]*Process
	annuaire   map[string]string // adresse -> process
	reg        *Registre
	compteurs  *Compteurs
	diffusions map[string]int64 // "process|tour|depart" -> presence (limite §7)
	cfg        Config
	dir        *annuaire.Annuaire // annuaire live v0.7 (facultatif, SPEC v0.7 §9)
}

// NouveauBus ouvre le registre et initialise la tour.
func NouveauBus(cfg Config) (*Bus, error) {
	if cfg.SilenceSeuil <= 0 {
		cfg.SilenceSeuil = SilenceSeuilDefaut
	}
	reg, err := OuvrirRegistre(cfg.DB)
	if err != nil {
		return nil, err
	}
	return &Bus{
		auth:       NouvelleAuth(),
		procs:      map[string]*Process{},
		annuaire:   map[string]string{},
		reg:        reg,
		compteurs:  NouveauxCompteurs(),
		diffusions: map[string]int64{},
		cfg:        cfg,
	}, nil
}

// Fermer libere le registre.
func (b *Bus) Fermer() error { return b.reg.Fermer() }

// Compteurs expose les compteurs (lecture seule pour /metrics).
func (b *Bus) Compteurs() *Compteurs { return b.compteurs }

// EmpreinteEnregistrée : empreinte du registre pour un id déjà accepté
// (raccord Net v0.46 : corrélation du reçu d'admission, sans jamais livrer).
func (b *Bus) EmpreinteEnregistrée(id string) (string, bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.reg.EmpreinteDe(id)
}

// AttacherAnnuaire branche l'annuaire live v0.7 (SPEC v0.7 §9) ; sans
// annuaire attache, les paquets annuaire suivent le traitement v0.6 inchange.
func (b *Bus) AttacherAnnuaire(a *annuaire.Annuaire) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.dir = a
}

// InscrireProcess enregistre un process et ses membres.
func (b *Bus) InscrireProcess(nom string, adresses []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	pr, ok := b.procs[nom]
	if !ok {
		pr = nouveauProcess(nom)
		b.procs[nom] = pr
	}
	for _, a := range adresses {
		pr.Inscrire(a)
		b.annuaire[a] = nom
	}
}

// IncrementerTour : acte de la tour seule (§7).
func (b *Bus) IncrementerTour(process string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if pr, ok := b.procs[process]; ok {
		pr.IncrementerTour(b.cfg.SilenceSeuil)
	}
}

// Reactiver : acte du pilote seul (§7).
func (b *Bus) Reactiver(adresse string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if nom, ok := b.annuaire[adresse]; ok {
		b.procs[nom].Reactiver(adresse)
	}
}

// EmettreJeton : enregistre un jeton d'emetteur (secret jamais conserve).
func (b *Bus) EmettreJeton(secret string, departs []string, exp time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.auth.Emettre(secret, departs, exp)
}

// RevoquerJeton : revoque un jeton.
func (b *Bus) RevoquerJeton(secret string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.auth.Revoquer(secret)
}

// versionAdmise : header absent/inconnu -> VERSION_LANG_INCONNUE ;
// en production, non frozen -> VERSION_LANG_NON_FIGEE (r3, §6/§14).
func (b *Bus) versionAdmise(header string) *Rejet {
	if header != LangVersion && header != LangVersion07 {
		return RejetVersionLangInconnue()
	}
	if header == LangVersion07 {
		// v0.7 draft : atelier uniquement, jamais en production (SPEC v0.7 §0).
		if b.cfg.Versions[LangVersion07] != "draft" || b.cfg.Production {
			return RejetVersionLangNonFigee()
		}
		return nil
	}
	if b.cfg.Production && b.cfg.Versions[header] != "frozen" {
		return RejetVersionLangNonFigee()
	}
	return nil
}

// Deposer : verification dans l'ordre du §6, arret au premier echec.
// Un rejet n'est jamais livre et ne laisse aucune trace negative sur l'id.
func (b *Bus) Deposer(p Paquet, secret, headerVersion string) (string, *Rejet) {
	b.mu.Lock()
	defer b.mu.Unlock()

	// 1. Jeton valide et depart autorise.
	if r := b.verifierJeton(secret, p.Depart); r != nil {
		return "", r
	}
	// 2-3. Version du langage : header connu, concordance avec le paquet.
	if r := b.versionAdmise(headerVersion); r != nil {
		return "", r
	}
	if p.LangVersion != headerVersion {
		return "", RejetFormatInvalide()
	}
	// 4. Forme et taille.
	if r := p.ValiderForme(); r != nil {
		return "", r
	}
	// 5. Empreinte.
	if r := p.VerifierEmpreinte(); r != nil {
		return "", r
	}
	// 6. Registre des id.
	ancienne, connu, err := b.reg.EmpreinteDe(p.ID)
	if err != nil {
		log.Printf("[REGISTRE] lecture id=%s : %v", p.ID, err)
		return "", RejetFormatInvalide()
	}
	if connu {
		if ancienne == p.Empreinte {
			return "", RejetDuplicateID()
		}
		// Alerte pilote : id deja accepte avec une autre empreinte (§6).
		log.Printf("[ID_CONFLIT] id=%s depart=%s intention=%s", p.ID, p.Depart, p.Intention)
		return "", RejetIDConflit()
	}
	// 7-10. Tours, adresses, presence, limite de diffusion.
	if r := b.limiteDiffusion(&p); r != nil {
		return "", r
	}
	statut, rejet := b.controlerTour(&p)
	if rejet != nil {
		return "", rejet
	}
	// Acceptation : registre atomique puis livraison.
	if _, err := b.reg.Ajouter(p.ID, p.Empreinte, AlgoEmpreinte, p.Horodatage); err != nil {
		log.Printf("[REGISTRE] ecriture id=%s : %v", p.ID, err)
		return "", RejetFormatInvalide()
	}
	if b.dir != nil && p.Intention == IntentionDemande && p.Arrivee == AdresseTour {
		if rep, ok := b.dir.TraiterDemande(p.Payload, p.ID, p.Depart); ok {
			b.repondreAnnuaire(&p, rep, statut)
			b.compteurs.Incr("depots", p.ProcessArrivee(), p.Tour, "", p.Intention)
			return statut, nil
		}
	}
	b.livrer(&p, statut)
	b.compteurs.Incr("depots", p.ProcessArrivee(), p.Tour, "", p.Intention)
	if statut == StatutEnRetard {
		b.compteurs.Incr("en_retard", p.ProcessArrivee(), p.Tour, "", p.Intention)
	}
	return statut, nil
}

// repondreAnnuaire : la tour emet la reponse INFO corroboree par request_id
// (SPEC v0.7 §2, §4.6) et la livre a l'emetteur authentifie. Aucune donnee de
// mission, aucun secret dans le payload d'annuaire (§8).
func (b *Bus) repondreAnnuaire(req *Paquet, repPayload, statut string) {
	rep := Paquet{
		ID:          NouvelID(),
		LangVersion: req.LangVersion,
		Tour:        req.Tour,
		Depart:      AdresseTour,
		Arrivee:     req.Depart,
		Intention:   IntentionInfo,
		Horodatage:  time.Now().UTC().Format(time.RFC3339),
		Payload:     repPayload,
	}
	emp, err := EmpreinteJCS(rep)
	if err != nil {
		log.Printf("[ANNUAIRE] empreinte reponse : %v", err)
		return
	}
	rep.Empreinte = emp
	if _, err := b.reg.Ajouter(rep.ID, rep.Empreinte, AlgoEmpreinte, rep.Horodatage); err != nil {
		log.Printf("[ANNUAIRE] registre reponse : %v", err)
		return
	}
	if nom, ok := b.annuaire[rep.Arrivee]; ok {
		b.procs[nom].livrer(rep.Arrivee, Livre{Paquet: rep, Statut: statut})
	}
}

// verifierJeton : 401 absent/expire/revoque, 403 depart non couvert (§6).
func (b *Bus) verifierJeton(secret, depart string) *Rejet {
	j, ok := b.auth.parHash[EmpreinteJeton(secret)]
	if secret == "" || !ok || j.Revoque || (!j.Exp.IsZero() && time.Now().After(j.Exp)) {
		return RejetEmetteurNonAutorise401()
	}
	if !j.Departs[depart] {
		return RejetEmetteurNonAutorise403()
	}
	return nil
}

// limiteDiffusion : un paquet de diffusion par tour et par emetteur (§7).
func (b *Bus) limiteDiffusion(p *Paquet) *Rejet {
	if !p.EstDiffusion() {
		return nil
	}
	cle := p.Arrivee + "|" + p.Depart + "|" + strconv.FormatInt(p.Tour, 10)
	if b.diffusions[cle] > 0 {
		return RejetDiffusionLimitee()
	}
	b.diffusions[cle] = 1
	return nil
}

// controlerTour applique le tableau des tours (§7) puis les controles
// d'adresse connue et de presence (§6 lignes "adresse", "destinataire").
func (b *Bus) controlerTour(p *Paquet) (string, *Rejet) {
	if p.Intention != IntentionGouvernance {
		if _, ok := b.annuaire[p.Arrivee]; !ok && !p.EstDiffusion() {
			return "", RejetAdresseInconnue()
		}
		if p.EstDiffusion() {
			if _, ok := b.procs[p.Arrivee]; !ok {
				return "", RejetAdresseInconnue()
			}
		}
	}
	pr := b.procs[p.ProcessArrivee()]
	passe := pr != nil && p.Tour < pr.Tour
	futur := pr != nil && p.Tour > pr.Tour

	switch {
	case p.Intention == IntentionEchecTechnique:
		if futur {
			return "", RejetTourInvalide()
		}
		if passe {
			return StatutEnRetard, nil
		}
		return StatutNormal, nil

	case p.Intention == IntentionGouvernance && p.Depart == AdressePilote:
		return StatutNormal, nil

	case p.Intention == IntentionGouvernance:
		if futur {
			return "", RejetTourInvalide()
		}
		if passe {
			return StatutEnRetard, nil
		}
		return StatutNormal, nil

	case p.Intention == IntentionDemande && p.Arrivee == AdresseTour:
		return StatutNormal, nil

	default:
		if passe || futur {
			return "", RejetTourInvalide()
		}
		// Destinataire non ABSENTE (§6).
		if !p.EstDiffusion() {
			if m, ok := b.membre(p.Arrivee); ok && m.Statut == MembreAbsent {
				return "", RejetDestinataireAbsent()
			}
		}
		return StatutNormal, nil
	}
}

// membre retourne le membre d'une adresse.
func (b *Bus) membre(adresse string) (*Membre, bool) {
	nom, ok := b.annuaire[adresse]
	if !ok {
		return nil, false
	}
	m, ok := b.procs[nom].Membres[adresse]
	return m, ok
}

// livrer : GOUVERNANCE vers le pilote sans file d'attente (§8) ;
// DEMANDE annuaire vers la tour ; diffusion aux pairs non ABSENTE (§7).
func (b *Bus) livrer(p *Paquet, statut string) {
	l := Livre{Paquet: *p, Statut: statut}
	switch {
	case p.Intention == IntentionGouvernance:
		if pr, ok := b.procs["coord"]; ok {
			pr.livrer(AdressePilote, l)
		}
	case p.Intention == IntentionDemande && p.Arrivee == AdresseTour:
		if pr, ok := b.procs["systeme"]; ok {
			pr.livrer(AdresseTour, l)
		}
	case p.EstDiffusion():
		pr := b.procs[p.Arrivee]
		if pr != nil {
			b.compteurs.Incr("diffusions_par_tour", pr.Nom, pr.Tour, "", p.Intention)
			for _, m := range pr.Membres {
				if m.Statut == MembreAbsent || m.Adresse == p.Depart {
					continue
				}
				pr.livrer(m.Adresse, l)
			}
		}
	default:
		if pr, ok := b.procs[b.annuaire[p.Arrivee]]; ok {
			pr.livrer(p.Arrivee, l)
		}
	}
	// Activite de l'emetteur pour le decompte de silence (§7).
	if nomDep, ok := b.annuaire[p.Depart]; ok {
		b.procs[nomDep].toucher(p.Depart)
	}
}

// Boite : le destinataire retire son prochain paquet (200) ou rien (204).
func (b *Bus) Boite(adresse, secret string) (Livre, *Rejet) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.jetonCouvre(secret, adresse) {
		return Livre{}, RejetEmetteurNonAutorise403()
	}
	if nom, ok := b.annuaire[adresse]; ok {
		if l, dispo := b.procs[nom].boite(adresse); dispo {
			b.procs[nom].toucher(adresse)
			return l, nil
		}
	}
	return Livre{}, nil
}

// Ack : accuse la reception (codes r3 : ACK_ID_INCONNU / ACK_DEJA_FAIT /
// EMETTEUR_NON_AUTORISE 403).
func (b *Bus) Ack(adresse, id, secret string) *Rejet {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.jetonCouvre(secret, adresse) {
		return RejetEmetteurNonAutorise403()
	}
	if nom, ok := b.annuaire[adresse]; ok {
		if r := b.procs[nom].ack(adresse, id); r != nil {
			return r
		}
		b.procs[nom].toucher(adresse)
		return nil
	}
	return RejetAdresseInconnue()
}

// Reproposer : les paquets non acquittes repassent en tete de file (§5).
// Appele par la boucle de la tour selon RequeueDelay (defaut 30 s).
func (b *Bus) Reproposer() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, pr := range b.procs {
		pr.reproposer()
	}
}

// jetonCouvre : un jeton ne lit que ses propres adresses (§5).
func (b *Bus) jetonCouvre(secret, adresse string) bool {
	j, ok := b.auth.parHash[EmpreinteJeton(secret)]
	return ok && !j.Revoque && (j.Exp.IsZero() || time.Now().Before(j.Exp)) && j.Departs[adresse]
}
