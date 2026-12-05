//go:build windows || darwin

package tools

// Ollama Custom: web search and web fetch that work without an Ollama account.
//
// Ollama's own web_search / web_fetch go through ollama.com and need a signed-in account
// with web search included. When that's refused (or not set up), these take over:
//   - search: DuckDuckGo's plain HTML results page (no key, no sign-in). Only the search
//     words are sent.
//   - fetch: the page is downloaded directly and its readable text pulled out.

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const fallbackUA = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"

var (
	ddgResult  = regexp.MustCompile(`(?s)<a[^>]+class="result__a"[^>]+href="([^"]+)"[^>]*>(.*?)</a>.*?(?:<a[^>]+class="result__snippet"[^>]*>(.*?)</a>|<div class="clear">)`)
	anyTag     = regexp.MustCompile(`(?s)<[^>]+>`)
	scriptLike = regexp.MustCompile(`(?is)<(script|style|noscript|svg|nav|footer|header|form|iframe)[^>]*>.*?</(script|style|noscript|svg|nav|footer|header|form|iframe)>`)
	blockEnd   = regexp.MustCompile(`(?i)</(p|div|li|h[1-6]|tr|br|section|article)>|<br\s*/?>`)
	titleRe    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	hrefRe     = regexp.MustCompile(`(?i)<a[^>]+href="(https?://[^"#]+)"`)
	blankLines = regexp.MustCompile(`\n\s*\n+`)
	spaces     = regexp.MustCompile(`[ \t\r\f]+`)
)

func plain(s string) string {
	return strings.TrimSpace(spaces.ReplaceAllString(html.UnescapeString(anyTag.ReplaceAllString(s, " ")), " "))
}

// fallbackSearch asks DuckDuckGo's HTML page.
func fallbackSearch(ctx context.Context, query string, maxResults int) (*SearchResponse, error) {
	if maxResults <= 0 || maxResults > 10 {
		maxResults = 5
	}
	form := url.Values{"q": {query}, "kl": {"au-en"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://html.duckduckgo.com/html/", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", fallbackUA)
	resp, err := (&http.Client{Timeout: 15 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("web search failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("web search failed (DuckDuckGo said %d)", resp.StatusCode)
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	out := &SearchResponse{}
	for _, m := range ddgResult.FindAllStringSubmatch(string(body), -1) {
		link := html.UnescapeString(m[1])
		// DuckDuckGo wraps links: //duckduckgo.com/l/?uddg=<real url>
		if u, err := url.Parse(link); err == nil {
			if real := u.Query().Get("uddg"); real != "" {
				link = real
			}
		}
		if strings.HasPrefix(link, "//") {
			link = "https:" + link
		}
		if !strings.HasPrefix(link, "http") || strings.Contains(link, "duckduckgo.com/y.js") {
			continue // ads
		}
		out.Results = append(out.Results, SearchResult{Title: plain(m[2]), URL: link, Content: plain(m[3])})
		if len(out.Results) >= maxResults {
			break
		}
	}
	if len(out.Results) == 0 {
		return nil, fmt.Errorf("the web search found nothing for %q", query)
	}
	return out, nil
}

// fallbackFetch downloads a page and keeps its readable text.
func fallbackFetch(ctx context.Context, target string) (*FetchResponse, error) {
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("can only open http(s) links")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", fallbackUA)
	req.Header.Set("Accept", "text/html,text/plain;q=0.9,*/*;q=0.5")
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("couldn't open the page: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("the page said %d", resp.StatusCode)
	}
	ct := resp.Header.Get("Content-Type")
	if ct != "" && !strings.Contains(ct, "html") && !strings.Contains(ct, "text") && !strings.Contains(ct, "json") && !strings.Contains(ct, "xml") {
		return nil, fmt.Errorf("that link isn't a web page (%s)", ct)
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 3<<20))
	page := string(raw)
	out := &FetchResponse{}
	if m := titleRe.FindStringSubmatch(page); m != nil {
		out.Title = plain(m[1])
	}
	for _, m := range hrefRe.FindAllStringSubmatch(page, 40) {
		out.Links = append(out.Links, html.UnescapeString(m[1]))
	}
	text := scriptLike.ReplaceAllString(page, " ")
	text = blockEnd.ReplaceAllString(text, "\n")
	text = html.UnescapeString(anyTag.ReplaceAllString(text, " "))
	var lines []string
	for _, l := range strings.Split(text, "\n") {
		if l = strings.TrimSpace(spaces.ReplaceAllString(l, " ")); len(l) > 1 {
			lines = append(lines, l)
		}
	}
	text = blankLines.ReplaceAllString(strings.Join(lines, "\n"), "\n")
	if len(text) > 12000 {
		text = text[:12000] + "\n… (cut short)"
	}
	out.Content = text
	return out, nil
}
