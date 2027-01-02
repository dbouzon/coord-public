// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "bytes"
    "crypto/rand"
    "encoding/hex"
    "encoding/json"
    "errors"
    "io"
    "net/http"
    "net/url"
    "os"
    "os/exec"
    "path/filepath"
    "strconv"
    "strings"
    "sync"
    "time"

    "coordengine/internal/manager/mission"
)

type configMissionA struct {
    Theme string `json:"theme"`
    Modeles map[string]string `json:"modeles"`
    Gateway string `json:"gateway"`
    Timeout int `json:"timeout_s"`
    TimeoutActeur1 int `json:"timeout_acteur1_s"`
    Silence int `json:"silence_s"`
    Critique int `json:"critique_s"`
    MaxMessages int `json:"max_messages"`
}

func defautsMissionA() configMissionA {
    return configMissionA{
        Modeles: map[string]string{"proposant":"mistral/mistral-small-latest", "ameliorateur":"deepseek/deepseek-flash", "evaluateur":"anthropic/claude-haiku-5-5"},
        Gateway:"http://127.0.0.1:8788/v1/chat/completions",
        Timeout:5, TimeoutActeur1:60, Silence:5, Critique:5, MaxMessages:24,
    }
}

func validerMissionA(c configMissionA) bool {
    if strings.TrimSpace(c.Theme) == "" || len(c.Modeles) != 3 { return false }
    for _, role := range []string{"proposant", "ameliorateur", "evaluateur"} {
        if strings.TrimSpace(c.Modeles[role]) == "" { return false }
    }
    u, err := url.Parse(c.Gateway)
    if err != nil || u.Scheme != "http" || (u.Hostname() != "127.0.0.1" && u.Hostname() != "::1") ||
        u.Port() == "" || u.Path != "/v1/chat/completions" || u.User != nil || u.RawQuery != "" || u.Fragment != "" { return false }
    return c.Timeout > 0 && c.Timeout <= 5 && c.TimeoutActeur1 > 0 && c.TimeoutActeur1 <= 60 &&
        c.Silence > 0 && c.Silence <= 5 && c.Critique > 0 && c.Critique <= 5 &&
        c.MaxMessages > 0
}

type missionAJob struct {
    ID string `json:"id"`
    Etat string `json:"etat"`
    Code int `json:"code"`
    dossier string
    fin time.Time
}

type missionAJobs struct {
    mu sync.Mutex
    script, racine, actif string
    jobs map[string]*missionAJob
    retention time.Duration
    intervalleBalayage time.Duration
    arret chan struct{}
    recuperationErr error
}

// nouveauMissionAJobs construit le registre de jobs. La retention des
// dossiers de resultats (defaut 24 h, COORD_MISSIONA_RETENTION_H) est bornee :
// aucun fichier de mission n'est conserve au-dela, y compris cote Manager.
func nouveauMissionAJobs(script, racine string) *missionAJobs {
    retention := 24 * time.Hour
    if h := os.Getenv("COORD_MISSIONA_RETENTION_H"); h != "" {
        if n, err := strconv.Atoi(h); err == nil && n > 0 {
            retention = time.Duration(n) * time.Hour
        }
    }
    return nouveauMissionAJobsAvec(script, racine, retention, time.Minute)
}

func nouveauMissionAJobsAvec(script, racine string, retention, intervalle time.Duration) *missionAJobs {
    j := &missionAJobs{script:script, racine:racine, jobs:make(map[string]*missionAJob),
        retention: retention, intervalleBalayage: intervalle, arret: make(chan struct{})}
    j.recuperationErr = j.restaurerEtats()
    if j.recuperationErr == nil { j.balayer() } // purge au demarrage des dossiers echus
    go j.boucleBalayage()
    return j
}

// boucleBalayage purge periodiquement les dossiers des jobs terminaux echus.
func (j *missionAJobs) boucleBalayage() {
    t := time.NewTicker(j.intervalleBalayage)
    defer t.Stop()
    for {
        select {
        case <-j.arret:
            return
        case <-t.C:
            j.balayer()
        }
    }
}

// balayer supprime les dossiers des jobs terminaux dont la fin a plus de
// retention. Le job reste interrogeable (id, etat, code) mais ses fichiers
// sont purges : la livraison reelle est assuree par la passerelle v2.
func (j *missionAJobs) balayer() {
    j.mu.Lock()
    defer j.mu.Unlock()
    seuil := time.Now().UTC().Add(-j.retention)
    for _, job := range j.jobs {
        if job.Etat == "EN_COURS" || job.dossier == "" || job.fin.IsZero() || job.fin.After(seuil) {
            continue
        }
        if os.RemoveAll(job.dossier) == nil {
            job.dossier = ""
        }
    }

}

func (j *missionAJobs) disponible() bool {
    if j.recuperationErr != nil { return false }
    if !filepath.IsAbs(j.script) || !filepath.IsAbs(j.racine) || os.Getenv("COORD_BRIDGE_JETON") == "" { return false }
    s, err := os.Stat(j.script)
    return err == nil && s.Mode().IsRegular()
}

