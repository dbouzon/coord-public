// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"coordengine/internal/demo"
)

type app struct {
	missiona      *missionAJobs
	missionvscode *missionVscodeService
	missionlinear *missionLinearService
	missionfirefox *missionFirefoxService
	token string
	inventory string
	apiCatalogue string
	client *http.Client
	githubToken string
	mu sync.Mutex
	remoteSHA string
	syncedAt time.Time
}

func newApp(token, inventory string) *app {
	return &app{
		token: token, inventory: inventory, githubToken: os.Getenv("COORD_GITHUB_TOKEN"),
		client: &http.Client{Timeout: 8*time.Second, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}
}

func validSHA(s string) bool {
	if len(s) != 40 || strings.ToLower(s) != s { return false }
	_, err := hex.DecodeString(s)
	return err == nil
}

func (a *app) handler(ui http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("Cache-Control", "no-store")
		if !loopbackHost(r.Host) {
			http.Error(w, "hote refuse", http.StatusForbidden)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" {
			u, err := url.Parse(origin)
			if err != nil || u.Scheme != "http" || u.Host != r.Host {
				http.Error(w, "origine refusee", http.StatusForbidden)
				return
			}
		}
		if r.URL.Path == "/health" && r.Method == http.MethodGet {
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "version": Version, "missions": []string{"demo"}})
			return
		}
		if r.URL.Path == "/missions/demo" && r.Method == http.MethodGet {
			b := demo.Run()
			writeJSON(w, http.StatusOK, map[string]any{"ok": b.OK(), "conformes": b.Conformes, "ecarts": b.Ecarts, "details": b.Details})
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				http.Error(w, "methode refusee", http.StatusMethodNotAllowed)
				return
			}
			if r.URL.Path == "/" || r.URL.Path == "/index.html" {
				servirIndex(w, ui)
				return
			}
			ui.ServeHTTP(w, r)
			return
		}
		if !validToken(r.Header.Get("X-Coord-Manager-Token"), a.token) {
			http.Error(w, "jeton requis", http.StatusUnauthorized)
			return
		}
		switch {
		case (r.URL.Path == "/api/missions/missiona" || strings.HasPrefix(r.URL.Path, "/api/missions/missiona/")) && a.missiona != nil:
            a.missiona.servir(w, r)
        case (r.URL.Path == "/api/missions/mission-vscode" || strings.HasPrefix(r.URL.Path, "/api/missions/mission-vscode/")) && a.missionvscode != nil:
            a.missionvscode.servir(w, r)
        case (r.URL.Path == "/api/missions/mission-linear" || strings.HasPrefix(r.URL.Path, "/api/missions/mission-linear/")) && a.missionlinear != nil:
            a.missionlinear.servir(w, r)
        case (r.URL.Path == "/api/missions/mission-firefox" || strings.HasPrefix(r.URL.Path, "/api/missions/mission-firefox/")) && a.missionfirefox != nil:
            a.missionfirefox.servir(w, r)
        case r.URL.Path == "/api/openapi/catalogue" && r.Method == http.MethodGet:
			c, ok := readPublicCatalogue(a.apiCatalogue)
			if !ok {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "CATALOGUE_INDISPONIBLE"})
				return
			}
			writeJSON(w, http.StatusOK, c)
		case r.URL.Path == "/api/missions" && r.Method == http.MethodGet:
			a.missions(w)
		case r.URL.Path == "/api/state" && r.Method == http.MethodGet:
			a.state(w)
		case r.URL.Path == "/api/sync" && r.Method == http.MethodPost:
			a.sync(w, r)
		case r.URL.Path == "/api/network" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, probeNetwork())
		default:
			http.NotFound(w, r)
		}
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (a *app) readInventory() ([]Installed, string) {
	if a.inventory == "" { return nil, "non configure" }
	f, err := os.Open(a.inventory)
	if err != nil { return nil, "illisible" }
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, (1<<20)+1))
	if err != nil || len(data) > 1<<20 { return nil, "invalide" }
	var entries []Installed
	if err := json.Unmarshal(data, &entries); err != nil || entries == nil { return nil, "invalide" }
	known := make(map[string]bool)
	for _, m := range catalog { known[m.ID] = true }
	seen := make(map[string]bool)
	for _, e := range entries {
		if !known[e.ID] || seen[e.ID] || e.Version == "" || !validSHA(e.Commit) {
			return nil, "invalide"
		}
		seen[e.ID] = true
	}
	return entries, "declare"
}

