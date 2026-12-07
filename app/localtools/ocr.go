//go:build darwin

package localtools

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// the text read from each picture, so a chat's pictures are read once, not on every message
var (
	ocrMu    sync.Mutex
	ocrCache = map[[32]byte]string{}
)

// ImageText reads the writing in an image with the Mac's own text recognition (Live Text),
// so models that can't see pictures can still read photos of worksheets, screenshots and
// notes. Lines come back in reading order. "" when there's no text.
func ImageText(data []byte) string {
	if len(data) == 0 {
		return ""
	}
	key := sha256.Sum256(data)
	ocrMu.Lock()
	t, ok := ocrCache[key]
	ocrMu.Unlock()
	if ok {
		return t
	}
	t = readImageText(data)
	ocrMu.Lock()
	if len(ocrCache) >= 200 { // keep it small: start again when it fills up
		clear(ocrCache)
	}
	ocrCache[key] = t
	ocrMu.Unlock()
	return t
}

func readImageText(data []byte) string {
	f, err := os.CreateTemp("", "ollama-ocr-*.img")
	if err != nil {
		return ""
	}
	defer os.Remove(f.Name())
	f.Write(data)
	f.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := run(ctx, Helper(), "ocr", f.Name())
	if err != nil {
		return ""
	}
	var r struct {
		Items [][]any `json:"items"`
	}
	if json.Unmarshal([]byte(out), &r) != nil {
		return ""
	}
	type line struct {
		text string
		x, y float64
	}
	var lines []line
	for _, it := range r.Items {
		if len(it) == 5 {
			lines = append(lines, line{fmt.Sprint(it[0]), num(it[1]), num(it[2])})
		}
	}
	// top to bottom, then left to right (rows within ~1% count as the same line)
	sort.SliceStable(lines, func(i, j int) bool {
		if d := lines[i].y - lines[j].y; d > 0.01 || d < -0.01 {
			return lines[i].y < lines[j].y
		}
		return lines[i].x < lines[j].x
	})
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.text + "\n")
	}
	t := strings.TrimSpace(b.String())
	if len(t) > 8000 {
		t = t[:8000] + "\n…"
	}
	return t
}

var _ = filepath.Join
