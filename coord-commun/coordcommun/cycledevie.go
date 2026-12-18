// Contrat commun de cycle de vie (lot T4, SPEC-COORD-COMMUN-01 v0.2, issue
// #146). Ce fichier porte : le contrat Instance (provisionner / démarrer /
// arrêter / superviser), les états observables d'une instance, le
// provisionnement déclaratif fail-closed (répertoires 0700, fichiers privés
// 0600, AUCUN écrasement), la validation loopback des API locales et la
// comparaison de jeton en temps constant. Aucun mécanisme de module
// (systemd, démon Python, rail A2A) n'est imposé ni modifié : les modules
// branchent leurs procédés propres AU-DESSUS du contrat.

// Copyright © 2026 Denis Bouzon — licence du dépôt (AGPL-3.0 ou option commerciale).

package coordcommun

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// ---------------------------------------------------------------------------
// États observables d'une instance (supervision, arbitrage C2)
// ---------------------------------------------------------------------------

const (
	// EtatInstanceAbsente : non provisionnée.
	EtatInstanceAbsente = "ABSENTE"
	// EtatInstancePrete : provisionnée (layout sur disque), arrêtée.
	EtatInstancePrete = "PRETE"
	// EtatInstanceDemarree : en service.
	EtatInstanceDemarree = "DEMARREE"
	// EtatInstanceArretee : arrêt propre (redémarrage possible sur
	// décision du superviseur ou du pilote).
	EtatInstanceArretee = "ARRETEE"
	// EtatInstanceDefaillante : échec du procédé ; arbitrage superviseur
	// ou pilote (rangée vers ARRETEE par Arreter). AUCUN redémarrage
	// automatique : ce module ne décide jamais d'un nouvel effet.
	EtatInstanceDefaillante = "DEFAILLANTE"
)

// EtatInstanceConnu indique si un état de cycle de vie est connu du contrat.
func EtatInstanceConnu(etat string) bool {
	switch etat {
	case EtatInstanceAbsente, EtatInstancePrete, EtatInstanceDemarree, EtatInstanceArretee, EtatInstanceDefaillante:
		return true
	}
	return false
}

// ---------------------------------------------------------------------------
// Erreurs (fail-closed)
// ---------------------------------------------------------------------------

var (
	// ErrProvisionExistant : provisionnement refusé, un fichier cible
	// existe déjà (aucun écrasement, jamais).
	ErrProvisionExistant = errors.New("coordcommun: cible de provisionnement déjà existante, écrasement refusé")
	// ErrNomInstanceInvalide : nom d'instance non injectif (séparateur de
	// chemin, point, point-point, vide).
	ErrNomInstanceInvalide = errors.New("coordcommun: nom d'instance invalide")
	// ErrAdresseNonLoopback : une API locale ne peut écouter que le
	// loopback (jamais une adresse publique).
	ErrAdresseNonLoopback = errors.New("coordcommun: adresse API non loopback")
	// ErrJetonAbsent : jeton attendu absent ou vide (fail-closed : jamais
	// d'accès sans secret).
	ErrJetonAbsent = errors.New("coordcommun: jeton absent")
)

// ---------------------------------------------------------------------------
// Contrat Instance (T4)
// ---------------------------------------------------------------------------

// Instance est le contrat commun de cycle de vie supervisable par COORD
// Manager (arbitrage C2 : le Manager supervise, le pilote décide). Les
// transitions sont DISTINCTES et atomiques :
//
//   - Provisionner : ABSENTE -> PRETE. Crée le layout déclaratif (répertoires
//     0700, fichiers privés 0600, jeton généré). Refusé si un élément cible
//     existe déjà : AUCUN écrasement (fail-closed).
//   - Demarrer : PRETE ou ARRETEE -> DEMARREE. Un échec du procédé passe
//     l'instance DEFAILLANTE.
//   - Arreter : DEMARREE -> ARRETEE (arrêt propre : jetons et verrous
//     libérés, journaux fermés) ; DEFAILLANTE -> ARRETEE (rangement
//     explicite, arbitrage superviseur ou pilote).
//   - Etat : observable à tout instant, AUCUN secret dans l'état rendu.
//
// AUCUN redémarrage automatique depuis DEFAILLANTE : la reprise d'un effet
// ou d'un procédé est une décision, jamais un réflexe de cette bibliothèque.
type Instance interface {
	Provisionner() error
	Demarrer() error
	Arreter() error
	Etat() string
}

