// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"errors"
	"fmt"
)

// Erreurs sentinelles (fail-closed) ; testables par errors.Is.
var (
	// ErrBoucleTerminee : état terminal boucle_sortie — après tout retour
	// de Boucle, Deposer/DeposerAvecID/SignalerEchec retournent cette erreur ;
	// la reprise se fait par un nouveau client, jamais par réutilisation.
	ErrBoucleTerminee = errors.New("coordclient: boucle_sortie — aucune méthode réseau sans verrou détenu")
	// ErrDejaSignale : SignalerEchec sur une entrée déjà ECHEC_SIGNALE (no-op réseau).
	ErrDejaSignale = errors.New("coordclient: échec déjà signalé")
	// ErrHorsBoucleRequis : SignalerEchec est réservé au hors-boucle.
	ErrHorsBoucleRequis = errors.New("coordclient: SignalerEchec est réservé au hors-boucle")
	// ErrVerrouOccupe : démarrage refusé, verrou d'instance déjà tenu (adresse, busURL).
	ErrVerrouOccupe = errors.New("coordclient: VERROU_OCCUPE — verrou d'instance déjà tenu")
	// ErrJournalInvalide : refus de démarrer, journal non conforme (fail-closed,
	// aucune réparation automatique ; récupération manuelle = pilote, hors SDK).
	ErrJournalInvalide = errors.New("coordclient: JOURNAL_INVALIDE — journal non conforme, démarrage refusé")
	// ErrJournalInviable : arrêt immédiat fail-closed, échec d'écriture/fsync du journal.
	ErrJournalInviable = errors.New("coordclient: JOURNAL_INVIABLE — écriture/fsync du journal échoué")
	// ErrVecteurNonConforme : auto-test de démarrage §5.1 échoué.
	ErrVecteurNonConforme = errors.New("coordclient: VECTEUR_NON_CONFORME — auto-test v0.6 §3.2 échoué")
	// ErrBusNonSecure : bus distant en http:// refusé (§6).
	ErrBusNonSecure = errors.New("coordclient: ERR_BUS_NON_SECURE — bus distant exige https://")
	// ErrAdresseInterdite : le SDK refuse d'émettre depuis pilote@coord et coordinatrice@systeme.
	ErrAdresseInterdite = errors.New("coordclient: adresse interdite (pilote@coord / coordinatrice@systeme)")
	// ErrBusInjoignable : bus injoignable pendant plus de N cycles consécutifs.
	ErrBusInjoignable = errors.New("coordclient: bus injoignable après N cycles consécutifs")
	// ErrConfig : configuration invalide (adresse, URL, rétention, chemins).
	ErrConfig = errors.New("coordclient: configuration invalide")
)

// ErreurRejet : échec certain, réponse serveur (jamais un transport).
// Code est l'un des 16 codes documentés v0.6 §6, ou la sentinelle
// REJET_NON_DOCUMENTE pour tout code inconnu (fail-closed).
type ErreurRejet struct {
	Code   string
	HTTP   int
	Detail string // ex. "jeton_indisponible" (relecture du jeton impossible)
	// JetonIndisponible : la relecture du jeton elle-même a échoué (fichier
	// absent, permissions) — distinct du 401 ; la boucle s'arrête
	// proprement (fail-closed).
	JetonIndisponible bool
}

func (e *ErreurRejet) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("rejet %s (HTTP %d) : %s", e.Code, e.HTTP, e.Detail)
	}
	return fmt.Sprintf("rejet %s (HTTP %d)", e.Code, e.HTTP)
}

// ErreurIncertaine : transport interrompu après envoi, sort inconnue.
// Expose l'id généré et le paquet sérialisé : le driver peut persister
// l'intention et rejouer via DeposerAvecID après un crash de process.
type ErreurIncertaine struct {
	ID     string
	Paquet []byte // paquet sérialisé, octets exacts du dépôt
}

func (e *ErreurIncertaine) Error() string {
	return fmt.Sprintf("dépôt incertain (transport interrompu après envoi), id=%s", e.ID)
}
