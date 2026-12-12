// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"errors"

	"coordengine/internal/budget"
)

// Etats d'une mission Mode Local. Toute transition est journalisée ;
// ECHEC_PLAFOND est terminal : après un refus monétaire, aucun appel IA
// n'est émis et aucun livrable final n'est produit (spec §13-11 v0.4).
type EtatMission string

const (
	EtatCreee         EtatMission = "CREEEE"
	EtatCadree        EtatMission = "CADREE"
	EtatEnCours       EtatMission = "EN_COURS"
	EtatEchecPlafond  EtatMission = "ECHEC_PLAFOND"
	EtatTerminee      EtatMission = "TERMINEE"
)

// Erreurs du parcours de mission (fail-closed).
var (
	ErrMissionEchecPlafond = errors.New("modelocal: mission en echec de plafond : aucun appel ni livrable possible (fail-closed)")
	ErrMissionNonCadree   = errors.New("modelocal: mission non cadree : aucune lecture ni ecriture possible (fail-closed)")
)

// MissionLocale raccorde le Mode Local à la voûte monétaire de COORD
// (package budget, spec §10) : chaque appel IA est vérifié AVANT
// l'appel (plafond d'appels et de jetons) et réservé en centimes
// AVANT toute tentative potentiellement facturable. La réservation
// n'est jamais libérée : l'incertitude est payée (fail-closed,
// M-COORD-PILOT-03). Si le coût estimé/réservé dépasse le plafond de
// la mission : aucun appel IA n'est émis, aucun livrable n'est écrit,
// la mission passe à ECHEC_PLAFOND et le coût déjà engagé reste
// journalisé (spec §13-11 v0.4).
type MissionLocale struct {
	connector StorageConnector
	b         *budget.Budget
	etat      EtatMission
}

// NouvelleMissionLocale arme une mission Mode Local avec sa voûte
// monétaire. Le budget est créé avec des plafonds FIXES fournis par le
// pilote ; plafonds non armés (centimes <= 0) = aucun appel réel
// possible, fail-closed par le package budget lui-même.
func NouvelleMissionLocale(c StorageConnector, plafonds budget.Plafonds) *MissionLocale {
	return &MissionLocale{connector: c, b: budget.Nouveau(plafonds), etat: EtatCreee}
}

// Etat expose l'état courant de la mission.
func (m *MissionLocale) Etat() EtatMission { return m.etat }

// Cadrer épingle les empreintes au manifeste et arme les quotas et
// types (spec §7) : la mission passe à CADREE, ou échoue avant lecture.
func (m *MissionLocale) Cadrer(noms []string, opts CadrageOptions) error {
	if m.etat == EtatEchecPlafond {
		return ErrMissionEchecPlafond
	}
	lc, ok := m.connector.(interface {
		CadreAvecOptions(noms []string, opts CadrageOptions) error
	})
	if !ok {
		return ErrCadrageNonArme
	}
	if err := lc.CadreAvecOptions(noms, opts); err != nil {
		return err
	}
	m.etat = EtatCadree
	return nil
}

// Lire charge un fichier d'entrée vérifié (anti-TOCTOU). Refusé si la
// mission n'est pas cadrée : rien n'est lu avant cadrage (fail-closed).
func (m *MissionLocale) Lire(nom string) ([]byte, error) {
	if m.etat == EtatCreee {
		return nil, ErrMissionNonCadree
	}
	if m.etat == EtatEchecPlafond {
		return nil, ErrMissionEchecPlafond
	}
	return m.connector.Read(nom)
}

// AutoriserAppelIA applique la voûte monétaire AVANT l'appel réseau
// (spec §10) : vérification des plafonds d'appels/jetons, puis
// réservation monétaire durable en centimes. Tout refus passe la
// mission en ECHEC_PLAFOND, état terminal (spec §13-11).
func (m *MissionLocale) AutoriserAppelIA(adaptateur string, jetonsEstimes, centimesEstimes int) error {
	if m.etat == EtatEchecPlafond {
		return ErrMissionEchecPlafond
	}
	if ok, motif := m.b.VerifierAvantAppel(adaptateur, jetonsEstimes); !ok {
		m.etat = EtatEchecPlafond
		return errors.New(motif)
	}
	if centimesEstimes > 0 {
		if ok, motif := m.b.ReserverCentimes(adaptateur, centimesEstimes); !ok {
			m.etat = EtatEchecPlafond
			return errors.New(motif)
		}
	}
	if m.etat == EtatCadree {
		m.etat = EtatEnCours
	}
	return nil
}

// Consommer journalise l'appel réellement effectué (après l'appel,
// jamais avant la vérification).
func (m *MissionLocale) Consommer(adaptateur string, jetons int) {
	m.b.Consommer(adaptateur, jetons)
}

// EcrireLivrable écrit un livrable atomiquement dans 02-SORTIE.
// Fail-closed sur ECHEC_PLAFOND : aucun livrable n'est produit après un
// refus monétaire (spec §13-11), et le coût engagé reste journalisé.
func (m *MissionLocale) EcrireLivrable(nom string, contenu []byte) error {
	if m.etat == EtatEchecPlafond {
		return ErrMissionEchecPlafond
	}
	if m.etat != EtatEnCours {
		return ErrMissionNonCadree
	}
	ref, err := m.connector.(interface {
		NewOutputRef(nom string) (OutputRef, error)
	}).NewOutputRef(nom)
	if err != nil {
		return err
	}
	return m.connector.Write(ref, contenu)
}

// Terminer clôt la mission côté stockage (nettoyage des buffers
// maîtrisés, spec §7 v0.4) ; le client garde 01-ENTREE et 02-SORTIE.
func (m *MissionLocale) Terminer() {
	m.connector.Close()
	if m.etat != EtatEchecPlafond {
		m.etat = EtatTerminee
	}
}
