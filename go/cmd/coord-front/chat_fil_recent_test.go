package main

import (
	"strings"
	"testing"
)

// M-COORD-ATELIER-TRANS-01 : le fil reconstitue doit contenir les
// contributions ENTIÈRES (borne = nombre de messages, entree plafonnee
// a 2048 octets), pas une fenetre vide.
func TestChatFilRecentMessagesEntiers(t *testing.T) {
	contrib := strings.Repeat("x", 2000)
	p := &projetDemo{chatFil: []chatMsgDemo{
		{Auteur: "ia1", Texte: contrib},
		{Auteur: "ia2", Texte: "courte reponse"},
	}}
	fil := chatFilRecent(p, 24)
	if !strings.Contains(fil, "ia1: "+contrib) {
		t.Fatalf("contribution 2000 octets absente ou tronquee du fil")
	}
	if !strings.Contains(fil, "ia2: courte reponse") {
		t.Fatalf("deuxieme contribution absente du fil")
	}
}

// La borne borne bien le NOMBRE de messages (fenetre glissante).
func TestChatFilRecentBorneMessages(t *testing.T) {
	p := &projetDemo{chatFil: []chatMsgDemo{
		{Auteur: "a", Texte: "ancien"},
		{Auteur: "b", Texte: "recent"},
	}}
	fil := chatFilRecent(p, 1)
	if strings.Contains(fil, "ancien") || !strings.Contains(fil, "recent") {
		t.Fatalf("borne 1 message doit garder uniquement le plus recent : %q", fil)
	}
}
