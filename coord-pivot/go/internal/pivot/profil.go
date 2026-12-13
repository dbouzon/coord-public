// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strings"
)

// ProfilConfiance : fichier declaratif (spec v0.5 §4), mode 0600, hors depot.
// Le model est IMPOSE par le profil (jamais par la requete) ; le champ de
// plafond de sortie est un mapping ferme lie au model.
type ProfilConfiance struct {
	ID               string `json:"id"`
	Profil           string `json:"profil"`
	Model            string `json:"model"`
	ChampBorneSortie string `json:"champ_borne_sortie"` // max_tokens | max_completion_tokens
	Endpoint         string `json:"endpoint"`
	Methode          string `json:"methode"`
	Auth             struct {
		Type      string `json:"type"`
		CheminCle string `json:"chemin_cle"`
	} `json:"auth"`
	ChampsFixes map[string]json.RawMessage `json:"champs_fixes,omitempty"`
	Budget      struct {
		Facturable        bool   `json:"facturable"`
		TarifEntreeMicroC int64  `json:"tarif_entree_micro_c"` // micro-centimes EUR par token
		TarifSortieMicroC int64  `json:"tarif_sortie_micro_c"`
		BornesTokens      [2]int `json:"bornes_tokens"`
	} `json:"budget"`
	HotesAutorises         []string `json:"hotes_autorises"`
	PortAutorise           int      `json:"port_autorise"`
	BorneRequeteOctets     int64    `json:"borne_requete_octets"`
	BorneReponseOctets     int64    `json:"borne_reponse_octets"`
	TimeoutMs              int      `json:"timeout_ms"`
	RapprochementMaxHeures int      `json:"rapprochement_max_heures"`
	// FluxSSE (P2, spec v0.5 §6) : habilite l'appel en flux SSE texte seul.
	// Faux par defaut : un profil non habilite ne peut jamais appeler PFlux.
	FluxSSE bool `json:"flux_sse,omitempty"`
}

// ChargerProfil : charge et valide ; permissions autres que 0600 -> erreur.
func ChargerProfil(chemin string) (*ProfilConfiance, error) {
	info, err := os.Stat(chemin)
	if err != nil {
		return nil, fmt.Errorf("profil illisible: %w", err)
	}
	if info.Mode().Perm() != 0o600 {
		return nil, fmt.Errorf("profil permissions %o != 0600", info.Mode().Perm())
	}
	corps, err := os.ReadFile(chemin)
	if err != nil {
		return nil, err
	}
	var p ProfilConfiance
	dec := json.NewDecoder(bytes.NewReader(corps))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return nil, fmt.Errorf("profil non conforme: %w", err)
	}
	if err := p.Valider(); err != nil {
		return nil, err
	}
	return &p, nil
}

// Valider : toutes les regles spec v0.5 §4, fail-closed.
func (p *ProfilConfiance) Valider() error {
	if p.ID == "" {
		return fmt.Errorf("id vide")
	}
	if p.Profil != "openai-chat-v1" {
		return fmt.Errorf("profil inconnu: %s", p.Profil)
	}
	if p.Model == "" {
		return fmt.Errorf("model vide : impose par le profil")
	}
	if p.ChampBorneSortie != "max_tokens" && p.ChampBorneSortie != "max_completion_tokens" {
		return fmt.Errorf("champ_borne_sortie invalide: %s", p.ChampBorneSortie)
	}
	u, err := url.Parse(p.Endpoint)
	if err != nil || u.Host == "" || u.Path == "" {
		return fmt.Errorf("endpoint invalide")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || u.RawFragment != "" {
		return fmt.Errorf("endpoint avec query/userinfo/fragment interdit")
	}
	if u.Scheme != "https" && !estLocal(u.Host) {
		return fmt.Errorf("endpoint non https et non local")
	}
	autorise := false
	for _, h := range p.HotesAutorises {
		if h == u.Hostname() {
			autorise = true
		}
	}
	if !autorise {
		return fmt.Errorf("hote non autorise: %s", u.Hostname())
	}
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}
	if p.PortAutorise == 0 || fmt.Sprint(p.PortAutorise) != port {
		return fmt.Errorf("port non autorise: %s", port)
	}
	if p.Methode != "POST" {
		return fmt.Errorf("methode non supportee: %s", p.Methode)
	}
	if p.TimeoutMs <= 0 || p.BorneRequeteOctets <= 0 || p.BorneReponseOctets <= 0 {
		return fmt.Errorf("timeout ou bornes invalides")
	}
	if p.RapprochementMaxHeures <= 0 {
		return fmt.Errorf("rapprochement_max_heures invalide")
	}
	if p.Budget.Facturable && (p.Budget.BornesTokens[0] <= 0 || p.Budget.BornesTokens[1] <= 0) {
		return fmt.Errorf("bornes budget invalides")
	}
	return nil
}

func estLocal(hote string) bool {
	h := strings.TrimSuffix(hote, ":80")
	h = strings.TrimSuffix(h, ":443")
	h = strings.TrimSuffix(h, ":8080")
	return h == "127.0.0.1" || h == "localhost" || h == "::1" || strings.HasPrefix(h, "127.0.0.1:")
}
