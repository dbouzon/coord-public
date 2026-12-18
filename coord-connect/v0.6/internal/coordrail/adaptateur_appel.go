// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordrail

// Adaptateur d'appel et reprise (SPEC-COORD-LANG-APPEL-01) : branche un
// registre d'appel durable et un service hôte derrière la voie TCC DEMANDE.
// Enchaînement fail-closed : admission Lang (reçu INFO corrélé) -> clé
// d'appel (demandeur, request_id) -> inscription durable -> exécution unique
// -> résultat terminal persisté avant envoi -> trame retour CONTRIBUTION ou
// ECHEC_TECHNIQUE. Reprise : même clé + même empreinte -> état/résultat
// enregistré (UNKNOWN si l'issue est indéterminée) ; même clé + empreinte
// différente -> REQUEST_CONFLICT, sans nouvel appel.

import (
	"encoding/json"
	"sync"

	"github.com/dbouzon/coord-public/coord-connect/v0.6/internal/coordlang"
)

// ServiceAppel : effet externe exécuté par le service hôte. Retourne le
// résultat métier (JSON) ou un code d'erreur technique. La recette exige
// le nombre d'exécutions (§4).
type ServiceAppel func(demandeur string, appel coordlang.ChargeAppel) (resultat json.RawMessage, codeErr string)

// AdaptateurAppel : bus d'admission + registre d'appel + service hôte.
type AdaptateurAppel struct {
	Bus      *coordlang.Bus
	Registre *coordlang.RegistreAppels
	Service  ServiceAppel
	Secret   string // secret émetteur pour Bus.Deposer
	// ApresEffet : hook de panne déterministe entre l'effet externe et
	// l'écriture du résultat (recette §4) ; une erreur laisse l'appel
	// RUNNING sans trame retour.
	ApresEffet func() error

	mu sync.Mutex // sérialise la transition ACCEPTED -> RUNNING côté hôte
}

// NouveauAdaptateurAppel : branche l'adaptateur d'appel.
func NouveauAdaptateurAppel(bus *coordlang.Bus, reg *coordlang.RegistreAppels, svc ServiceAppel, secret string) *AdaptateurAppel {
	return &AdaptateurAppel{Bus: bus, Registre: reg, Service: svc, Secret: secret}
}

// RéponseAppel : trame retour applicative envoyée après le reçu d'admission.
type RéponseAppel struct {
	Opcode  byte
	Payload []byte
}

// traiter : point d'entrée du jalon 2. INFO -> reçu d'admission (plus une
// trame INFO de consultation si la charge est call.state.v1) ; DEMANDE ->
// reçu d'admission puis trame retour applicative.
func (a *AdaptateurAppel) traiter(t TrameTCC) (reçu []byte, rep *RéponseAppel, ok bool) {
	var p coordlang.Paquet
	if err := décoderJSONStrict(t.Payload, &p); err != nil {
		return nil, nil, false
	}
	// Concordance opcode / intention avant tout traitement.
	switch t.Opcode {
	case OpInfo:
		if p.Intention != coordlang.IntentionInfo {
			return nil, nil, false
		}
	case OpDemande:
		if p.Intention != coordlang.IntentionDemande {
			return nil, nil, false
		}
	default:
		return nil, nil, false
	}
	// 1. Admission Lang (reçu d'admission corrélé, jalon 1). Le statut
	// d'admission est vérifié AVANT tout accès au registre d'appel, toute
	// consultation d'état ou tout effet externe : un paquet rejeté ne déclenche
	// jamais l'appel.
	lang := NouveauAdaptateurLang(a.Bus, a.Secret)
	reçu, okAdm := lang.Traiter(t.Payload)
	if !okAdm {
		return nil, nil, false
	}
	var r ReçuAdmission
	if err := json.Unmarshal(reçu, &r); err != nil || r.Status != StatutAccepté {
		return reçu, nil, true // reçu REJECTED seul : aucun traitement ultérieur
	}
	if t.Opcode == OpInfo {
		return reçu, a.consultationÉtat(&p), true
	}
	return a.traiterDemande(&p, reçu)
}

// consultationÉtat : une charge call.state.v1 dans un paquet INFO est une
// consultation rendue dans le sens retour par une trame INFO.
func (a *AdaptateurAppel) consultationÉtat(p *coordlang.Paquet) *RéponseAppel {
	var etat coordlang.ChargeÉtatAppel
	if err := json.Unmarshal([]byte(p.Payload), &etat); err != nil || etat.Type != coordlang.TypeCallStateV1 {
		return nil // paquet INFO simple : reçu d'admission seul (jalon 1)
	}
	statut := coordlang.AppelInconnu
	if ap, connu, _ := a.Registre.Consulter(p.Depart, etat.RequestID); connu {
		statut = ap.Statut
		if statut == coordlang.AppelAccepté || statut == coordlang.AppelRunning {
			statut = coordlang.AppelInconnu // pas de résultat terminal durable
		}
	}
	raw, err := json.Marshal(coordlang.ChargeÉtatAppel{
		Type: coordlang.TypeCallStateV1, RequestID: etat.RequestID, Status: statut})
	if err != nil {
		return nil
	}
	return &RéponseAppel{Opcode: OpInfo, Payload: raw}
}

