// Package memory lets Ollama Custom learn about you over time.
//
//   - "Remember that …" in a chat saves it straight away; "forget that …" removes it.
//   - While the Mac is idle, a local model reads chats that changed since it last looked
//     and writes down lasting facts about you (school, teachers, hobbies, how you like
//     answers). Only things you said; never passwords, phone numbers, addresses or emails.
//   - New chats with local models start with what's relevant. Cloud models never get it.
//
// Everything is kept in ~/.ollama/memory.json, and Settings › Memory shows and edits it.
package memory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type Item struct {
	ID     string    `json:"id"`
	Text   string    `json:"text"`
	Source string    `json:"source"` // "you" (remember that…), "learned" (from a chat), "settings"
	At     time.Time `json:"at"`
}

type data struct {
	Enabled  bool           `json:"enabled"`
	Items    []Item         `json:"items"`
	Reviewed map[string]int `json:"reviewed"` // chat id → messages already read
	LastRun  time.Time      `json:"last_run"`
}

var (
	mu sync.Mutex
	d  *data
)

func file() string {
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".ollama", "memory.json")
}

func load() *data {
	if d != nil {
		return d
	}
	d = &data{Enabled: true, Reviewed: map[string]int{}}
	if b, err := os.ReadFile(file()); err == nil {
		_ = json.Unmarshal(b, d)
	}
	if d.Reviewed == nil {
		d.Reviewed = map[string]int{}
	}
	return d
}

func save() {
	b, _ := json.MarshalIndent(d, "", "  ")
	_ = os.WriteFile(file(), b, 0o600)
}

// never keep things like these
var private = regexp.MustCompile(`(?i)password|passcode|\bpin\b|\b\d{4}\s?\d{3}\s?\d{3}\b|\+61|@[a-z0-9-]+\.[a-z]|\b\d+\s+\w+\s+(street|st|road|rd|avenue|ave|drive|dr|close|place|pl|court|ct)\b|credit card|bank|\btfn\b|medicare`)

var wordRe = regexp.MustCompile(`[a-z0-9']+`)
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the a an to in of for and or is are was am i my me user user's they their he she his her it its on at with as be has have like likes that this who what which from by") {
		stop[w] = true
	}
}

// stem trims common endings so "plays", "playing" and "play" count as the same word
func stem(w string) string {
	for _, suf := range []string{"ing", "ies", "es", "ed", "s"} {
		if len(w) > len(suf)+3 && strings.HasSuffix(w, suf) {
			return strings.TrimSuffix(w, suf)
		}
	}
	return w
}

func words(t string) map[string]bool {
	out := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(t), -1) {
		if len(w) > 2 && !stop[w] && w != "says" {
			out[stem(w)] = true
		}
	}
	return out
}

func overlap(a, b map[string]bool) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	n := 0
	for w := range a {
		if b[w] {
			n++
		}
	}
	small := len(a)
	if len(b) < small {
		small = len(b)
	}
	return float64(n) / float64(small)
}

func clean(t string) string {
	t = strings.TrimSpace(strings.Trim(strings.TrimSpace(t), `"'.-•* `))
	if len(t) > 200 {
		t = t[:200]
	}
	if t != "" {
		t = strings.ToUpper(t[:1]) + t[1:]
	}
	return t
}

// Add saves a memory unless it's private or already known (a near-copy updates the old one).
func Add(text, source string) (Item, bool) {
	mu.Lock()
	defer mu.Unlock()
	load()
	t := clean(text)
	if len(t) < 4 || private.MatchString(t) {
		return Item{}, false
	}
	w := words(t)
	for i, it := range d.Items {
		if overlap(w, words(it.Text)) >= 0.8 {
			// the user's own words win over something learned
			if source == "you" || len(t) > len(it.Text) {
				d.Items[i].Text, d.Items[i].At = t, time.Now()
				if source == "you" {
					d.Items[i].Source = "you"
				}
				save()
			}
			return d.Items[i], false
		}
	}
	it := Item{ID: fmt.Sprintf("%x", time.Now().UnixNano()), Text: t, Source: source, At: time.Now()}
	d.Items = append(d.Items, it)
	if len(d.Items) > 300 { // oldest learned ones go first
		sort.SliceStable(d.Items, func(i, j int) bool { return d.Items[i].Source == "you" && d.Items[j].Source != "you" })
		d.Items = d.Items[:300]
	}
	save()
	return it, true
}

