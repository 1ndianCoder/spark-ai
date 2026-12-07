//go:build darwin

// Package localtools gives local models in Ollama Custom access to your files and windows.
//
// Files: reading reaches your home folder only, never app data (~/Library) or hidden files
// and folders (.ssh, .config…). Writing only ever creates NEW files in Documents/AI Files
// and never replaces anything. Nothing here moves or deletes files.
package localtools

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

const (
	readMax   = 9000
	listMax   = 80
	searchMax = 25
	writeMax  = 2 << 20
)

func home() string {
	h, _ := os.UserHomeDir()
	if r, err := filepath.EvalSymlinks(h); err == nil {
		return r
	}
	return h
}

// OutDir is where new files go.
// OutDir is Documents/Coding/AI Files when that exists (where it was moved), otherwise
// Documents/AI Files.
func OutDir() string {
	moved := filepath.Join(home(), "Documents", "Coding", "AI Files")
	if st, err := os.Stat(moved); err == nil && st.IsDir() {
		return moved
	}
	return filepath.Join(home(), "Documents", "AI Files")
}

func tilde(p string) string {
	if strings.HasPrefix(p, home()) {
		return "~" + strings.TrimPrefix(p, home())
	}
	return p
}

var userPrefix = regexp.MustCompile(`^/(Users|home)/[^/]+/`)

// allowed resolves a path the model gave and refuses anything off limits.
func allowed(given string) (string, error) {
	p := strings.TrimSpace(given)
	p = userPrefix.ReplaceAllString(p, home()+"/")
	switch {
	case p == "" || p == "~":
		p = home()
	case strings.HasPrefix(p, "~/"):
		p = filepath.Join(home(), p[2:])
	case !filepath.IsAbs(p):
		saved := filepath.Join(OutDir(), p)
		if _, err := os.Stat(filepath.Join(home(), p)); err != nil {
			if _, err := os.Stat(saved); err == nil {
				p = saved
				break
			}
		}
		p = filepath.Join(home(), p)
	}
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		// maybe it's a path inside a folder shared with the + button
		if r, _, ferr := inFolder(given, false); ferr == nil {
			if _, serr := os.Stat(r); serr == nil {
				return r, nil
			}
		}
		return "", fmt.Errorf("not found: %s", given)
	}
	// folders shared with the + button are allowed (even outside the home folder)
	if g, ok := grantFor(real); ok {
		rel, _ := filepath.Rel(g.Path, real)
		for _, part := range strings.Split(rel, string(os.PathSeparator)) {
			if strings.HasPrefix(part, ".") && part != "." {
				return "", fmt.Errorf("off limits (hidden file or folder): %s", given)
			}
		}
		return real, nil
	}
	rel, err := filepath.Rel(home(), real)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("outside your home folder: %s", given)
	}
	if rel == "Library" || strings.HasPrefix(rel, "Library/") {
		return "", fmt.Errorf("off limits (app data): %s", given)
	}
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if strings.HasPrefix(part, ".") && part != "." {
			return "", fmt.Errorf("off limits (hidden file or folder): %s", given)
		}
	}
	return real, nil
}

var skipRe = regexp.MustCompile(`(^|/)(\.[^/]*|node_modules|Library)(/|$)|/~\$|\.(tmp|crdownload|part|download)$`)

func run(ctx context.Context, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	return string(out), err
}

var stopWords = map[string]bool{"the": true, "and": true, "for": true, "my": true, "file": true, "files": true, "find": true, "with": true, "from": true, "about": true, "that": true, "this": true, "document": true}

