package local

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

type foreignControl struct {
	supervisorControl
	daemon        core.DaemonHealth
	sessions      []core.SessionSnapshot
	instances     []string
	daemonCalls   int
	instanceCalls int
}

func (c *foreignControl) Health(ctx context.Context, baseURL string) (bool, error) {
	c.healthCalls++
	return c.daemon.OK, nil
}
func (c *foreignControl) DaemonHealth(ctx context.Context, baseURL string) (core.DaemonHealth, error) {
	c.daemonCalls++
	return c.daemon, nil
}
func (c *foreignControl) ListSessions(ctx context.Context, baseURL string) ([]core.SessionSnapshot, error) {
	return c.sessions, nil
}
func (c *foreignControl) ListExtensionConnections(ctx context.Context, baseURL string) ([]string, error) {
	c.instanceCalls++
	return c.instances, nil
}

type recordingExec struct {
	calls []string
	run   func(name string, args []string) error
}

func (e *recordingExec) LookPath(file string) (string, error) { return "", errors.New("not used") }
func (e *recordingExec) Start(ctx context.Context, name string, args []string) error {
	return nil
}
func (e *recordingExec) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	e.calls = append(e.calls, name+" "+strings.Join(args, " "))
	if e.run != nil {
		return nil, e.run(name, args)
	}
	return nil, nil
}

func TestLocalDaemonSupervisorReportsForeignDaemon(t *testing.T) {
	cfg := &memConfig{}
	ctrl := &foreignControl{daemon: core.DaemonHealth{
		OK: true, Product: core.ProductName, BaseDir: "/tmp/foreign-browser-agent", DaemonVersion: "1.0.30",
	}}
	spawned := 0
	sup := &LocalDaemonSupervisor{
		Env:     &countingEnv{},
		Config:  cfg,
		Control: ctrl,
		Clock:   fakeClockAt(time.Unix(1, 0)),
		SpawnFn: func(ctx context.Context, req SpawnRequest) error {
			spawned++
			return nil
		},
	}
	_, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{BaseDir: "/b", Addr: "127.0.0.1:43761"})
	var foreign *core.ForeignDaemonError
	if !errors.As(err, &foreign) {
		t.Fatalf("error = %v", err)
	}
	if foreign.BaseDir != "/tmp/foreign-browser-agent" || foreign.TakeoverRefused {
		t.Fatalf("foreign = %#v", foreign)
	}
	if spawned != 0 {
		t.Fatalf("spawned = %d", spawned)
	}
	for _, want := range []string{
		"control port 127.0.0.1:43761 is in use by another browser-agent daemon",
		"base_dir=/tmp/foreign-browser-agent",
		"--takeover-foreign-daemon",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestLocalDaemonSupervisorTakesOverIdleForeignDaemon(t *testing.T) {
	cfg := &memConfig{}
	ctrl := &foreignControl{daemon: core.DaemonHealth{
		OK: true, Product: core.ProductName, BaseDir: "/tmp/foreign-browser-agent",
	}}
	exec := &recordingExec{run: func(name string, args []string) error {
		// The CLI stop removed the old daemon.
		ctrl.daemon.OK = false
		return nil
	}}
	spawned := 0
	sup := &LocalDaemonSupervisor{
		Env:     &countingEnv{},
		Config:  cfg,
		Control: ctrl,
		Clock:   fakeClockAt(time.Unix(1, 0)),
		Exec:    exec,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error {
			spawned++
			cfg.meta = core.DaemonMeta{PID: 7, Addr: req.Addr, BaseDir: req.BaseDir, BaseURL: req.BaseURL}
			cfg.ok = true
			ctrl.daemon = core.DaemonHealth{OK: true, Product: core.ProductName, BaseDir: req.BaseDir}
			return nil
		},
	}
	meta, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{
		BaseDir:               "/b",
		Addr:                  "127.0.0.1:43761",
		TakeoverForeignDaemon: true,
	})
	if err != nil {
		t.Fatalf("Ensure = %v", err)
	}
	if meta.PID != 7 || spawned != 1 {
		t.Fatalf("meta=%#v spawned=%d", meta, spawned)
	}
	if len(exec.calls) != 1 || exec.calls[0] != "browser-agent serve --stop --base-dir /tmp/foreign-browser-agent" {
		t.Fatalf("exec calls = %v", exec.calls)
	}
}

