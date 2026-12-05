//go:build darwin

package localtools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileRules(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	os.MkdirAll(filepath.Join(h, "Library", "Secrets"), 0o755)
	os.MkdirAll(filepath.Join(h, ".ssh"), 0o755)
	os.WriteFile(filepath.Join(h, ".ssh", "id"), []byte("key"), 0o600)
	os.MkdirAll(filepath.Join(h, "Documents"), 0o755)
	os.WriteFile(filepath.Join(h, "Documents", "note.txt"), []byte("hello maths"), 0o644)
	for _, bad := range []string{"~/Library/Secrets", "~/.ssh/id", "/etc/passwd", "../../etc"} {
		if _, err := allowed(bad); err == nil {
			t.Errorf("%s should be refused", bad)
		}
	}
	if txt, err := Read(context.Background(), "~/Documents/note.txt"); err != nil || !strings.Contains(txt, "hello maths") {
		t.Errorf("read: %v %q", err, txt)
	}
	a, _ := Write("plan.md", "one")
	b, _ := Write("plan.md", "two")
	if a == b || !strings.HasSuffix(b, "plan 2.md") {
		t.Errorf("write replaced a file: %s %s", a, b)
	}
	// a Word file via textutil
	os.WriteFile(filepath.Join(h, "Documents", "x.html"), []byte("<p>Due Tuesday</p>"), 0o644)
	if _, err := run(context.Background(), "textutil", "-convert", "docx", filepath.Join(h, "Documents", "x.html"), "-output", filepath.Join(h, "Documents", "x.docx")); err == nil {
		if txt, err := Read(context.Background(), "~/Documents/x.docx"); err != nil || !strings.Contains(txt, "Due Tuesday") {
			t.Errorf("docx: %v %q", err, txt)
		}
	}
}

func TestPDF(t *testing.T) {
	p := os.Getenv("TEST_PDF")
	if p == "" {
		t.Skip()
	}
	txt, err := extract(context.Background(), p)
	if err != nil || len(txt) < 20 {
		t.Errorf("pdf: %v (%d chars)", err, len(txt))
	}
}