// Search looks through file names and contents (Spotlight) in the home folder.
func Search(ctx context.Context, query string) (string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", fmt.Errorf("nothing to search for")
	}
	hits := map[string]int{}
	add := func(p string, s int) {
		if p != "" && !skipRe.MatchString(strings.TrimPrefix(p, home())) {
			hits[p] += s
		}
	}
	for _, w := range regexp.MustCompile(`[a-z0-9]+`).FindAllString(strings.ToLower(q), -1) {
		if len(w) < 3 || stopWords[w] {
			continue
		}
		out, _ := run(ctx, "mdfind", "-onlyin", home(), "-name", w)
		for _, p := range strings.Split(out, "\n") {
			add(p, 10)
		}
	}
	out, _ := run(ctx, "mdfind", "-onlyin", home(), q)
	for i, p := range strings.Split(out, "\n") {
		if i >= 15 {
			break
		}
		add(p, 3)
	}
	type hit struct {
		p string
		s int
	}
	var list []hit
	for p, s := range hits {
		list = append(list, hit{p, s})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].s > list[j].s || (list[i].s == list[j].s && list[i].p < list[j].p) })
	var lines []string
	for i, h := range list {
		if i >= searchMax {
			break
		}
		lines = append(lines, tilde(h.p))
	}
	if len(lines) == 0 {
		return "(nothing found)", nil
	}
	return strings.Join(lines, "\n"), nil
}

// List shows a folder's contents.
func List(given string) (string, error) {
	d, err := allowed(given)
	if err != nil {
		return "", err
	}
	entries, err := os.ReadDir(d)
	if err != nil {
		return "", fmt.Errorf("not a folder: %s", given)
	}
	var lines []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if len(lines) >= listMax {
			lines = append(lines, fmt.Sprintf("… and %d more", len(entries)-listMax))
			break
		}
		if e.IsDir() {
			lines = append(lines, e.Name()+"/")
		} else {
			lines = append(lines, e.Name())
		}
	}
	return fmt.Sprintf("%s:\n%s", tilde(d), strings.Join(lines, "\n")), nil
}

var textExt = regexp.MustCompile(`(?i)\.(txt|md|markdown|csv|tsv|json|xml|yaml|yml|toml|ini|cfg|log|py|js|mjs|cjs|jsx|ts|tsx|html?|css|scss|sh|bash|zsh|c|h|cpp|hpp|cs|java|kt|swift|go|rs|rb|php|lua|sql|r|m|vue|svelte|tex|srt|vtt|ics|vcf|eml)$`)
var textutilExt = regexp.MustCompile(`(?i)\.(docx?|rtf|rtfd|odt|webarchive|pages)$`)
var tagRe = regexp.MustCompile(`<[^>]+>`)
var spaceRe = regexp.MustCompile(`[ \t]+`)

// Read returns the text of a file (most document types), cut to a sensible length.
func Read(ctx context.Context, given string) (string, error) {
	p, err := allowed(given)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", err
	}
	if st.IsDir() {
		return List(given)
	}
	text, err := extract(ctx, p)
	if err != nil {
		return "", err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return fmt.Sprintf("%s has no readable text.", tilde(p)), nil
	}
	if len(text) > readMax {
		text = text[:readMax] + "\n… (the rest is cut off)"
	}
	return fmt.Sprintf("%s:\n%s", tilde(p), text), nil
}

