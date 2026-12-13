// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Connexion par email — lien magique (M-COORD-AUTH-EMAIL-01, spec v0.3
// PLAN_ACCEPTE). Sans mot de passe : l'utilisateur saisit une adresse,
// reçoit un email contenant un lien à cliquer qui vaut connexion.
//
//   - GET  /api/auth/email/etat    : {"activer":bool} (fail-closed) ;
//   - POST /api/auth/email/demander: réponse 200 CONSTANTE dans tous
//     les cas (anti-énumération), AVANT tout envoi SMTP ; l'envoi est
//     asynchrone (file interne, worker du processus) : aucun sondage
//     par le timing (spec §2.3) ;
//   - GET  /api/auth/email/valider : hash lookup → consommation
//     atomique (usage unique) → session cookie HMAC (même mécanisme
//     que Google/GitHub) → 302 FIXE vers / ; échec : page sobre sans
//     AUCUNE information sur la cause.
//
// Garde-fous (spec §3) : garde-rythme email 5/min/IP (distinct du
// garde-rythme global des routes d'authentification, inchangé) ; 1
// email/adresse/5 min (silencieux : réponse 200 constante, rien
// envoyé) ; plafond 100 emails/heure. Jeton 256 bits (crypto/rand,
// base64url), stocké sha256 UNIQUEMENT, expiration 15 min (max 30),
// un seul jeton actif par adresse. Identité `email:<adresse>`
// PRÉ-INSCRITE par le pilote (banque/base clients) : adresse non
// inscrite → aucun compte créé, aucun email (spec §6).
//
// Fail-closed (spec §3) : section `email` de gateway.json ; tant que
// activer:false, ou config incomplète (hôte, utilisateur, expéditeur),
// ou COORD_SMTP_CLE absente, ou base clients désactivée : etat →
// {"activer":false}, aucune route n'envoie de mail. Le secret SMTP
// passe UNIQUEMENT par la variable d'environnement COORD_SMTP_CLE,
// jamais dans gateway.json, jamais dans un fichier, jamais au front.
// Stdlib uniquement (net/smtp + STARTTLS obligatoire).
package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// prefixeSubEmail : identité des personnes inscrites par email.
	prefixeSubEmail = "email:"
	// envSMTPCle : variable d'environnement unique du secret SMTP.
	envSMTPCle = "COORD_SMTP_CLE"
	// fenetreParAdresse : garde "1 email / adresse / 5 min" (spec §3).
	fenetreParAdresse = 5 * time.Minute
	// purgeLiens : liens expirés de plus de 24 h supprimés à chaque demande.
	purgeLiens = 24 * time.Hour

	limiteRythmeEmail  = 5           // demandes / minute / IP (section email)
	fenetreRythmeEmail = time.Minute // fenêtre glissante
)

// emailConf : section "email" de gateway.json. AUCUN secret ici : le
// mot de passe SMTP vient UNIQUEMENT de l'environnement (COORD_SMTP_CLE).
type emailConf struct {
	Activer         bool   `json:"activer"`
	SMTPHote        string `json:"smtp_hote"`
	SMTPPort        int    `json:"smtp_port"`
	SMTPUtilisateur string `json:"smtp_utilisateur"`
	Expediteur      string `json:"expediteur"`
	URLBase         string `json:"url_base"`
	DureeJetonMin   int    `json:"duree_jeton_min"`
	PlafondHoraire  int    `json:"plafond_horaire"`
}

// dureeJeton : clampée [1, 30] minutes (spec : 15 conseillé, 30 max).
func (ec emailConf) dureeJeton() time.Duration {
	d := ec.DureeJetonMin
	if d <= 0 {
		d = 15
	}
	if d > 30 {
		d = 30
	}
	return time.Duration(d) * time.Minute
}

func (ec emailConf) port() int {
	if ec.SMTPPort <= 0 {
		return 587
	}
	return ec.SMTPPort
}

func (ec emailConf) urlBase() string {
	if ec.URLBase != "" {
		return strings.TrimSuffix(ec.URLBase, "/")
	}
	return "https://coord.anhydra.fr"
}

func (ec emailConf) plafond() int {
	if ec.PlafondHoraire <= 0 {
		return 100
	}
	return ec.PlafondHoraire
}

// ---------------------------------------------------------------------
// File d'envoi asynchrone : la réponse 200 part AVANT tout SMTP.
// ---------------------------------------------------------------------

