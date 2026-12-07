package ui

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ollama/ollama/app/store"
)

// Runs a real council round against the local Ollama. Skipped unless SPARK_COUNCIL_MODEL is set:
//
//	SPARK_COUNCIL_MODEL=gemma4:e2b go test ./app/ui -run TestCouncilLive -v
func TestCouncilLive(t *testing.T) {
	model := os.Getenv("SPARK_COUNCIL_MODEL")
	if model == "" {
		t.Skip("set SPARK_COUNCIL_MODEL to run")
	}
	st := &store.Store{DBPath: filepath.Join(t.TempDir(), "db.sqlite")}
	defer st.Close()
	s := &Server{Store: st}

	body, _ := json.Marshal(map[string]any{"model": model, "prompt": "Name and pitch a cafe that only opens at night", "council": true})
	req := httptest.NewRequest("POST", "/api/v1/chat/new", bytes.NewReader(body))
	req.SetPathValue("id", "new")
	rr := httptest.NewRecorder()
	if err := s.chat(rr, req); err != nil {
		t.Fatal(err)
	}

	var thinking, content strings.Builder
	var sawDone bool
	sc := bufio.NewScanner(rr.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var ev map[string]any
		if err := json.Unmarshal(sc.Bytes(), &ev); err != nil {
			t.Fatalf("bad event %q", sc.Text())
		}
		switch ev["eventName"] {
		case "thinking":
			thinking.WriteString(ev["thinking"].(string))
		case "chat":
			content.WriteString(ev["content"].(string))
			if ev["thinkingTimeEnd"] == nil {
				t.Error("answer streamed before thinking ended")
			}
		case "done":
			sawDone = true
		case "error":
			t.Fatalf("error event: %v", ev)
		}
	}
	t.Logf("THINKING:\n%s\n\nANSWER:\n%s", thinking.String(), content.String())
	if !sawDone || !strings.HasPrefix(thinking.String(), "**Spark's idea**") || content.Len() == 0 {
		t.Fatal("council round incomplete")
	}

	chats, _ := st.Chats()
	c, err := st.ChatWithOptions(chats[0].ID, false)
	if err != nil {
		t.Fatal(err)
	}
	last := c.Messages[len(c.Messages)-1]
	if last.Role != "assistant" || last.Content != content.String() || last.Thinking != thinking.String() || last.ThinkingTimeEnd == nil {
		t.Fatalf("saved message doesn't match what streamed: %+v", last)
	}
}
