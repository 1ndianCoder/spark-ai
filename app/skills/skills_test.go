package skills

import (
	"strings"
	"testing"
)

func TestSkillsFlow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if _, err := Create("pirate-talk", "answer like a friendly pirate when asked for pirate talk", "Say Ahoy matey."); err != nil {
		t.Fatal(err)
	}
	if _, err := Create("maths-tutor", "explain maths homework step by step with fractions and algebra", "Show every step."); err != nil {
		t.Fatal(err)
	}
	if n := len(List()); n != 2 {
		t.Fatalf("want 2 skills, got %d", n)
	}
	cases := map[string]string{
		"/pirate-talk tell me about the weather":          "pirate-talk",
		"can you help with my algebra fractions homework": "maths-tutor",
		"what's the capital of France":                    "",
	}
	for msg, want := range cases {
		got := Match(msg)
		name := ""
		if len(got) > 0 {
			name = got[0].Name
		}
		if name != want {
			t.Errorf("%q: want %q, got %q", msg, want, name)
		}
	}
	if p := Prompt(Match("/pirate-talk hi")); !strings.Contains(p, "Ahoy") {
		t.Error("prompt missing skill body")
	}
	if err := Remove("maths-tutor"); err != nil {
		t.Error(err)
	}
}
