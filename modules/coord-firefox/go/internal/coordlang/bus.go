// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlang

import (
	"coordengine/internal/annuaire"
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
	if header != LangVersion && header != LangVersion07 && header != LangVersion08 {
		return RejetVersionLangInconnue()
	}
	if header == LangVersion07 || header == LangVersion08 {
		// Versions de travail : activation explicite en atelier uniquement.
		if b.cfg.Versions[header] != "draft" || b.cfg.Production {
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
    admis := false
    if p.EstDiffusion() {
        defer func() {
            if !admis { delete(b.diffusions,p.Arrivee+"|"+p.Depart+"|"+strconv.FormatInt(p.Tour,10)) }
        }()
    }
	statut, rejet := b.controlerTour(&p)
	if rejet != nil {
		return "", rejet
	}
    paquets := []Paquet{p}
    maintenant := time.Now().UTC().Format("2006-01-02T15:04:05Z")
    var livraisons []livraison
    if b.dir != nil && p.Intention == IntentionDemande && p.Arrivee == AdresseTour {
        if payload, ok := b.dir.TraiterDemande(p.Payload,p.ID,p.Depart); ok {
            rep := Paquet{ID:NouvelID(),LangVersion:p.LangVersion,Tour:p.Tour,
                Depart:AdresseTour,Arrivee:p.Depart,Intention:IntentionInfo,
                Horodatage:maintenant,Payload:payload}
            emp, err := EmpreinteJCS(rep)
            if err != nil { return "", RejetStockage() }
            rep.Empreinte = emp
            paquets = append(paquets,rep)
            if _, ok := b.annuaire[rep.Arrivee]; ok {
                livraisons = append(livraisons,livraison{rep.Arrivee,Livre{Paquet:rep,Statut:statut},maintenant})
            }
            if err := b.reg.admettre(paquets,livraisons); err != nil { return "",RejetStockage() }
            admis = true
            b.compteurs.Incr("depots",p.ProcessArrivee(),p.Tour,"",p.Intention)
            return statut,nil
        }
    }
    for _, adresse := range b.destinations(&p) {
        livraisons = append(livraisons,livraison{adresse,Livre{Paquet:p,Statut:statut},maintenant})
    }
    if err := b.reg.admettre(paquets,livraisons); err != nil {
        log.Printf("[REGISTRE] admission id=%s : %v",p.ID,err)
        return "",RejetStockage()
    }
    admis = true
    if nom, ok := b.annuaire[p.Depart]; ok { b.procs[nom].toucher(p.Depart) }
    b.compteurs.Incr("depots",p.ProcessArrivee(),p.Tour,"",p.Intention)
    if statut == StatutEnRetard { b.compteurs.Incr("en_retard",p.ProcessArrivee(),p.Tour,"",p.Intention) }
    return statut,nil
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

// destinations calcule les destinataires avant la transaction d'admission.
func (b *Bus) destinations(p *Paquet) []string {
    dest := []string{}
    switch {
    case p.Intention == IntentionGouvernance:
        if _, ok := b.procs["coord"]; ok { dest = append(dest,AdressePilote) }
    case p.Intention == IntentionDemande && p.Arrivee == AdresseTour:
        if _, ok := b.procs["systeme"]; ok { dest = append(dest,AdresseTour) }
    case p.EstDiffusion():
        if pr := b.procs[p.Arrivee]; pr != nil {
            for _, m := range pr.Membres {
                if m.Statut != MembreAbsent && m.Adresse != p.Depart { dest = append(dest,m.Adresse) }
            }
        }
    default:
        if _, ok := b.procs[b.annuaire[p.Arrivee]]; ok { dest = append(dest,p.Arrivee) }
    }
    return dest
}

// Boite : lecture REPEATABLE de la tete de boite non acquittee (200) ou rien
// (204). La lecture ne supprime rien : apres crash, la meme livraison est
// relue jusqu'a ACK (décision pilote #288).
func (b *Bus) Boite(adresse, secret string) (Livre, *Rejet) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.jetonCouvre(secret, adresse) {
		return Livre{}, RejetEmetteurNonAutorise403()
	}
	if nom, ok := b.annuaire[adresse]; ok {
		l, dispo, err := b.reg.ProchaineLivraison(adresse)
		if err != nil { return Livre{},RejetStockage() }
        if !dispo { return Livre{},nil }
		b.procs[nom].toucher(adresse)
		return l, nil
	}
	return Livre{}, nil
}

// Ack : acquittement metier, AUTHENTIFIE et IDEMPOTENT (décision pilote
// #288) : un paquet deja acquitte repond succes, meme si le premier retour
// reseau de l'ACK a ete perdu. Seul un id jamais livre est rejete 404.
func (b *Bus) Ack(adresse, id, secret string) *Rejet {
    _, r := b.AckDate(adresse,id,secret)
    return r
}

// AckDate retourne la date du premier acquittement authentifie.
func (b *Bus) AckDate(adresse, id, secret string) (string,*Rejet) {
    b.mu.Lock()
    defer b.mu.Unlock()
    if !b.jetonCouvre(secret,adresse) { return "",RejetEmetteurNonAutorise403() }
    if _, ok := b.annuaire[adresse]; !ok { return "",RejetAdresseInconnue() }
    date,err := b.reg.AcquitterDate(adresse,id,time.Now().UTC().Format("2006-01-02T15:04:05Z"))
    if err == ErrAckIdInconnu { return "",RejetAckIdInconnu() }
    if err != nil { return "",RejetStockage() }
    b.procs[b.annuaire[adresse]].toucher(adresse)
    return date,nil
}

// Reproposer : sans effet desormais — la boite durable rend la lecture
// repetable jusqu'a ACK, il n'y a plus de file volatile a reordonner (§5,
// évolution de contrat explicitement validée #288).
func (b *Bus) Reproposer() {}

// jetonCouvre : un jeton ne lit que ses propres adresses (§5).
func (b *Bus) jetonCouvre(secret, adresse string) bool {
	j, ok := b.auth.parHash[EmpreinteJeton(secret)]
	return ok && !j.Revoque && (j.Exp.IsZero() || time.Now().Before(j.Exp)) && j.Departs[adresse]
}

