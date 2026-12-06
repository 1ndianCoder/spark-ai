package localtools

// Spark AI: working with other apps, without needing them (or Spark) in front.
//   - Apple Notes: search, read and create notes (through the Mac's scripting, in the background)
//   - Outlook: write an email DRAFT and leave it open for you to check. Spark never sends.
//   - open_app: open an app, file or website
// Other apps (like Minimalist notes) can be used with the window tools ("see and use my
// windows" in Settings), which look at the screen and click.
// The first time, macOS asks "Spark AI wants to control Notes": click OK.

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// jxa runs a JavaScript-for-Automation script with arguments (never pasted into the script)
func jxa(ctx context.Context, script string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", append([]string{"-l", "JavaScript", "-e", script}, args...)...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		switch {
		case strings.Contains(s, "-1743") || strings.Contains(s, "Not authorized"):
			return "", fmt.Errorf("macOS hasn't allowed Spark AI to control this app yet: open System Settings › Privacy & Security › Automation and turn on the app under Spark AI")
		case strings.Contains(s, "-600") || strings.Contains(s, "isn't running") || strings.Contains(s, "Can't get application"):
			return "", fmt.Errorf("that app isn't installed or can't be scripted")
		}
		return "", fmt.Errorf("%s", s)
	}
	return s, nil
}

const notesSearchJS = `
function run(argv) {
  const q = (argv[0] || "").toLowerCase();
  const Notes = Application("Notes");
  const out = [];
  const notes = Notes.notes();
  for (let i = 0; i < notes.length && out.length < 25; i++) {
    const n = notes[i];
    const name = n.name();
    let hit = q === "" || name.toLowerCase().includes(q);
    if (!hit) { try { hit = n.plaintext().toLowerCase().includes(q); } catch (e) {} }
    if (hit) out.push({ id: n.id(), title: name, folder: (function(){ try { return n.container().name(); } catch(e) { return ""; } })(), modified: n.modificationDate().toISOString() });
  }
  return JSON.stringify(out);
}`

const notesReadJS = `
function run(argv) {
  const n = Application("Notes").notes.byId(argv[0]);
  return JSON.stringify({ title: n.name(), text: n.plaintext().slice(0, 40000) });
}`

const notesCreateJS = `
function run(argv) {
  const Notes = Application("Notes");
  const esc = s => s.replace(/&/g,"&amp;").replace(/</g,"&lt;").replace(/>/g,"&gt;");
  const body = "<h1>" + esc(argv[0]) + "</h1>" + argv[1].split("\n").map(l => "<div>" + (esc(l) || "<br>") + "</div>").join("");
  const folder = Notes.defaultAccount().folders.byName(argv[2] || "Notes");
  let target;
  try { folder.name(); target = folder; } catch (e) { target = Notes.defaultAccount().folders[0]; }
  const n = Notes.Note({ body: body });
  target.notes.push(n);
  return n.name();
}`

func NotesSearch(ctx context.Context, q string) (string, error) {
	out, err := jxa(ctx, notesSearchJS, q)
	if err != nil {
		return "", err
	}
	var notes []map[string]string
	json.Unmarshal([]byte(out), &notes)
	if len(notes) == 0 {
		return "No notes found for " + q, nil
	}
	var b strings.Builder
	for _, n := range notes {
		fmt.Fprintf(&b, "- %s (folder: %s, id: %s)\n", n["title"], n["folder"], n["id"])
	}
	return b.String(), nil
}

func NotesRead(ctx context.Context, id string) (string, error) {
	out, err := jxa(ctx, notesReadJS, id)
	if err != nil {
		return "", err
	}
	var n struct{ Title, Text string }
	json.Unmarshal([]byte(out), &n)
	return n.Title + "\n\n" + n.Text, nil
}

func NotesCreate(ctx context.Context, title, body, folder string) (string, error) {
	name, err := jxa(ctx, notesCreateJS, title, body, folder)
	if err != nil {
		return "", err
	}
	return "Made a new note called " + name + " in Apple Notes.", nil
}

