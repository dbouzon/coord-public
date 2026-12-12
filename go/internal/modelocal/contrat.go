// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package modelocal

// StorageConnector est le contrat unique de stockage de COORD (spec §8) :
// le Mode Local en est l'implémentation de référence (LocalConnector) ;
// les connecteurs cloud futurs s'y conforment sans toucher au moteur de
// mission. Le même parcours de mission doit fonctionner avec tout
// connecteur satisfaisant ce contrat, vérifié en recette par le
// connecteur factice (critère §13-12 v0.4).
//
//   - List : liste le contenu d'un dossier de mission (01-ENTREE ou
//     02-SORTIE) ;
//   - Read : charge un fichier d'entrée en mémoire en un seul passage,
//     empreinte anti-TOCTOU vérifiée (spec §3 v0.4) ;
//   - Write : écrit un livrable atomiquement, uniquement via une
//     OutputRef typée (spec §8 v0.4) ;
//   - DeleteTemp : supprime un temporaire référencé, jamais 01-ENTREE,
//     jamais les traces (spec §8 v0.4) ;
//   - Close : libère les buffers maîtrisés en fin de mission (spec §7
//     v0.4) ;
//   - Cadre : épingle les empreintes des fichiers déclarés au cadrage.
type StorageConnector interface {
	List(dossier string) ([]string, error)
	Read(nom string) ([]byte, error)
	Write(ref OutputRef, contenu []byte) error
	DeleteTemp(ref TempRef) error
	Cadre(noms []string) error
	Close()
}

var _ StorageConnector = (*LocalConnector)(nil)
