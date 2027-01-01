// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

// coord-firefox-signer expose uniquement la route de signature de la passerelle.
package main

import (
    "crypto/rand"
    "encoding/hex"
    "flag"
    "log"
    "net"
    "net/http"
    "os"
    "path/filepath"
    "time"

    "coordengine/internal/manager/mission"
    "coordengine/internal/missions"
    "coordengine/internal/pilot"
)

func main() {
    addr := flag.String("addr", "127.0.0.1:8791", "adresse loopback IPv4")
    data := flag.String("data", "", "répertoire privé du référentiel pilote")
    flag.Parse()
    host, _, err := net.SplitHostPort(*addr)
    if err != nil || host != "127.0.0.1" || !filepath.IsAbs(*data) {
        log.Fatal("adresse 127.0.0.1 et répertoire absolu requis")
    }
    key, tokens, owners := os.Getenv("COORD_FIREFOX_ASSERTION_KEY_FILE"),
        os.Getenv("COORD_CLIENT_JETONS_FILE"), os.Getenv("COORD_FIREFOX_OWNER_MAP")
    if !filepath.IsAbs(key) || !filepath.IsAbs(tokens) || !filepath.IsAbs(owners) {
        log.Fatal("fichiers de clé, jetons et propriétaires absolus requis")
    }
    reg, err := mission.OuvrirRegistreMetierExistant(os.Getenv("COORD_MISSION_FIREFOX_REGISTRE"))
    if err != nil { log.Fatal("registre métier indisponible : ", err) }
    reg.Fermer()
    ref, err := missions.Ouvrir(*data)
    if err != nil { log.Fatal(err) }
    var secret [32]byte
    if _, err := rand.Read(secret[:]); err != nil { log.Fatal(err) }
    svc, err := pilot.NouveauService(ref, "", hex.EncodeToString(secret[:]), *addr,
        pilot.AvecJetonsClientFichier(tokens), pilot.AvecCarteProprietairesFichier(owners),
        pilot.AvecCleAssertionFichier(key))
    if err != nil { log.Fatal(err) }
    mux := http.NewServeMux()
    mux.Handle("POST /internal/assertion", svc.Handler())
    ln, err := net.Listen("tcp", *addr)
    if err != nil { log.Fatal(err) }
    srv := &http.Server{Handler: mux, ReadHeaderTimeout: 5*time.Second,
        ReadTimeout: 10*time.Second, WriteTimeout: 10*time.Second, MaxHeaderBytes: 16384}
    log.Fatal(srv.Serve(ln))
}
