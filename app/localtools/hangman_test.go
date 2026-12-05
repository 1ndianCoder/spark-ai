package localtools

import (
	"strings"
	"testing"
)

func TestHangman(t *testing.T) {
	if !strings.Contains(Hangman("h1", "play hangman"), "secret word") {
		t.Fatal("no start")
	}
	g := hangmanGames["h1"]
	g.answer = "apple"
	if r := Hangman("h1", "p"); !strings.Contains(r, "Yes") || !strings.Contains(r, "_ P P _ _") {
		t.Error(r)
	}
	if r := Hangman("h1", "z"); !strings.Contains(r, "No **Z**") || !strings.Contains(r, "left: **5**") {
		t.Error(r)
	}
	if r := Hangman("h1", "p"); !strings.Contains(r, "already") {
		t.Error(r)
	}
	if r := Hangman("h1", "hello"); !strings.Contains(r, "not **HELLO**") {
		t.Error(r)
	}
	if r := Hangman("h1", "apple"); !strings.Contains(r, "You got it") {
		t.Error(r)
	}
	if Hangman("h1", "q") != "" {
		t.Error("over")
	}
	if Hangman("h2", "what is a noun") != "" {
		t.Error("no game: leave to model")
	}
}
