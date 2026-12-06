package localtools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleMD = "# Coco's care guide\n\nCoco is a **toy poodle** who loves `walks`.\n\n## Daily jobs\n\n- [x] Breakfast\n- [ ] Walk at 4pm\n\n| Time | Job |\n|---|---|\n| 7am | Food |\n| 4pm | Walk |\n\n> Be gentle!\n\n<details>\n<summary>Vet</summary>\n\nCheck-up in March.\n\n</details>\n"

func TestMarkdownToHTML(t *testing.T) {
	h := MarkdownToHTML(sampleMD)
	for _, want := range []string{"<h1>Coco&#39;s care guide</h1>", "<b>toy poodle</b>", "<code>walks</code>", "☑ Breakfast", "<th>Time</th>", "<td>4pm</td>", "<blockquote>", "<details>", "<summary>Vet</summary>"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q in\n%s", want, h)
		}
	}
	if strings.Contains(MarkdownToHTML("<script>x</script>"), "<script>") {
		t.Error("script got through")
	}
}

func TestMakeFileTypes(t *testing.T) {
	h := t.TempDir()
	t.Setenv("HOME", h)
	names := []string{"notes.md", "scores.csv", "page.html", "guide.docx", "guide.rtf"}
	// PDFs need the native helper: SPARK_WINHELPER=/path/to/winhelper go test ...
	if wh := os.Getenv("SPARK_WINHELPER"); wh != "" {
		t.Setenv("OLLAMA_WINHELPER", wh)
		names = append(names, "guide.pdf")
	}
	for _, name := range names {
		p, err := MakeFile(context.Background(), name, sampleMD)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		full := filepath.Join(h, strings.TrimPrefix(p, "~/"))
		st, err := os.Stat(full)
		if err != nil || st.Size() < 20 {
			t.Fatalf("%s: not saved properly (%v)", name, err)
		}
	}
	// never replaces: a second one gets a new name
	p, _ := MakeFile(context.Background(), "notes.md", "again")
	if !strings.HasSuffix(p, "notes 2.md") {
		t.Fatal(p)
	}
	if _, err := MakeFile(context.Background(), "x.exe", "nope"); err == nil {
		t.Fatal("made an .exe")
	}
}
