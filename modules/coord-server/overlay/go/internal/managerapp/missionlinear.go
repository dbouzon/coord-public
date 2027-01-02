// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "crypto/rand"
    "crypto/sha256"
    "database/sql"
    "encoding/hex"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "os"
    "path/filepath"
    "strings"
    "time"

    "coordengine/internal/manager/mission"
    _ "modernc.org/sqlite"
)

type missionLinearService struct {
    definition mission.Definition
    catalogue *mission.Catalogue
    execution bool
    db *sql.DB
}

type configMissionLinear struct {
    Type string `json:"type"`
    Organisation string `json:"organisation"`
    Session string `json:"session"`
    Issue string `json:"issue"`
    Titre string `json:"titre,omitempty"`
    Texte string `json:"texte"`
    EcheanceS int `json:"echeance_s,omitempty"`
    RequestID string `json:"request_id,omitempty"`
    InstanceID string `json:"instance_id,omitempty"`
}

type linearInstance struct {
    ID string `json:"id"`
    Type string `json:"type"`
    Version string `json:"version"`
}

type linearAssociation struct {
    Connecteur string `json:"connecteur"`
    InstanceID string `json:"instance_id"`
    Type string `json:"type"`
    Version string `json:"version"`
}

func nouveauMissionLinearService() (*missionLinearService, error) {
    d, err := mission.DefinitionMissionLinear()
    if err != nil { return nil, err }
    cat := mission.NouveauCatalogue()
    if err := cat.CreerDefinition(d); err != nil { return nil, err }
    s := &missionLinearService{definition:d, catalogue:cat}
    if os.Getenv("COORD_MISSION_LINEAR_EXECUTION") == "simulee" {
        if err := cat.Approuver(d.ID, d.Version, "pilote"); err != nil { return nil, err }
        s.execution = true
    }
    path := os.Getenv("COORD_MISSION_LINEAR_DB")
    if path == "" {
        dir, err := os.UserConfigDir()
        if err != nil { return nil, err }
        path = filepath.Join(dir, "coord", "mission-linear.db")
    }
    if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil { return nil, err }
    db, err := sql.Open("sqlite", path)
    if err != nil { return nil, err }
    db.SetMaxOpenConns(1)
    for _, q := range []string{
        "PRAGMA journal_mode=WAL", "PRAGMA synchronous=FULL", "PRAGMA busy_timeout=5000",
        "CREATE TABLE IF NOT EXISTS linear_instances (id TEXT PRIMARY KEY, type TEXT NOT NULL, version TEXT NOT NULL)",
        "CREATE TABLE IF NOT EXISTS linear_association (connecteur TEXT PRIMARY KEY, instance_id TEXT NOT NULL)",
        "CREATE TABLE IF NOT EXISTS linear_jobs (id TEXT PRIMARY KEY, empreinte TEXT NOT NULL, resultat TEXT NOT NULL)",
        "CREATE TABLE IF NOT EXISTS linear_sorties (id TEXT PRIMARY KEY, paquet TEXT NOT NULL)",
        "CREATE TABLE IF NOT EXISTS linear_entrees (id TEXT PRIMARY KEY, empreinte TEXT NOT NULL)",
    } {
        if _, err := db.Exec(q); err != nil { db.Close(); return nil, err }
    }
    s.db = db
    return s, nil
}

func decodeLinearJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
    dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
    dec.DisallowUnknownFields()
    if err := dec.Decode(dst); err != nil { return false }
    var extra any
    return errors.Is(dec.Decode(&extra), io.EOF)
}

func linearID(s string) bool {
    if len(s) == 0 || len(s) > 128 { return false }
    for _, c := range s {
        if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
            c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.') { return false }
    }
    return true
}

// La trace décrit uniquement la simulation locale. Les échanges Net/Lang et
// Linear doivent être observés par les harnais du connecteur.
func (s *missionLinearService) metierSimule(id string, c configMissionLinear) map[string]any {
    trace, _ := json.Marshal([]map[string]string{
        {"etape":"simulation", "detail":"Réponse simulée par mission-linear ; aucun appel externe effectué."},
    })
    return map[string]any{"mission_id":id, "etat":"repondue", "trace":string(trace),
        "fin":time.Now().UTC().Format(time.RFC3339)}
}

