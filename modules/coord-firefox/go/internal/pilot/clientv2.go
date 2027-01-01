// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Passerelle client v2 (M-COORD-MISSIONS-LIVRAISON-01, issue #266) : routes
// /api/client/v2/* pour la livraison locale des resultats de mission.
// Authentification par jeton client DEDIE (X-Coord-Client-Token), distinct du
// jeton de console du pilote et du jeton du pont LLM (garde cote serveur).
// Le jeton est verifie a CHAQUE requete (comparaison a longueur fixe) : la
// revocation s'obtient par rotation (redemarrage avec un nouveau jeton).
// La passerelle assure seule le raccordement autorise a COORD Manager sur
// loopback (adresse + jeton Manager fournis au demarrage, jamais au client).
// Registre persistant (JSON, ecriture atomique) : instances, cles
// d'idempotence, manifestes, etats de livraison et recus. Toute instance encore
// EN_COURS au redemarrage devient INTERROMPUE : aucune relance automatique,
// aucun nouvel appel LLM. A expiration (available_at + retention), les
// transferts sont interrompus (nouvelles lectures refusees 410) et les
// fichiers purges. L'accuse exige exactement tous les fichiers du manifeste
// publie ; la purge n'intervient qu'apres un accuse complet et verifie, et
// un accuse repete est idempotent via le recu minimal conserve.
package pilot

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	// versionContratClientV2 : version du contrat de livraison.
	versionContratClientV2 = "2"
	// matriceMissionA : seule matrice servie en v2 a ce stade.
	matriceMissionA = "mission-a"
	// nomFichiersResultat : fichiers produits par Mission A, servis un par un
	// au Manager (noms constants, jamais de chemin fourni par l'appelant).
	nomFichiersResultat = "livraison-v2"
	// tailleFichierMax : borne dure d'un fichier de livraison (16 Mio).
	tailleFichierMax = 16 << 20
	// retentionDefautV2 : 24 h de retention des fichiers apres available_at
	// (proposition de la spec, validable par le pilote au demarrage).
	retentionDefautV2 = 24 * time.Hour
)

var fichiersMissionA = []struct{ Nom, Type string }{
	{"livrable.txt", "text/plain; charset=utf-8"},
	{"trace.json", "application/json; charset=utf-8"},
}

// fichierV2 : entree du manifeste de livraison (identifiant opaque).
type fichierV2 struct {
	ID     string `json:"id"`
	Nom    string `json:"nom"`
	Type   string `json:"type_mime"`
	Taille int64  `json:"taille_octets"`
	SHA256 string `json:"sha256"`
}

