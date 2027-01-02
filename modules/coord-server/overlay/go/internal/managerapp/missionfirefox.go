// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "crypto/ed25519"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "os"
    "strings"
    "sync"
    "time"

    "coordengine/internal/manager/mission"
)

// missionFirefoxService — module serveur « mission-firefox » (issue #299),
// modulaire comme mission-vscode / mission-linear : définition scellée,
// catalogue en brouillon, registre métier durable SQLite, porte
// mission-firefox.lookup en lecture seule, route de lancement déléguée à
// l'unique exécution Mission A. Toute opération exige une assertion signée
// (Ed25519, JCS) vérifiée AVANT l'action : un champ libre du navigateur ou du
// client local ne fait pas foi.
type missionFirefoxService struct {
    definition mission.Definition
    catalogue  *mission.Catalogue
    registre   *mission.RegistreMetier
    clePub     ed25519.PublicKey
    moteur     *missionAJobs // moteur partagé Mission A réel (délégation)
    execution  bool
    mu         sync.Mutex
    jobs       map[string]*missionFirefoxJob
}

type missionFirefoxJob struct {
    ID        string         `json:"id"`
    OwnerID   string         `json:"owner_id"`
    Cle       string         `json:"cle_idempotence"`
    Etat      string         `json:"etat"`
    Resultat  map[string]any `json:"resultat,omitempty"`
}

// nouveauMissionFirefoxService exige un registre persistant configuré
// (fail closed : sans registre durable, aucun lancement n'est possible) et la
// clé publique Ed25519 de la passerelle (hex, ex. COORD_FIREFOX_ASSERTION_PUBKEY).
func nouveauMissionFirefoxService(registreMetier *mission.RegistreMetier, clePubHex string, moteur *missionAJobs) (*missionFirefoxService, error) {
    d, err := mission.DefinitionMissionFirefox()
    if err != nil {
        return nil, err
    }
    cat := mission.NouveauCatalogue()
    if err := cat.CreerDefinition(d); err != nil {
        return nil, err
    }
    clePub, err := mission.ClePubliqueDepuisHex(strings.TrimSpace(clePubHex))
    if err != nil {
        return nil, err
    }
    s := &missionFirefoxService{
        definition: d, catalogue: cat, registre: registreMetier, clePub: clePub, moteur: moteur,
        jobs: map[string]*missionFirefoxJob{},
    }
    if os.Getenv("COORD_MISSION_FIREFOX_EXECUTION") == "simulee" {
        if err := cat.Approuver(d.ID, d.Version, "pilote"); err != nil {
            return nil, err
        }
        s.execution = true
    }
    return s, nil
}

type configMissionFirefox struct {
    Type        string         `json:"type"`
    Theme       string         `json:"theme"`
    Modeles     map[string]any `json:"modeles,omitempty"`
    Gateway     string         `json:"gateway,omitempty"`
    MaxMessages int            `json:"max_messages,omitempty"`
    Cle         string         `json:"cle_idempotence"`
    Assertion   string         `json:"assertion"`
}

func (s *missionFirefoxService) valider(c configMissionFirefox) bool {
    if c.MaxMessages < 0 || c.Type != "mission-firefox" || strings.TrimSpace(c.Theme) == "" || strings.TrimSpace(c.Cle) == "" {
        return false
    }
    entree := map[string]any{"type": c.Type, "theme": c.Theme}
    if c.Modeles != nil { entree["modeles"] = c.Modeles }
    if c.Gateway != "" { entree["gateway"] = c.Gateway }
    if c.MaxMessages > 0 { entree["max_messages"] = c.MaxMessages }
    return mission.ValiderEntree(s.definition, entree) == nil
}

// empreinteConfig : empreinte JCS de la configuration métier (immuable pour
// la clé d'idempotence).
func empreinteConfig(c configMissionFirefox) (string, error) {
    var v any
    entree := map[string]any{"type": c.Type, "theme": c.Theme}
    if c.Modeles != nil { entree["modeles"] = c.Modeles }
    if c.Gateway != "" { entree["gateway"] = c.Gateway }
    if c.MaxMessages > 0 { entree["max_messages"] = c.MaxMessages }
    b, err := json.Marshal(entree)
    if err != nil {
        return "", err
    }
    if err := json.Unmarshal(b, &v); err != nil {
        return "", err
    }
    return mission.EmpreinteCanonique(v)
}

type demandeLookup struct {
    OwnerID   string `json:"owner_id"`
    Cle       string `json:"cle_idempotence"`
    Empreinte string `json:"empreinte"`
    Assertion string `json:"assertion"`
}