func TestLocalDaemonSupervisorRefusesTakeoverWithConnectedSession(t *testing.T) {
	cfg := &memConfig{}
	ctrl := &foreignControl{
		daemon: core.DaemonHealth{OK: true, Product: core.ProductName, BaseDir: "/tmp/foreign-browser-agent"},
		sessions: []core.SessionSnapshot{{
			SessionID: "sess-1",
			Extension: core.SessionExtension{Connected: true},
		}},
	}
	exec := &recordingExec{}
	spawned := 0
	sup := &LocalDaemonSupervisor{
		Env:     &countingEnv{},
		Config:  cfg,
		Control: ctrl,
		Clock:   fakeClockAt(time.Unix(1, 0)),
		Exec:    exec,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error {
			spawned++
			return nil
		},
	}
	_, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{
		BaseDir:               "/b",
		Addr:                  "127.0.0.1:43761",
		TakeoverForeignDaemon: true,
	})
	var foreign *core.ForeignDaemonError
	if !errors.As(err, &foreign) {
		t.Fatalf("error = %v", err)
	}
	if !foreign.TakeoverRefused || len(foreign.ConnectedSessions) != 1 || foreign.ConnectedSessions[0] != "sess-1" {
		t.Fatalf("foreign = %#v", foreign)
	}
	if len(exec.calls) != 0 || spawned != 0 {
		t.Fatalf("exec calls=%v spawned=%d", exec.calls, spawned)
	}
	if !strings.Contains(err.Error(), "cannot take over") {
		t.Fatalf("error = %v", err)
	}
}

func TestLocalDaemonSupervisorRefusesTakeoverWithConnectedInstance(t *testing.T) {
	cfg := &memConfig{}
	ctrl := &foreignControl{
		daemon:    core.DaemonHealth{OK: true, Product: core.ProductName, BaseDir: "/tmp/foreign-browser-agent"},
		instances: []string{"inst-1"},
	}
	exec := &recordingExec{}
	sup := &LocalDaemonSupervisor{
		Env:     &countingEnv{},
		Config:  cfg,
		Control: ctrl,
		Clock:   fakeClockAt(time.Unix(1, 0)),
		Exec:    exec,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error { return nil },
	}
	_, err := sup.Ensure(context.Background(), core.EnsureDaemonRequest{
		BaseDir:               "/b",
		Addr:                  "127.0.0.1:43761",
		TakeoverForeignDaemon: true,
	})
	var foreign *core.ForeignDaemonError
	if !errors.As(err, &foreign) || len(foreign.ConnectedInstances) != 1 || foreign.ConnectedInstances[0] != "inst-1" {
		t.Fatalf("err = %v", err)
	}
	if len(exec.calls) != 0 {
		t.Fatalf("exec calls = %v", exec.calls)
	}
}

func TestHTTPControlPlaneDaemonHealthAndConnections(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/health":
			_, _ = w.Write([]byte(`{"ok":true,"product":"browser-agent","daemon_version":"1.0.30","base_dir":"/tmp/foreign-browser-agent"}`))
		case "/v1/connections":
			_, _ = w.Write([]byte(`{"connections":[{"instance_id":"inst-1","connected":true},{"instance_id":"inst-2","connected":false}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cp := &HTTPControlPlane{Client: srv.Client()}
	hp, err := cp.DaemonHealth(context.Background(), srv.URL)
	if err != nil || !hp.OK || hp.Product != core.ProductName || hp.BaseDir != "/tmp/foreign-browser-agent" || hp.DaemonVersion != "1.0.30" {
		t.Fatalf("health = %#v err=%v", hp, err)
	}
	ids, err := cp.ListExtensionConnections(context.Background(), srv.URL)
	if err != nil || len(ids) != 1 || ids[0] != "inst-1" {
		t.Fatalf("connections = %v err=%v", ids, err)
	}
}
