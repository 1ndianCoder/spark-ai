package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ollama/ollama/api"
	"github.com/ollama/ollama/app/store"
)

// what the learner asks a local model to do with one chat
const reviewPrompt = `You read a chat between a user and an AI assistant, and write down lasting facts about the USER that would help in future chats: who they are (age, year at school, where they study), their teachers and what each teaches, subjects, hobbies, instruments, sports, interests, and how they like answers.

Rules:
- Only facts the user clearly said or showed. Nothing about the assistant. Nothing you guessed.
- Not one-off tasks or questions ("asked about ramen" is NOT a fact).
- Never passwords, phone numbers, emails, home addresses, or anything private like that.
- Each fact short and stand-alone, starting with "The user", e.g. "The user plays trumpet".
- At most 5. If there's nothing lasting, return [].

Example. The chat:
User: can you help with my science prac, mr woodward wants it by friday. btw i'm in year 7
Assistant: Sure, what's the prac about?
Your reply:
["The user is in Year 7", "Mr Woodward is the user's science teacher"]

Another example. The chat:
User: how tall is the eiffel tower
Assistant: About 330 metres.
Your reply:
[]

Reply with ONLY a JSON array of strings.`

var learning sync.Mutex

// pickModel chooses a local model for learning (never a cloud one). Learning runs while
// the Mac is idle, so a careful model beats a fast one.
func pickModel(ctx context.Context, c *api.Client) string {
	list, err := c.List(ctx)
	if err != nil {
		return ""
	}
	have := map[string]string{}
	for _, m := range list.Models {
		have[strings.ToLower(m.Name)] = m.Name
	}
	for _, want := range []string{"qwen3-vl:8b-instruct", "llama3:latest", "llama3.2:latest", "llama3.2"} {
		if n, ok := have[want]; ok {
			return n
		}
	}
	cloud := regexp.MustCompile(`(?i)(-|:)cloud$`)
	for _, m := range list.Models {
		n := strings.ToLower(m.Name)
		if !cloud.MatchString(n) && !strings.Contains(n, "coder") && !strings.Contains(n, "embed") {
			return m.Name
		}
	}
	return ""
}

var arrayRe = regexp.MustCompile(`(?s)\[.*\]`)

// Learn reads chats that changed since last time and saves new facts.
// It returns how many new memories it saved.
func Learn(ctx context.Context, st *store.Store, maxChats int) (int, error) {
	if !learning.TryLock() {
		return 0, fmt.Errorf("already learning")
	}
	defer learning.Unlock()
	c, err := api.ClientFromEnvironment()
	if err != nil {
		return 0, err
	}
	model := pickModel(ctx, c)
	if model == "" {
		return 0, fmt.Errorf("no local model to learn with")
	}
	chats, err := st.Chats()
	if err != nil {
		return 0, err
	}
	mu.Lock()
	seen := map[string]int{}
	for k, v := range load().Reviewed {
		seen[k] = v
	}
	mu.Unlock()

	added, done := 0, 0
	for _, meta := range chats {
		if done >= maxChats || ctx.Err() != nil {
			break
		}
		chat, err := st.Chat(meta.ID)
		if err != nil || len(chat.Messages) <= seen[chat.ID] {
			continue
		}
		// the new part of the chat (plus a little before it), user and assistant text only
		start := seen[chat.ID] - 2
		if start < 0 {
			start = 0
		}
		var b strings.Builder
		userSaid := false
		for _, m := range chat.Messages[start:] {
			if (m.Role != "user" && m.Role != "assistant") || strings.TrimSpace(m.Content) == "" {
				continue
			}
			t := m.Content
			if len(t) > 600 {
				t = t[:600] + "…"
			}
			if m.Role == "user" {
				userSaid = true
			}
			fmt.Fprintf(&b, "%s: %s\n", strings.ToUpper(m.Role[:1])+m.Role[1:], t)
		}
		mu.Lock()
		load().Reviewed[chat.ID] = len(chat.Messages)
		save()
		mu.Unlock()
		done++
		if !userSaid {
			continue
		}
		text := b.String()
		if len(text) > 5000 {
			text = text[len(text)-5000:]
		}
		var reply strings.Builder
		stream := false
		req := &api.ChatRequest{
			Model:    model,
			Stream:   &stream,
			Messages: []api.Message{{Role: "system", Content: reviewPrompt}, {Role: "user", Content: "The chat:\n\n" + text}},
			Options:  map[string]any{"temperature": 0.1, "num_predict": 300},
		}
		cctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
		err = c.Chat(cctx, req, func(r api.ChatResponse) error { reply.WriteString(r.Message.Content); return nil })
		cancel()
		if err != nil {
			continue
		}
		var facts []string
		if m := arrayRe.FindString(reply.String()); m != "" {
			_ = json.Unmarshal([]byte(m), &facts)
		}
		for i, f := range facts {
			if i >= 5 {
				break
			}
			if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(f)), "the user") {
				continue // the model wandered off into something else
			}
			if _, isNew := Add(f, "learned"); isNew {
				added++
			}
		}
	}
	mu.Lock()
	load().LastRun = time.Now()
	save()
	mu.Unlock()
	return added, nil
}

// idleSeconds is how long since the last keyboard or mouse use.
func idleSeconds() float64 {
	out, err := exec.Command("ioreg", "-c", "IOHIDSystem").Output()
	if err != nil {
		return 0
	}
	m := regexp.MustCompile(`"HIDIdleTime" = (\d+)`).FindSubmatch(out)
	if m == nil {
		return 0
	}
	ns, _ := strconv.ParseFloat(string(m[1]), 64)
	return ns / 1e9
}

// Background checks every few minutes and learns when the Mac has been idle for 5 minutes.
func Background(ctx context.Context, st *store.Store) {
	go func() {
		t := time.NewTicker(4 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if Enabled() && idleSeconds() > 300 {
					_, _ = Learn(ctx, st, 5)
				}
			}
		}
	}()
}

// Status for Settings.
type Status struct {
	Enabled bool      `json:"enabled"`
	Items   []Item    `json:"items"`
	LastRun time.Time `json:"last_run"`
}

func GetStatus() Status {
	items := All()
	if items == nil {
		items = []Item{}
	}
	mu.Lock()
	defer mu.Unlock()
	return Status{Enabled: load().Enabled, Items: items, LastRun: load().LastRun}
}
