package localtools

import "testing"

func TestQuickOpenURL(t *testing.T) {
	for msg, want := range map[string]string{
		"open github.com for me": "https://github.com", "go to youtube": "https://www.youtube.com",
		"can you open https://example.com/a?b=1": "https://example.com/a?b=1", "visit the edval website": "https://my.edval.education",
		"open my notes": "", "open the door": "", "what's the capital of france": "",
	} {
		if got := QuickOpenURL(msg); got != want {
			t.Errorf("QuickOpenURL(%q) = %q, want %q", msg, got, want)
		}
	}
}
