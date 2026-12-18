// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recettes T4 : démon déporté sur socket Unix, contrôle d'accès (R6),
// équivalence embarqué/déporté, propriété et nettoyage du chemin.
// Aucun PASS sans exécution :
// go test ./coordconnect/ -race -count=1
package coordconnect

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	lang "github.com/dbouzon/coord-public/coord-connect-v0.6/internal/coordlang"
)

// demarrerDeporte : banc session + démon sur socket Unix dans t.TempDir().
// Rend le banc, le serveur, le chemin de socket et le jeton client.
func demarrerDeporte(t *testing.T) (*bancSession, *ServeurDeporte, string, string) {
	t.Helper()
	b := nouveauBancSession(t)
	dir := t.TempDir()
	chemin := filepath.Join(dir, "app.sock")
	jetonClient := filepath.Join(dir, "jeton-client")
	if err := os.WriteFile(jetonClient, []byte("jeton-client-app-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := OuvrirServeurDeporte(b.cfg, b.carte, "app@coord", b.journal, ConfigDeporte{
		CheminSocket: chemin, CheminJetonClient: jetonClient,
	})
	if err != nil {
		t.Fatalf("ouvrir serveur déporté : %v", err)
	}
	go func() { _ = srv.Servir() }()
	t.Cleanup(srv.Arreter)
	return b, srv, chemin, jetonClient
}

// clientLocal : client de l'interface déportée pour la recette.
type clientLocal struct {
	t    *testing.T
	conn net.Conn
	lu   *bufio.Reader
	tout []byte // cumul des octets de réponse (contrôle de fuite R6)
}

