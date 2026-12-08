package localtools

// Spark AI: asking before doing. Anything that changes something (running a command that
// isn't just looking, installing, starting a server, pushing to GitHub, writing an Outlook
// draft…) waits here until you click Allow or Deny on the approval card. If Spark AI isn't
// in front, a Mac notification tells you it's waiting. No answer in 10 minutes means no.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Approval struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`   // "command", "server", "app", …
	Title   string    `json:"title"`  // what Spark wants to do, in plain words
	Detail  string    `json:"detail"` // the exact command or text
	Folder  string    `json:"folder,omitempty"`
	Created time.Time `json:"created"`
	answer  chan bool
}

var (
	approvalsMu sync.Mutex
	approvals   = map[string]*Approval{}
	// a Go test can answer automatically
	autoAnswer *bool
)

// Pending: the approvals waiting for an answer, oldest first
func Pending() []*Approval {
	approvalsMu.Lock()
	defer approvalsMu.Unlock()
	out := make([]*Approval, 0, len(approvals))
	for _, a := range approvals {
		out = append(out, a)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].Created.Before(out[j-1].Created); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// Answer: the user clicked Allow (true) or Deny (false)
func Answer(id string, allow bool) bool {
	approvalsMu.Lock()
	a := approvals[id]
	delete(approvals, id)
	approvalsMu.Unlock()
	if a == nil {
		return false
	}
	a.answer <- allow
	return true
}

// Ask waits for the user's answer
func Ask(ctx context.Context, kind, title, detail, folder string) bool {
	if autoAnswer != nil {
		return *autoAnswer
	}
	b := make([]byte, 6)
	rand.Read(b)
	a := &Approval{ID: hex.EncodeToString(b), Kind: kind, Title: title, Detail: detail, Folder: folder, Created: time.Now(), answer: make(chan bool, 1)}
	approvalsMu.Lock()
	approvals[a.ID] = a
	approvalsMu.Unlock()
	notify("Spark AI needs your OK", title)
	defer func() {
		approvalsMu.Lock()
		delete(approvals, a.ID)
		approvalsMu.Unlock()
	}()
	select {
	case ok := <-a.answer:
		return ok
	case <-ctx.Done():
		return false
	case <-time.After(10 * time.Minute):
		return false
	}
}

// notify shows a Mac notification (only words Spark wrote, never file contents)
func notify(title, text string) {
	q := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `"`, `\"`)
		if len(s) > 180 {
			s = s[:180] + "…"
		}
		return s
	}
	// Spark's own notifier app, so the notification shows the Spark icon
	if exe, err := os.Executable(); err == nil {
		app := filepath.Join(filepath.Dir(exe), "..", "Resources", "Spark AI Notify.app")
		if _, err := os.Stat(app); err == nil {
			exec.Command("open", "-g", "-n", app, "--args", q(title), q(text)).Start()
			return
		}
	}
	exec.Command("osascript", "-e", fmt.Sprintf(`display notification "%s" with title "%s" sound name "Glass"`, q(text), q(title))).Start()
}

// Notify is for other parts of Spark AI (e.g. "your answer is ready")
func Notify(title, text string) { notify(title, text) }
