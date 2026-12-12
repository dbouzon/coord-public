// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"coordengine/internal/coordlang"
)

// statutsConnusBoite : le champ statut est optionnel ; inconnu -> WARN
// dédupliqué 1 par valeur, jamais bloquant (§4).
var statutsConnusBoite = map[string]bool{"": true, "EN_RETARD": true}

// Boucle : mono-consommateur, table d'états §5.4, reprise §5.5 au
// démarrage. Ne retourne que sur ctx annulé, ou bus injoignable après
// N cycles consécutifs (re-résolution puis arrêt déterministe).
// Les erreurs applicatives, rejets et ECHEC_TECHNIQUE passent par le
// journal et le signal, jamais par le retour de Boucle.
func (c *Client) Boucle(ctx context.Context, app AppAdapter) error {
	if !c.boucleActive.CompareAndSwap(false, true) {
		return errors.New("coordclient: Boucle déjà en cours sur cette instance")
	}
	defer func() {
		c.boucleActive.Store(false)
		c.boucleSortie.Store(true) // état terminal : plus aucune méthode réseau
		c.annuaireRetrait()        // §5.7 : withdraw à la sortie de Boucle
		c.fermerInterne()          // verrou libéré, journal fermé
	}()
	if c.annuaireActif() { // §5.7 : heartbeat pendant Boucle uniquement, via Horloge injectée
		actx, annuler := context.WithCancel(ctx)
		defer annuler() // aucun goroutine zombie à la sortie
		go c.boucleAnnuaire(actx)
	}
	if err := c.reprise(ctx, app); err != nil {
		return err
	}
	return c.consommer(ctx, app)
}

// arriveeDeSignal : destination du ECHEC_TECHNIQUE : le process du
// paquet source si connu, sinon le propre process du client (la tour
// relaie vers le pilote, v0.6 §3).
func (c *Client) arriveeDeSignal(e *entreeJournal) string {
	if e.Arrivee != "" {
		return e.Arrivee
	}
	return c.processAdresse()
}

// reprise : table §5.5, source unique des transitions au démarrage.
func (c *Client) reprise(ctx context.Context, app AppAdapter) error {
	for _, e := range c.journal.toutes() {
		if e.terminal() {
			continue // aucune action au démarrage (§5.5)
		}
		switch e.Etat {
		case EtatExecute:
			c.repriseExecute(ctx, e)
		case EtatErreur1:
			if len(e.PaquetSource) == 0 {
				// Fail-closed : pas de 2e exécution sans le paquet source.
				c.alertes.warn("REPRISE_SANS_SOURCE", "ERREUR_1 sans paquet source : "+e.ID+" laissé en l'état")
				continue
			}
			var source coordlang.Paquet
			if err := json.Unmarshal(e.PaquetSource, &source); err != nil {
				return fmt.Errorf("%w : paquet source illisible pour %s : %v", ErrJournalInvalide, e.ID, err)
			}
			if err := c.executer(ctx, app, e, &coordlang.Livre{Paquet: source}); err != nil {
				return err
			}
		case EtatEchecASignaler:
			c.renvoyerSignal(ctx, e)
		case EtatReserve:
			// RESERVE orpheline : jamais ré-exécutée, jamais acquittée (§5.5).
			coutPrudent := c.cfg.CoutJetonsDefaut
			pl := c.payloadEchec(AppErreur{
				Code:             "AUTRE",
				Detail:           "arrêt brutal, résultat inconnu",
				CoutEstimeJetons: &coutPrudent,
			}, e.Tentatives)
			c.marquerEchecEnvoye(ctx, e, pl)
		}
	}
	// Seuil de saturation (§5.6) : un seul signal avec le total, jamais
	// de double signalement après redémarrage (marqueur durable).
	if err := c.signalerSaturation(ctx); err != nil {
		return err
	}
	return c.journal.purger()
}

