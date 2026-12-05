package localtools

import (
	"strings"
	"testing"
)

func TestCalc(t *testing.T) {
	for msg, want := range map[string]string{"(9+9)/2": "= 9", "what's 15% of 80?": "= 12", "3^4 + 1": "= 82", "sqrt(144)": "= 12", "7 x 8": "= 56", "2.5*4": "= 10"} {
		if got := Calc(msg); !strings.Contains(got, want) {
			t.Errorf("%q → %q", msg, got)
		}
	}
	for _, msg := range []string{"hi", "year 7 at school", "what is 1/2 of a cake", "2026-11-29"} {
		_ = Calc(msg)
	}
	if Calc("hi how are you") != "" || Calc("I'm in year 7") != "" {
		t.Error("false alarm")
	}
}
