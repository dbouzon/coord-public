// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
    "encoding/json"
    "errors"
    "testing"

    "coordengine/internal/coordlang"
)

func TestLinearTransportAssociationEtRejeu(t *testing.T) {
    t.Setenv("COORD_MISSION_LINEAR_DB", t.TempDir()+"/linear.db")
    t.Setenv("COORD_MISSION_LINEAR_EXECUTION", "simulee")
    s, err := nouveauMissionLinearService()
    if err != nil { t.Fatal(err) }
    defer s.db.Close()
    d := linearDemandeLang{Identifiant:"00000000-0000-4000-8000-000000000001",
        Espace:"org", Session:"session", Issue:"issue", Titre:"titre", Texte:"mention", Echeance:"2026-12-30T12:00:00Z"}
    paquet := func() coordlang.Paquet {
        brut, err := json.Marshal(d)
        if err != nil { t.Fatal(err) }
        return coordlang.Paquet{ID:d.Identifiant, Depart:linearAdresseClient, Arrivee:linearAdresseMission,
            Intention:coordlang.IntentionDemande, Payload:string(brut), Tour:1}
    }
    refus, err := s.reponseLinear(paquet())
    if err != nil { t.Fatal(err) }
    var erreur map[string]string
    if err := json.Unmarshal([]byte(refus.Payload), &erreur); err != nil || erreur["etat"] != "erreur" ||
        erreur["texte"] != "INSTANCE_NON_AUTORISEE" { t.Fatalf("association absente: %v %v", erreur, err) }
    refusBis, err := s.reponseLinear(paquet())
    if err != nil || refus != refusBis { t.Fatalf("refus instable: %v", err) }
    if _, err := s.db.Exec("INSERT INTO linear_instances VALUES(?,?,?)", "instance-1", "mission-linear", "1.0.0"); err != nil { t.Fatal(err) }
    if _, err := s.db.Exec("INSERT INTO linear_association VALUES(?,?)", "coord-linear", "instance-1"); err != nil { t.Fatal(err) }
    apresAssociation, err := s.reponseLinear(paquet())
    if err != nil || apresAssociation != refus { t.Fatalf("refus perdu après association: %v", err) }
    d.Identifiant = "00000000-0000-4000-8000-000000000002"
    premier, err := s.reponseLinear(paquet())
    if err != nil { t.Fatal(err) }
    second, err := s.reponseLinear(paquet())
    if err != nil || premier != second { t.Fatalf("rejeu instable: %v", err) }
    d.Echeance = "2026-12-30T12:01:00Z"
    if _, err := s.reponseLinear(paquet()); !errors.Is(err, errConflitLinear) { t.Fatalf("conflit attendu: %v", err) }
    p := paquet()
    p.Depart = "autre@connecteur"
    if _, err := s.reponseLinear(p); !errors.Is(err, errInstanceRefusee) { t.Fatalf("adresse étrangère: %v", err) }
}