// repriseExecute : EXECUTE sans ack (§5.5). reponse_pending non vide ->
// rejeu à l'identique (DUPLICATE_ID = succès) ; puis ack (200/409 ->
// ACQUITTE, 404 -> ACK_INTROUVABLE, 403 -> ADRESSE_REFUSEE) ; rejet
// définitif du rejeu -> REPONSE_REJETEE + ack du paquet source.
// Bus injoignable : différé (retenté quand le bus répond, §5.5).
func (c *Client) repriseExecute(ctx context.Context, e *entreeJournal) {
	if len(e.ReponsePending) > 0 {
		rejet, terr := c.transport.Deposer(ctx, e.ReponsePending)
		if terr != nil {
			c.alertes.warn("REJEU_DIFFERE", "rejeu de la réponse "+e.ID+" différé : "+terr.Error())
			return
		}
		if rejet != nil && rejet.Code != coordlang.CodeDuplicateID {
			// Rejet définitif : REPONSE_REJETEE (§5.5), ack du paquet source.
			c.alertes.warn("REPONSE_REJETEE", "rejeu de la réponse "+e.ID+" rejeté : "+rejet.Code)
			c.marquer(e, EtatReponseRejetee)
			c.acquitter(ctx, e)
			return
		}
	}
	c.acquitter(ctx, e)
}

// reessayerExecutes : rejeu des EXECUTE différés quand le bus répond
// (appelé sur 204 : le bus est joignable, aucune entrée en cours).
func (c *Client) reessayerExecutes(ctx context.Context) {
	for _, e := range c.journal.toutes() {
		if e.Etat == EtatExecute && !e.terminal() {
			c.repriseExecute(ctx, e)
		}
	}
}

// renvoyerSignal : ECHEC_A_SIGNALER -> renvoyer le payload conservé
// (§5.5) ; envoi réussi -> ECHEC_SIGNALE ; échec -> reste (jamais
// purgée, jamais perdue, jamais de double signalement).
func (c *Client) renvoyerSignal(ctx context.Context, e *entreeJournal) {
	if err := c.envoyerEchecTechnique(ctx, c.arriveeDeSignal(e), e.Echec); err != nil {
		c.alertes.warn("SIGNAL_DIFFERE", "signal "+e.ID+" différé : "+err.Error())
		return
	}
	c.marquer(e, EtatEchecSignale)
}

// signalerSaturation : ECHEC_TECHNIQUE avec le total au seuil (§5.6),
// marqueur durable anti-double signalement.
func (c *Client) signalerSaturation(ctx context.Context) error {
	const idMarqueur = "journal-sature"
	if e := c.journal.lire(idMarqueur); e != nil && e.Etat == EtatEchecSignale {
		return nil // déjà signalé (jamais de double signalement)
	}
	if c.journal.taille() <= c.cfg.PlafondJournal {
		return nil
	}
	total := c.journal.taille()
	pl := c.payloadEchec(AppErreur{
		Code:   "AUTRE",
		Detail: "journal_sature : " + strconv.Itoa(total) + " entrées",
	}, 1)
	if err := c.envoyerEchecTechnique(ctx, c.processAdresse(), pl); err != nil {
		c.alertes.warn("SATURATION_NON_SIGNALABLE", err.Error())
		return nil
	}
	c.marquer(&entreeJournal{
		SchemaVersion: schemaJournal, ID: idMarqueur, Etat: EtatEchecSignale,
		Tentatives: 1, CreatedAt: c.horloge.Maintenant().UnixNano(),
	}, EtatEchecSignale)
	return nil
}

