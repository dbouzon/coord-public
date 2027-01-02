// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "crypto/rand"
    "encoding/hex"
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

// missionVscodeService expose la définition scellée mission-vscode (issue #274)
// et valide les demandes reçues contre son schéma d'entrée. L'enregistrement se
// fait dans le Catalogue en brouillon. L'exécution simulée ne s'active que sur
// autorisation explicite du pilote (COORD_MISSION_VSCODE_EXECUTION=simulee) : la
// définition est alors approuvée dans le Catalogue et un moteur simulé déterministe
// (aucun appel LLM, aucun réseau) produit le livrable. Sans autorisation,
// l'exécution reste non configurée (503 EXECUTION_NON_CONFIGUREE).
type missionVscodeService struct {
    definition mission.Definition
    catalogue  *mission.Catalogue
    execution  bool
    mu         sync.Mutex
    jobs       map[string]*missionVscodeJob
}

type missionVscodeJob struct {
    ID       string         `json:"id"`
    Etat     string         `json:"etat"`
    Resultat map[string]any `json:"resultat,omitempty"`
    Fin      time.Time      `json:"-"`
}

func nouveauMissionVscodeService() (*missionVscodeService, error) {
    d, err := mission.DefinitionMissionVscode()
    if err != nil {
        return nil, err
    }
    cat := mission.NouveauCatalogue()
    if err := cat.CreerDefinition(d); err != nil {
        return nil, err
    }
    s := &missionVscodeService{definition: d, catalogue: cat, jobs: map[string]*missionVscodeJob{}}
    if os.Getenv("COORD_MISSION_VSCODE_EXECUTION") == "simulee" {
        if err := cat.Approuver(d.ID, d.Version, "pilote"); err != nil {
            return nil, err
        }
        s.execution = true
    }
    return s, nil
}

// metierSimule est le moteur simulé : déterministe, sans LLM, sans réseau,
// sans lecture de fichiers. Le livrable est conforme au schéma de sortie scellé.
func (s *missionVscodeService) metierSimule(id, tache string) map[string]any {
    trace, _ := json.Marshal([]map[string]string{
        {"etape": "reception", "detail": "demande admise et validée contre le schéma d'entrée scellé"},
        {"etape": "analyse", "detail": "tâche décomposée par le moteur simulé (aucun appel LLM)"},
        {"etape": "execution_simulee", "detail": "exécution déterministe de la tâche demandée"},
        {"etape": "livraison", "detail": "livrable remis au pilote"},
    })
    return map[string]any{
        "mission_id": id,
        "rapport":    "Mission simulée « " + tache + " » exécutée par le moteur déterministe du Manager (aucun appel LLM).",
        "trace":      string(trace),
        "fin":        time.Now().UTC().Format(time.RFC3339),
    }
}

type configMissionVscode struct {
    Type     string `json:"type"`
    Tache    string `json:"tache"`
    Depot    string `json:"depot,omitempty"`
    Branche  string `json:"branche,omitempty"`
    Consigne string `json:"consigne,omitempty"`
}

// validerMissionVscode applique le contrat de la définition scellée : type
// exactement "mission-vscode", tache non vide, champs optionnels textuels,
// aucun champ inconnu (DisallowUnknownFields + schéma additionalProperties=false).
func (s *missionVscodeService) validerMissionVscode(c configMissionVscode) bool {
    if c.Type != "mission-vscode" || strings.TrimSpace(c.Tache) == "" {
        return false
    }
    entree := map[string]any{"type": c.Type, "tache": c.Tache}
    if c.Depot != "" { entree["depot"] = c.Depot }
    if c.Branche != "" { entree["branche"] = c.Branche }
    if c.Consigne != "" { entree["consigne"] = c.Consigne }
    return mission.ValiderEntree(s.definition, entree) == nil
}

// Aucun chemin, commande ou secret n'est accepté dans une requête.
func (s *missionVscodeService) servir(w http.ResponseWriter, r *http.Request) {
    const base = "/api/missions/mission-vscode"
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
        })
        return
    }
    if r.URL.Path == base && r.Method == http.MethodPost {
        var c configMissionVscode
        dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
        dec.DisallowUnknownFields()
        if err := dec.Decode(&c); err != nil || !s.validerMissionVscode(c) {
            writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
            return
        }
        var extra any
        if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
            writeJSON(w, 400, map[string]string{"error": "PARAMETRES_INVALIDES"})
            return
        }
        if !s.execution {
            writeJSON(w, 503, map[string]string{"error": "EXECUTION_NON_CONFIGUREE"})
            return
        }
        var id [16]byte
        if _, err := rand.Read(id[:]); err != nil {
            writeJSON(w, 500, map[string]string{"error": "ID_INDISPONIBLE"})
            return
        }
        nom := hex.EncodeToString(id[:])
        resultat := s.metierSimule(nom, c.Tache)
        if err := mission.ValiderSortie(s.definition, resultat); err != nil {
            writeJSON(w, 500, map[string]string{"error": "SORTIE_INVALIDE"})
            return
        }
        s.mu.Lock()
        s.jobs[nom] = &missionVscodeJob{ID: nom, Etat: "TERMINEE", Resultat: resultat, Fin: time.Now().UTC()}
        s.mu.Unlock()
        writeJSON(w, 202, map[string]string{"id": nom, "etat": "TERMINEE"})
        return
    }
    if rest, ok := strings.CutPrefix(r.URL.Path, base+"/"); ok && r.Method == http.MethodGet {
        s.mu.Lock()
        job, ok := s.jobs[rest]
        s.mu.Unlock()
        if !ok {
            http.NotFound(w, r)
            return
        }
        corps := map[string]any{"id": job.ID, "etat": job.Etat}
        if job.Etat != "EN_COURS" {
            corps["resultat"] = job.Resultat
        }
        writeJSON(w, 200, corps)
        return
    }
    http.NotFound(w, r)
}
