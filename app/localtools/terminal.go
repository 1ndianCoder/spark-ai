package localtools

// Spark AI: terminal access. Local models only, and only when "Terminal" is on in Settings.
//   - run_command:   runs a command and returns its output (stops after 2 minutes)
//   - start_process: starts something that keeps running (a dev server, a watcher) in the
//                    background; process_output reads what it printed, stop_process stops it
// Commands that only look at things (ls, cat, git status, gh repo list…) run straight away.
// Everything else waits for your OK on an approval card. Some things are never allowed:
// sudo, turning off Mac security, wiping disks, deleting your home folder, piping internet
// downloads straight into a shell, touching passwords/keys, shutting down.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

var neverAllowed = []struct {
	re  *regexp.Regexp
	why string
}{
	{regexp.MustCompile(`(^|[\s;&|(])sudo\b|\bsu\s+-?\s*(root)?\s*$|\bdoas\b`), "it needs administrator power (sudo)"},
	{regexp.MustCompile(`\bcsrutil\b|\bspctl\s+--master-disable|\bsystemsetup\b|\bnvram\b|\bfdesetup\b`), "it changes Mac security settings"},
	{regexp.MustCompile(`\bdiskutil\s+(erase|zero|partition|reformat|secureErase)|\bmkfs|\bdd\s+.*of=/dev/`), "it could wipe a disk"},
	{regexp.MustCompile(`\brm\s+(-[a-zA-Z]*[rf][a-zA-Z]*\s+)+(/|~|\$HOME|/Users(/[^/\s]+)?|/System|/Applications|/Library)/?(\s|$|\*)`), "it would delete your home folder or system folders"},
	{regexp.MustCompile(`\b(curl|wget)\b[^|]*\|\s*(sudo\s+)?(ba|z|da|k)?sh\b`), "it runs a script straight from the internet without checking it"},
	{regexp.MustCompile(`\b(shutdown|reboot|halt)\b|\bkillall\s+(Finder|Dock|loginwindow|WindowServer)\b|\bpmset\b`), "it would shut down or break the Mac"},
	{regexp.MustCompile(`\.ssh/|\bsecurity\s+(find|dump|delete|export)|\bKeychains\b|/etc/(passwd|sudoers|hosts)`), "it touches passwords, keys or system files"},
	{regexp.MustCompile(`:\(\)\s*\{\s*:\|:&\s*\};:`), "it would freeze the Mac"},
	{regexp.MustCompile(`\bchmod\s+-R\s+777\s+(/|~)|\bchown\s+-R\s+\S+\s+(/|~)\s*$`), "it changes permissions on everything"},
	{regexp.MustCompile(`\bgh\s+auth\s+(logout|token|refresh)|\bgit\s+config\s+--global\s+credential`), "it handles your GitHub sign-in"},
	{regexp.MustCompile(`\bgh\s+repo\s+delete\b|\bgh\s+release\s+delete\b`), "deleting GitHub repos has to be done by you on github.com"},
}

// commands that only look at things run without asking
var readOnly = regexp.MustCompile(`^\s*(ls|pwd|cat|head|tail|wc|file|stat|du|df|which|whoami|date|cal|echo|printf|tree|find|grep|rg|sort|uniq|diff|printenv|uname|sw_vers|uptime|ps|top -l 1|lsof -i|node -v|node --version|npm -v|npm ls|npm view|npm outdated|python3? --version|pip3? (list|show)|go version|git (status|log|diff|remote -v|show|config --get|rev-parse|ls-files)|gh (repo (list|view)|pr (list|view|status|checks)|issue (list|view)|auth status|release (list|view)|run (list|view))|brew (list|search|info|outdated|--version|doctor)|mdfind|open -R)\b[^;&|<>` + "`" + `$]*$`)

// git branch / git tag / gh api user only count as looking when they just list
var readOnlyListing = regexp.MustCompile(`^\s*(git (branch|tag)(\s+(-a|-r|-v|-vv|-l|--list|--all|--show-current|--merged|--no-merged))*|gh api user)\s*$`)

// options that make an otherwise-looking command delete, run or write things
var changingArgs = regexp.MustCompile(`(^|\s)(-delete|-exec|-execdir|-ok|-okdir|-fprint0?|-fprintf|-fls|-o|--output)(\s|=|$)`)

// isReadOnly: one line, a looking-only command, and none of the options that change things
func isReadOnly(cmd string) bool {
	if strings.ContainsAny(cmd, "\n\r") {
		return false
	}
	if readOnlyListing.MatchString(cmd) {
		return true
	}
	return readOnly.MatchString(cmd) && !changingArgs.MatchString(cmd)
}

func checkCommand(cmd string) error {
	for _, n := range neverAllowed {
		if n.re.MatchString(cmd) {
			return fmt.Errorf("Spark AI won't run that, because %s. If you really need it, run it yourself in Terminal", n.why)
		}
	}
	return nil
}

