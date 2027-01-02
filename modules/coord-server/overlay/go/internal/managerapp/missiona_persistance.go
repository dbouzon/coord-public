// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "os"
    "path/filepath"
    "time"
)

// Les métadonnées sont écrites avant le démarrage du processus. Une exécution
// interrompue au redémarrage reste consultable et ne fait jamais l'objet d'un rejeu.
type missionAEtatDurable struct {
    ID string `json:"id"`
    Etat string `json:"etat"`
    Code int `json:"code"`
    Fin time.Time `json:"fin"`
}

func idMissionAValide(id string) bool {
    if len(id) != 32 { return false }
    _, err := hex.DecodeString(id)
    return err == nil
}

func (j *missionAJobs) sauverEtat(job *missionAJob) error {
    if !filepath.IsAbs(j.racine) || !idMissionAValide(job.ID) { return errors.New("stockage Mission A invalide") }
    dossier := filepath.Join(j.racine, ".jobs")
    if err := os.MkdirAll(dossier, 0700); err != nil { return err }
    f, err := os.CreateTemp(dossier, ".etat-*")
    if err != nil { return err }
    nom := f.Name()
    defer os.Remove(nom)
    etat := missionAEtatDurable{ID:job.ID, Etat:job.Etat, Code:job.Code, Fin:job.fin}
    if err := json.NewEncoder(f).Encode(etat); err != nil { f.Close(); return err }
    if err := f.Sync(); err != nil { f.Close(); return err }
    if err := f.Close(); err != nil { return err }
    if err := os.Rename(nom, filepath.Join(dossier, job.ID+".json")); err != nil { return err }
    rep, err := os.Open(dossier)
    if err != nil { return err }
    defer rep.Close()
    return rep.Sync()
}

func (j *missionAJobs) restaurerEtats() error {
    if j.racine == "" { return nil } // moteur non configuré
    if !filepath.IsAbs(j.racine) { return errors.New("racine Mission A non absolue") }
    dossier := filepath.Join(j.racine, ".jobs")
    entrees, err := os.ReadDir(dossier)
    if os.IsNotExist(err) { return nil }
    if err != nil { return err }
    for _, entree := range entrees {
        if entree.IsDir() || filepath.Ext(entree.Name()) != ".json" { continue }
        id := entree.Name()[:len(entree.Name())-5]
        if !idMissionAValide(id) { return errors.New("identifiant Mission A persistant invalide") }
        b, err := os.ReadFile(filepath.Join(dossier, entree.Name()))
        if err != nil { return err }
        var e missionAEtatDurable
        if err := json.Unmarshal(b, &e); err != nil || e.ID != id {
            return fmt.Errorf("état Mission A invalide pour %s", id)
        }
        switch e.Etat {
        case "EN_COURS":
            e.Etat, e.Code, e.Fin = "INTERROMPUE", -1, time.Now().UTC()
        case "TERMINEE", "ECHEC", "INTERROMPUE":
        default:
            return fmt.Errorf("état Mission A inconnu pour %s", id)
        }
        job := &missionAJob{ID:id, Etat:e.Etat, Code:e.Code, fin:e.Fin, dossier:filepath.Join(j.racine, id)}
        j.jobs[id] = job
        if err := j.sauverEtat(job); err != nil { return err }
    }
    return nil
}
