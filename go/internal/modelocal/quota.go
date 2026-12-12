// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CadrageOptions porte les quotas et la liste de types autorisés,
// validés au cadrage (spec §7) : au-delà, mission refusée AVANT lecture.
type CadrageOptions struct {
	// TailleMaxParFichier : quota par fichier, en octets. 0 = refus de
	// tout fichier (fail-closed : cadrer sans quota armé est une erreur).
	TailleMaxParFichier int64
	// TailleMaxMission : quota cumulé des fichiers cadrés, en octets.
	TailleMaxMission int64
	// ExtensionsAutorisees : liste blanche en minuscules, sans point
	// (ex. "md", "pdf", "docx"). Vide = refus de tout fichier
	// (fail-closed). Les exécutables sont refusés par construction :
	// ils ne figurent jamais dans une liste saine, et toute extension
	// d'exécutable connue est refusée même si mal listée.
	ExtensionsAutorisees []string
}

// Extensions exécutables refusées quelle que soit la liste (spec §7) :
// le refus est structurel, pas configurationnel.
var extensionsExecutables = map[string]bool{
	"exe": true, "msi": true, "bat": true, "cmd": true, "com": true,
	"sh": true, "bash": true, "ps1": true, "psm1": true, "vbs": true,
	"js": true, "jar": true, "app": true, "deb": true, "rpm": true,
	"apk": true, "so": true, "dll": true, "dylib": true, "scr": true,
	"hta": true, "wsf": true, "lnk": true, "desktop": true,
}

// Erreurs de cadrage (fail-closed, refus AVANT lecture, spec §7).
var (
	ErrCadrageNonArme     = errCadrage("cadrage non arme : quota ou liste de types manquant (fail-closed)")
	ErrQuotaFichier       = errCadrage("taille de fichier au-dela du quota")
	ErrQuotaMission       = errCadrage("taille cumulee de la mission au-dela du quota")
	ErrTypeNonAutorise    = errCadrage("type de fichier non autorise au cadrage")
	ErrExecutableRefuse   = errCadrage("executable refuse (spec section 7)")
	ErrArchiveNonEligible = errCadrage("archive refusee : la taille decompressree ne peut etre garantie au cadrage")
)

type errCadrage string

func (e errCadrage) Error() string { return "modelocal: " + string(e) }

// Archives : sans extraction, la taille décompressée ne peut être
// contrôlée au cadrage ; elles ne sont donc jamais éligibles par défaut
// (protection zip-bomb structurelle, §7 v0.4). Le pilot peut lever
// l'interdit uniquement en acceptant explicitement un type d'archive
// via ExtensionsAutorisees, la responsabilité du contrôle lui revenant.
var archives = map[string]bool{"zip": true, "gz": true, "bz2": true, "xz": true, "7z": true, "rar": true, "tar": true}

// validerCadrage vérifie les options elles-mêmes : un cadrage sans
// quota ni liste armée est refusé (fail-closed, jamais de mission
// silencieusement illimitée).
func (o *CadrageOptions) valider() error {
	if o.TailleMaxParFichier <= 0 || o.TailleMaxMission <= 0 || len(o.ExtensionsAutorisees) == 0 {
		return ErrCadrageNonArme
	}
	return nil
}

// verifierFichier applique les quotas et types à un fichier donné,
// AVANT toute lecture de son contenu (spec §7 : au-delà, mission
// refusée avant lecture).
func (o *CadrageOptions) verifierFichier(nom string, taille int64) error {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(nom), "."))
	if ext == "" {
		return ErrTypeNonAutorise
	}
	if extensionsExecutables[ext] {
		return ErrExecutableRefuse
	}
	if archives[ext] {
		return ErrArchiveNonEligible
	}
	autorise := false
	for _, e := range o.ExtensionsAutorisees {
		if e == ext {
			autorise = true
			break
		}
	}
	if !autorise {
		return ErrTypeNonAutorise
	}
	if taille > o.TailleMaxParFichier {
		return fmt.Errorf("%w : %d octets (max %d)", ErrQuotaFichier, taille, o.TailleMaxParFichier)
	}
	return nil
}

// CadreAvecOptions épingle les empreintes des fichiers déclarés et
// applique quotas et types AVANT lecture : tout dépassement refuse la
// mission (fail-closed), sans qu'aucun contenu n'ait été chargé ni
// transmis (spec §7).
func (c *LocalConnector) CadreAvecOptions(noms []string, opts CadrageOptions) error {
	if err := opts.valider(); err != nil {
		return err
	}
	var total int64
	for _, nom := range noms {
		if _, err := cheminNet(nom); err != nil {
			return err
		}
		p, err := verrouAscendant(c.racine, joinEntree(nom))
		if err != nil {
			return err
		}
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		if err := opts.verifierFichier(nom, fi.Size()); err != nil {
			c.journaliser("cadrage_refuse", map[string]string{"nom": empreinteNom(nom), "taille": itoa(int(fi.Size()))})
			return err
		}
		total += fi.Size()
	}
	if total > opts.TailleMaxMission {
		return fmt.Errorf("%w : %d octets cumules (max %d)", ErrQuotaMission, total, opts.TailleMaxMission)
	}
	return c.Cadre(noms)
}

func joinEntree(nom string) string { return DirEntree + "/" + nom }
