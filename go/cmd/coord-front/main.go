// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// coord-front est le gateway du parcours client COORD (missions
// M-COORD-FRONT-01 puis M-COORD-AUTH-01). Il sert le front statique
// (coord/front) depuis la MÊME ORIGINE que l'API (/api/*), et rien
// d'autre :
//
//   - mode RÉEL : proxy authentifié vers l'instance coord-maieutique
//     loopback du compte ; le token pilote est injecté CÔTÉ SERVEUR,
//     jamais envoyé au navigateur, jamais journalisé ;
//   - mode DÉMO : moteur factice embarqué (mêmes états, mêmes formes
//     JSON que le moteur réel), sans aucun appel externe, 0 € ;
//   - depuis M-COORD-AUTH-01 : connexion Google (OIDC), provisioning
//     automatique des personnes, session glissante 7 jours, Drive de
//     la personne et répertoire dédié par mission.
//
// LOOPBACK UNIQUEMENT (fail closed) : toute adresse non loopback est
// refusée au démarrage. Stdlib uniquement, aucune dépendance tierce.
// Aucun secret dans le code : configuration, comptes et utilisateurs
// vivent dans les fichiers de configuration (chmod 600, hors dépôt ;
// exemple factice dans docs/front.md).
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"coordengine/internal/clients"
)

// compteConf : une entrée = un compte client = une instance
// coord-maieutique loopback (data dir propre) + son token pilote.
// Demo: true bascule ce compte sur le moteur factice embarqué.
// RemoteRclone non vide → adaptateur Drive rclone (mission
// M-COORD-DRIVE-01) ; DossierDrive devient alors le chemin racine
// DANS le remote (sinon : racine du dossier factice local).
type compteConf struct {
	Nom          string `json:"compte"`
	URL          string `json:"url"`
	Token        string `json:"token"`
	Demo         bool   `json:"demo"`
	DossierDrive string `json:"dossier_drive"`

	RemoteRclone           string `json:"remote_rclone"`
	TimeoutRclone          int    `json:"timeout_rclone"`
	ExportSortie           bool   `json:"export_sortie"`
	AutoriserEcritureDrive bool   `json:"autoriser_ecriture_drive"`
}

// timeoutDrive : timeout rclone par appel, clampé.
func (c compteConf) timeoutDrive() time.Duration {
	t := c.TimeoutRclone
	if t <= 0 {
		t = 30
	}
	if t < 5 {
		t = 5
	}
	if t > 120 {
		t = 120
	}
	return time.Duration(t) * time.Second
}

// clientsConf : gestion client SQLite (M-COORD-CLIENT-01). Fail-closed :
// activer exige des tarifs strictement positifs (centimes par million de
// jetons) ; le tarif par requête peut rester à 0. Fichier par défaut :
// clients.db à côté de gateway.json. Essai : les nouveaux clients
// démarrent en statut essai (7 jours / 20 missions, plafond 15 appels).
type clientsConf struct {
	Activer      bool   `json:"activer"`
	Fichier      string `json:"fichier"`
	Essai        bool   `json:"essai"`
	TarifEntree  int    `json:"tarif_entree_centimes_par_million"`
	TarifSortie  int    `json:"tarif_sortie_centimes_par_million"`
	TarifRequete int    `json:"tarif_requete_centimes"`
}

type config struct {
	SecretSession string       `json:"secret_session"`
	InactiviteMin int          `json:"inactivite_min"`
	Comptes       []compteConf `json:"comptes"`
	Google        googleConf   `json:"google"`
	GitHub        githubConf   `json:"github"`
	Moteurs       moteursConf  `json:"moteurs"`
	Metrics       metricsConf  `json:"metrics"`
	Console       consoleConf  `json:"console"`
	// M-COORD-LIMIT-01 (SPEC-LIMIT-01 v0.3) : plafond de connexions
	// simultanees. Nil = absent -> 100 (fail-closed) ; <= 0 -> refus de
	// demarrage. Acte du pilote uniquement (SEC-01).
	PlafondConnexions *int `json:"plafond_connexions"`
	// M-COORD-TARIFS-01 (SPEC-TARIFS-01 v0.2) : grille de prix
	// INDICATIFS du compte (\$/million de jetons). Optionnelle ;
	// absente = aucune fiche, prix marché seuls.
	Tarifs  map[string]tarifCompteConf `json:"tarifs"`
	Clients clientsConf                `json:"clients"`
	// M-COORD-AUTH-EMAIL-01 : connexion par email (lien magique).
	// Fail-closed ; secret SMTP UNIQUEMENT en env COORD_SMTP_CLE.
	Email               emailConf `json:"email"`
	FichierUtilisateurs string    `json:"fichier_utilisateurs"`
	FichierRepertoires  string    `json:"fichier_repertoires"`
	// Fix hermétique 01/12/2026 : dossier de persistance démo. Vide =
	// <config>/../workspace/persist (chemin production inchangé).
	DossierPersist string `json:"dossier_persist"`
	// M-COORD-MODE-LOCAL-DRIVE-01 : répertoire Drive dédié servi à
	// l'IA depuis le VPS (compte de service, fichiers de confiance).
	Drive driveConf `json:"drive"`
}