// traiterDemande : cycle de vie complet d'un appel (reçu déjà calculé).
func (a *AdaptateurAppel) traiterDemande(p *coordlang.Paquet, reçu []byte) ([]byte, *RéponseAppel, bool) {
	// 2. Charge typée de l'appel (décodage strict, schéma call.v1).
	var c coordlang.ChargeAppel
	if err := décoderJSONStrict([]byte(p.Payload), &c); err != nil || c.Valider() != nil {
		return nil, nil, false // demande illisible : fermeture sans trame retour
	}
	empreinte, err := coordlang.EmpreinteAppel(c.Operation, c.Params)
	if err != nil {
		return nil, nil, false
	}
	demandeur := p.Depart // identité stable fournie par le service
	// 3. Inscription durable avant l'effet externe ; la clé gagne ou perd.
	existant, créé, expiré, err := a.Registre.Enregistrer(demandeur, c.RequestID, empreinte, c.DeadlineAt)
	if err != nil {
		return nil, nil, false
	}
	if expiré {
		// clé purgée : jamais de seconde exécution (§3). Même empreinte ->
		// UNKNOWN ; empreinte différente -> REQUEST_CONFLICT.
		if existant.Empreinte != empreinte {
			raw, _ := json.Marshal(coordlang.ChargeErreurAppel{
				Type: coordlang.TypeCallErrorV1, RequestID: c.RequestID, Code: coordlang.CodeConflitAppel})
			return reçu, &RéponseAppel{Opcode: OpEchec, Payload: raw}, true
		}
		res, _ := json.Marshal(coordlang.ChargeRésultatAppel{
			Type: coordlang.TypeCallResultV1, RequestID: c.RequestID, Status: coordlang.AppelInconnu})
		return reçu, &RéponseAppel{Opcode: OpContribution, Payload: res}, true
	}
	if !créé {
		if existant.Empreinte != empreinte {
			// même clé, empreinte différente : conflit, sans nouvel appel.
			raw, _ := json.Marshal(coordlang.ChargeErreurAppel{
				Type: coordlang.TypeCallErrorV1, RequestID: c.RequestID, Code: coordlang.CodeConflitAppel})
			return reçu, &RéponseAppel{Opcode: OpEchec, Payload: raw}, true
		}
		return reçu, a.réponseEnregistrée(existant, c.RequestID), true
	}
	// 4. Un seul vainqueur exécute la transition ACCEPTED -> RUNNING.
	a.mu.Lock()
	gagné, err := a.Registre.PasserRunning(demandeur, c.RequestID)
	a.mu.Unlock()
	if err != nil || !gagné {
		ap, connu, _ := a.Registre.Consulter(demandeur, c.RequestID)
		if !connu {
			return nil, nil, false
		}
		return reçu, a.réponseEnregistrée(ap, c.RequestID), true
	}
	// 5. Effet externe, puis persistance du résultat terminal AVANT envoi.
	resultat, codeErr := a.Service(demandeur, c)
	if a.ApresEffet != nil {
		if err := a.ApresEffet(); err != nil {
			// interruption entre effet et écriture : l'appel reste RUNNING,
			// aucune trame retour ; la reprise rendra UNKNOWN.
			return reçu, nil, true
		}
	}
	// 6. Résultat terminal persisté AVANT son envoi : sans confirmation
	// d'écriture, aucune trame retour n'est émise (issue indéterminée).
	if codeErr != "" {
		if err := a.Registre.Terminer(demandeur, c.RequestID, coordlang.AppelÉchoué, "", codeErr); err != nil {
			return reçu, nil, true // panne de persistance : pas de trame retour
		}
		raw, _ := json.Marshal(coordlang.ChargeErreurAppel{
			Type: coordlang.TypeCallErrorV1, RequestID: c.RequestID, Code: codeErr})
		return reçu, &RéponseAppel{Opcode: OpEchec, Payload: raw}, true
	}
	if err := a.Registre.Terminer(demandeur, c.RequestID, coordlang.AppelRéussi, string(resultat), ""); err != nil {
		return reçu, nil, true // panne de persistance : pas de trame retour
	}
	res, _ := json.Marshal(coordlang.ChargeRésultatAppel{
		Type: coordlang.TypeCallResultV1, RequestID: c.RequestID, Status: coordlang.AppelRéussi, Result: resultat})
	return reçu, &RéponseAppel{Opcode: OpContribution, Payload: res}, true
}

// réponseEnregistrée : même clé + même empreinte -> état/résultat enregistré,
// sans seconde exécution. Sans résultat terminal durable : UNKNOWN (§3).
func (a *AdaptateurAppel) réponseEnregistrée(ap *coordlang.Appel, requestID string) *RéponseAppel {
	switch ap.Statut {
	case coordlang.AppelRéussi:
		res, _ := json.Marshal(coordlang.ChargeRésultatAppel{
			Type: coordlang.TypeCallResultV1, RequestID: requestID, Status: ap.Statut,
			Result: json.RawMessage(ap.Resultat)})
		return &RéponseAppel{Opcode: OpContribution, Payload: res}
	case coordlang.AppelÉchoué:
		raw, _ := json.Marshal(coordlang.ChargeErreurAppel{
			Type: coordlang.TypeCallErrorV1, RequestID: requestID, Code: ap.Code})
		return &RéponseAppel{Opcode: OpEchec, Payload: raw}
	default: // ACCEPTED / RUNNING sans résultat terminal : issue indéterminée
		res, _ := json.Marshal(coordlang.ChargeRésultatAppel{
			Type: coordlang.TypeCallResultV1, RequestID: requestID, Status: coordlang.AppelInconnu})
		return &RéponseAppel{Opcode: OpContribution, Payload: res}
	}
}
