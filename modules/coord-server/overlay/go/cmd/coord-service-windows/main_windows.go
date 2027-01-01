// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

// coord-service hosts the Manager process under the Windows service manager.
package main

import (
    "encoding/json"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "time"

    "golang.org/x/sys/windows/svc"
)

type serviceConfig struct {
    Registry string `json:"registry"`
    PublicKey string `json:"public_key"`
}

type managerService struct {
    hostLog *os.File
}

func (s managerService) trace(format string, args ...interface{}) {
    if s.hostLog == nil { return }
    fmt.Fprintf(s.hostLog, "%s %s\n", time.Now().UTC().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

func (s managerService) Execute(_ []string, requests <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
    status <- svc.Status{State: svc.StartPending}
    root := filepath.Join(os.Getenv("ProgramData"), "COORD")
    hostLog, err := os.OpenFile(filepath.Join(root, "service-host.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
    if err != nil { return true, 1 }
    s.hostLog = hostLog
    defer hostLog.Close()
    s.trace("demarrage hôte, ProgramData=%q", os.Getenv("ProgramData"))
    data, err := os.ReadFile(filepath.Join(root, "config", "service.json"))
    if err != nil { s.trace("lecture service.json: %v", err); return true, 2 }
    var cfg serviceConfig
    if json.Unmarshal(data, &cfg) != nil || !filepath.IsAbs(cfg.Registry) || len(cfg.PublicKey) != 64 {
        s.trace("service.json invalide: isAbs=%v lenCle=%d", filepath.IsAbs(cfg.Registry), len(cfg.PublicKey))
        return true, 3
    }
    s.trace("service.json OK, registre=%s", cfg.Registry)
    logFile, err := os.OpenFile(filepath.Join(root, "manager.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
    if err != nil { s.trace("ouverture manager.log: %v", err); return true, 4 }
    defer logFile.Close()
    cmd := exec.Command(filepath.Join(root, "bin", "coord-manager.exe"),
        "-config", filepath.Join(root, "config", "config.init.json"),
        "-api-catalogue", filepath.Join(root, "config", "api.json"))
    cmd.Env = append(os.Environ(), "COORD_MISSION_FIREFOX_REGISTRE="+cfg.Registry,
        "COORD_FIREFOX_ASSERTION_PUBKEY="+cfg.PublicKey)
    cmd.Stdout, cmd.Stderr = logFile, logFile
    if err := cmd.Start(); err != nil { s.trace("demarrage Manager: %v", err); return true, 5 }
    s.trace("Manager lance, pid=%d", cmd.Process.Pid)
    done := make(chan error, 1)
    go func() { done <- cmd.Wait() }()
    status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
    for {
        select {
        case err := <-done:
            s.trace("Manager termine: %v", err)
            return true, 6
        case req := <-requests:
            switch req.Cmd {
            case svc.Interrogate:
                status <- req.CurrentStatus
            case svc.Stop, svc.Shutdown:
                s.trace("arrêt demande")
                status <- svc.Status{State: svc.StopPending}
                // The Manager currently has no service shutdown protocol.
                _ = cmd.Process.Kill()
                <-done
                s.trace("Manager arrete")
                return false, 0
            }
        }
    }
}

func main() {
    if err := svc.Run("COORD-Server", managerService{}); err != nil {
        fmt.Fprintln(os.Stderr, err)
        os.Exit(1)
    }
}
