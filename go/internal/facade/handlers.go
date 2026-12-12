// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package facade

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// lireReponse : GET /demandes/{request_id}/reponse (§3.2).
func (f *Facade) lireReponse(w http.ResponseWriter, r *http.Request) {
	f.lire(w, r, true)
}

// lireEtat : GET /demandes/{request_id}/etat (§3.3).
func (f *Facade) lireEtat(w http.ResponseWriter, r *http.Request) {
	f.lire(w, r, false)
}

// lire : factorise les deux lectures (mêmes codes d'erreur).
func (f *Facade) lire(w http.ResponseWriter, r *http.Request, avecReponse bool) {
	identite, ok := f.authentifier(r)
	if !ok {
		f.ecrireErreur(w, 401, CodeJetonInvalide, "jeton Bearer de facade requis (fail closed)")
		return
	}
	requestID := strings.TrimSpace(r.PathValue("id"))
	d, trouve, autre := f.lireDemande(requestID, identite)
	if !trouve {
		if autre {
			f.ecrireErreur(w, 409, CodeJetonInvalide, "conflit d'identité")
			return
		}
		f.ecrireErreur(w, 404, CodeCorpsInvalide, "identifiant inconnu pour cette identité appelante")
		return
	}
	// Expiration : la facade refuse tout traitement après échéance (§4).
	if d.etat == EtatRecue || d.etat == EtatDeposeeBus || d.etat == EtatEnTraitement {
		if time.Now().Unix() > d.expireAt {
			f.expirer(requestID)
			d.etat = EtatExpiree
		}
	}
	switch d.etat {
	case EtatRecue, EtatDeposeeBus, EtatEnTraitement:
		w.WriteHeader(http.StatusAccepted) // en cours, pas de contenu
		return
	case EtatExpiree:
		f.ecrireErreur(w, 410, CodeCorpsInvalide, "demande expirée")
		return
	case EtatEchec:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]any{
			"request_id": requestID,
			"etat":       EtatEchec,
			"code_echec": d.codeEchec,
		})
		return
	case EtatTerminee:
		if !avecReponse {
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(map[string]string{"etat": EtatTerminee})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(d.reponse))
		return
	default:
		f.ecrireErreur(w, 500, CodeBusIndisponible, "état interne inconnu")
	}
}
