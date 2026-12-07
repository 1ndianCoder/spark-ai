package localtools

// Spark AI: learning from thumbs up / thumbs down. Rated answers are saved on this Mac only
// (~/.ollama/spark-training/ratings.jsonl). Liked answers are shown to the model as examples
// for similar questions, and they are the training data for train.sh (a real LoRA fine-tune).

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

type Rating struct {
	Prompt string    `json:"prompt"`
	Answer string    `json:"answer"`
	Good   bool      `json:"good"`
	Model  string    `json:"model,omitempty"`
	Time   time.Time `json:"time"`
}

var ratingsMu sync.Mutex

// RatingsDir can be changed by tests
var RatingsDir = func() string { return filepath.Join(home(), ".ollama", "spark-training") }

func ratingsFile() string { return filepath.Join(RatingsDir(), "ratings.jsonl") }

// Rate saves (or replaces) the rating for this prompt and answer.
func Rate(r Rating) error {
	r.Prompt, r.Answer = strings.TrimSpace(r.Prompt), strings.TrimSpace(r.Answer)
	if r.Prompt == "" || r.Answer == "" {
		return nil
	}
	if len(r.Answer) > 20000 {
		r.Answer = r.Answer[:20000]
	}
	r.Time = time.Now()
	ratingsMu.Lock()
	defer ratingsMu.Unlock()
	all := loadRatings()
	kept := all[:0]
	for _, x := range all {
		if !(x.Prompt == r.Prompt && x.Answer == r.Answer) {
			kept = append(kept, x)
		}
	}
	kept = append(kept, r)
	if err := os.MkdirAll(RatingsDir(), 0o700); err != nil {
		return err
	}
	tmp := ratingsFile() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, x := range kept {
		enc.Encode(x)
	}
	f.Close()
	return os.Rename(tmp, ratingsFile())
}

// Unrate removes a rating (the user clicked the same thumb again).
func Unrate(prompt, answer string) error {
	prompt, answer = strings.TrimSpace(prompt), strings.TrimSpace(answer)
	ratingsMu.Lock()
	defer ratingsMu.Unlock()
	all := loadRatings()
	kept := all[:0]
	for _, x := range all {
		if !(x.Prompt == prompt && x.Answer == answer) {
			kept = append(kept, x)
		}
	}
	if len(kept) == len(all) {
		return nil
	}
	f, err := os.OpenFile(ratingsFile(), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	for _, x := range kept {
		enc.Encode(x)
	}
	return nil
}

func loadRatings() []Rating {
	f, err := os.Open(ratingsFile())
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []Rating
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<22)
	for sc.Scan() {
		var r Rating
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			out = append(out, r)
		}
	}
	return out
}

// RatingCounts: how many liked and disliked answers are saved.
func RatingCounts() (good, bad int) {
	ratingsMu.Lock()
	defer ratingsMu.Unlock()
	for _, r := range loadRatings() {
		if r.Good {
			good++
		} else {
			bad++
		}
	}
	return
}

var stop = map[string]bool{"the": true, "a": true, "an": true, "and": true, "or": true, "to": true, "of": true, "in": true, "on": true, "for": true, "is": true, "it": true, "i": true, "me": true, "my": true, "you": true, "what": true, "how": true, "can": true, "do": true, "please": true, "with": true, "this": true, "that": true, "be": true, "are": true, "want": true}

func words(s string) map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if len(w) > 2 && !stop[w] {
			m[w] = true
		}
	}
	return m
}

// RatingsPrompt: liked answers to similar questions (as style examples), and disliked
// ones to avoid. Empty when nothing similar has been rated.
func RatingsPrompt(question string) string {
	q := words(question)
	if len(q) == 0 {
		return ""
	}
	ratingsMu.Lock()
	all := loadRatings()
	ratingsMu.Unlock()
	type hit struct {
		r     Rating
		score float64
	}
	var good, bad []hit
	for _, r := range all {
		p := words(r.Prompt)
		n := 0
		for w := range q {
			if p[w] {
				n++
			}
		}
		if n == 0 {
			continue
		}
		score := float64(n) / float64(len(q)+len(p)-n) // overlap of the two questions
		if score < 0.25 {
			continue
		}
		if r.Good {
			good = append(good, hit{r, score})
		} else {
			bad = append(bad, hit{r, score})
		}
	}
	sort.Slice(good, func(i, j int) bool { return good[i].score > good[j].score })
	sort.Slice(bad, func(i, j int) bool { return bad[i].score > bad[j].score })
	cut := func(s string, n int) string {
		if len(s) > n {
			return s[:n] + "…"
		}
		return s
	}
	var b strings.Builder
	for i, h := range good {
		if i == 2 {
			break
		}
		if i == 0 {
			b.WriteString("The user liked these earlier answers to similar questions. Match their style and quality (don't copy facts that may be out of date):\n")
		}
		b.WriteString("\nQuestion: " + cut(h.r.Prompt, 300) + "\nLiked answer: " + cut(h.r.Answer, 1500) + "\n")
	}
	for i, h := range bad {
		if i == 1 {
			break
		}
		b.WriteString("\nThe user disliked this answer to a similar question, so do better than it:\nQuestion: " + cut(h.r.Prompt, 300) + "\nDisliked answer: " + cut(h.r.Answer, 600) + "\n")
	}
	return b.String()
}
