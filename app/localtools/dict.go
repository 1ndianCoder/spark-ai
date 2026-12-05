package localtools

// IsWord checks a word against the dictionary built into macOS (/usr/share/dict/words),
// for word search bonus words. Only everyday lower-case entries count (no names).

import (
	"bufio"
	"os"
	"strings"
	"sync"
)

var (
	dictOnce sync.Once
	dict     map[string]bool
)

func IsWord(w string) bool {
	dictOnce.Do(func() {
		dict = map[string]bool{}
		f, err := os.Open("/usr/share/dict/words")
		if err != nil {
			return
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			t := sc.Text()
			if len(t) >= 3 && t == strings.ToLower(t) {
				dict[t] = true
			}
		}
	})
	return dict[strings.ToLower(strings.TrimSpace(w))]
}
