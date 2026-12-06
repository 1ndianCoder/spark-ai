package localtools

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestViewKinds(t *testing.T) {
	h := t.TempDir()
	h, _ = filepath.EvalSymlinks(h)
	t.Setenv("HOME", h)
	ctx := context.Background()
	MakeFile(ctx, "guide.docx", "# Hello\n\nWorld")
	files := map[string]string{"a.py": "print(1)", "b.md": "# hi", "c.csv": "a,b\n1,2", "d.html": "<b>x</b>", "e.txt": "plain", "Makefile": "all:\n\techo hi", "f.rs": "fn main(){}"}
	for n, c := range files {
		os.WriteFile(filepath.Join(OutDir(), n), []byte(c), 0o644)
	}
	want := map[string]string{"a.py": "code", "b.md": "markdown", "c.csv": "csv", "d.html": "html", "e.txt": "text", "Makefile": "text", "f.rs": "code", "guide.docx": "doc"}
	for n, k := range want {
		v, err := View(ctx, n) // a bare name means a file in AI Files
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		if v.Kind != k {
			t.Errorf("%s: kind %s, want %s", n, v.Kind, k)
		}
	}
	if v, _ := View(ctx, "guide.docx"); v == nil || len(v.HTML) < 50 {
		t.Error("docx didn't turn into HTML")
	}
	// off limits
	os.MkdirAll(filepath.Join(h, ".ssh"), 0o755)
	os.WriteFile(filepath.Join(h, ".ssh", "id"), []byte("secret"), 0o600)
	if _, err := View(ctx, filepath.Join(h, ".ssh", "id")); err == nil {
		t.Error("showed a hidden file")
	}
	if _, err := View(ctx, "/etc/hosts"); err == nil {
		t.Error("showed a file outside home")
	}
	if _, es, err := Browse(""); err != nil || len(es) < 8 {
		t.Errorf("browse: %v %d", err, len(es))
	}
}