// missions : liste les types de mission ranges dans le Manager, avec leur
// disponibilite dans le catalogue (mission-linear y figure, #288).
func (a *app) missions(w http.ResponseWriter) {
	type entree struct {
		ID                  string `json:"id"`
		Version             string `json:"version"`
		Disponibilite       string `json:"disponibilite"`
		ExecutionDisponible bool   `json:"execution_disponible"`
	}
	var liste []entree
	if a.missiona != nil {
		liste = append(liste, entree{ID: "mission-a", Version: "1.0.0", Disponibilite: "n/a", ExecutionDisponible: false})
	}
	if a.missionvscode != nil {
		_, st, _ := a.missionvscode.catalogue.Obtenir(a.missionvscode.definition.ID, a.missionvscode.definition.Version)
		liste = append(liste, entree{ID: a.missionvscode.definition.ID, Version: a.missionvscode.definition.Version,
			Disponibilite: string(st.Statut), ExecutionDisponible: a.missionvscode.execution})
	}
	if a.missionlinear != nil {
		_, st, _ := a.missionlinear.catalogue.Obtenir(a.missionlinear.definition.ID, a.missionlinear.definition.Version)
		liste = append(liste, entree{ID: a.missionlinear.definition.ID, Version: a.missionlinear.definition.Version,
			Disponibilite: string(st.Statut), ExecutionDisponible: a.missionlinear.execution})
	}
	if a.missionfirefox != nil {
		_, st, _ := a.missionfirefox.catalogue.Obtenir(a.missionfirefox.definition.ID, a.missionfirefox.definition.Version)
		liste = append(liste, entree{ID: a.missionfirefox.definition.ID, Version: a.missionfirefox.definition.Version,
			Disponibilite: string(st.Statut), ExecutionDisponible: a.missionfirefox.execution})
	}
	writeJSON(w, http.StatusOK, map[string]any{"missions": liste})
}

func (a *app) state(w http.ResponseWriter) {
	inv, status := a.readInventory()
	a.mu.Lock()
	sha, synced := a.remoteSHA, a.syncedAt
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"catalog": catalog, "inventory": inv, "inventory_status": status,
		"repository": "https://github.com/dbouzon/coord",
		"remote_commit": sha, "synced_at": synced,
	})
}

func (a *app) sync(w http.ResponseWriter, r *http.Request) {
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet,
		"https://api.github.com/repos/dbouzon/coord/commits/main", nil)
	if err != nil { writeJSON(w, 500, map[string]string{"error":"REQUETE_INVALIDE"}); return }
	req.Header.Set("Accept", "application/vnd.github+json")
	if a.githubToken != "" { req.Header.Set("Authorization", "Bearer "+a.githubToken) }
	resp, err := a.client.Do(req)
	if err != nil { writeJSON(w, 502, map[string]string{"error":"GITHUB_INJOIGNABLE"}); return }
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeJSON(w, 502, map[string]string{"error":"GITHUB_REFUSE"}); return
	}
	var body struct { SHA string `json:"sha"` }
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil || !validSHA(body.SHA) {
		writeJSON(w, 502, map[string]string{"error":"GITHUB_REPONSE_INVALIDE"}); return
	}
	a.mu.Lock()
	a.remoteSHA, a.syncedAt = body.SHA, time.Now().UTC()
	a.mu.Unlock()
	writeJSON(w, 200, map[string]string{"commit":body.SHA})
}

type PortStatus struct {
	Port int `json:"port"`
	Status string `json:"status"`
}

// Le test porte uniquement sur TCP IPv4 loopback et libere aussitot le port.
// Il ne reserve aucun port et ne connait pas les quarantaines du registre Net.
func probeNetwork() []PortStatus {
	out := make([]PortStatus, 0, 129)
	for p := 49152; p <= 49280; p++ {
		out = append(out, probePort(p))
	}
	return out
}

func probePort(port int) PortStatus {
	s := PortStatus{Port:port, Status:"inconnu"}
	if port < 1 || port > 65535 { return s }
	addr := &net.TCPAddr{IP:net.IPv4(127,0,0,1), Port:port}
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp4", addr.String())
	if err == nil {
		_ = ln.Close()
		s.Status = "libre instantanement"
	} else if errors.Is(err, syscall.EADDRINUSE) {
		s.Status = "occupe"
	}
	return s
}