// ---------------------------------------------------------------------------
// Provisionnement déclaratif (extrait du provisionnement Connect T4)
// ---------------------------------------------------------------------------

// PlanProvision : layout déclaratif d'une instance. Répertoires créés 0700,
// fichiers privés écrits 0600. Un plan vide est invalide.
type PlanProvision struct {
	Repertoires    []string
	FichiersPrives map[string][]byte
}

// NomInstanceValide : nom injectif utilisable dans des chemins (pas de
// séparateur, pas de ., pas de .., ni vide).
func NomInstanceValide(nom string) bool {
	if nom == "" || nom == "." || nom == ".." {
		return false
	}
	if strings.ContainsRune(nom, '/') || strings.ContainsRune(nom, filepath.Separator) {
		return false
	}
	if strings.ContainsRune(nom, '\\') {
		return false
	}
	return true
}

// ProvisionnerPlan applique le layout : MkdirAll 0700 pour chaque
// répertoire, écriture 0600 pour chaque fichier privé, avec chmod forcé
// (umask ignorée). Fail-closed : si un chemin de FICHIER existe déjà
// (lien symbolique compris), le plan est refusé ENTIER ; les répertoires
// peuvent exister (idempotents) mais jamais remplacés par autre chose.
func ProvisionnerPlan(plan PlanProvision) error {
	if len(plan.Repertoires) == 0 && len(plan.FichiersPrives) == 0 {
		return fmt.Errorf("coordcommun: plan de provisionnement vide")
	}
	for _, rep := range plan.Repertoires {
		if rep == "" {
			return errors.New("coordcommun: répertoire vide dans le plan de provisionnement")
		}
		if err := os.MkdirAll(rep, 0o700); err != nil {
			return fmt.Errorf("coordcommun: répertoire %s : %w", rep, err)
		}
		if err := os.Chmod(rep, 0o700); err != nil {
			return fmt.Errorf("coordcommun: chmod répertoire %s : %w", rep, err)
		}
	}
	for chemin, contenu := range plan.FichiersPrives {
		if chemin == "" {
			return errors.New("coordcommun: chemin de fichier vide dans le plan de provisionnement")
		}
		if _, err := os.Lstat(chemin); err == nil {
			return fmt.Errorf("%w : %s", ErrProvisionExistant, chemin)
		}
		if err := os.MkdirAll(filepath.Dir(chemin), 0o700); err != nil {
			return fmt.Errorf("coordcommun: répertoire de %s : %w", chemin, err)
		}
		if err := os.WriteFile(chemin, contenu, 0o600); err != nil {
			return fmt.Errorf("coordcommun: écriture %s : %w", chemin, err)
		}
		if err := os.Chmod(chemin, 0o600); err != nil {
			return fmt.Errorf("coordcommun: chmod %s : %w", chemin, err)
		}
	}
	return nil
}

// GenererJeton : jeton hexadécimal de nOctets octets aléatoires
// (crypto/rand). nOctets < 16 est refusé (jamais de jeton faible).
func GenererJeton(nOctets int) (string, error) {
	if nOctets < 16 {
		return "", fmt.Errorf("coordcommun: jeton trop court (%d octets, 16 minimum)", nOctets)
	}
	brut := make([]byte, nOctets)
	if _, err := rand.Read(brut); err != nil {
		return "", fmt.Errorf("coordcommun: génération du jeton : %w", err)
	}
	return hex.EncodeToString(brut), nil
}

// ---------------------------------------------------------------------------
// API locales : loopback uniquement, jeton en temps constant
// (extraction de Connect T5 : ValiderAdresseAPI, protection de façade)
// ---------------------------------------------------------------------------

