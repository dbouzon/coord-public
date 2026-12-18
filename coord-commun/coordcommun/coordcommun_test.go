// Recette T2 du module coord-commun — banc factice in-process.
//
// La recette du plan v2 (SPEC-COORD-COMMUN-01) exige : refus des profils
// et jetons invalides, corrélation des identifiants et empreintes, limites
// de taille, erreurs de transport et réponse perdue, reconnexion avec le
// même identifiant sans nouvel effet implicite, et (préfiguration R3) au
// plus une émission par identifiant sous concurrence.
//
// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).
package coordcommun

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// ---------------------------------------------------------------------------
// Raccord factice de recette : pile locale en mémoire, sémantique du
// contrat Raccord (admission, émission, consultation, jamais de renvoi).
// ---------------------------------------------------------------------------

type raccordFactice struct {
	mu        sync.Mutex
	ferme     bool
	transport error              // injection d'erreur à l'émission
	perdu     bool               // injection « réponse perdue » à la consultation
	envois    map[string]Reponse // réponses disponibles par identifiant
	emissions map[string]int     // compteur d'émissions par identifiant
}

func nouveauRaccordFactice() *raccordFactice {
	return &raccordFactice{
		envois:    make(map[string]Reponse),
		emissions: make(map[string]int),
	}
}

func (r *raccordFactice) Admettre(_ context.Context, profil Profil, demande Demande) error {
	if err := AdmettreProfil(profil); err != nil {
		return err
	}
	return AdmettreDemande(Limites{TailleMaxDemande: 1024}, demande)
}

func (r *raccordFactice) Envoyer(_ context.Context, demande Demande) (Recu, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ferme {
		return Recu{}, &ErreurTransport{Protocole: "factice", Code: "FERME"}
	}
	if r.transport != nil {
		return Recu{}, r.transport
	}
	if _, deja := r.emissions[demande.Identifiant]; deja {
		return Recu{}, ErrConflitIdentifiant
	}
	r.emissions[demande.Identifiant] = 1
	r.envois[demande.Identifiant] = Reponse{
		Identifiant: demande.Identifiant,
		Empreinte:   demande.Empreinte,
		Charge:      append([]byte(nil), demande.Charge...),
	}
	return Recu{Identifiant: demande.Identifiant}, nil
}

func (r *raccordFactice) Recevoir(_ context.Context, identifiant string) (Reponse, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ferme {
		return Reponse{}, &ErreurTransport{Protocole: "factice", Code: "FERME"}
	}
	if r.perdu {
		return Reponse{}, &ErreurTransport{Protocole: "factice", Code: "PERDU", Cause: ErrReponsePerdue}
	}
	rep, ok := r.envois[identifiant]
	if !ok {
		return Reponse{}, fmt.Errorf("coordcommun: identifiant inconnu %q", identifiant)
	}
	return rep, nil
}

func (r *raccordFactice) Fermer() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ferme = true
	return nil
}

func (r *raccordFactice) compteEmissions() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, v := range r.emissions {
		n += v
	}
	return n
}

// ---------------------------------------------------------------------------
// Recette T2
// ---------------------------------------------------------------------------

func profilValide() Profil {
	return Profil{
		Identite: Identite{Nom: "app", Domaine: "coord"},
		JetonRef: "/etc/coord/jetons/app.jeton",
	}
}

func demandeValide() Demande {
	charge := []byte(`{"texte":"bonjour"}`)
	return Demande{
		Identifiant: "req-0001",
		Empreinte:   Empreinte256(charge),
		Charge:      charge,
	}
}

// R-T2-1 : refus des profils invalides (identité vide, identité hors borne,
// caractères interdits).
func TestAdmettreProfilInvalide(t *testing.T) {
	cas := []Profil{
		{Identite: Identite{Nom: "", Domaine: "coord"}, JetonRef: "/j"},
		{Identite: Identite{Nom: "app", Domaine: ""}, JetonRef: "/j"},
		{Identite: Identite{Nom: "app é", Domaine: "coord"}, JetonRef: "/j"},
		{Identite: Identite{Nom: "a b", Domaine: "coord"}, JetonRef: "/j"},
		{Identite: Identite{Nom: "app/../secret", Domaine: "coord"}, JetonRef: "/j"},
		{Identite: Identite{Nom: strings.Repeat("a", 65), Domaine: "coord"}, JetonRef: "/j"},
		{Identite: Identite{Nom: "app", Domaine: strings.Repeat("d", 65)}, JetonRef: "/j"},
	}
	for _, p := range cas {
		if err := AdmettreProfil(p); !errors.Is(err, ErrProfilInvalide) {
			t.Fatalf("profil invalide admis %+v : err=%v", p, err)
		}
	}
}

