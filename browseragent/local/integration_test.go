package local

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

type integrationControl struct {
	supervisorControl
}

func (c *integrationControl) CreateSession(ctx context.Context, baseURL string, req core.CreateSessionRequest) (core.CreateSessionResult, error) {
	id := req.SessionID
	if id == "" {
		id = "sess-abc123"
	}
	return core.CreateSessionResult{SessionID: id, SessionURL: "http://127.0.0.1:43761/go?session=" + id}, nil
}
func (c *integrationControl) GetSession(ctx context.Context, baseURL, sessionID string) (core.SessionSnapshot, error) {
	return core.SessionSnapshot{SessionID: sessionID, Extension: core.SessionExtension{Connected: true, SupportsBrowserAgent: true}}, nil
}
func (c *integrationControl) ListSessions(ctx context.Context, baseURL string) ([]core.SessionSnapshot, error) {
	return []core.SessionSnapshot{}, nil
}
func (c *integrationControl) DeleteSession(ctx context.Context, baseURL, sessionID string) (core.DeleteSessionOutcome, error) {
	return core.DeleteSessionOutcome{Status: 204}, nil
}
func (c *integrationControl) SubmitJob(ctx context.Context, baseURL string, req core.JobRequest) (core.JobResult, error) {
	return core.JobResult{JobID: "j1", OK: true}, nil
}

type integrationSupervisor struct{}

func (integrationSupervisor) Ensure(ctx context.Context, req core.EnsureDaemonRequest) (core.DaemonMeta, error) {
	return core.DaemonMeta{PID: 1, Addr: "127.0.0.1:43761", BaseURL: "http://127.0.0.1:43761", BaseDir: req.BaseDir}, nil
}
func (integrationSupervisor) Kill(ctx context.Context, meta core.DaemonMeta) error { return nil }
func (integrationSupervisor) IsAlive(pid int) bool                                 { return true }

func TestLocalDepsIntegrateWithCoreService(t *testing.T) {
	home := t.TempDir()
	base := filepath.Join(home, ".tmp", "browser-agent")
	env := &countingEnv{home: home, vals: map[string]string{}}
	exec := &fakeExec{lookPathPath: "/fake/chrome"}
	assets := &fakeAssetSource{version: "1.0.0", files: map[string][]byte{
		"manifest.json": validManifestBytes(),
		"app.js":        []byte("ok"),
	}}
	clock := fakeClockAt(time.Unix(1700000000, 0))
	l := New(Options{Env: env, Clock: clock, ExecRunner: exec, AssetSource: assets, Home: home, BaseDir: base})
	deps := l.Deps()
	if deps.Env == nil || deps.Config == nil || deps.Clock == nil || deps.IDs == nil ||
		deps.Control == nil || deps.Supervisor == nil || deps.Browser == nil ||
		deps.Extensions == nil || deps.SessionLogs == nil || deps.ExtLogs == nil || deps.HAR == nil {
		t.Fatalf("Deps has nil fields: %#v", deps)
	}
	ctrl := &integrationControl{supervisorControl{healthy: true}}
	deps.Control = ctrl
	deps.Supervisor = integrationSupervisor{}
	svc := core.NewService(deps)

	res, err := svc.SessionNew(context.Background(), core.SessionNewRequest{BaseDir: base, NoWait: true})
	if err != nil {
		t.Fatal(err)
	}
	if res.SessionID != "sess-abc123" || res.Browser != "chrome" {
		t.Fatalf("result = %#v", res)
	}
	extFile := filepath.Join(home, ".browser-agent", "managed-chrome", "extensions", "browser-agent", "1.0.0", "app.js")
	if data, err := os.ReadFile(extFile); err != nil || string(data) != "ok" {
		t.Fatalf("extension file = %q err=%v", data, err)
	}
	if len(exec.startCalls) != 1 || !strings.Contains(exec.startCalls[0], "/fake/chrome") {
		t.Fatalf("browser start = %v", exec.startCalls)
	}
	logPath := filepath.Join(base, "sessions", "sess-abc123", "log.jsonl")
	if data, err := os.ReadFile(logPath); err != nil || !strings.Contains(string(data), "chrome_open") {
		t.Fatalf("session log = %q err=%v", data, err)
	}
	logs, err := svc.SessionLogs(context.Background(), core.SessionLogRequest{BaseDir: base, SessionID: "sess-abc123"})
	if err != nil || len(logs.Lines) == 0 {
		t.Fatalf("SessionLogs = %#v err=%v", logs, err)
	}
	if err := deps.ExtLogs.Append(context.Background(), base, core.ExtensionLogEvent{Msg: "ext"}); err != nil {
		t.Fatal(err)
	}
	extLogs, err := svc.ExtensionLogs(context.Background(), core.ExtensionLogRequest{BaseDir: base})
	if err != nil || len(extLogs.Lines) != 1 {
		t.Fatalf("ExtensionLogs = %#v err=%v", extLogs, err)
	}
}
