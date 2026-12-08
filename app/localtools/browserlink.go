package localtools

// Spark AI: direct contact from the app to the browser, through the Spark extension.
// The extension (via the com.sparkai.bridge helper) keeps asking /api/v1/browser/next for jobs,
// does them in the browser (open pages in the purple "Spark" tab group, read the current tab),
// and posts the result back. Spark never just launches the browser.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
)

type BrowserJob struct {
	ID   string         `json:"id"`
	Kind string         `json:"kind"` // "open" or "read_tab"
	Args map[string]any `json:"args,omitempty"`
}

var (
	browserMu    sync.Mutex
	browserQueue = make(chan BrowserJob, 16)
	browserWait  = map[string]chan json.RawMessage{}
	browserSeen  time.Time
	browserN     int
)

// BrowserConnected: has the extension checked in recently?
func BrowserConnected() bool {
	browserMu.Lock()
	defer browserMu.Unlock()
	return time.Since(browserSeen) < 40*time.Second
}

// BrowserNext is called by the extension: waits up to 25s for a job.
func BrowserNext(ctx context.Context) (*BrowserJob, bool) {
	browserMu.Lock()
	browserSeen = time.Now()
	browserMu.Unlock()
	select {
	case j := <-browserQueue:
		return &j, true
	case <-time.After(25 * time.Second):
		return nil, false
	case <-ctx.Done():
		return nil, false
	}
}

// BrowserResult is called by the extension with a job's result.
func BrowserResult(id string, result json.RawMessage) bool {
	browserMu.Lock()
	ch, ok := browserWait[id]
	delete(browserWait, id)
	browserMu.Unlock()
	if ok {
		ch <- result
	}
	return ok
}