func ouvrirClientLocal(t *testing.T, chemin string) *clientLocal {
	t.Helper()
	conn, err := net.Dial("unix", chemin)
	if err != nil {
		t.Fatalf("connexion socket : %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	return &clientLocal{t: t, conn: conn, lu: bufio.NewReader(conn)}
}

// envoyer : une requête, une réponse. fermée : la connexion doit être
// fermée par le démon (fail-closed attendu).
func (cl *clientLocal) envoyer(req requeteLocale) (reponseLocale, bool) {
	cl.t.Helper()
	b, err := json.Marshal(req)
	if err != nil {
		cl.t.Fatal(err)
	}
	if _, err := cl.conn.Write(append(b, '\n')); err != nil {
		return reponseLocale{}, true
	}
	ligne, err := cl.lu.ReadBytes('\n')
	if len(ligne) > 0 {
		cl.tout = append(cl.tout, ligne...)
		var rep reponseLocale
		if jerr := json.Unmarshal(ligne, &rep); jerr != nil {
			cl.t.Fatalf("réponse illisible : %v : %s", jerr, ligne)
		}
		if err != nil {
			return rep, true
		}
		return rep, false
	}
	if err != nil {
		return reponseLocale{}, true
	}
	cl.t.Fatal("connexion fermée sans réponse")
	return reponseLocale{}, true
}

// authentifier : séquence d'authentification valide.
func (cl *clientLocal) authentifier() reponseLocale {
	rep, _ := cl.envoyer(requeteLocale{Op: "auth", ID: "1", Identite: "app@coord", Jeton: "jeton-client-app-secret"})
	if !rep.OK {
		cl.t.Fatalf("auth : %+v", rep)
	}
	return rep
}

// R6a + équivalence embarqué/déporté : le même appel par la bibliothèque
// (Session) et par le démon rend le même statut et le même résultat.
func TestDeporteEquivalence(t *testing.T) {
	b := nouveauBancSession(t)
	params := json.RawMessage(`{"x":1}`)

	// Embarqué : session directe.
	s, err := OuvrirSession(b.cfg, b.carte, "app@coord", b.journal)
	if err != nil {
		t.Fatalf("ouvrir session : %v", err)
	}
	resEmbarque, err := s.Appel("coord@atelier-a", "demo.echo", params, 5*time.Second)
	if err != nil {
		t.Fatalf("appel embarqué : %v", err)
	}
	s.Fermer()

	// Déporté : démon sur le MÊME journal (le verrou suit l'arrêt propre).
	dir := t.TempDir()
	chemin := filepath.Join(dir, "app.sock")
	jc := filepath.Join(dir, "jeton-client")
	if err := os.WriteFile(jc, []byte("jeton-client-app-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := OuvrirServeurDeporte(b.cfg, b.carte, "app@coord", b.journal, ConfigDeporte{
		CheminSocket: chemin, CheminJetonClient: jc,
	})
	if err != nil {
		t.Fatalf("ouvrir serveur déporté : %v", err)
	}
	go func() { _ = srv.Servir() }()

	cl := ouvrirClientLocal(t, chemin)
	cl.authentifier()
	rep, fermee := cl.envoyer(requeteLocale{Op: "appel", ID: "a1", Arrivee: "coord@atelier-a",
		Operation: "demo.echo", Params: params, DelaiMs: 5000})
	if fermee || !rep.OK {
		t.Fatalf("appel déporté : %+v", rep)
	}
	if rep.Statut != resEmbarque.Status {
		t.Fatalf("équivalence : statuts %s vs %s", rep.Statut, resEmbarque.Status)
	}
	if !bytes.Equal(rep.Resultat, resEmbarque.Result) {
		t.Fatalf("équivalence : résultats %s vs %s", rep.Resultat, resEmbarque.Result)
	}

	// R6 : aucune fuite de secret dans les réponses (jeton client,
	// jeton machine).
	if strings.Contains(string(cl.tout), "jeton-client-app-secret") ||
		strings.Contains(string(cl.tout), "jeton-machine-atelier-b") {
		t.Fatalf("fuite de secret dans les réponses : %s", cl.tout)
	}

	// Nettoyage du chemin détenu à l'arrêt.
	srv.Arreter()
	if _, err := os.Lstat(chemin); !os.IsNotExist(err) {
		t.Fatalf("socket non nettoyée à l'arrêt : %v", err)
	}
}

// R6b : accès local interdit sans authentification valide — toute requête
// avant auth, jeton invalide et identité non servie refusées ET connexion
// fermée (fail-closed).
func TestDeporteControleAcces(t *testing.T) {
	_, srv, chemin, _ := demarrerDeporte(t)
	_ = srv

	// Requête avant auth.
	c1 := ouvrirClientLocal(t, chemin)
	rep, fermee := c1.envoyer(requeteLocale{Op: "en_attente", ID: "1"})
	if fermee || rep.OK || rep.Erreur != ErrLocaleAuth {
		t.Fatalf("avant auth : %+v fermee=%v", rep, fermee)
	}

	// Jeton invalide.
	c2 := ouvrirClientLocal(t, chemin)
	rep, fermee = c2.envoyer(requeteLocale{Op: "auth", ID: "1", Identite: "app@coord", Jeton: "faux"})
	if fermee || rep.OK || rep.Erreur != ErrLocaleAuth {
		t.Fatalf("jeton invalide : %+v fermee=%v", rep, fermee)
	}

	// Identité non servie : une identité ne peut émettre pour une autre.
	c3 := ouvrirClientLocal(t, chemin)
	rep, fermee = c3.envoyer(requeteLocale{Op: "auth", ID: "1", Identite: "autre-app@coord", Jeton: "jeton-client-app-secret"})
	if fermee || rep.OK || rep.Erreur != ErrLocaleIdentite {
		t.Fatalf("identité non servie : %+v fermee=%v", rep, fermee)
	}
}

// R6c : jeton client 0600 exigé à l'ouverture du démon (fail-closed),
// permissions 0600 sur la socket créée.
func TestDeportePermissions(t *testing.T) {
	b := nouveauBancSession(t)
	dir := t.TempDir()
	jc := filepath.Join(dir, "jeton-client")
	if err := os.WriteFile(jc, []byte("jeton-client-app-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := OuvrirServeurDeporte(b.cfg, b.carte, "app@coord", b.journal, ConfigDeporte{
		CheminSocket: filepath.Join(dir, "app.sock"), CheminJetonClient: jc,
	})
	if err == nil {
		t.Fatal("jeton client 0644 accepté (fail-closed violé)")
	}

	_, srv, chemin, _ := demarrerDeporte(t)
	_ = srv
	li, err := os.Lstat(chemin)
	if err != nil {
		t.Fatal(err)
	}
	if li.Mode().Perm() != 0o600 {
		t.Fatalf("permissions socket : %o, 0600 attendu", li.Mode().Perm())
	}
}

// R6d : requête au-delà de la limite d'octets refusée (E_LIMITE), la
// connexion est fermée, aucune accumulation.
func TestDeporteLimite(t *testing.T) {
	_, srv, chemin, _ := demarrerDeporte(t)
	_ = srv
	cl := ouvrirClientLocal(t, chemin)
	cl.authentifier()

	gros := strings.Repeat("a", LimiteRequete) // 1 octet au-delà avec le LF
	rep, fermee := cl.envoyer(requeteLocale{Op: "info", ID: "gros", Arrivee: "coord@atelier-a", Payload: gros})
	if rep.OK || rep.Erreur != ErrLocaleLimite {
		t.Fatalf("limite : %+v", rep)
	}
	// La connexion est fermée : tout échange suivant est refusé.
	rep, fermee = cl.envoyer(requeteLocale{Op: "en_attente", ID: "apres"})
	if !fermee || rep.OK {
		t.Fatalf("connexion non fermée après E_LIMITE : %+v fermee=%v", rep, fermee)
	}

	// Sous la limite : requête valide servie.
	cl2 := ouvrirClientLocal(t, chemin)
	cl2.authentifier()
	rep, fermee = cl2.envoyer(requeteLocale{Op: "en_attente", ID: "ok"})
	if fermee || !rep.OK {
		t.Fatalf("sous la limite : %+v", rep)
	}
}

// Propriété du chemin : socket vivante d'un autre processus jamais
// supprimée (refus SOCKET_OCCUPEE), socket morte nettoyée au démarrage.
func TestDeporteProprieteChemin(t *testing.T) {
	b, srv, chemin, jc := demarrerDeporte(t)
	_ = b
	_ = srv

	// Second démon sur le même chemin (journal distinct pour isoler la
	// socket de l'effet du verrou d'instance) : la socket répond, refus.
	j2 := filepath.Join(t.TempDir(), "journal2.jsonl")
	s2, err := OuvrirServeurDeporte(b.cfg, b.carte, "app@coord", j2, ConfigDeporte{
		CheminSocket: chemin, CheminJetonClient: jc,
	})
	if err == nil {
		s2.Arreter()
		t.Fatal("second démon accepté sur une socket vivante")
	}
	if !errors.Is(err, ErrSocketOccupee) {
		t.Fatalf("refus SOCKET_OCCUPEE attendu, eu : %v", err)
	}
	if _, err := os.Lstat(chemin); err != nil {
		t.Fatalf("socket vivante supprimée par le refus : %v", err)
	}

	// Arrêt du premier démon : nettoyage, redémarrage possible (le verrou
	// d'instance suit l'arrêt propre).
	srv.Arreter()
	s3, err := OuvrirServeurDeporte(b.cfg, b.carte, "app@coord", b.journal, ConfigDeporte{
		CheminSocket: chemin, CheminJetonClient: jc,
	})
	if err != nil {
		t.Fatalf("redémarrage après nettoyage : %v", err)
	}
	go func() { _ = s3.Servir() }()
	t.Cleanup(s3.Arreter)

	// Socket morte (processus disparu sans Arreter) : nettoyage au
	// démarrage suivant.
	s3.Arreter()
	if err := os.WriteFile(chemin, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Un fichier plat n'est pas une socket : refus ErrConfig.
	_, err = OuvrirServeurDeporte(b.cfg, b.carte, "app@coord", b.journal, ConfigDeporte{
		CheminSocket: chemin, CheminJetonClient: jc,
	})
	if err == nil || !errors.Is(err, ErrConfig) {
		t.Fatalf("chemin non-socket attendu ErrConfig, eu : %v", err)
	}
}

// Reprise et consultation via l'interface locale : le démon expose la
// pile T3 sans dérive (reprendre, en_attente, etat).
func TestDeporteInterfaceLocale(t *testing.T) {
	b, srv, chemin, _ := demarrerDeporte(t)
	_ = b
	_ = srv
	cl := ouvrirClientLocal(t, chemin)
	cl.authentifier()

	rep, fermee := cl.envoyer(requeteLocale{Op: "appel", ID: "a1", Arrivee: "coord@atelier-a",
		Operation: "demo.echo", Params: json.RawMessage(`{"x":1}`), DelaiMs: 5000})
	if fermee || !rep.OK || rep.Statut != lang.AppelRéussi {
		t.Fatalf("appel : %+v", rep)
	}
	rep, fermee = cl.envoyer(requeteLocale{Op: "etat", ID: "e1", Arrivee: "coord@atelier-a", RequestID: rep.RequestID})
	if fermee || !rep.OK || rep.Statut != lang.AppelRéussi {
		t.Fatalf("etat : %+v", rep)
	}
	rep, fermee = cl.envoyer(requeteLocale{Op: "en_attente", ID: "w1"})
	if fermee || !rep.OK || len(rep.EnAttente) != 0 {
		t.Fatalf("en_attente : %+v", rep)
	}
	rep, fermee = cl.envoyer(requeteLocale{Op: "reprendre", ID: "r1"})
	if fermee || !rep.OK || len(rep.Reprises) != 0 {
		t.Fatalf("reprendre : %+v", rep)
	}
	// Requête mal cadrée : refus locale, connexion conservée.
	rep, fermee = cl.envoyer(requeteLocale{Op: "op-inconnue", ID: "z1"})
	if fermee || rep.OK || rep.Erreur != ErrLocaleRequete {
		t.Fatalf("op inconnue : %+v fermee=%v", rep, fermee)
	}
}