type courrielLien struct {
	adresse string
	jeton   string // en clair ICI uniquement, en mémoire, jamais en base
}

// envoyerLienEmail : indirection pour le harnais (serveur SMTP factice).
// muEnvoyerEmail : les recettes rebranchent la fonction pendant que des
// workers d'envoi d'autres passerelles tournent encore : verrou obligatoire.
var muEnvoyerEmail sync.Mutex
var envoyerLienEmail = envoyerSMTP

// brancherEnvoiEmail : substitution thread-safe (harnais).
func brancherEnvoiEmail(f func(emailConf, courrielLien) error) {
	muEnvoyerEmail.Lock()
	envoyerLienEmail = f
	muEnvoyerEmail.Unlock()
}

// envoyerCourriel : lecture thread-safe de la fonction branchée.
func envoyerCourriel(c emailConf, cc courrielLien) error {
	muEnvoyerEmail.Lock()
	f := envoyerLienEmail
	muEnvoyerEmail.Unlock()
	return f(c, cc)
}

// configTLSStartTLS : configuration TLS de l'envoi (vérification du
// certificat du serveur, comme en production). Indirection réservée
// au harnais (certificat auto-signé du serveur SMTP factice).
var configTLSStartTLS = func(hote string) *tls.Config {
	return &tls.Config{ServerName: hote}
}

// emailActif : fail-closed intégral (spec §3) : la section email
// n'envoie JAMAIS de mail tant qu'un seul élément manque.
func (g *gateway) emailActif() bool {
	ec := g.cfg.Email
	return ec.Activer &&
		strings.TrimSpace(ec.SMTPHote) != "" &&
		strings.TrimSpace(ec.SMTPUtilisateur) != "" &&
		strings.TrimSpace(ec.Expediteur) != "" &&
		strings.TrimSpace(os.Getenv(envSMTPCle)) != "" &&
		g.baseClients != nil
}

// demarrerEmail : lance le worker d'envoi si (et seulement si) la
// section est entièrement armée. Appelé une fois au démarrage.
func (g *gateway) demarrerEmail() {
	if !g.emailActif() {
		return
	}
	g.fileEmail = make(chan courrielLien, 64)
	go g.workerEmail()
}

// workerEmail : unique consommateur de la file. Les erreurs sont
// journalisées (adresse masquée) et le lien est PERDU : l'utilisateur
// redemande (aucune file persistante, empreinte minimale).
func (g *gateway) workerEmail() {
	for c := range g.fileEmail {
		if err := envoyerCourriel(g.cfg.Email, c); err != nil {
			log.Printf("coord-front : envoi lien email %s : %v", masquerEmail(c.adresse), err)
		}
	}
}

// masquerEmail : d***@domaine.tld (journal serveur, spec §3).
func masquerEmail(adresse string) string {
	i := strings.IndexByte(adresse, '@')
	if i <= 0 {
		return "***"
	}
	return string(adresse[0]) + "***" + adresse[i:]
}

// ---------------------------------------------------------------------
// Garde-rythme email : 5 demandes / minute / IP, mémoire uniquement,
// DISTINCT du garde-rythme global des routes d'authentification
// (10/min/IP, inchangé). Au-delà : 429 (spec §3).
// ---------------------------------------------------------------------

var gardeRythmeEmail = struct {
	sync.Mutex
	fenetre map[string][]time.Time
}{fenetre: map[string][]time.Time{}}

func rythmeEmailAutorise(ip string) bool {
	gardeRythmeEmail.Lock()
	defer gardeRythmeEmail.Unlock()
	now := time.Now()
	gardées := gardeRythmeEmail.fenetre[ip][:0]
	for _, t := range gardeRythmeEmail.fenetre[ip] {
		if now.Sub(t) < fenetreRythmeEmail {
			gardées = append(gardées, t)
		}
	}
	if len(gardées) >= limiteRythmeEmail {
		gardeRythmeEmail.fenetre[ip] = gardées
		return false
	}
	gardeRythmeEmail.fenetre[ip] = append(gardées, now)
	return true
}

// ---------------------------------------------------------------------
// Jetons : 256 bits crypto/rand, base64url ; stockés sha256 base64.
// ---------------------------------------------------------------------

func jetonAleatoire() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func hashJeton(jeton string) string {
	s := sha256.Sum256([]byte(jeton))
	return base64.StdEncoding.EncodeToString(s[:])
}