// instanceV2 : etat persistant d'une instance de mission cote passerelle.
type instanceV2 struct {
	ID                   string          `json:"instance_id"`
	Proprietaire         string          `json:"proprietaire"`
	MatriceID            string          `json:"matrice_id"`
	MatriceVersion       string          `json:"matrice_version"`
	Configuration        json.RawMessage `json:"configuration"`
	Etat                 string          `json:"etat"`
	CodeFin              int             `json:"code_fin"`
	JobManager           string          `json:"job_manager,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	ResultatsDisponibles bool            `json:"resultats_disponibles"`
	LivraisonEtat        string          `json:"livraison_etat,omitempty"`
	AvailableAt          time.Time       `json:"available_at,omitempty"`
	ExpiresAt            time.Time       `json:"expires_at,omitempty"`
	Manifeste            []fichierV2     `json:"manifeste,omitempty"`
	RecuID               string          `json:"recu_id,omitempty"`
	RecuAt               time.Time       `json:"recu_at,omitempty"`
}

// cleIdempotenceV2 : liaison cle d'idempotence -> instance (persistante).
type cleIdempotenceV2 struct {
	Empreinte  string `json:"empreinte"`
	InstanceID string `json:"instance_id"`
}

// registreV2 : etat persistant complet de la passerelle v2.
type registreV2 struct {
	Cles      map[string]cleIdempotenceV2 `json:"cles_idempotence"`
	Instances map[string]*instanceV2    `json:"instances"`
}

// passerelleV2 : etat interne de la passerelle (verrou + persistance).
type passerelleV2 struct {
	mu        sync.Mutex
	dossier   string
	retention time.Duration
	materialisations sync.Map // instance -> *sync.Mutex, serialise les polls concurrents
	registre  registreV2
}

// AvecPasserelleV2 arme la passerelle de livraison v2. Sans cette option,
// aucune route /api/client/v2 n'est enregistree (404, fail closed).
// jetonClient : jeton client requis sur chaque route v2 ; managerAddr et
// managerToken : raccordement loopback autorise vers COORD Manager ;
// dossier : racine de persistance (registre + fichiers de livraison, hors
// racine web) ; retention <= 0 vaut 24 h.
func AvecPasserelleV2(jetonClient, managerAddr, managerToken, dossier string, retention time.Duration) Option {
	return func(s *Service) {
		s.jetonClient = strings.TrimSpace(jetonClient)
		s.managerAddr = strings.TrimSpace(managerAddr)
		s.managerToken = strings.TrimSpace(managerToken)
		s.v2Demande = true
		s.v2Dossier = strings.TrimSpace(dossier)
		if retention <= 0 {
			retention = retentionDefautV2
		}
		s.v2Retention = retention
	}
}

// armerV2 finalise l'armement apres toutes les options : exige au moins un
// jeton (unique ou fichier), le raccordement Manager et un dossier ; fail
// closed si le registre persistant est corrompu.
func (s *Service) armerV2() {
	if !s.v2Demande {
		return
	}
	if s.jetonClient == "" && s.jetonClientFichier == "" {
		return
	}
	if s.managerAddr == "" || s.managerToken == "" || s.v2Dossier == "" {
		return
	}
	if u, err := url.Parse(s.managerAddr); err != nil || u.Host == "" ||
		(u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.RawQuery != "" {
		return
	}
	s.httpClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	p := &passerelleV2{dossier: s.v2Dossier, retention: s.v2Retention}
	if !p.charger() {
		// Registre corrompu : fail closed, la passerelle v2 n'est pas armee.
		return
	}
	s.v2 = p
	// Reprendre les expirations et nettoyer les purges interrompues au demarrage.
	for _, inst := range p.registre.Instances {
		switch inst.LivraisonEtat {
		case "DISPONIBLE":
			p.planifierExpiration(inst)
		case "CONFIRMEE", "EXPIREE":
			p.purgerLivraison(inst.ID)
		default:
			// Une materialisation interrompue ne doit laisser aucun fichier.
			if !inst.ResultatsDisponibles { p.purgerLivraison(inst.ID) }
		}
	}
}

// AvecJetonsClientFichier arme la passerelle v2 avec PLUSIEURS jetons client
// (un par pilote), lus depuis un fichier (un jeton par ligne) RELU A CHAQUE
// REQUETE : révocation par pilote immédiate (suppression de la ligne), sans
// redémarrage. Le jeton présenté n'est jamais journalisé ; le propriétaire
// d'une instance est l'empreinte SHA-256 du jeton, pas le jeton lui-même.
func AvecJetonsClientFichier(chemin string) Option {
	return func(s *Service) {
		s.jetonClientFichier = strings.TrimSpace(chemin)
	}
}

// AvecCarteProprietairesFichier arme la correspondance protégée
// empreinte_jeton -> owner_id (rotation de jeton, issue #299) : fichier JSON
// {"<sha256-hex du jeton>": "<owner_id>"}, mode 0600, RELU A CHAQUE REQUETE.
// Ce fichier est DISTINCT du registre passerelle (registre-v2.json) et survit
// à sa perte : après perte du registre, la passerelle présente toujours le
// même owner_id au Manager via mission-firefox.lookup (zéro second lancement).
// Une rotation ajoute la nouvelle empreinte vers le même owner_id (écrite de
// façon atomique) puis révoque l'ancien jeton (ligne retirée du fichier de
// jetons, effet immédiat) : l'identité et les droits des instances existantes
// sont préservés. Sans correspondance, le propriétaire reste l'empreinte du
// jeton (comportement historique inchangé).
func AvecCarteProprietairesFichier(chemin string) Option {
	return func(s *Service) {
		s.carteProprietairesFichier = strings.TrimSpace(chemin)
	}
}

// proprietaireStable resout l'owner_id stable d'une empreinte de jeton via la
// carte protégée, persistée dans son PROPRE fichier atomique (mode 0600),
// distinct du registre passerelle : elle survit donc à la perte de
// registre-v2.json (scénario mission-firefox.lookup, #299). Relue à chaque
// requête. Sans carte configurée : repli sur l'empreinte (rétrocompatible).
// CARTE CONFIGURÉE MAIS ILLISIBLE OU CORrompue : FAIL CLOSED (chaîne vide) —
// jamais de repli sur l'empreinte, qui changerait d'identité après perte.
func (s *Service) proprietaireStable(empreinte string) string {
	if s.carteProprietairesFichier == "" {
		return empreinte
	}
	brut, err := os.ReadFile(s.carteProprietairesFichier)
	if err != nil {
		return ""
	}
	var carte map[string]string
	if err := json.Unmarshal(brut, &carte); err != nil {
		return ""
	}
	if owner, ok := carte[empreinte]; ok && owner != "" {
		return owner
	}
	return empreinte
}

// charger lit le registre persistant ; toute instance encore en cours au
// redemarrage devient INTERROMPUE (jamais de relance automatique).
// FAIL CLOSED : un registre present mais corrompu (illisible, JSON invalide,
// structure invalide) rend la passerelle NON ARMEE — jamais de registre vide
// silencieux, qui oublierait les cles d'idempotence et permettrait un second
// lancement. Retourne false si le registre est corrompu.
func (p *passerelleV2) charger() bool {
	p.registre = registreV2{Cles: map[string]cleIdempotenceV2{}, Instances: map[string]*instanceV2{}}
	brut, err := os.ReadFile(p.cheminRegistre())
	if err != nil {
		if os.IsNotExist(err) {
			return true // premier demarrage : registre vide, normal
		}
		return false
	}
	var r registreV2
	if err := json.Unmarshal(brut, &r); err != nil || r.Instances == nil || r.Cles == nil {
		return false
	}
	for id, inst := range r.Instances {
		if inst == nil || inst.ID != id {
			return false
		}
	}
	// Migrer les anciennes cles globales vers leur proprietaire sans perdre
	// l'idempotence des instances deja lancees.
	modifie := false
	for cle, entree := range r.Cles {
		inst := r.Instances[entree.InstanceID]
		if inst == nil || inst.Proprietaire == "" { return false }
		if !strings.Contains(cle, ":") {
			nouvelle := inst.Proprietaire + ":" + cle
			if autre, ok := r.Cles[nouvelle]; ok && autre != entree { return false }
			r.Cles[nouvelle] = entree
			delete(r.Cles, cle)
			modifie = true
		}
	}
	p.registre = r
	for _, inst := range p.registre.Instances {
		if inst.Etat == "CREATION_EN_COURS" || inst.Etat == "EN_COURS" {
			inst.Etat = "INTERROMPUE"
			modifie = true
		}
	}
	if modifie {
		if err := p.sauvegarder(); err != nil { return false }
	}
	return true
}

func (p *passerelleV2) cheminRegistre() string {
	return filepath.Join(p.dossier, "registre-v2.json")
}

func (p *passerelleV2) dossierLivraison(instanceID string) string {
	return filepath.Join(p.dossier, nomFichiersResultat, instanceID)
}

// sauvegarder ecrit le registre de maniere atomique (tmp 0600 + renommage).
// A appeler SOUS p.mu.
func (p *passerelleV2) sauvegarder() error {
	if err := os.MkdirAll(p.dossier, 0o700); err != nil {
		return err
	}
	brut, err := json.Marshal(p.registre)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(p.dossier, "registre-v2-*.tmp")
	if err != nil { return err }
	nom := tmp.Name()
	defer os.Remove(nom)
	if _, err = tmp.Write(brut); err != nil { _ = tmp.Close(); return err }
	if err = tmp.Sync(); err != nil { _ = tmp.Close(); return err }
	if err = tmp.Close(); err != nil { return err }
	if err = os.Rename(nom, p.cheminRegistre()); err != nil { return err }
	dir, err := os.Open(p.dossier)
	if err != nil { return err }
	defer dir.Close()
	return dir.Sync()
}

// ---- recherche métier de lecture (mission-firefox.lookup, issue #299) ----

// ResultatLookup : réponse de la recherche métier par (propriétaire, clé).
// Lecture seule : aucun lancement, aucun effet métier.
type ResultatLookup struct {
	Trouve             bool           `json:"trouve"`
	Conflit            bool           `json:"conflit,omitempty"`
	Reconciliation     bool           `json:"reconciliation_requise,omitempty"`
	InstanceID         string         `json:"instance_id,omitempty"`
	JobManager         string         `json:"job_manager,omitempty"`
	Etat               string         `json:"etat,omitempty"`
	LivraisonEtat      string         `json:"livraison_etat,omitempty"`
	Manifeste          []fichierV2    `json:"manifeste,omitempty"`
	RecuID             string         `json:"recu_id,omitempty"`
}

// ChercherParCle : recherche métier en lecture seule d'une réservation par
// (proprietaire, cle d'idempotence) avec comparaison d'empreinte. C'est
// l'opération « mission-firefox.lookup » transportée par coord.lang.call.v1 :
// distincte de la consultation d'état coord.lang.call.state.v1 (indexée sur
// demandeur/request_id). Même clé + même empreinte -> métadonnées de
// l'instance existante ; même clé + empreinte différente -> conflit ; clé
// inconnue -> non trouvé (une absence après perte de registre ne prouve pas
// l'absence de lancement). Ne déclenche JAMAIS de nouveau job.
func (p *passerelleV2) ChercherParCle(proprietaire, cle, empreinte string) ResultatLookup {
	p.mu.Lock()
	defer p.mu.Unlock()
	entree, ok := p.registre.Cles[proprietaire+":"+cle]
	if !ok {
		return ResultatLookup{Trouve: false}
	}
	if entree.Empreinte != empreinte {
		return ResultatLookup{Trouve: true, Conflit: true}
	}
	inst := p.registre.Instances[entree.InstanceID]
	if inst == nil || inst.Proprietaire != proprietaire {
		// Métadonnées incomplètes ou registre d'intégrité incertaine :
		// état de réconciliation bloquant, aucune reconstruction hasardee.
		return ResultatLookup{Trouve: true, Reconciliation: true}
	}
	return ResultatLookup{
		Trouve:        true,
		InstanceID:    inst.ID,
		JobManager:    inst.JobManager,
		Etat:          inst.Etat,
		LivraisonEtat: inst.LivraisonEtat,
		Manifeste:     inst.Manifeste,
		RecuID:        inst.RecuID,
	}
}

// ---- authentification client v2 ----

// jetonsClientValides renvoie l'ensemble des jetons client valides a cet
// instant : jeton unique configure, ou fichier de jetons relu a chaque
// requete (revocation par pilote sans redemarrage).
func (s *Service) jetonsClientValides() map[string]bool {
	out := map[string]bool{}
	if s.jetonClientFichier != "" {
		if brut, err := os.ReadFile(s.jetonClientFichier); err == nil {
			for _, ligne := range strings.Split(string(brut), "\n") {
				j := strings.TrimSpace(ligne)
				if j != "" && !strings.HasPrefix(j, "#") {
					out[j] = true
				}
			}
		}
	} else if s.jetonClient != "" {
		out[s.jetonClient] = true
	}
	return out
}

// authClientV2 verifie le jeton client a chaque requete (401 fail closed) et
// renvoie le proprietaire authentifie : owner_id stable résolu via la carte
// protégée quand elle existe (rotation de jeton, #299), sinon l'empreinte
// SHA-256 du jeton (comportement historique). Jamais le jeton lui-même.
func (s *Service) authClientV2(w http.ResponseWriter, r *http.Request) (string, bool) {
	got := r.Header.Get("X-Coord-Client-Token")
	valides := s.jetonsClientValides()
	ok := false
	for want := range valides {
		if len(got) == len(want) && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1 {
			ok = true
			break
		}
	}
	if !ok {
		s.journalService(entreeJournal{Type: "REFUS_AUTH_CLIENT_V2", Detail: "jeton client v2 absent ou invalide (401)"})
		s.erreurClient(w, http.StatusUnauthorized, "AUTH_REQUIS", "jeton client requis (401)")
		return "", false
	}
	somme := sha256.Sum256([]byte(got))
	proprietaire := s.proprietaireStable(hex.EncodeToString(somme[:]))
	if proprietaire == "" {
		// Carte configurée mais illisible/corrompue : fail closed, jamais de
		// repli silencieux sur l'empreinte (changement d'identité, #299).
		s.journalService(entreeJournal{Type: "REFUS_CARTE_PROPRIETAIRES", Detail: "carte empreinte->owner_id illisible (401)"})
		s.erreurClient(w, http.StatusUnauthorized, "AUTH_REQUIS", "identite proprietaire indeterminable (401)")
		return "", false
	}
	return proprietaire, true
}

// ---- raccordement autorise au Manager (loopback, jeton serveur) ----

func (s *Service) managerAppel(ctx context.Context, methode, chemin string, corps []byte) (int, []byte, error) {
	u := strings.TrimRight(s.managerAddr, "/") + chemin
	req, err := http.NewRequestWithContext(ctx, methode, u, func() io.Reader {
		if corps == nil {
			return nil
		}
		return strings.NewReader(string(corps))
	}())
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("X-Coord-Manager-Token", s.managerToken)
	if corps != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, tailleFichierMax+1))
	if err != nil {
		return 0, nil, err
	}
	if len(b) > tailleFichierMax {
		return 0, nil, errors.New("reponse Manager trop grande")
	}
	return resp.StatusCode, b, nil
}

// ---- routes ----

// catalogueV2 : GET /api/client/v2/catalogue (proxifie la definition Manager).
func (s *Service) catalogueV2(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authClientV2(w, r); !ok {
		return
	}
	code, brut, err := s.managerAppel(r.Context(), http.MethodGet, "/api/missions/missiona", nil)
	if err != nil || code != http.StatusOK {
		s.erreurClient(w, http.StatusServiceUnavailable, "MANAGER_INDISPONIBLE", "catalogue indisponible (Manager injoignable)")
		return
	}
	var m struct {
		Definition         json.RawMessage `json:"definition"`
		Configuration      json.RawMessage `json:"configuration"`
		ExecutionDisponible bool           `json:"execution_disponible"`
	}
	if err := json.Unmarshal(brut, &m); err != nil {
		s.erreurClient(w, http.StatusServiceUnavailable, "MANAGER_REPONSE_INVALIDE", "catalogue illisible cote Manager")
		return
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"contract_version": versionContratClientV2,
		"matrices": []map[string]any{{
			"id":                    matriceMissionA,
			"version":               "1",
			"description":           "Mission A matricielle (proposant, ameliorateur, evaluateur)",
			"definition":           json.RawMessage(m.Definition),
			"valeurs_par_defaut":    json.RawMessage(m.Configuration),
			"execution_disponible":  m.ExecutionDisponible,
		}},
	})
}

type corpsInstanceV2 struct {
	MatriceID      string          `json:"matrice_id"`
	MatriceVersion string          `json:"matrice_version"`
	Configuration  json.RawMessage `json:"configuration"`
}

// creerInstanceV2 : POST /api/client/v2/instances (creation idempotente).
func (s *Service) creerInstanceV2(w http.ResponseWriter, r *http.Request) {
	proprietaire, ok := s.authClientV2(w, r)
	if !ok {
		return
	}
	cle := r.Header.Get("Idempotency-Key")
	if !valideCleIdempotence(cle) {
		s.erreurClient(w, http.StatusBadRequest, "CLE_IDEMPOTENCE_INVALIDE", "en-tete Idempotency-Key requis (1-128 caracteres [A-Za-z0-9._-])")
		return
	}
	var c corpsInstanceV2
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil || c.MatriceID != matriceMissionA || len(c.Configuration) == 0 {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "matrice_id inconnu ou configuration absente")
		return
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "corps de requête invalide")
		return
	}
	empreinte := empreinteConfiguration(c.Configuration)

	p := s.v2
	p.mu.Lock()
	clePilote := proprietaire + ":" + cle
	if exist, ok := p.registre.Cles[clePilote]; ok {
		// Cle deja vue : meme empreinte -> meme instance (jamais de second
		// lancement, y compris en parallele) ; empreinte farklı -> 409.
		if exist.Empreinte != empreinte {
			p.mu.Unlock()
			s.erreurClient(w, http.StatusConflict, "CONFLIT", "cle d'idempotence deja utilisee avec une configuration diferente (409)")
			return
		}
		inst := p.registre.Instances[exist.InstanceID]
		if inst == nil { p.mu.Unlock(); s.erreurClient(w, 500, "REGISTRE_INVALIDE", "instance absente"); return }
		resume := resumeInstanceV2(inst)
		p.mu.Unlock()
		reponseJSONClient(w, http.StatusAccepted, resume)
		return
	}
	// Enregistrement atomique cle + empreinte + ID AVANT tout lancement.
	id := nouvelIDV2()
	if id == "" {
		p.mu.Unlock()
		s.erreurClient(w, http.StatusInternalServerError, "ID_INDISPONIBLE", "generation d'identifiant impossible")
		return
	}
	inst := &instanceV2{
		ID:             id,
		Proprietaire:   proprietaire,
		MatriceID:     c.MatriceID,
		MatriceVersion: c.MatriceVersion,
		Configuration:  c.Configuration,
		Etat:           "CREATION_EN_COURS",
		CodeFin:        -1,
		CreatedAt:      time.Now().UTC(),
	}
	p.registre.Cles[clePilote] = cleIdempotenceV2{Empreinte: empreinte, InstanceID: id}
	p.registre.Instances[id] = inst
	errSave := p.sauvegarder()
	if errSave != nil {
		delete(p.registre.Cles, clePilote)
		delete(p.registre.Instances, id)
	}
	p.mu.Unlock()
	if errSave != nil {
		s.erreurClient(w, http.StatusInternalServerError, "REGISTRE_INDISPONIBLE", "persistance du registre impossible (fail closed)")
		return
	}

	// Lancement effectif chez Manager (raccordement loopback autorise).
	code, brut, err := s.managerAppel(r.Context(), http.MethodPost, "/api/missions/missiona", c.Configuration)
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		inst.Etat = "ECHEC"
		inst.CodeFin = -1
		_ = p.sauvegarder()
		s.erreurClient(w, http.StatusServiceUnavailable, "MANAGER_INDISPONIBLE", "lancement impossible : Manager injoignable (503)")
		return
	}
	if code != http.StatusAccepted {
		inst.Etat = "ECHEC"
		inst.CodeFin = code
		_ = p.sauvegarder()
		s.erreurClient(w, code, "LANCEMENT_REFUSE", "lancement refuse par Manager (code "+fmt.Sprint(code)+")")
		return
	}
	var rep struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(brut, &rep); err != nil || rep.ID == "" {
		inst.Etat = "ECHEC"
		_ = p.sauvegarder()
		s.erreurClient(w, http.StatusServiceUnavailable, "MANAGER_REPONSE_INVALIDE", "reponse de lancement illisible")
		return
	}
	inst.JobManager = rep.ID
	inst.Etat = "EN_COURS"
	_ = p.sauvegarder()
	reponseJSONClient(w, http.StatusAccepted, resumeInstanceV2(inst))
}

func valideCleIdempotence(cle string) bool {
	if len(cle) < 1 || len(cle) > 128 {
		return false
	}
	for _, r := range cle {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '.' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func valideIDV2(id string) bool {
	return len(id) == 32 && func() bool {
		_, err := hex.DecodeString(id)
		return err == nil
	}()
}

func nouvelIDV2() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	return hex.EncodeToString(b[:])
}

// empreinteConfiguration : SHA-256 hex du JSON canonique (cles triees).
func empreinteConfiguration(raw json.RawMessage) string {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return ""
	}
	b, _ := json.Marshal(v)
	somme := sha256.Sum256(b)
	return hex.EncodeToString(somme[:])
}

func resumeInstanceV2(inst *instanceV2) map[string]any {
	rep := map[string]any{
		"instance_id":           inst.ID,
		"matrice_id":            inst.MatriceID,
		"version":               inst.MatriceVersion,
		"etat":                  inst.Etat,
		"resultats_disponibles": inst.ResultatsDisponibles,
		"created_at":            inst.CreatedAt.UTC().Format(time.RFC3339Nano),
	}
	if inst.Etat != "EN_COURS" && inst.Etat != "CREATION_EN_COURS" {
		rep["code_fin"] = inst.CodeFin
	}
	if inst.LivraisonEtat != "" {
		rep["livraison_etat"] = inst.LivraisonEtat
	}
	if !inst.AvailableAt.IsZero() {
		rep["available_at"] = inst.AvailableAt.UTC().Format(time.RFC3339Nano)
	}
	if !inst.ExpiresAt.IsZero() {
		rep["expires_at"] = inst.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	return rep
}

// instanceV2Route : GET /api/client/v2/instances/{id} (poll + materialisation).
func (s *Service) instanceV2Route(w http.ResponseWriter, r *http.Request) {
	proprietaire, ok := s.authClientV2(w, r)
	if !ok {
		return
	}
	id := r.PathValue("id")
	p := s.v2
	p.mu.Lock()
	inst, ok := p.registre.Instances[id]
	if ok && inst.Proprietaire != proprietaire {
		ok = false // isolation par pilote : instance d'un autre pilote invisible
	}
	if ok {
		p.expirerSiBesoin(inst, time.Now().UTC())
	}
	p.mu.Unlock()
	if !ok {
		s.erreurClient(w, http.StatusNotFound, "RESSOURCE_INCONNUE", "instance inconnue ou non visible (404)")
		return
	}
	p.mu.Lock()
	rafraichir := inst.Etat == "EN_COURS" || inst.Etat == "CREATION_EN_COURS" ||
		((inst.Etat == "TERMINEE" || inst.Etat == "ECHEC") && !inst.ResultatsDisponibles)
	p.mu.Unlock()
	if rafraichir {
		s.rafraichirInstance(w, r, inst)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	reponseJSONClient(w, http.StatusOK, resumeInstanceV2(inst))
}

// rafraichirInstance interroge Manager et, si le job est terminal, realise
// la livraison (manifeste + fichiers) une seule fois.
func (s *Service) rafraichirInstance(w http.ResponseWriter, r *http.Request, inst *instanceV2) {
	p := s.v2
	p.mu.Lock()
	job := inst.JobManager
	deja := inst.ResultatsDisponibles
	p.mu.Unlock()
	if job == "" || deja {
		return
	}
	code, brut, err := s.managerAppel(r.Context(), http.MethodGet, "/api/missions/missiona/"+job, nil)
	if err != nil || code != http.StatusOK {
		return // Manager injoignable : l'etat reste EN_COURS, nouvel essai au prochain poll
	}
	var statut struct {
		Etat string `json:"etat"`
		Code int    `json:"code"`
	}
	if err := json.Unmarshal(brut, &statut); err != nil {
		return
	}
	p.mu.Lock()
	if inst.Etat == "EN_COURS" || inst.Etat == "CREATION_EN_COURS" {
		switch statut.Etat {
		case "TERMINEE", "ECHEC":
			inst.Etat = statut.Etat
			inst.CodeFin = statut.Code
		default:
			inst.Etat = "EN_COURS"
		}
	}
	terminal := inst.Etat == "TERMINEE" || inst.Etat == "ECHEC"
	p.mu.Unlock()
	if !terminal {
		return
	}
	s.materialiserLivraison(r.Context(), inst)
}

// materialiserLivraison recupere les fichiers reels produits par Manager,
// calcule leurs empreintes, les stocke hors racine web et publie le manifeste.
func (s *Service) materialiserLivraison(ctx context.Context, inst *instanceV2) {
	p := s.v2
	verrou, _ := p.materialisations.LoadOrStore(inst.ID, &sync.Mutex{})
	mu := verrou.(*sync.Mutex)
	mu.Lock()
	defer mu.Unlock()
	p.mu.Lock()
	if inst.ResultatsDisponibles {
		p.mu.Unlock()
		return
	}
	job := inst.JobManager
	p.mu.Unlock()
	if job == "" {
		return
	}
	maintenant := time.Now().UTC()
	dossier := p.dossierLivraison(inst.ID)
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return
	}
	var manifeste []fichierV2
	erreurTransport := false
	for _, f := range fichiersMissionA {
		code, brut, err := s.managerAppel(ctx, http.MethodGet,
			"/api/missions/missiona/"+job+"/fichiers/"+f.Nom, nil)
		if err != nil || code == http.StatusServiceUnavailable || code >= 500 {
			// Erreur reseau ou Manager indisponible : JAMAIS de manifeste
			// partiel publie. On abandonne cette tentative (les octets
			// partiels sont supprimes) et le prochain poll reessaiera.
			erreurTransport = true
			break
		}
		if code == http.StatusNotFound {
			// Ne jamais publier un manifeste incomplet comme livraison complete.
			erreurTransport = true
			break
		}
		if code != http.StatusOK {
			erreurTransport = true
			break
		}
		somme := sha256.Sum256(brut)
		fileID := nouvelIDV2()
		if fileID == "" {
			erreurTransport = true
			break
		}
		if err := ecrireFichierDurableV2(filepath.Join(dossier, fileID), brut); err != nil {
			erreurTransport = true
			break
		}
		manifeste = append(manifeste, fichierV2{
			ID: fileID, Nom: f.Nom, Type: f.Type,
			Taille: int64(len(brut)), SHA256: hex.EncodeToString(somme[:]),
		})
	}
	if !erreurTransport {
		dir, err := os.Open(dossier)
		if err != nil { erreurTransport = true } else {
			if err = dir.Sync(); err != nil { erreurTransport = true }
			_ = dir.Close()
		}
	}
	if erreurTransport {
		_ = os.RemoveAll(dossier)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if inst.ResultatsDisponibles {
		return
	}
	inst.Manifeste = manifeste
	inst.ResultatsDisponibles = true
	inst.LivraisonEtat = "DISPONIBLE"
	inst.AvailableAt = maintenant
	inst.ExpiresAt = maintenant.Add(p.retention)
	if err := p.sauvegarder(); err != nil {
		inst.Manifeste = nil
		inst.ResultatsDisponibles = false
		inst.LivraisonEtat = ""
		inst.AvailableAt = time.Time{}
		inst.ExpiresAt = time.Time{}
		_ = os.RemoveAll(dossier)
		return
	}
	p.planifierExpiration(inst)
}

// ecrireFichierDurableV2 synchronise les octets avant publication du manifeste.
func ecrireFichierDurableV2(chemin string, contenu []byte) error {
	f, err := os.OpenFile(chemin, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil { return err }
	if _, err = f.Write(contenu); err != nil { _ = f.Close(); return err }
	if err = f.Sync(); err != nil { _ = f.Close(); return err }
	return f.Close()
}

// planifierExpiration assure la purge meme si le client ne revient jamais.
// Une expiration restauree est aussi planifiee au demarrage.
func (p *passerelleV2) planifierExpiration(inst *instanceV2) {
	if inst.ExpiresAt.IsZero() {
		return
	}
	delai := time.Until(inst.ExpiresAt)
	if delai < 0 { delai = 0 }
	var expirer func()
	expirer = func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.expirerSiBesoin(inst, time.Now().UTC())
		if inst.LivraisonEtat == "DISPONIBLE" {
			time.AfterFunc(time.Minute, expirer)
		}
	}
	time.AfterFunc(delai, expirer)
}

// purgerLivraison retente uniquement la suppression de fichiers deja
// confirmes, expires ou non publies. Aucun appel de mission n'est effectue.
func (p *passerelleV2) purgerLivraison(id string) {
	if err := os.RemoveAll(p.dossierLivraison(id)); err != nil {
		time.AfterFunc(time.Minute, func() { p.purgerLivraison(id) })
	}
}

// expirerSiBesoin purge a l'expiration stricte : plus aucune lecture ni
// accuse, fichiers supprimes. A appeler SOUS p.mu.
func (p *passerelleV2) expirerSiBesoin(inst *instanceV2, maintenant time.Time) {
	if inst.LivraisonEtat == "DISPONIBLE" && !inst.ExpiresAt.IsZero() && !maintenant.Before(inst.ExpiresAt) {
		ancien := inst.Manifeste
		inst.LivraisonEtat = "EXPIREE"
		inst.Manifeste = nil
		if err := p.sauvegarder(); err != nil {
			inst.LivraisonEtat = "DISPONIBLE"
			inst.Manifeste = ancien
			return
		}
		p.purgerLivraison(inst.ID)
	}
}

// trouverInstance charge une instance, verifie le proprietaire (isolation par
// pilote : une instance d'un autre pilote est invisible, 404) et l'expiration.
func (s *Service) trouverInstance(w http.ResponseWriter, r *http.Request, proprietaire, id string) (*instanceV2, bool) {
	p := s.v2
	p.mu.Lock()
	defer p.mu.Unlock()
	inst, ok := p.registre.Instances[id]
	if !ok || inst.Proprietaire != proprietaire {
		s.erreurClient(w, http.StatusNotFound, "RESSOURCE_INCONNUE", "instance inconnue ou non visible (404)")
		return nil, false
	}
	p.expirerSiBesoin(inst, time.Now().UTC())
	return inst, true
}

// manifesteV2 : GET /api/client/v2/instances/{id}/manifest.
func (s *Service) manifesteV2(w http.ResponseWriter, r *http.Request) {
	proprietaire, ok := s.authClientV2(w, r)
	if !ok {
		return
	}
	inst, ok := s.trouverInstance(w, r, proprietaire, r.PathValue("id"))
	if !ok {
		return
	}
	p := s.v2
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case inst.LivraisonEtat == "EXPIREE":
		s.erreurClient(w, http.StatusGone, "EXPIRE", "resultat expire : fichiers purges (410)")
		return
	case inst.LivraisonEtat == "CONFIRMEE":
		s.erreurClient(w, http.StatusGone, "LIVRAISON_CONFIRMEE", "livraison confirmee et purgee (410)")
		return
	case !inst.ResultatsDisponibles:
		s.erreurClient(w, http.StatusConflict, "RESULTAT_NON_PRET", "resultat non pret (409)")
		return
	}
	fichiers := make([]map[string]any, 0, len(inst.Manifeste))
	for _, f := range inst.Manifeste {
		fichiers = append(fichiers, map[string]any{
			"id": f.ID, "nom": f.Nom, "type_mime": f.Type,
			"taille_octets": f.Taille, "sha256": f.SHA256,
		})
	}
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"contract_version": versionContratClientV2,
		"instance_id":      inst.ID,
		"livraison_etat":   inst.LivraisonEtat,
		"available_at":     inst.AvailableAt.UTC().Format(time.RFC3339Nano),
		"expires_at":       inst.ExpiresAt.UTC().Format(time.RFC3339Nano),
		"fichiers":         fichiers,
	})
}

// fichierV2 : GET /api/client/v2/instances/{id}/files/{file_id} (octets immuables).
func (s *Service) fichierV2(w http.ResponseWriter, r *http.Request) {
	proprietaire, ok := s.authClientV2(w, r)
	if !ok {
		return
	}
	inst, ok := s.trouverInstance(w, r, proprietaire, r.PathValue("id"))
	if !ok {
		return
	}
	fileID := r.PathValue("file_id")
	p := s.v2
	p.mu.Lock()
	defer p.mu.Unlock()
	if inst.LivraisonEtat != "DISPONIBLE" {
		code := "LIVRAISON_INDISPONIBLE"
		httpCode := http.StatusConflict
		if inst.LivraisonEtat == "EXPIREE" || inst.LivraisonEtat == "CONFIRMEE" {
			code, httpCode = "EXPIRE", http.StatusGone
		}
		s.erreurClient(w, httpCode, code, "fichier non disponible ("+code+")")
		return
	}
	var trouve *fichierV2
	for i := range inst.Manifeste {
		if inst.Manifeste[i].ID == fileID {
			f := inst.Manifeste[i]
			trouve = &f
			break
		}
	}
	if trouve == nil {
		s.erreurClient(w, http.StatusNotFound, "RESSOURCE_INCONNUE", "fichier inconnu (404)")
		return
	}
	chemin := filepath.Join(p.dossierLivraison(inst.ID), fileID)
	b, err := os.ReadFile(chemin)
	if err != nil || int64(len(b)) != trouve.Taille {
		s.erreurClient(w, http.StatusGone, "EXPIRE", "fichier purge ou illisible (410)")
		return
	}
	w.Header().Set("Content-Type", trouve.Type)
	w.Header().Set("Content-Length", fmt.Sprint(trouve.Taille))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

type corpsAckV2 struct {
	Fichiers []struct {
		ID     string `json:"id"`
		SHA256 string `json:"sha256"`
	} `json:"fichiers"`
	AccusantID string `json:"accusant_id"`
}

// ackV2 : POST /api/client/v2/instances/{id}/ack (confirmation complete + purge).
func (s *Service) ackV2(w http.ResponseWriter, r *http.Request) {
	proprietaire, ok := s.authClientV2(w, r)
	if !ok {
		return
	}
	inst, ok := s.trouverInstance(w, r, proprietaire, r.PathValue("id"))
	if !ok {
		return
	}
	var c corpsAckV2
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil || !valideCleIdempotence(c.AccusantID) {
		s.erreurClient(w, http.StatusBadRequest, "REQUETE_INVALIDE", "accuse invalide (400)")
		return
	}
	p := s.v2
	p.mu.Lock()
	defer p.mu.Unlock()
	switch inst.LivraisonEtat {
	case "EXPIREE":
		s.erreurClient(w, http.StatusGone, "EXPIRE", "resultat expire : accuse refuse (410)")
		return
	case "CONFIRMEE":
		if inst.RecuID == c.AccusantID {
			reponseJSONClient(w, http.StatusOK, map[string]any{"confirme": true, "recu_id": inst.RecuID, "recu_at": inst.RecuAt.UTC().Format(time.RFC3339Nano)})
			return
		}
		s.erreurClient(w, http.StatusConflict, "CONFLIT", "livraison deja confirmee par un autre accuse (409)")
		return
	}
	if !inst.ResultatsDisponibles {
		s.erreurClient(w, http.StatusConflict, "RESULTAT_NON_PRET", "resultat non pret (409)")
		return
	}
	// Accuse complet exigé : exactement tous les fichiers du manifeste, sans
	// doublon, empreintes identiques. Liste incomplete ou divergente : 409,
	// AUCUNE purge.
	attendus := map[string]string{}
	for _, f := range inst.Manifeste {
		attendus[f.ID] = f.SHA256
	}
	vus := map[string]bool{}
	if len(attendus) == 0 || len(c.Fichiers) != len(attendus) {
		s.erreurClient(w, http.StatusConflict, "ACCUSE_INVALIDE", "accuse incomplet ou divergent : purge refusee (409)")
		return
	}
	for _, f := range c.Fichiers {
		sha, present := attendus[f.ID]
		if !present || vus[f.ID] || !strings.EqualFold(sha, f.SHA256) {
			s.erreurClient(w, http.StatusConflict, "ACCUSE_INVALIDE", "accuse incomplet ou divergent : purge refusee (409)")
			return
		}
		vus[f.ID] = true
	}
	// Accuse accepte : confirmation + purge, persistance atomique sous le
	// verrou (serialisation expiration/accuse : un seul resultat retenu).
	ancienManifeste := inst.Manifeste
	inst.LivraisonEtat = "CONFIRMEE"
	inst.RecuID = c.AccusantID
	inst.RecuAt = time.Now().UTC()
	inst.Manifeste = nil
	if err := p.sauvegarder(); err != nil {
		inst.LivraisonEtat = "DISPONIBLE"
		inst.RecuID = ""
		inst.RecuAt = time.Time{}
		inst.Manifeste = ancienManifeste
		s.erreurClient(w, http.StatusInternalServerError, "REGISTRE_INDISPONIBLE", "persistance du recu impossible (fail closed)")
		return
	}
	p.purgerLivraison(inst.ID)
	reponseJSONClient(w, http.StatusOK, map[string]any{
		"confirme": true, "recu_id": inst.RecuID,
		"recu_at": inst.RecuAt.UTC().Format(time.RFC3339Nano),
	})
}