// BrowserDo sends a job to the browser and waits for the answer.
func BrowserDo(ctx context.Context, kind string, args map[string]any) (json.RawMessage, error) {
	if !BrowserConnected() {
		return nil, errors.New("the Spark browser extension isn't connected (open Edge with the Spark extension, and keep Spark AI open)")
	}
	browserMu.Lock()
	browserN++
	id := fmt.Sprintf("job%d", browserN)
	ch := make(chan json.RawMessage, 1)
	browserWait[id] = ch
	browserMu.Unlock()
	defer func() { browserMu.Lock(); delete(browserWait, id); browserMu.Unlock() }()
	select {
	case browserQueue <- BrowserJob{ID: id, Kind: kind, Args: args}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case r := <-ch:
		return r, nil
	case <-time.After(90 * time.Second):
		return nil, errors.New("the browser took too long")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

var urlRe = regexp.MustCompile(`https?://[^\s,"'<>]+`)

// browser words: open/visit/show me a site, or look at the page I'm on
var browserWords = regexp.MustCompile(`(?i)\b(open|visit|go to|show me|pull up|load|browser|tab|website|webpage|web page|site|this page|my page|the page|link|url|youtube|github\.com|https?://)\b`)

func BrowserTools() []*Tool {
	return []*Tool{
		{
			name: "open_in_browser",
			desc: "Open web pages in the user's browser, in the purple Spark tab group, and read them. Use this to show the user a website, or to read pages you found.",
			params: map[string]string{
				"urls": "One or more full web addresses (https://...), separated by spaces",
				"read": "?yes to also read the pages' text back, no to just open them (default yes)",
			},
			fn: func(ctx context.Context, args map[string]any) (string, error) {
				s, _ := args["urls"].(string)
				urls := urlRe.FindAllString(s, 6)
				if len(urls) == 0 {
					return "", errors.New("give full web addresses starting with https://")
				}
				read := true
				if r, _ := args["read"].(string); strings.HasPrefix(strings.ToLower(r), "n") {
					read = false
				}
				res, err := BrowserDo(ctx, "open", map[string]any{"urls": urls, "read": read})
				if err != nil {
					return "", err
				}
				return pagesText(res, "Opened in the Spark tab group"), nil
			},
		},
		{
			name:   "read_my_tab",
			desc:   "Read the web page the user is looking at right now in their browser (title, address and text).",
			params: map[string]string{},
			fn: func(ctx context.Context, args map[string]any) (string, error) {
				res, err := BrowserDo(ctx, "read_tab", nil)
				if err != nil {
					return "", err
				}
				return pagesText(res, "The user's current tab"), nil
			},
		},
	}
}

func pagesText(raw json.RawMessage, head string) string {
	var pages []struct{ URL, Title, Text, Error string }
	if json.Unmarshal(raw, &pages) != nil {
		return string(raw)
	}
	var b strings.Builder
	b.WriteString(head + ":\n")
	for i, p := range pages {
		fmt.Fprintf(&b, "\n[%d] %s\n%s\n", i+1, p.Title, p.URL)
		if p.Error != "" {
			b.WriteString("(couldn't read: " + p.Error + ")\n")
		} else if p.Text != "" {
			t := p.Text
			if len(t) > 4000 {
				t = t[:4000] + "…"
			}
			b.WriteString(t + "\n")
		}
	}
	return b.String()
}

// ---- "open github.com" / "go to youtube": straight to the browser, no model needed ----

var (
	quickOpenRe = regexp.MustCompile(`(?i)^\s*(?:can you |could you |please |pls )*(?:open|go to|visit|pull up|load|take me to|show me)\s+(?:up\s+)?(?:the\s+)?(?:website\s+|site\s+|page\s+)?(https?://\S+|(?:[a-z0-9-]+\.)+[a-z]{2,}(?:/\S*)?|[a-z0-9 ]{2,25}?)(?:\s+(?:website|site|page|in (?:my |the )?browser|for me|please))*\s*[.!?]*\s*$`)
	knownSites  = map[string]string{
		"youtube": "https://www.youtube.com", "github": "https://github.com", "google": "https://www.google.com",
		"gmail": "https://mail.google.com", "outlook": "https://outlook.office.com", "google maps": "https://maps.google.com",
		"maps": "https://maps.google.com", "wikipedia": "https://en.wikipedia.org", "netflix": "https://www.netflix.com",
		"spotify": "https://open.spotify.com", "chatgpt": "https://chatgpt.com", "claude": "https://claude.ai",
		"reddit": "https://www.reddit.com", "twitter": "https://x.com", "x": "https://x.com", "instagram": "https://www.instagram.com",
		"canva": "https://www.canva.com", "edval": "https://my.edval.education", "google classroom": "https://classroom.google.com",
		"classroom": "https://classroom.google.com", "uber eats": "https://www.ubereats.com", "amazon": "https://www.amazon.com.au",
		"ebay": "https://www.ebay.com.au", "scratch": "https://scratch.mit.edu", "minecraft": "https://www.minecraft.net",
		"roblox": "https://www.roblox.com", "duolingo": "https://www.duolingo.com", "khan academy": "https://www.khanacademy.org",
		"mathletics": "https://www.mathletics.com", "education perfect": "https://app.educationperfect.com", "teams": "https://teams.microsoft.com",
		"onedrive": "https://onedrive.live.com", "google drive": "https://drive.google.com", "drive": "https://drive.google.com",
	}
)

// QuickOpenURL: the web address an "open …" message asks for, or "".
func QuickOpenURL(msg string) string {
	m := quickOpenRe.FindStringSubmatch(msg)
	if m == nil {
		return ""
	}
	t := strings.TrimSpace(strings.ToLower(m[1]))
	switch {
	case strings.HasPrefix(t, "http://"), strings.HasPrefix(t, "https://"):
		return m[1]
	case strings.Contains(t, "."):
		return "https://" + strings.TrimSpace(m[1])
	}
	return knownSites[t]
}

// QuickOpen opens it in the browser through the extension and returns Spark's reply ("" if not an open request).
func QuickOpen(ctx context.Context, msg string) string {
	u := QuickOpenURL(msg)
	if u == "" || !BrowserConnected() {
		return ""
	}
	if _, err := BrowserDo(ctx, "open", map[string]any{"urls": []string{u}, "read": false}); err != nil {
		return "I couldn't open it: " + err.Error()
	}
	return "Opened **" + strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "www.") + "** in your browser, in the Spark tab group."
}

// ---- "summarise this page": read the user's current tab and hand it to the model ----

var thisPageRe = regexp.MustCompile(`(?i)\b(this|the current|my current|the open) (page|tab|site|website|article|video)\b|\bon (this|my) (page|screen|tab)\b|\bi'?m (looking at|reading|on)\b`)

var (
	pageMu  sync.Mutex
	pageFor = map[string]string{}
)

// LoadThisPage reads the current tab (through the extension) when the message talks about it.
func LoadThisPage(ctx context.Context, msg string) {
	if !thisPageRe.MatchString(msg) || !BrowserConnected() {
		return
	}
	raw, err := BrowserDo(ctx, "read_tab", nil)
	if err != nil {
		return
	}
	pageMu.Lock()
	pageFor[strings.TrimSpace(msg)] = pagesText(raw, "The page the user is looking at in their browser right now")
	pageMu.Unlock()
}

// ThisPagePrompt: the page text loaded for this message (used once).
func ThisPagePrompt(msg string) string {
	pageMu.Lock()
	defer pageMu.Unlock()
	msg = strings.TrimSpace(msg)
	p := pageFor[msg]
	delete(pageFor, msg)
	return p
}