// consommer : boucle principale (§5.4).
func (c *Client) consommer(ctx context.Context, app AppAdapter) error {
	cyclesBus := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		livre, rejet, terr := c.transport.Boite(ctx, c.cfg.Adresse)
		if terr != nil || rejet != nil {
			cyclesBus++
			if cyclesBus > c.cfg.CyclesBusMax {
				// Re-résolution + revalidation avant l'arrêt final (§5).
				if err := c.transport.Revalider(); err != nil {
					return fmt.Errorf("%w : %v", ErrBusInjoignable, err)
				}
				l2, r2, t2 := c.transport.Boite(ctx, c.cfg.Adresse)
				if t2 != nil || r2 != nil {
					return fmt.Errorf("%w : %d cycles consécutifs, re-résolution effectuée", ErrBusInjoignable, c.cfg.CyclesBusMax)
				}
				cyclesBus = 0
				if err := c.traiterLivre(ctx, app, l2); err != nil {
					return err
				}
				continue
			}
			if err := c.attendre(ctx, c.delaiBackoff(cyclesBus-1)); err != nil {
				return err
			}
			continue
		}
		cyclesBus = 0
		if livre == nil { // 204 : intervalPolling, pas le backoff (§5)
			c.reessayerExecutes(ctx)
			if err := c.attendre(ctx, c.cfg.IntervalPolling); err != nil {
				return err
			}
			continue
		}
		if !statutsConnusBoite[livre.Statut] {
			c.alertes.warn("STATUT_INCONNU", "statut de boîte "+livre.Statut+" non documenté, consommation normale")
		}
		if err := c.traiterLivre(ctx, app, livre); err != nil {
			return err
		}
		if err := c.journal.purger(); err != nil {
			return err
		}
		if err := c.signalerSaturation(ctx); err != nil {
			return err
		}
	}
}

// traiterLivre : table d'états §5.4 (source unique en boucle).
func (c *Client) traiterLivre(ctx context.Context, app AppAdapter, l *coordlang.Livre) error {
	if estPaquetAnnuaire(&l.Paquet) { // §5.7 : jamais un paquet applicatif, jamais fatal
		return c.traiterReponseAnnuaire(ctx, l)
	}
	id := l.Paquet.ID
	e := c.journal.lire(id)
	if e != nil {
		switch e.Etat {
		case EtatAcquitte, EtatEchecSignale, EtatAckIntrouvable, EtatAdresseRefusee, EtatReponseRejetee:
			c.acquitter(ctx, e) // ack immédiat idempotent, sans OnPaquet (§5.4)
			return nil
		case EtatEchecASignaler:
			c.renvoyerSignal(ctx, e)
			c.acquitter(ctx, e) // le signal vaut clôture
			return nil
		case EtatErreur1:
			return c.executer(ctx, app, e, l)
		case EtatExecute, EtatReserve:
			// jamais vu en boucle (§5.4) ; fail-closed : ack sans exécution.
			c.alertes.warn("ETAT_INATTENDU_EN_BOUCLE", e.Etat+" pour "+id+" : ack sans exécution")
			c.acquitter(ctx, e)
			return nil
		}
	}
	// id inconnu : RESERVE (fsync AVANT OnPaquet, §5.3) -> OnPaquet ->
	// réponse éventuelle -> ack.
	sourceJSON, err := json.Marshal(l.Paquet)
	if err != nil {
		return err
	}
	if err := c.journal.reserver(id, sourceJSON); err != nil {
		return err
	}
	e = c.journal.lire(id)
	return c.executer(ctx, app, e, l)
}

// executer : appel OnPaquet selon le compteur (incrémenté AVANT l'appel
// suivant, §5.3 : RESERVE naît à tentatives=1 ; ERREUR_1 -> 2), dépôt
// éventuel de la réponse, ack, signal.
func (c *Client) executer(ctx context.Context, app AppAdapter, e *entreeJournal, l *coordlang.Livre) error {
	if e.Etat == EtatErreur1 {
		e.Tentatives++ // incrément avant l'appel suivant (§5.3)
		if err := c.journal.transition(e); err != nil {
			return err
		}
	}
	reponse, err := app.OnPaquet(ctx, PaquetRecu{Paquet: l.Paquet, Statut: statutBoite(l.Statut)})
	if err != nil {
		return c.gererErreurApplicative(ctx, e, err)
	}
	// Succès : EXECUTE (fsync AVANT ack et dépôt, §5.3).
	e.Etat = EtatExecute
	if reponse != nil {
		p, octets, cerr := c.preparerReponse(reponse, l.Paquet)
		if cerr != nil {
			return cerr
		}
		e.ReponsePending = octets
		e.ReponseID = p.ID
		if err := c.journal.transition(e); err != nil {
			return err
		}
		if err := c.deposerReponse(ctx, e); err != nil {
			return err
		}
	} else if err := c.journal.transition(e); err != nil {
		return err
	}
	// (nil, nil) = pas de réponse applicative : aucun dépôt, ack direct.
	c.acquitter(ctx, e)
	return nil
}

