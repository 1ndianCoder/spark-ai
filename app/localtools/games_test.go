package localtools

import (
	"strconv"
	"strings"
	"testing"
)

func TestTicTacToeNeverLoses(t *testing.T) {
	// play every first move; the computer must never lose
	for first := 1; first <= 9; first++ {
		id := "ttt"
		MoreGames(id, "play tic tac toe")
		out := MoreGames(id, string(rune('0'+first)))
		for i := 0; i < 5 && moreGames[id] != nil; i++ {
			for sq := 1; sq <= 9; sq++ {
				if moreGames[id].board[sq-1] == '.' {
					out = MoreGames(id, string(rune('0'+sq)))
					break
				}
			}
		}
		if strings.Contains(out, "You win") {
			t.Fatalf("computer lost:\n%s", out)
		}
	}
}

func TestNumberGame(t *testing.T) {
	MoreGames("n", "let's guess the number")
	g := moreGames["n"]
	if out := MoreGames("n", "0"); !strings.Contains(out, "higher") {
		t.Fatal(out)
	}
	if out := MoreGames("n", strconv.Itoa(g.secret)); !strings.Contains(out, "Yes!") {
		t.Fatal(out)
	}
}

func TestScrambleAndTrivia(t *testing.T) {
	MoreGames("s", "word scramble")
	w := moreGames["s"].word
	if out := MoreGames("s", w); !strings.Contains(out, "Correct") {
		t.Fatal(out)
	}
	MoreGames("q", "play trivia")
	g := moreGames["q"]
	ans := string(rune('a' + triviaBank[g.order[0]].answer))
	if out := MoreGames("q", ans); !strings.Contains(out, "Correct") {
		t.Fatal(out)
	}
	// a trivia answer must not be taken as a Hangman letter
	if Hangman("q", "b") != "" {
		t.Fatal("hangman answered during trivia")
	}
}

func TestRPS(t *testing.T) {
	MoreGames("r", "rock paper scissors")
	for i := 0; i < 20 && moreGames["r"] != nil; i++ {
		if out := MoreGames("r", "rock"); !strings.Contains(out, "Score") {
			t.Fatal(out)
		}
	}
	if moreGames["r"] != nil {
		t.Fatal("match never ended")
	}
}
