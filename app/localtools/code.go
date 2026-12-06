//go:build darwin

package localtools

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Code tools. Ollama's chat has no approval cards, so instead of asking first:
//   - run_code runs inside a macOS sandbox: no internet, and it can only write inside
//     Documents/AI Files/Code (plus temporary files). It stops after 30 seconds.
//   - edit_file copies the old version to Documents/AI Files/Backups before changing it,
//     and only changes code and text files in the home folder (same limits as reading).
//   - make_zip always makes a NEW zip in AI Files, with a README of instructions inside.

const runTimeout = 30 * time.Second
const outMax = 8000

func codeDir() string   { return filepath.Join(OutDir(), "Code") }
func backupDir() string { return filepath.Join(OutDir(), "Backups") }
func stamp() string     { return time.Now().Format("2006-01-02 15-04-05") }

func fresh(dir, name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	f := filepath.Join(dir, name)
	for i := 2; ; i++ {
		if _, err := os.Stat(f); os.IsNotExist(err) {
			return f
		}
		f = filepath.Join(dir, fmt.Sprintf("%s %d%s", base, i, ext))
	}
}

// the sandbox rules: everything as normal, except no network and writing only in the
// code folder and temp folders
func sandboxProfile(dir string) string {
	return fmt.Sprintf(`(version 1)
(allow default)
(deny network*)
(allow network* (remote unix-socket))
(deny file-write*)
(allow file-write* (subpath %q) (subpath "/private/tmp") (subpath "/private/var/folders") (literal "/dev/null") (literal "/dev/stdout") (literal "/dev/stderr") (literal "/dev/tty"))
(deny file-read* (subpath %q) (subpath %q) (subpath %q))`, dir,
		filepath.Join(home(), "Library", "Keychains"), filepath.Join(home(), ".ssh"), filepath.Join(home(), "Library", "Cookies"))
}

// RunCode saves the snippet in AI Files/Code and runs it in the sandbox.
func RunCode(ctx context.Context, lang, code string) (string, error) {
	var ext string
	var cmd []string
	switch l := strings.ToLower(lang); {
	case strings.HasPrefix(l, "py"):
		ext, cmd = ".py", []string{"python3"}
	case strings.HasPrefix(l, "js") || strings.HasPrefix(l, "javascript") || strings.HasPrefix(l, "node"):
		ext = ".js"
		node, err := exec.LookPath("node")
		if err != nil {
			for _, p := range []string{"/opt/homebrew/bin/node", "/usr/local/bin/node"} {
				if _, e := os.Stat(p); e == nil {
					node = p
				}
			}
		}
		if node == "" {
			return "", fmt.Errorf("JavaScript needs Node.js, which isn't installed")
		}
		cmd = []string{node}
	case strings.HasPrefix(l, "sh") || strings.HasPrefix(l, "bash") || strings.HasPrefix(l, "zsh") || l == "shell":
		ext, cmd = ".sh", []string{"/bin/bash"}
	default:
		return "", fmt.Errorf("can't run %q: use python, javascript or shell", lang)
	}
	if err := os.MkdirAll(codeDir(), 0o755); err != nil {
		return "", err
	}
	file := fresh(codeDir(), "run "+stamp()+ext)
	if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
		return "", err
	}
	real, _ := filepath.EvalSymlinks(codeDir())
	ctx, cancel := context.WithTimeout(ctx, runTimeout)
	defer cancel()
	args := append([]string{"-p", sandboxProfile(real)}, append(cmd, file)...)
	c := exec.CommandContext(ctx, "/usr/bin/sandbox-exec", args...)
	c.Dir = real
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	err := c.Run()
	text := out.String()
	if len(text) > outMax {
		text = text[:outMax] + "\n… (output cut short)"
	}
	exit := 0
	if ctx.Err() == context.DeadlineExceeded {
		text += fmt.Sprintf("\n(stopped after %d seconds)", int(runTimeout.Seconds()))
		exit = -1
	} else if ee, ok := err.(*exec.ExitError); ok {
		exit = ee.ExitCode()
	} else if err != nil {
		return "", err
	}
	if strings.TrimSpace(text) == "" {
		text = "(no output)"
	}
	return fmt.Sprintf("Ran %s (saved as %s, exit code %d). Output:\n%s", lang, tilde(file), exit, strings.TrimSpace(text)), nil
}

