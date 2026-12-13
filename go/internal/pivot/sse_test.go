// Copyright © 2026 Denis Bouzon — ORCID https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

package pivot

// Batterie F3 (lot P2, spec v0.5 §6 et §10) : flux SSE texte seul, factice
// deterministe sur 127.0.0.1 uniquement. Chunk malforme, EOF premature,
// [DONE] absent, annulation cooperative, bornes, silence inter-chunk,
// empreintes des schemas de chunks fixes avant lancement.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func habiliteSSE(conf *ProfilConfiance) { conf.FluxSSE = true }

// ecrireChunk : ecrit un evenement SSE data: <chunk> et purge le tampon.
func ecrireChunk(w http.ResponseWriter, chunk string) {
	f, ok := w.(http.Flusher)
	if !ok {
		panic("pas de flusher")
	}
	_, _ = fmt.Fprintf(w, "data: %s\n\n", chunk)
	f.Flush()
}

func chunkDeltaTexte(contenu string) string {
	return `{"id":"chatcmpl-factice","object":"chat.completion.chunk","created":1765632000,"model":"factice-modele-1","choices":[{"index":0,"delta":{"content":"` + contenu + `"},"finish_reason":null}]}`
}

func chunkTerminal(reason string) string {
	return `{"id":"chatcmpl-factice","object":"chat.completion.chunk","created":1765632000,"model":"factice-modele-1","choices":[{"index":0,"delta":{},"finish_reason":"` + reason + `"}]}`
}

const chunkUsageFactice = `{"id":"chatcmpl-factice","object":"chat.completion.chunk","created":1765632000,"model":"factice-modele-1","usage":{"prompt_tokens":12,"completion_tokens":5,"total_tokens":17}}`

const marqueurDone = "data: [DONE]\n\n"

// fluxNominal : deltas + terminal + usage + [DONE].
func fluxNominal(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	ecrireChunk(w, chunkDeltaTexte("Bonjour "))
	ecrireChunk(w, chunkDeltaTexte("le monde"))
	ecrireChunk(w, chunkTerminal("stop"))
	ecrireChunk(w, chunkUsageFactice)
	_, _ = fmt.Fprint(w, marqueurDone)
}

func TestP2FluxNominal(t *testing.T) {
	e := monter(t, habiliteSSE, fluxNominal)
	rep, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej != nil {
		t.Fatalf("rejet inattendu: %+v", rej)
	}
	if rep.Contenu != "Bonjour le monde" {
		t.Fatalf("contenu = %q", rep.Contenu)
	}
	if rep.FinishReason != "stop" {
		t.Fatalf("finish = %q", rep.FinishReason)
	}
	if rep.Usage.TotalTokens != 17 {
		t.Fatalf("usage = %+v", rep.Usage)
	}
	// stream:true envoye, plafond de sortie toujours present (spec §5.1).
	corps := string(e.corpsRecu)
	if !strings.Contains(corps, `"stream":true`) {
		t.Fatalf("stream absent du corps: %s", corps)
	}
	if !strings.Contains(corps, `"max_tokens":1024`) {
		t.Fatalf("plafond de sortie absent: %s", corps)
	}
	// Reglement au reel conservateur, borne par la reservation.
	e.budget.mu.Lock()
	regle := e.budget.regle
	e.budget.mu.Unlock()
	if regle != 32 {
		t.Fatalf("reglement = %d, attendu 32", regle)
	}
}

func TestP2FluxRejeu(t *testing.T) {
	e := monter(t, habiliteSSE, fluxNominal)
	rep1, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej != nil {
		t.Fatal(rej)
	}
	rep2, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej != nil {
		t.Fatal(rej)
	}
	if rep1.Contenu != rep2.Contenu || e.compteur() != 1 {
		t.Fatalf("rejeu : compteur=%d", e.compteur())
	}
}

func TestP2ProfilNonHabilite(t *testing.T) {
	e := monter(t, nil, fluxNominal) // FluxSSE laisse a faux
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodePolicy {
		t.Fatalf("attendu E_POLICY: %+v", rej)
	}
	if e.compteur() != 0 {
		t.Fatalf("aucun appel attendu, compteur=%d", e.compteur())
	}
}

func TestP2ChunkMalforme(t *testing.T) {
	// Corpus F3 : champ inconnu, content non chaine, finish_reason inconnu,
	// delta avec champ inconnu, chunk sans charge utile, model divergent,
	// usage incoherent.
	vecteurs := []struct {
		nom   string
		chunk string
	}{
		{"champ inconnu", `{"id":"c","object":"chat.completion.chunk","created":1,"model":"factice-modele-1","foo":1,"choices":[{"index":0,"delta":{"content":"x"},"finish_reason":null}]}`},
		{"content non chaine", `{"choices":[{"index":0,"delta":{"content":42},"finish_reason":null}]}`},
		{"finish inconnu", `{"choices":[{"index":0,"delta":{},"finish_reason":"autre"}]}`},
		{"delta inconnu", `{"choices":[{"index":0,"delta":{"role":"user"},"finish_reason":null}]}`},
		{"sans charge", `{"id":"c","object":"chat.completion.chunk","created":1,"model":"factice-modele-1"}`},
		{"terminal avec texte", `{"choices":[{"index":0,"delta":{"content":"x"},"finish_reason":"stop"}]}`},
		{"usage incoherent", `{"usage":{"prompt_tokens":3,"completion_tokens":4,"total_tokens":9}}`},
		{"model divergent", `{"id":"c","object":"chat.completion.chunk","created":1,"model":"autre-modele","choices":[{"index":0,"delta":{"content":"x"},"finish_reason":null}]}`},
	}
	for _, v := range vecteurs {
		e := monter(t, habiliteSSE, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			ecrireChunk(w, v.chunk)
			ecrireChunk(w, chunkTerminal("stop"))
			ecrireChunk(w, chunkUsageFactice)
			_, _ = fmt.Fprint(w, marqueurDone)
		})
		_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
		if rej == nil || rej.Code != CodePayload {
			t.Fatalf("%s : attendu E_PAYLOAD: %+v", v.nom, rej)
		}
	}
}

