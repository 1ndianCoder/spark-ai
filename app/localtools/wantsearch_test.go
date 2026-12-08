package localtools

import "testing"

func TestWantsSearch(t *testing.T) {
	for msg, want := range map[string]bool{
		"search for the best sushi in sydney": true, "find out when the new iphone comes out": true,
		"research volcanoes for me": true, "what's the weather tomorrow": true, "best pizza place in sydney": true,
		"hi": false, "what is 7 times 8": false, "explain photosynthesis": false, "write a poem about dogs": false,
	} {
		if got := WantsSearch(msg); got != want {
			t.Errorf("WantsSearch(%q) = %v, want %v", msg, got, want)
		}
	}
}
