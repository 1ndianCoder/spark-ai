package memory

import (
	"strings"
	"testing"
)

func TestRememberForget(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	d = nil
	for _, c := range []struct{ msg, want string }{
		{"remember that Ms Barrios is my tutor and geography teacher", "saved"},
		{"remember that I play trumpet", "saved"},
		{"remember my password is hunter2", "NOT saved"},
		{"remember my phone number is 0412 345 678", "NOT saved"},
		{"what's the capital of France", ""},
	} {
		got := Command(c.msg)
		if (c.want == "" && got != "") || (c.want != "" && !strings.Contains(got, c.want)) {
			t.Errorf("%q → %q", c.msg, got)
		}
	}
	// a near-copy doesn't add a second memory
	Add("The user plays the trumpet", "learned")
	if n := len(All()); n != 2 {
		t.Errorf("want 2 memories, got %d: %v", n, All())
	}
	if p := Prompt(Relevant("trumpet practice", 12)); !strings.Contains(p, "trumpet") || !strings.Contains(p, "Barrios") {
		t.Errorf("prompt: %s", p)
	}
	if got := Command("forget that I play trumpet"); !strings.Contains(got, "removed") {
		t.Errorf("forget: %s", got)
	}
	if n := len(All()); n != 1 {
		t.Errorf("after forget want 1, got %d", n)
	}
	t.Log(All()[0].Text)
}
