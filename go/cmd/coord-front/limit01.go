// M-COORD-LIMIT-01 (SPEC-LIMIT-01 v0.3, figée 09/12/2026) : plafond de
// connexions simultanées. Sémaphore à canal buffered posé en premier
// middleware du routeur : une requête HTTP en cours = un jeton, libéré
// en defer y compris lors du déroulement d'une panique (le serveur
// net/http intercepte les paniques par connexion ; le defer s'exécute
// pendant le déroulement, avant l'interception, le jeton est donc rendu).
// Dépassement : 503 immédiat + Retry-After: 5, sans file d'attente
// (choix assumé : borné et prévisible, aucun épuisement mémoire par
// accumulation). /api/sante reste hors sémaphore : le contrôle de santé
// (coord-deploy --sante) doit répondre même à capacité pleine.
package main

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// defautPlafondConnexions : fail-closed, section absente de gateway.json.
const defautPlafondConnexions = 100

// fenetreJaugeAtteinte : fenêtre de la jauge capacite_atteinte (1 si au
// moins un rejet 503 dans les 5 dernières minutes).
const fenetreJaugeAtteinte = 5 * time.Minute

// plafondResolu : défaut fail-closed si la section est absente, refus si
// invalide (<= 0). Testable sans processus (recette 4 de la spec).
func plafondResolu(cfg config) (int, error) {
	if cfg.PlafondConnexions == nil {
		return defautPlafondConnexions, nil
	}
	if *cfg.PlafondConnexions <= 0 {
		return 0, errPlafondInvalide{}
	}
	return *cfg.PlafondConnexions, nil
}

type errPlafondInvalide struct{}

func (errPlafondInvalide) Error() string {
	return "plafond_connexions invalide (entier > 0 requis)"
}

// limitateur : premier middleware du routeur, avant l'authentification,
// non contournable par une route. Exempte /api/sante (juge de paix du
// déploiement) et rien d'autre : le gestionnaire est soumis au même
// plafond que tout utilisateur (Q4 USERS-01 : aucune exception d'usage).
func (g *gateway) limitateur(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/sante" {
			next.ServeHTTP(w, r)
			return
		}
		select {
		case g.jets <- struct{}{}:
			defer func() { <-g.jets }()
			next.ServeHTTP(w, r)
		default:
			g.dernierRejet.Store(time.Now().Unix())
			// Une ligne par rejet : horodatage par le journal, méthode et
			// chemin seuls, aucune donnée personnelle, IP expurgée.
			log.Printf("coord-front : capacite atteinte, rejet 503 (%s %s)",
				r.Method, r.URL.Path)
			w.Header().Set("Retry-After", "5")
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte("{\"erreur\":\"CAPACITE_ATTEINTE\"}"))
		}
	})
}

// occupePlafond : jetons pris à l'instant t.
func (g *gateway) occupePlafond() int {
	return len(g.jets)
}

// capaciteAtteinte : 1 si au moins un rejet 503 dans la fenêtre.
func (g *gateway) capaciteAtteinte() int {
	dernier := g.dernierRejet.Load()
	if dernier == 0 {
		return 0
	}
	if time.Since(time.Unix(dernier, 0)) <= fenetreJaugeAtteinte {
		return 1
	}
	return 0
}

// exposerMetricsLimit : complément plafond de l'exposition /metrics
// (format texte Prometheus, fail-closed : rejoint l'exposition
// existante, même exigence Bearer). Aucune donnée de mission.
func (g *gateway) exposerMetricsLimit() string {
	var sb strings.Builder
	sb.WriteString("# HELP coord_front_plafond Jetons occupes et capacite du plafond de connexions simultanees.\n")
	sb.WriteString("# TYPE coord_front_plafond gauge\n")
	sb.WriteString("coord_front_plafond{champ=\"occupe\"} ")
	sb.WriteString(strconv.Itoa(g.occupePlafond()))
	sb.WriteString("\ncoord_front_plafond{champ=\"capacite\"} ")
	sb.WriteString(strconv.Itoa(g.plafond))
	sb.WriteString("\n# HELP coord_front_capacite_atteinte 1 si au moins un rejet 503 dans les 5 dernieres minutes.\n")
	sb.WriteString("# TYPE coord_front_capacite_atteinte gauge\n")
	sb.WriteString("coord_front_capacite_atteinte ")
	sb.WriteString(strconv.Itoa(g.capaciteAtteinte()))
	sb.WriteString("\n")
	return sb.String()
}