// adresseValide : format RFC minimal (une seule @, domaine pointé,
// longueur bornée). Ne teste JAMAIS l'existence (anti-énumération).
func adresseValide(adresse string) bool {
	if len(adresse) < 6 || len(adresse) > 254 {
		return false
	}
	a, err := mail.ParseAddress(adresse)
	if err != nil || a.Address != adresse {
		return false
	}
	i := strings.LastIndexByte(adresse, '@')
	domaine := adresse[i+1:]
	return strings.Contains(domaine, ".") && !strings.HasPrefix(domaine, ".")
}

// ---------------------------------------------------------------------
// Routes.
// ---------------------------------------------------------------------

// authEmailEtat : le front n'arme le bloc email que si activer:true.
func (g *gateway) authEmailEtat(w http.ResponseWriter, r *http.Request) {
	repondreJSON(w, http.StatusOK, map[string]any{"activer": g.emailActif()})
}

// authEmailDemander : réponse 200 CONSTANTE (spec §2.2) AVANT tout
// envoi SMTP (spec §2.3) ; travail synchrone identique adresse connue
// ou inconnue (lookup + génération + hash du jeton : coût symétrique,
// aucun sondeur par le timing).
func (g *gateway) authEmailDemander(w http.ResponseWriter, r *http.Request) {
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	if !rythmeEmailAutorise(ip) {
		repondreErreur(w, http.StatusTooManyRequests, "RYTME_EMAIL_DEPASSE",
			"trop de demandes, réessayez dans une minute")
		return
	}
	if !g.emailActif() {
		// Fail-closed : réponse IDENTIQUE à l'état armé (200), aucune
		// information sur l'armement, aucun envoi.
		repondreJSON(w, http.StatusOK, map[string]any{"demande": "recue"})
		return
	}
	var req struct {
		Email string `json:"email"`
	}
	if err := lireJSON(r, &req); err != nil {
		repondreErreur(w, http.StatusBadRequest, "CORPS_INVALIDE", err.Error())
		return
	}
	adresse := strings.ToLower(strings.TrimSpace(req.Email))
	// Travail sync constant : adresse inscrite ou non, on GÉNÈRE et
	// HASH un jeton (coût identique), puis on décide.
	jeton, err := jetonAleatoire()
	if err != nil {
		repondreJSON(w, http.StatusOK, map[string]any{"demande": "recue"})
		return
	}
	hash := hashJeton(jeton)
	u := g.users.parEmail(adresse)
	// Purge au fil d'eau (best-effort, empreinte minimale, spec §5).
	_ = g.baseClients.PurgerLiens(purgeLiens)
	if u != nil && adresseValide(adresse) {
		if recent, errR := g.baseClients.LienRecent(adresse, fenetreParAdresse); errR == nil && !recent {
			if n, errC := g.baseClients.CompterLiens(time.Now().Add(-time.Hour)); errC == nil && n < g.cfg.Email.plafond() {
				if errL := g.baseClients.CreerLien(hash, adresse, time.Now().Add(g.cfg.Email.dureeJeton())); errL == nil {
					// File NON bloquante : si pleine, le lien est perdu
					// (jamais d'erreur visible, jamais de retard).
					select {
					case g.fileEmail <- courrielLien{adresse: adresse, jeton: jeton}:
					default:
					}
				}
			}
		}
	}
	// Réponse CONSTANTE, TOUJOURS 200, AVANT tout envoi SMTP (le worker
	// consomme la file après ce retour).
	log.Printf("coord-front : demande lien email %s", masquerEmail(adresse))
	repondreJSON(w, http.StatusOK, map[string]any{"demande": "recue"})
}

// authEmailValider : consommation atomique → session → 302 FIXE vers /.
// Échec : page sobre, AUCUNE information sur la cause (spec §2.6).
func (g *gateway) authEmailValider(w http.ResponseWriter, r *http.Request) {
	jeton := r.URL.Query().Get("j")
	if jeton == "" || !g.emailActif() {
		pageLienInvalide(w)
		return
	}
	adresse, err := g.baseClients.ConsommerLien(hashJeton(jeton))
	if err != nil {
		pageLienInvalide(w)
		return
	}
	u := g.users.parEmail(adresse)
	if u == nil {
		// Inscription retirée entre la demande et le clic : fail-closed.
		pageLienInvalide(w)
		return
	}
	g.poserCookieSession(w, u.Compte, u.Sub)
	_ = g.baseClients.MajDerniereConnexion(u.Sub)
	// M-COORD-USERS-01 : session ouverte -> journal (SUCCES, heure de debut).
	g.journaliserSucces(u.Sub, adresse, r.RemoteAddr)
	log.Printf("coord-front : connexion email %s", masquerEmail(adresse))
	// Redirection FIXE, jamais paramétrable (spec §3 : pas d'open
	// redirect).
	http.Redirect(w, r, "/", http.StatusFound)
}