func (s *missionLinearService) validerMissionLinear(c configMissionLinear) bool {
    if c.Type != "mission-linear" || strings.TrimSpace(c.Organisation) == "" ||
        strings.TrimSpace(c.Session) == "" || strings.TrimSpace(c.Issue) == "" ||
        strings.TrimSpace(c.Texte) == "" || c.EcheanceS < 0 ||
        (c.RequestID != "" && !linearID(c.RequestID)) ||
        (c.InstanceID != "" && !linearID(c.InstanceID)) { return false }
    entree := map[string]any{"type":c.Type,"organisation":c.Organisation,"session":c.Session,"issue":c.Issue,"texte":c.Texte}
    if c.Titre != "" { entree["titre"] = c.Titre }
    if c.EcheanceS != 0 { entree["echeance_s"] = c.EcheanceS }
    if c.RequestID != "" { entree["request_id"] = c.RequestID }
    if c.InstanceID != "" { entree["instance_id"] = c.InstanceID }
    return mission.ValiderEntree(s.definition, entree) == nil
}

func (s *missionLinearService) servirAssociation(w http.ResponseWriter, r *http.Request, path string) {
    switch path {
    case "/instances":
        if r.Method == http.MethodGet {
            rows, err := s.db.Query("SELECT id,type,version FROM linear_instances ORDER BY id")
            if err != nil { writeJSON(w,500,map[string]string{"error":"BASE_INDISPONIBLE"}); return }
            defer rows.Close()
            list := []linearInstance{}
            for rows.Next() {
                var i linearInstance
                if rows.Scan(&i.ID,&i.Type,&i.Version) != nil { writeJSON(w,500,map[string]string{"error":"BASE_INDISPONIBLE"}); return }
                list = append(list,i)
            }
            if rows.Err() != nil { writeJSON(w,500,map[string]string{"error":"BASE_INDISPONIBLE"}); return }
            writeJSON(w,200,list); return
        }
        if r.Method == http.MethodPost {
            var i linearInstance
            if !decodeLinearJSON(w,r,&i) || !linearID(i.ID) || i.Type != s.definition.ID || i.Version != s.definition.Version {
                writeJSON(w,400,map[string]string{"error":"PARAMETRES_INVALIDES"}); return
            }
            _, err := s.db.Exec("INSERT INTO linear_instances(id,type,version) VALUES(?,?,?)",i.ID,i.Type,i.Version)
            if err != nil { writeJSON(w,409,map[string]string{"error":"INSTANCE_NON_CREEE"}); return }
            writeJSON(w,201,i); return
        }
    case "/association":
        if r.Method == http.MethodGet {
            var id string
            err := s.db.QueryRow("SELECT instance_id FROM linear_association WHERE connecteur=?", "coord-linear").Scan(&id)
            if errors.Is(err,sql.ErrNoRows) { writeJSON(w,200,map[string]string{}); return }
            if err != nil { writeJSON(w,500,map[string]string{"error":"BASE_INDISPONIBLE"}); return }
            writeJSON(w,200,linearAssociation{"coord-linear",id,s.definition.ID,s.definition.Version}); return
        }
        if r.Method == http.MethodPost {
            var a linearAssociation
            if !decodeLinearJSON(w,r,&a) || a.Connecteur != "coord-linear" || !linearID(a.InstanceID) ||
                a.Type != s.definition.ID || a.Version != s.definition.Version {
                writeJSON(w,400,map[string]string{"error":"PARAMETRES_INVALIDES"}); return
            }
            res, err := s.db.Exec("INSERT INTO linear_association(connecteur,instance_id) SELECT ?,id FROM linear_instances WHERE id=? AND type=? AND version=? ON CONFLICT(connecteur) DO UPDATE SET instance_id=excluded.instance_id",
                a.Connecteur,a.InstanceID,a.Type,a.Version)
            if err != nil { writeJSON(w,500,map[string]string{"error":"BASE_INDISPONIBLE"}); return }
            n, err := res.RowsAffected()
            if err != nil || n != 1 { writeJSON(w,404,map[string]string{"error":"INSTANCE_INCONNUE"}); return }
            writeJSON(w,200,a); return
        }
    }
    http.NotFound(w,r)
}

