package localtools

// Folders you hand to Spark AI with the + button. Each one is either read-only or
// read-and-write. Local models only (cloud models never see your files).
//   - read:  list_folder / read_file / search inside it
//   - write: save_in_folder creates or replaces files inside it, and edit_file changes them.
//     Whatever it replaces is copied to Documents/AI Files/Backups first, and it never deletes.
// Saved in ~/.ollama/folders.json; remove a folder with the × on its chip.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type FolderGrant struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}

var foldersMu sync.Mutex

func foldersFile() string { return filepath.Join(home(), ".ollama", "folders.json") }

// Folders: the folders Spark AI has been given (that still exist)
func Folders() []FolderGrant {
	foldersMu.Lock()
	defer foldersMu.Unlock()
	var gs []FolderGrant
	b, err := os.ReadFile(foldersFile())
	if err != nil {
		return nil
	}
	_ = json.Unmarshal(b, &gs)
	out := gs[:0]
	for _, g := range gs {
		if st, err := os.Stat(g.Path); err == nil && st.IsDir() {
			out = append(out, g)
		}
	}
	return out
}

func saveFolders(gs []FolderGrant) error {
	b, _ := json.MarshalIndent(gs, "", "  ")
	os.MkdirAll(filepath.Dir(foldersFile()), 0o755)
	return os.WriteFile(foldersFile(), b, 0o600)
}

// AddFolder gives Spark AI a folder (or changes whether it can write there).
func AddFolder(path string, write bool) error {
	real, err := filepath.EvalSymlinks(strings.TrimSpace(path))
	if err != nil {
		return fmt.Errorf("folder not found")
	}
	if st, err := os.Stat(real); err != nil || !st.IsDir() {
		return fmt.Errorf("that isn't a folder")
	}
	if real == "/" || real == home() || strings.HasPrefix(real, "/System") || strings.HasPrefix(real, "/Library") ||
		strings.HasPrefix(real, "/usr") || strings.HasPrefix(real, "/bin") || strings.HasPrefix(real, "/private/etc") ||
		real == filepath.Join(home(), "Library") || strings.HasPrefix(real, filepath.Join(home(), "Library")+"/") {
		return fmt.Errorf("pick a more specific folder (not your whole home folder or a system folder)")
	}
	gs := Folders()
	foldersMu.Lock()
	defer foldersMu.Unlock()
	for i, g := range gs {
		if g.Path == real {
			gs[i].Write = write
			return saveFolders(gs)
		}
	}
	return saveFolders(append(gs, FolderGrant{real, write}))
}

// RemoveFolder takes a folder back.
func RemoveFolder(path string) error {
	gs := Folders()
	foldersMu.Lock()
	defer foldersMu.Unlock()
	out := gs[:0]
	for _, g := range gs {
		if g.Path != path {
			out = append(out, g)
		}
	}
	return saveFolders(out)
}

// grantFor: the grant a real path is inside, if any
func grantFor(real string) (FolderGrant, bool) {
	for _, g := range Folders() {
		if real == g.Path || strings.HasPrefix(real, g.Path+string(os.PathSeparator)) {
			return g, true
		}
	}
	return FolderGrant{}, false
}

// inFolder resolves a path inside a given folder ("notes.txt" means the first folder's notes.txt)
// that may not exist yet. Hidden files and folders stay off limits.
func inFolder(given string, needWrite bool) (string, FolderGrant, error) {
	gs := Folders()
	if len(gs) == 0 {
		return "", FolderGrant{}, fmt.Errorf("no folders have been shared: use the + button and choose Folder")
	}
	p := strings.TrimSpace(given)
	if strings.HasPrefix(p, "~/") {
		p = filepath.Join(home(), p[2:])
	}
	if !filepath.IsAbs(p) {
		base := gs[0].Path
		if needWrite {
			for _, g := range gs {
				if g.Write {
					base = g.Path
					break
				}
			}
		}
		p = filepath.Join(base, p)
	}
	p = filepath.Clean(p)
	// resolve the deepest part that exists, so new files in real folders work
	dir := p
	for {
		if _, err := os.Stat(dir); err == nil {
			break
		}
		dir = filepath.Dir(dir)
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", FolderGrant{}, err
	}
	real := filepath.Join(realDir, strings.TrimPrefix(p, dir))
	g, ok := grantFor(real)
	if !ok {
		return "", FolderGrant{}, fmt.Errorf("that isn't inside a folder you shared: %s", given)
	}
	rel, _ := filepath.Rel(g.Path, real)
	for _, part := range strings.Split(rel, string(os.PathSeparator)) {
		if strings.HasPrefix(part, ".") && part != "." {
			return "", FolderGrant{}, fmt.Errorf("off limits (hidden file or folder): %s", given)
		}
	}
	if needWrite && !g.Write {
		return "", FolderGrant{}, fmt.Errorf("%s is shared as read-only. Give write permission with the + button first", tilde(g.Path))
	}
	return real, g, nil
}

