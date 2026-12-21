package browseragent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type foreignDaemonStub struct {
	baseDir           string
	connectedSessions []string
	connectedDirect   []string
	shutdown          atomic.Bool
}

func (s *foreignDaemonStub) start(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", func(w http.ResponseWriter, _ *http.Request) {
		if s.shutdown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":             true,
			"product":        ProductName,
			"daemon_version": "1.0.30",
			"base_dir":       s.baseDir,
		})
	})
	mux.HandleFunc("/v1/sessions", func(w http.ResponseWriter, _ *http.Request) {
		list := make([]sessionSnapshot, 0, len(s.connectedSessions))
		for _, id := range s.connectedSessions {
			var snapshot sessionSnapshot
			snapshot.SessionID = id
			snapshot.Extension.Connected = true
			list = append(list, snapshot)
		}
		_ = json.NewEncoder(w).Encode(list)
	})
	mux.HandleFunc("/v1/connections", func(w http.ResponseWriter, _ *http.Request) {
		list := make([]directConnView, 0, len(s.connectedDirect))
		for _, id := range s.connectedDirect {
			list = append(list, directConnView{InstanceID: id, Connected: true})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"connections": list})
	})
	mux.HandleFunc("/v1/shutdown", func(w http.ResponseWriter, _ *http.Request) {
		s.shutdown.Store(true)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write(shutdownAcceptedBody)
	})
	return httptest.NewServer(mux)
}

func hostPortFromURL(t *testing.T, raw string) string {
	t.Helper()
	return strings.TrimPrefix(strings.TrimPrefix(raw, "http://"), "https://")
}

func startOwnDaemonStub(t *testing.T, baseDir string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok":             true,
			"product":        ProductName,
			"daemon_version": "1.0.30",
			"base_dir":       baseDir,
		})
	}))
	t.Cleanup(server.Close)
	return server
}

func writeOwnDaemonMeta(t *testing.T, baseDir, serverURL string) {
	t.Helper()
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteDaemonMeta(filepath.Join(baseDir, "server.json"), DaemonMeta{
		PID:           os.Getpid(),
		Addr:          hostPortFromURL(t, serverURL),
		BaseURL:       serverURL,
		BaseDir:       baseDir,
		DaemonVersion: "1.0.30",
	}); err != nil {
		t.Fatal(err)
	}
}

func TestEnsureDaemonReportsForeignBrowserAgentDaemon(t *testing.T) {
	foreign := &foreignDaemonStub{baseDir: "/tmp/foreign-browser-agent"}
	server := foreign.start(t)
	defer server.Close()
	baseDir := t.TempDir()
	spawned := false
	_, err := EnsureDaemon(EnsureDaemonConfig{
		BaseDir: baseDir,
		Addr:    hostPortFromURL(t, server.URL),
		SpawnFn: func() error {
			spawned = true
			return nil
		},
	})
	var foreignErr *ForeignDaemonError
	if !errors.As(err, &foreignErr) {
		t.Fatalf("error = %v", err)
	}
	if spawned {
		t.Fatal("spawned a daemon on the occupied port")
	}
	if foreignErr.BaseDir != "/tmp/foreign-browser-agent" {
		t.Fatalf("base_dir = %q", foreignErr.BaseDir)
	}
	for _, want := range []string{
		"control port " + hostPortFromURL(t, server.URL) + " is in use by another browser-agent daemon",
		"base_dir=/tmp/foreign-browser-agent",
		"--takeover-foreign-daemon",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}

func TestEnsureDaemonTakeoverForeignDaemon(t *testing.T) {
	foreign := &foreignDaemonStub{baseDir: "/tmp/foreign-browser-agent"}
	server := foreign.start(t)
	defer server.Close()
	baseDir := t.TempDir()
	own := startOwnDaemonStub(t, baseDir)
	_, err := EnsureDaemon(EnsureDaemonConfig{
		BaseDir:               baseDir,
		Addr:                  hostPortFromURL(t, server.URL),
		TakeoverForeignDaemon: true,
		SpawnFn: func() error {
			writeOwnDaemonMeta(t, baseDir, own.URL)
			return nil
		},
	})
	if err != nil {
		t.Fatalf("EnsureDaemon = %v", err)
	}
	if !foreign.shutdown.Load() {
		t.Fatal("foreign daemon was not shut down")
	}
}

func TestEnsureDaemonTakeoverRefusedWithConnectedSession(t *testing.T) {
	foreign := &foreignDaemonStub{
		baseDir:           "/tmp/foreign-browser-agent",
		connectedSessions: []string{"sess-1"},
	}
	server := foreign.start(t)
	defer server.Close()
	baseDir := t.TempDir()
	spawned := false
	_, err := EnsureDaemon(EnsureDaemonConfig{
		BaseDir:               baseDir,
		Addr:                  hostPortFromURL(t, server.URL),
		TakeoverForeignDaemon: true,
		SpawnFn: func() error {
			spawned = true
			return nil
		},
	})
	var foreignErr *ForeignDaemonError
	if !errors.As(err, &foreignErr) {
		t.Fatalf("error = %v", err)
	}
	if !foreignErr.TakeoverRefused || len(foreignErr.ConnectedSessions) != 1 {
		t.Fatalf("error = %#v", foreignErr)
	}
	if foreign.shutdown.Load() {
		t.Fatal("shut down a daemon with a connected session")
	}
	if spawned {
		t.Fatal("spawned a daemon on the occupied port")
	}
	if !strings.Contains(err.Error(), "cannot take over") {
		t.Fatalf("error = %v", err)
	}
}

func TestRunDaemonReportsForeignBrowserAgentDaemon(t *testing.T) {
	foreign := &foreignDaemonStub{baseDir: "/tmp/foreign-browser-agent"}
	server := foreign.start(t)
	defer server.Close()
	_, err := RunDaemon(context.Background(), DaemonConfig{
		Addr:    hostPortFromURL(t, server.URL),
		BaseDir: t.TempDir(),
		Stderr:  io.Discard,
	})
	var foreignErr *ForeignDaemonError
	if !errors.As(err, &foreignErr) {
		t.Fatalf("error = %v", err)
	}
}