func TestP2EOFPremature(t *testing.T) {
	e := monter(t, habiliteSSE, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
		// fermeture sans terminal, sans usage, sans [DONE]
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodeIssueInconnue {
		t.Fatalf("attendu E_ISSUE_INCONNUE: %+v", rej)
	}
}

func TestP2MarqueurDoneAbsent(t *testing.T) {
	e := monter(t, habiliteSSE, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
		ecrireChunk(w, chunkTerminal("stop"))
		ecrireChunk(w, chunkUsageFactice)
		// EOF apres usage sans le marqueur
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD ([DONE] absent): %+v", rej)
	}
}

func TestP2DoneSansTerminal(t *testing.T) {
	e := monter(t, habiliteSSE, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
		_, _ = fmt.Fprint(w, marqueurDone)
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD: %+v", rej)
	}
}

func TestP2UsageAbsentFacturable(t *testing.T) {
	e := monter(t, habiliteSSE, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
		ecrireChunk(w, chunkTerminal("stop"))
		_, _ = fmt.Fprint(w, marqueurDone)
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD: %+v", rej)
	}
}

func TestP2TexteHorsBorne(t *testing.T) {
	e := monter(t, func(conf *ProfilConfiance) {
		habiliteSSE(conf)
		conf.BorneReponseOctets = 16
	}, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("0123456789abcdef")) // 16 : limite
		ecrireChunk(w, chunkDeltaTexte("x"))                // 17 : abandon
		ecrireChunk(w, chunkTerminal("stop"))
		ecrireChunk(w, chunkUsageFactice)
		_, _ = fmt.Fprint(w, marqueurDone)
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD (borne): %+v", rej)
	}
}

func TestP2AnnulationCooperative(t *testing.T) {
	e := monter(t, habiliteSSE, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
		<-r.Context().Done() // bloque jusqu'a l'annulation demandee
	})
	ctx, annuler := context.WithCancel(context.Background())
	progression := func(octets int64) {
		if octets > 0 {
			annuler() // decision cooperative de l'appelant
		}
	}
	_, rej := PFlux(ctx, e.conf, e.deps, requeteNominal(), progression)
	if rej == nil || rej.Code != CodeIssueInconnue {
		t.Fatalf("attendu E_ISSUE_INCONNUE (annulation): %+v", rej)
	}
}

func TestP2SilenceInterChunk(t *testing.T) {
	e := monter(t, func(conf *ProfilConfiance) {
		habiliteSSE(conf)
		conf.TimeoutMs = 300
	}, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
		time.Sleep(900 * time.Millisecond) // silence > timeout_ms
		ecrireChunk(w, chunkTerminal("stop"))
		ecrireChunk(w, chunkUsageFactice)
		_, _ = fmt.Fprint(w, marqueurDone)
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodeTimeout {
		t.Fatalf("attendu E_TIMEOUT: %+v", rej)
	}
}

func TestP2ContentTypeExige(t *testing.T) {
	// le factice n'impose PAS text/event-stream : monter laisse application/json
	e := monter(t, habiliteSSE, func(w http.ResponseWriter, _ *http.Request) {
		ecrireChunk(w, chunkDeltaTexte("Bonjour "))
	})
	_, rej := PFlux(context.Background(), e.conf, e.deps, requeteNominal(), nil)
	if rej == nil || rej.Code != CodePayload {
		t.Fatalf("attendu E_PAYLOAD: %+v", rej)
	}
}

// TestP2EmpreintesSchemasFlux : les schemas de chunks etaient FIXES avant le
// lancement (critere d'entree P2) ; toute derive est un echec.
func TestP2EmpreintesSchemasFlux(t *testing.T) {
	corps, err := os.ReadFile("schemas/manifeste.json")
	if err != nil {
		t.Fatal(err)
	}
	manifeste := map[string]string{}
	for _, ligne := range strings.Split(strings.TrimSpace(string(corps)), "\n") {
		champs := strings.Fields(ligne)
		if len(champs) != 2 {
			t.Fatalf("ligne manifeste invalide: %q", ligne)
		}
		manifeste[champs[1]] = champs[0]
	}
	for _, nom := range []string{"requete.schema.json", "reponse.schema.json", "chunk-delta.schema.json", "chunk-terminal.schema.json", "chunk-usage.schema.json"} {
		b, err := os.ReadFile("schemas/" + nom)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256(b)
		if hex.EncodeToString(h[:]) != manifeste[nom] {
			t.Fatalf("empreinte divergente pour %s", nom)
		}
	}
}