// preparerReponse : la réponse du driver est complétée par le SDK
// (id, depart = adresse de l'instance, lang_version, horodatage,
// empreinte), jamais laissée au driver.
func (c *Client) preparerReponse(r *coordlang.Paquet, source coordlang.Paquet) (coordlang.Paquet, []byte, error) {
	p := *r
	if p.ID == "" {
		id, err := c.nouvelID()
		if err != nil {
			return p, nil, err
		}
		p.ID = id
	}
	p.Depart = c.cfg.Adresse // une instance = une adresse (§4)
	p.LangVersion = VersionLang
	if p.Tour == 0 {
		p.Tour = source.Tour
	}
	if p.Horodatage == "" {
		p.Horodatage = c.horloge.Maintenant().UTC().Format(time.RFC3339Nano)
	}
	p.Payload = coordlang.NormaliserPayload(p.Payload)
	if len(p.Payload) > coordlang.TailleMaxPaquet {
		return p, nil, &ErreurRejet{Code: coordlang.CodePayloadTropGros, HTTP: 413, Detail: "réponse > 1 Mio (refus local)"}
	}
	emp, err := coordlang.EmpreinteJCS(p)
	if err != nil {
		return p, nil, err
	}
	p.Empreinte = emp
	octets, err := json.Marshal(p)
	if err != nil {
		return p, nil, err
	}
	return p, octets, nil
}

// deposerReponse : dépôt de la réponse avec retentes internes (même id,
// mêmes octets) ; à l'épuisement : escalade ECHEC_TECHNIQUE (§5a) ;
// rejet définitif : REPONSE_REJETEE + ack du paquet source (§5.3).
func (c *Client) deposerReponse(ctx context.Context, e *entreeJournal) error {
	for tentative := 0; tentative <= c.cfg.RetentesIncertaines; tentative++ {
		if tentative > 0 {
			if err := c.attendre(ctx, c.delaiBackoff(tentative-1)); err != nil {
				break
			}
		}
		rejet, terr := c.transport.Deposer(ctx, e.ReponsePending)
		if terr == nil {
			if rejet == nil || rejet.Code == coordlang.CodeDuplicateID {
				return nil // dépôt acquis (DUPLICATE_ID = succès, §5)
			}
			// Rejet définitif : REPONSE_REJETEE (§5.3), réponse conservée.
			c.alertes.warn("REPONSE_REJETEE", "dépôt de la réponse "+e.ID+" rejeté : "+rejet.Code)
			c.marquer(e, EtatReponseRejetee)
			c.acquitter(ctx, e) // ack du paquet source, aucun nouveau dépôt
			return nil
		}
	}
	// Épuisement (dépôt lié à une entrée) : escalade §5a.
	coutPrudent := c.cfg.CoutJetonsDefaut
	pl := c.payloadEchec(AppErreur{
		Code: "AUTRE", Detail: "dépôt de réponse incertain après 3 tentatives", CoutEstimeJetons: &coutPrudent,
	}, e.Tentatives)
	c.marquerEchecEnvoye(ctx, e, pl)
	c.acquitter(ctx, e)
	return nil
}

