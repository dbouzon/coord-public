// Copyright © 2026 Denis Bouzon
// ORCID: https://orcid.org/0009-0007-8894-8902
// SPDX-License-Identifier: AGPL-3.0-only

// Tests unitaires SPEC-DEBAT-CONVERGENT-01 v0.4.1 (10 figeages),
// sans clé API ni réseau : fonctions pures du moteur de débat.
package main

import (
	"strings"
	"testing"
)

// §6 : regex accord partiel bornée aux 15 premiers mots, sans « or ».
func TestV041AccordPartielBorne15Mots(t *testing.T) {
	if !dcAccordPartiel("[ACCORD] Le projet est rentable mais sous conditions.") {
		t.Fatal("« mais » dans les 15 premiers mots : accord partiel attendu")
	}
	if dcAccordPartiel("[ACCORD] Le projet est rentable or bien géré.") {
		t.Fatal("« or » retiré de la liste : pas de refus attendu")
	}
	mots := strings.Repeat("mot ", 20)
	if dcAccordPartiel("[ACCORD] " + mots + " mais la suite objection.") {
		t.Fatal("« mais » au-delà du 15e mot : pas de refus attendu")
	}
	if dcAccordPartiel("Un post quelconque mais avec objection.") {
		t.Fatal("sans marqueur [ACCORD] : jamais d'accord partiel")
	}
}

// §5 : citations exclues du Jaccard + garde len < 10 tokens.
func TestV041JaccardExclusionCitations(t *testing.T) {
	a := "La confiture de cerise est excellente \"le sucre est rare\" selon la source."
	b := "La confiture de cerise est excellente."
	if dcJaccard(dcSansCitations(a), dcSansCitations(b)) < 0.5 {
		t.Fatalf("hors citations, deux posts quasi identiques doivent être similaires : %.2f",
			dcJaccard(dcSansCitations(a), dcSansCitations(b)))
	}
	if dcSansCitations(a) != "La confiture de cerise est excellente selon la source." {
		t.Fatalf("citations non retirées : %q", dcSansCitations(a))
	}
	// Posts très courts : jamais refusés pour boucle (garde moteur).
	if len(dcTokens(dcSansCitations("Très bien, je concède."))) >= 10 {
		t.Fatal("un post très court ne doit pas atteindre 10 tokens")
	}
}

// §6 : citation retrouvée par normalisation + sous-chaîne, sans blocage.
func TestV041CitationsNonRetouvees(t *testing.T) {
	post := "Il écrit « la confiture de cerise est excellente » et « inventé de toutes pièces »."
	manq := dcCitationsNonRetouvees(post, "la confiture de cerise est excellente", "")
	if len(manq) != 1 || !strings.Contains(manq[0], "inventé") {
		t.Fatalf("un segment inventé doit manquer, pas les retrouvés : %v", manq)
	}
	if len(dcCitationsNonRetouvees(post, "La confiture de cerise est excellente !", "")) != 1 {
		t.Fatal("la normalisation (casse/ponctuation) doit retrouver la citation")
	}
}

// §6 : anti-injection à deux branches (>12 mots verbatim OU jaccard 0,85).
func TestV041AccordVerbatimDeuxBranches(t *testing.T) {
	phrase := "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november"
	rej, _, _ := dcAccordVerbatimSource("[ACCORD] "+phrase, "Intro. "+phrase+". Outro.")
	if !rej {
		t.Fatal("verbatim de plus de 12 mots : rejet attendu (branche a)")
	}
	rej2, score, _ := dcAccordVerbatimSource("[ACCORD] Le projet est rentable.",
		"le projet est rentable selon toute hypothèse de travail annuelle")
	if rej2 || score > 0.85 {
		t.Fatalf("phrase courte : pas de faux positif attendu (score %.2f)", score)
	}
	rej3, _, _ := dcAccordVerbatimSource("[ACCORD] Nous proposons une lecture économique différente du document.",
		"La confiture de cerise est excellente selon toute hypothèse de travail annuelle.")
	if rej3 {
		t.Fatal("paraphrase sans rapport : pas de rejet attendu")
	}
}

// §2.1 : <main>/<article> préféré au <body> pour l'extraction HTML.
func TestV041TexteHTMLMain(t *testing.T) {
	corps := "<html><body><nav>menu maison contact recherche</nav>" +
		"<main><p>" + strings.Repeat("Contenu principal significatif du document. ", 60) +
		"</p></main></body></html>"
	txt := dcTexteHTML([]byte(corps))
	if !strings.Contains(txt, "Contenu principal") || strings.Contains(txt, "menu") {
		t.Fatalf("<main> doit primer sur le reste du body : %q...", txt[:60])
	}
}

