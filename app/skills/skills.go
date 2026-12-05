// Package skills adds SKILL.md skills to the Ollama app (Ollama Custom).
//
// A skill is a folder with a SKILL.md, the same format LM Studio, Bionic and Claude use:
//
//	~/.ollama/skills/my-skill/SKILL.md
//	---
//	name: my-skill
//	description: when and what it's for
//	---
//	<instructions>
//
// When a message matches a skill (its name, "/name" or "@name", or enough words from its
// description), the skill's instructions are added to that request as a system message.
// Skills are text only: nothing in a skill folder is ever run.
package skills

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	maxFile = 2 << 20  // per file inside a skill
	maxZip  = 80 << 20 // a downloaded pack
	maxBody = 8000     // characters of instructions sent to the model per skill
)

type Skill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Files       []string `json:"files"`
	Always      bool     `json:"always"` // used in every chat, not only when it matches
	Short       string   `json:"-"`      // ALWAYS.md: a compact version for always-on use
	viaAlways   bool
	Body        string `json:"-"`
}

// Dir is where skills live: ~/.ollama/skills
func Dir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".ollama", "skills")
}

var front = regexp.MustCompile(`(?s)^\x{FEFF}?---\s*\n(.*?)\n---\s*\n?(.*)$`)

func parse(text, fallback string) (name, desc, body string) {
	name = fallback
	body = strings.TrimSpace(text)
	if m := front.FindStringSubmatch(text); m != nil {
		body = strings.TrimSpace(m[2])
		lines := strings.Split(m[1], "\n")
		for i := 0; i < len(lines); i++ {
			line := lines[i]
			if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
				continue
			}
			k, v, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			v = strings.Trim(strings.TrimSpace(v), `"'`)
			// "key: |" or "key: >": the value is the indented lines below
			if v == "|" || v == ">" || v == "|-" || v == ">-" {
				var parts []string
				for i+1 < len(lines) && (strings.HasPrefix(lines[i+1], " ") || strings.HasPrefix(lines[i+1], "\t") || strings.TrimSpace(lines[i+1]) == "") {
					i++
					if t := strings.TrimSpace(lines[i]); t != "" {
						parts = append(parts, t)
					}
				}
				v = strings.Join(parts, " ")
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "name":
				if v != "" {
					name = v
				}
			case "description":
				desc = v
			}
		}
	}
	if desc == "" {
		for _, l := range strings.Split(body, "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
				desc = l
				break
			}
		}
	}
	return
}

