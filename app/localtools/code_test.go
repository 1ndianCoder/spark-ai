//go:build darwin

package localtools

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSandbox(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	ctx := context.Background()
	out, err := RunCode(ctx, "python", "print(sum(range(1,101)))")
	if err != nil || !strings.Contains(out, "5050") {
		t.Fatalf("run: %v %s", err, out)
	}
	// no internet
	out, _ = RunCode(ctx, "python", "import urllib.request\ntry:\n  urllib.request.urlopen('https://example.com', timeout=5); print('NET OK')\nexcept Exception as e: print('blocked', type(e).__name__)")
	if strings.Contains(out, "NET OK") {
		t.Errorf("network should be blocked: %s", out)
	}
	// can't write outside the code folder
	realHome, _ := os.UserHomeDir()
	if strings.HasPrefix(realHome, "/var") || strings.HasPrefix(realHome, "/private") {
		realHome = "/Users/" + os.Getenv("USER")
	}
	target := filepath.Join(realHome, "Documents", ".ollama-sandbox-test.txt")
	defer os.Remove(target)
	out, _ = RunCode(ctx, "python", "open('"+target+"','w').write('x'); print('WROTE')")
	if _, err := os.Stat(target); err == nil {
		t.Errorf("sandbox let it write outside: %s", out)
	}
	// can write inside it
	out, _ = RunCode(ctx, "shell", "echo hi > made.txt && cat made.txt")
	if !strings.Contains(out, "hi") {
		t.Errorf("inside write: %s", out)
	}
}

func TestEditAndZip(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	f := filepath.Join(h, "Documents", "game.py")
	os.MkdirAll(filepath.Dir(f), 0o755)
	os.WriteFile(f, []byte("speed = 1\nprint(speed)\n"), 0o644)
	msg, err := EditFile("~/Documents/game.py", "speed = 1", "speed = 5")
	if err != nil || !strings.Contains(msg, "backed up") {
		t.Fatalf("edit: %v %s", err, msg)
	}
	b, _ := os.ReadFile(f)
	if !strings.Contains(string(b), "speed = 5") {
		t.Error("edit didn't apply")
	}
	backups, _ := os.ReadDir(backupDir())
	if len(backups) != 1 {
		t.Error("no backup")
	}
	msg, err = MakeZip("site.zip", "=== index.html ===\n<h1>Hi</h1>\n=== ../../evil.txt ===\nx\n=== style.css ===\nh1{color:red}", "Open index.html")
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(filepath.Join(OutDir(), "site.zip"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, z := range zr.File {
		names = append(names, z.Name)
	}
	zr.Close()
	got := strings.Join(names, ",")
	if !strings.Contains(got, "README.md") || strings.Contains(got, "..") {
		t.Errorf("zip contents: %s", got)
	}
}

func TestTimetableReal(t *testing.T) {
	tt := Timetable(time.Date(2026, 11, 23, 8, 0, 0, 0, time.Local))
	if tt != "" && !strings.Contains(tt, "Maths") {
		t.Errorf("timetable: %s", tt[:200])
	}
	t.Log(strings.Split(tt, "\n")[0:4])
}