// what a command will do, in plain words, for the approval card
func describe(cmd string) string {
	c := strings.TrimSpace(cmd)
	switch {
	case regexp.MustCompile(`\bbrew\s+install\s+--cask\b`).MatchString(c):
		return "Download and install an app"
	case regexp.MustCompile(`\bbrew\s+(install|upgrade)\b`).MatchString(c):
		return "Download and install a tool"
	case regexp.MustCompile(`\b(brew\s+uninstall|rm|trash)\b`).MatchString(c):
		return "Delete something"
	case regexp.MustCompile(`\bgh\s+repo\s+create\b`).MatchString(c):
		if strings.Contains(c, "--public") {
			return "Create a PUBLIC GitHub repository (anyone can see it)"
		}
		return "Create a GitHub repository"
	case regexp.MustCompile(`\bgit\s+push\b`).MatchString(c):
		return "Upload (push) code to GitHub"
	case regexp.MustCompile(`\bgh\s+(pr|issue|release)\s+create\b`).MatchString(c):
		return "Post something on GitHub"
	case regexp.MustCompile(`\b(npm|pnpm|yarn|bun)\s+(i|install|add)\b|\bpip3?\s+install\b`).MatchString(c):
		return "Download and install packages"
	case regexp.MustCompile(`\b(curl|wget)\b`).MatchString(c):
		return "Download from the internet"
	case regexp.MustCompile(`\bgit\s+(commit|add|init|checkout|switch|merge|rebase|reset)\b`).MatchString(c):
		return "Change a git project"
	case regexp.MustCompile(`^(mkdir|touch|cp|mv)\b`).MatchString(c):
		return "Create or move files"
	case regexp.MustCompile(`^open\b`).MatchString(c):
		return "Open an app, file or website"
	}
	return "Run a command"
}

// the folder a command runs in: the one asked for, a shared folder, or home
func workDir(folder string) (string, error) {
	if strings.TrimSpace(folder) == "" {
		if gs := Folders(); len(gs) > 0 {
			return gs[0].Path, nil
		}
		return home(), nil
	}
	p := strings.TrimSpace(folder)
	if strings.HasPrefix(p, "~/") || p == "~" {
		p = filepath.Join(home(), strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(home(), p)
	}
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		return "", fmt.Errorf("folder not found: %s", folder)
	}
	return p, nil
}

func shellCmd(ctx context.Context, cmd, dir string) *exec.Cmd {
	c := exec.CommandContext(ctx, "/bin/zsh", "-lc", cmd)
	c.Dir = dir
	c.Env = append(os.Environ(),
		"PATH=/opt/homebrew/bin:/opt/homebrew/sbin:/usr/local/bin:"+os.Getenv("PATH"),
		"HOMEBREW_NO_AUTO_UPDATE=1", "CI=1", "GIT_TERMINAL_PROMPT=0", "NO_COLOR=1", "TERM=dumb")
	c.Stdin = nil
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so the whole group can be stopped
	return c
}

const termOutMax = 20000

func trimOut(s string) string {
	s = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`).ReplaceAllString(s, "")
	if len(s) > termOutMax {
		return s[:termOutMax/4] + "\n…(cut)…\n" + s[len(s)-termOutMax*3/4:]
	}
	return s
}

// RunCommand runs one command (asking first unless it only looks at things)
func RunCommand(ctx context.Context, cmd, folder string) (string, error) {
	if err := checkCommand(cmd); err != nil {
		return "", err
	}
	dir, err := workDir(folder)
	if err != nil {
		return "", err
	}
	if !isReadOnly(cmd) && !Ask(ctx, "command", describe(cmd), cmd, tilde(dir)) {
		return "The user said no, so the command was not run. Ask them what they'd like instead.", nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	c := shellCmd(ctx, cmd, dir)
	var out bytes.Buffer
	c.Stdout, c.Stderr = &out, &out
	c.Cancel = func() error { return syscall.Kill(-c.Process.Pid, syscall.SIGTERM) }
	err = c.Run()
	res := trimOut(out.String())
	if ctx.Err() == context.DeadlineExceeded {
		return res + "\n(stopped after 2 minutes: use start_process for things that keep running)", nil
	}
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		return "", err
	}
	if strings.TrimSpace(res) == "" {
		res = "(no output)"
	}
	return fmt.Sprintf("%s\n(exit code %d, in %s)", res, code, tilde(dir)), nil
}

// ---- background processes (dev servers, watchers) ----------------------------------------

type process struct {
	ID      string    `json:"id"`
	Command string    `json:"command"`
	Folder  string    `json:"folder"`
	Started time.Time `json:"started"`
	Running bool      `json:"running"`
	mu      sync.Mutex
	out     []byte
	cmd     *exec.Cmd
}

func (p *process) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.out = append(p.out, b...)
	if len(p.out) > 200_000 { // keep the latest output
		p.out = p.out[len(p.out)-150_000:]
	}
	return len(b), nil
}

func (p *process) running() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Running
}

func (p *process) output() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return trimOut(string(p.out))
}

var (
	procsMu sync.Mutex
	procs   = map[string]*process{}
)

// StartProcess starts something that keeps running, after asking
func StartProcess(ctx context.Context, cmd, folder string) (string, error) {
	if err := checkCommand(cmd); err != nil {
		return "", err
	}
	dir, err := workDir(folder)
	if err != nil {
		return "", err
	}
	if !Ask(ctx, "server", "Start something that keeps running: "+describe(cmd), cmd, tilde(dir)) {
		return "The user said no, so nothing was started.", nil
	}
	b := make([]byte, 3)
	rand.Read(b)
	p := &process{ID: hex.EncodeToString(b), Command: cmd, Folder: tilde(dir), Started: time.Now(), Running: true}
	c := shellCmd(context.Background(), cmd, dir) // not tied to this chat message
	c.Stdout, c.Stderr = p, p
	if err := c.Start(); err != nil {
		return "", err
	}
	p.cmd = c
	procsMu.Lock()
	procs[p.ID] = p
	procsMu.Unlock()
	go func() {
		c.Wait()
		p.mu.Lock()
		p.Running = false
		p.mu.Unlock()
	}()
	time.Sleep(4 * time.Second) // give it a moment to print its address
	state := "running"
	if !p.running() {
		state = "already stopped"
	}
	url := regexp.MustCompile(`https?://(localhost|127\.0\.0\.1|0\.0\.0\.0)(:\d+)?[^\s]*`).FindString(p.output())
	if url != "" {
		url = "\nIt's at " + url
	}
	return fmt.Sprintf("Started process %s (%s) in %s.%s\nFirst output:\n%s\nUse process_output with id %s to see more, or stop_process to stop it.", p.ID, state, p.Folder, url, p.output(), p.ID), nil
}

