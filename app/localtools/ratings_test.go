package localtools

import (
	"strings"
	"testing"
)

func TestRatings(t *testing.T) {
	dir := t.TempDir()
	old := RatingsDir
	RatingsDir = func() string { return dir }
	defer func() { RatingsDir = old }()

	Rate(Rating{Prompt: "best sushi place in sydney", Answer: "Sokyo, 4.6 stars", Good: true})
	Rate(Rating{Prompt: "best sushi place in sydney", Answer: "Sushi Spot A", Good: false})
	Rate(Rating{Prompt: "best sushi place in sydney", Answer: "Sokyo, 4.6 stars", Good: true}) // same again: replaced, not doubled
	if g, b := RatingCounts(); g != 1 || b != 1 {
		t.Fatalf("counts = %d, %d", g, b)
	}
	p := RatingsPrompt("where is good sushi in sydney")
	if !strings.Contains(p, "Sokyo") || !strings.Contains(p, "Sushi Spot A") {
		t.Fatalf("prompt missing examples: %s", p)
	}
	if RatingsPrompt("tell me about volcanoes") != "" {
		t.Fatal("unrelated question got examples")
	}
	Unrate("best sushi place in sydney", "Sushi Spot A")
	if _, b := RatingCounts(); b != 0 {
		t.Fatal("unrate failed")
	}
}
