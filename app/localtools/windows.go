//go:build darwin

package localtools

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

// Helper is the native helper's path: inside the app bundle, or OLLAMA_WINHELPER.
func Helper() string {
	if p := os.Getenv("OLLAMA_WINHELPER"); p != "" {
		return p
	}
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "..", "Resources", "winhelper")
}

func helper(ctx context.Context, v any, args ...string) error {
	out, err := run(ctx, Helper(), args...)
	if err != nil {
		return fmt.Errorf("window helper failed: %v", err)
	}
	if v != nil {
		return json.Unmarshal([]byte(out), v)
	}
	return nil
}

type window struct {
	ID   int     `json:"id"`
	App  string  `json:"app"`
	PID  int     `json:"pid"`
	Name string  `json:"name"`
	On   bool    `json:"on"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

type element struct {
	N    int
	Role string
	Name string
	X, Y float64
	W, H float64
}

// what the model was last shown, so "window 3" and "element 12" mean something
var (
	mu       sync.Mutex
	numbered []window
	lastWin  int
	marks    = map[int][]element{} // window id → its numbered elements
	shots    = map[string][]byte{} // screenshot id → JPEG
	shotList []string
)

var hidden = regexp.MustCompile(`^(Ollama|Ollama Custom|Window Server|Dock|Control Centre|Control Center|Notification Centre|Notification Center|SystemUIServer|Übersicht|loginwindow|Local AI)$`)

func allWindows(ctx context.Context) ([]window, error) {
	var r struct {
		Windows []window `json:"windows"`
	}
	if err := helper(ctx, &r, "windows"); err != nil {
		return nil, err
	}
	var out []window
	for _, w := range r.Windows {
		if !hidden.MatchString(w.App) {
			out = append(out, w)
		}
	}
	return out, nil
}

// ListWindows numbers every open window (all desktops).
func ListWindows(ctx context.Context) (string, error) {
	ws, err := allWindows(ctx)
	if err != nil {
		return "", err
	}
	mu.Lock()
	numbered = ws
	mu.Unlock()
	var b strings.Builder
	for i, w := range ws {
		fmt.Fprintf(&b, "%d. %s", i+1, w.App)
		if w.Name != "" && w.Name != w.App {
			fmt.Fprintf(&b, " — %s", w.Name)
		}
		if !w.On {
			b.WriteString(" (another desktop or hidden)")
		}
		b.WriteString("\n")
	}
	if b.Len() == 0 {
		return "(no windows open)", nil
	}
	return b.String(), nil
}

// target: a window number from the list, a name ("Outlook"), or the last one looked at
func target(ctx context.Context, ref string) (window, error) {
	ws, err := allWindows(ctx)
	if err != nil {
		return window{}, err
	}
	mu.Lock()
	nums, last := numbered, lastWin
	mu.Unlock()
	ref = strings.TrimSpace(ref)
	if n, err := strconv.Atoi(ref); err == nil && n >= 1 && n <= len(nums) {
		for _, w := range ws {
			if w.ID == nums[n-1].ID {
				return w, nil
			}
		}
	}
	if ref != "" {
		low := strings.ToLower(ref)
		for _, w := range ws {
			if strings.Contains(strings.ToLower(w.App+" "+w.Name), low) {
				return w, nil
			}
		}
		for _, w := range ws {
			if strings.Contains(low, strings.ToLower(w.App)) {
				return w, nil
			}
		}
		return window{}, fmt.Errorf("no open window matches %q: call list_windows", ref)
	}
	for _, w := range ws {
		if w.ID == last {
			return w, nil
		}
	}
	return window{}, fmt.Errorf("say which window: call list_windows, then use its number")
}

func capture(ctx context.Context, w window) (string, error) {
	f := filepath.Join(os.TempDir(), fmt.Sprintf("ollama-win-%d-%d.png", os.Getpid(), w.ID))
	for i := 0; i < 3; i++ {
		_, _ = run(ctx, "screencapture", "-x", "-o", "-l", strconv.Itoa(w.ID), f)
		if st, err := os.Stat(f); err == nil && st.Size() > 0 {
			return f, nil
		}
	}
	return "", fmt.Errorf("couldn't see the window: allow Ollama in System Settings › Privacy & Security › Screen Recording, and make sure the screen isn't locked")
}

func findElements(ctx context.Context, w window, png string) []element {
	var items []element
	var ax struct {
		Items [][]any `json:"items"`
	}
	if helper(ctx, &ax, "elements", strconv.Itoa(w.PID), w.Name) == nil {
		for _, it := range ax.Items {
			if len(it) == 6 {
				items = append(items, element{Role: fmt.Sprint(it[0]), Name: fmt.Sprint(it[1]), X: num(it[2]), Y: num(it[3]), W: num(it[4]), H: num(it[5])})
			}
		}
	}
	// apps that hide their buttons from accessibility: read the screenshot's text instead
	if len(items) < 12 && png != "" {
		var ocr struct {
			Items [][]any `json:"items"`
		}
		if helper(ctx, &ocr, "ocr", png) == nil {
			for _, it := range ocr.Items {
				if len(it) != 5 {
					continue
				}
				e := element{Role: "Text", Name: fmt.Sprint(it[0]), X: w.X + num(it[1])*w.W, Y: w.Y + num(it[2])*w.H, W: num(it[3]) * w.W, H: num(it[4]) * w.H}
				dup := false
				for _, a := range items {
					if math.Abs(a.X+a.W/2-(e.X+e.W/2)) < 12 && math.Abs(a.Y+a.H/2-(e.Y+e.H/2)) < 12 {
						dup = true
					}
				}
				if !dup {
					items = append(items, e)
				}
			}
		}
	}
	// inside the window (menu items may poke out), no repeats, buttons before plain text
	seen := map[string]bool{}
	var keep []element
	for _, e := range items {
		cx, cy := e.X+e.W/2, e.Y+e.H/2
		if e.Role != "MenuItem" && (cx < w.X || cx > w.X+w.W || cy < w.Y || cy > w.Y+w.H) {
			continue
		}
		k := fmt.Sprintf("%s|%d|%d", e.Name, int(e.X/6), int(e.Y/6))
		if seen[k] || strings.TrimSpace(e.Name) == "" {
			continue
		}
		seen[k] = true
		keep = append(keep, e)
	}
	plain := func(e element) bool { return e.Role == "StaticText" || e.Role == "Text" }
	sort.SliceStable(keep, func(i, j int) bool {
		if (keep[i].Role == "MenuItem") != (keep[j].Role == "MenuItem") {
			return keep[i].Role == "MenuItem"
		}
		return !plain(keep[i]) && plain(keep[j])
	})
	if len(keep) > 90 {
		keep = keep[:90]
	}
	sort.SliceStable(keep, func(i, j int) bool {
		if keep[i].Y != keep[j].Y {
			return keep[i].Y < keep[j].Y
		}
		return keep[i].X < keep[j].X
	})
	for i := range keep {
		keep[i].N = i + 1
	}
	return keep
}

func num(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	}
	f, _ := strconv.ParseFloat(fmt.Sprint(v), 64)
	return f
}

// Look takes a screenshot of a window and numbers what's clickable in it.
// The screenshot is kept in memory; its id goes in the text so the request can attach it.
func Look(ctx context.Context, ref string) (string, error) {
	w, err := target(ctx, ref)
	if err != nil {
		return "", err
	}
	png, err := capture(ctx, w)
	if err != nil {
		return "", err
	}
	defer os.Remove(png)
	els := findElements(ctx, w, png)
	jpg := png + ".jpg"
	_, _ = run(ctx, "sips", "-Z", "1280", "-s", "format", "jpeg", "-s", "formatOptions", "75", png, "--out", jpg)
	data, err := os.ReadFile(jpg)
	os.Remove(jpg)
	if err != nil {
		return "", fmt.Errorf("couldn't prepare the screenshot")
	}
	id := newID()
	mu.Lock()
	lastWin = w.ID
	marks[w.ID] = els
	shots[id] = data
	shotList = append(shotList, id)
	for len(shotList) > 6 { // only the newest few are kept
		delete(shots, shotList[0])
		shotList = shotList[1:]
	}
	mu.Unlock()
	var b strings.Builder
	fmt.Fprintf(&b, "Screenshot of %s", w.App)
	if w.Name != "" && w.Name != w.App {
		fmt.Fprintf(&b, " — %s", w.Name)
	}
	fmt.Fprintf(&b, " [screenshot:%s]. Things you can click, by number:\n", id)
	for _, e := range els {
		menu := ""
		if e.Role == "MenuItem" {
			menu = "[menu] "
		}
		fmt.Fprintf(&b, "#%d %s%s\n", e.N, menu, e.Name)
	}
	return b.String(), nil
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var shotRe = regexp.MustCompile(`\[screenshot:([0-9a-f]{12})\]`)

// Screenshot returns the JPEG a tool result refers to, if it's still kept.
func Screenshot(toolText string) ([]byte, bool) {
	m := shotRe.FindStringSubmatch(toolText)
	if m == nil {
		return nil, false
	}
	mu.Lock()
	defer mu.Unlock()
	b, ok := shots[m[1]]
	return b, ok
}

var risky = regexp.MustCompile(`(?i)\b(delete|remove|erase|trash|bin|send|submit|post|publish|buy|pay|purchase|checkout|order|sign ?out|log ?out|unsubscribe|reply all|forward|discard|empty|uninstall|format|reset|block|report)\b`)

// a numbered element, re-found on screen right now (it may have moved)
func elementPoint(ctx context.Context, ref string, n int) (window, element, error) {
	w, err := target(ctx, ref)
	if err != nil {
		return w, element{}, err
	}
	mu.Lock()
	var old *element
	for _, e := range marks[w.ID] {
		if e.N == n {
			e := e
			old = &e
		}
	}
	mu.Unlock()
	if old == nil {
		return w, element{}, fmt.Errorf("there's no #%d in %s: look at the window again", n, w.App)
	}
	png, _ := capture(ctx, w)
	now := findElements(ctx, w, png)
	if png != "" {
		os.Remove(png)
	}
	best, bestD := element{}, math.MaxFloat64
	for _, e := range now {
		if e.Name == old.Name {
			if d := math.Abs(e.X-old.X) + math.Abs(e.Y-old.Y); d < bestD {
				best, bestD = e, d
			}
		}
	}
	if bestD == math.MaxFloat64 {
		return w, element{}, fmt.Errorf("%q isn't on the screen any more: look at the window again", old.Name)
	}
	return w, best, nil
}

func point(ctx context.Context, ref string, args map[string]any, key string) (window, float64, float64, string, error) {
	if n := intArg(args, key); n > 0 {
		w, e, err := elementPoint(ctx, ref, n)
		return w, e.X + e.W/2, e.Y + e.H/2, e.Name, err
	}
	w, err := target(ctx, ref)
	if err != nil {
		return w, 0, 0, "", err
	}
	nums := regexp.MustCompile(`\d+(\.\d+)?`).FindAllString(fmt.Sprint(args["x"])+","+fmt.Sprint(args["y"]), -1)
	if len(nums) < 2 {
		return w, 0, 0, "", fmt.Errorf("give %s (a # number from the list), or x and y from 0 to 1000", key)
	}
	x, _ := strconv.ParseFloat(nums[0], 64)
	y, _ := strconv.ParseFloat(nums[1], 64)
	if x < 0 || x > 1000 || y < 0 || y > 1000 {
		return w, 0, 0, "", fmt.Errorf("x and y go from 0 to 1000")
	}
	sx, sy := w.X+x/1000*w.W, w.Y+y/1000*w.H
	// what's under that spot? (for the safety check)
	label := ""
	mu.Lock()
	for _, e := range marks[w.ID] {
		if sx >= e.X-6 && sx <= e.X+e.W+6 && sy >= e.Y-6 && sy <= e.Y+e.H+6 {
			label = e.Name
			break
		}
	}
	mu.Unlock()
	return w, sx, sy, label, nil
}

func intArg(args map[string]any, k string) int {
	m := regexp.MustCompile(`\d+`).FindString(fmt.Sprint(args[k]))
	n, _ := strconv.Atoi(m)
	return n
}

func yes(args map[string]any, k string) bool {
	return regexp.MustCompile(`(?i)^(y|yes|true|1|right)$`).MatchString(strings.TrimSpace(fmt.Sprint(args[k])))
}

func refuse(what string) error {
	return fmt.Errorf("not done: %q looks like it could delete, send, buy or sign out. Ask the user to do that part themselves", what)
}

func raise(ctx context.Context, w window) {
	_ = helper(ctx, nil, "activate", strconv.Itoa(w.PID), w.Name)
}

// Click clicks (or double-/right-clicks) an element or a spot, then looks again.
func Click(ctx context.Context, args map[string]any) (string, error) {
	ref := fmt.Sprint(args["window"])
	if ref == "<nil>" {
		ref = ""
	}
	w, x, y, label, err := point(ctx, ref, args, "element")
	if err != nil {
		return "", err
	}
	if label == "" && intArg(args, "element") == 0 {
		return "", fmt.Errorf("can't tell what's at that spot: use an element number from the list instead")
	}
	if risky.MatchString(label) {
		return "", refuse(label)
	}
	right := yes(args, "right")
	count := 1
	if yes(args, "double") {
		count = 2
	}
	menu := false
	mu.Lock()
	for _, e := range marks[w.ID] {
		if e.Name == label && e.Role == "MenuItem" {
			menu = true
		}
	}
	mu.Unlock()
	if !menu { // bringing the window forward would close an open menu
		raise(ctx, w)
	}
	side := "left"
	if right {
		side = "right"
	}
	if err := helper(ctx, nil, "click", fmt.Sprint(x), fmt.Sprint(y), side, strconv.Itoa(count)); err != nil {
		return "", err
	}
	verb := map[bool]string{true: "Right-clicked", false: "Clicked"}[right]
	if count == 2 {
		verb = "Double-clicked"
	}
	after, _ := lookSame(ctx, w) // the same window, fresh
	return fmt.Sprintf("%s %q in %s. The window now:\n%s\nIf the user's request is done, say so in one short sentence and stop.", verb, label, w.App, after), nil
}

func lookSame(ctx context.Context, w window) (string, error) {
	mu.Lock()
	lastWin = w.ID
	mu.Unlock()
	return Look(ctx, "")
}

// Drag drags one element onto another (e.g. an email onto a folder).
func Drag(ctx context.Context, args map[string]any) (string, error) {
	ref := fmt.Sprint(args["window"])
	if ref == "<nil>" {
		ref = ""
	}
	w, x1, y1, from, err := point(ctx, ref, args, "from")
	if err != nil {
		return "", err
	}
	_, x2, y2, to, err := point(ctx, ref, args, "to")
	if err != nil {
		return "", err
	}
	if regexp.MustCompile(`(?i)delete|deleted|junk|bin|trash|spam`).MatchString(to) {
		return "", refuse(to)
	}
	raise(ctx, w)
	if err := helper(ctx, nil, "drag", fmt.Sprint(x1), fmt.Sprint(y1), fmt.Sprint(x2), fmt.Sprint(y2)); err != nil {
		return "", err
	}
	after, _ := lookSame(ctx, w)
	return fmt.Sprintf("Dragged %q onto %q. The window now:\n%s", from, to, after), nil
}

// TypeText types into whatever has focus in the window (a name, a search…).
func TypeText(ctx context.Context, args map[string]any) (string, error) {
	ref := fmt.Sprint(args["window"])
	if ref == "<nil>" {
		ref = ""
	}
	w, err := target(ctx, ref)
	if err != nil {
		return "", err
	}
	text := fmt.Sprint(args["text"])
	if len(text) > 300 {
		return "", fmt.Errorf("that's too much to type at once (300 characters max)")
	}
	raise(ctx, w)
	if err := helper(ctx, nil, "type", text); err != nil {
		return "", err
	}
	msg := fmt.Sprintf("Typed %q", text)
	if yes(args, "enter") {
		_ = helper(ctx, nil, "key", "36", "")
		msg += " and pressed Return"
	}
	return msg + ".", nil
}

var keyCodes = map[string]string{"return": "36", "enter": "36", "escape": "53", "esc": "53", "tab": "48", "up": "126", "down": "125", "left": "123", "right": "124", "space": "49",
	"a": "0", "s": "1", "d": "2", "f": "3", "h": "4", "g": "5", "z": "6", "x": "7", "c": "8", "v": "9", "b": "11", "q": "12", "w": "13", "e": "14", "r": "15", "y": "16", "t": "17", "o": "31", "u": "32", "i": "34", "p": "35", "l": "37", "j": "38", "k": "40", "n": "45", "m": "46"}

// PressKey presses a key or shortcut ("return", "escape", "cmd+a").
func PressKey(ctx context.Context, args map[string]any) (string, error) {
	ref := fmt.Sprint(args["window"])
	if ref == "<nil>" {
		ref = ""
	}
	w, err := target(ctx, ref)
	if err != nil {
		return "", err
	}
	name := strings.ToLower(strings.TrimSpace(fmt.Sprint(args["key"])))
	parts := strings.Split(name, "+")
	base := parts[len(parts)-1]
	var mods []string
	for _, m := range parts[:len(parts)-1] {
		switch strings.TrimSpace(m) {
		case "cmd", "command":
			mods = append(mods, "cmd")
		case "shift":
			mods = append(mods, "shift")
		case "option", "alt":
			mods = append(mods, "option")
		case "ctrl", "control":
			mods = append(mods, "ctrl")
		}
	}
	code, ok := keyCodes[base]
	if !ok {
		return "", fmt.Errorf("unknown key %q: use return, escape, tab, arrows, space, or cmd+letter", name)
	}
	// never: shortcuts that quit, close, delete or send
	if len(mods) > 0 && regexp.MustCompile(`^(q|w|d|return|enter|delete)$`).MatchString(base) {
		return "", fmt.Errorf("not allowed: %s", name)
	}
	raise(ctx, w)
	if err := helper(ctx, nil, "key", code, strings.Join(mods, ",")); err != nil {
		return "", err
	}
	return "Pressed " + name + ".", nil
}