// gateway : état du serveur. Les moteurs de démo et les adaptateurs
// Drive sont instanciés PAR COMPTE (isolation inter-comptes). La base
// des utilisateurs (M-COORD-AUTH-01) et l'association mission →
// répertoire Drive sont persistées à côté de la configuration.
type gateway struct {
	mu             sync.RWMutex
	cfg            config
	frontDir       string
	dossierPersist string
	demos          map[string]*moteurDemo
	drives         map[string]Dossiers
	exports        map[string]etatExport
	users          *banque
	repertoires    *storeKV
	// M-COORD-CLIENT-01 : base clients SQLite (nil = repli legacy JSON).
	baseClients *clients.Base

	// M-COORD-API-MISTRAL-01 : régime des moteurs IA (relecture à chaud
	// par mtime de gateway.json) et journal de coût atomique 0600.
	// M-COORD-ORPHEUS-01 : section metrics (exposition /metrics) et
	// compteurs Prometheus du chemin moteurs.
	// M-COORD-LIMIT-01 : semaphore de connexions (jetons), plafond
	// resolu et horodatage atomique du dernier rejet 503 (jauge).
	jets         chan struct{}
	plafond      int
	dernierRejet atomic.Int64

	muMoteurs     sync.Mutex
	moteurs       moteursConf
	metrics       metricsConf
	console       consoleConf
	mtimeMoteurs  time.Time
	cheminConfig  string
	cheminJournal string
	cheminTests   string
	muJournal     sync.Mutex
	compteurs     *compteursMoteurs

	// M-COORD-CONNECT-01 : catalogue des connecteurs (source unique,
	// connecteurs.json à côté de gateway.json, relecture à chaud par
	// mtime, fail-closed sur le repli intégré).
	muCatalogue    sync.Mutex
	catalogue      catalogueConf
	mtimeCatalogue time.Time

	// M-COORD-TARIFS-01 : prix indicatifs (section "tarifs" de
	// gateway.json, relecture à chaud par mtime) et cache de la
	// grille publique « marché » (SPEC-TARIFS-01 v0.2 : TTL 1 h,
	// péremption 7 jours, fail-closed, jamais d'erreur remontée).
	muTarifs     sync.Mutex
	tarifsCompte map[string]tarifCompteConf
	mtimeTarifs  time.Time
	grilleMarche map[string]map[string][2]float64

	// M-COORD-MODE-LOCAL-DRIVE-01 : cache mémoire du jeton Drive.
	muDrive            sync.Mutex
	driveJeton         string
	driveExpire        time.Time
	majMarche          time.Time
	enRafraichissement bool

	// M-COORD-API-STATUS-01 : état de la console (anti-doublon des
	// tests et garde-rythme, en mémoire, jamais persisté).
	muConsole          sync.Mutex
	consoleEtatServeur *etatConsole

	// M-COORD-AUTH-EMAIL-01 : file d'envoi asynchrone des liens
	// magiques (nil = section email non armée, aucun envoi).
	fileEmail chan courrielLien
}

func newGateway(cfg config, frontDir, dirConfig string) *gateway {
	fichierUsers := cfg.FichierUtilisateurs
	if fichierUsers == "" {
		fichierUsers = filepath.Join(dirConfig, "utilisateurs.json")
	}
	fichierRep := cfg.FichierRepertoires
	if fichierRep == "" {
		fichierRep = filepath.Join(dirConfig, "repertoires_missions.json")
	}
	var baseClients *clients.Base
	if cfg.Clients.Activer {
		fichierClients := cfg.Clients.Fichier
		if fichierClients == "" {
			fichierClients = filepath.Join(dirConfig, "clients.db")
		}
		bc, errOuvrir := clients.Ouvrir(fichierClients)
		if errOuvrir != nil {
			log.Fatal("coord-front : base clients : ", errOuvrir)
		}
		baseClients = bc
	}
	users, err := nouvelleBanque(fichierUsers, baseClients, cfg.Clients.Essai)
	if err != nil {
		log.Fatal("coord-front : base utilisateurs : ", err)
	}
	stockage, err := nouveauStoreKV(fichierRep)
	if err != nil {
		log.Fatal("coord-front : base répertoires : ", err)
	}
	// Fix hermétique 01/12/2026 : la persistance démo vit à côté du
	// répertoire de config (tests : TempDir hermétique, production :
	// /srv/coord/private/workspace/persist, chemin inchangé).
	dossierPersist := cfg.DossierPersist
	if dossierPersist == "" {
		dossierPersist = filepath.Join(dirConfig, "..", "workspace", "persist")
	}
	plafond, errPlafond := plafondResolu(cfg)
	if errPlafond != nil {
		log.Fatal("coord-front : ", errPlafond)
	}
	g := &gateway{
		cfg:            cfg,
		frontDir:       frontDir,
		jets:           make(chan struct{}, plafond),
		plafond:        plafond,
		demos:          map[string]*moteurDemo{},
		drives:         map[string]Dossiers{},
		exports:        map[string]etatExport{},
		users:          users,
		repertoires:    stockage,
		baseClients:    baseClients,
		moteurs:        cfg.Moteurs,
		metrics:        cfg.Metrics,
		console:        cfg.Console,
		compteurs:      nouveauxCompteursMoteurs(),
		tarifsCompte:   cfg.Tarifs,
		cheminJournal:  filepath.Join(dirConfig, journalMoteurFichier),
		cheminTests:    filepath.Join(dirConfig, testsMoteurFichier),
		dossierPersist: dossierPersist,
	}
	_ = os.MkdirAll(dossierPersist, 0750)
	for _, c := range cfg.Comptes {
		if c.Demo {
			g.demos[c.Nom] = nouveauMoteurDemo(g, c.Nom)
		}
		switch {
		case c.RemoteRclone != "":
			g.drives[c.Nom] = nouveauDossierRclone(
				c.RemoteRclone, c.DossierDrive, c.timeoutDrive())
		case c.DossierDrive != "":
			g.drives[c.Nom] = nouveauDossierFactice(c.DossierDrive)
		}
	}
	// M-COORD-AUTH-EMAIL-01 : worker d'envoi (unique goroutine ; la
	// file est créée seulement si la section est entièrement armée).
	g.demarrerEmail()
	return g
}

// subSession : identité OAuth de la session ("" en connexion manuelle).
// Ne répond jamais : simple lecture du cookie.
func (g *gateway) subSession(r *http.Request) string {
	cookie, err := r.Cookie(cookieSession)
	if err != nil || cookie.Value == "" {
		return ""
	}
	_, sub, _, ok := verifierSession(g.cfg.SecretSession, cookie.Value)
	if !ok {
		return ""
	}
	return sub
}