// lancerInterne : lancement RÉEL du moteur partagé Mission A (processus
// python3 -I script vérifié), utilisé par la route missiona ET par la
// délégation mission-firefox. Un seul job actif à la fois (Mission A unique).
func (j *missionAJobs) lancerInterne(c configMissionA) (string, error) {
    if !j.disponible() { return "", errors.New("EXECUTION_NON_CONFIGUREE") }
    j.mu.Lock()
    defer j.mu.Unlock()
    if j.actif != "" { return "", errors.New("MISSION_ACTIVE") }
    var id [16]byte
    if _, err := rand.Read(id[:]); err != nil { return "", errors.New("ID_INDISPONIBLE") }
    nom := hex.EncodeToString(id[:])
    if err := os.MkdirAll(j.racine, 0700); err != nil { return "", errors.New("DOSSIER_INDISPONIBLE") }
    dossier := filepath.Join(j.racine, nom)
    data, err := json.Marshal(c)
    if err != nil { return "", errors.New("CONFIGURATION_INVALIDE") }
    cmd := exec.Command("python3", "-I", j.script, "--config", "-", "--sortie", dossier)
    cmd.Stdin = bytes.NewReader(data)
    job := &missionAJob{ID: nom, Etat: "EN_COURS", Code: -1, dossier: dossier}
    if err := j.sauverEtat(job); err != nil { return "", errors.New("PERSISTANCE_IMPOSSIBLE") }
    if err := cmd.Start(); err != nil {
        job.Etat, job.fin = "ECHEC", time.Now().UTC()
        _ = j.sauverEtat(job)
        return "", errors.New("DEMARRAGE_IMPOSSIBLE")
    }
    j.jobs[nom], j.actif = job, nom
    go func() {
        err := cmd.Wait()
        j.mu.Lock()
        defer j.mu.Unlock()
        if cmd.ProcessState != nil { job.Code = cmd.ProcessState.ExitCode() }
        job.Etat = "TERMINEE"
        if err != nil { job.Etat = "ECHEC" }
        job.fin = time.Now().UTC()
        if err := j.sauverEtat(job); err != nil {
            // Le fichier EN_COURS sera restauré comme INTERROMPUE.
            job.Etat = "INTERROMPUE"
        }
        j.actif = ""
    }()
    return nom, nil
}

// Le chemin du programme et celui des résultats sont fixés au démarrage du service.
// Aucun chemin, commande ou secret n'est accepté dans une requête.
func (j *missionAJobs) servir(w http.ResponseWriter, r *http.Request) {
    const base = "/api/missions/missiona"
    if r.URL.Path == base && r.Method == http.MethodGet {
        d, err := mission.DefinitionMissionA()
        if err != nil { writeJSON(w, 500, map[string]string{"error":"DEFINITION_INVALIDE"}); return }
        writeJSON(w, 200, map[string]any{"definition":d, "configuration":defautsMissionA(), "execution_disponible":j.disponible()})
        return
    }
    if r.URL.Path == base && r.Method == http.MethodPost {
        c := defautsMissionA()
        dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
        dec.DisallowUnknownFields()
        if err := dec.Decode(&c); err != nil || !validerMissionA(c) {
            writeJSON(w, 400, map[string]string{"error":"CONFIGURATION_INVALIDE"}); return
        }
        var extra any
        if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
            writeJSON(w, 400, map[string]string{"error":"CONFIGURATION_INVALIDE"}); return
        }
        if !j.disponible() { writeJSON(w, 503, map[string]string{"error":"EXECUTION_NON_CONFIGUREE"}); return }
        nom, err := j.lancerInterne(c)
        if err != nil {
            writeJSON(w, 409, map[string]string{"error": err.Error()})
            return
        }
        writeJSON(w, 202, map[string]string{"id": nom, "etat": "EN_COURS"})
        return
    }
    // Route interne loopback : octets bruts d'un fichier resultat d'un job.
    // Le nom est une constante autorisee, jamais un chemin fourni par l'appelant.
    if r.Method == http.MethodGet {
        if rest, ok := strings.CutPrefix(r.URL.Path, base+"/"); ok {
            if parties := strings.Split(rest, "/"); len(parties) == 3 && parties[1] == "fichiers" {
                nom := parties[2]
                if nom != "livrable.txt" && nom != "trace.json" {
                    http.NotFound(w, r)
                    return
                }
                j.mu.Lock()
                job, ok := j.jobs[parties[0]]
                j.mu.Unlock()
                if !ok || job.dossier == "" { http.NotFound(w, r); return }
                b, err := os.ReadFile(filepath.Join(job.dossier, nom))
                if err != nil { http.NotFound(w, r); return }
                typ := "text/plain; charset=utf-8"
                if nom == "trace.json" { typ = "application/json; charset=utf-8" }
                w.Header().Set("Content-Type", typ)
                w.Header().Set("Content-Length", strconv.Itoa(len(b)))
                w.Header().Set("Cache-Control", "no-store")
                w.WriteHeader(http.StatusOK)
                _, _ = w.Write(b)
                return
            }
        }
    }
    if strings.HasPrefix(r.URL.Path, base+"/") && r.Method == http.MethodGet {
        id := strings.TrimPrefix(r.URL.Path, base+"/")
        j.mu.Lock()
        job, ok := j.jobs[id]
        if !ok { j.mu.Unlock(); http.NotFound(w, r); return }
        copie := *job
        j.mu.Unlock()
        resultat := map[string]any{"id":copie.ID, "etat":copie.Etat, "code":copie.Code}
        if copie.Etat != "EN_COURS" && copie.dossier != "" {
            if b, err := os.ReadFile(filepath.Join(copie.dossier, "livrable.txt")); err == nil {
                resultat["synthese"] = string(b)
            }
            if b, err := os.ReadFile(filepath.Join(copie.dossier, "trace.json")); err == nil && json.Valid(b) {
                resultat["trace"] = json.RawMessage(b)
            }
        }
        writeJSON(w, 200, resultat)
        return
    }
    http.NotFound(w, r)
}

