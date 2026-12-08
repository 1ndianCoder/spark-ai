//go:build darwin

package localtools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Config is what the user switched on in Settings (both off until they choose).
type Config struct {
	Files   bool `json:"files"`
	Windows bool `json:"windows"`
	Code    bool `json:"code"`   // run code (sandboxed), change files (with backups), make zips
	School  bool `json:"school"` // include the Edval timetable
	// Spark AI
	Terminal bool   `json:"terminal"`       // run commands (asks first for anything that changes things)
	Apps     bool   `json:"apps"`           // Apple Notes, Outlook drafts, open apps
	Home     string `json:"home,omitempty"` // suburb for "near me" (stays on this Mac)
}

func configFile() string { return filepath.Join(home(), ".ollama", "custom.json") }

func LoadConfig() Config {
	var c Config
	if b, err := os.ReadFile(configFile()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func SaveConfig(c Config) error {
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(configFile(), b, 0o644)
}

// a tool built from a name, a description, its parameters and a function
type Tool struct {
	name, desc, prompt string
	params             map[string]string // name → description ("?" prefix = optional)
	fn                 func(ctx context.Context, args map[string]any) (string, error)
}

func (t *Tool) Name() string        { return t.name }
func (t *Tool) Description() string { return t.desc }
func (t *Tool) Prompt() string      { return t.prompt }
func (t *Tool) Schema() map[string]any {
	props := map[string]any{}
	req := []string{}
	for k, d := range t.params {
		if len(d) > 0 && d[0] == '?' {
			d = d[1:]
		} else {
			req = append(req, k)
		}
		props[k] = map[string]any{"type": "string", "description": d}
	}
	return map[string]any{"type": "object", "properties": props, "required": req}
}
func (t *Tool) Execute(ctx context.Context, args map[string]any) (any, string, error) {
	text, err := t.fn(ctx, args)
	if err != nil {
		return nil, "", err
	}
	return text, text, nil
}

func str(args map[string]any, k string) string {
	if v, ok := args[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	for _, v := range args { // small models sometimes name arguments differently
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// FileTools: search, list, read; write only when asked to make a file.
func FileTools(canWrite bool) []*Tool {
	ts := []*Tool{
		{name: "search_files", desc: "Search the user's files (names and contents) in their home folder. Returns up to 25 paths. Use one or two simple keywords.",
			params: map[string]string{"query": "Keywords, e.g. 'maths assessment'"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return Search(ctx, str(a, "query")) }},
		{name: "list_folder", desc: "List what's in one of the user's folders, e.g. '~/Documents'.",
			params: map[string]string{"path": "Folder path"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return List(str(a, "path")) }},
		{name: "read_file", desc: "Read the text of a file (PDF, Word, PowerPoint, Excel, text, code…). Use a path a tool returned.",
			params: map[string]string{"path": "File path"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return Read(ctx, str(a, "path")) }},
	}
	_ = canWrite // Spark AI: saving files is make_file now (always available)
	return ts
}

// CodeTools: run code in a sandbox, change code files (with backups), make zips.
func CodeTools(zip bool) []*Tool {
	ts := []*Tool{
		{name: "run_code", desc: "Run a short program and get its output (in a sandbox: no internet, it can only write in AI Files/Code). Use it to test code or work something out.",
			params: map[string]string{"language": "python, javascript or shell", "code": "The complete program"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				return RunCode(ctx, fmt.Sprint(a["language"]), fmt.Sprint(a["code"]))
			}},
		{name: "edit_file", desc: "Change an existing code or text file. Read it first, then give the exact text to replace. The old version is backed up automatically.",
			params: map[string]string{"path": "File path a tool returned", "find": "?The exact existing text to replace (leave out to replace the whole file)", "replace": "The new text"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				find := ""
				if v, ok := a["find"]; ok && v != nil {
					find = fmt.Sprint(v)
				}
				return EditFile(fmt.Sprint(a["path"]), find, fmt.Sprint(a["replace"]))
			}},
	}
	if zip {
		ts = append(ts, &Tool{name: "make_zip", desc: "Pack a multi-file project (a website, a small app or game) into one .zip in AI Files, with step-by-step instructions inside.",
			params: map[string]string{"name": "Zip name, e.g. 'snake-game.zip'", "files": "Every file, one after another. Start each with a line like === index.html === then its complete content.", "instructions": "Step-by-step: what's inside, how to open, install and run it"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				return MakeZip(fmt.Sprint(a["name"]), fmt.Sprint(a["files"]), fmt.Sprint(a["instructions"]))
			}})
	}
	return ts
}

// WindowTools: see and use the user's open windows.
func WindowTools() []*Tool {
	opt := "?Window number from list_windows (leave out for the one you last looked at)"
	return []*Tool{
		{name: "list_windows", desc: "List the user's open windows (every desktop), numbered.", params: map[string]string{},
			fn: func(ctx context.Context, a map[string]any) (string, error) { return ListWindows(ctx) }},
		{name: "look_at_window", desc: "Screenshot a window and get a numbered list of everything clickable in it.", params: map[string]string{"window": "Window number from list_windows, or the app's name"},
			fn: func(ctx context.Context, a map[string]any) (string, error) { return Look(ctx, str(a, "window")) }},
		{name: "click", desc: "Click something in a window. Give element (a # number from the latest list): it's exact. Only for things not in the list, give x and y from 0 to 1000 across the screenshot.",
			params: map[string]string{"window": opt, "element": "?The # number to click", "x": "?0-1000 from the left", "y": "?0-1000 from the top", "double": "?'yes' to double-click (opens folders and files)", "right": "?'yes' to right-click (menus like New Folder)"},
			fn:     Click},
		{name: "drag", desc: "Drag one thing onto another in a window, e.g. an email onto a folder.",
			params: map[string]string{"window": opt, "from": "# number to drag", "to": "# number to drop it on"},
			fn:     Drag},
		{name: "type_text", desc: "Type into whatever box has focus in a window (a folder name, a search…).",
			params: map[string]string{"window": opt, "text": "What to type", "enter": "?'yes' to press Return after"},
			fn:     TypeText},
		{name: "press_key", desc: "Press a key: return, escape, tab, up, down, left, right, space, or cmd+a (select all).",
			params: map[string]string{"window": opt, "key": "The key"},
			fn:     PressKey},
	}
}

// Prompt explains the tools to the model.
func Prompt(files, windows, code bool) string {
	s := ""
	if code {
		s += "You can run code with run_code (python, javascript or shell, in a sandbox with no internet) to test code or work things out, then report what the output shows. " +
			"edit_file changes an existing file (read it first, replace exact lines; a backup is made). make_zip packs a multi-file project into a .zip in AI Files: put every file in with complete content and always give step-by-step instructions, then repeat them briefly.\n"
	}
	if files {
		s += "You can use the user's files on this computer. search_files, list_folder and read_file reach their whole home folder (read-only). " +
			"When they ask about their files, documents, notes or homework, call search_files first with one or two keywords, read the best match, then answer from it. " +
			"Only use paths a tool returned; never invent a path, a file name, a date or contents. \n"
	}
	if windows {
		s += "You can see and use the user's open windows. list_windows shows them; look_at_window gives a screenshot and a numbered list of clickable things. " +
			"click(element: number) is exact, so prefer it; x/y only for things not listed. After each click or drag you get the window again. " +
			"To make a folder in an app: right-click the parent folder, click the [menu] New Folder item, then type_text the name with enter. " +
			"Anything that deletes, sends, buys or signs out is refused: tell the user to do that part. When the request is done, say so briefly and stop.\n"
	}
	return s
}

var fileWords = regexp.MustCompile(`(?i)\b(files?|folders?|documents?|docs?|pdfs?|notes|homework|assignments?|assessments?|assesments?|notifications?|worksheets?|essays?|reports?|folios?|rubrics?|downloads|desktop|spreadsheets?|slides|my (computer|mac|laptop))\b|\b(find|look for|search for|search|open|read|check)\s+(my|the|a|an|that)\b`)
var makeFile = regexp.MustCompile(`(?i)\b(make|create|save|write|build|generate|export)\b[^.?!]{0,60}\b(files?|\.?(py|html?|js|ts|css|json|md|txt|csv)\b|web ?page|website|script|program|app|game|notes?)`)
var codeWords = regexp.MustCompile(`(?i)\b(code|coding|script|program|run|execute|python|javascript|js|node|html|css|app|game|website|edit|change|fix|debug|bug|function|zip|calculate|compute)\b|\.(py|js|html|css|sh)\b`)
var zipWords = regexp.MustCompile(`(?i)\b(zip|zipped|download|package|bundle|project|app|website|game)\b`)
var windowWords = regexp.MustCompile(`(?i)\b(windows?|screen|click|drag|outlook|finder|safari|chrome|brave|teams|app|tab|button|folder|inbox|emails?|mail|sort|open)\b`)

// Wanted decides, from the latest message, which tools to offer (small models misuse tools
// they're given for no reason, so they only get them when the message is about them).
func Wanted(cfg Config, message string) (files, write, windows, code, zip bool) {
	files = cfg.Files && (fileWords.MatchString(message) || makeFile.MatchString(message))
	write = files && makeFile.MatchString(message)
	windows = cfg.Windows && windowWords.MatchString(message)
	code = cfg.Code && codeWords.MatchString(message)
	zip = code && zipWords.MatchString(message)
	return
}

// Register adds the wanted tools to a registry (anything with Register(tools.Tool)).
func Register[T any](r interface{ Register(T) }, cfg Config, message string, wrap func(*Tool) T) (files, windows bool) {
	f, w, win, code, zip := Wanted(cfg, message)
	if code {
		for _, t := range CodeTools(zip) {
			r.Register(wrap(t))
		}
		// changing files needs the file tools to find and read them
		if cfg.Files && !f {
			for _, t := range FileTools(false) {
				r.Register(wrap(t))
			}
		}
	}
	if f {
		for _, t := range FileTools(w) {
			r.Register(wrap(t))
		}
	}
	if win {
		for _, t := range WindowTools() {
			r.Register(wrap(t))
		}
	}
	// terminal and other apps, when they're switched on and the message is about them
	if cfg.Terminal && terminalWords.MatchString(message) {
		for _, t := range TerminalTools() {
			r.Register(wrap(t))
		}
	}
	if cfg.Apps && appWords.MatchString(message) {
		for _, t := range AppTools() {
			r.Register(wrap(t))
		}
	}
	// the browser, directly through the Spark extension (when it's connected)
	if BrowserConnected() && (browserWords.MatchString(message) || WantsSearch(message)) {
		for _, t := range BrowserTools() {
			r.Register(wrap(t))
		}
	}
	// make_file: save a document, table, page or code as a real file (any time it's asked)
	r.Register(wrap(MakeFileTool()))
	// folders shared with the + button: always available (the user chose them)
	for _, t := range FolderTools() {
		r.Register(wrap(t))
	}
	return f, win
}

var askAbilities = regexp.MustCompile(`(?i)\bwhat (can|could) you (do|help)|\bwhat are you (able|capable)|\bwhat (are )?your (features|abilities|skills|powers)\b|\bhow can you help\b|^\s*help\s*[?!.]*\s*$`)

// AskingAbilities is true for "what can you do?"-type messages.
func AskingAbilities(message string) bool { return askAbilities.MatchString(message) }

// Abilities answers "what can you do?" truthfully, from what's switched on right now.
func Abilities(message string, cloud, webSearch bool, skillCount int, alwaysSkills []string) string {
	if !askAbilities.MatchString(message) {
		return ""
	}
	cfg := LoadConfig()
	var b strings.Builder
	b.WriteString("The user is asking what you can do. Answer from this list only (it's what's set up right now), briefly, in Markdown with a short bullet list, and offer an example for each:\n")
	b.WriteString("- Chat, explain, help with homework and writing, answer in Markdown.\n")
	b.WriteString("- Play games: Wordle, Hangman, word search, tic-tac-toe, Connect Four, guess the number, word scramble, rock paper scissors, trivia, a maths quiz, code breaker and riddles (e.g. say \"play tic tac toe\").\n")
	if skillCount > 0 {
		fmt.Fprintf(&b, "- Use %d skills (instruction packs): they switch on by themselves when a message fits, or the user types / to pick one.", skillCount)
		if len(alwaysSkills) > 0 {
			fmt.Fprintf(&b, " Always on: %s.", strings.Join(alwaysSkills, ", "))
		}
		b.WriteString("\n")
	}
	if cloud {
		b.WriteString("- You're a cloud model, so you can't use the user's files, windows, code running or timetable: suggest switching to a local model for those.\n")
	} else {
		if cfg.Files {
			b.WriteString("- Search, read and summarise the user's files (PDF, Word, PowerPoint, Excel…), and save new files in Documents › AI Files.\n")
		}
		if cfg.Windows {
			b.WriteString("- See and use their open windows (with a vision model): click, drag, type, e.g. sort emails into folders in Outlook. Never deletes, sends or buys.\n")
		}
		if cfg.Code {
			b.WriteString("- Run Python, JavaScript or shell code safely (no internet), change code files (with backups), and make zips of projects with instructions.\n")
		}
		if cfg.School {
			b.WriteString("- Answer questions about their school timetable (what's on today or tomorrow).\n")
		}
		var off []string
		if !cfg.Files {
			off = append(off, "using files")
		}
		if !cfg.Windows {
			off = append(off, "using windows")
		}
		if !cfg.Code {
			off = append(off, "running code and zips")
		}
		if !cfg.School {
			off = append(off, "the timetable")
		}
		if len(off) > 0 {
			fmt.Fprintf(&b, "- Can also do %s once switched on in Settings › Your computer.\n", strings.Join(off, ", "))
		}
	}
	if webSearch {
		b.WriteString("- Web search is switched on (the globe), but it only works when signed in to an Ollama account that includes it.\n")
	}
	b.WriteString("Don't call any tools to answer this question.")
	return b.String()
}

// MakeFileTool: create a new file of almost any type in Documents/AI Files
func MakeFileTool() *Tool {
	return &Tool{name: "make_file",
		desc: "Save something as a real file the user can open: notes, essays, reports, tables, web pages, code. Use it whenever the user asks you to make, create, save, export or download a file or document. " +
			"The file type comes from the name's extension: " + MakeFileTypes + ". For docx, rtf and pdf write the content in Markdown (headings, bold, lists, tables) and it's formatted for you. Always saves a NEW file in Documents/AI Files.",
		params: map[string]string{
			"name":    "File name with extension, e.g. 'coco-care-guide.pdf', 'scores.csv', 'notes.md', 'game.html'",
			"content": "The complete content (Markdown for md/docx/rtf/pdf; plain text, CSV, HTML or code for other types)",
		},
		fn: func(ctx context.Context, a map[string]any) (string, error) {
			p, err := MakeFile(ctx, fmt.Sprint(a["name"]), fmt.Sprint(a["content"]))
			if err != nil {
				return "", err
			}
			return "Saved as " + p + ". Tell the user the file is in Documents › AI Files.", nil
		}}
}

// FormatPrompt teaches the model what the chat can show, and how to save files
func FormatPrompt(canMakeFiles bool) string {
	s := `Formatting: the chat shows full Markdown. Use it when it helps: headings, **bold**, lists, numbered steps, tables, checklists ("- [ ] item"), code blocks with a language, quotes, $maths$, <kbd>Cmd</kbd> keys and <mark>highlights</mark>.
For a dropdown (something the user clicks to open), write exactly this HTML, with blank lines around the inside:
<details>
<summary>Title shown on the dropdown</summary>

Hidden content in normal Markdown.

</details>
Don't fake dropdowns with numbered lists; use <details>.
`
	if canMakeFiles {
		s += "Files: when the user asks you to make, create, save or export a file or document, call make_file with a good file name and the full content (" + MakeFileTypes + "). Write documents in Markdown even for pdf or docx. After saving, say the file name and that it's in Documents › AI Files. Never pretend to have saved a file without calling make_file.\n"
	}
	return s
}

var (
	terminalWords = regexp.MustCompile(`(?i)\b(command|terminal|shell|run|install|uninstall|download|brew|homebrew|git|github|repo|repository|commit|push|pull|clone|branch|server|localhost|npm|npx|pnpm|yarn|node|python|pip|dev|build|deploy|vite|react|next\.?js|project|folder|directory|launch|start|stop|app|apps|application|update|upgrade|website|site|package|script|compile)\b`)
	appWords      = regexp.MustCompile(`(?i)\b(note|notes|outlook|e-?mail|mail|draft|open|launch|app|minimalist)\b`)
)

// TerminalPrompt: how to use the terminal and app tools well
func TerminalPrompt(terminal, apps bool) string {
	s := ""
	if terminal {
		s += "You can use the Mac's terminal with run_command (one command at a time; chain steps with && when they belong together). " +
			"Install apps with 'brew install --cask <name>' (search first with 'brew search <name>'), tools with 'brew install <name>'. " +
			"GitHub works through the gh command, already signed in: e.g. 'gh repo create <name> --private --clone', 'git add -A && git commit -m \"…\" && git push'. Make new repos private unless the user says public. " +
			"Start dev servers with start_process (e.g. 'npm run dev' in the project folder), then tell the user the web address; check process_output if something breaks. " +
			"Anything that changes things waits for the user's OK on an approval card, so explain in one line what you're about to do before calling the tool. If the user says no, stop and ask. Never ask for passwords; if a command needs one, tell the user to run it themselves.\n"
	}
	if apps {
		s += "You can use Apple Notes (notes_search, notes_read, notes_create), write Outlook email drafts with outlook_draft (the user sends them, never you) and open apps or websites with open_app. These work in the background while the user does other things.\n"
	}
	return s
}
