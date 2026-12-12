// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Moteur factice DÉMO (plan v2 §1.1) : mêmes états, mêmes codes d'erreur,
// mêmes formes JSON que le moteur réel (internal/maieutique), pour
// dérouler le parcours complet sans backend ni appel externe, 0 €.
// Le directeur factice suit un script déterministe : QUESTION, puis
// CLARIFICATION, puis PROPOSITION_ORDRE.
//
// Ce moteur vit dans le gateway : le paquet internal/maieutique reste
// INTACT (D1). Toute évolution du moteur réel se reflétera ici par une
// micro-mission dédiée.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"coordengine/internal/clients"
)

const (
	etatIntention     = "INTENTION"
	etatDialogue      = "DIALOGUE"
	etatOrdrePropose  = "ORDRE_PROPOSE"
	etatOrdreQualifie = "ORDRE_QUALIFIE"
	etatValide        = "VALIDE"
	etatPublie        = "PUBLIE"
	etatTransmis      = "TRANSMIS"
	etatAbandonne     = "ABANDONNE"
)

type projetDemo struct {
	ID               string          `json:"id"`
	Etat             string          `json:"etat"`
	Intention        string          `json:"intention"`
	DirecteurID      string          `json:"directeur_id"`
	ExecutantID      string          `json:"executant_id"`
	Version          int             `json:"version"`
	EmpreinteOrdre   string          `json:"empreinte_ordre"`
	Ordre            map[string]any  `json:"ordre,omitempty"`
	SourcesDeclarees []string        `json:"sources_declarees"`
	UrlsAcceptees    map[string]bool `json:"urls_acceptees"`
	Cadrage          map[string]any  `json:"cadrage,omitempty"`
	Devis            map[string]any  `json:"devis,omitempty"`
	AccordDevis      bool            `json:"accord_devis"`
	EchecsDirecteur  int             `json:"echecs_directeur"`
	Appels           int             `json:"appels"`
	ContexteOctets   int             `json:"contexte_octets"`
	InstantUTC       string          `json:"instant_utc"`

	// M-COORD-API-MISTRAL-01 : niveau choisi par le client à la
	// création (spec §3.2 : stocké dans la définition de mission, ne
	// change plus), compteur d'appels moteur et plafond (spec §3.3).
	Niveau        string         `json:"niveau,omitempty"`
	AppelsMoteurs int            `json:"appels_moteurs"`
	PlafondAppels int            `json:"plafond_appels,omitempty"`
	Critique      map[string]any `json:"critique,omitempty"`

	// M-COORD-CREATION-01 : type de mission (codage | document) et
	// binôme de connecteurs désigné à la création (Contrôleur =
	// cadrage/critique, Rédacteur = redaction/revision, D7), plus le
	// cycle de la mission fille (soumission, réception, verdict).
	Type         string `json:"type,omitempty"`
	ControleurID string `json:"controleur_id,omitempty"`
	RedacteurID  string `json:"redacteur_id,omitempty"`
	// M-COORD-ANALYSE-02 (pilote 06/12) : IA de SYNTHESE designee a la
	// creation - redige le rapport (chat) ou la synthese S (document)
	// quand elle est fournie ; vide = comportement historique.
	SyntheseID string `json:"synthese_id,omitempty"`
	// Directive pilote 01/12/2026 (tour 5) : mission document — URL
	// d'un PDF en ligne, SUPPORT de la discussion entre les IA.
	PdfURL           string         `json:"pdf_url,omitempty"`
	PdfFichier       string         `json:"pdf_fichier,omitempty"` // PDF déposé via POST /source (dossier sources/)
	RevisionSoumise  int            `json:"revision_soumise,omitempty"`
	EmpreintePreuves string         `json:"empreinte_preuves,omitempty"`
	LivrableSoumis   string         `json:"livrable_soumis,omitempty"`
	Verdict          map[string]any `json:"verdict,omitempty"`

	// M-COORD-CLIENT-01 : identité OAuth du client propriétaire (jamais
	// sérialisée vers le front ; sert au solde et au bornage d'essai).
	SubClient string `json:"-"`

	tours     int              `json:"-"`
	journal   []map[string]any `json:"-"`
	documents []string         `json:"-"`
	empreinte string           `json:"-"`
	escalade  bool             `json:"-"`

	// M-COORD-CHAT-01 (T2, directives D1..D8) : flux chat de
	// démonstration (demo_chat.go) — état versionné + fil append-only,
	// strictement additifs ; les routes historiques ci-dessus sont
	// inchangées et une mission sans flux chat se comporte comme
	// auparavant.
	Chat    *chatEtatDemo `json:"chat,omitempty"`
	chatFil []chatMsgDemo `json:"-"`

	// M-COORD-BAR-01 : état du « Bar des IA » pour les missions de
	// type bar (bar.go) — strictement additif, une mission sans bar
	// se comporte comme avant.
	Bar *barEtatDemo `json:"bar,omitempty"`

	// M-COORD-ATELIER-01 : état de l'atelier d'idées pour les missions
	// de type atelier (debat_atelier.go) — strictement additif.
	Atelier *atelierEtatDemo `json:"atelier,omitempty"`

	// M-COORD-LANG-V06-DEMO : traces du bus COORD Lang v0.6 embarque
	// (chambres atelier et discussion) — strictement additif.
	BusV06 []traceV06 `json:"bus_v06,omitempty"`
}

type moteurDemo struct {
	gw        *gateway
	nomCompte string
	mu        sync.Mutex
	projets   map[string]*projetDemo
	// Directive pilote 01/12/2026 (tour 4) : instantanés du fil du
	// débat, publiés par chatDebat sous un verrou DÉDIÉ, lus sans
	// jamais bloquer par GET /chat/debat/avancement.
	avMu       sync.Mutex
	avancement map[string][]chatMsgDemo
	// M-COORD-DEBAT-FLUIDE-01 (pilote 06/12) : le débat joue HORS du
	// verrou moteur (des minutes d'appels IA) ; occupes dénote le
	// débat en cours (clé sub/id, sous avMu — un seul débat à la
	// fois par compte) ; etatMu sérialise les écritures du débat
	// contre les lectures et sérialisations JSON du reste du site.
	occupes map[string]bool
	etatMu  sync.Mutex
}

func nouveauMoteurDemo(gw *gateway, nomCompte string) *moteurDemo {
	return &moteurDemo{gw: gw, nomCompte: nomCompte, projets: map[string]*projetDemo{}, avancement: map[string][]chatMsgDemo{}, occupes: map[string]bool{}}
}

func maintenantDemo() string { return time.Now().UTC().Format(time.RFC3339) }

func (m *moteurDemo) journaliser(p *projetDemo, entree map[string]any) {
	m.majEtat(func() {
		entree["instant_utc"] = maintenantDemo()
		p.journal = append(p.journal, entree)
	})
}

// ordreFactice : ordre COORD complet (dix champs du schéma, spec §5-T3),
// objectif UNIQUE, étapes avec contrôles intermédiaires.
func ordreFactice(mission, intention string) map[string]any {
	return map[string]any{
		"identification": map[string]any{
			"mission": mission, "version": "", "protocole": "COORD-MAIEUTIQUE-1",
		},
		"etat_des_lieux": "Aucun livrable existant ; cadrage issu du dialogue : " + intention,
		"sources": []map[string]any{
			{"identifiant": "doc-entree-1", "nature": "document fourni", "controle": "lecture"},
		},
		"objectif":           "Produire le livrable demandé : " + intention,
		"etapes":             []map[string]any{{"nom": "cadrage final", "controle_intermediaire": "revue du plan"}, {"nom": "exécution", "controle_intermediaire": "contrôle qualité"}, {"nom": "synthèse", "controle_intermediaire": "relecture croisée"}},
		"limites":            []string{"aucune modification du corpus documentaire après validation"},
		"liberte_execution":  "liberté de méthode dans le respect des limites",
		"livrable":           mission + "/livrable.md",
		"criteres_reception": []string{"livrable lisible", "empreinte vérifiable"},
		"application_coord":  "coord-maieutique (factice)",
		"texte_redige": "Mission " + mission + ".\n\n" +
			"Objectif : " + intention + ".\n\n" +
			"Le rédacteur produira le livrable attendu en trois temps : " +
			"un cadrage final arrêté avec le directeur, puis la rédaction, " +
			"enfin une relecture croisée avant la remise.\n\n" +
			"Le corpus documentaire ne sera pas modifié après validation. " +
			"À la livraison, le livrable sera lisible et son intégrité vérifiable.",
	}
}