// Remove forgets one memory (by id) or, with forgetAll, everything.
func Remove(id string, forgetAll bool) {
	mu.Lock()
	defer mu.Unlock()
	load()
	if forgetAll {
		d.Items = nil
		d.Reviewed = map[string]int{}
	} else {
		for i, it := range d.Items {
			if it.ID == id {
				d.Items = append(d.Items[:i], d.Items[i+1:]...)
				break
			}
		}
	}
	save()
}

// ForgetMatching removes memories that are about the given words ("forget that I play trumpet").
func ForgetMatching(about string) []string {
	mu.Lock()
	defer mu.Unlock()
	load()
	w := words(about)
	var gone []string
	keep := d.Items[:0]
	for _, it := range d.Items {
		if overlap(w, words(it.Text)) >= 0.6 {
			gone = append(gone, it.Text)
			continue
		}
		keep = append(keep, it)
	}
	d.Items = keep
	save()
	return gone
}

func Enabled() bool {
	mu.Lock()
	defer mu.Unlock()
	return load().Enabled
}

func SetEnabled(on bool) {
	mu.Lock()
	defer mu.Unlock()
	load().Enabled = on
	save()
}

func All() []Item {
	mu.Lock()
	defer mu.Unlock()
	out := append([]Item(nil), load().Items...)
	sort.Slice(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	return out
}

// Relevant picks what to bring into a chat: everything when there's little, otherwise the
// memories that share words with the message plus the most recent ones.
func Relevant(message string, max int) []Item {
	all := All()
	if len(all) <= max {
		return all
	}
	w := words(message)
	type sc struct {
		it Item
		s  float64
	}
	var list []sc
	for i, it := range all {
		s := overlap(w, words(it.Text))
		if i < 4 {
			s += 0.3 // the newest few always have a good chance
		}
		if it.Source == "you" {
			s += 0.1
		}
		list = append(list, sc{it, s})
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].s > list[j].s })
	var out []Item
	for _, x := range list[:max] {
		out = append(out, x.it)
	}
	return out
}

// Prompt is the system note that brings memories into a chat.
func Prompt(items []Item) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("What you've learned about the user from earlier chats (use it when it helps; don't list it back unless asked):\n")
	for _, it := range items {
		fmt.Fprintf(&b, "- %s\n", it.Text)
	}
	return b.String()
}

var rememberRe = regexp.MustCompile(`(?i)^\s*(?:please\s+|can you\s+|could you\s+)?remember\s+(?:that\s+)?(.{4,200}?)[.!]?\s*$`)
var forgetRe = regexp.MustCompile(`(?i)^\s*(?:please\s+|can you\s+)?forget\s+(?:that\s+|about\s+)?(.{3,200}?)[.!]?\s*$`)

// Command handles "remember that …" and "forget that …". It returns a note for the model
// saying what happened (or "" when the message isn't one of those).
func Command(message string) string {
	if m := rememberRe.FindStringSubmatch(message); m != nil {
		if private.MatchString(m[1]) {
			return "The user asked you to remember something private (like a password, phone number or address). It was NOT saved: say so kindly and suggest a safer place for it."
		}
		it, _ := Add(firstPerson(m[1]), "you")
		if it.Text == "" {
			return ""
		}
		return fmt.Sprintf("You just saved this to memory: %q. Confirm in one short sentence.", it.Text)
	}
	if m := forgetRe.FindStringSubmatch(message); m != nil && !strings.Contains(strings.ToLower(m[1]), "it") {
		gone := ForgetMatching(m[1])
		if len(gone) == 0 {
			return "The user asked you to forget something, but nothing like it was in memory. Say so in one sentence."
		}
		return fmt.Sprintf("You just removed from memory: %s. Confirm in one short sentence.", strings.Join(gone, "; "))
	}
	return ""
}

// your own words, kept as you said them: "The user says: I play trumpet"
func firstPerson(t string) string {
	t = strings.TrimSpace(t)
	if strings.HasPrefix(strings.ToLower(t), "the user") {
		return t
	}
	return "The user says: " + t
}

var (
	noteMu   sync.Mutex
	noteFor  string
	noteText string
)

// Handle runs "remember…"/"forget…" for a new message once, and keeps the note for the
// requests that answer it.
func Handle(message string) {
	noteMu.Lock()
	defer noteMu.Unlock()
	if message == noteFor {
		return
	}
	noteFor, noteText = message, Command(message)
}

// NoteFor returns what Handle decided for this message.
func NoteFor(message string) string {
	noteMu.Lock()
	defer noteMu.Unlock()
	if message == noteFor {
		return noteText
	}
	return ""
}