// v0.4.1 §2.1 : normalisation préservant les \f de pdftotext.
func TestV041NormaliserEspacesFormFeed(t *testing.T) {
	out := dcNormaliserEspaces("  Page un. \f\f  Page deux.\f  Page trois.  ")
	parts := strings.Split(out, "\f")
	if len(parts) != 3 || strings.Contains(out, "\n") || strings.Contains(out, "  ") {
		t.Fatalf("3 pages attendues sans \\n ni double espace : %q", out)
	}
	if parts[0] != "Page un." || parts[2] != "Page trois." {
		t.Fatalf("contenu normalisé incorrect : %v", parts)
	}
}

// v0.4.1 §2.1 : priorisation des pages contenant le mot-clé du thème.
func TestV041PrioriserPages(t *testing.T) {
	texte := "intro generale.\fpage cyclone details un.\fpage banale deux.\fpage cyclone details trois."
	corpus, nbThem, nbTot := dcPrioriserPages(texte, "cyclone")
	if nbThem != 2 || nbTot != 4 {
		t.Fatalf("2 pages thématiques sur 4 attendues : %d/%d", nbThem, nbTot)
	}
	if strings.Index(corpus, "cyclone details un") > strings.Index(corpus, "banale") {
		t.Fatal("les pages thématiques doivent ouvrir le corpus")
	}
	if _, n, tot := dcPrioriserPages("texte sans separateur", "x"); n != 0 || tot != 0 {
		t.Fatal("texte sans \\f : (texte, 0, 0)")
	}
}

// v0.4.1 §2.1 : mot-clé déterministe du thème.
func TestV041MotcleTheme(t *testing.T) {
	if dcMotcleTheme("Impact du cyclone sur les réseaux") != "impact" {
		t.Fatalf("premier mot significatif attendu : %q", dcMotcleTheme("Impact du cyclone sur les réseaux"))
	}
	if dcMotcleTheme("Le et la de") != "" {
		t.Fatal("thème en stopwords : pas de mot-clé")
	}
}

// §11 : remboursement des échecs techniques.
func TestV041Rembourser(t *testing.T) {
	d := &dcEtatDebat{budget: 3}
	d.dcRembourser()
	if d.budget != 2 {
		t.Fatalf("remboursement attendu : %d", d.budget)
	}
	d2 := &dcEtatDebat{budget: 0}
	d2.dcRembourser()
	if d2.budget != 0 {
		t.Fatal("budget négatif interdit")
	}
}

// §5/§6 : annotations du journal enrichi.
func TestV041JournalEnrichi(t *testing.T) {
	d := &dcEtatDebat{}
	d.dcJournaliser("p", "r", "ia1", "", "")
	d.dcAnnoter(0.81, "")
	d.dcAnnoterCitation(false)
	if d.journal[0].JaccardScore != 0.81 || d.journal[0].CitationRetrouvee != "non" {
		t.Fatalf("journal enrichi : %+v", d.journal[0])
	}
	d.dcJournaliser("p", "r", "ia1", "", "")
	d.dcAnnoterCitation(true)
	if d.journal[1].CitationRetrouvee != "oui" {
		t.Fatalf("citation retrouvée attendue : %+v", d.journal[1])
	}
}

// Mission d'évolution COORD-D (décision pilote 04/12/2026) : le débat
// convergent fonctionne sur le thème seul, documents TOUJOURS optionnels.
// Le mode [EXTRACTION] garde sa source obligatoire (C2 inchangé).

func TestCoordDDebatSansSource(t *testing.T) {
	d := dcEtatDebat{}
	if !d.dcSansSource() {
		t.Fatal("dcSansSource doit être vrai sans document annexé")
	}
	enc := d.dcSourceEncapsulee()
	if !strings.Contains(enc, "Aucun document annexé") {
		t.Fatalf("encart sans source inattendu : %q", enc)
	}
	pc := d.dcPromptC("thème test", true, "autre", "dernier")
	if !strings.Contains(pc, "un argument nouveau") {
		t.Fatal("le tour Challenger sans source doit exiger un argument nouveau")
	}
	if strings.Contains(pc, "exige une citation") {
		t.Fatal("sans source, la garde citation ne doit pas s'appliquer")
	}
	if !strings.Contains(pc, "sans 1 argument nouveau OU 1 concession explicite") {
		t.Fatal("l'interdiction de reformuler doit être adaptée sans source")
	}
}

func TestCoordDDebatAvecSourceInchange(t *testing.T) {
	d := dcEtatDebat{source: "texte de la source"}
	if d.dcSansSource() {
		t.Fatal("dcSansSource doit être faux avec une source")
	}
	pc := d.dcPromptC("thème test", true, "autre", "dernier")
	if !strings.Contains(pc, "une citation nouvelle") {
		t.Fatal("avec source, le tour Challenger exige une citation nouvelle")
	}
	if !strings.Contains(pc, "exige une citation ou concède") {
		t.Fatal("la garde DÉBAT SANS ANCRAGE SOURCE doit rester avec source")
	}
	if !strings.Contains(pc, "sans 1 nouvel extrait de la source OU 1 concession explicite") {
		t.Fatal("l'interdiction de reformuler doit rester source-ancrée avec source")
	}
}
