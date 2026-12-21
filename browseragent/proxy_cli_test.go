package browseragent

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

type rootStubProxyBackend struct {
	proxyserver.Backend
	listCalls int
	listReq   core.SessionListRequest
}

func (s *rootStubProxyBackend) SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error) {
	s.listCalls++
	s.listReq = req
	return core.SessionListResult{Sessions: []core.SessionSnapshot{{SessionID: "proxy-sess"}}}, nil
}

func TestRootHandleCLIProxyModeForwardsToProxyServer(t *testing.T) {
	stub := &rootStubProxyBackend{}
	srv := httptest.NewServer(proxyserver.NewHandler(stub))
	defer srv.Close()
	home := t.TempDir()
	// Sentinel local daemon state must not be consulted in proxy mode.
	serverPath := filepath.Join(home, ".tmp", "browser-agent", "server.json")
	if err := os.MkdirAll(filepath.Dir(serverPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(serverPath, []byte(`{"pid":1,"addr":"127.0.0.1:43761"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf strings.Builder
	err := HandleCLI([]string{"session", "list", "--proxy-server", srv.URL, "--json"}, map[string]string{"HOME": home}, &out, &errBuf)
	if err != nil {
		t.Fatalf("proxy list err=%v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "proxy-sess") || stub.listCalls != 1 {
		t.Fatalf("out=%q calls=%d", out.String(), stub.listCalls)
	}
	if stub.listReq.BaseDir != "" || stub.listReq.Addr != "" {
		t.Fatalf("local fields leaked to proxy: %#v", stub.listReq)
	}

	// Local-only command rejected in proxy mode without touching local state.
	out.Reset()
	err = HandleCLI([]string{"install-chrome-extension", "--proxy-server", srv.URL, "--no-open"}, map[string]string{"HOME": home}, &out, &errBuf)
	if err == nil || !strings.Contains(err.Error(), "cannot be used in proxy mode") {
		t.Fatalf("local command proxy error = %v", err)
	}

	// Invalid config when mode falls back to config discovery.
	writeBad := filepath.Join(home, ".browser-agent", "proxy-server.json")
	if err := os.MkdirAll(filepath.Dir(writeBad), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(writeBad, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = HandleCLI([]string{"session", "list"}, map[string]string{"HOME": home}, &out, &errBuf)
	if err == nil {
		t.Fatal("want invalid proxy config error")
	}
}

func TestRootProxyServerCommandHelp(t *testing.T) {
	var out, errBuf strings.Builder
	if err := HandleCLI([]string{"proxy-server", "serve", "--help"}, map[string]string{}, &out, &errBuf); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--addr") || !strings.Contains(out.String(), "--base-dir") {
		t.Fatalf("help=%q", out.String())
	}
}

func TestRootHandleCLILocalSessionUsesClientBackend(t *testing.T) {
	base := t.TempDir()
	home := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	daemonDone := make(chan struct{})
	go func() {
		defer close(daemonDone)
		_, _ = RunDaemon(ctx, DaemonConfig{Addr: addr, BaseDir: base, Stdout: io.Discard, Stderr: io.Discard})
	}()
	baseURL := "http://" + addr
	deadline := time.Now().Add(5 * time.Second)
	for {
		res, err := http.Get(baseURL + "/v1/health")
		if err == nil && res.StatusCode == 200 {
			_ = res.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("daemon did not become healthy: %v", err)
		}
		if res != nil {
			_ = res.Body.Close()
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Create one session via daemon API.
	createBody := strings.NewReader(`{"session_id":"sess-local-cli","browser":"chrome"}`)
	res, err := http.Post(baseURL+"/v1/sessions", "application/json", createBody)
	if err != nil || res.StatusCode != 201 {
		status := 0
		if res != nil {
			status = res.StatusCode
			_ = res.Body.Close()
		}
		t.Fatalf("create session status=%d err=%v", status, err)
	}
	_ = res.Body.Close()

	env := map[string]string{"HOME": home, "BROWSER_AGENT_PROXY_SERVER": "http://127.0.0.1:1"}
	var out, errBuf strings.Builder
	// --no-proxy-server forces local while env proxy is set; local path must use
	// client -> core.Service -> local backend (no proxy).
	err = HandleCLI([]string{"session", "list", "--base-dir", base, "--json", "--no-proxy-server"}, env, &out, &errBuf)
	if err != nil {
		t.Fatalf("local list err=%v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "sess-local-cli") {
		t.Fatalf("local list out=%q", out.String())
	}
	if !strings.Contains(errBuf.String(), "cannot be used") && !strings.Contains(errBuf.String(), "warning:") {
		// Warning about no-proxy-server override should appear; tolerate empty warning
		// only if env map lookup was not used for mode (it is).
		t.Fatalf("expected no-proxy warning in stderr: %q", errBuf.String())
	}
	out.Reset()
	errBuf.Reset()
	err = HandleCLI([]string{"session", "info", "--base-dir", base, "--session-id", "sess-local-cli", "--no-proxy-server"}, env, &out, &errBuf)
	if err != nil {
		t.Fatalf("local info err=%v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "Session: sess-local-cli") {
		t.Fatalf("local info out=%q", out.String())
	}
	out.Reset()
	errBuf.Reset()
	err = HandleCLI([]string{"session", "log", "--base-dir", base, "--session-id", "sess-local-cli", "--no-proxy-server"}, env, &out, &errBuf)
	if err != nil {
		t.Fatalf("local log err=%v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "session_created") {
		t.Fatalf("local log out=%q", out.String())
	}
	out.Reset()
	errBuf.Reset()
	err = HandleCLI([]string{"session", "delete", "--base-dir", base, "--session-id", "sess-local-cli", "--no-proxy-server"}, env, &out, &errBuf)
	if err != nil {
		t.Fatalf("local delete err=%v stderr=%s", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "deleted session sess-local-cli") {
		t.Fatalf("local delete out=%q", out.String())
	}
	out.Reset()
	errBuf.Reset()
	err = HandleCLI([]string{"session", "list", "--base-dir", base, "--json", "--no-proxy-server"}, env, &out, &errBuf)
	if err != nil || !strings.Contains(out.String(), "[]") {
		t.Fatalf("local list after delete err=%v out=%q", err, out.String())
	}
}
