package localtools

import (
	"fmt"
	"strings"
	"testing"
)

func found(g *wsGame, w string) bool {
	n := len(g.grid)
	for r := 0; r < n; r++ {
		for c := 0; c < n; c++ {
			for _, d := range wsDirs {
				ok := true
				for i := 0; i < len(w); i++ {
					rr, cc := r+d[0]*i, c+d[1]*i
					if rr < 0 || rr >= n || cc < 0 || cc >= n || g.grid[rr][cc] != w[i] {
						ok = false
						break
					}
				}
				if ok {
					return true
				}
			}
		}
	}
	return false
}
func TestWordSearch(t *testing.T) {
	r := WordSearch("w1", "make me a word search about animals")
	if !strings.Contains(r, "animals") || !strings.Contains(r, "```wordsearch") {
		t.Fatal(r)
	}
	for _, p := range wsGames["w1"].placed {
		if !found(wsGames["w1"], p.word) {
			t.Error("missing ", p.word)
		}
	}
	r = WordSearch("w2", "word search with trumpet, coco, minecraft and wordle")
	if !strings.Contains(r, "TRUMPET") || !strings.Contains(r, "MINECRAFT") || !strings.Contains(r, "COCO") {
		t.Error(r)
	}
	for _, w := range []string{"trumpet", "coco", "minecraft", "wordle"} {
		if !found(wsGames["w2"], w) {
			t.Error("missing ", w)
		}
	}
	if a := WordSearch("w2", "show answers"); !strings.Contains(a, "row") {
		t.Error(a)
	}
	if WordSearch("w3", "what's a noun") != "" {
		t.Error("not a word search")
	}
	fmt.Println(r[:400])
}