// pageLienInvalide : sobre, sans cause, retour vers l'écran connexion.
func pageLienInvalide(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	/* Pilote 04/12 : plus aucun CSS inline, la page se soumet a
	   assets/coord.css (CSP resserree sur style-src self). */
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self'")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, `<!DOCTYPE html><html lang="fr"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>COORD</title>
<link rel="stylesheet" href="/assets/coord.css"></head>
<body class="page-lien-invalide">
<div class="boite">
<h1>Lien invalide ou expiré</h1>
<p class="note">Ce lien de connexion n'est plus valable.</p>
<p><a href="/#/connexion" class="bouton-retour">Retour à la connexion</a></p>
</div></body></html>`)
}

// ---------------------------------------------------------------------
// Envoi SMTP (Infomaniak, STARTTLS obligatoire). Secret UNIQUEMENT via
// l'environnement COORD_SMTP_CLE : jamais un fichier, jamais gateway.json.
// ---------------------------------------------------------------------

func envoyerSMTP(cfg emailConf, c courrielLien) error {
	cle := strings.TrimSpace(os.Getenv(envSMTPCle))
	if cle == "" {
		return fmt.Errorf("COORD_SMTP_CLE absente : envoi refusé (fail-closed)")
	}
	conn, err := net.Dial("tcp", cfg.SMTPHote+":"+fmt.Sprint(cfg.port()))
	if err != nil {
		return err
	}
	defer conn.Close()
	client, err := smtp.NewClient(conn, cfg.SMTPHote)
	if err != nil {
		return err
	}
	defer client.Close()
	if err := client.StartTLS(configTLSStartTLS(cfg.SMTPHote)); err != nil {
		return fmt.Errorf("STARTTLS impossible : %w", err)
	}
	if err := client.Auth(smtp.PlainAuth("", cfg.SMTPUtilisateur, cle, cfg.SMTPHote)); err != nil {
		return err
	}
	// Enveloppe SMTP : adresse NUE uniquement. Les serveurs comme
	// Infomaniak refusent un MAIL FROM contenant le libellé complet
	// ("COORD <adresse>") par 550 5.7.1 Sender mismatch. Le libellé
	// reste dans l'en-tête From du message (corpsCourriel).
	exp, err := mail.ParseAddress(cfg.Expediteur)
	if err != nil {
		return fmt.Errorf("expediteur invalide : %w", err)
	}
	if err := client.Mail(exp.Address); err != nil {
		return err
	}
	if err := client.Rcpt(c.adresse); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write([]byte(corpsCourriel(cfg, c))); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// corpsCourriel : message texte sobre, mention de la durée de validité
// (spec §7 : l'utilisateur sait combien de temps le lien vit).
func corpsCourriel(cfg emailConf, c courrielLien) string {
	minutes := int(cfg.dureeJeton().Minutes())
	lien := cfg.urlBase() + "/api/auth/email/valider?j=" + c.jeton
	return "From: " + cfg.Expediteur + "\r\n" +
		"To: " + c.adresse + "\r\n" +
		"Subject: Votre lien de connexion COORD\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n" +
		"\r\n" +
		"Bonjour,\r\n\r\n" +
		"Voici votre lien de connexion COORD :\r\n\r\n" +
		lien + "\r\n\r\n" +
		fmt.Sprintf("Ce lien est valable %d minutes, à usage unique. Si vous n'êtes pas à l'origine de cette demande, ignorez simplement ce message.\r\n", minutes)
}

// parEmail : pré-inscription (spec §6) : une adresse est inscrite si
// une PERSONNE de la banque porte cet email (saisie par le pilote,
// identité `email:<adresse>` ou identité OAuth partageant l'adresse).
// Comparaison insensible à la casse, TrimSpace des deux côtés.
func (b *banque) parEmail(adresse string) *utilisateur {
	b.mu.Lock()
	defer b.mu.Unlock()
	a := strings.ToLower(strings.TrimSpace(adresse))
	if a == "" {
		return nil
	}
	for _, u := range b.users {
		if u != nil && strings.ToLower(strings.TrimSpace(u.Email)) == a {
			return u
		}
	}
	return nil
}
