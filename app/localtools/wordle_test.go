package localtools

import (
	"strings"
	"testing"
)

func TestWordle(t *testing.T) {
	if s := scoreGuess("speed", "abide"); s != "bbyby" {
		t.Errorf("speed/abide %s", s)
	}
	if s := scoreGuess("audio", "audio"); s != "ggggg" {
		t.Error(s)
	}
	for _, w := range wordleWords {
		if len(w) != 5 {
			t.Fatal(w)
		}
	}
	if Wordle("c1", "lets play wordle") == "" {
		t.Fatal("no start")
	}
	ans := wordleGames["c1"].answer
	n := Wordle("c1", "crane")
	if !strings.Contains(n, "```wordle\nCRANE ") || !strings.Contains(n, "- C:") || !strings.Contains(n, "1 of 6") {
		t.Error(n)
	}
	if !strings.Contains(Wordle("c1", ans), "You got it") {
		t.Error("no win")
	}
	if Wordle("c1", "hello") != "" {
		t.Error("game should be over")
	}
}
