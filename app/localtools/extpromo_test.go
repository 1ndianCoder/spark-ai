package localtools

import (
	"strings"
	"testing"
	"time"
)

func TestExtensionPromo(t *testing.T) {
	browserSeen = time.Time{}
	lastPromo = time.Time{}
	if p := ExtensionPromo("what is 2+2"); p != "" {
		t.Fatal("promoted for a maths question")
	}
	if p := ExtensionPromo("open youtube"); !strings.Contains(p, "```sparkext") {
		t.Fatal("no promo for a browser request")
	}
	if p := ExtensionPromo("open github"); p != "" {
		t.Fatal("promoted twice in a row")
	}
	lastPromo = time.Time{}
	browserSeen = time.Now()
	if p := ExtensionPromo("open youtube"); p != "" {
		t.Fatal("promoted while connected")
	}
}
