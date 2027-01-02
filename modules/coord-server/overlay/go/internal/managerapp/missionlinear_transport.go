// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "crypto/sha256"
    "database/sql"
    "encoding/base64"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "log"
    "os"
    "path/filepath"
    "strings"
    "time"

    "coordengine/internal/coordlang"
    "coordengine/internal/coordrail"
    "coordengine/internal/manager/mission"
)

const linearAdresseMission = "mission-linear@coord"
const linearAdresseClient = "coord-linear@connecteur"

// Ce transport optionnel partage le service et la base d'association du Manager.
// La configuration est fournie explicitement par le pilote.
type linearTransportConfig struct {
    Machine string `json:"machine"`
    Jetons string `json:"jetons"`
    BusDB string `json:"bus_db"`
}

type linearDemandeLang struct {
    Identifiant string `json:"identifiant"`
    Espace string `json:"espace"`
    Session string `json:"session"`
    Issue string `json:"issue"`
    Titre string `json:"titre"`
    Texte string `json:"texte"`
    Echeance string `json:"echeance"`
}

// Une réponse de refus utilise aussi un identifiant et une date stables.
func paquetReponseLinear(p coordlang.Paquet, etat, texte string) (coordlang.Paquet, error) {
    var vide coordlang.Paquet
    corps, err := json.Marshal(map[string]string{"identifiant":p.ID, "etat":etat, "texte":texte})
    if err != nil { return vide, err }
    h := sha256.Sum256([]byte("coord-linear-reponse:" + p.ID))
    h[6] = (h[6] & 15) | 0x50
    h[8] = (h[8] & 63) | 0x80
    id := fmt.Sprintf("%x-%x-%x-%x-%x", h[:4], h[4:6], h[6:8], h[8:10], h[10:16])
    rep := coordlang.Paquet{ID:id, LangVersion:coordlang.LangVersion08, Tour:p.Tour,
        Depart:linearAdresseMission, Arrivee:linearAdresseClient, Intention:coordlang.IntentionInfo,
        Horodatage:p.Horodatage, Payload:string(corps)}
    rep.Empreinte, err = coordlang.EmpreinteJCS(rep)
    if err != nil { return vide, err }
    return rep, nil
}

// reponseLinear lie une demande du transport à l'instance choisie dans Manager.
// Le paquet de réponse est conservé avant son dépôt pour permettre une reprise
// avec le même identifiant et la même empreinte.
func (s *missionLinearService) reponseLinear(p coordlang.Paquet) (coordlang.Paquet, error) {
    var vide coordlang.Paquet
    if !s.execution || p.Depart != linearAdresseClient || p.Arrivee != linearAdresseMission || p.Intention != coordlang.IntentionDemande {
        return vide, errInstanceRefusee
    }
    var d linearDemandeLang
    if err := json.Unmarshal([]byte(p.Payload), &d); err != nil {
        return paquetReponseLinear(p, "erreur", "DEMANDE_INVALIDE")
    }
    if d.Identifiant != p.ID || !linearID(d.Identifiant) || strings.TrimSpace(d.Session) == "" ||
        strings.TrimSpace(d.Espace) == "" || strings.TrimSpace(d.Issue) == "" {
        return paquetReponseLinear(p, "erreur", "DEMANDE_INVALIDE")
    }
    if _, err := time.Parse(time.RFC3339, d.Echeance); err != nil {
        return paquetReponseLinear(p, "erreur", "DEMANDE_INVALIDE")
    }
    canon, err := json.Marshal(d)
    if err != nil { return vide, err }
    somme := sha256.Sum256(canon)
    empreinte := hex.EncodeToString(somme[:])
    if _, err := s.db.Exec("INSERT OR IGNORE INTO linear_entrees(id,empreinte) VALUES(?,?)", d.Identifiant, empreinte); err != nil { return vide, err }
    var ancienne string
    if err := s.db.QueryRow("SELECT empreinte FROM linear_entrees WHERE id=?", d.Identifiant).Scan(&ancienne); err != nil { return vide, err }
    if ancienne != empreinte { return vide, errConflitLinear }
    // Une décision déjà préparée survit à un changement d'association.
    var brut string
    err = s.db.QueryRow("SELECT paquet FROM linear_sorties WHERE id=?", d.Identifiant).Scan(&brut)
    if err == nil {
        var rep coordlang.Paquet
        err = json.Unmarshal([]byte(brut), &rep)
        return rep, err
    }
    if !errors.Is(err, sql.ErrNoRows) { return vide, err }
    var instance string
    if err := s.db.QueryRow("SELECT a.instance_id FROM linear_association a JOIN linear_instances i ON i.id=a.instance_id WHERE a.connecteur=? AND i.type=? AND i.version=?",
        "coord-linear", s.definition.ID, s.definition.Version).Scan(&instance); err != nil {
        if errors.Is(err, sql.ErrNoRows) {
            rep, err := paquetReponseLinear(p, "erreur", "INSTANCE_NON_AUTORISEE")
            if err != nil { return vide, err }
            return s.memoriserSortieLinear(d.Identifiant, rep)
        }
        return vide, err
    }
    c := configMissionLinear{Type:"mission-linear", Organisation:d.Espace, Session:d.Session,
        Issue:d.Issue, Titre:d.Titre, Texte:d.Texte, RequestID:d.Identifiant, InstanceID:instance}
    entree := map[string]any{"type":c.Type, "organisation":c.Organisation, "session":c.Session,
        "issue":c.Issue, "texte":c.Texte, "request_id":c.RequestID, "instance_id":c.InstanceID}
    if c.Titre != "" { entree["titre"] = c.Titre }
    if err := mission.ValiderEntree(s.definition, entree); err != nil { return vide, err }
    if _, err := s.executer(c); err != nil {
        if errors.Is(err, errInstanceRefusee) || errors.Is(err, errConflitLinear) {
            rep, err := paquetReponseLinear(p, "erreur", "INSTANCE_OU_DEMANDE_EN_CONFLIT")
            if err != nil { return vide, err }
            return s.memoriserSortieLinear(d.Identifiant, rep)
        }
        return vide, err
    }
    var resultat string
    if err := s.db.QueryRow("SELECT resultat FROM linear_jobs WHERE id=?", d.Identifiant).Scan(&resultat); err != nil { return vide, err }
    rep, err := paquetReponseLinear(p, "ok", resultat)
    if err != nil { return vide, err }
    return s.memoriserSortieLinear(d.Identifiant, rep)
}