// compteParNom : recherche dans la configuration (fail-closed : le
// résultat vide n'existe pas dans cfg.Comptes).
func (g *gateway) compteParNom(nom string) compteConf {
	for _, c := range g.cfg.Comptes {
		if c.Nom == nom {
			return c
		}
	}
	return compteConf{}
}

func (g *gateway) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/sante", g.servirSante)
	// M-COORD-VERSION-01 : version en service (lecture publique).
	mux.HandleFunc("GET /api/version", g.servirVersion)
	// M-COORD-TARIFS-01 : prix indicatifs des tokens (public).
	mux.HandleFunc("GET /api/tarifs", g.servirTarifs)
	mux.HandleFunc("GET /api/comptes", g.listerComptes)
	// M-COORD-AUTH-01 : connexion Google et personne.
	mux.HandleFunc("GET /api/auth/google/etat", g.authGoogleEtat)
	mux.HandleFunc("GET /api/auth/google/login", g.authGoogleLogin)
	mux.HandleFunc("GET /api/auth/google/callback", g.authGoogleCallback)
	mux.HandleFunc("GET /api/moi", g.apiMoi)
	// M-COORD-SRC-01 : source GitHub (repos publics).
	mux.HandleFunc("GET /api/auth/github/etat", g.authGithubEtat)
	mux.HandleFunc("GET /api/auth/github/login", g.authGithubLogin)
	mux.HandleFunc("GET /api/auth/github/callback", g.authGithubCallback)
	// M-COORD-AUTH-EMAIL-01 : connexion par email (lien magique).
	mux.HandleFunc("GET /api/auth/email/etat", g.authEmailEtat)
	mux.HandleFunc("POST /api/auth/email/demander", g.authEmailDemander)
	mux.HandleFunc("GET /api/auth/email/valider", g.authEmailValider)
	mux.HandleFunc("GET /api/github/repos", g.githubRepos)
	// M-COORD-AUTH-02 : partage du repo de travail via token
	// fine-grained (missions en PR, un répertoire par mission).
	mux.HandleFunc("GET /api/github/partage", g.githubPartageEtat)
	mux.HandleFunc("POST /api/github/partage", g.githubPartagePoser)
	mux.HandleFunc("DELETE /api/github/partage", g.githubPartageSupprimer)
	mux.HandleFunc("POST /api/github/mission", g.githubMissionCreer)
	mux.HandleFunc("POST /api/github/pousser", g.githubPousser)
	mux.HandleFunc("GET /api/github/arbre", g.githubArbre)
	mux.HandleFunc("GET /api/github/pr", g.githubPrEtat)
	mux.HandleFunc("POST /api/connexion", g.connexion)
	mux.HandleFunc("POST /api/deconnexion", g.deconnexion)
	mux.HandleFunc("GET /api/session", g.infoSession)

	// M-COORD-USERS-01 : historique utilisateur, journal (gestionnaire), quota demo.
	mux.HandleFunc("GET /api/utilisateur/historique", g.apiUtilisateurHistorique)
	mux.HandleFunc("GET /api/console/journal", g.apiConsoleJournal)
	mux.HandleFunc("POST /api/console/quota-demo", g.apiConsoleQuotaDemo)
	mux.HandleFunc("/api/drive/", g.apiDrive)
	// M-COORD-ORPHEUS-01 : exposition Prometheus (fail-closed, token).
	mux.HandleFunc("GET /metrics", g.servirMetrics)
	// M-COORD-API-STATUS-01 : console de supervision (admin uniquement).
	mux.HandleFunc("GET /api/console/etat", g.consoleEtat)
	mux.HandleFunc("POST /api/console/test", g.consoleTest)

	// M-COORD-MODE-LOCAL-UPLOAD-01 : étude sur répertoire (page /modelocal).
	mux.HandleFunc("POST /api/modelocal/etude", g.servirModeLocalEtude)
	// M-COORD-MODE-LOCAL-ENTRETIEN-01 : discussion de cadrage libre.
	mux.HandleFunc("POST /api/modelocal/entretien", g.servirModeLocalEntretien)
	// M-COORD-MODE-LOCAL-VALID-01 : scan serveur du répertoire local
	// (validation d'accessibilité pour l'IA, 0 EUR, aucun appel moteur).
	mux.HandleFunc("POST /api/modelocal/scan", g.servirModeLocalScan)
	// M-COORD-MODE-LOCAL-DRIVE-01 : répertoire Drive servi au VPS.
	mux.HandleFunc("POST /api/modelocal/drive/scan", g.servirModeLocalDriveScan)
	mux.HandleFunc("POST /api/modelocal/etude-drive", g.servirModeLocalEtudeDrive)
	mux.HandleFunc("GET /api/console/historique-tests", g.consoleHistorique)
	// M-COORD-CLIENT-01 : gestion client (admin uniquement).
	mux.HandleFunc("GET /api/console/clients", g.consoleClients)
	mux.HandleFunc("POST /api/console/clients/action", g.consoleClientsAction)
	mux.HandleFunc("/api/projets", g.apiProjets)
	mux.HandleFunc("/api/projets/", g.apiProjets)
	// Le front statique en dernier : tout chemin non-API reconnu
	// M-COORD-SEO-01 : routes SPA (History API) servies par servirFront
	// (index.html pour les navigateurs, HTML rendu pour les crawlers) ;
	// fichiers statiques inchangés (assets, robots.txt, sitemap.xml).
	mux.HandleFunc("/", g.servirFront)
	// M-COORD-LIMIT-01 : le limiteur enveloppe tout le routeur (premier
	// middleware, avant l'authentification, non contournable).
	return g.limitateur(mux)
}

func (g *gateway) servirSante(w http.ResponseWriter, r *http.Request) {
	repondreJSON(w, http.StatusOK, map[string]any{"etat": "ok"})
}