// ValiderAdresseLoopback : une API locale n'accepte QUE le loopback
// (127.0.0.1, ::1, localhost). Fail-closed : hôte introuvable, adresse
// sans port ou non loopback = refus.
func ValiderAdresseLoopback(adresse string) error {
	hote, _, err := net.SplitHostPort(adresse)
	if err != nil {
		return fmt.Errorf("%w : adresse invalide : %v", ErrAdresseNonLoopback, err)
	}
	if ip := net.ParseIP(hote); ip == nil {
		if hote != "localhost" {
			return fmt.Errorf("%w : %q", ErrAdresseNonLoopback, adresse)
		}
		return nil
	} else if !ip.IsLoopback() {
		return fmt.Errorf("%w : %q", ErrAdresseNonLoopback, adresse)
	}
	return nil
}

// JetonValide : comparaison en temps constant. Un jeton attendu absent ou
// vide refuse TOUT (fail-closed : jamais d'accès sans secret).
func JetonValide(recu, attendu string) bool {
	if attendu == "" || recu == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(recu), []byte(attendu)) == 1
}

// ---------------------------------------------------------------------------
// Implémentation de référence : InstanceMemoire (transitions atomiques)
// ---------------------------------------------------------------------------

// InstanceMemoire : implémentation de référence du contrat Instance pour
// les modules qui branchent leurs procédés propres (démarrage/arrêt
// injectés). Toutes les transitions sont atomiques (mutex) : sous
// concurrence, un seul Demarrer et un seul Arreter sont effectifs.
type InstanceMemoire struct {
	mu        sync.Mutex
	etat      string
	demarrage func() error
	arret     func() error
}

// NouvelleInstanceMemoire : instance ABSENTE ; demarrage et arret sont les
// procédés du module (nil = succès immédiat).
func NouvelleInstanceMemoire(demarrage, arret func() error) *InstanceMemoire {
	return &InstanceMemoire{etat: EtatInstanceAbsente, demarrage: demarrage, arret: arret}
}

// Provisionner : ABSENTE -> PRETE (refus sinon).
func (im *InstanceMemoire) Provisionner() error {
	im.mu.Lock()
	defer im.mu.Unlock()
	if im.etat != EtatInstanceAbsente {
		return fmt.Errorf("%w : %s -> PRETE", ErrTransitionInvalide, im.etat)
	}
	im.etat = EtatInstancePrete
	return nil
}

// Demarrer : PRETE ou ARRETEE -> DEMARREE ; échec du procédé ->
// DEFAILLANTE. DEFAILLANTE ne redémarre jamais directement.
func (im *InstanceMemoire) Demarrer() error {
	im.mu.Lock()
	defer im.mu.Unlock()
	switch im.etat {
	case EtatInstancePrete, EtatInstanceArretee:
	default:
		return fmt.Errorf("%w : %s -> DEMARREE", ErrTransitionInvalide, im.etat)
	}
	if err := appeler(im.demarrage); err != nil {
		im.etat = EtatInstanceDefaillante
		return err
	}
	im.etat = EtatInstanceDemarree
	return nil
}

// Arreter : DEMARREE -> ARRETEE (arrêt propre) ; DEFAILLANTE -> ARRETEE
// (rangement explicite). Le procédé d'arrêt est TOUJOURS appelé, son
// échec est rendu, l'état reste cohérent (ARRETEE après rangement).
func (im *InstanceMemoire) Arreter() error {
	im.mu.Lock()
	defer im.mu.Unlock()
	switch im.etat {
	case EtatInstanceDemarree, EtatInstanceDefaillante:
	default:
		return fmt.Errorf("%w : %s -> ARRETEE", ErrTransitionInvalide, im.etat)
	}
	err := appeler(im.arret)
	im.etat = EtatInstanceArretee
	return err
}

// Etat : observable, aucun secret.
func (im *InstanceMemoire) Etat() string {
	im.mu.Lock()
	defer im.mu.Unlock()
	return im.etat
}

func appeler(f func() error) error {
	if f == nil {
		return nil
	}
	return f()
}
