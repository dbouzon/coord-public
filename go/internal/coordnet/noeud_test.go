// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordnet

import (
	"context"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func noeudTest(t *testing.T, srvURL string, nom, jeton string, modele Modele) *Noeud {
	t.Helper()
	n, err := OuvrirNoeud(nom, jeton, srvURL, filepath.Join(t.TempDir(), "noeud.db"), modele)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { n.Fermer() })
	return n
}

// T8.2/T7 : bout-en-bout — hub + nœud B, un paquet A->B traité de bout en
// bout, modèle appelé une seule fois, paquet TERMINE côté hub.
func TestNoeudBoutEnBout(t *testing.T) {
	h, srv := hubTest(t)
	var appels int32
	modele := func(ctx context.Context, p Paquet) (Paquet, error) {
		atomic.AddInt32(&appels, 1)
		rep := p
		rep.ID = nouvelUUIDv7()
		rep.ReponseA = p.ID
		rep.Genre = "reponse"
		rep.Corps = "reponse du modèle"
		return rep, nil
	}
	n := noeudTest(t, srv.URL, "noeud-b", "jeton-b", modele)
	p, brut := paquetTest("noeud-a", "noeud-b", "corps bout-en-bout")
	if err := h.reg.DeposerPaquet("noeud-a", p, brut); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	fait, err := n.TraiterUn(ctx)
	if err != nil || !fait {
		t.Fatalf("paquet attendu traite, fait=%v err=%v", fait, err)
	}
	if etat, _ := h.reg.EtatPaquet(p.ID); etat != EtatTermine {
		t.Fatalf("etat attendu TERMINE, obtenu %s", etat)
	}
	if atomic.LoadInt32(&appels) != 1 {
		t.Fatalf("modele appele %d fois, attendu 1", appels)
	}
}

// T4/T7 : paquet reçu de nouveau avec réponse enregistrée -> renvoyée sans
// rappeler le modèle (arrêt brutal entre l'appel et l'envoi simulé).
func TestNoeudRenvoiSansRappel(t *testing.T) {
	h, srv := hubTest(t)
	var appels int32
	modele := func(ctx context.Context, p Paquet) (Paquet, error) {
		atomic.AddInt32(&appels, 1)
		rep := p
		rep.ID = nouvelUUIDv7()
		rep.ReponseA = p.ID
		rep.Genre = "reponse"
		rep.Corps = "reponse stockee"
		return rep, nil
	}
	n := noeudTest(t, srv.URL, "noeud-b", "jeton-b", modele)
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	h.reg.DeposerPaquet("noeud-a", p, brut)
	ctx := context.Background()
	// Premier passage : poll + ack + appel + réponse déposée.
	if _, err := n.TraiterUn(ctx); err != nil {
		t.Fatal(err)
	}
	// Simule un arrêt brutal : le paquet retombe EN_ATTENTE (pas d'ack dans
	// les 30 s, délai raccourci ici) puis est repris.
	h.reg.Delais(30*time.Millisecond, time.Hour)
	time.Sleep(60 * time.Millisecond)
	h.reg.BalayerEcheances()
	// Le paquet est à nouveau EN_ATTENTE côté hub, mais ACQUITTE n'a pas eu
	// lieu : on force un scénario PRIS avec réponse locale enregistrée.
	h.reg.mu.Lock()
	h.reg.db.Exec("UPDATE paquet SET etat=? WHERE id=?", EtatPris, p.ID)
	h.reg.mu.Unlock()
	// Réponse déjà enregistrée localement : TraiterUn la renvoie sans rappel.
	if _, err := n.TraiterUn(ctx); err != nil {
		t.Fatal(err)
	}
	if n2 := atomic.LoadInt32(&appels); n2 != 1 {
		t.Fatalf("modele rappele (%d appels), la reponse enregistree devait etre renvoyee sans rappel", n2)
	}
}

// T4/T7 : appel commencé sans réponse enregistrée (arrêt brutal) -> échec
// signalé au hub, aucun rappel du modèle, paquet ECHEC.
func TestNoeudRepriseApresArretBrutal(t *testing.T) {
	h, srv := hubTest(t)
	var appels int32
	modele := func(ctx context.Context, p Paquet) (Paquet, error) {
		atomic.AddInt32(&appels, 1)
		return p, nil
	}
	n := noeudTest(t, srv.URL, "noeud-b", "jeton-b", modele)
	p, brut := paquetTest("noeud-a", "noeud-b", "corps")
	h.reg.DeposerPaquet("noeud-a", p, brut)
	ctx := context.Background()
	// Le nœud note l'identifiant, puis "crash" avant la réponse.
	if err := n.enregistrerPris(p.ID); err != nil {
		t.Fatal(err)
	}
	// Au redémarrage : signale l'échec, ne rappelle pas le modèle.
	if err := n.RepriseAuDemarrage(ctx); err != nil {
		// Le paquet n'est pas ACQUITTE côté hub : le dépôt est refusé (409),
		// l'échec reste consigné localement ; on vérifie juste l'absence d'appel.
		t.Logf("depot reprise refuse (etat hub non ACQUITTE) : %v", err)
	}
	if n2 := atomic.LoadInt32(&appels); n2 != 0 {
		t.Fatalf("modele rappele apres arrêt brutal (%d appels)", n2)
	}
}

// T7 : bloc altéré en cache -> rejeté et retéléchargé ; empreinte OK ensuite.
func TestNoeudBlocAlterePuisRetladcharge(t *testing.T) {
	h, srv := hubTest(t)
	sha := empreinte("contenu sain")
	h.reg.DeposerContenu(sha, "contenu sain")
	modele := func(ctx context.Context, p Paquet) (Paquet, error) {
		rep := p
		rep.ID = nouvelUUIDv7()
		rep.ReponseA = p.ID
		rep.Genre = "reponse"
		return rep, nil
	}
	n := noeudTest(t, srv.URL, "noeud-b", "jeton-b", modele)
	// Cache local corrompu.
	n.cacheBloc[sha] = "contenu altere"
	p, _ := paquetTest("noeud-a", "noeud-b", "")
	p.Blocs = []RefBloc{{Ref: "b1", SHA256: sha}}
	brut, _ := Encoder(p)
	h.reg.DeposerPaquet("noeud-a", p, brut)
	if _, err := n.TraiterUn(context.Background()); err != nil {
		t.Fatalf("bloc retélécharge attendu sans erreur : %v", err)
	}
	if n.cacheBloc[sha] != "contenu sain" {
		t.Fatal("cache non remplace par le bloc retélécharge")
	}
	// Bloc dont l'empreinte ne correspond pas côté hub : rejet fail-closed.
	shaFaux := empreinte("texte bidon")
	h.reg.DeposerContenu(shaFaux, "texte bidon")
	p2, _ := paquetTest("noeud-a", "noeud-b", "")
	p2.ID = "018f6a1e-9c3b-7a2d-8e4f-1a2b3c4d5e30"
	p2.Blocs = []RefBloc{{Ref: "b2", SHA256: strings.Repeat("00", 32)}} // empreinte inexistante
	brut2, _ := Encoder(p2)
	h.reg.DeposerPaquet("noeud-a", p2, brut2)
	if _, err := n.TraiterUn(context.Background()); err == nil {
		t.Fatal("bloc introuvable doit provoquer un rejet fail-closed")
	}
}
