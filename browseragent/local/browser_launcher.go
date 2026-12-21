package local

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

const (
	EnvChromePath  = "BROWSER_AGENT_CHROME_PATH"
	EnvFirefoxPath = "BROWSER_AGENT_FIREFOX_PATH"
)

// LocalBrowserLauncher implements core.BrowserLauncher by launching local
// browser processes only when methods are called.
type LocalBrowserLauncher struct {
	Env    core.Environment
	Exec   ExecRunner
	Home   string
	GOOS   string
	pathOK func(string) bool
	execFn func(ctx context.Context, name string, args []string) error

	openChromeHook  func(sessionURL, extensionInstallPath string) error
	openFirefoxHook func(sessionURL string) error
	openWakeupHook  func(extensionInstallPath string) error
}

func (l *LocalBrowserLauncher) goos() string {
	if strings.TrimSpace(l.GOOS) != "" {
		return l.GOOS
	}
	return runtime.GOOS
}

func (l *LocalBrowserLauncher) runner() ExecRunner {
	if l.Exec != nil {
		return l.Exec
	}
	return OSExecRunner{}
}

func (l *LocalBrowserLauncher) exists(path string) bool {
	if l.pathOK != nil {
		return l.pathOK(path)
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func (l *LocalBrowserLauncher) homeDir() (string, error) {
	if strings.TrimSpace(l.Home) != "" {
		return strings.TrimSpace(l.Home), nil
	}
	if l.Env != nil {
		return l.Env.HomeDir()
	}
	return os.UserHomeDir()
}

func (l *LocalBrowserLauncher) getenv(key string) string {
	if l.Env != nil {
		v, _ := l.Env.LookupEnv(key)
		return v
	}
	return os.Getenv(key)
}

type browserSpec struct {
	envKey      string
	label       string
	pathNames   []string
	darwinRel   string
	windowsRels []string
}

func (l *LocalBrowserLauncher) resolveBinary(spec browserSpec) (string, error) {
	if p := strings.TrimSpace(l.getenv(spec.envKey)); p != "" {
		if l.exists(p) {
			return p, nil
		}
		return "", fmt.Errorf("%s binary from %s not found: %s", spec.label, spec.envKey, p)
	}
	runner := l.runner()
	for _, name := range spec.pathNames {
		if p, err := runner.LookPath(name); err == nil && strings.TrimSpace(p) != "" {
			return p, nil
		}
	}
	home, herr := l.homeDir()
	switch l.goos() {
	case "darwin":
		candidates := []string{}
		if herr == nil && home != "" {
			candidates = append(candidates, filepath.Join(home, "Applications", spec.darwinRel))
		}
		candidates = append(candidates, filepath.Join("/Applications", spec.darwinRel))
		for _, p := range candidates {
			if l.exists(p) {
				return p, nil
			}
		}
	case "windows":
		for _, envKey := range []string{"PROGRAMFILES", "PROGRAMFILES(X86)", "LOCALAPPDATA"} {
			if dir := strings.TrimSpace(l.getenv(envKey)); dir != "" {
				for _, rel := range spec.windowsRels {
					p := filepath.Join(dir, rel)
					if l.exists(p) {
						return p, nil
					}
				}
			}
		}
	}
	return "", fmt.Errorf("%s binary not found", spec.label)
}

func (l *LocalBrowserLauncher) start(ctx context.Context, name string, args []string) error {
	if l.execFn != nil {
		return l.execFn(ctx, name, args)
	}
	return l.runner().Start(ctx, name, args)
}

func (l *LocalBrowserLauncher) launchWithFallback(ctx context.Context, spec browserSpec, appName, startName string, args []string) error {
	bin, err := l.resolveBinary(spec)
	if err == nil && strings.TrimSpace(bin) != "" {
		return l.start(ctx, bin, args)
	}
	switch l.goos() {
	case "darwin":
		cmdArgs := append([]string{"-na", appName, "--args"}, args...)
		return l.start(ctx, "open", cmdArgs)
	case "windows":
		if strings.TrimSpace(startName) == "" {
			startName = strings.ToLower(spec.label)
		}
		cmdArgs := append([]string{"/c", "start", startName}, args...)
		return l.start(ctx, "cmd", cmdArgs)
	default:
		if err != nil {
			return err
		}
		return fmt.Errorf("%s binary not found", spec.label)
	}
}

var chromeSpec = browserSpec{
	envKey:      EnvChromePath,
	label:       "Chrome",
	pathNames:   []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser", "chrome"},
	darwinRel:   "Google Chrome.app/Contents/MacOS/Google Chrome",
	windowsRels: []string{`Google\Chrome\Application\chrome.exe`},
}

var firefoxSpec = browserSpec{
	envKey:      EnvFirefoxPath,
	label:       "Firefox",
	pathNames:   []string{"firefox", "firefox-esr", "firefox-bin"},
	darwinRel:   "Firefox.app/Contents/MacOS/firefox",
	windowsRels: []string{`Mozilla Firefox\firefox.exe`},
}

func (l *LocalBrowserLauncher) OpenChrome(ctx context.Context, req core.BrowserOpenRequest) error {
	sessionURL := strings.TrimSpace(req.SessionURL)
	if sessionURL == "" {
		return fmt.Errorf("open chrome: empty session URL")
	}
	if l.openChromeHook != nil {
		return l.openChromeHook(sessionURL, req.ExtensionInstallPath)
	}
	if req.AdhocBrowserProfile {
		dataDir := strings.TrimSpace(req.AdhocDataDir)
		if dataDir == "" {
			dataDir = filepath.Join(os.TempDir(), "browser-agent-adhoc-"+adhocSessionID(sessionURL), "data")
		}
		extPath := strings.TrimSpace(req.ExtensionInstallPath)
		if extPath == "" {
			return fmt.Errorf("open adhoc chrome: empty extension path")
		}
		if err := os.MkdirAll(dataDir, 0o755); err != nil {
			return fmt.Errorf("open adhoc chrome: mkdir data dir: %w", err)
		}
		args := BuildManagedChromeArgs(dataDir, extPath, sessionURL)
		return l.launchWithFallback(ctx, chromeSpec, "Google Chrome", "chrome", args)
	}
	args := BuildChromeArgs(sessionURL, req.ExtensionInstallPath)
	return l.launchWithFallback(ctx, chromeSpec, "Google Chrome", "chrome", args)
}

func adhocSessionID(sessionURL string) string {
	u, err := url.Parse(sessionURL)
	if err != nil {
		return "unknown"
	}
	id := strings.TrimSpace(u.Query().Get("session"))
	if id == "" {
		return "unknown"
	}
	return id
}

func (l *LocalBrowserLauncher) OpenFirefox(ctx context.Context, req core.BrowserOpenRequest) error {
	if l.openFirefoxHook != nil {
		return l.openFirefoxHook(strings.TrimSpace(req.SessionURL))
	}
	args := BuildFirefoxOpenArgs(req.SessionURL)
	return l.launchWithFallback(ctx, firefoxSpec, "Firefox", "firefox", args)
}

func (l *LocalBrowserLauncher) extensionID(installPath string) string {
	p := filepath.Clean(strings.TrimSpace(installPath))
	if p == "" || p == "." {
		return ""
	}
	if l.Env != nil {
		if abs, err := l.Env.AbsPath(p); err == nil && abs != "" {
			p = abs
		}
	} else if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	p = strings.TrimRight(p, string(filepath.Separator))
	sum := sha256.Sum256([]byte(p))
	var b strings.Builder
	b.Grow(32)
	for i := 0; i < 16; i++ {
		b.WriteByte('a' + (sum[i] >> 4))
		b.WriteByte('a' + (sum[i] & 0x0f))
	}
	return b.String()
}

func (l *LocalBrowserLauncher) OpenWakeupTab(ctx context.Context, req core.BrowserOpenRequest) error {
	if l.openWakeupHook != nil {
		return l.openWakeupHook(req.ExtensionInstallPath)
	}
	installPath := strings.TrimSpace(req.ExtensionInstallPath)
	id := l.extensionID(installPath)
	if id == "" {
		return fmt.Errorf("open extension wakeup: empty extension id (path %q)", installPath)
	}
	wakeupURL := "chrome-extension://" + id + "/wakeup.html"
	if l.goos() == "darwin" {
		script := osascriptBackgroundTab(wakeupURL)
		if _, err := l.runner().Run(ctx, "osascript", "-e", script); err == nil {
			return nil
		}
	}
	return l.launchWithFallback(ctx, chromeSpec, "Google Chrome", "chrome", []string{wakeupURL})
}

func osascriptBackgroundTab(pageURL string) string {
	escaped := strings.ReplaceAll(pageURL, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `
tell application "Google Chrome"
  if (count of windows) = 0 then
    make new window
  end if
  tell front window
    set prevIndex to active tab index
    make new tab with properties {URL:"` + escaped + `"}
    try
      set active tab index to prevIndex
    end try
  end tell
end tell`
}
