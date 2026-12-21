package local

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

func TestLocalBrowserLauncher(t *testing.T) {
	env := &countingEnv{home: "/home/u", vals: map[string]string{
		EnvChromePath:  "/fake/chrome",
		EnvFirefoxPath: "/fake/firefox",
	}}
	exec := &fakeExec{lookPathErr: os.ErrNotExist}
	l := &LocalBrowserLauncher{Env: env, Exec: exec, Home: "/home/u", GOOS: "linux", pathOK: func(p string) bool { return true }}
	if exec.lookPathCalls != 0 {
		t.Fatal("constructor called exec")
	}
	if err := l.OpenChrome(context.Background(), core.BrowserOpenRequest{SessionURL: "http://x/go?session=s1"}); err != nil {
		t.Fatal(err)
	}
	if len(exec.startCalls) != 1 || !strings.Contains(exec.startCalls[0], "/fake/chrome --new-window http://x/go?session=s1") {
		t.Fatalf("chrome start = %v", exec.startCalls)
	}
	exec.startCalls = nil
	adhocDir := filepath.Join(t.TempDir(), "adhoc-data")
	if err := l.OpenChrome(context.Background(), core.BrowserOpenRequest{
		SessionURL: "http://x/go?session=s1", ExtensionInstallPath: "/ext/path",
		AdhocBrowserProfile: true, AdhocDataDir: adhocDir,
	}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(adhocDir); err != nil || !st.IsDir() {
		t.Fatalf("adhoc dir not created: %v", err)
	}
	if len(exec.startCalls) != 1 || !strings.Contains(exec.startCalls[0], "--user-data-dir="+adhocDir) || !strings.Contains(exec.startCalls[0], "--load-extension=/ext/path") {
		t.Fatalf("adhoc start = %v", exec.startCalls)
	}
	exec.startCalls = nil
	if err := l.OpenFirefox(context.Background(), core.BrowserOpenRequest{SessionURL: "http://x/go?session=s2"}); err != nil {
		t.Fatal(err)
	}
	if len(exec.startCalls) != 1 || !strings.Contains(exec.startCalls[0], "/fake/firefox -new-window http://x/go?session=s2") {
		t.Fatalf("firefox start = %v", exec.startCalls)
	}
	exec.startCalls = nil
	if err := l.OpenWakeupTab(context.Background(), core.BrowserOpenRequest{ExtensionInstallPath: "/abs/ext/path"}); err != nil {
		t.Fatal(err)
	}
	if len(exec.startCalls) != 1 || !strings.Contains(exec.startCalls[0], "chrome-extension://") || !strings.Contains(exec.startCalls[0], "/wakeup.html") {
		t.Fatalf("wakeup start = %v", exec.startCalls)
	}
}

func TestLocalBrowserLauncherResolveErrors(t *testing.T) {
	env := &countingEnv{home: "/home/u", vals: map[string]string{EnvChromePath: "/missing"}}
	l := &LocalBrowserLauncher{Env: env, Exec: &fakeExec{}, GOOS: "linux", pathOK: func(string) bool { return false }}
	if err := l.OpenChrome(context.Background(), core.BrowserOpenRequest{SessionURL: "http://x"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("want missing chrome error, got %v", err)
	}
	if err := l.OpenChrome(context.Background(), core.BrowserOpenRequest{}); err == nil {
		t.Fatal("want empty URL error")
	}
	// No env path, lookPath misses, linux -> not found.
	l2 := &LocalBrowserLauncher{Env: &countingEnv{home: "/h"}, Exec: &fakeExec{lookPathErr: os.ErrNotExist}, GOOS: "linux", pathOK: func(string) bool { return false }}
	if err := l2.OpenFirefox(context.Background(), core.BrowserOpenRequest{SessionURL: "http://x"}); err == nil {
		t.Fatal("want firefox not found")
	}
	// macOS fallback uses open -na.
	exec := &fakeExec{lookPathErr: os.ErrNotExist}
	l3 := &LocalBrowserLauncher{Env: &countingEnv{home: "/h"}, Exec: exec, GOOS: "darwin", pathOK: func(string) bool { return false }}
	if err := l3.OpenChrome(context.Background(), core.BrowserOpenRequest{SessionURL: "http://x"}); err != nil {
		t.Fatal(err)
	}
	if len(exec.startCalls) != 1 || !strings.HasPrefix(exec.startCalls[0], "open -na") {
		t.Fatalf("darwin fallback = %v", exec.startCalls)
	}
}

func TestLocalExtensionProvider(t *testing.T) {
	home := t.TempDir()
	assets := &fakeAssetSource{
		version: "1.0.0",
		files: map[string][]byte{
			"manifest.json": validManifestBytes(),
			"app.js":        []byte("console.log(1)"),
		},
		xpi:        []byte("xpi-data"),
		xpiVersion: "2.0.0",
		xpiOK:      true,
	}
	provider := &LocalExtensionProvider{Env: &countingEnv{home: home}, Assets: assets, Home: home}
	if assets.chromeCalls+assets.firefoxCalls != 0 {
		t.Fatal("constructor touched assets")
	}
	dest, err := provider.EnsureExtension(context.Background(), core.ExtensionEnsureRequest{Browser: "chrome", Home: home})
	if err != nil {
		t.Fatal(err)
	}
	wantDest := filepath.Join(home, ".browser-agent", "managed-chrome", "extensions", "browser-agent", "1.0.0")
	if dest != wantDest {
		t.Fatalf("dest = %q want %q", dest, wantDest)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "app.js")); err != nil || string(data) != "console.log(1)" {
		t.Fatalf("extracted file = %q err=%v", data, err)
	}
	if assets.chromeCalls != 1 || assets.firefoxCalls != 0 {
		t.Fatalf("asset calls = %+v", assets)
	}
	xpi, err := provider.FirefoxXPIPath(context.Background(), home)
	if err != nil {
		t.Fatal(err)
	}
	wantXPI := filepath.Join(home, ".browser-agent", "extensions", "browser-agent-firefox", "2.0.0", "browser-agent.xpi")
	if xpi != wantXPI {
		t.Fatalf("xpi path = %q want %q", xpi, wantXPI)
	}
	if data, err := os.ReadFile(xpi); err != nil || string(data) != "xpi-data" {
		t.Fatalf("xpi data = %q err=%v", data, err)
	}
	if assets.firefoxCalls != 1 {
		t.Fatalf("firefox calls = %d", assets.firefoxCalls)
	}
	if _, err := provider.EnsureExtension(context.Background(), core.ExtensionEnsureRequest{Browser: "firefox", Home: home}); err != nil {
		t.Fatal(err)
	}

	bad := &LocalExtensionProvider{Assets: &fakeAssetSource{files: map[string][]byte{"manifest.json": []byte(`{"version":"1"}`)}}, Home: t.TempDir()}
	if _, err := bad.EnsureExtension(context.Background(), core.ExtensionEnsureRequest{Browser: "chrome"}); err == nil || !strings.Contains(err.Error(), "permission") {
		t.Fatalf("invalid manifest error = %v", err)
	}
	if _, err := (&LocalExtensionProvider{Home: t.TempDir()}).EnsureExtension(context.Background(), core.ExtensionEnsureRequest{}); err == nil {
		t.Fatal("want missing assets error")
	}
}

func TestLocalLogStores(t *testing.T) {
	now := time.Date(2023, 11, 14, 22, 13, 20, 123, time.UTC)
	clock := fakeClockAt(now)
	base := t.TempDir()
	s := &FileSessionLogStore{Clock: clock}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatal("constructor created files")
	}
	if err := s.Append(context.Background(), base, "sess-1", "warn", "hello", map[string]any{"a": 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.Append(context.Background(), base, "sess-1", "", "second", nil); err != nil {
		t.Fatal(err)
	}
	lines, err := s.ReadLines(context.Background(), base, "sess-1", 1)
	if err != nil || len(lines) != 1 || !strings.Contains(lines[0], `"msg":"second"`) || !strings.Contains(lines[0], `"level":"info"`) {
		t.Fatalf("lines = %v err=%v", lines, err)
	}
	if !strings.Contains(lines[0], `"ts":"2023-11-14T22:13:20.000000123Z"`) {
		t.Fatalf("ts = %v", lines[0])
	}
	if ok, err := s.DirExists(context.Background(), base, "sess-1"); err != nil || !ok {
		t.Fatalf("dir exists = %v %v", ok, err)
	}
	if ok, _ := s.DirExists(context.Background(), base, "missing"); ok {
		t.Fatal("missing dir should be false")
	}
	if lines, err := s.ReadLines(context.Background(), base, "missing", 0); err != nil || len(lines) != 0 {
		t.Fatalf("missing lines = %v err=%v", lines, err)
	}

	ext := &FileExtensionLogStore{Clock: clock}
	if entries, _ := os.ReadDir(base); len(entries) != 1 {
		t.Fatalf("expected only sessions dir, got %v", entries)
	}
	if err := ext.Append(context.Background(), base, core.ExtensionLogEvent{Browser: "ff", Msg: "hi", Detail: map[string]any{"k": "v"}}); err != nil {
		t.Fatal(err)
	}
	extLines, err := ext.ReadLines(context.Background(), base, "firefox", 0)
	if err != nil || len(extLines) != 1 || !strings.Contains(extLines[0], `"browser":"firefox"`) || !strings.Contains(extLines[0], `"source":"extension"`) {
		t.Fatalf("ext lines = %v err=%v", extLines, err)
	}
	if err := ext.Append(context.Background(), base, core.ExtensionLogEvent{}); err == nil {
		t.Fatal("want empty msg error")
	}
}

func TestFileHARStore(t *testing.T) {
	clock := fakeClockAt(time.Unix(1700000000, 0))
	store := &FileHARStore{Clock: clock}
	base := t.TempDir()
	out := filepath.Join(base, "export")
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatal("constructor created files")
	}
	if err := store.Preflight(context.Background(), out, "sess-1", true); err != nil {
		t.Fatal(err)
	}
	if entries, _ := os.ReadDir(base); len(entries) != 0 {
		t.Fatalf("preflight left files in parent: %v", entries)
	}
	if err := store.WriteArtifact(context.Background(), out, 1, "tab-1-a.har", []byte("har")); err != nil {
		t.Fatal(err)
	}
	manifest := core.HARManifest{SchemaVersion: 1, SessionID: "sess-1", CaptureID: "c1", Browser: "chrome", TabCount: 1}
	if err := store.WriteManifest(context.Background(), out, manifest); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(context.Background(), out, "sess-1", true); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(out, "tab-1-a.har")); err != nil || string(data) != "har" {
		t.Fatalf("published artifact = %q err=%v", data, err)
	}
	raw, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil || !strings.Contains(string(raw), `"session_id": "sess-1"`) {
		t.Fatalf("manifest = %q err=%v", raw, err)
	}
	// Replacing an owned output directory is allowed.
	if err := store.Preflight(context.Background(), out, "sess-1", false); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteArtifact(context.Background(), out, 2, "tab-2-b.har", []byte("har2")); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteManifest(context.Background(), out, core.HARManifest{SchemaVersion: 1, SessionID: "sess-1", CaptureID: "c2", Browser: "chrome"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Publish(context.Background(), out, "sess-1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "tab-2-b.har")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "tab-1-a.har")); !os.IsNotExist(err) {
		t.Fatal("old artifact should be replaced")
	}
	// Refuse non-empty unrelated directory.
	unrelated := filepath.Join(base, "unrelated")
	if err := os.MkdirAll(unrelated, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unrelated, "manifest.json"), []byte(`{"schema_version":1,"session_id":"other"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := store.Preflight(context.Background(), unrelated, "sess-1", false); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatalf("want refuse error, got %v", err)
	}
	// Publish without staged content errors.
	if err := store.Publish(context.Background(), filepath.Join(base, "nothing"), "sess-1", true); err == nil {
		t.Fatal("want no stage error")
	}
	// Manifest parser sanity via core helper.
	raw, _ = json.Marshal(manifest)
	if !strings.Contains(string(raw), "schema_version") {
		t.Fatal("bad manifest json")
	}
}
