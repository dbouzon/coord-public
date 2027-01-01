// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

// Recette ciblée du verdict A_CORRIGER (#171, second cas) : retour à enveloppe
// valide et charge JSON valide mais request_id divergent. Le rejet doit fermer
// la connexion et ne pas consommer la séquence reçue (fail-closed).
package coordrail

import (
	"bytes"
	"net"
	"testing"
)

func TestRetourRequestIDDivergentFermeEtNeConsommePas(t *testing.T) {
	cSrv, cCli := net.Pipe()
	session := bytes.Repeat([]byte{0x01}, 16)
	x := &Connexion{conn: cCli, session: session, seq: 2, seqReçu: 2, msgID: 2}
	raw, err := EncoderTrameTCC(TrameTCC{
		Sequence: 2, MessageID: 1, SessionID: session,
		SourceID: SourceConnecteur, DestID: DestinationPair,
		Opcode: OpContribution, Format: FormatJSON,
		Payload: []byte(`{"request_id":"req-autre","statut":"ok"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		_, _ = cSrv.Write(raw)
		_ = cSrv.Close()
	}()
	if _, err := x.lireRetourAppelVerrouillé("req-1"); err == nil {
		t.Fatal("retour request_id divergent accepté à tort")
	}
	if x.seqReçu != 2 {
		t.Fatalf("séquence consommée après rejet : %d", x.seqReçu)
	}
	// connexion fermée par le rejet : tout échange ultérieur échoue
	if _, _, err := LireTrameTCC(x.conn); err == nil {
		t.Fatal("connexion encore ouverte après rejet")
	}
}