// listerComptes : expose UNIQUEMENT les noms publics des comptes
// (écran de connexion). Jamais d'URL, jamais de token.
func (g *gateway) listerComptes(w http.ResponseWriter, r *http.Request) {
	noms := []string{}
	for _, c := range g.cfg.Comptes {
		noms = append(noms, c.Nom)
	}
	repondreJSON(w, http.StatusOK, map[string]any{"comptes": noms})
}

// apiProjets : point d'entrée unique du parcours. Session obligatoire,
// puis aiguillage démo (moteur factice embarqué) ou réel (proxy vers
// l'instance du compte avec injection du token pilote).
func (g *gateway) apiProjets(w http.ResponseWriter, r *http.Request) {
	c, ok := g.compteSession(w, r)
	if !ok {
		return
	}
	sub := g.subSession(r)
	// M-COORD-USERS-02 (pilote 09/12/2026) : la page Missions est
	// OUVERTE en lecture discrete a tous les comptes connectes :
	// liste + resume (id, etat, type, instant_utc) uniquement, le
	// front pose le badge « reservee aux clients ». Tout le reste
	// (creation, cadrage, transmission, suppression, detail complet)
	// exige toujours le role gestionnaire : controle serveur,
	// fail-closed, jamais le front seul.
	resumeSeul := false
	if sub != "" && !c.Demo && !g.estGestionnaire(sub) {
		if !(r.Method == http.MethodGet &&
			(r.URL.Path == "/api/projets" ||
				strings.HasPrefix(r.URL.Path, "/api/projets/"))) {
			repondreErreur(w, http.StatusForbidden, "ROLE_INSUFFISANT",
				"missions : lecture seule (reservee aux clients), action reservee au gestionnaire")
			return
		}
		resumeSeul = true
	}
	// M-COORD-USERS-01 (spec s6, Q3) : quota demo par compte, decompte
	// serveur UNIQUEMENT sur creation demo. Fail-closed : aucune provision
	// -> aucun essai. Le gestionnaire n'est pas soumis au quota.
	// M-COORD-CLIENT-01 : création de mission = point de bornage de
	// l'essai (fenêtre 7 jours, quota 20 missions), fail-closed sur
	// les erreurs inattendues, tolérant aux clients non encore
	// provisionnés dans la base (écriture au fil d'eau à la connexion).
	// M-COORD-CLIENT-02 : la mission n'est comptée qu'une fois la
	// création EFFECTIVEMENT réussie (201) ; un corps invalide, un
	// identifiant déjà pris ou un niveau inconnu ne consomment plus de
	// quota d'essai.
	compter := false
	if g.baseClients != nil && sub != "" &&
		r.Method == http.MethodPost && r.URL.Path == "/api/projets" {
		if cl, err := g.baseClients.ParSub(sub); err == nil {
			// M-COORD-CLIENT-02 : suspension et statut terminal du
			// client appliqués À L'EXÉCUTION (avant, seul l'essai était
			// borné : un client suspendu pouvait encore créer).
			switch cl.Statut {
			case clients.StatutSuspendu:
				repondreErreur(w, http.StatusForbidden, "CLIENT_SUSPENDU",
					"client suspendu par le pilote")
				return
			case clients.StatutTermine:
				repondreErreur(w, http.StatusForbidden, "CLIENT_TERMINE",
					"compte client terminé")
				return
			}
			if err := g.baseClients.VerifierEssai(sub); err != nil {
				switch {
				case errors.Is(err, clients.ErrEssaiExpire):
					repondreErreur(w, http.StatusConflict, "ESSAI_EXPIRE",
						"essai expiré (fenêtre 7 jours écoulée)")
				case errors.Is(err, clients.ErrEssaiMissionsEpuisees):
					repondreErreur(w, http.StatusConflict, "ESSAI_MISSIONS_EPUISEES",
						"quota d'essai atteint (20 missions)")
				default:
					repondreErreur(w, http.StatusInternalServerError, "INTERNE", err.Error())
				}
				return
			}
			compter = true
		}
	}
	// M-COORD-USERS-01 (spec s6, Q3) : quota demo par compte, refuse
	// AVANT validation/creation si epuise. Fail-closed : aucune provision
	// -> aucun essai. Le gestionnaire n'est pas soumis au quota. La
	// consommation effective n'a lieu qu'APRES une creation reussie.
	if sub != "" && c.Demo && r.Method == http.MethodPost && r.URL.Path == "/api/projets" &&
		!g.estGestionnaire(sub) && g.baseClients != nil {
		if n, cible, err := g.baseClients.EtatQuotaDemo(sub); err == nil && (cible <= 0 || n >= cible) {
			repondreErreur(w, http.StatusTooManyRequests, "QUOTA_DEMO_EPUISE",
				"quota de 20 essais demo atteint (reinitialisation : gestionnaire)")
			return
		}
	}
	// M-COORD-CREATION-01 (R6) : validation fail-closed de la création
	// AVANT l'aiguillage démo/réel (le proxy réel reçoit donc lui aussi
	// un corps déjà validé ; une mission invalide ne consomme aucun
	// quota d'essai ni aucun appel moteur).
	if r.Method == http.MethodPost && r.URL.Path == "/api/projets" {
		if !g.validerCreationMission(w, r) {
			return
		}
	}
	// M-COORD-CREATION-03 (D8, V6) : cadrage SANS dossiers = mission
	// en chat. Zéro chemin dossier_* est accepté (aucune source, aucun
	// appel Drive/GitHub) ; un seul chemin est rejeté 400
	// DOSSIERS_INCOHERENTS ; deux chemins suivent la voie existante
	// (vérifications et homogénéité inchangées).
	if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/cadrage") {
		if !g.validerCadrageMission(w, r) {
			return
		}
	}
	// M-COORD-CLIENT-02 : capteur de statut pour ne compter que les
	// créations réussies (délégation Flusher conservée pour le proxy).
	ws := &reponseStatut{ResponseWriter: w, statut: http.StatusOK}
	func() {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/transmettre") &&
			g.exportActif(c) {
			g.servirTransmission(ws, r, c)
			return
		}
		if c.Demo {
			demo := g.demos[c.Nom]
			if demo == nil {
				repondreErreur(ws, http.StatusInternalServerError, "INTERNE", "moteur démo absent pour "+c.Nom)
				return
			}
			demo.servir(ws, r, sub)
			return
		}
		// M-COORD-USERS-02 : lecture discrete filtree cote serveur.
		if resumeSeul {
			g.proxifierResume(ws, r, c)
			return
		}
		g.proxifier(ws, r, c)
	}()
	if compter && ws.statut == http.StatusCreated {
		if _, err := g.baseClients.IncrementerMissions(sub); err != nil {
			log.Printf("coord-front : comptage mission client %s : %v", sub, err)
		}
		// M-COORD-USERS-01 : l'essai demo n'est consomme qu'en cas de
		// creation reussie (page Demo uniquement, gestionnaire exclus).
		if c.Demo && sub != "" && !g.estGestionnaire(sub) {
			if err := g.baseClients.ConsommerEssaiDemo(sub); err != nil {
				log.Printf("coord-front : consommation quota demo %s : %v", sub, err)
			}
		}
	}
}