// verifierAssertion : vérification cryptographique Ed25519 + autorisation du
// propriétaire AVANT toute lecture ou action.
func (s *missionFirefoxService) verifierAssertion(brut, owner, operation string) error {
    return mission.VerifierAssertion(s.clePub, brut, owner, operation, time.Now().UTC())
}

// servir : routes mission-firefox.
func (s *missionFirefoxService) servir(w http.ResponseWriter, r *http.Request) {
    const base = "/api/missions/mission-firefox"
    if r.URL.Path == base && r.Method == http.MethodGet {
        _, statut, err := s.catalogue.Obtenir(s.definition.ID, s.definition.Version)
        if err != nil {
            writeJSON(w, 500, map[string]string{"error": "DEFINITION_INVALIDE"})
            return
        }
        writeJSON(w, 200, map[string]any{
            "definition": s.definition,
            "disponibilite": string(statut.Statut),
            "execution_disponible": s.execution,
            "delegue_a": "mission-a",
        })
        return
    }
    // Lancement : POST /api/missions/mission-firefox — délégation à Mission A,
    // unicité (owner_id, cle) dans le registre SQLite AVANT tout effet.
    if r.URL.Path == base && r.Method == http.MethodPost {
        s.lancher(w, r)
        return
    }
    // Recherche métier en lecture seule : POST /lookup, assertion signée
    // vérifiée cryptographiquement avant la lecture.
    if r.URL.Path == base+"/lookup" && r.Method == http.MethodPost {
        s.lookup(w, r)
        return
    }
    http.NotFound(w, r)
}

func (s *missionFirefoxService) lancher(w http.ResponseWriter, r *http.Request) {
    var c configMissionFirefox
    dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
    dec.DisallowUnknownFields()
    if err := dec.Decode(&c); err != nil || !s.valider(c) {
        writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
        return
    }
    var extra any
    if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
        writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
        return
    }
    emp, err := empreinteConfig(c)
    if err != nil {
        writeJSON(w, 400, map[string]string{"error": "EMPREINTE_INDISPONIBLE"})
        return
    }
    // L'assertion lie le propriétaire à l'opération de lancement : vérifiée
    // AVANT la réservation. L'owner_id vient de l'assertion vérifiée, jamais
    // d'un champ libre.
    var a mission.Assertion
    if err := json.Unmarshal([]byte(c.Assertion), &a); err != nil {
        writeJSON(w, 401, map[string]string{"error": "ASSERTION_MALFORMEE"})
        return
    }
    if a.Charge.Cle != c.Cle || a.Charge.Empreinte != emp {
        writeJSON(w, 400, map[string]string{"error": "ASSERTION_NON_CORRELLEE"})
        return
    }
    if err := s.verifierAssertion(c.Assertion, a.Charge.OwnerID, "mission-firefox.open"); err != nil {
        writeJSON(w, 401, map[string]string{"error": err.Error()})
        return
    }
    if !s.execution {
        writeJSON(w, 503, map[string]string{"error": "EXECUTION_NON_CONFIGUREE"})
        return
    }
    cfg := defautsMissionA()
    cfg.Theme = c.Theme
    if c.Gateway != "" {
        cfg.Gateway = c.Gateway
    }
    if c.MaxMessages > 0 {
        cfg.MaxMessages = c.MaxMessages
    }
    if c.Modeles != nil {
        modeles := map[string]string{}
        for role, m := range c.Modeles {
            valeur, ok := m.(string)
            if !ok || strings.TrimSpace(valeur) == "" {
                writeJSON(w, 400, map[string]string{"error": "CONFIGURATION_MISSION_A_INVALIDE"})
                return
            }
            modeles[role] = valeur
        }
        cfg.Modeles = modeles
    }
    if !validerMissionA(cfg) {
        writeJSON(w, 400, map[string]string{"error": "CONFIGURATION_MISSION_A_INVALIDE"})
        return
    }
    // Unicité durable AVANT tout effet : même (owner, cle) + même empreinte ->
    // job existant (202) ; empreinte différente -> 409 CONFLIT. La réservation
    // est d'abord créée SANS job_id (état RESERVEE) : tant qu'elle n'est pas
    // reliée à un vrai job Mission A, lookup -> RECONCILIATION_REQUISE.
    cree, err := s.registre.Enregistrer(a.Charge.OwnerID, c.Cle, emp, "", "RESERVEE",
        json.RawMessage(`{"delegue_a":"mission-a"}`))
    if err != nil {
        writeJSON(w, 503, map[string]string{"error": "REGISTRE_INDISPONIBLE"})
        return
    }
    if !cree {
        res, lerr := s.registre.Lookup(a.Charge.OwnerID, c.Cle, emp)
        if lerr != nil || res.Code == mission.LookupConflit {
            writeJSON(w, 409, map[string]string{"error": "CONFLIT_EMPREINTE"})
            return
        }
        if res.Code == mission.LookupTrouve {
            etat := res.Etat
            if s.moteur != nil {
                s.moteur.mu.Lock()
                job := s.moteur.jobs[res.JobID]
                if job != nil { etat = job.Etat }
                s.moteur.mu.Unlock()
                if job == nil {
                    writeJSON(w, 409, map[string]string{"code": mission.LookupReconciliation})
                    return
                }
            }
            writeJSON(w, 202, map[string]string{"id": res.JobID, "etat": etat})
            return
        }
        writeJSON(w, 409, map[string]string{"code": mission.LookupReconciliation})
        return
    }
    // Délégation RÉELLE à l'unique moteur Mission A avec la configuration
    // INTÉGRALE (thème, modèles, gateway, max_messages).
    if s.moteur == nil || !s.moteur.disponible() {
        writeJSON(w, 503, map[string]string{"error": "EXECUTION_NON_CONFIGUREE"})
        return
    }
    nom, err := s.moteur.lancerInterne(cfg)
    if err != nil {
        writeJSON(w, 409, map[string]string{"error": err.Error()})
        return
    }
    // Liaison durable réservation <-> identifiant RÉEL Mission A.
    if err := s.registre.DefinirJob(a.Charge.OwnerID, c.Cle, nom, "RUNNING"); err != nil {
        writeJSON(w, 409, map[string]string{"code": mission.LookupReconciliation})
        return
    }
    s.mu.Lock()
    s.jobs[nom] = &missionFirefoxJob{ID: nom, OwnerID: a.Charge.OwnerID, Cle: c.Cle, Etat: "EN_COURS"}
    s.mu.Unlock()
    writeJSON(w, 202, map[string]string{"id": nom, "etat": "EN_COURS", "job_mission_a": nom})
}