func ProcessOutput(id string) (string, error) {
	procsMu.Lock()
	p := procs[id]
	procsMu.Unlock()
	if p == nil {
		return "", fmt.Errorf("no process %s. Running ones: %s", id, listProcs())
	}
	state := "running"
	if !p.running() {
		state = "stopped"
	}
	return fmt.Sprintf("Process %s (%s): %s\n%s", p.ID, state, p.Command, p.output()), nil
}

func StopProcess(id string) (string, error) {
	procsMu.Lock()
	p := procs[id]
	delete(procs, id)
	procsMu.Unlock()
	if p == nil {
		return "", fmt.Errorf("no process %s", id)
	}
	if p.running() && p.cmd != nil && p.cmd.Process != nil {
		syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
	}
	return "Stopped " + p.Command, nil
}

func listProcs() string {
	procsMu.Lock()
	defer procsMu.Unlock()
	var l []string
	for _, p := range procs {
		st := "running"
		if !p.running() {
			st = "stopped"
		}
		l = append(l, fmt.Sprintf("%s: %s (%s, in %s)", p.ID, p.Command, st, p.Folder))
	}
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, "\n")
}

// StopAllProcesses: when Spark AI quits
func StopAllProcesses() {
	procsMu.Lock()
	defer procsMu.Unlock()
	for _, p := range procs {
		if p.running() && p.cmd != nil && p.cmd.Process != nil {
			syscall.Kill(-p.cmd.Process.Pid, syscall.SIGTERM)
		}
	}
}

// TerminalTools: what the model gets when Terminal is on
func TerminalTools() []*Tool {
	return []*Tool{
		{name: "run_command", desc: "Run a command in the Mac's terminal (zsh) and get its output. Use for git, gh (GitHub), brew (install apps: 'brew install --cask <app>'), npm, python, making folders, etc. Commands that change things wait for the user's OK. Stops after 2 minutes; for servers use start_process.",
			params: map[string]string{"command": "The command, e.g. 'gh repo create my-site --private --clone'", "folder": "?Folder to run it in, e.g. '~/Documents/Projects/site' (default: the shared folder or home)"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				return RunCommand(ctx, fmt.Sprint(a["command"]), str2(a, "folder"))
			}},
		{name: "start_process", desc: "Start something that keeps running in the background, like a dev server ('npm run dev') or a watcher. Returns its id and first output (including its web address). Waits for the user's OK.",
			params: map[string]string{"command": "The command, e.g. 'npm run dev'", "folder": "?Project folder"},
			fn: func(ctx context.Context, a map[string]any) (string, error) {
				return StartProcess(ctx, fmt.Sprint(a["command"]), str2(a, "folder"))
			}},
		{name: "process_output", desc: "See the latest output of a background process started with start_process.",
			params: map[string]string{"id": "The process id"},
			fn: func(ctx context.Context, a map[string]any) (string, error) { return ProcessOutput(fmt.Sprint(a["id"])) }},
		{name: "stop_process", desc: "Stop a background process started with start_process.",
			params: map[string]string{"id": "The process id"},
			fn: func(ctx context.Context, a map[string]any) (string, error) { return StopProcess(fmt.Sprint(a["id"])) }},
	}
}

// str2: an optional argument ("" when missing), without str()'s guessing
func str2(a map[string]any, k string) string {
	if v, ok := a[k]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}