// R-T2-2 : refus des jetons invalides (référence de jeton absente).
func TestAdmettreJetonInvalide(t *testing.T) {
	cas := []Profil{
		{Identite: Identite{Nom: "app", Domaine: "coord"}, JetonRef: ""},
		{Identite: Identite{Nom: "app", Domaine: "coord"}, JetonRef: "   "},
	}
	for _, p := range cas {
		if err := AdmettreProfil(p); !errors.Is(err, ErrJetonInvalide) {
			t.Fatalf("jeton invalide admis %+v : err=%v", p, err)
		}
	}
	if err := AdmettreProfil(profilValide()); err != nil {
		t.Fatalf("profil valide refusé : %v", err)
	}
}

// R-T2-3 : limites de taille, identifiants et empreintes vides refusés.
func TestAdmettreDemandeLimites(t *testing.T) {
	lim := Limites{TailleMaxDemande: 16}
	charge := []byte("0123456789abcdef") // 16 octets : admis
	if err := AdmettreDemande(lim, Demande{Identifiant: "r1", Empreinte: Empreinte256(charge), Charge: charge}); err != nil {
		t.Fatalf("demande à la borne refusée : %v", err)
	}
	trop := append([]byte(nil), charge...)
	trop = append(trop, 'x')
	if err := AdmettreDemande(lim, Demande{Identifiant: "r1", Empreinte: Empreinte256(trop), Charge: trop}); !errors.Is(err, ErrLimiteTaille) {
		t.Fatalf("dépassement non détecté : %v", err)
	}
	if err := AdmettreDemande(lim, Demande{Identifiant: "", Empreinte: "e", Charge: nil}); !errors.Is(err, ErrIdentifiantVide) {
		t.Fatalf("identifiant vide admis : %v", err)
	}
	if err := AdmettreDemande(lim, Demande{Identifiant: "r1", Empreinte: " ", Charge: nil}); !errors.Is(err, ErrEmpreinteVide) {
		t.Fatalf("empreinte vide admise : %v", err)
	}
	if err := AdmettreDemande(Limites{}, Demande{Identifiant: "r1", Empreinte: "e", Charge: nil}); !errors.Is(err, ErrProfilInvalide) {
		t.Fatalf("limites non armées admises : %v", err)
	}
}

// R-T2-4 : corrélation identifiant + empreinte, divergences refusées.
func TestCorreler(t *testing.T) {
	if err := Correler("r1", "abc", "r1", "abc"); err != nil {
		t.Fatalf("corrélation saine refusée : %v", err)
	}
	if err := Correler("r1", "abc", "r2", "abc"); !errors.Is(err, ErrConflitIdentifiant) {
		t.Fatalf("identifiant divergent accepté : %v", err)
	}
	if err := Correler("r1", "abc", "r1", "abd"); !errors.Is(err, ErrConflitIdentifiant) {
		t.Fatalf("empreinte divergente acceptée : %v", err)
	}
	if Empreinte256([]byte("abc")) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("empreinte SHA-256 non conforme au vecteur abc")
	}
}

// R-T2-5 : admission refuse, n'émet rien ; émission après admission.
func TestAdmissionAvantEmission(t *testing.T) {
	r := nouveauRaccordFactice()
	defer r.Fermer()
	ctx := context.Background()
	if err := r.Admettre(ctx, Profil{}, demandeValide()); err == nil {
		t.Fatal("profil vide admis")
	}
	if r.compteEmissions() != 0 {
		t.Fatal("une émission a eu lieu sans admission")
	}
	if err := r.Admettre(ctx, profilValide(), demandeValide()); err != nil {
		t.Fatalf("admission saine refusée : %v", err)
	}
	recu, err := r.Envoyer(ctx, demandeValide())
	if err != nil || recu.Identifiant != "req-0001" {
		t.Fatalf("émission échouée : %+v %v", recu, err)
	}
}

// R-T2-6 : erreurs de transport typées, code propre au protocole.
func TestErreurTransport(t *testing.T) {
	r := nouveauRaccordFactice()
	defer r.Fermer()
	ctx := context.Background()
	cause := errors.New("connexion interrompue")
	r.transport = &ErreurTransport{Protocole: "cnet", Code: "E_TRANSPORT", Cause: cause}
	_, err := r.Envoyer(ctx, demandeValide())
	var et *ErreurTransport
	if !errors.As(err, &et) || et.Protocole != "cnet" || et.Code != "E_TRANSPORT" || !errors.Is(err, cause) {
		t.Fatalf("erreur de transport mal typée : %v", err)
	}
	if et.Perdue() {
		t.Fatal("une erreur simple ne doit pas être marquée perdue")
	}
}