const outlookDraftAS = `
on run argv
	set toAddr to item 1 of argv
	set subj to item 2 of argv
	set bodyText to item 3 of argv
	tell application "Microsoft Outlook"
		set m to make new outgoing message with properties {subject:subj, plain text content:bodyText}
		if toAddr is not "" then make new recipient at m with properties {email address:{address:toAddr}}
		open m
	end tell
	return "ok"
end run`

// OutlookDraft opens a new email in Outlook, filled in, for the user to check and send
func OutlookDraft(ctx context.Context, to, subject, body string) (string, error) {
	if !Ask(ctx, "app", "Write an email draft in Outlook (you send it yourself)", fmt.Sprintf("To: %s\nSubject: %s\n\n%s", to, subject, body), "") {
		return "The user said no, so no draft was made.", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-e", outlookDraftAS, to, subject, body).CombinedOutput()
	if err != nil {
		s := string(out)
		if strings.Contains(s, "-1743") {
			return "", fmt.Errorf("macOS hasn't allowed Spark AI to control Outlook yet: System Settings › Privacy & Security › Automation")
		}
		return "", fmt.Errorf("Outlook couldn't make the draft (the new Outlook can't be scripted: switch to Legacy Outlook, or use the window tools): %s", strings.TrimSpace(s))
	}
	return "The draft is open in Outlook. The user checks it and presses Send themselves.", nil
}

// OpenApp opens an app by name, a file, or a website
func OpenApp(ctx context.Context, what string) (string, error) {
	w := strings.TrimSpace(what)
	if w == "" {
		return "", fmt.Errorf("say what to open")
	}
	var args []string
	switch {
	case strings.HasPrefix(w, "http://") || strings.HasPrefix(w, "https://"):
		args = []string{w}
	case strings.HasPrefix(w, "/") || strings.HasPrefix(w, "~/"):
		p, err := allowed(w)
		if err != nil {
			return "", err
		}
		args = []string{p}
	default:
		args = []string{"-a", w}
	}
	if out, err := exec.CommandContext(ctx, "open", args...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("couldn't open %s: %s", w, strings.TrimSpace(string(out)))
	}
	return "Opened " + w, nil
}

// AppTools: what the model gets when "Other apps" is on
func AppTools() []*Tool {
	return []*Tool{
		{name: "notes_search", desc: "Search the user's Apple Notes by words in the title or text. Returns titles and ids.",
			params: map[string]string{"query": "Words to look for (empty for recent notes)"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return NotesSearch(ctx, str2(a, "query")) }},
		{name: "notes_read", desc: "Read one Apple Note (use an id from notes_search).",
			params: map[string]string{"id": "The note's id"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return NotesRead(ctx, fmt.Sprint(a["id"])) }},
		{name: "notes_create", desc: "Make a new note in Apple Notes. Only when the user asks.",
			params: map[string]string{"title": "Note title", "body": "Note text (plain text, new lines allowed)", "folder": "?Folder name (default Notes)"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				return NotesCreate(ctx, fmt.Sprint(a["title"]), fmt.Sprint(a["body"]), str2(a, "folder"))
			}},
		{name: "outlook_draft", desc: "Open a new email draft in Outlook, filled in, for the user to check and send themselves. Never sends.",
			params: map[string]string{"to": "?Email address", "subject": "Subject", "body": "The email text"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				return OutlookDraft(ctx, str2(a, "to"), fmt.Sprint(a["subject"]), fmt.Sprint(a["body"]))
			}},
		{name: "open_app", desc: "Open an app by name (e.g. 'Minimalist', 'Notes', 'Safari'), a file path, or a website (https://…).",
			params: map[string]string{"what": "App name, file path or https:// link"},
			fn:     func(ctx context.Context, a map[string]any) (string, error) { return OpenApp(ctx, fmt.Sprint(a["what"])) }},
	}
}