// SaveInFolder creates or replaces a file in a folder shared with write permission,
// backing up anything it replaces.
func SaveInFolder(given, content string) (string, error) {
	p, _, err := inFolder(given, true)
	if err != nil {
		return "", err
	}
	if !editable.MatchString(p) && filepath.Ext(p) != "" {
		return "", fmt.Errorf("only text and code files can be written")
	}
	note := ""
	if old, err := os.ReadFile(p); err == nil {
		os.MkdirAll(backupDir(), 0o755)
		ext := filepath.Ext(p)
		backup := fresh(backupDir(), strings.TrimSuffix(filepath.Base(p), ext)+" "+stamp()+ext)
		if err := os.WriteFile(backup, old, 0o644); err != nil {
			return "", err
		}
		note = " The old version is backed up as " + tilde(backup) + "."
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		return "", err
	}
	return "Saved " + tilde(p) + "." + note, nil
}

// FolderTools: what the model gets when folders are shared
func FolderTools() []*Tool {
	gs := Folders()
	if len(gs) == 0 {
		return nil
	}
	ts := []*Tool{
		{name: "list_folder", desc: "List what's in a shared folder or one of its subfolders.",
			params: map[string]string{"path": "Folder path (a shared folder, or a folder inside it)"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return List(str(a, "path")) }},
		{name: "read_file", desc: "Read the text of a file (PDF, Word, PowerPoint, Excel, text, code…). Use a path list_folder returned.",
			params: map[string]string{"path": "File path"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return Read(ctx, str(a, "path")) }},
	}
	for _, g := range gs {
		if g.Write {
			ts = append(ts,
				&Tool{name: "save_in_folder", desc: "Create a file, or replace a whole file, inside a folder the user shared with write permission. Anything replaced is backed up first. Only when the user asks for it.",
					params: map[string]string{"path": "File path inside the shared folder, e.g. 'notes/plan.md'", "content": "The complete content"},
					fn: func(ctx context.Context, a map[string]any) (string, error) {
						return SaveInFolder(fmt.Sprint(a["path"]), fmt.Sprint(a["content"]))
					}},
				&Tool{name: "edit_file", desc: "Change part of an existing text or code file in a shared folder. Read it first, then give the exact text to replace. The old version is backed up automatically.",
					params: map[string]string{"path": "File path", "find": "?The exact existing text to replace (leave out to replace the whole file)", "replace": "The new text"},
					fn: func(ctx context.Context, a map[string]any) (string, error) {
						find := ""
						if v, ok := a["find"]; ok && v != nil {
							find = fmt.Sprint(v)
						}
						return EditFile(fmt.Sprint(a["path"]), find, fmt.Sprint(a["replace"]))
					}})
			break
		}
	}
	return ts
}

// FolderPrompt tells the model which folders it has and what it may do there
func FolderPrompt() string {
	gs := Folders()
	if len(gs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("The user shared these folders with you:\n")
	for _, g := range gs {
		mode := "read only"
		if g.Write {
			mode = "read and write"
		}
		fmt.Fprintf(&b, "- %s (%s)\n", tilde(g.Path), mode)
	}
	b.WriteString("When they ask about them, call list_folder first, then read_file on the files you need. Only use paths a tool returned. ")
	if strings.Contains(b.String(), "read and write") {
		b.WriteString("You may create or change files in the read-and-write folders with save_in_folder or edit_file, but only when the user asks you to; say exactly what you changed. You can never delete files. ")
	}
	b.WriteString("\n")
	return b.String()
}