func extract(ctx context.Context, p string) (string, error) {
	ext := strings.ToLower(filepath.Ext(p))
	switch {
	case textExt.MatchString(p):
		b, err := readLimited(p, 400_000)
		if ext == ".html" || ext == ".htm" {
			return spaceRe.ReplaceAllString(tagRe.ReplaceAllString(string(b), " "), " "), err
		}
		return string(b), err
	case ext == ".pdf":
		out, err := run(ctx, Helper(), "pdftext", p, "60000")
		if err != nil {
			return "", fmt.Errorf("couldn't read that PDF")
		}
		var r struct {
			Text  string `json:"text"`
			Error string `json:"error"`
		}
		_ = json.Unmarshal([]byte(out), &r)
		if r.Error != "" {
			return "", fmt.Errorf("%s", r.Error)
		}
		return r.Text, nil
	case textutilExt.MatchString(p):
		return run(ctx, "textutil", "-convert", "txt", "-stdout", p)
	case ext == ".pptx" || ext == ".xlsx" || ext == ".epub" || ext == ".odp" || ext == ".ods":
		return zipText(p, ext)
	case ext == ".ipynb":
		b, err := readLimited(p, 2_000_000)
		if err != nil {
			return "", err
		}
		var nb struct {
			Cells []struct {
				Source any `json:"source"`
			} `json:"cells"`
		}
		_ = json.Unmarshal(b, &nb)
		var sb strings.Builder
		for _, c := range nb.Cells {
			switch v := c.Source.(type) {
			case string:
				sb.WriteString(v + "\n\n")
			case []any:
				for _, l := range v {
					sb.WriteString(fmt.Sprint(l))
				}
				sb.WriteString("\n\n")
			}
		}
		return sb.String(), nil
	}
	return "", fmt.Errorf("can't read %s files", ext)
}

func readLimited(p string, max int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, max))
}

// text out of zipped XML documents: slides, spreadsheets, ePubs
func zipText(p, ext string) (string, error) {
	zr, err := zip.OpenReader(p)
	if err != nil {
		return "", err
	}
	defer zr.Close()
	var want *regexp.Regexp
	switch ext {
	case ".pptx":
		want = regexp.MustCompile(`^ppt/(slides|notesSlides)/\w+\d+\.xml$`)
	case ".xlsx":
		want = regexp.MustCompile(`^xl/(sharedStrings|worksheets/sheet\d+)\.xml$`)
	case ".epub":
		want = regexp.MustCompile(`\.x?html?$`)
	default:
		want = regexp.MustCompile(`^content\.xml$`)
	}
	var names []string
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		if want.MatchString(f.Name) {
			names = append(names, f.Name)
			files[f.Name] = f
		}
	}
	num := regexp.MustCompile(`\d+`)
	sort.Slice(names, func(i, j int) bool {
		a, b := num.FindString(names[i]), num.FindString(names[j])
		if len(a) != len(b) {
			return len(a) < len(b)
		}
		return names[i] < names[j]
	})
	var sb strings.Builder
	for _, n := range names {
		rc, err := files[n].Open()
		if err != nil {
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(rc, 2_000_000))
		rc.Close()
		t := regexp.MustCompile(`</(a:p|w:p|p|div|row|si|h\d|li)>`).ReplaceAllString(string(b), "\n")
		t = spaceRe.ReplaceAllString(tagRe.ReplaceAllString(t, " "), " ")
		sb.WriteString(strings.TrimSpace(t) + "\n\n")
		if sb.Len() > 200_000 {
			break
		}
	}
	return sb.String(), nil
}

var badName = regexp.MustCompile(`[\x00-\x1f\\/:*?"<>|]+`)

// Write creates a NEW file in Documents/AI Files (a taken name becomes "name 2.ext").
func Write(name, content string) (string, error) {
	if len(content) > writeMax {
		return "", fmt.Errorf("too big to save")
	}
	if err := os.MkdirAll(OutDir(), 0o755); err != nil {
		return "", err
	}
	clean := strings.Trim(badName.ReplaceAllString(filepath.Base(name), "-"), ". ")
	if clean == "" {
		clean = "untitled.txt"
	}
	ext := filepath.Ext(clean)
	base := strings.TrimSuffix(clean, ext)
	f := filepath.Join(OutDir(), clean)
	for i := 2; ; i++ {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			break
		}
		f = filepath.Join(OutDir(), fmt.Sprintf("%s %d%s", base, i, ext))
	}
	fh, err := os.OpenFile(f, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644) // never replaces a file
	if err != nil {
		return "", err
	}
	defer fh.Close()
	if _, err := fh.WriteString(content); err != nil {
		return "", err
	}
	return tilde(f), nil
}