func skillFile(dir string) string {
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), "SKILL.md") {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// alwaysFile keeps the ids of skills that are used in every chat.
func alwaysFile() string { return filepath.Join(Dir(), ".always.json") }

func alwaysSet() map[string]bool {
	out := map[string]bool{}
	raw, err := os.ReadFile(alwaysFile())
	if err != nil {
		return out
	}
	var ids []string
	if json.Unmarshal(raw, &ids) == nil {
		for _, id := range ids {
			out[id] = true
		}
	}
	return out
}

// SetAlways turns "use in every chat" on or off for a skill.
func SetAlways(id string, on bool) error {
	id = filepath.Base(id)
	if skillFile(filepath.Join(Dir(), id)) == "" {
		return fmt.Errorf("no skill called %s", id)
	}
	set := alwaysSet()
	if on {
		set[id] = true
	} else {
		delete(set, id)
	}
	ids := make([]string, 0, len(set))
	for k := range set {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	raw, _ := json.Marshal(ids)
	return os.WriteFile(alwaysFile(), raw, 0o644)
}

// List returns every installed skill.
func List() []Skill {
	var out []Skill
	always := alwaysSet()
	entries, _ := os.ReadDir(Dir())
	for _, e := range entries {
		if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		d := filepath.Join(Dir(), e.Name())
		f := skillFile(d)
		if f == "" {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		name, desc, body := parse(string(raw), e.Name())
		s := Skill{ID: e.Name(), Name: name, Description: desc, Body: body, Always: always[e.Name()]}
		if short, err := os.ReadFile(filepath.Join(d, "ALWAYS.md")); err == nil {
			s.Short = strings.TrimSpace(string(short))
		}
		files, _ := os.ReadDir(d)
		for _, x := range files {
			if !strings.EqualFold(x.Name(), "SKILL.md") && !strings.HasPrefix(x.Name(), ".") {
				s.Files = append(s.Files, x.Name())
			}
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

var wordRe = regexp.MustCompile(`[a-z0-9]+`)
var stop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("the a an to in on of for and or my me it is this that please can you could would be with from what how when use using skill skills when your about make into does help want need are was were has have had any all some get got just like also than then them they their there here who why which while will not but its into onto out over under very really thing things way ways good best new one two more most other others used uses user users etc") {
		stop[w] = true
	}
}

func words(t string) map[string]bool {
	out := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(t), -1) {
		if len(w) > 2 && !stop[w] {
			out[w] = true
		}
	}
	return out
}

// Match picks the skills (at most 2) that fit a message.
//
// A skill is picked when it's asked for by name ("/humanizer", "@humanizer", "the
// humanizer skill"), or when the message shares specific words with the skill: each
// shared word counts more the rarer it is across all skills (so "changelog" beats
// "write"), and words from the skill's name count double. Weak overlaps never trigger.
func Match(message string) []Skill {
	all := List()
	if len(all) == 0 || strings.TrimSpace(message) == "" {
		return nil
	}
	low := strings.ToLower(message)
	// asking what skills there are gets the list (Index), not a skill
	if regexp.MustCompile(`\b(what|which|list|show)\b[^?.!]{0,30}\bskills\b`).MatchString(low) {
		var out []Skill
		for _, s := range all {
			if s.Always {
				out = append(out, s)
			}
		}
		return out
	}
	type scored struct {
		s     Skill
		score float64
	}
	var hits []scored
	// how many skills use each word
	df := map[string]int{}
	sw := make([]map[string]bool, len(all))
	nw := make([]map[string]bool, len(all))
	for i, s := range all {
		sw[i] = words(s.Name + " " + s.Description)
		nw[i] = words(strings.NewReplacer("-", " ", "_", " ").Replace(s.Name))
		for w := range sw[i] {
			df[w]++
		}
	}
	msg := words(message)
	for i, s := range all {
		id := strings.ToLower(s.ID)
		name := strings.ToLower(s.Name)
		if strings.Contains(low, "/"+id) || strings.Contains(low, "@"+id) || strings.Contains(low, "/"+name) || strings.Contains(low, "@"+name) ||
			(len(name) > 3 && strings.Contains(low, name+" skill")) {
			hits = append(hits, scored{s, 1000})
			continue
		}
		score, shared := 0.0, 0
		for w := range msg {
			if !sw[i][w] {
				continue
			}
			shared++
			idf := math.Log(float64(len(all)+1)/float64(df[w])) + 1
			if nw[i][w] {
				idf *= 2
			}
			score += idf
		}
		// two specific shared words, or one very specific word from the skill's name
		// with only a few skills installed no word looks rare, so the bar comes down
		top := math.Log(float64(len(all)+1)) + 1
		need2, need1 := math.Min(6.5, 2.7*top), math.Min(8, 1.9*top)
		if (shared >= 2 && score >= need2) || (shared == 1 && score >= need1) {
			hits = append(hits, scored{s, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	var out []Skill
	seen := map[string]bool{}
	for i, h := range hits {
		// a second skill only if it's nearly as good a fit as the first
		if i >= 2 || (i == 1 && h.score < hits[0].score*0.75) {
			break
		}
		out = append(out, h.s)
		seen[h.s.ID] = true
	}
	// skills switched to "always use" come along every time
	for _, s := range all {
		if s.Always && !seen[s.ID] {
			s.viaAlways = true
			out = append(out, s)
		}
	}
	return out
}

// Prompt is the system message that hands matched skills to the model.
func Prompt(matched []Skill) string {
	if len(matched) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("You have these skills for this request. A skill is a set of instructions for you to follow while you write your answer: it is NOT a tool or function, so never try to call it. Follow their instructions where they apply and answer the user directly.\n")
	for _, s := range matched {
		body := s.Body
		// always-on skills ride along with every message, so they use the short version
		if s.viaAlways {
			if s.Short != "" {
				body = s.Short
			} else if len(body) > 2500 {
				body = body[:2500] + "\n…"
			}
		}
		if len(body) > maxBody {
			body = body[:maxBody] + "\n…(cut short)"
		}
		fmt.Fprintf(&b, "\n=== Skill: %s ===\n%s\n", s.Name, body)
	}
	return b.String()
}

// Index is a short list of skills, used when someone asks what skills there are.
func Index() string {
	all := List()
	if len(all) == 0 {
		return "No skills are installed yet. Skills go in ~/.ollama/skills (Settings › Skills)."
	}
	var b strings.Builder
	b.WriteString("Installed skills (the user can call one with /name):\n")
	for _, s := range all {
		fmt.Fprintf(&b, "- %s: %s\n", s.Name, s.Description)
	}
	return b.String()
}

var cleanRe = regexp.MustCompile(`[^a-z0-9]+`)

func cleanID(n string) string {
	id := strings.Trim(cleanRe.ReplaceAllString(strings.ToLower(n), "-"), "-")
	if len(id) > 60 {
		id = id[:60]
	}
	if id == "" {
		id = "skill"
	}
	return id
}

func freeID(n string) string {
	id := cleanID(n)
	for i := 2; ; i++ {
		if _, err := os.Stat(filepath.Join(Dir(), id)); os.IsNotExist(err) {
			return id
		}
		id = fmt.Sprintf("%s-%d", cleanID(n), i)
	}
}

// Create writes a new skill (never over an existing one).
func Create(name, desc, body string) (string, error) {
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" {
		name = "my skill"
	}
	id := freeID(name)
	if err := os.Mkdir(filepath.Join(Dir(), id), 0o755); err != nil {
		return "", err
	}
	text := fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\n%s\n", strings.TrimSpace(name), strings.ReplaceAll(strings.TrimSpace(desc), "\n", " "), strings.TrimSpace(body))
	return id, os.WriteFile(filepath.Join(Dir(), id, "SKILL.md"), []byte(text), 0o644)
}

// Remove moves a skill folder to the Bin (macOS), so it can be put back.
func Remove(id string) error {
	id = filepath.Base(id)
	d := filepath.Join(Dir(), id)
	if skillFile(d) == "" {
		return fmt.Errorf("no skill called %s", id)
	}
	home, _ := os.UserHomeDir()
	trash := filepath.Join(home, ".Trash", fmt.Sprintf("%s skill %s", id, time.Now().Format("150405")))
	_ = os.MkdirAll(filepath.Dir(trash), 0o700)
	return os.Rename(d, trash)
}

var ghRe = regexp.MustCompile(`^https://github\.com/([\w.-]+)/([\w.-]+?)(?:\.git)?(?:/tree/([^/]+)((?:/[^/]+)*))?/?$`)
var skip = regexp.MustCompile(`(^|/)(\.git|node_modules|__pycache__|\.DS_Store)(/|$)`)

// InstallURL adds every skill found in a public GitHub repository (or one folder of it).
func InstallURL(url string) ([]string, error) { return InstallURLSkip(url, nil) }

// InstallURLSkip is InstallURL, leaving out skill folders whose path matches skipDirs.
func InstallURLSkip(url string, skipDirs *regexp.Regexp) ([]string, error) {
	m := ghRe.FindStringSubmatch(strings.TrimSpace(url))
	if m == nil {
		return nil, fmt.Errorf("use a GitHub link like https://github.com/owner/repo")
	}
	ref := "HEAD"
	if m[3] != "" {
		ref = "refs/heads/" + m[3]
	}
	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Get(fmt.Sprintf("https://codeload.github.com/%s/%s/zip/%s", m[1], m[2], ref))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub said %d: check the link is a public repository", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxZip+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxZip {
		return nil, fmt.Errorf("that repository is too big for a skill pack")
	}
	return installZip(data, strings.TrimPrefix(m[4], "/"), skipDirs)
}

// installZip finds every folder with a SKILL.md (under sub, if given) and copies it in.
func installZip(data []byte, sub string, skipDirs *regexp.Regexp) ([]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	// paths without the top "repo-branch/" folder
	files := map[string]*zip.File{}
	var dirs []string
	for _, f := range zr.File {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) < 2 || parts[1] == "" || f.FileInfo().IsDir() || skip.MatchString(parts[1]) {
			continue
		}
		rel := parts[1]
		if sub != "" {
			if !strings.HasPrefix(rel, sub+"/") {
				continue
			}
			rel = strings.TrimPrefix(rel, sub+"/")
		}
		if strings.Contains(rel, "..") {
			continue
		}
		files[rel] = f
		if strings.EqualFold(filepath.Base(rel), "SKILL.md") && (skipDirs == nil || !skipDirs.MatchString(rel)) {
			dirs = append(dirs, filepath.Dir(rel))
		}
	}
	if len(dirs) == 0 {
		return nil, fmt.Errorf("no SKILL.md found there, so it isn't a skill pack")
	}
	if err := os.MkdirAll(Dir(), 0o755); err != nil {
		return nil, err
	}
	var added []string
	for _, d := range dirs {
		if len(added) >= 100 {
			break
		}
		prefix := ""
		if d != "." {
			prefix = d + "/"
		}
		f := files[prefix+"SKILL.md"]
		if f == nil {
			for k, v := range files {
				if strings.EqualFold(k, prefix+"SKILL.md") {
					f = v
				}
			}
		}
		raw, _ := readZip(f)
		fallback := filepath.Base(d)
		if d == "." {
			fallback = "skill"
		}
		name, _, _ := parse(string(raw), fallback)
		id := freeID(name)
		target := filepath.Join(Dir(), id)
		for rel, zf := range files {
			if !strings.HasPrefix(rel, prefix) {
				continue
			}
			inner := strings.TrimPrefix(rel, prefix)
			// a nested skill gets its own folder, not a copy inside this one
			if strings.Contains(inner, "/") {
				nested := false
				for _, other := range dirs {
					if other != d && strings.HasPrefix(rel, other+"/") && len(other) > len(d) {
						nested = true
					}
				}
				if nested {
					continue
				}
			}
			b, err := readZip(zf)
			if err != nil || len(b) > maxFile {
				continue
			}
			p := filepath.Join(target, filepath.FromSlash(inner))
			if !strings.HasPrefix(p, target+string(os.PathSeparator)) {
				continue
			}
			_ = os.MkdirAll(filepath.Dir(p), 0o755)
			_ = os.WriteFile(p, b, 0o644)
		}
		added = append(added, name)
	}
	return added, nil
}

func readZip(f *zip.File) ([]byte, error) {
	if f == nil {
		return nil, fmt.Errorf("missing")
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, maxFile+1))
}

var slashRe = regexp.MustCompile(`(^|\s)[/@]([\w-]+)`)

// StripCommands takes "/skill-name" out of a message before the model sees it (the skill's
// instructions are attached separately), so small models don't treat it as a tool to call.
// Only names of installed skills are removed.
func StripCommands(message string) string {
	ids := map[string]bool{}
	for _, s := range List() {
		ids[strings.ToLower(s.ID)] = true
		ids[strings.ToLower(s.Name)] = true
	}
	out := slashRe.ReplaceAllStringFunc(message, func(m string) string {
		sub := slashRe.FindStringSubmatch(m)
		if ids[strings.ToLower(sub[2])] {
			return sub[1]
		}
		return m
	})
	if t := strings.TrimSpace(out); t != "" {
		return t
	}
	return message
}

// HasCommand is true when the message picks a skill with "/name" (or "@name").
func HasCommand(message string) bool { return StripCommands(message) != strings.TrimSpace(message) }
