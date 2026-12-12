// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX: AGPL-3.0-only

package pont

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"time"
)

// EntreeJournal : trace de chaque appel de tool (règle de réception : une IA
// cite ce qu'elle a réellement lu ; sans empreinte correspondante ici, la
// réponse est réputée non fondée).
type EntreeJournal struct {
	Horodatage time.Time       `json:"horodatage"`
	Mission    string          `json:"mission"`
	Outil      string          `json:"outil"`
	Arguments  json.RawMessage `json:"arguments"`
	Octets     int             `json:"octets"`
	SHA256     string          `json:"sha256"`
	Statut     string          `json:"statut"` // OK | ERREUR | DESACTIVE | PLAFOND
}

// Journaliser appends une entrée au journal de la mission (best-effort : une
// panne de journal n'interrompt pas l'échange, l'entrée est alors perdue et
// la réception le constatera par absence d'empreinte).
func (s *Session) Journaliser(e EntreeJournal) error {
	if e.Horodatage.IsZero() {
		e.Horodatage = time.Now().UTC()
	}
	e.Mission = s.ID
	ligne, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.JournalTools(), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("journal indisponible : %w", err)
	}
	defer f.Close()
	_, err = f.Write(append(ligne, '\n'))
	return err
}

// LireJournal : relecture du journal de la mission (qualification, réception).
func (s *Session) LireJournal() ([]EntreeJournal, error) {
	data, err := os.ReadFile(s.JournalTools())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []EntreeJournal
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		ligne := bytes.TrimSpace(sc.Bytes())
		if len(ligne) == 0 {
			continue
		}
		var e EntreeJournal
		if err := json.Unmarshal(ligne, &e); err != nil {
			return out, fmt.Errorf("journal corrompu : %w", err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}