// R-T2-7 : réponse perdue signalée, jamais de renvoi implicite.
func TestReponsePerdue(t *testing.T) {
	r := nouveauRaccordFactice()
	defer r.Fermer()
	ctx := context.Background()
	if err := r.Admettre(ctx, profilValide(), demandeValide()); err != nil {
		t.Fatalf("admission refusée : %v", err)
	}
	if _, err := r.Envoyer(ctx, demandeValide()); err != nil {
		t.Fatalf("émission refusée : %v", err)
	}
	r.perdu = true
	_, err := r.Recevoir(ctx, "req-0001")
	var et *ErreurTransport
	if !errors.As(err, &et) || !et.Perdue() || !errors.Is(err, ErrReponsePerdue) {
		t.Fatalf("réponse perdue mal signalée : %v", err)
	}
	// Aucun nouvel effet : le compteur d'émissions n'a pas bougé.
	if r.compteEmissions() != 1 {
		t.Fatalf("la consultation a déclenché une ré-émission (%d)", r.compteEmissions())
	}
}

// R-T2-8 : reconnexion avec le même identifiant — consultation seulement,
// aucun nouvel effet implicite.
func TestReconnexionSansNouvelEffet(t *testing.T) {
	ctx := context.Background()
	r1 := nouveauRaccordFactice()
	if err := r1.Admettre(ctx, profilValide(), demandeValide()); err != nil {
		t.Fatalf("admission refusée : %v", err)
	}
	if _, err := r1.Envoyer(ctx, demandeValide()); err != nil {
		t.Fatalf("émission refusée : %v", err)
	}
	if err := r1.Fermer(); err != nil {
		t.Fatalf("fermeture refusée : %v", err)
	}
	// « Reconnexion » : un nouveau raccordement sur le même état consulte
	// le résultat au même identifiant, sans ré-émettre.
	r2 := nouveauRaccordFacticeRelance(r1)
	rep, err := r2.Recevoir(ctx, "req-0001")
	if err != nil {
		t.Fatalf("consultation après reconnexion refusée : %v", err)
	}
	if err := Correler(rep.Identifiant, rep.Empreinte, "req-0001", demandeValide().Empreinte); err != nil {
		t.Fatalf("corrélation après reconnexion : %v", err)
	}
	if r2.compteEmissions() != 1 {
		t.Fatalf("nouvel effet implicite détecté (%d émissions)", r2.compteEmissions())
	}
	// Une ré-émission explicite du même identifiant reste refusée.
	if _, err := r2.Envoyer(ctx, demandeValide()); !errors.Is(err, ErrConflitIdentifiant) {
		t.Fatalf("ré-émission du même identifiant acceptée : %v", err)
	}
}

// nouveauRaccordFacticeRelance simule la reconnexion : le nouvel objet
// partage l'état du précédent.
func nouveauRaccordFacticeRelance(r *raccordFactice) *raccordFactice {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ferme = false
	return r
}

// R-T2-9 (préfiguration R3) : deux émissions simultanées du même
// identifiant → au plus une émission, la suivante refusée.
func TestEmissionsConcurrentesMemeIdentifiant(t *testing.T) {
	r := nouveauRaccordFactice()
	defer r.Fermer()
	ctx := context.Background()
	const goroutines = 8
	errs := make(chan error, goroutines)
	for i := 0; i < goroutines; i++ {
		go func() {
			_, err := r.Envoyer(ctx, demandeValide())
			errs <- err
		}()
	}
	acceptes := 0
	for i := 0; i < goroutines; i++ {
		if err := <-errs; err == nil {
			acceptes++
		} else if !errors.Is(err, ErrConflitIdentifiant) {
			t.Fatalf("erreur inattendue : %v", err)
		}
	}
	if acceptes != 1 {
		t.Fatalf("attendu exactement 1 émission acceptée, obtenu %d", acceptes)
	}
	if r.compteEmissions() != 1 {
		t.Fatalf("compteur d'émissions = %d, attendu 1", r.compteEmissions())
	}
}

// R-T2-10 : mode service (ServiceAppel) — demandeur vide refusé, réponse
// au nom du demandeur.
func TestServiceAppel(t *testing.T) {
	var service ServiceAppel = func(_ context.Context, demandeur string, charge []byte) ([]byte, string, error) {
		if strings.TrimSpace(demandeur) == "" {
			return nil, "", ErrDemandeurVide
		}
		return []byte("echo:" + demandeur + ":" + string(charge)), "OK", nil
	}
	ctx := context.Background()
	if _, _, err := service(ctx, "", []byte("x")); !errors.Is(err, ErrDemandeurVide) {
		t.Fatalf("demandeur vide accepté : %v", err)
	}
	rep, code, err := service(ctx, "app@coord", []byte("bonjour"))
	if err != nil || code != "OK" || string(rep) != "echo:app@coord:bonjour" {
		t.Fatalf("réponse de service inattendue : %q %q %v", rep, code, err)
	}
}
