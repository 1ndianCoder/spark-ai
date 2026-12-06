package localtools

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFolderGrants(t *testing.T) {
	h := t.TempDir()
	h, _ = filepath.EvalSymlinks(h)
	t.Setenv("HOME", h)
	ro := filepath.Join(h, "School")
	rw := filepath.Join(h, "Projects")
	os.MkdirAll(ro, 0o755)
	os.MkdirAll(rw, 0o755)
	os.WriteFile(filepath.Join(ro, "notes.txt"), []byte("maths test friday"), 0o644)

	if err := AddFolder(h, true); err == nil {
		t.Fatal("whole home folder should be refused")
	}
	if err := AddFolder(ro, false); err != nil {
		t.Fatal(err)
	}
	if err := AddFolder(rw, true); err != nil {
		t.Fatal(err)
	}
	if len(Folders()) != 2 {
		t.Fatalf("got %v", Folders())
	}
	// read in the read-only folder works, writing there doesn't
	if p, err := allowed(filepath.Join(ro, "notes.txt")); err != nil || !strings.HasSuffix(p, "notes.txt") {
		t.Fatal(p, err)
	}
	if _, err := SaveInFolder(filepath.Join(ro, "x.txt"), "hi"); err == nil {
		t.Fatal("wrote in read-only folder")
	}
	if _, err := EditFile(filepath.Join(ro, "notes.txt"), "", "changed"); err == nil {
		t.Fatal("edited in read-only folder")
	}
	// write folder: create, then replace with a backup
	if _, err := SaveInFolder("plan/todo.md", "one"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(rw, "plan", "todo.md")); string(b) != "one" {
		t.Fatal(string(b))
	}
	out, err := SaveInFolder(filepath.Join(rw, "plan", "todo.md"), "two")
	if err != nil || !strings.Contains(out, "backed up") {
		t.Fatal(out, err)
	}
	// can't escape the folder or touch hidden files
	if _, err := SaveInFolder(filepath.Join(rw, "..", "evil.txt"), "x"); err == nil {
		t.Fatal("escaped the folder")
	}
	if _, err := SaveInFolder(filepath.Join(rw, ".secret"), "x"); err == nil {
		t.Fatal("wrote a hidden file")
	}
	if !strings.Contains(FolderPrompt(), "read and write") {
		t.Fatal(FolderPrompt())
	}
	RemoveFolder(rw)
	if len(Folders()) != 1 {
		t.Fatal("remove failed")
	}
}
