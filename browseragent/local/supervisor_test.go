package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

type memConfig struct {
	meta      core.DaemonMeta
	ok        bool
	metaReads int
}

func (m *memConfig) ReadProxyServerConfig() (core.ProxyConfig, bool, error) {
	return core.ProxyConfig{}, false, nil
}
func (m *memConfig) ReadDaemonMeta(baseDir string) (core.DaemonMeta, bool, error) {
	m.metaReads++
	return m.meta, m.ok, nil
}

type supervisorControl struct {
	healthy     bool
	healthCalls int
}

func (c *supervisorControl) Health(ctx context.Context, baseURL string) (bool, error) {
	c.healthCalls++
	return c.healthy, nil
}
func (c *supervisorControl) CreateSession(ctx context.Context, baseURL string, req core.CreateSessionRequest) (core.CreateSessionResult, error) {
	return core.CreateSessionResult{}, nil
}
func (c *supervisorControl) GetSession(ctx context.Context, baseURL, sessionID string) (core.SessionSnapshot, error) {
	return core.SessionSnapshot{}, nil
}
func (c *supervisorControl) ListSessions(ctx context.Context, baseURL string) ([]core.SessionSnapshot, error) {
	return nil, nil
}
func (c *supervisorControl) DeleteSession(ctx context.Context, baseURL, sessionID string) (core.DeleteSessionOutcome, error) {
	return core.DeleteSessionOutcome{}, nil
}
func (c *supervisorControl) SubmitJob(ctx context.Context, baseURL string, req core.JobRequest) (core.JobResult, error) {
	return core.JobResult{}, nil
}
func (c *supervisorControl) FetchArtifact(ctx context.Context, artifactURL string) ([]byte, error) {
	return nil, nil
}
func (c *supervisorControl) DeleteHARCapture(ctx context.Context, baseURL, sessionID, captureID, token string) error {
	return nil
}

func TestLocalDaemonSupervisorReuse(t *testing.T) {
	cfg := &memConfig{ok: true, meta: core.DaemonMeta{PID: 42, Addr: "127.0.0.1:43761", BaseDir: "/b"}}
	ctrl := &supervisorControl{healthy: true}
	proc := &fakeProcess{alive: true}
	spawned := 0
	sup := &LocalDaemonSupervisor{
		Config: cfg, Control: ctrl, Clock: fakeClockAt(time.Unix(1, 0)), Process: proc,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error { spawned++; return nil },
	}
	meta, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{BaseDir: "/b", Addr: "127.0.0.1:43761"})
	if err != nil {
		t.Fatal(err)
	}
	if meta.PID != 42 || spawned != 0 {
		t.Fatalf("meta=%#v spawned=%d", meta, spawned)
	}
	if !sup.IsAlive(42) || proc.aliveCalls == 0 {
		t.Fatal("IsAlive did not delegate")
	}
}

func TestLocalDaemonSupervisorSpawnsWhenMissing(t *testing.T) {
	cfg := &memConfig{}
	ctrl := &supervisorControl{healthy: true}
	clock := fakeClockAt(time.Unix(1, 0))
	spawned := 0
	sup := &LocalDaemonSupervisor{
		Config: cfg, Control: ctrl, Clock: clock,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error {
			spawned++
			if req.BaseDir != "/b" || req.Addr != "127.0.0.1:43761" {
				t.Fatalf("spawn req = %#v", req)
			}
			cfg.meta = core.DaemonMeta{PID: 7, Addr: req.Addr, BaseDir: req.BaseDir}
			cfg.ok = true
			return nil
		},
	}
	meta, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{BaseDir: "/b", Addr: "127.0.0.1:43761"})
	if err != nil {
		t.Fatal(err)
	}
	if spawned != 1 || meta.PID != 7 || ctrl.healthCalls == 0 {
		t.Fatalf("spawned=%d meta=%#v healthCalls=%d", spawned, meta, ctrl.healthCalls)
	}
}

func TestLocalDaemonSupervisorTimeoutUsesClock(t *testing.T) {
	cfg := &memConfig{}
	ctrl := &supervisorControl{healthy: false}
	clock := fakeClockAt(time.Unix(1, 0))
	sup := &LocalDaemonSupervisor{
		Config: cfg, Control: ctrl, Clock: clock,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error { return nil },
	}
	_, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{BaseDir: "/b", Addr: "127.0.0.1:39999", Timeout: 200 * time.Millisecond})
	if err == nil {
		t.Fatal("want timeout error")
	}
	if clock.afters == 0 {
		t.Fatal("wait did not use Clock.After")
	}
}

func TestLocalDaemonSupervisorKill(t *testing.T) {
	base := t.TempDir()
	metaPath := filepath.Join(base, "server.json")
	if err := os.WriteFile(metaPath, []byte(`{"pid":5}`), 0o644); err != nil {
		t.Fatal(err)
	}
	proc := &fakeProcess{alive: true}
	// alive flips after kill via a local wrapper
	sup := &LocalDaemonSupervisor{
		Clock:   fakeClockAt(time.Unix(1, 0)),
		Process: proc,
	}
	meta := core.DaemonMeta{PID: 5, BaseDir: base}
	if err := sup.Kill(context.Background(), meta); err != nil {
		t.Fatal(err)
	}
	if proc.killCalls != 1 {
		t.Fatalf("kill calls = %d", proc.killCalls)
	}
	if _, err := os.Stat(metaPath); !os.IsNotExist(err) {
		t.Fatalf("server.json should be removed: %v", err)
	}
}

func TestLocalDaemonSupervisorUpgradeKillsAndRespawns(t *testing.T) {
	cfg := &memConfig{ok: true, meta: core.DaemonMeta{PID: 42, Addr: "127.0.0.1:43761", BaseDir: "/b", DaemonVersion: "1.0.0"}}
	ctrl := &supervisorControl{healthy: true}
	proc := &fakeProcess{alive: true}
	spawned := 0
	clock := fakeClockAt(time.Unix(1, 0))
	sup := &LocalDaemonSupervisor{
		Config: cfg, Control: ctrl, Clock: clock, Process: proc,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error { spawned++; return nil },
	}
	_, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{BaseDir: "/b", Addr: "127.0.0.1:43761", ClientVersion: "2.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	if spawned != 1 || proc.killCalls != 1 || clock.afters == 0 {
		t.Fatalf("spawned=%d kill=%d afters=%d", spawned, proc.killCalls, clock.afters)
	}
}