// -------------------------------------------------------------------
// M-COORD-CREATION-01 : validation fail-closed de la création (R6).
// Type de mission, nom, binôme de connecteurs. La validation se fait
// dans le gateway, AVANT l'aiguillage démo/réel : une création
// invalide ne consomme ni quota d'essai ni appel moteur, et le proxy
// réel reçoit un corps déjà validé.
// -------------------------------------------------------------------

// typesMissionConnus : types métiers proposés à la création (spec v0.2).
// M-COORD-BAR-01 : « bar » = Bar des IA (3 à 5 connecteurs discutent
// d'un thème, aucun binôme contrôleur/rédacteur).
var typesMissionConnus = map[string]bool{"chat": true, "codage": true, "document": true, "bar": true, "atelier": true, "resolution": true}

// reNomMission : identifiant de mission, 24 caractères maximum,
// alphanumérique en tête, puis lettres, chiffres, point, tiret bas
// et tiret (spec R6). Directive pilote 01/12/2026 (tour 3) : le nom
// de mission REPREND la limite R6 ; le sujet de discussion entre les
// IA (champ séparé, 96 caractères) est envoyé comme intention.
var reNomMission = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,23}$`)

// nomBarValable (M-COORD-DEMO-06/10, pilote 03/12/2026) : pour les
// types bar et document, le nom (« Nom du thème » / « Nom de
// l'analyse ») est LIBRE, 16 caractères maximum.
// Seule contrainte technique incompressible (le nom sert de nom de
// fichier de persistance) : ni séparateur de chemin, ni caractère
// de contrôle — même règle que idPersistValable (demo_persist.go).
func nomBarValable(nom string) bool {
	r := []rune(nom)
	if len(r) == 0 || len(r) > 16 {
		return false
	}
	for _, c := range r {
		if c == '/' || c == '\\' || c < 32 {
			return false
		}
	}
	return true
}

// typesAutorisesMission : types de connecteur compatibles avec chaque
// type de mission (R6) — chat (pilote 01/12/2026) : raisonnement et
// généraliste (le codage est EXCLU du parcours débat) ; codage :
// codage et généraliste ; document : raisonnement.
func typesAutorisesMission(typeMission string) map[string]bool {
	switch typeMission {
	case "chat":
		return map[string]bool{"raisonnement": true, "generaliste": true}
	case "document":
		// M-COORD-DEMO-12 (pilote 03/12/2026) : document propose les
		// MÊMES connecteurs que chat (raisonnement + généraliste).
		return map[string]bool{"raisonnement": true, "generaliste": true}
	case "bar":
		// M-COORD-BAR-01 : le bar réunit des connecteurs de
		// raisonnement/généralistes autour d'un thème.
		return map[string]bool{"raisonnement": true, "generaliste": true}
	case "atelier":
		// M-COORD-ATELIER-01 : mêmes connecteurs que le bar.
		return map[string]bool{"raisonnement": true, "generaliste": true}
	}
	return map[string]bool{"codage": true, "generaliste": true}
}

// (M-COORD-CREATION-02) actifStrict est retiré : le statut d'un
// connecteur (actif / non actif) est une INFORMATION affichée par la
// console, jamais un critère bloquant de création. Le fail-closed
// s'applique à l'EXÉCUTION (appelFournisseur refuse proprement un
// fournisseur sans clé : MOTEUR_DESACTIF).

// validerCreationMission : lit TOUT le corps (puis le réinjecte
// intégralement pour l'aiguillage), applique R6 et répond en cas de
// refus. Renvoie vrai quand la création peut continuer.
func (g *gateway) validerCreationMission(w http.ResponseWriter, r *http.Request) bool {
	corps, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	// Le corps est TOUJOURS réinjecté, même en cas de refus : le
	// requête reste traitable par l'appelant comme avant.
	r.Body = io.NopCloser(bytes.NewReader(corps))
	if err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return false
	}
	var req struct {
		ID         string `json:"id"`
		Type       string `json:"type"`
		Controleur string `json:"controleur"`
		Redacteur  string `json:"redacteur"`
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
	}
	if err := json.Unmarshal(corps, &req); err != nil {
		// Corps non JSON : legacy (l'aiguillage répondra comme avant).
		return true
	}
	// Type de mission (vide accepté : missions historiques, compat).
	typeMission := strings.TrimSpace(req.Type)
	if typeMission != "" && !typesMissionConnus[typeMission] {
		repondreErreur(w, http.StatusBadRequest, "TYPE_INVALIDE",
			"type de mission inconnu : "+typeMission)
		return false
	}
	// Nom de mission : regex R6, 24 caractères maximum (pilote tour 3).
	// M-COORD-DEMO-06/10 (pilote 03/12/2026) : pour les types bar et
	// document, le nom (« Nom du thème » / « Nom de l'analyse ») est
	// LIBRE, 16 caractères maximum.
	if nom := strings.TrimSpace(req.ID); nom != "" {
		if typeMission == "bar" || typeMission == "document" || typeMission == "resolution" {
			if !nomBarValable(nom) {
				repondreErreur(w, http.StatusBadRequest, "NOM_INVALIDE",
					"nom invalide (1 à 16 caractères, libre) : "+nom)
				return false
			}
		} else if !reNomMission.MatchString(nom) {
			repondreErreur(w, http.StatusBadRequest, "NOM_INVALIDE",
				"nom de mission invalide (1 à 24 caractères, alphanumérique en tête) : "+nom)
			return false
		}
	}
	// M-COORD-CREATION-02 (pilote) : chaque rôle doit être CONNU et
	// compatible avec le type. Le statut (actif / non actif) est UNE
	// INFORMATION, jamais un critère bloquant : un connecteur non
	// actif reste choisisable (retour non actif -> actif possible).
	// L'exécution reste fail-closed : un appel vers un fournisseur
	// sans clé refuse proprement (MOTEUR_DESACTIVE).
	regime := g.regimeMoteurs()
	fournisseurs := regime.fournisseurs()
	fiches := g.regimeCatalogue().enMap()
	autorises := typesAutorisesMission(typeMission)
	for _, role := range []string{strings.TrimSpace(req.Controleur), strings.TrimSpace(req.Redacteur)} {
		if role == "" {
			continue
		}
		if _, connu := fournisseurs[role]; !connu {
			repondreErreur(w, http.StatusNotFound, "FOURNISSEUR_INCONNU",
				"connecteur inconnu : "+role)
			return false
		}
		if typeMission != "" {
			fiche := fiches[role]
			if fiche.Type != "" && !autorises[fiche.Type] {
				repondreErreur(w, http.StatusBadRequest, "FOURNISSEUR_HORS_TYPE",
					"connecteur "+role+" de type "+fiche.Type+", incompatible avec une mission "+typeMission)
				return false
			}
		}
	}
	// Rôles distincts : un connecteur ne peut pas se contrôler lui-même.
	if c, rd := strings.TrimSpace(req.Controleur), strings.TrimSpace(req.Redacteur); c != "" && c == rd {
		repondreErreur(w, http.StatusConflict, "ROLES_IDENTIQUES",
			"contrôleur et rédacteur doivent être distincts : "+c)
		return false
	}
	// M-COORD-ANALYSE-02 (pilote 06/12) : IA de synthese - CONNUE et
	// DISTINCTE du binome (fail-closed) ; vide = historique.
	if syn := strings.TrimSpace(req.Synthese); syn != "" {
		if _, connu := fournisseurs[syn]; !connu {
			repondreErreur(w, http.StatusNotFound, "SYNTHESE_INCONNUE",
				"connecteur de synthèse inconnu : "+syn)
			return false
		}
		if syn == strings.TrimSpace(req.Controleur) || syn == strings.TrimSpace(req.Redacteur) {
			repondreErreur(w, http.StatusConflict, "SYNTHESE_IDENTIQUE",
				"l'IA de synthèse doit être distincte du binôme : "+syn)
			return false
		}
	}
	// M-COORD-BAR-01 : validation du type « bar » — thème (1 à 200
	// caractères), 3 à 5 participants DISTINCTS et CONNUS, plafond
	// de postes 10..200 (défaut 50). Le bar n'a PAS de binôme :
	// des rôles fournis avec le type bar sont refusés (fail-closed).
	if typeMission == "bar" {
		if strings.TrimSpace(req.Controleur) != "" || strings.TrimSpace(req.Redacteur) != "" {
			repondreErreur(w, http.StatusBadRequest, "BAR_ROLES_REFUSES",
				"le bar réunit des participants (champ participants), pas un binôme contrôleur/rédacteur")
			return false
		}
		if strings.TrimSpace(req.Theme) == "" {
			repondreErreur(w, http.StatusBadRequest, "BAR_THEME_MANQUANT", "thème du bar requis")
			return false
		}
		if len(req.Theme) > 200 {
			repondreErreur(w, http.StatusBadRequest, "BAR_THEME_LONG",
				"thème du bar trop long (200 caractères maximum)")
			return false
		}
		vus := map[string]bool{}
		for _, part := range req.Participants {
			part = strings.TrimSpace(part)
			if part == "" || vus[part] {
				repondreErreur(w, http.StatusBadRequest, "BAR_PARTICIPANTS_INVALIDES",
					"participants invalides : 3 à 5 connecteurs distincts requis")
				return false
			}
			vus[part] = true
		}
		if len(vus) < 3 || len(vus) > 5 {
			repondreErreur(w, http.StatusBadRequest, "BAR_PARTICIPANTS_INVALIDES",
				"participants invalides : 3 à 5 connecteurs distincts requis (reçu "+itoa(len(vus))+")")
			return false
		}
		for part := range vus {
			if _, connu := fournisseurs[part]; !connu {
				repondreErreur(w, http.StatusNotFound, "BAR_PARTICIPANT_INCONNU",
					"connecteur inconnu parmi les participants : "+part)
				return false
			}
		}
		if req.PlafondBar != 0 && (req.PlafondBar < 10 || req.PlafondBar > 200) {
			repondreErreur(w, http.StatusBadRequest, "BAR_PLAFOND_INVALIDE",
				"plafond de postes hors bornes (10 à 200)")
			return false
		}
	}
	// M-COORD-ATELIER-01 : validation du type « atelier » — objectif
	// (thème, 1 à 200 caractères), 2 à 5 participants DISTINCTS et
	// CONNUS, IA de synthèse OBLIGATOIRE parmi les participants. Pas
	// de binôme : des rôles fournis avec le type atelier sont refusés.
	if typeMission == "atelier" {
		if strings.TrimSpace(req.Controleur) != "" || strings.TrimSpace(req.Redacteur) != "" {
			repondreErreur(w, http.StatusBadRequest, "ATELIER_ROLES_REFUSES",
				"l'atelier réunit des participants (champ participants), pas un binôme contrôleur/rédacteur")
			return false
		}
		if strings.TrimSpace(req.Theme) == "" {
			repondreErreur(w, http.StatusBadRequest, "ATELIER_OBJECTIF_MANQUANT", "objectif de l'atelier requis")
			return false
		}
		if len(req.Theme) > 200 {
			repondreErreur(w, http.StatusBadRequest, "ATELIER_OBJECTIF_LONG",
				"objectif trop long (200 caractères maximum)")
			return false
		}
		vusA := map[string]bool{}
		for _, part := range req.Participants {
			part = strings.TrimSpace(part)
			if part == "" || vusA[part] {
				repondreErreur(w, http.StatusBadRequest, "ATELIER_PARTICIPANTS_INVALIDES",
					"participants invalides : 2 à 5 connecteurs distincts requis")
				return false
			}
			vusA[part] = true
		}
		if len(vusA) < 2 || len(vusA) > 5 {
			repondreErreur(w, http.StatusBadRequest, "ATELIER_PARTICIPANTS_INVALIDES",
				"participants invalides : 2 à 5 connecteurs distincts requis (reçu "+itoa(len(vusA))+")")
			return false
		}
		for part := range vusA {
			if _, connu := fournisseurs[part]; !connu {
				repondreErreur(w, http.StatusNotFound, "ATELIER_PARTICIPANT_INCONNU",
					"connecteur inconnu parmi les participants : "+part)
				return false
			}
		}
		// M-COORD-ATELIER-V03-01 (pilote 08/12) : la coordinatrice anime
		// l'atelier, construit et LIVRE le rapport a la cloture ; elle n'est
		// PAS une cliente. Repli compat v0.1 (coordinatrice absente) = IA
		// de synthese parmi les participants.
		synA := strings.TrimSpace(req.Synthese)
		coordA := strings.TrimSpace(req.Coordinatrice)
		if coordA != "" {
			if _, connu := fournisseurs[coordA]; !connu {
				repondreErreur(w, http.StatusNotFound, "ATELIER_COORDINATRICE_INCONNUE",
					"connecteur coordinatrice inconnu : "+coordA)
				return false
			}
			if vusA[coordA] {
				repondreErreur(w, http.StatusConflict, "ATELIER_COORDINATRICE_HORS_CLIENTES",
					"la coordinatrice anime et livre le rapport, elle n'est pas une cliente : "+coordA)
				return false
			}
		} else {
			if synA == "" {
				repondreErreur(w, http.StatusBadRequest, "ATELIER_SYNTHESE_MANQUANTE",
					"l'IA de synthèse (rédige le rapport) est requise")
				return false
			}
			if _, connu := fournisseurs[synA]; !connu {
				repondreErreur(w, http.StatusNotFound, "SYNTHESE_INCONNUE",
					"connecteur de synthèse inconnu : "+synA)
				return false
			}
			if !vusA[synA] {
				repondreErreur(w, http.StatusConflict, "ATELIER_SYNTHESE_HORS_PARTICIPANTS",
					"l'IA de synthèse doit faire partie des participants : "+synA)
				return false
			}
		}
	}
	return true
}

// validerCadrageMission (M-COORD-CREATION-03, D8) : lit TOUT le corps
// (puis le réinjecte intégralement pour l'aiguillage) et applique V6
// sur les chemins dossier_* : zéro chemin = mission en chat (accepté,
// cadrage conduit à partir de l'intention, sans vérifier Drive ni
// GitHub, sans écrire dans ces services) ; un seul chemin = 400
// DOSSIERS_INCOHERENTS ; deux chemins = voie existante inchangée.
// Renvoie vrai quand le cadrage peut continuer.
func (g *gateway) validerCadrageMission(w http.ResponseWriter, r *http.Request) bool {
	corps, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	// Le corps est TOUJOURS réinjecté, même en cas de refus.
	r.Body = io.NopCloser(bytes.NewReader(corps))
	if err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return false
	}
	var req struct {
		DossierEntree string `json:"dossier_entree"`
		DossierSortie string `json:"dossier_sortie"`
	}
	if err := json.Unmarshal(corps, &req); err != nil {
		// Corps non JSON : l'aiguillage répondra comme avant.
		return true
	}
	entree := strings.TrimSpace(req.DossierEntree)
	sortie := strings.TrimSpace(req.DossierSortie)
	if (entree == "") != (sortie == "") {
		repondreErreur(w, http.StatusBadRequest, "DOSSIERS_INCOHERENTS",
			"les dossiers d'entrée et de sortie vont ensemble : donnez les deux ou aucun (mission en chat)")
		return false
	}
	return true
}

// reponseStatut : enveloppe le ResponseWriter pour capturer le statut
// réellement écrit (comptage des créations réussies, M-COORD-CLIENT-02).
type reponseStatut struct {
	http.ResponseWriter
	statut int
}

func (r *reponseStatut) WriteHeader(code int) {
	r.statut = code
	r.ResponseWriter.WriteHeader(code)
}

func (r *reponseStatut) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func main() {
	var configPath, frontDir, addr string
	flag.StringVar(&configPath, "config", "", "fichier de configuration JSON (chmod 600, hors dépôt)")
	flag.StringVar(&frontDir, "front", "front", "dossier du front statique (coord/front)")
	flag.StringVar(&addr, "addr", "127.0.0.1:8080", "adresse d'écoute (loopback uniquement)")
	flag.Parse()

	if configPath == "" {
		log.Fatal("coord-front : -config requis (voir docs/front.md)")
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		log.Fatal("coord-front : lecture config impossible : ", err)
	}
	var cfg config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		log.Fatal("coord-front : configuration invalide : ", err)
	}
	if len(strings.TrimSpace(cfg.SecretSession)) < 16 {
		log.Fatal("coord-front : secret_session trop court (16 caractères minimum)")
	}
	if len(cfg.Comptes) == 0 {
		log.Fatal("coord-front : aucun compte configuré")
	}
	vus := map[string]bool{}
	for _, c := range cfg.Comptes {
		if strings.TrimSpace(c.Nom) == "" {
			log.Fatal("coord-front : compte sans nom")
		}
		if vus[c.Nom] {
			log.Fatal("coord-front : compte dupliqué : ", c.Nom)
		}
		vus[c.Nom] = true
		if c.RemoteRclone != "" {
			if err := validerNomRemote(c.RemoteRclone); err != nil {
				log.Fatal("coord-front : compte ", c.Nom, " : remote rclone invalide")
			}
		}
		if c.Demo {
			continue
		}
		if strings.TrimSpace(c.URL) == "" || strings.TrimSpace(c.Token) == "" {
			log.Fatal("coord-front : compte réel sans url ou token : ", c.Nom)
		}
	}
	// M-COORD-AUTH-01 : fail-closed sur la configuration Google.
	if cfg.Google.Activer {
		if strings.TrimSpace(cfg.Google.ClientID) == "" ||
			strings.TrimSpace(cfg.Google.ClientSecret) == "" {
			log.Fatal("coord-front : google.activer sans client_id/client_secret")
		}
		if strings.TrimSpace(cfg.Google.CompteNouveau) == "" && len(cfg.Google.Correspondance) == 0 {
			log.Fatal("coord-front : google.activer sans compte_nouveau ni correspondance")
		}
		if cfg.Google.CompteNouveau != "" && (compteParNomStatique(cfg, cfg.Google.CompteNouveau) == compteConf{}) {
			log.Fatal("coord-front : google.compte_nouveau inconnu : ", cfg.Google.CompteNouveau)
		}
		for email, compte := range cfg.Google.Correspondance {
			if (compteParNomStatique(cfg, compte) == compteConf{}) {
				log.Fatal("coord-front : correspondance google pour ", email, " : compte inconnu ", compte)
			}
		}
	}
	// M-COORD-SRC-01 : fail-closed sur la configuration GitHub.
	if cfg.GitHub.Activer {
		if strings.TrimSpace(cfg.GitHub.ClientID) == "" ||
			strings.TrimSpace(cfg.GitHub.ClientSecret) == "" {
			log.Fatal("coord-front : github.activer sans client_id/client_secret")
		}
	}
	// M-COORD-API-MISTRAL-01 : fail-closed sur la section moteurs.
	if err := validerMoteurs(cfg.Moteurs); err != nil {
		log.Fatal("coord-front : section moteurs invalide : ", err)
	}
	// M-COORD-CLIENT-01 : fail-closed sur la section clients.
	if cfg.Clients.Activer {
		if cfg.Clients.TarifEntree <= 0 || cfg.Clients.TarifSortie <= 0 {
			log.Fatal("coord-front : clients.activer exige des tarifs entree/sortie strictement positifs")
		}
		if cfg.Clients.TarifRequete < 0 {
			log.Fatal("coord-front : clients.tarif_requete_centimes negatif interdit")
		}
	}
	// M-COORD-ORPHEUS-01 : fail-closed sur la section metrics.
	if cfg.Metrics.Activer && len(strings.TrimSpace(cfg.Metrics.Token)) < 16 {
		log.Fatal("coord-front : metrics.activer exige un token de 16 caractères minimum")
	}
	// M-COORD-AUTH-EMAIL-01 : fail-closed sur la section email. Armée,
	// elle exige hôte, utilisateur et expéditeur, la clé SMTP en env
	// COORD_SMTP_CLE (jamais dans gateway.json) et la base clients
	// active (table liens_email, pré-inscription des adresses).
	if cfg.Email.Activer {
		if strings.TrimSpace(cfg.Email.SMTPHote) == "" ||
			strings.TrimSpace(cfg.Email.SMTPUtilisateur) == "" ||
			strings.TrimSpace(cfg.Email.Expediteur) == "" {
			log.Fatal("coord-front : email.activer exige smtp_hote, smtp_utilisateur et expediteur")
		}
		if cfg.Email.DureeJetonMin < 0 || cfg.Email.DureeJetonMin > 30 {
			log.Fatal("coord-front : email.duree_jeton_min hors bornes (1 à 30 minutes)")
		}
		if !cfg.Clients.Activer {
			log.Fatal("coord-front : email.activer exige clients.activer (table liens_email)")
		}
		if strings.TrimSpace(os.Getenv("COORD_SMTP_CLE")) == "" {
			log.Fatal("coord-front : email.activer exige la variable d'environnement COORD_SMTP_CLE")
		}
	}
	if fi, err := os.Stat(frontDir); err != nil || !fi.IsDir() {
		log.Fatal("coord-front : dossier front introuvable : ", frontDir)
	}

	// Fail closed : loopback uniquement, aucun écouteur public.
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		log.Fatal("coord-front : adresse invalide : ", addr)
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		log.Fatal("coord-front : refus fail-closed, loopback uniquement : ", addr)
	}

	dirConfig := filepath.Dir(configPath)
	g := newGateway(cfg, frontDir, dirConfig)
	g.cheminConfig = configPath
	g.mtimeMoteurs = time.Now()
	srv := &http.Server{
		Addr:    addr,
		Handler: g.routes(),
		// M-COORD-LIMIT-01 : garde-fous serveur (SPEC-LIMIT-01 v0.3 §3).
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      300 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	fmt.Printf("coord-front : écoute loopback %s (front : %s, comptes : %d, google : %t, github : %t, moteurs : %t, clients : %t)\n",
		addr, frontDir, len(cfg.Comptes), g.googleActif(), g.githubActif(), g.moteursActifs(), g.baseClients != nil)
	log.Fatal(srv.ListenAndServe())
}

// compteParNomStatique : contrôle au démarrage, avant l'instanciation.
func compteParNomStatique(cfg config, nom string) compteConf {
	for _, c := range cfg.Comptes {
		if c.Nom == nom {
			return c
		}
	}
	return compteConf{}
}
