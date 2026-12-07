package ui

import "testing"

func TestCouncilWorthIt(t *testing.T) {
	for msg, want := range map[string]bool{
		"Hi": false, "hey spark!": false, "thanks": false, "ok": false, "how are you?": false, "good morning": false,
		"give me an idea for a science project": true, "how do I make my website faster": true,
	} {
		if got := councilWorthIt(msg); got != want {
			t.Errorf("councilWorthIt(%q) = %v, want %v", msg, got, want)
		}
	}
}
