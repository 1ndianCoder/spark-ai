package localtools

import "testing"

func TestAutoLearn(t *testing.T) {
	dir := t.TempDir()
	old := RatingsDir
	RatingsDir = func() string { return dir }
	defer func() { RatingsDir = old }()

	AutoLearn("what is 7 times 8", "**56**", "thanks", "gemma4:e2b")                     // good
	AutoLearn("best sushi in sydney", "Sushi Spot A", "no that's made up", "gemma4:e2b") // bad
	AutoLearn("play wordle", "Let's play Wordle!", "crane", "gemma4:e2b")                // game: skipped
	AutoLearn("crane", "C R A N E: 2 guesses left", "slate", "gemma4:e2b")               // game: skipped
	AutoLearn("hi", "Hey!", "ok", "gpt-oss:120b-cloud")                                  // cloud: skipped
	if g, b := RatingCounts(); g != 1 || b != 1 {
		t.Fatalf("got %d good, %d bad; want 1, 1", g, b)
	}
	if n := newSinceLastTrain(); n != 1 {
		t.Fatalf("newSinceLastTrain = %d", n)
	}
}
