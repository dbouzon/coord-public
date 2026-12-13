// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
)

// ProfilConfiance : fichier de confiance declaratif (spec v0.3 §4), mode 0600,
// hors depot. Aucun secret : seulement le chemin du fichier de cle.
type ProfilConfiance struct {
	ID       string `json:"id"`
	Profil   string `json:"profil"`
	Endpoint string `json:"endpoint"`
	Methode  string `json:"methode"`
	Auth     struct {
		Type      string `json:"type"`
		CheminCle string `json:"chemin_cle"`
	} `json:"auth"`
	ChampsFixes map[string]json.RawMessage `json:"champs_fixes,omitempty"`
	Budget      struct {
		Facturable        bool   `json:"facturable"`
		TarifEntreeMicroC int64  `json:"tarif_entree_micro_c"` // micro-centimes par token
		TarifSortieMicroC int64  `json:"tarif_sortie_micro_c"`
		BornesTokens      [2]int `json:"bornes_tokens"` // [entree max, sortie max]
	} `json:"budget"`
	HotesAutorises []string `json:"hotes_autorises"`
	BorneOctets    int64    `json:"borne_octets"`
	TimeoutMs      int      `json:"timeout_ms"`
}

// ChargerProfil : charge et valide un fichier de confiance. Permissions autres
// que 0600 -> erreur (fail-closed) ; le secret n'est jamais dans ce fichier.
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

// Valider : toutes les regles de securite de la spec §4, fail-closed.
func (p *ProfilConfiance) Valider() error {
	if p.ID == "" {
		return fmt.Errorf("id vide")
	}
	if p.Profil != "openai-chat-v1" {
		return fmt.Errorf("profil inconnu: %s", p.Profil)
	}
	u, err := url.Parse(p.Endpoint)
	if err != nil || u.Host == "" {
		return fmt.Errorf("endpoint invalide")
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
	if p.Methode != "POST" {
		return fmt.Errorf("methode non supportee: %s", p.Methode)
	}
	if p.TimeoutMs <= 0 || p.BorneOctets <= 0 {
		return fmt.Errorf("timeout ou borne invalide")
	}
	if p.Budget.Facturable && (p.Budget.BornesTokens[0] <= 0 || p.Budget.BornesTokens[1] <= 0) {
		return fmt.Errorf("bornes budget invalides")
	}
	return nil
}

func estLocal(hote string) bool {
	return hote == "127.0.0.1" || hote == "localhost" || hote == "::1"
}

[exit 0]