package localtools

import (
	"strings"
	"testing"
)

func TestHomePrompt(t *testing.T) {
	if !nearMeRe.MatchString("sushi near me") || nearMeRe.MatchString("sushi in Hornsby") {
		t.Fatal("near me detection")
	}
	if m := setHomeRe.FindStringSubmatch("I live in Hornsby, NSW"); m == nil || m[1] != "Hornsby" {
		t.Fatalf("set home: %v", m)
	}
	_ = strings.TrimSpace
}