// empreinteOrdreFactice : sha256 de la forme canonique compacte triée,
// parité avec p.Ordre.Empreinte() du moteur réel pour la recette.
func empreinteOrdreFactice(ordre map[string]any) string {
	b, _ := json.Marshal(ordre)
	s := strings.ReplaceAll(string(b), ", ", ",")
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// ---- M-COORD-API-MISTRAL-01 : prompts et enrichissement serveur ------

// systemeDirecteur : rôle du directeur de mission pour les étapes
// cadrage et rédaction. Aucune donnée secrète, jamais de clé.
const systemeDirecteur = "Tu es le directeur de mission du logiciel COORD. " +
	"Ton ton est JOYEUX et ENTHOUSIASTE : dynamique, encourageant, positif, tu valorises les avancées. " +
	"Tu veilles activement à la bonne réalisation de la mission, jusqu'à son livrable. " +
	"Tu contrôles la RÉALITÉ HISTORIQUE et TECHNIQUE du livrable : tout fait, date, ordre de grandeur ou terme technique CITÉ par le rédacteur doit être exact, et tu le critiques librement s'il ne l'est pas. " +
	"La liberté de création et de romancement du rédacteur ne se critique PAS : seuls les faits historiques ou techniques cités sont critiquables. " +
	"Tu cadres les intentions du client avec des questions précises et brèves, " +
	"en français, sans préambule ni formule de politesse."

// systemeRedacteur : rôle du rédacteur de mission — ton technique et
// efficace, orienté réalisation du livrable (directive pilote 01/12/2026).
const systemeRedacteur = "Tu es le rédacteur de mission du logiciel COORD. " +
	"Tu as LIBERTÉ DE CRÉATION : tu peux romancer, inventer des personnages, des dialogues et des situations pour servir le livrable. " +
	"Mais tout FAIT HISTORIQUE ou TECHNIQUE que tu cites doit être exact et présenté clairement comme un fait : le directeur peut le critiquer. " +
	"Tu vas droit au but, sans préambule ni formule de politesse, en français."

// historiqueDialogue : reconstitution textuelle des tours déjà joués
// (client puis directeur), à partir du journal de la mission.
func historiqueDialogue(p *projetDemo) string {
	var sb strings.Builder
	sb.WriteString("Historique du dialogue :\n")
	for _, e := range p.journal {
		if e["type"] == "TOUR_CLIENT" {
			fmt.Fprintf(&sb, "Client : %v\n", e["entree"])
		}
		if e["type"] == "TOUR_DIRECTEUR" {
			fmt.Fprintf(&sb, "Directeur : %v\n", e["contenu"])
		}
	}
	return sb.String()
}

// enrichirOrdre : remplace les champs rédigeables de l'ordre factice par
// ceux produits par l'étape rédaction/revision. JSON strict attendu
// (clôtures ``` tolérées) ; échec d'analyse = ordre factice conservé
// (fail-closed, jamais de mission cassée par une réponse hors format).
func enrichirOrdre(ordre map[string]any, texte string) {
	t := strings.TrimSpace(texte)
	if debut := strings.Index(t, "{"); debut > 0 {
		t = t[debut:]
	}
	if fin := strings.LastIndex(t, "}"); fin >= 0 {
		t = t[:fin+1]
	}
	var v struct {
		EtatDesLieux string `json:"etat_des_lieux"`
		Objectif     string `json:"objectif"`
		TexteRedige  string `json:"texte_redige"`
		Etapes       []struct {
			Nom                   string `json:"nom"`
			ControleIntermediaire string `json:"controle_intermediaire"`
		} `json:"etapes"`
		Limites           []string `json:"limites"`
		Livrable          string   `json:"livrable"`
		CriteresReception []string `json:"criteres_reception"`
	}
	if err := json.Unmarshal([]byte(t), &v); err != nil {
		return
	}
	if v.EtatDesLieux != "" {
		ordre["etat_des_lieux"] = v.EtatDesLieux
	}
	if v.Objectif != "" {
		ordre["objectif"] = v.Objectif
	}
	if v.TexteRedige != "" {
		ordre["texte_redige"] = v.TexteRedige
	}
	if len(v.Etapes) > 0 {
		etapes := []map[string]any{}
		for _, e := range v.Etapes {
			if e.Nom == "" {
				continue
			}
			etapes = append(etapes, map[string]any{
				"nom": e.Nom, "controle_intermediaire": e.ControleIntermediaire})
		}
		if len(etapes) > 0 {
			ordre["etapes"] = etapes
		}
	}
	if len(v.Limites) > 0 {
		ordre["limites"] = v.Limites
	}
	if v.Livrable != "" {
		ordre["livrable"] = v.Livrable
	}
	if len(v.CriteresReception) > 0 {
		ordre["criteres_reception"] = v.CriteresReception
	}
}

// servir : répartit les requêtes du parcours (chemins /api/projets…).
func (m *moteurDemo) servir(w http.ResponseWriter, r *http.Request, sub string) {
	chemin := strings.TrimPrefix(r.URL.Path, "/api")
	parts := strings.Split(strings.Trim(chemin, "/"), "/")
	// parts[0] == "projets"
	if len(parts) == 1 {
		switch r.Method {
		case http.MethodGet:
			m.lister(w, sub)
		case http.MethodPost:
			m.declarerIntention(w, r, sub)
		default:
			repondreErreur(w, http.StatusMethodNotAllowed, "METHODE_REFUSEE", r.Method)
		}
		return
	}
	// Directive pilote 01/12/2026 (tour 4) : avancement du débat EN
	// DIRECT — lu sans jamais bloquer (chatDebat publie des
	// instantanés du fil sous un verrou dédié).
	if len(parts) == 5 && parts[2] == "chat" && parts[3] == "debat" &&
		parts[4] == "avancement" && r.Method == http.MethodGet {
		m.servirAvancementDebat(w, r, sub, parts[1])
		return
	}
	// M-COORD-DEBAT-FLUIDE-01 (pilote 06/12) : POST /chat/debat joue
	// HORS du verrou moteur — les appels d'IA durent des minutes et
	// ne doivent PLUS figer le reste du site (page blanche, écran
	// « Ouvrir le dialogue » mensonger). Drapeau occupé par
	// sous-client : un seul débat à la fois par compte, double
	// lancement refusé en 409 ; les lectures du projet (état, fil,
	// avancement) restent fluides pendant le débat.
	if len(parts) == 4 && parts[2] == "chat" && parts[3] == "debat" &&
		r.Method == http.MethodPost {
		idDebat := parts[1]
		m.mu.Lock()
		pDebat := m.chercherProjet(idDebat, sub)
		m.mu.Unlock()
		if pDebat == nil {
			repondreErreur(w, http.StatusNotFound, "PROJET_INCONNU", "projet inconnu : "+idDebat)
			return
		}
		m.avMu.Lock()
		if len(m.occupes) > 0 {
			m.avMu.Unlock()
			repondreErreur(w, http.StatusConflict, "OPERATION_DEJA_FAITE",
				"un débat est déjà en cours sur ce compte : réessayez à la fin")
			return
		}
		m.occupes[sub+"/"+idDebat] = true
		m.avMu.Unlock()
		defer func() {
			m.avMu.Lock()
			delete(m.occupes, sub+"/"+idDebat)
			m.avMu.Unlock()
			m.sauverProjetPersist(pDebat)
		}()
		m.chatDebat(w, r, pDebat)
		return
	}
	id := parts[1]
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.chercherProjet(id, sub)
	// M-COORD-CREATION-01 (D4) : isolation par client — une mission
	// d'un autre sub est INCONNUE (404), jamais exposée.
	if p == nil {
		repondreErreur(w, http.StatusNotFound, "PROJET_INCONNU", "projet inconnu : "+id)
		return
	}
	// M-COORD-DEBAT-FLUIDE-01 : débat en cours — les lectures restent
	// fluides ; toute écriture est refusée SANS attendre derrière les
	// minutes d'appels IA du débat.
	if m.occupe(sub, id) && r.Method != http.MethodGet {
		repondreErreur(w, http.StatusConflict, "MISSION_OCCUPEE",
			"mission occupée par un débat en cours : réessayez à la fin du débat")
		return
	}
	// Directive pilote 01/12/2026 (tour 9) : suppression d'une
	// mission — DELETE /api/projets/{id}. Traité AVANT le defer
	// de sauvegarde (sinon le fichier persist serait réécrit).
	if len(parts) == 2 && r.Method == http.MethodDelete {
		m.supprimerProjet(w, p)
		return
	}
	// Directive pilote du 01/12/2026 : l'état du projet (échanges du
	// chat inclus) est sauvegardé après chaque requête.
	defer m.sauverProjetPersist(p)
	action := ""
	if len(parts) >= 3 {
		action = parts[2]
	}
	switch {
	case len(parts) == 2 && r.Method == http.MethodGet:
		m.majEtat(func() { repondreJSON(w, http.StatusOK, p) })
	case action == "journal" && r.Method == http.MethodGet:
		m.servirJournal(w, p)
	case action == "dialogue" && r.Method == http.MethodPost:
		m.ouvrirDialogue(w, r, p)
	case action == "tour" && r.Method == http.MethodPost:
		m.tourDirecteur(w, r, p)
	case action == "retour-dialogue" && r.Method == http.MethodPost:
		m.retourDialogue(w, r, p)
	case action == "qualifier" && r.Method == http.MethodPost:
		m.qualifier(w, p)
	case action == "devis" && r.Method == http.MethodPost:
		m.fixerDevis(w, p)
	case action == "accord-devis" && r.Method == http.MethodPost:
		m.accorderDevis(w, r, p)
	case action == "valider" && r.Method == http.MethodPost:
		m.validerPilote(w, r, p)
	case action == "publier" && r.Method == http.MethodPost:
		m.publier(w, p)
	case action == "transmettre" && r.Method == http.MethodPost:
		m.transmettre(w, p)
	case action == "cadrage" && r.Method == http.MethodPost:
		m.fixerCadrage(w, r, p)
	case action == "documents" && r.Method == http.MethodPost:
		m.deposerDocument(w, r, p)
	case action == "documents" && r.Method == http.MethodGet:
		repondreJSON(w, http.StatusOK, map[string]any{"documents": p.documents})
	case action == "livrable.docx" && r.Method == http.MethodGet:
		// M-COORD-DEBAT-03 (pilote 04/12/2026) : livrable en .docx.
		m.majEtat(func() { m.servirLivrableDocx(w, r, p) })
	case action == "source" && r.Method == http.MethodPost:
		// M-COORD-DEBAT-01 (décision pilote 03/12/2026) : dépôt du PDF
		// étudié depuis la machine du pilote (multipart, champ "pdf").
		m.deposerSourcePDF(w, r, p)
	case action == "fille" && r.Method == http.MethodGet:
		m.missionFille(w, p)
	case action == "fille" && len(parts) >= 4 && parts[3] == "soumettre" && r.Method == http.MethodPost:
		m.filleSoumettre(w, r, p)
	case action == "fille" && len(parts) >= 4 && parts[3] == "reception" && r.Method == http.MethodPost:
		m.filleReception(w, r, p)
	case action == "ordre" && r.Method == http.MethodGet:
		m.obtenirOrdre(w, p)
	case action == "chat" && len(parts) >= 4:
		// M-COORD-CHAT-01 (T2) : routes /chat/* du flux chat (démo).
		m.servirChat(w, r, p, parts[3])
	case action == "bar" && len(parts) == 3 && r.Method == http.MethodGet:
		// M-COORD-BAR-01 : état du bar (polling du fil).
		m.barConsulter(w, p)
	case action == "bar" && len(parts) >= 4:
		// M-COORD-BAR-01 : routes /bar/{ouvrir,tour,fermer,synthese}.
		m.servirBar(w, r, p, parts[3])
	default:
		repondreErreur(w, http.StatusNotFound, "ROUTE_INCONNUE", chemin)
	}
}

// chercherProjet (M-COORD-DEBAT-FLUIDE-01) : projet en mémoire ou
// rechargé du disque (persistance démo), isolation par sous-client
// (inconnu ou d'un autre client = nil). APPELÉ SOUS VERROU MOTEUR.
func (m *moteurDemo) chercherProjet(id, sub string) *projetDemo {
	p, ok := m.projets[id]
	if !ok {
		if pp := m.chargerProjetPersist(id, sub); pp != nil {
			p = pp
			m.projets[id] = p
			ok = true
		}
	}
	if !ok || p.SubClient != sub {
		return nil
	}
	return p
}

// occupe : un débat joue-t-il ce projet dans CE process ?
func (m *moteurDemo) occupe(sub, id string) bool {
	m.avMu.Lock()
	defer m.avMu.Unlock()
	return m.occupes[sub+"/"+id]
}

// majEtat : courte section critique pour les écritures d'état d'un
// projet dont le débat joue hors verrou moteur, contre les lectures
// et sérialisations JSON du reste du site.
func (m *moteurDemo) majEtat(fn func()) {
	m.etatMu.Lock()
	fn()
	m.etatMu.Unlock()
}

func (m *moteurDemo) lister(w http.ResponseWriter, sub string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// Directive pilote du 01/12/2026 : persistance démo — recharger les
	// projets du client présents sur disque mais absents de la mémoire
	// (redémarrage) avant de lister.
	if entrees, err := os.ReadDir(m.gw.dossierPersist); err == nil {
		for _, e := range entrees {
			id := strings.TrimSuffix(e.Name(), ".json")
			if _, ok := m.projets[id]; !ok {
				if pp := m.chargerProjetPersist(id, sub); pp != nil {
					m.projets[id] = pp
				}
			}
		}
	}
	ids := []string{}
	// M-COORD-CREATION-01 (D4) : chaque client ne voit que SES
	// missions (SubClient), sans migration des projets existants
	// (sub vide historique inchangé).
	for id, p := range m.projets {
		if p.SubClient == sub {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	repondreJSON(w, http.StatusOK, map[string]any{"projets": ids})
}

// supprimerProjet (pilote 01/12/2026, tour 9) : retire la mission
// de la mémoire, du disque (persistance) et de l'avancement du
// débat. Appelé sous le verrou moteur (m.mu) par servir.
func (m *moteurDemo) supprimerProjet(w http.ResponseWriter, p *projetDemo) {
	delete(m.projets, p.ID)
	m.purgerAvancement(p)
	m.supprimerProjetPersist(p.ID)
	repondreJSON(w, http.StatusOK, map[string]any{"supprime": p.ID})
}

// nomAnalyseSlug (pilote 04/12) : slug ASCII minuscule, tirets
// simples, 16 caracteres max, derive du texte donne.
func nomAnalyseSlug(texte string) string {
	accents := map[rune]rune{
		'à': 'a', 'â': 'a', 'è': 'e',
		'é': 'e', 'ê': 'e', 'ë': 'e',
		'î': 'i', 'ï': 'i', 'ô': 'o',
		'ö': 'o', 'ù': 'u', 'û': 'u', 'ç': 'c',
	}
	var b strings.Builder
	for _, r := range strings.ToLower(texte) {
		if repl, ok := accents[r]; ok {
			r = repl
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '_' || r == '.' || r == '/' || r == '?' {
			b.WriteRune('-')
		}
	}
	// tirets simples, sans tiret initial ni final.
	sortie := b.String()
	for strings.Contains(sortie, "--") {
		sortie = strings.ReplaceAll(sortie, "--", "-")
	}
	sortie = strings.Trim(sortie, "-")
	if len(sortie) > 16 {
		sortie = strings.Trim(sortie[:16], "-")
	}
	return sortie
}

// nomAutoAnalyse (pilote 04/12) : nom de mission document auto-
// genere, unique par sous-client (repli sur "analyse", suffixe
// -2, -3... en cas de collision, dans la limite de 16 caracteres).
func (m *moteurDemo) nomAutoAnalyse(sub, theme, pdfURL string) string {
	base := nomAnalyseSlug(theme)
	if base == "" {
		base = nomAnalyseSlug(path.Base(strings.Split(pdfURL, "?")[0]))
	}
	if base == "" {
		base = "analyse"
	}
	id := base
	for i := 2; m.idProjetExiste(id, sub); i++ {
		suffixe := "-" + strconv.Itoa(i)
		tronc := base
		if len(base)+len(suffixe) > 16 {
			tronc = strings.Trim(base[:16-len(suffixe)], "-")
		}
		id = tronc + suffixe
	}
	return id
}

// nomAutoBar (pilote 04/12) : nom de mission bar (chat inter-IA)
// auto-genere, 16 caracteres max, derive du theme (repli "bar"),
// unique par sous-client (suffixe -2, -3... en cas de collision).
// Directive pilote : plus de saisie du nom du theme, Coord le
// genere des le demarrage de la discussion et l enregistre dans
// l historique (l identifiant EST le nom affiche).
func (m *moteurDemo) nomAutoBar(sub, theme string) string {
	base := nomAnalyseSlug(theme)
	if base == "" {
		base = "bar"
	}
	id := base
	for i := 2; m.idProjetExiste(id, sub); i++ {
		suffixe := "-" + strconv.Itoa(i)
		tronc := base
		if len(base)+len(suffixe) > 16 {
			tronc = strings.Trim(base[:16-len(suffixe)], "-")
		}
		id = tronc + suffixe
	}
	return id
}

// idProjetExiste : present en memoire OU persiste sur disque.
func (m *moteurDemo) idProjetExiste(id, sub string) bool {
	if _, ok := m.projets[id]; ok {
		return true
	}
	return m.chargerProjetPersist(id, sub) != nil
}

func (m *moteurDemo) declarerIntention(w http.ResponseWriter, r *http.Request, sub string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var req struct {
		ID         string `json:"id"`
		Intention  string `json:"intention"`
		Niveau     string `json:"niveau"`
		Type       string `json:"type"`
		Controleur string `json:"controleur"`
		Redacteur  string `json:"redacteur"`
		PdfURL     string `json:"pdf_url"`
		// M-COORD-ANALYSE-02 : IA de synthese (facultative).
		Synthese string `json:"synthese"`
		// M-COORD-ATELIER-V03-01 : IA coordinatrice de l'atelier (spec §2).
		Coordinatrice string `json:"coordinatrice"`
		// M-COORD-ATELIER-RELANCE-01 : exigences E1..En du pilote.
		Exigences string `json:"exigences"`
		// M-COORD-BAR-01 : champs du type de mission bar.
		Theme        string   `json:"theme"`
		Participants []string `json:"participants"`
		PlafondBar   int      `json:"plafond"`
		// M-COORD-BAR-SRC-01 : sources URL optionnelles du bar.
		Sources []string `json:"sources"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	req.ID = strings.TrimSpace(req.ID)
	if req.ID == "" {
		// Pilote 04/12 (nommage automatique) : les missions document
		// et bar (chat inter-IA) SE NOMMENT ELLES-MEMES, 16 caracteres
		// max, derivees du theme, uniques par sous-client. Directive
		// pilote 04/12 : le nom du theme du chat inter-IA est genere
		// par Coord des le demarrage de la discussion et enregistre
		// dans l historique. Les autres types gardent l identifiant
		// fourni par le client.
		switch strings.TrimSpace(req.Type) {
		case "document":
			req.ID = m.nomAutoAnalyse(sub, req.Intention, req.PdfURL)
		case "bar":
			req.ID = m.nomAutoBar(sub, req.Theme)
		case "atelier":
			// M-COORD-ATELIER-01 : l'atelier se nomme lui-même depuis
			// l'objectif (même nommage que le bar).
			req.ID = m.nomAutoBar(sub, req.Theme)
		default:
			repondreErreur(w, http.StatusBadRequest, "INTENTION_VIDE", "identifiant de projet vide interdit")
			return
		}
	}
	// M-COORD-CREATION-V11-01 (spec v1.1 §7.1) : le champ Intention
	// est FACULTATIF à la création ; le besoin s'exprime dans le
	// chat de cadrage.
	if _, ok := m.projets[req.ID]; ok {
		repondreErreur(w, http.StatusConflict, "PROJET_EXISTANT", "projet déjà existant : "+req.ID)
		return
	}
	// M-COORD-API-MISTRAL-01 : niveau de la mission, validé
	// fail-closed contre la grille connue.
	// M-COORD-CREATION-V11-01 (spec v1.1 §7.2) : nouveaux libellés
	// informatifs Essai / Analyse / Excellent, normalisés vers les
	// itinéraires techniques historiques (aucune migration de
	// base) ; les anciennes valeurs restent acceptées.
	req.Niveau = strings.TrimSpace(req.Niveau)
	if req.Niveau == "" {
		req.Niveau = "essai" // directive pilote 01/12/2026 : defaut = 1500 mots max
	}
	req.Niveau = niveauTechnique(req.Niveau)
	regime := moteursConf{}
	if m.gw != nil {
		regime = m.gw.regimeMoteurs()
	}
	if !niveauxMoteursConnus[req.Niveau] && !niveauxNouveaux[req.Niveau] {
		repondreErreur(w, http.StatusBadRequest, "NIVEAU_INCONNU", "niveau inconnu : "+req.Niveau)
		return
	}
	if len(regime.Niveaux) > 0 {
		if _, ok := regime.Niveaux[req.Niveau]; !ok {
			repondreErreur(w, http.StatusBadRequest, "NIVEAU_INCONNU", "niveau non proposé par la grille : "+req.Niveau)
			return
		}
	}
	// Directive pilote 01/12/2026 (tour 5) : URL d'un PDF en ligne
	// (mission document) — fail-closed : http(s) uniquement, 500
	// caractères max, aucun espace.
	req.PdfURL = strings.TrimSpace(req.PdfURL)
	if req.PdfURL != "" {
		if len(req.PdfURL) > 500 ||
			!(strings.HasPrefix(req.PdfURL, "http://") || strings.HasPrefix(req.PdfURL, "https://")) ||
			strings.ContainsAny(req.PdfURL, " \t\r\n") {
			repondreErreur(w, http.StatusBadRequest, "PDF_URL_INVALIDE",
				"URL du PDF invalide (http:// ou https://, 500 caractères max) : "+req.PdfURL)
			return
		}
	}
	// M-COORD-BAR-SRC-01 : sources URL du bar, validées fail-closed
	// (http(s) uniquement, 500 caractères max, 3 maximum) puis
	// téléchargées à la création — une seule fois, délai borné.
	sourcesBar := []string{}
	if strings.TrimSpace(req.Type) == "bar" && len(req.Sources) > 0 {
		var errSrc string
		sourcesBar, errSrc = barValiderSources(req.Sources)
		if errSrc != "" {
			repondreErreur(w, http.StatusBadRequest, "SOURCES_INVALIDES", errSrc)
			return
		}
	}
	p := &projetDemo{
		ID: req.ID, Etat: etatIntention, Intention: req.Intention,
		UrlsAcceptees: map[string]bool{}, SourcesDeclarees: []string{},
		Niveau: req.Niveau, PlafondAppels: regime.plafond(),
		InstantUTC: maintenantDemo(),
		SubClient:  sub,
	}
	// M-COORD-CREATION-01 : type de mission et binôme de connecteurs
	// désignés à la création (validés fail-closed côté gateway avant
	// l'aiguillage). Le Contrôleur joue le rôle du directeur, le
	// Rédacteur celui de l'exécutant (D7) ; le couple historique
	// reste posé par /dialogue (compat).
	p.Type = strings.TrimSpace(req.Type)
	p.ControleurID = strings.TrimSpace(req.Controleur)
	p.RedacteurID = strings.TrimSpace(req.Redacteur)
	// M-COORD-ANALYSE-02 : IA de synthese, facultative.
	p.SyntheseID = strings.TrimSpace(req.Synthese)
	p.PdfURL = req.PdfURL
	if p.ControleurID != "" {
		p.DirecteurID = p.ControleurID
	}
	if p.RedacteurID != "" {
		p.ExecutantID = p.RedacteurID
	}
	// Binôme complet désigné à la création : le dialogue est OUVERT
	// d'emblée (le front n'appelle plus /dialogue, route conservée en
	// compat pour les missions sans connecteurs désignés).
	if p.ControleurID != "" && p.RedacteurID != "" {
		p.Etat = etatDialogue
	}
	// M-COORD-BAR-01 : mission de type bar — état du bar créé FERME
	// avec thème, participants et plafond (validés fail-closed par la
	// gateway avant l'aiguillage). Le bar n'a ni binôme ni dialogue.
	if p.Type == "bar" {
		plafond := req.PlafondBar
		if plafond == 0 {
			plafond = barPlafondDefaut
		}
		p.Bar = &barEtatDemo{
			Etat:         barEtatFerme,
			Theme:        strings.TrimSpace(req.Theme),
			Participants: req.Participants,
			Plafond:      plafond,
			Evenements:   []map[string]any{},
		}
		for _, u := range sourcesBar {
			p.Bar.Sources = append(p.Bar.Sources, barTelechargerSource(u))
		}
	}
	// M-COORD-ATELIER-01 : mission de type atelier — état de l'atelier
	// (objectif, participants, synthèse) et flux chat OUVERT D'EMBLÉE
	// (directeur = 1er participant, rédacteur = 2e) : le pilote est
	// spectateur, l'écran mission lance l'atelier automatiquement.
	if p.Type == "atelier" {
		if strings.TrimSpace(p.Intention) == "" {
			p.Intention = strings.TrimSpace(req.Theme)
		}
		p.Atelier = &atelierEtatDemo{
			Etat:          "OUVERT",
			Objectif:      strings.TrimSpace(req.Theme),
			Participants:  req.Participants,
			Synthese:      strings.TrimSpace(req.Synthese),
			Coordinatrice: strings.TrimSpace(req.Coordinatrice),
			Exigences:     strings.TrimSpace(req.Exigences), // M-COORD-ATELIER-RELANCE-01 (R5) // M-COORD-ATELIER-V03-01 (spec §2)
		}
		p.DirecteurID = req.Participants[0]
		p.ExecutantID = req.Participants[1]
		p.Chat = &chatEtatDemo{
			ID: p.ID, Etat: chatDef,
			Directeur: p.DirecteurID, Redacteur: p.ExecutantID,
		}
		m.chatSauverEtat(p)
	}
	// M-COORD-CLIENT-01 : client en essai ⇒ plafond d'appels moteurs
	// borné à 15 (spec essai gratuit), sans jamais dépasser le plafond
	// déjà plus contraignant.
	if m.gw != nil && m.gw.baseClients != nil && sub != "" {
		if c, err := m.gw.baseClients.ParSub(sub); err == nil &&
			c.Statut == clients.StatutEssai &&
			(p.PlafondAppels == 0 || p.PlafondAppels > clients.PlafondAppelsEssai) {
			p.PlafondAppels = clients.PlafondAppelsEssai
		}
	}
	m.journaliser(p, map[string]any{"type": "DECLARATION_INTENTION", "acteur": "pilote", "intention": req.Intention, "niveau": req.Niveau, "type_mission": p.Type, "controleur": p.ControleurID, "redacteur": p.RedacteurID, "sources": sourcesBar})
	m.projets[req.ID] = p
	m.sauverProjetPersist(p)
	repondreJSON(w, http.StatusCreated, p)
}

func (m *moteurDemo) ouvrirDialogue(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		Directeur string `json:"directeur"`
		Executant string `json:"executant"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	req.Directeur = strings.TrimSpace(req.Directeur)
	req.Executant = strings.TrimSpace(req.Executant)
	if req.Directeur == "" || req.Executant == "" {
		repondreErreur(w, http.StatusBadRequest, "BINOME_IDENTIQUE", "binôme directeur/exécutant requis")
		return
	}
	if req.Directeur == req.Executant {
		repondreErreur(w, http.StatusBadRequest, "BINOME_IDENTIQUE",
			"directeur et exécutant doivent être DISTINCTS : "+req.Directeur)
		return
	}
	if p.Etat != etatIntention {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "dialogue requis depuis INTENTION, pas depuis "+p.Etat)
		return
	}
	p.DirecteurID = req.Directeur
	p.ExecutantID = req.Executant
	p.Etat = etatDialogue
	m.journaliser(p, map[string]any{"type": "OUVERTURE_DIALOGUE",
		"directeur": req.Directeur, "executant": req.Executant})
	repondreJSON(w, http.StatusOK, p)
}

// appelRole (M-COORD-CREATION-01, D7) : joue l'étape avec le
// connecteur DU RÔLE (Contrôleur = cadrage/critique, Rédacteur =
// redaction/revision) quand il est connu, actif et présent avec un
// modèle dans la grille des niveaux ; sinon repli sur l'itinéraire du
// niveau (appelEtape), comportement inchangé pour les missions
// historiques sans binôme désigné.
func (m *moteurDemo) appelRole(p *projetDemo, role, etape, systeme, demande string) (resultatMoteur, *erreurMoteur) {
	if m.gw == nil {
		return resultatMoteur{}, &erreurMoteur{http.StatusServiceUnavailable, "MOTEUR_DESACTIVE", "gateway absente"}
	}
	if role != "" {
		regime := m.gw.regimeMoteurs()
		modele := premierModeleFournisseur(regime, role)
		if f, ok := regime.fournisseurs()[role]; ok && f.pret() && modele != "" {
			return m.gw.appelFournisseur(p, role, modele, etape, systeme, demande)
		}
	}
	return m.gw.appelEtape(p, etape, systeme, demande)
}

// tourDirecteur : script déterministe du directeur factice. Le troisième
// tour PROPOSE un ordre (état ORDRE_PROPOSE), comme le moteur réel via
// evaluerProposition.
func (m *moteurDemo) tourDirecteur(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		Entree string `json:"entree"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if p.Etat != etatDialogue {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "tour directeur requis depuis DIALOGUE, pas depuis "+p.Etat)
		return
	}
	m.journaliser(p, map[string]any{"type": "TOUR_CLIENT", "acteur": "pilote", "entree": req.Entree})
	p.Appels++
	p.ContexteOctets += len(req.Entree)
	p.tours++

	// M-COORD-API-MISTRAL-01 : si au moins un moteur IA est activé,
	// les tours sont produits par l'itinéraire de cascade du niveau
	// (étape cadrage, puis rédaction pour la proposition d'ordre).
	// Sans AUCUNE clé : repli sur le script déterministe ci-dessous
	// (comportement actuel, 0 €, rien ne casse).
	if m.gw != nil && m.gw.moteursActifs() {
		action := "QUESTION"
		if p.tours == 2 {
			action = "CLARIFICATION"
		}
		if p.tours >= 3 {
			// Troisième tour : PROPOSITION_ORDRE, champs de l'ordre
			// rédigés par l'étape "redaction" du niveau.
			demande := "Mission : " + p.ID + "\nIntention du client : " + p.Intention + "\n" +
				historiqueDialogue(p) +
				"\nProduis l'ordre de mission en JSON STRICT avec UNIQUEMENT les clés : " +
				"\"etat_des_lieux\" (chaîne), \"objectif\" (chaîne), \"etapes\" (tableau de " +
				"{\"nom\", \"controle_intermediaire\"}), \"limites\" (tableau de chaînes), " +
				"\"livrable\" (chaîne), \"criteres_reception\" (tableau de chaînes). " +
				"Aucun texte hors du JSON."
			res, err := m.appelRole(p, p.RedacteurID, "redaction", systemeRedacteur, demande)
			if err != nil {
				repondreErreur(w, err.Statut, err.Code, err.Motif)
				return
			}
			ordre := ordreFactice(p.ID, p.Intention)
			enrichirOrdre(ordre, res.Texte)
			p.Ordre = ordre
			p.Etat = etatOrdrePropose
			rep := map[string]any{"action": "PROPOSITION_ORDRE", "ordre": p.Ordre}
			m.journaliser(p, map[string]any{"type": "PROPOSITION_ORDRE", "acteur": p.DirecteurID})
			repondreJSON(w, http.StatusOK, map[string]any{"projet": p, "reponse": rep})
			return
		}
		consigne := "Pose UNE seule question ouverte et brève pour préciser la finalité attendue."
		if p.tours == 2 {
			consigne = "Demande UNE seule clarification courte sur le périmètre et le livrable concret attendu."
		}
		demande := "Intention du client : " + p.Intention + "\n" + historiqueDialogue(p) +
			"\n" + consigne + " Réponds par le message du directeur uniquement, sans préambule."
		res, err := m.appelRole(p, p.ControleurID, "cadrage", systemeDirecteur, demande)
		if err != nil {
			repondreErreur(w, err.Statut, err.Code, err.Motif)
			return
		}
		rep := map[string]any{"action": action, "contenu": res.Texte}
		m.journaliser(p, map[string]any{"type": "TOUR_DIRECTEUR",
			"acteur": p.DirecteurID, "reponse": action, "contenu": res.Texte})
		repondreJSON(w, http.StatusOK, map[string]any{"projet": p, "reponse": rep})
		return
	}

	var rep map[string]any
	switch p.tours {
	case 1:
		rep = map[string]any{"action": "QUESTION",
			"contenu": "Quelle est la finalité précise attendue, et pour quand ?"}
	case 2:
		rep = map[string]any{"action": "CLARIFICATION",
			"contenu": "Précisez le périmètre : quel livrable concret suffira ?"}
	default:
		p.Ordre = ordreFactice(p.ID, p.Intention)
		p.Etat = etatOrdrePropose
		rep = map[string]any{"action": "PROPOSITION_ORDRE", "ordre": p.Ordre}
		m.journaliser(p, map[string]any{"type": "PROPOSITION_ORDRE", "acteur": p.DirecteurID})
		repondreJSON(w, http.StatusOK, map[string]any{"projet": p, "reponse": rep})
		return
	}
	m.journaliser(p, map[string]any{"type": "TOUR_DIRECTEUR",
		"acteur": p.DirecteurID, "reponse": rep["action"], "contenu": rep["contenu"]})
	repondreJSON(w, http.StatusOK, map[string]any{"projet": p, "reponse": rep})
}

func (m *moteurDemo) retourDialogue(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		Motif string `json:"motif"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if p.Etat != etatOrdrePropose && p.Etat != etatOrdreQualifie {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "retour au dialogue requis depuis ORDRE_PROPOSE ou ORDRE_QUALIFIE, pas depuis "+p.Etat)
		return
	}
	p.Etat = etatDialogue
	p.tours = 0 // le script du directeur repart depuis la reprise du dialogue
	m.journaliser(p, map[string]any{"type": "RETOUR_DIALOGUE", "acteur": "pilote", "motif": req.Motif})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) qualifier(w http.ResponseWriter, p *projetDemo) {
	if p.Ordre == nil {
		repondreErreur(w, http.StatusUnprocessableEntity, "ORDRE_ABSENT", "aucun ordre proposé à qualifier")
		return
	}
	if p.Etat != etatOrdrePropose {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "qualifier requis depuis ORDRE_PROPOSE, pas depuis "+p.Etat)
		return
	}
	p.Version++
	idn := p.Ordre["identification"].(map[string]any)
	idn["version"] = fmt.Sprintf("v%d", p.Version)
	p.EmpreinteOrdre = empreinteOrdreFactice(p.Ordre)
	p.Etat = etatOrdreQualifie
	m.journaliser(p, map[string]any{"type": "QUALIFICATION",
		"version": idn["version"], "empreinte": p.EmpreinteOrdre})

	// M-COORD-API-MISTRAL-01 : étape "critique" de l'itinéraire (si au
	// moins un moteur activé), puis escalade Premium bornée à UNE
	// reprise (étape "revision") si la critique juge l'ordre insuffisant.
	if m.gw != nil && m.gw.moteursActifs() {
		ordreJSON, _ := json.Marshal(p.Ordre)
		demande := "Voici l'ordre de mission à critiquer (JSON) :\n" + string(ordreJSON) +
			"\nRéponds en JSON STRICT : {\"suffisant\": true ou false, " +
			"\"remarques\": [tableau de chaînes]}. Aucun texte hors du JSON."
		systeme := "Tu es le critique indépendant du logiciel COORD. Tu évalues un ordre " +
			"de mission : clarté de l'objectif, étapes contrôlables, limites et critères " +
			"de réception vérifiables. Tu réponds en JSON strict, en français."
		res, err := m.appelRole(p, p.ControleurID, "critique", systeme, demande)
		if err != nil {
			repondreErreur(w, err.Statut, err.Code, err.Motif)
			return
		}
		var verdict struct {
			Suffisant bool     `json:"suffisant"`
			Remarques []string `json:"remarques"`
		}
		critiqueOK := false
		t := strings.TrimSpace(res.Texte)
		if debut := strings.Index(t, "{"); debut >= 0 {
			if fin := strings.LastIndex(t, "}"); fin > debut {
				if json.Unmarshal([]byte(t[debut:fin+1]), &verdict) == nil {
					critiqueOK = true
				}
			}
		}
		if critiqueOK {
			p.Critique = map[string]any{"suffisant": verdict.Suffisant, "remarques": verdict.Remarques}
		} else {
			p.Critique = map[string]any{"suffisant": true, "remarques": []string{}}
		}
		m.journaliser(p, map[string]any{"type": "CRITIQUE", "acteur": p.ExecutantID,
			"suffisant": p.Critique["suffisant"]})
		if critiqueOK && !verdict.Suffisant && p.Niveau == "premium" && !p.escalade {
			// Escalade Premium : UNE seule reprise de rédaction par
			// mission (étape "revision"), comptée au journal.
			demandeRev := "L'ordre de mission suivant a été jugé insuffisant par la critique.\n" +
				"Remarques de la critique : " + strings.Join(verdict.Remarques, " ; ") +
				"\nOrdre actuel (JSON) :\n" + string(ordreJSON) +
				"\nProduis l'ordre corrigé en JSON STRICT avec UNIQUEMENT les clés : " +
				"\"etat_des_lieux\", \"objectif\", \"etapes\", \"limites\", \"livrable\", " +
				"\"criteres_reception\". Aucun texte hors du JSON."
			res2, err2 := m.appelRole(p, p.RedacteurID, "revision", systemeRedacteur, demandeRev)
			if err2 != nil {
				repondreErreur(w, err2.Statut, err2.Code, err2.Motif)
				return
			}
			enrichirOrdre(p.Ordre, res2.Texte)
			p.Version++
			idn["version"] = fmt.Sprintf("v%d", p.Version)
			p.EmpreinteOrdre = empreinteOrdreFactice(p.Ordre)
			p.escalade = true
			m.journaliser(p, map[string]any{"type": "ESCALADE_PREMIUM", "acteur": p.DirecteurID,
				"version": idn["version"]})
		}
	}
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) fixerDevis(w http.ResponseWriter, p *projetDemo) {
	if p.Ordre == nil {
		repondreErreur(w, http.StatusUnprocessableEntity, "ORDRE_ABSENT", "aucun ordre : le devis dérive de l'ordre (D8)")
		return
	}
	etapes := []string{}
	for _, e := range p.Ordre["etapes"].([]map[string]any) {
		etapes = append(etapes, e["nom"].(string))
	}
	p.Devis = map[string]any{
		"etapes": etapes, "livrable": p.Ordre["livrable"], "paiement_reel": false,
	}
	m.journaliser(p, map[string]any{"type": "DEVIS", "derive_ordre": true, "paiement_reel": false})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) accorderDevis(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		Decision string `json:"decision"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if p.Devis == nil {
		repondreErreur(w, http.StatusUnprocessableEntity, "ORDRE_ABSENT", "aucun devis établi : fixer le devis d'abord (D8)")
		return
	}
	if strings.TrimSpace(req.Decision) == "" {
		repondreErreur(w, http.StatusBadRequest, "JETON_PILOTE_ABSENT", "décision explicite requise (accord ou refus)")
		return
	}
	p.AccordDevis = strings.EqualFold(strings.TrimSpace(req.Decision), "ACCORD")
	m.journaliser(p, map[string]any{"type": "ACCORD_DEVIS", "acteur": "pilote",
		"decision": strings.ToUpper(strings.TrimSpace(req.Decision)), "paiement_reel": false})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) validerPilote(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		JetonAction string `json:"jeton_action"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if strings.TrimSpace(req.JetonAction) == "" {
		repondreErreur(w, http.StatusBadRequest, "JETON_PILOTE_ABSENT",
			"jeton d'action pilote requis : la validation est un acte explicite")
		return
	}
	if p.EmpreinteOrdre == "" {
		repondreErreur(w, http.StatusUnprocessableEntity, "ORDRE_ABSENT", "aucun ordre qualifié à valider")
		return
	}
	if p.Etat != etatOrdreQualifie {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "validation requise depuis ORDRE_QUALIFIE, pas depuis "+p.Etat)
		return
	}
	p.Etat = etatValide
	m.journaliser(p, map[string]any{"type": "VALIDATION", "acteur": "pilote", "empreinte": p.EmpreinteOrdre})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) publier(w http.ResponseWriter, p *projetDemo) {
	if p.Etat != etatValide {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "publication requise depuis VALIDE, pas depuis "+p.Etat)
		return
	}
	p.Etat = etatPublie
	m.journaliser(p, map[string]any{"type": "PUBLICATION", "acteur": "pilote"})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) transmettre(w http.ResponseWriter, p *projetDemo) {
	if p.Etat == etatTransmis {
		repondreErreur(w, http.StatusConflict, "OPERATION_DEJA_EFFECTUEE", "transmission déjà effectuée")
		return
	}
	if p.Etat != etatPublie {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "transmission requise depuis PUBLIE, pas depuis "+p.Etat)
		return
	}
	p.Etat = etatTransmis
	m.journaliser(p, map[string]any{"type": "TRANSMISSION", "acteur": "pilote",
		"executant": p.ExecutantID, "issue_fille": p.ID + "-EXEC"})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) fixerCadrage(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req map[string]any
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if p.Etat == etatAbandonne || p.Etat == etatTransmis {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "cadrage impossible depuis "+p.Etat)
		return
	}
	p.Cadrage = req
	m.journaliser(p, map[string]any{"type": "CADRAGE", "acteur": "pilote", "gratuit": true})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) deposerDocument(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	var req struct {
		Nom     string `json:"nom"`
		Contenu string `json:"contenu"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	nom := strings.TrimSpace(req.Nom)
	if nom == "" || strings.Contains(nom, "/") || strings.Contains(nom, "\\") ||
		nom == "." || nom == ".." {
		repondreErreur(w, http.StatusBadRequest, "DOCUMENT_INVALIDE", "nom de document interdit : "+nom)
		return
	}
	if p.Etat == etatTransmis {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE", "dépôt impossible depuis "+p.Etat)
		return
	}
	sum := sha256.Sum256([]byte(req.Contenu))
	p.documents = append(p.documents, nom)
	p.ContexteOctets += len(req.Contenu)
	m.journaliser(p, map[string]any{"type": "DEPOT_DOCUMENT", "nom": nom,
		"empreinte": hex.EncodeToString(sum[:])})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) missionFille(w http.ResponseWriter, p *projetDemo) {
	if p.Etat != etatTransmis {
		repondreErreur(w, http.StatusNotFound, "PROJET_INCONNU",
			"aucune mission fille : le projet n'est pas transmis")
		return
	}
	// M-COORD-CREATION-01 : réceptionnaire = Contrôleur désigné à la
	// création, exécutant = Rédacteur (repli sur le binôme historique
	// pour les missions sans connecteurs), plus l'état du cycle
	// soumission/réception (revision, empreinte, verdict).
	receptionnaire := p.ControleurID
	if receptionnaire == "" {
		receptionnaire = "openai-recep"
	}
	executant := p.RedacteurID
	if executant == "" {
		executant = p.ExecutantID
	}
	reponse := map[string]any{
		"issue": p.ID + "-EXEC", "etat": "EN_COURS",
		"executant": executant, "receptionnaire": receptionnaire,
		"roles": map[string][]string{
			"EXECUTANT":      {"executer", "soumettre", "acker"},
			"RECEPTIONNAIRE": {"recevoir"},
			"PILOTE":         {"cloturer"},
		},
		"empreinte_ordre":   p.EmpreinteOrdre,
		"type":              p.Type,
		"revision_soumise":  p.RevisionSoumise,
		"empreinte_preuves": p.EmpreintePreuves,
	}
	if p.Verdict != nil {
		reponse["verdict"] = p.Verdict
	}
	repondreJSON(w, http.StatusOK, reponse)
}

// filleSoumettre (M-COORD-CREATION-01) : dépôt du livrable par le
// Rédacteur depuis TRANSMIS. Chaque soumission incrémente la révision,
// recalcule l'empreinte des preuves (livrable + preuves) et RÉINITIALISE
// le verdict : une réception idempotente ne peut pas valoir pour la
// nouvelle révision.
func (m *moteurDemo) filleSoumettre(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Etat != etatTransmis {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"soumission requise depuis TRANSMIS, pas depuis "+p.Etat)
		return
	}
	var req struct {
		Livrable string `json:"livrable"`
		Preuves  string `json:"preuves"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	if strings.TrimSpace(req.Livrable) == "" {
		repondreErreur(w, http.StatusBadRequest, "LIVRABLE_VIDE",
			"livrable soumis vide interdit")
		return
	}
	p.RevisionSoumise++
	p.LivrableSoumis = req.Livrable
	sum := sha256.Sum256([]byte(req.Livrable + "\x00" + req.Preuves))
	p.EmpreintePreuves = hex.EncodeToString(sum[:])
	p.Verdict = nil
	m.journaliser(p, map[string]any{"type": "SOUMISSION_LIVRABLE", "acteur": p.RedacteurID,
		"revision": p.RevisionSoumise, "empreinte_preuves": p.EmpreintePreuves})
	repondreJSON(w, http.StatusOK, p)
}

// filleReception (M-COORD-CREATION-01) : réception indépendante du
// livrable par le Contrôleur. Idempotente pour la révision courante ;
// le verdict est produit par le connecteur du Contrôleur (étape
// critique) si des moteurs sont actifs, sinon par le fallback
// déterministe : A_CORRIGER si livrable ou empreinte absent, ACCEPTE
// sinon (fail-closed, aucun faux succès).
func (m *moteurDemo) filleReception(w http.ResponseWriter, r *http.Request, p *projetDemo) {
	if p.Etat != etatTransmis {
		repondreErreur(w, http.StatusConflict, "ACTION_INTERDITE",
			"réception requise depuis TRANSMIS, pas depuis "+p.Etat)
		return
	}
	// Idempotence : même révision, même verdict, pas de nouvel appel.
	if p.Verdict != nil {
		if rev, ok := p.Verdict["revision"].(int); ok && rev == p.RevisionSoumise {
			repondreJSON(w, http.StatusOK, p)
			return
		}
	}
	verdict := "ACCEPTE"
	remarques := []string{}
	if strings.TrimSpace(p.LivrableSoumis) == "" || strings.TrimSpace(p.EmpreintePreuves) == "" {
		verdict = "A_CORRIGER"
		remarques = []string{"livrable ou empreinte de preuves absents"}
	} else if m.gw != nil && m.gw.moteursActifs() {
		demande := "Livrable soumis par le rédacteur :\n" + p.LivrableSoumis +
			"\nEmpreinte des preuves (sha256) : " + p.EmpreintePreuves
		if p.Ordre != nil {
			demande += "\nCritères de réception de l'ordre : " + fmt.Sprint(p.Ordre["criteres_reception"])
		}
		demande +=
			"\nRéponds en JSON STRICT : {\"verdict\": \"ACCEPTE\" ou \"A_CORRIGER\", " +
				"\"remarques\": [tableau de chaînes]}. Aucun texte hors du JSON."
		systeme := "Tu es le contrôleur indépendant du logiciel COORD. Tu évalues le " +
			"livrable d'une mission fille : complétude, conformité aux critères de " +
			"réception, preuves vérifiables. Tu réponds en JSON strict, en français."
		res, err := m.appelRole(p, p.ControleurID, "critique", systeme, demande)
		if err != nil {
			repondreErreur(w, err.Statut, err.Code, err.Motif)
			return
		}
		var v struct {
			Verdict   string   `json:"verdict"`
			Remarques []string `json:"remarques"`
		}
		t := strings.TrimSpace(res.Texte)
		if debut := strings.Index(t, "{"); debut >= 0 {
			if fin := strings.LastIndex(t, "}"); fin > debut {
				if json.Unmarshal([]byte(t[debut:fin+1]), &v) == nil && strings.TrimSpace(v.Verdict) != "" {
					verdict = strings.ToUpper(strings.TrimSpace(v.Verdict))
					if v.Remarques != nil {
						remarques = v.Remarques
					}
				}
			}
		}
		if verdict != "ACCEPTE" && verdict != "A_CORRIGER" {
			verdict = "A_CORRIGER"
		}
	}
	p.Verdict = map[string]any{
		"verdict": verdict, "remarques": remarques,
		"revision": p.RevisionSoumise, "empreinte_preuves": p.EmpreintePreuves,
		"instant_utc": maintenantDemo(), "controleur": p.ControleurID,
	}
	m.journaliser(p, map[string]any{"type": "RECEPTION_LIVRABLE", "acteur": p.ControleurID,
		"verdict": verdict, "revision": p.RevisionSoumise})
	repondreJSON(w, http.StatusOK, p)
}

func (m *moteurDemo) obtenirOrdre(w http.ResponseWriter, p *projetDemo) {
	if p.Ordre == nil {
		repondreErreur(w, http.StatusUnprocessableEntity, "ORDRE_ABSENT", "aucun ordre")
		return
	}
	repondreJSON(w, http.StatusOK, map[string]any{
		"ordre": p.Ordre, "version": p.Version, "empreinte": p.EmpreinteOrdre,
	})
}

func (m *moteurDemo) servirJournal(w http.ResponseWriter, p *projetDemo) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	m.majEtat(func() {
		for _, e := range p.journal {
			b, err := json.Marshal(e)
			if err != nil {
				continue
			}
			_, _ = w.Write(append(b, '\n'))
		}
	})
}

