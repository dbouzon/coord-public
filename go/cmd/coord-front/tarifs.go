// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// M-COORD-TARIFS-01 (SPEC-TARIFS-01 v0.2, PLAN_ACCEPTE tour 2) : prix
// des tokens INDICATIFS pour les sélecteurs d'IA du front. Hiérarchie
// de vérité :
//   - prix du compte : section "tarifs" de gateway.json ($/million
//     de jetons, relecture à chaud par mtime), optionnelle ;
//   - prix « marché » : grille publique models.dev/api.json
//     (gratuite, sans clé), AFFICHAGE SEULEMENT.
//
// Règles de la spec v0.2 implémentées ici :
//  1. le cache conserve la dernière grille valide ; aucun
//     remplacement par une valeur vide ;
//  2. un échec de fetch n'est JAMAIS remonté à l'utilisateur ;
//  3. l'échec est journalisé (TARIFS_SOURCE_INDISPONIBLE), aucune
//     autre action automatique ;
//  4. staleness borné : cache marché de plus de 7 jours = prix
//     marché retirés (etat_marche "perime"), prix compte conservés ;
//  5. cache vide (premier démarrage source indisponible) =
//     etat_marche "indisponible", aucune valeur en dur.
//
// Le rafraîchissement est ASYNCHRONE (TryLock + goroutine) :
// /api/tarifs est toujours servi depuis le cache, jamais bloqué par
// le réseau (R2 : réponse < 100 ms, source coupée = réponse servie).
// La voûte monétaire et les tarifs canoniques du moteur sont
// INCHANGÉS : cet affichage est purement indicatif.
package main

import (
	"encoding/json"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	tarifsTTLMarche        = time.Hour
	tarifsPeremptionMarche = 7 * 24 * time.Hour
	tarifsTimeoutMarche    = 5 * time.Second
	tarifsPlafondMarche    = int64(16 << 20) // 16 Mo (grille réelle models.dev ~6,7 Mo au 03/12/2026 ; spec v0.2 §3 disait 2 Mo, relevé après constat REEL)
)

// urlGrilleMarche : variable (et non const) pour pouvoir être
// remplacée par les tests unitaires (serveurs factices loopback).
// muURLMarche : les recettes rebranchent l'URL pendant qu'un
// rafraîchissement d'une autre passerelle tourne encore : verrou.
var muURLMarche sync.Mutex
var urlGrilleMarche = "https://models.dev/api.json"

// urlMarche : lecture thread-safe.
func urlMarche() string {
	muURLMarche.Lock()
	defer muURLMarche.Unlock()
	return urlGrilleMarche
}

// fixerURLMarche : écriture thread-safe (harnais).
func fixerURLMarche(u string) {
	muURLMarche.Lock()
	urlGrilleMarche = u
	muURLMarche.Unlock()
}

// tarifCompteConf : une fiche de la section "tarifs" de gateway.json.
// Entree/Sortie en dollars par million de jetons ; Modele = nom
// canonique du modèle dans la grille publique ; FournisseurMarche =
// clé fournisseur de la grille publique (vide = la clé de la fiche).
type tarifCompteConf struct {
	Modele            string   `json:"modele"`
	FournisseurMarche string   `json:"fournisseur_marche,omitempty"`
	Entree            *float64 `json:"entree,omitempty"`
	Sortie            *float64 `json:"sortie,omitempty"`
}

// entreeTarifJSON : une fiche de la réponse /api/tarifs. Cas « aucun
// tarif » explicite (spec v0.2) : disponible:false, prix null.
type entreeTarifJSON struct {
	EntreeMarche *float64 `json:"entree_marche"`
	SortieMarche *float64 `json:"sortie_marche"`
	EntreeCompte *float64 `json:"entree_compte"`
	SortieCompte *float64 `json:"sortie_compte"`
	Source       *string  `json:"source"`
	Disponible   bool     `json:"disponible"`
	// Pilote 04/12 : etat d activation reel du connecteur (memes
	// regles que la page /engine), reporte dans la liste des
	// connecteurs des pages tarifs, chat inter-IA et analyse de
	// document.
	Actif bool `json:"actif"`
}

type reponseTarifsJSON struct {
	MajMarche  *string                    `json:"maj_marche"`
	EtatMarche string                     `json:"etat_marche"`
	Tarifs     map[string]entreeTarifJSON `json:"tarifs"`
}

