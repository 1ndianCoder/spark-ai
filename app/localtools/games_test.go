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

func TestConnectFourBlocksAndWins(t *testing.T) {
	MoreGames("c", "play connect four")
	g := moreGames["c"].g2
	// red has three in a row at the bottom: the computer must block column 4
	g.grid[5][0], g.grid[5][1], g.grid[5][2] = 'R', 'R', 'R'
	g.grid[4][0], g.grid[4][1] = 'Y', 'Y'
	if c := g.c4AI(); c != 3 {
		t.Fatalf("didn't block, played %d", c+1)
	}
	// a full game against "always column 1" must end
	MoreGames("c", "connect 4")
	for i := 0; i < 30 && moreGames["c"] != nil; i++ {
		col := 1 + i%7
		MoreGames("c", strconv.Itoa(col))
	}
	if moreGames["c"] != nil {
		t.Fatal("game never ended")
	}
}

func TestMathsCodeRiddle(t *testing.T) {
	if out := MoreGames("m", "play maths quiz"); !strings.Contains(out, "Maths quiz") {
		t.Fatal("maths quiz started trivia:", out)
	}
	for i := 0; i < 10; i++ {
		MoreGames("m", strconv.Itoa(moreGames["m"].g2.ans))
	}
	if moreGames["m"] != nil {
		t.Fatal("quiz didn't end")
	}

	MoreGames("k", "code breaker")
	c := moreGames["k"].g2.code
	if out := MoreGames("k", "1111"); !strings.Contains(out, "Right spot") {
		t.Fatal(out)
	}
	if out := MoreGames("k", strconv.Itoa(c[0]*1000+c[1]*100+c[2]*10+c[3])); !strings.Contains(out, "cracked") {
		t.Fatal(out)
	}

	MoreGames("q", "tell me a riddle")
	r := riddles[moreGames["q"].g2.riddle]
	if out := MoreGames("q", "hint"); !strings.Contains(out, "Hint") {
		t.Fatal(out)
	}
	if out := MoreGames("q", "is it "+r.answers[0]); !strings.Contains(out, "Correct") {
		t.Fatal(out)
	}
}
