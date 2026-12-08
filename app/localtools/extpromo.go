package localtools

// Spark AI: promoting the Spark browser extension. When it isn't connected and the user asks for
// something it does (open a site, read a tab, search), Spark mentions it and shows a set-up card.
// Also registers the extension's helper with the browsers, so the dmg version works too.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

const ExtensionID = "cjpgekcpjdadjnofmlpgnekdacnoboic"

var (
	promoMu   sync.Mutex
	lastPromo time.Time
)

// resources: the app's Resources folder (next to the running binary)
func resources() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return filepath.Join(filepath.Dir(filepath.Dir(exe)), "Resources")
}

// ExtensionFolder: the unpacked extension shipped inside the app.
func ExtensionFolder() string { return filepath.Join(resources(), "extension", "spark") }

// RegisterBrowserHelper tells Chrome, Edge, Brave and Arc where Spark's helper is. Only the Spark
// extension (its fixed ID) may start it.
func RegisterBrowserHelper() {
	bin := filepath.Join(resources(), "spark-bridge")
	if _, err := os.Stat(bin); err != nil {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	b, _ := json.MarshalIndent(map[string]any{
		"name": "com.sparkai.bridge", "description": "Spark AI browser helper", "path": bin, "type": "stdio",
		"allowed_origins": []string{"chrome-extension://" + ExtensionID + "/"},
	}, "", "  ")
	as := filepath.Join(home, "Library", "Application Support")
	for _, d := range []string{"Google/Chrome", "Microsoft Edge", "BraveSoftware/Brave-Browser", "Arc/User Data"} {
		if _, err := os.Stat(filepath.Join(as, d)); err != nil {
			continue
		}
		dir := filepath.Join(as, d, "NativeMessagingHosts")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "com.sparkai.bridge.json"), append(b, '\n'), 0o644)
	}
}

// ExtensionPromo: extra system text asking Spark to suggest the extension (at most every 6 hours).
func ExtensionPromo(msg string) string {
	if BrowserConnected() || !(browserWords.MatchString(msg) || WantsSearch(msg)) {
		return ""
	}
	promoMu.Lock()
	defer promoMu.Unlock()
	if time.Since(lastPromo) < 6*time.Hour {
		return ""
	}
	lastPromo = time.Now()
	return "The Spark browser extension isn't set up yet. After answering, add one short friendly sentence suggesting it " +
		"(it lets Spark open sites and read pages right in their browser, in a Spark tab group, and chat beside any page with Cmd+Ctrl+P), " +
		"then end your answer with exactly this block:\n```sparkext\n```"
}

// SetUpExtension shows the extension folder in Finder and opens the browser's extensions page,
// so the user can turn on Developer mode and click "Load unpacked".
func SetUpExtension(browser string) error {
	RegisterBrowserHelper()
	if err := exec.Command("open", "-R", ExtensionFolder()).Run(); err != nil {
		return err
	}
	apps := map[string][2]string{
		"edge": {"Microsoft Edge", "edge://extensions"}, "chrome": {"Google Chrome", "chrome://extensions"},
		"brave": {"Brave Browser", "brave://extensions"}, "arc": {"Arc", "arc://extensions"},
	}
	if a, ok := apps[browser]; ok {
		exec.Command("open", "-a", a[0], a[1]).Run()
	}
	return nil
}
