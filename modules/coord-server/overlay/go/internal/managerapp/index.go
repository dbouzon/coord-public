// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package managerapp

import (
	"io"
	"io/fs"
	"net/http"
	"strings"
)

// servirIndex sert la page d'accueil embarquee en injectant la version du serveur.
func servirIndex(w http.ResponseWriter, ui http.Handler) {
	f, err := fs.Sub(uiFiles, "ui")
	if err != nil {
		http.Error(w, "interface indisponible", http.StatusInternalServerError)
		return
	}
	data, err := fs.ReadFile(f, "index.html")
	if err != nil {
		http.Error(w, "interface indisponible", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, strings.ReplaceAll(string(data), "{{VERSION}}", Version))
}