func (s *missionLinearService) memoriserSortieLinear(id string, rep coordlang.Paquet) (coordlang.Paquet, error) {
    var vide coordlang.Paquet
    data, err := json.Marshal(rep)
    if err != nil { return vide, err }
    if _, err := s.db.Exec("INSERT OR IGNORE INTO linear_sorties(id,paquet) VALUES(?,?)", id, string(data)); err != nil { return vide, err }
    var brut string
    if err := s.db.QueryRow("SELECT paquet FROM linear_sorties WHERE id=?", id).Scan(&brut); err != nil { return vide, err }
    if err := json.Unmarshal([]byte(brut), &rep); err != nil { return vide, err }
    return rep, nil
}

func (s *missionLinearService) demarrerTransportLinear(chemin string) (func(), error) {
    fi, err := os.Stat(chemin)
    if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() & 0077 != 0 {
        return nil, errors.New("configuration transport Linear privée requise")
    }
    raw, err := os.ReadFile(chemin)
    if err != nil { return nil, err }
    var cfg linearTransportConfig
    if err := json.Unmarshal(raw, &cfg); err != nil { return nil, err }
    if cfg.Machine == "" || !filepath.IsAbs(cfg.Jetons) || !filepath.IsAbs(cfg.BusDB) {
        return nil, errors.New("configuration transport Linear incomplète")
    }
    if !s.execution { return nil, errors.New("exécution Linear non autorisée") }
    jetons, err := coordrail.ChargerJetons(cfg.Jetons)
    if err != nil { return nil, err }
    jeton, ok := jetons[cfg.Machine]
    if !ok { return nil, errors.New("machine Linear inconnue") }
    clientSecret := encodeLinearJeton(jeton)
    missionSecret := coordrail.NouveauJeton()
    bus, err := coordlang.NouveauBus(coordlang.Config{DB:cfg.BusDB, Production:false,
        Versions:map[string]string{coordlang.LangVersion08:"draft"}})
    if err != nil { return nil, err }
    bus.InscrireProcess("coord", []string{linearAdresseMission})
    bus.InscrireProcess("connecteur", []string{linearAdresseClient})
    bus.EmettreJeton(clientSecret, []string{linearAdresseClient}, time.Time{})
    bus.EmettreJeton(missionSecret, []string{linearAdresseMission}, time.Time{})
    c := coordrail.NouvelleCoordinatrice("coord-manager", jetons)
    e, err := c.Enregistrer("mission-linear", linearAdresseMission, "coord-connect", "")
    if err != nil { bus.Fermer(); return nil, err }
    e.AdaptateurActions = coordrail.NouveauAdaptateurActions(bus, func(m string) (string, bool) {
        return clientSecret, m == cfg.Machine
    })
    go func() { if err := c.Servir(nil); err != nil { log.Printf("transport Linear découverte arrêté: %v", err) } }()
    go func() { if err := coordrail.ServirConnecteur(e); err != nil { log.Printf("transport Linear arrêté: %v", err) } }()
    done := make(chan struct{})
    fini := make(chan struct{})
    go func() {
        defer close(fini)
        for {
            select { case <-done: return; case <-time.After(150*time.Millisecond): }
            l, rejet := bus.Boite(linearAdresseMission, missionSecret)
            if rejet != nil || l.Paquet.ID == "" { continue }
            rep, err := s.reponseLinear(l.Paquet)
            if err != nil { continue }
            _, rejet = bus.Deposer(rep, missionSecret, coordlang.LangVersion08)
            if rejet != nil {
                if rejet.Code != coordlang.CodeDuplicateID { continue }
                empreinte, connue, err := bus.EmpreinteEnregistrée(rep.ID)
                if err != nil || !connue || empreinte != rep.Empreinte { continue }
            }
            _ = bus.Ack(linearAdresseMission, l.Paquet.ID, missionSecret)
        }
    }()
    return func() { close(done); <-fini; c.Arrêter(); _ = bus.Fermer() }, nil
}

func encodeLinearJeton(b []byte) string { return base64.StdEncoding.EncodeToString(b) }