// donneesExport : lecture du projet pour l'export du dossier de sortie
// (option A, M-COORD-DRIVE-01). Accesseur ADDITIF, sous mutex : aucun
// comportement du moteur n'est modifié.
func (m *moteurDemo) donneesExport(id string) (donneesExport, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.projets[id]
	if !ok {
		return donneesExport{}, &erreurDrive{code: "DRIVE_ERREUR",
			motif: "projet inconnu : " + id}
	}
	var sortie donneesExport
	m.majEtat(func() {
		var journal bytes.Buffer
		for _, e := range p.journal {
			if b, err := json.Marshal(e); err == nil {
				journal.Write(b)
				journal.WriteByte('\n')
			}
		}
		sortie = donneesExport{
			Cadrage:   p.Cadrage,
			Ordre:     p.Ordre,
			Version:   p.Version,
			Empreinte: p.EmpreinteOrdre,
			Devis:     p.Devis,
			Journal:   journal.Bytes(),
		}
	})
	return sortie, nil
}

// niveauxNouveaux : libellés informatifs de la spec v1.1 §7.2,
// acceptés à la création en plus des valeurs historiques.
var niveauxNouveaux = map[string]bool{"essai": true, "analyse": true, "excellent": true}

// niveauTechnique : normalise un niveau vers l'itinéraire technique
// historique (essai→essentiel, analyse→avance, excellent→premium).
// Les niveaux restent purement informatifs côté client (spec v1.1
// §7.2) ; aucune migration de base n'est nécessaire.
func niveauTechnique(n string) string {
	switch n {
	case "essai":
		return "essentiel"
	case "analyse":
		return "avance"
	case "excellent":
		return "premium"
	}
	return n
}

