package localtools

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
)

// Spark AI: "near me" means near the home area saved on this Mac (custom.json "home").
// Saying "I live in Hornsby" or "my suburb is Hornsby" updates it.
var (
	nearMeRe  = regexp.MustCompile(`(?i)\b(near|around|close to) me\b|\bnearby\b|\baround here\b|\bin my area\b`)
	setHomeRe = regexp.MustCompile(`(?i)\b(?:i live in|i'?m (?:based |located )?in|my (?:suburb|area|town|location) is)\s+([A-Za-z][A-Za-z .'-]{1,40}?)(?:[,.!?]|\s+(?:nsw|vic|qld|sa|wa|tas|act|nt)\b|$)`)
)

// HomePrompt: for "near me" messages, where the user is. Also saves a new home area if they say one.
func HomePrompt(msg string) string {
	if m := setHomeRe.FindStringSubmatch(msg); m != nil {
		SetHome(strings.TrimSpace(m[1]))
	}
	if !nearMeRe.MatchString(msg) {
		return ""
	}
	if h := LoadConfig().Home; h != "" {
		return "The user is in " + h + `. "Near me" means near ` + h + ": search there straight away (don't ask where they are)."
	}
	return ""
}

// SetHome saves the home area, keeping the other settings.
func SetHome(area string) {
	raw := map[string]any{}
	if b, err := os.ReadFile(configFile()); err == nil {
		json.Unmarshal(b, &raw)
	}
	raw["home"] = area
	if b, err := json.MarshalIndent(raw, "", "  "); err == nil {
		os.WriteFile(configFile(), b, 0o600)
	}
}
