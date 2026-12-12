// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package coordclient

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"coordengine/internal/coordlang"
)

// Adresses réservées : le SDK refuse d'émettre depuis elles (§6, défense
// en profondeur ; la tour refuserait de toute façon).
var adressesInterdites = map[string]bool{
	"pilote@coord":          true,
	"coordinatrice@systeme": true,
}

// ConfigAnnuaire : couche annuaire live v0.7 §5.7, active par défaut.
type ConfigAnnuaire struct {
	Desactive       bool          // false = active (défaut, décision pilote)
	Heartbeat       time.Duration // défaut 30 s ; 0 = défaut
	ParticipantType string        // défaut "application"
	Capabilities    []string      // défaut : aucune
}

// ConfigBusDistant : contournement loopback, trois conditions ET (§6).
type ConfigBusDistant struct {
	Autorise bool   // (1) bus_distant_autorise: true dans le fichier de config
	Decision string // (3) chemin du fichier de décision pilote séparé 0600
}

// Config : configuration du client (validée en bloc, fail-closed).
type Config struct {
	Adresse string // role@process, source unique de depart
	BusURL  string // loopback en v1 sauf mode distant §6
	Journal string // chemin du journal JSONL, FS local POSIX uniquement

	Jeton     FournisseurJeton // défaut : JetonEnvironnement{"COORD_JETON"}
	Horloge   Horloge          // défaut : horloge système
	Aleatoire Aleatoire        // défaut : source système
	Transport Transport        // optionnel : serveur factice injecté (recette 16)

	IntervalPolling     time.Duration // défaut 1 s (après 204)
	CyclesBusMax        int           // défaut 10 cycles consécutifs avant arrêt
	BackoffInitial      time.Duration // défaut 1 s
	BackoffPlafond      time.Duration // défaut 60 s
	JitterFraction      float64       // défaut 0.20 (±20 %)
	RetentesIncertaines int           // défaut 3 (§5, même appel)

	RetentionJournal time.Duration // défaut 24 h ; validation : >= 2×requeueDelay
	PlafondJournal   int           // défaut 10 000 entrées

	CoutJetonsDefaut   int // estimation conservatrice si le driver omet (-1)
	MaxJetonsProcessus int // 0 = pas de plafond

	Annuaire   ConfigAnnuaire
	BusDistant ConfigBusDistant
}

// Défauts (§5, §8 recette 16).
const (
	defautIntervalPolling     = 1 * time.Second
	defautCyclesBusMax        = 10
	defautBackoffInitial      = 1 * time.Second
	defautBackoffPlafond      = 60 * time.Second
	defautJitter              = 0.20
	defautRetentesIncertaines = 3
	defautRetentionJournal    = 24 * time.Hour
	defautPlafondJournal      = 10000
	defautHeartbeat           = 30 * time.Second
	defautParticipantType     = "application"
	defautCoutJetons          = 1000
)

// normaliser : valeurs par défaut + validation locale (tout refus est
// sans appel réseau, fail-closed). Retourne la config effective.
func (c *Config) normaliser() error {
	if strings.TrimSpace(c.Adresse) == "" {
		return fmt.Errorf("%w : adresse vide", ErrConfig)
	}
	if !coordlang.ValiderForme(c.Adresse) {
		return fmt.Errorf("%w : adresse %q non conforme role@process", ErrConfig, c.Adresse)
	}
	if adressesInterdites[c.Adresse] {
		return fmt.Errorf("%w : %s : %w", ErrConfig, c.Adresse, ErrAdresseInterdite)
	}
	if strings.TrimSpace(c.BusURL) == "" {
		return fmt.Errorf("%w : URL du bus vide", ErrConfig)
	}
	if _, err := url.Parse(c.BusURL); err != nil {
		return fmt.Errorf("%w : URL du bus invalide : %v", ErrConfig, err)
	}
	if strings.TrimSpace(c.Journal) == "" {
		return fmt.Errorf("%w : chemin du journal vide", ErrConfig)
	}
	if strings.Contains(c.Journal, "://") || strings.HasPrefix(c.Journal, "//") {
		return fmt.Errorf("%w : chemin de journal réseau manifeste (flock non garanti)", ErrConfig)
	}
	if c.Jeton == nil {
		c.Jeton = JetonEnvironnement{Variable: "COORD_JETON"}
	}
	if c.Horloge == nil {
		c.Horloge = horlogeSysteme{}
	}
	if c.Aleatoire == nil {
		c.Aleatoire = aleatoireSysteme{}
	}
	if c.IntervalPolling <= 0 {
		c.IntervalPolling = defautIntervalPolling
	}
	if c.CyclesBusMax <= 0 {
		c.CyclesBusMax = defautCyclesBusMax
	}
	if c.BackoffInitial <= 0 {
		c.BackoffInitial = defautBackoffInitial
	}
	if c.BackoffPlafond <= 0 {
		c.BackoffPlafond = defautBackoffPlafond
	}
	if c.JitterFraction <= 0 || c.JitterFraction > 0.5 {
		c.JitterFraction = defautJitter
	}
	if c.RetentesIncertaines <= 0 {
		c.RetentesIncertaines = defautRetentesIncertaines
	}
	if c.RetentionJournal <= 0 {
		c.RetentionJournal = defautRetentionJournal
	}
	if c.PlafondJournal <= 0 {
		c.PlafondJournal = defautPlafondJournal
	}
	if c.CoutJetonsDefaut <= 0 {
		c.CoutJetonsDefaut = defautCoutJetons
	}
	if c.Annuaire.Heartbeat <= 0 {
		c.Annuaire.Heartbeat = defautHeartbeat
	}
	if strings.TrimSpace(c.Annuaire.ParticipantType) == "" {
		c.Annuaire.ParticipantType = defautParticipantType
	}
	return nil
}

// errConfigBoucle : garde utilitaire pour la validation croisée.
var errConfigBoucle = errors.New("coordclient: incohérence de configuration")
