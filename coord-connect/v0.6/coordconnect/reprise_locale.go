// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordconnect

import (
    "bytes"
    "crypto/sha256"
    "encoding/hex"
    "encoding/json"
    "errors"
    "fmt"
    "strings"
    "time"
)

// EntreeRepriseLocale is a snapshot of a durable call entry.
type EntreeRepriseLocale struct {
    Cle string
    Empreinte string
    Etat string
    Charge json.RawMessage
    Echeance string
    CreeLe int64
    Tentatives int
    Detail string
}

var (
    ErrRepriseCleVide = errors.New("clé de reprise vide")
    ErrRepriseEmpreinte = errors.New("empreinte de reprise invalide")
    ErrRepriseConflit = errors.New("conflit de reprise")
    ErrRepriseInconnue = errors.New("entrée de reprise inconnue")
    ErrRepriseTerminale = errors.New("entrée de reprise terminale")
    ErrRepriseTransition = errors.New("transition de reprise invalide")
)

// RepriseLocale exposes the session's existing journal without changing its format.
// All read-modify-write operations hold the journal lock.
type RepriseLocale struct { journal *journalAppels }

func AdaptateurReprise(s *Session) *RepriseLocale {
    if s == nil || s.journal == nil { return nil }
    return &RepriseLocale{journal: s.journal}
}

func EmpreinteReprise(charge []byte) string {
    sum := sha256.Sum256(charge)
    return hex.EncodeToString(sum[:])
}

func copieReprise(e *entreeAppel) *EntreeRepriseLocale {
    return &EntreeRepriseLocale{
        Cle: e.RequestID, Empreinte: EmpreinteReprise(e.Charge),
        Etat: e.Etat, Charge: append(json.RawMessage(nil), e.Charge...),
        Echeance: e.DeadlineAt, CreeLe: e.CreatedAt,
        Tentatives: e.Tentatives, Detail: e.Detail,
    }
}

func (r *RepriseLocale) Reserver(cle, empreinte string, charge []byte, echeance string) (*EntreeRepriseLocale, error) {
    if strings.TrimSpace(cle) == "" { return nil, ErrRepriseCleVide }
    if empreinte == "" || empreinte != EmpreinteReprise(charge) { return nil, ErrRepriseEmpreinte }
    if !json.Valid(charge) { return nil, fmt.Errorf("%w: charge JSON", ErrRepriseTransition) }
    if echeance != "" {
        if _, err := time.Parse(time.RFC3339, echeance); err != nil { return nil, fmt.Errorf("%w: échéance", ErrRepriseTransition) }
    }
    j := r.journal
    j.mu.Lock()
    defer j.mu.Unlock()
    if e := j.entrees[cle]; e != nil {
        if EmpreinteReprise(e.Charge) != empreinte || !bytes.Equal(e.Charge, charge) { return nil, ErrRepriseConflit }
        return copieReprise(e), nil
    }
    e := &entreeAppel{SchemaVersion: schemaJournal, RequestID: cle, Etat: etatReserve,
        Tentatives: 1, CreatedAt: time.Now().UnixNano(), Charge: append(json.RawMessage(nil), charge...), DeadlineAt: echeance}
    if err := j.ecrire(e); err != nil { return nil, err }
    return copieReprise(e), nil
}

func (r *RepriseLocale) MarquerEmis(cle string) error {
    j := r.journal
    j.mu.Lock()
    defer j.mu.Unlock()
    e := j.entrees[cle]
    if e == nil { return ErrRepriseInconnue }
    if e.terminal() { return ErrRepriseTerminale }
    if e.Etat != etatReserve { return ErrRepriseTransition }
    next := *e
    next.Etat = etatEmis
    return j.ecrire(&next)
}

func (r *RepriseLocale) Terminer(cle, etat, detail string) error {
    if !etatsTerminaux[etat] { return ErrRepriseTransition }
    j := r.journal
    j.mu.Lock()
    defer j.mu.Unlock()
    e := j.entrees[cle]
    if e == nil { return ErrRepriseInconnue }
    if e.terminal() { return ErrRepriseTerminale }
    next := *e
    next.Etat, next.Detail = etat, detail
    return j.ecrire(&next)
}

func (r *RepriseLocale) Consulter(cle string) (*EntreeRepriseLocale, error) {
    j := r.journal
    j.mu.Lock()
    defer j.mu.Unlock()
    if e := j.entrees[cle]; e != nil { return copieReprise(e), nil }
    return nil, ErrRepriseInconnue
}

func (r *RepriseLocale) EnAttente() []EntreeRepriseLocale {
    entries := r.journal.toutes()
    out := make([]EntreeRepriseLocale, 0)
    for _, e := range entries {
        if !e.terminal() { out = append(out, *copieReprise(e)) }
    }
    return out
}