// niveauCanon : correspondance arrière À LA LECTURE : les anciens
// niveaux stockés (essentiel/avance/premium) s'affichent avec les
// nouveaux libellés informatifs (spec v1.1 §7.2).
func niveauCanon(n string) string {
	switch n {
	case "essentiel":
		return "essai"
	case "avance":
		return "analyse"
	case "premium":
		return "excellent"
	}
	return n
}

// MarshalJSON : le niveau servi au client est TOUJOURS le libellé
// informatif courant, quelle que soit la valeur historique stockée.
func (p projetDemo) MarshalJSON() ([]byte, error) {
	type projetDemoAlias projetDemo
	q := projetDemoAlias(p)
	q.Niveau = niveauCanon(q.Niveau)
	return json.Marshal(q)
}

// repondreJSON / repondreErreur / lireJSON : parité avec le service
// coord-maieutique (mêmes formes {"code","motif"} et mêmes statuts).
func repondreJSON(w http.ResponseWriter, statut int, corps any) {
	b, err := json.Marshal(corps)
	if err != nil {
		http.Error(w, "réponse interne impossible", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statut)
	_, _ = w.Write(b)
}

func repondreErreur(w http.ResponseWriter, statut int, code, motif string) {
	repondreJSON(w, statut, map[string]any{"code": code, "motif": motif})
}

func lireJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(v)
}
