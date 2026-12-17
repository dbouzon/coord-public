// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: Apache-2.0

package coordrail

import (
    "bytes"
    "encoding/hex"
    "encoding/json"
    "net"
    "os"
    "strconv"
    "testing"
)

// Vérifie les octets du codec. Le rejeu avec état est couvert côté Python
// uniquement par ces vecteurs, le lecteur Go étant sans registre de rejeu.
func TestSharedTCCVectors(t *testing.T) {
    b, err := os.ReadFile("../../../../schemas/vectors/coordrail-v1.json")
    if err != nil { t.Fatal(err) }
    var f struct { Cas []struct {
        ID string `json:"id"`
        Entree struct {
            Sequence uint32 `json:"sequence"`
            MessageID string `json:"message_id_hex"`
            Session string `json:"session_hex"`
            Source uint32 `json:"source"`
            Destination uint32 `json:"destination"`
            Opcode byte `json:"opcode"`
            Format byte `json:"format"`
            Payload string `json:"payload"`
        } `json:"entree"`
        Attendue string `json:"sortie_attendue"`
    } `json:"cas"` }
    if err := json.Unmarshal(b, &f); err != nil { t.Fatal(err) }
    if len(f.Cas)==0 { t.Fatal("no vectors") }
    for _, c := range f.Cas {
        t.Run(c.ID, func(t *testing.T) {
            v := c.Entree
            sid, err := hex.DecodeString(v.Session); if err != nil { t.Fatal(err) }
            mid, err := strconv.ParseUint(v.MessageID, 16, 64); if err != nil { t.Fatal(err) }
            frame := TrameTCC{Sequence:v.Sequence, MessageID:mid, SessionID:sid,
                SourceID:v.Source, DestID:v.Destination, Opcode:v.Opcode,
                Format:v.Format, Payload:[]byte(v.Payload)}
            raw, err := EncoderTrameTCC(frame); if err != nil { t.Fatal(err) }
            if hex.EncodeToString(raw) != c.Attendue { t.Fatalf("got %x want %s", raw, c.Attendue) }
            a, z := net.Pipe()
            defer a.Close()
            go func() { defer z.Close(); _, _ = z.Write(raw) }()
            parsed, received, err := LireTrameTCC(a)
            if err != nil { t.Fatal(err) }
            if !bytes.Equal(raw, received) || !bytes.Equal(parsed.Payload, frame.Payload) ||
                parsed.MessageID != mid || !bytes.Equal(parsed.SessionID, sid) {
                t.Fatal("decoded frame differs")
            }
        })
    }
}