// pageTarifs : rendu serveur de la page des prix (M-COORD-TARIFS-02,
// pilote 04/12/2026 : écran intégré au site). Même logique que
// servirTarifs — compte prioritaire, grille marché, péremption 7 j —
// pour les visiteurs sans JavaScript et les crawlers. Tri pilote
// 03/12 : du MOINS CHER au plus CHER, indisponibles en fin.
func (g *gateway) pageTarifs() pageRendue {
	compte := tarifsAvecRepliIntegre(g.regimeTarifs())
	g.muTarifs.Lock()
	grille := g.grilleMarche
	maj := g.majMarche
	g.muTarifs.Unlock()
	perime := false
	if !maj.IsZero() && time.Since(maj) > tarifsPeremptionMarche {
		perime = true
	}

	type ligneTarif struct {
		cle    string
		entree *float64
		sortie *float64
		actif  bool
	}
	moteurs := g.regimeMoteurs().fournisseurs()
	lignes := make([]ligneTarif, 0, len(compte))
	for cle, c := range compte {
		l := ligneTarif{cle: cle}
		if fm, ok := moteurs[cle]; ok {
			l.actif = fm.Activer &&
				strings.TrimSpace(fm.CleAPI) != "" &&
				strings.TrimSpace(fm.CleAPI) != cleMoteurNonRenseignee
		}
		fournisseur := c.FournisseurMarche
		if fournisseur == "" {
			fournisseur = cle
		}
		if !perime && len(grille) > 0 {
			if modeles, ok := grille[fournisseur]; ok {
				if pr, ok := modeles[c.Modele]; ok {
					in, out := pr[0], pr[1]
					l.entree = &in
					l.sortie = &out
				}
			}
		}
		if c.Entree != nil {
			v := *c.Entree
			l.entree = &v
		}
		if c.Sortie != nil {
			v := *c.Sortie
			l.sortie = &v
		}
		lignes = append(lignes, l)
	}
	sort.SliceStable(lignes, func(i, j int) bool {
		li, lj := lignes[i], lignes[j]
		if (li.entree == nil) != (lj.entree == nil) {
			return li.entree != nil
		}
		if li.entree != nil && *li.entree != *lj.entree {
			return *li.entree < *lj.entree
		}
		if (li.sortie == nil) != (lj.sortie == nil) {
			return li.sortie != nil
		}
		if li.sortie != nil && *li.sortie != *lj.sortie {
			return *li.sortie < *lj.sortie
		}
		return li.cle < lj.cle
	})

	f := func(v *float64) string {
		if v == nil {
			return "&mdash;"
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	var b strings.Builder
	b.WriteString("<h1>Prix des tokens multi-LLM</h1>\n<p>Prix indicatifs par connecteur (Mistral, OpenAI, Gemini…), en dollars par million de tokens, du moins cher au plus cher.</p>\n")
	b.WriteString("<table class=\"tarifs\"><thead><tr><th>Logo</th><th>Connecteur</th><th>État</th><th>Entrée ($/M)</th><th>Sortie ($/M)</th></tr></thead><tbody>\n")
	for _, l := range lignes {
		// M-COORD-LOGOS-02 : logo mini du fournisseur, repli masque onerror.
		b.WriteString("<tr><td class=\"agent-logo\"><img src=\"/assets/logo-" + html.EscapeString(l.cle) + ".svg\" alt=\"\" class=\"agent-logo-img\" height=\"18\" width=\"18\" onerror=\"this.style.display='none'\"></td><td>" + html.EscapeString(l.cle) + "</td>")
		if l.actif {
			// Pilote 04/12 : badges rectangulaires, comme /engine.
			b.WriteString("<td><span class=\"agent-etat etat-actif\">actif</span></td>")
		} else {
			b.WriteString("<td><span class=\"agent-etat etat-inactif\">inactif</span></td>")
		}
		if l.entree == nil && l.sortie == nil {
			b.WriteString("<td colspan=\"2\">indisponible</td></tr>\n")
			continue
		}
		b.WriteString("<td>" + f(l.entree) + "</td><td>" + f(l.sortie) + "</td></tr>\n")
	}
	b.WriteString("</tbody></table>\n")
	pied := "Prix indicatifs, hors voûte monétaire."
	if !maj.IsZero() {
		pied += " Grille marché : " + maj.UTC().Format(time.RFC3339) + "."
	}
	b.WriteString("<p>" + html.EscapeString(pied) + "</p>\n")
	return pageRendue{
		titre:       "Prix des tokens multi-LLM — COORD by COORD",
		description: "Prix indicatifs des tokens multi-LLM par connecteur IA (Mistral, OpenAI, Gemini, Anthropic, DeepSeek et plus), en dollars par million de tokens, du moins cher au plus cher.",
		contenu:     b.String(),
	}
}

// tarifPtr : adresse d'un littéral float64 (evite les variables locales).
func tarifPtr(v float64) *float64 { return &v }

// tarifsIntegres : repli indicatif INTEGRE (M-COORD-AZURE-02) pour les
// moteurs absents de la section "tarifs" de gateway.json. La section
// "tarifs" du compte FAIT FOI et PRIME toujours sur ces valeurs ;
// le repli ne sert que si le pilote n'a rien declare pour la cle.
// Prix Azure AI Foundry Global Standard, $/million de jetons (pilote 06/12).
var tarifsIntegres = map[string]tarifCompteConf{
	"azure-4o":   {Modele: "gpt-4o", Entree: tarifPtr(2.50), Sortie: tarifPtr(10.00)},
	"azure-mini": {Modele: "gpt-4o-mini", Entree: tarifPtr(0.15), Sortie: tarifPtr(0.60)},
	"azure-41":   {Modele: "gpt-4.1", Entree: tarifPtr(2.00), Sortie: tarifPtr(8.00)},
}

// tarifsAvecRepliIntegre : copie du catalogue compte (jamais mute en
// place : g.tarifsCompte est partage) augmentee des tarifs integres
// pour les seules cles absentes. Compte prioritaire, repli additif.
func tarifsAvecRepliIntegre(compte map[string]tarifCompteConf) map[string]tarifCompteConf {
	manquants := 0
	for cle := range tarifsIntegres {
		if _, ok := compte[cle]; !ok {
			manquants++
		}
	}
	if manquants == 0 {
		return compte
	}
	m := make(map[string]tarifCompteConf, len(compte)+manquants)
	for k, v := range compte {
		m[k] = v
	}
	for cle, c := range tarifsIntegres {
		if _, ok := m[cle]; !ok {
			m[cle] = c
		}
	}
	return m
}

// regimeTarifs : section "tarifs" courante de gateway.json (relecture
// à chaud par mtime, un seul point de relecture, mtime dédié).
func (g *gateway) regimeTarifs() map[string]tarifCompteConf {
	g.muTarifs.Lock()
	defer g.muTarifs.Unlock()
	if g.cheminConfig == "" {
		return g.tarifsCompte
	}
	fi, err := os.Stat(g.cheminConfig)
	if err != nil || !fi.ModTime().After(g.mtimeTarifs) {
		return g.tarifsCompte
	}
	raw, err := os.ReadFile(g.cheminConfig)
	if err != nil {
		log.Printf("TARIFS_CONFIG_ILLISIBLE: %v", err)
		return g.tarifsCompte
	}
	var partiel struct {
		Tarifs map[string]tarifCompteConf `json:"tarifs"`
	}
	if err := json.Unmarshal(raw, &partiel); err != nil {
		log.Printf("TARIFS_CONFIG_INVALIDE: %v", err)
		return g.tarifsCompte
	}
	g.tarifsCompte = partiel.Tarifs
	if g.tarifsCompte == nil {
		g.tarifsCompte = map[string]tarifCompteConf{}
	}
	g.mtimeTarifs = fi.ModTime()
	return g.tarifsCompte
}

// declencherMarche : lance UN rafraîchissement asynchrone si le TTL
// (1 h) est expiré. Jamais bloquant pour la requête.
func (g *gateway) declencherMarche() {
	g.muTarifs.Lock()
	expire := !g.enRafraichissement && time.Since(g.majMarche) >= tarifsTTLMarche
	if expire {
		g.enRafraichissement = true
	}
	g.muTarifs.Unlock()
	if expire {
		go g.chargerMarche()
	}
}

// chargerMarche : UNE tentative (timeout 5 s, plafond 2 Mo, pas de
// retry bouclant). Échec = cache précédent conservé (règles 1-3).
func (g *gateway) chargerMarche() {
	defer func() {
		g.muTarifs.Lock()
		g.enRafraichissement = false
		g.muTarifs.Unlock()
	}()
	grille, err := telechargerMarche()
	g.muTarifs.Lock()
	defer g.muTarifs.Unlock()
	if err != nil {
		g.journaliserEchecMarche()
		return
	}
	g.grilleMarche = grille
	g.majMarche = time.Now()
}

func (g *gateway) journaliserEchecMarche() {
	depuis := "jamais"
	if !g.majMarche.IsZero() {
		depuis = fmt.Sprintf("dernier succès il y a %s", time.Since(g.majMarche).Round(time.Second))
	}
	log.Printf("TARIFS_SOURCE_INDISPONIBLE: %s (%s)", urlMarche(), depuis)
}

// telechargerMarche : GET unique + décodage minimal
// {fournisseur:{models:{id:{cost:{input,output}}}}}.
func telechargerMarche() (map[string]map[string][2]float64, error) {
	client := &http.Client{Timeout: tarifsTimeoutMarche}
	rep, err := client.Get(urlMarche())
	if err != nil {
		return nil, err
	}
	defer rep.Body.Close()
	if rep.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("statut %d", rep.StatusCode)
	}
	corps, err := io.ReadAll(io.LimitReader(rep.Body, tarifsPlafondMarche+1))
	if err != nil {
		return nil, err
	}
	if int64(len(corps)) > tarifsPlafondMarche {
		return nil, fmt.Errorf("réponse hors plafond (%d octets)", len(corps))
	}
	var grille map[string]struct {
		Models map[string]struct {
			Cost *struct {
				Input  *float64 `json:"input"`
				Output *float64 `json:"output"`
			} `json:"cost"`
		} `json:"models"`
	}
	if err := json.Unmarshal(corps, &grille); err != nil {
		return nil, err
	}
	prix := map[string]map[string][2]float64{}
	for fournisseur, f := range grille {
		for modele, m := range f.Models {
			if m.Cost == nil || m.Cost.Input == nil || m.Cost.Output == nil {
				continue
			}
			if prix[fournisseur] == nil {
				prix[fournisseur] = map[string][2]float64{}
			}
			prix[fournisseur][modele] = [2]float64{*m.Cost.Input, *m.Cost.Output}
		}
	}
	if len(prix) == 0 {
		return nil, fmt.Errorf("grille vide")
	}
	return prix, nil
}

// servirTarifs : GET /api/tarifs. Toujours servie depuis le cache,
// jamais bloquée par le réseau. Péremption (> 7 j) = prix marché
// retirés, prix compte conservés (règle 4).
func (g *gateway) servirTarifs(w http.ResponseWriter, r *http.Request) {
	g.declencherMarche()
	compte := tarifsAvecRepliIntegre(g.regimeTarifs())
	// Pilote 04/12 : etat d activation des connecteurs, memes
	// regles que la page /engine (cle reelle presente).
	moteurs := g.regimeMoteurs().fournisseurs()

	g.muTarifs.Lock()
	grille := g.grilleMarche
	maj := g.majMarche
	g.muTarifs.Unlock()

	perime := false
	etat := "indisponible"
	if !maj.IsZero() {
		if time.Since(maj) > tarifsPeremptionMarche {
			etat = "perime"
			perime = true
		} else {
			etat = "ok"
		}
	}

	rep := reponseTarifsJSON{EtatMarche: etat, Tarifs: map[string]entreeTarifJSON{}}
	if !maj.IsZero() {
		s := maj.UTC().Format(time.RFC3339)
		rep.MajMarche = &s
	}

	cles := make([]string, 0, len(compte))
	for cle := range compte {
		cles = append(cles, cle)
	}
	sort.Strings(cles)
	for _, cle := range cles {
		c := compte[cle]
		e := entreeTarifJSON{}
		if fm, ok := moteurs[cle]; ok {
			e.Actif = fm.Activer &&
				strings.TrimSpace(fm.CleAPI) != "" &&
				strings.TrimSpace(fm.CleAPI) != cleMoteurNonRenseignee
		}
		if c.Entree != nil {
			v := *c.Entree
			e.EntreeCompte = &v
		}
		if c.Sortie != nil {
			v := *c.Sortie
			e.SortieCompte = &v
		}
		if !perime && len(grille) > 0 {
			fournisseur := c.FournisseurMarche
			if fournisseur == "" {
				fournisseur = cle
			}
			if modeles, ok := grille[fournisseur]; ok {
				if p, ok := modeles[c.Modele]; ok {
					in := p[0]
					out := p[1]
					e.EntreeMarche = &in
					e.SortieMarche = &out
				}
			}
		}
		comptePresent := e.EntreeCompte != nil || e.SortieCompte != nil
		marchePresent := e.EntreeMarche != nil || e.SortieMarche != nil
		var source *string
		switch {
		case comptePresent && marchePresent:
			s := "mixte"
			source = &s
		case comptePresent:
			s := "compte"
			source = &s
		case marchePresent:
			s := "marche"
			source = &s
		}
		e.Source = source
		e.Disponible = comptePresent || marchePresent
		rep.Tarifs[cle] = e
	}
	repondreJSON(w, http.StatusOK, rep)
}