// gererErreurApplicative : 1re erreur -> ERREUR_1 (tentatives inchangé,
// §5.3) ; 2e -> ECHEC_TECHNIQUE (tentatives=2) + signal, puis ack
// (§5.4/§5.6).
func (c *Client) gererErreurApplicative(ctx context.Context, e *entreeJournal, err error) error {
	var appErr AppErreur
	switch v := err.(type) {
	case AppErreur:
		appErr = v
	case *AppErreur:
		if v != nil {
			appErr = *v
		} else {
			appErr = AppErreur{Code: "AUTRE", Detail: "erreur nil"}
		}
	default:
		appErr = AppErreur{Code: "AUTRE", Detail: err.Error()}
	}
	if e.Etat == EtatReserve {
		c.marquer(e, EtatErreur1)
		return nil
	}
	pl := c.payloadEchec(appErr, e.Tentatives) // tentatives=2 (§5.6)
	c.marquerEchecEnvoye(ctx, e, pl)
	c.acquitter(ctx, e)
	return nil
}

// marquerEchecEnvoye : envoi du signal ; réussi -> ECHEC_SIGNALE,
// échec transport -> ECHEC_A_SIGNALER (signal conservé, jamais perdu,
// renvoyé dès que le bus répond).
func (c *Client) marquerEchecEnvoye(ctx context.Context, e *entreeJournal, pl json.RawMessage) {
	e.Echec = pl
	if err := c.envoyerEchecTechnique(ctx, c.arriveeDeSignal(e), pl); err != nil {
		c.alertes.warn("ECHEC_A_SIGNALER", "signal conservé pour "+e.ID+" : "+err.Error())
		c.marquer(e, EtatEchecASignaler)
		return
	}
	c.marquer(e, EtatEchecSignale)
}

// acquitter : ack 200/409 -> ACQUITTE (sauf états qui valent clôture) ;
// 404 -> ACK_INTROUVABLE (WARN, terminal, sans signal) ; 403 ->
// ADRESSE_REFUSEE (idem) ; jamais fatal pour la boucle (§4, §5.4/§5.5).
func (c *Client) acquitter(ctx context.Context, e *entreeJournal) {
	statut, rejet, err := c.transport.Ack(ctx, e.ID, c.cfg.Adresse)
	if err != nil {
		c.alertes.warn("ACK_TRANSPORT", "ack de "+e.ID+" différé : "+err.Error())
		return
	}
	if rejet != nil {
		c.alertes.warn("ACK_REJET", "ack de "+e.ID+" : "+rejet.Code)
		return
	}
	switch statut {
	case 200, 409: // 409 ACK_DEJA_FAIT vaut acquittement (§4)
		if e.Etat != EtatEchecSignale && e.Etat != EtatReponseRejetee {
			c.marquer(e, EtatAcquitte)
		}
	case 404:
		c.alertes.warn("ACK_INTROUVABLE", "ack_introuvable_apres_execute : "+e.ID+" (terminal, sans ECHEC_TECHNIQUE)")
		c.marquer(e, EtatAckIntrouvable)
	case 403:
		c.alertes.warn("ADRESSE_REFUSEE", "adresse_refusee_apres_execute : "+e.ID+" (terminal, sans ECHEC_TECHNIQUE)")
		c.marquer(e, EtatAdresseRefusee)
	default:
		c.alertes.warn("ACK_STATUT_INATTENDU", "ack de "+e.ID+" statut "+strconv.Itoa(statut))
	}
}

// marquer : transition journal ; JOURNAL_INVIABLE remontée au driver
// (arrêt immédiat fail-closed).
func (c *Client) marquer(e *entreeJournal, etat string) error {
	e.Etat = etat
	if err := c.journal.transition(e); err != nil {
		c.alertes.erreur("JOURNAL_INVIABLE", err.Error())
		return err
	}
	return nil
}

func (c *Client) processAdresse() string {
	s := c.cfg.Adresse
	for i := 0; i < len(s); i++ {
		if s[i] == '@' {
			return s[i+1:]
		}
	}
	return s
}

// statutBoite : EN_RETARD exposé, absent/inconnu -> StatutVide (§4).
func statutBoite(s string) StatutBoite {
	if s == "EN_RETARD" {
		return StatutEnRetard
	}
	return StatutVide
}