var editable = regexp.MustCompile(`(?i)\.(py|js|mjs|cjs|jsx|ts|tsx|html?|css|scss|json|md|txt|csv|sh|bash|zsh|c|h|cpp|hpp|cs|java|kt|swift|go|rs|rb|php|lua|sql|xml|ya?ml|toml|ini|cfg|r|vue|svelte)$`)

// EditFile replaces exact text in a code or text file (or the whole file when find is
// empty), after backing up the old version.
func EditFile(given, find, replace string) (string, error) {
	p, err := allowed(given)
	if err != nil {
		return "", err
	}
	if !editable.MatchString(p) {
		return "", fmt.Errorf("only code and text files can be changed")
	}
	if g, ok := grantFor(p); ok && !g.Write {
		return "", fmt.Errorf("%s is shared as read-only, so its files can't be changed", tilde(g.Path))
	}
	old, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	next := replace
	if find != "" {
		i := strings.Index(string(old), find)
		if i < 0 {
			return "", fmt.Errorf("the text to change wasn't found: read the file again and copy the exact lines")
		}
		next = string(old[:i]) + replace + string(old[i+len(find):])
	}
	if err := os.MkdirAll(backupDir(), 0o755); err != nil {
		return "", err
	}
	ext := filepath.Ext(p)
	backup := fresh(backupDir(), strings.TrimSuffix(filepath.Base(p), ext)+" "+stamp()+ext)
	if err := os.WriteFile(backup, old, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, []byte(next), 0o644); err != nil {
		return "", err
	}
	return fmt.Sprintf("Changed %s. The old version is backed up as %s.", tilde(p), tilde(backup)), nil
}

var sectionRe = regexp.MustCompile(`===\s*([\w./-]+\.\w+)\s*===`)

// MakeZip packs files (each starting with a "=== name.ext ===" line) into a new zip in
// AI Files, with a README of instructions.
func MakeZip(name, files, instructions string) (string, error) {
	parts := sectionRe.Split(files, -1)
	names := sectionRe.FindAllStringSubmatch(files, -1)
	if len(names) == 0 {
		return "", fmt.Errorf("no files: start each one with a line like === index.html ===")
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	hasReadme := false
	for i, m := range names {
		rel := m[1]
		var clean []string
		for _, seg := range strings.Split(rel, "/") {
			if seg != "" && seg != "." && seg != ".." {
				clean = append(clean, seg)
			}
		}
		if len(clean) == 0 {
			continue
		}
		rel = strings.Join(clean, "/")
		if strings.EqualFold(rel, "README.md") {
			hasReadme = true
		}
		w, err := zw.Create(rel)
		if err != nil {
			return "", err
		}
		body := strings.Trim(parts[i+1], "\n")
		w.Write([]byte(body + "\n"))
	}
	how := strings.TrimSpace(instructions)
	if how == "" {
		how = "Unzip this folder and open the files inside."
	}
	title := strings.TrimSuffix(filepath.Base(name), ".zip")
	readme := "README.md"
	if hasReadme {
		readme = "INSTRUCTIONS.md"
	}
	w, _ := zw.Create(readme)
	fmt.Fprintf(w, "# %s\n\n## How to use\n\n%s\n", title, how)
	if err := zw.Close(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(OutDir(), 0o755); err != nil {
		return "", err
	}
	clean := strings.Trim(badName.ReplaceAllString(filepath.Base(name), "-"), ". ")
	if clean == "" {
		clean = "project"
	}
	if !strings.HasSuffix(strings.ToLower(clean), ".zip") {
		clean += ".zip"
	}
	out := fresh(OutDir(), clean)
	f, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(buf.Bytes()); err != nil {
		return "", err
	}
	return fmt.Sprintf("Made %s with %d files plus %s. Repeat the instructions briefly in your reply.", tilde(out), len(names), readme), nil
}
