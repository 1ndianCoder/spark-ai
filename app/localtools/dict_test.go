package localtools

import "testing"

func TestIsWord(t *testing.T) {
	for w, want := range map[string]bool{"cat": true, "BICE": true, "trumpet": true, "zzzq": false, "qwxz": false, "mine": true} {
		if IsWord(w) != want {
			t.Errorf("%s: want %v", w, want)
		}
	}
}