// Une demande stable est mémorisée avec son empreinte et son résultat.
// Un rejeu identique retourne le résultat initial, y compris après redémarrage.
func (s *missionLinearService) executer(c configMissionLinear) (string, error) {
    id := c.RequestID
    if id == "" {
        var raw [16]byte
        if _, err := rand.Read(raw[:]); err != nil { return "",err }
        id = hex.EncodeToString(raw[:])
    }
    payload, err := json.Marshal(c)
    if err != nil { return "",err }
    sum := sha256.Sum256(payload)
    fingerprint := hex.EncodeToString(sum[:])
    tx, err := s.db.Begin()
    if err != nil { return "",err }
    defer tx.Rollback()
    if c.InstanceID == "" { return "", errInstanceRefusee }
    {
        var id string
        if err := tx.QueryRow("SELECT instance_id FROM linear_association WHERE connecteur=?", "coord-linear").Scan(&id); err != nil || id != c.InstanceID {
            return "", errInstanceRefusee
        }
    }
    var old, result string
    err = tx.QueryRow("SELECT empreinte,resultat FROM linear_jobs WHERE id=?",id).Scan(&old,&result)
    if err == nil {
        if old != fingerprint { return "",errConflitLinear }
        return id,tx.Commit()
    }
    if !errors.Is(err,sql.ErrNoRows) { return "",err }
    out := s.metierSimule(id,c)
    if err := mission.ValiderSortie(s.definition,out); err != nil { return "",err }
    data, err := json.Marshal(out)
    if err != nil { return "",err }
    if _, err := tx.Exec("INSERT INTO linear_jobs(id,empreinte,resultat) VALUES(?,?,?)",id,fingerprint,string(data)); err != nil { return "",err }
    if err := tx.Commit(); err != nil { return "",err }
    return id,nil
}

var errConflitLinear = errors.New("requête différente pour cet identifiant")
var errInstanceRefusee = errors.New("instance non associée")

func (s *missionLinearService) servir(w http.ResponseWriter, r *http.Request) {
    const base = "/api/missions/mission-linear"
    if r.URL.Path == base+"/instances" || r.URL.Path == base+"/association" {
        s.servirAssociation(w,r,strings.TrimPrefix(r.URL.Path,base)); return
    }
    if r.URL.Path == base && r.Method == http.MethodGet {
        _, statut, err := s.catalogue.Obtenir(s.definition.ID,s.definition.Version)
        if err != nil { writeJSON(w,500,map[string]string{"error":"DEFINITION_INVALIDE"}); return }
        writeJSON(w,200,map[string]any{"definition":s.definition,"disponibilite":string(statut.Statut),"execution_disponible":s.execution}); return
    }
    if r.URL.Path == base && r.Method == http.MethodPost {
        var c configMissionLinear
        if !decodeLinearJSON(w,r,&c) || !s.validerMissionLinear(c) {
            writeJSON(w,400,map[string]string{"error":"PARAMETRES_INVALIDES"}); return
        }
        if !s.execution { writeJSON(w,503,map[string]string{"error":"EXECUTION_NON_CONFIGUREE"}); return }
        id, err := s.executer(c)
        if errors.Is(err,errConflitLinear) { writeJSON(w,409,map[string]string{"error":"CONFLIT_IDENTIFIANT"}); return }
        if errors.Is(err,errInstanceRefusee) { writeJSON(w,403,map[string]string{"error":"INSTANCE_NON_AUTORISEE"}); return }
        if err != nil { writeJSON(w,500,map[string]string{"error":"EXECUTION_ECHEC"}); return }
        writeJSON(w,202,map[string]string{"id":id,"etat":"TERMINEE"}); return
    }
    if id, ok := strings.CutPrefix(r.URL.Path,base+"/"); ok && r.Method == http.MethodGet {
        var result string
        err := s.db.QueryRow("SELECT resultat FROM linear_jobs WHERE id=?",id).Scan(&result)
        if errors.Is(err,sql.ErrNoRows) { http.NotFound(w,r); return }
        if err != nil { writeJSON(w,500,map[string]string{"error":"BASE_INDISPONIBLE"}); return }
        var out map[string]any
        if json.Unmarshal([]byte(result),&out) != nil { writeJSON(w,500,map[string]string{"error":"RESULTAT_INVALIDE"}); return }
        writeJSON(w,200,map[string]any{"id":id,"etat":"TERMINEE","resultat":out}); return
    }
    http.NotFound(w,r)
}

