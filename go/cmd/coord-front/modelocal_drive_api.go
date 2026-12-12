// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-MODE-LOCAL-DRIVE-01 : points d'entrée Drive de /modelocal.
// scan : métadonnées seules (0 €, aucun contenu vers le navigateur).
// etude-drive : étude complète depuis le dossier Drive dédié, un seul
// appel moteur, réponse identique à /api/modelocal/etude.

package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (g *gateway) servirModeLocalDriveScan(w http.ResponseWriter, r *http.Request) {
	fichiers, total, errM := g.mlDriveScan()
	if errM != nil {
		repondreErreur(w, errM.Statut, errM.Code, errM.Motif)
		return
	}
	reponse := make([]map[string]any, 0, len(fichiers))
	for _, f := range fichiers {
		reponse = append(reponse, map[string]any{
			"nom": f.Nom, "type": f.Type, "octets": f.Octets, "lu": f.Lu,
		})
	}
	repondreJSON(w, http.StatusOK, map[string]any{
		"nb":       len(fichiers),
		"octets":   total,
		"fichiers": reponse,
	})
}

func (g *gateway) servirModeLocalEtudeDrive(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req struct {
		IdMoteur string `json:"id_moteur"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.IdMoteur) == "" {
		repondreErreur(w, http.StatusBadRequest, "MOTEUR_INACTIF", "id_moteur manquant")
		return
	}
	idMoteur := strings.TrimSpace(req.IdMoteur)
	regime := g.regimeMoteurs()
	conf, actif := regime.fournisseurs()[idMoteur]
	if !actif || !conf.pret() {
		repondreErreur(w, http.StatusServiceUnavailable, "MOTEUR_INACTIF",
			"moteur inactif ou inconnu : "+idMoteur)
		return
	}
	modele := modeleAffiche(regime, idMoteur)
	if strings.TrimSpace(modele) == "" {
		repondreErreur(w, http.StatusServiceUnavailable, "MOTEUR_INACTIF",
			"aucun modèle déclaré pour : "+idMoteur)
		return
	}
	drive, total, errM := g.mlDriveScan()
	if errM != nil {
		repondreErreur(w, errM.Statut, errM.Code, errM.Motif)
		return
	}
	if len(drive) == 0 {
		repondreErreur(w, http.StatusBadRequest, "ENTREE_VIDE", "dossier Drive vide ou aucun fichier autorisé")
		return
	}
	fichiers := make([]mlFichier, 0, len(drive))
	for _, f := range drive {
		if f.Lu {
			fichiers = append(fichiers, mlFichier{
				Nom: f.Nom, Type: "texte", Contenu: []byte(f.Texte), Empreinte: f.Empreinte,
			})
		} else {
			fichiers = append(fichiers, mlFichier{
				Nom: f.Nom, Type: f.Type, Contenu: nil, Empreinte: f.Empreinte,
			})
		}
	}
	demande, errP := mlAssemblePrompt(fichiers)
	if errP != nil {
		e := errP.(*mlErreur)
		repondreErreur(w, e.Statut, e.Code, e.Motif)
		return
	}
	p := &projetDemo{Niveau: "essentiel"}
	debut := time.Now()
	res, errM := g.appelFournisseur(p, idMoteur, modele, "redaction", mlSysteme, demande)
	if errM != nil {
		repondreErreur(w, errM.Statut, errM.Code, errM.Motif)
		return
	}
	empreintes := make([]string, 0, len(drive))
	for _, f := range drive {
		empreintes = append(empreintes, f.Nom+" "+f.Empreinte[:16])
	}
	// M-COORD-MODE-LOCAL-DRIVE-02 : dépôt du livrable en DOCX dans le
	// dossier de sortie partagé au compte de service. Fail-closed : si
	// le dépôt échoue, le livrable reste livré en téléchargement.
	var livrableDrive, driveErreur map[string]any
	if g.cfg.Drive.DossierSortie != "" {
		nomD := "ANALYSE-" + debut.Format("20060102-150405") + ".docx"
		docx := mlDocxDepuisTexte(res.Texte)
		jeton, errJ := g.mlDriveJeton()
		if errJ != nil {
			driveErreur = map[string]any{"code": errJ.Code, "motif": errJ.Motif}
		} else if id, errD := g.mlDriveDeposer(jeton, nomD, docx); errD != nil {
			driveErreur = map[string]any{"code": errD.Code, "motif": errD.Motif}
		} else {
			livrableDrive = map[string]any{"id": id, "nom": nomD}
		}
	}
	repondreJSON(w, http.StatusOK, map[string]any{
		"livrable_nom":            mlNomLivrable,
		"livrable_contenu_base64": base64.StdEncoding.EncodeToString([]byte(res.Texte)),
		"livrable_drive":          livrableDrive,
		"drive_erreur":            driveErreur,
		"trace": map[string]any{
			"moteur":            idMoteur,
			"modele":            modele,
			"jetons_entree":     res.JetonsEntree,
			"jetons_sortie":     res.JetonsSortie,
			"duree_ms":          time.Since(debut).Milliseconds(),
			"fichiers":          len(drive),
			"octets":            total,
			"empreintes_sha256": empreintes,
		},
	})
}