func (s *missionFirefoxService) lookup(w http.ResponseWriter, r *http.Request) {
    var d demandeLookup
    dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
    dec.DisallowUnknownFields()
    if err := dec.Decode(&d); err != nil {
        writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
        return
    }
    var extra any
    if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
        writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
        return
    }
    if d.OwnerID == "" || d.Cle == "" || d.Empreinte == "" || d.Assertion == "" {
        writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
        return
    }
    // Liaison assertion <-> clé <-> empreinte reçues : l'assertion signée doit
    // porter exactement la clé et l'empreinte de la requête.
    var a mission.Assertion
    if err := json.Unmarshal([]byte(d.Assertion), &a); err != nil {
        writeJSON(w, 401, map[string]string{"error": "ASSERTION_MALFORMEE"})
        return
    }
    if a.Charge.Cle != d.Cle || a.Charge.Empreinte != d.Empreinte || a.Charge.OwnerID != d.OwnerID {
        writeJSON(w, 400, map[string]string{"error": "ASSERTION_NON_CORRELLEE"})
        return
    }
    // Vérification cryptographique de l'assertion et autorisation du
    // propriétaire AVANT la lecture (Ed25519 + JCS + opération + owner).
    if err := s.verifierAssertion(d.Assertion, d.OwnerID, "mission-firefox.lookup"); err != nil {
        writeJSON(w, 401, map[string]string{"error": err.Error()})
        return
    }
    if s.registre == nil {
        writeJSON(w, 409, map[string]string{"code": mission.LookupReconciliation})
        return
    }
    res, err := s.registre.Lookup(d.OwnerID, d.Cle, d.Empreinte)
    if err != nil {
        writeJSON(w, 409, map[string]string{"code": res.Code})
        return
    }
    if res.Code == mission.LookupTrouve && s.moteur != nil {
        s.moteur.mu.Lock()
        job := s.moteur.jobs[res.JobID]
        if job != nil { res.Etat = job.Etat }
        s.moteur.mu.Unlock()
        if job == nil {
            writeJSON(w, 409, map[string]string{"code": mission.LookupReconciliation})
            return
        }
    }
    switch res.Code {
    case mission.LookupConflit, mission.LookupReconciliation:
        writeJSON(w, 409, map[string]string{"code": res.Code})
    default:
        writeJSON(w, 200, res)
    }
}

