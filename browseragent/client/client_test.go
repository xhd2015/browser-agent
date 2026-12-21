package client

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

type stubProxyBackend struct {
	proxyserver.Backend
	mu        sync.Mutex
	listCalls int
	listReq   core.SessionListRequest
	evalCalls int
	evalReq   core.EvalRequest
	logsCalls int
	logsReq   core.SessionLogRequest
}

func (s *stubProxyBackend) SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.listCalls++
	s.listReq = req
	return core.SessionListResult{Sessions: []core.SessionSnapshot{{SessionID: "remote-sess"}}}, nil
}
func (s *stubProxyBackend) Eval(ctx context.Context, req core.EvalRequest) (core.JobResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.evalCalls++
	s.evalReq = req
	return core.JobResult{JobID: "remote-job", OK: true, Data: map[string]any{"expression": req.Expression}}, nil
}
func (s *stubProxyBackend) SessionLogs(ctx context.Context, req core.SessionLogRequest) (core.SessionLogResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logsCalls++
	s.logsReq = req
	return core.SessionLogResult{Path: "/remote/log.jsonl", Lines: []string{`{"ts":"1","level":"info","msg":"remote"}`}}, nil
}

type testAssetSource struct {
	chromeCalls  int
	firefoxCalls int
}

func (a *testAssetSource) ChromeExtensionFiles() (map[string][]byte, string, error) {
	a.chromeCalls++
	return nil, "", nil
}
func (a *testAssetSource) FirefoxXPI() ([]byte, string, bool, error) {
	a.firefoxCalls++
	return nil, "", false, nil
}

type testExec struct{ calls int }

func (e *testExec) LookPath(file string) (string, error) { e.calls++; return "", errors.New("no") }
func (e *testExec) Start(ctx context.Context, name string, args []string) error {
	e.calls++
	return nil
}
func (e *testExec) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	e.calls++
	return nil, nil
}

type testProcess struct{ calls int }

func (p *testProcess) IsAlive(pid int) bool { p.calls++; return false }
func (p *testProcess) Kill(pid int) error   { p.calls++; return nil }

func writeProxyConfig(t *testing.T, home, url string) {
	t.Helper()
	dir := filepath.Join(home, ".browser-agent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "proxy-server.json"), []byte(`{"proxy_server":"`+url+`"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveModePrecedenceAndConfigReads(t *testing.T) {
	home := t.TempDir()
	// Invalid config proves flag/env paths do not read the config file.
	if err := os.MkdirAll(filepath.Join(home, ".browser-agent"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".browser-agent", "proxy-server.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"BROWSER_AGENT_PROXY_SERVER": "http://env.example:43762"}
	res, err := ResolveMode(ModeInput{ProxyServerFlag: "http://flag.example:43761", ProxyServerFlagSet: true, EnvMap: env, Home: home})
	if err != nil || res.Mode.Kind != core.ProxyModeProxy || res.Mode.Source != core.ProxySourceFlag || res.Mode.ServerURL != "http://flag.example:43761" {
		t.Fatalf("flag mode res=%#v err=%v", res, err)
	}
	res, err = ResolveMode(ModeInput{EnvMap: env, Home: home})
	if err != nil || res.Mode.Source != core.ProxySourceEnv || res.Mode.ServerURL != "http://env.example:43762" {
		t.Fatalf("env mode res=%#v err=%v", res, err)
	}
	res, err = ResolveMode(ModeInput{NoProxyServerFlag: true, EnvMap: env, Home: home})
	if err != nil || res.Mode.Kind != core.ProxyModeLocal || res.Mode.Source != core.ProxySourceNoProxy || len(res.Warnings) != 1 {
		t.Fatalf("no-proxy res=%#v err=%v", res, err)
	}
	// Config is used only when flag/env absent; invalid config errors.
	if _, err := ResolveMode(ModeInput{EnvMap: map[string]string{}, Home: home}); err == nil {
		t.Fatal("want invalid config error")
	}
	// Valid config source.
	writeProxyConfig(t, home, "http://cfg.example:43763")
	res, err = ResolveMode(ModeInput{EnvMap: map[string]string{}, Home: home})
	if err != nil || res.Mode.Source != core.ProxySourceConfig || res.Mode.ServerURL != "http://cfg.example:43763" {
		t.Fatalf("config res=%#v err=%v", res, err)
	}
	// Isolated env map with HOME temp + missing config -> local.
	emptyHome := t.TempDir()
	res, err = ResolveMode(ModeInput{EnvMap: map[string]string{"HOME": emptyHome}, Home: emptyHome})
	if err != nil || res.Mode.Kind != core.ProxyModeLocal || res.Mode.Source != core.ProxySourceDefault {
		t.Fatalf("missing config res=%#v err=%v", res, err)
	}
	// Conflict and invalid URL.
	if _, err := ResolveMode(ModeInput{ProxyServerFlag: "http://x:1", ProxyServerFlagSet: true, NoProxyServerFlag: true, EnvMap: map[string]string{}}); err == nil {
		t.Fatal("want conflict error")
	}
	if _, err := ResolveMode(ModeInput{ProxyServerFlag: "ftp://x", ProxyServerFlagSet: true, EnvMap: map[string]string{}}); err == nil {
		t.Fatal("want invalid URL error")
	}
}

func TestClientProxyModeDoesNotTouchLocalBackend(t *testing.T) {
	assets := &testAssetSource{}
	exec := &testExec{}
	proc := &testProcess{}
	c, res, err := New(Options{
		ModeInput: ModeInput{ProxyServerFlag: "http://remote.example:43762", ProxyServerFlagSet: true, EnvMap: map[string]string{}},
		Local:     local.Options{AssetSource: assets, ExecRunner: exec, ProcessOps: proc, Home: t.TempDir()},
	})
	if err != nil || res.Mode.Kind != core.ProxyModeProxy || !c.IsProxy() {
		t.Fatalf("New proxy c=%#v res=%#v err=%v", c, res, err)
	}
	if assets.chromeCalls+assets.firefoxCalls+exec.calls+proc.calls != 0 {
		t.Fatalf("proxy construction touched local ports: assets=%+v exec=%+v proc=%+v", assets, exec, proc)
	}
}

func TestClientForwardsAndStripsLocalFields(t *testing.T) {
	stub := &stubProxyBackend{}
	srv := httptest.NewServer(proxyserver.NewHandler(stub))
	defer srv.Close()
	c, res, err := New(Options{ModeInput: ModeInput{ProxyServerFlag: srv.URL, ProxyServerFlagSet: true, EnvMap: map[string]string{}}})
	if err != nil || res.Mode.Kind != core.ProxyModeProxy {
		t.Fatalf("New = %#v %v", res, err)
	}
	list, err := c.SessionList(context.Background(), core.SessionListRequest{BaseDir: "/pod/base", Addr: "http://pod:1", Host: "pod", Port: 9})
	if err != nil || len(list.Sessions) != 1 || list.Sessions[0].SessionID != "remote-sess" {
		t.Fatalf("list = %#v err=%v", list, err)
	}
	if stub.listCalls != 1 || stub.listReq.BaseDir != "" || stub.listReq.Addr != "" || stub.listReq.Host != "" || stub.listReq.Port != 0 {
		t.Fatalf("stub req = %#v calls=%d", stub.listReq, stub.listCalls)
	}
	if _, err := c.Eval(context.Background(), core.EvalRequest{SessionID: "s1", Addr: "http://pod:1", Expression: "1+1"}); err != nil {
		t.Fatal(err)
	}
	if stub.evalReq.Addr != "" || stub.evalReq.Expression != "1+1" {
		t.Fatalf("eval req = %#v", stub.evalReq)
	}
	if _, err := c.SessionLogs(context.Background(), core.SessionLogRequest{SessionID: "s1", BaseDir: "/pod/base"}); err != nil {
		t.Fatal(err)
	}
	if stub.logsReq.BaseDir != "" {
		t.Fatalf("logs req = %#v", stub.logsReq)
	}
}

func TestServerBackendForcesServerDefaults(t *testing.T) {
	stub := &stubProxyBackend{}
	b := NewServerBackend(stub, "/server/base")
	_, _ = b.SessionList(context.Background(), core.SessionListRequest{BaseDir: "/evil", Addr: "http://evil", Host: "evil", Port: 1})
	if stub.listReq.BaseDir != "/server/base" || stub.listReq.Addr != "" || stub.listReq.Host != "" || stub.listReq.Port != 0 {
		t.Fatalf("server backend did not override: %#v", stub.listReq)
	}
}

func TestCLIProxyModeForwardsAndDoesNotReadLocalState(t *testing.T) {
	stub := &stubProxyBackend{}
	srv := httptest.NewServer(proxyserver.NewHandler(stub))
	defer srv.Close()
	home := t.TempDir()
	// Sentinel local state that must not be touched in proxy mode.
	localServer := filepath.Join(home, ".tmp", "browser-agent", "server.json")
	if err := os.MkdirAll(filepath.Dir(localServer), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localServer, []byte(`{"pid":1,"addr":"127.0.0.1:43761"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errBuf strings.Builder
	args := []string{"session", "list", "--proxy-server", srv.URL, "--json"}
	err := HandleCLIWithContext(context.Background(), args, map[string]string{"HOME": home}, &out, &errBuf, RunOptions{})
	if err != nil {
		t.Fatalf("proxy cli list: %v (stderr=%s)", err, errBuf.String())
	}
	if !strings.Contains(out.String(), "remote-sess") || stub.listCalls != 1 {
		t.Fatalf("out=%q calls=%d", out.String(), stub.listCalls)
	}
	// Flag rejects local endpoint flags in proxy mode.
	err = HandleCLIWithContext(context.Background(), []string{"session", "list", "--proxy-server", srv.URL, "--base-dir", "/tmp/x"}, map[string]string{"HOME": home}, &out, &errBuf, RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "cannot be used with proxy mode") {
		t.Fatalf("base-dir proxy error = %v", err)
	}
	// Eval CLI forwards expression and outputs JSON.
	out.Reset()
	errBuf.Reset()
	err = HandleCLIWithContext(context.Background(), []string{"session", "eval", "--session-id", "s1", "--proxy-server", srv.URL, "1+1"}, map[string]string{"HOME": home}, &out, &errBuf, RunOptions{})
	if err != nil || !strings.Contains(out.String(), `"remote-job"`) || stub.evalCalls != 1 {
		t.Fatalf("eval out=%q err=%v stub=%+v", out.String(), err, stub)
	}
	// Config file source works when flag/env absent.
	writeProxyConfig(t, home, srv.URL)
	out.Reset()
	errBuf.Reset()
	err = HandleCLIWithContext(context.Background(), []string{"session", "log", "--session-id", "s1"}, map[string]string{"HOME": home}, &out, &errBuf, RunOptions{})
	if err != nil || !strings.Contains(out.String(), "remote") || stub.logsCalls != 1 {
		t.Fatalf("config log out=%q err=%v", out.String(), err)
	}
}

func TestCLIServerFlagAndNoProxyConflict(t *testing.T) {
	home := t.TempDir()
	writeProxyConfig(t, home, "http://cfg:1")
	var out, errBuf strings.Builder
	err := HandleCLIWithContext(context.Background(), []string{"session", "list", "--proxy-server", "http://flag:1", "--no-proxy-server"}, map[string]string{"HOME": home}, &out, &errBuf, RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("conflict err = %v", err)
	}
	// Invalid config when no flag/env -> fatal.
	if err := os.WriteFile(filepath.Join(home, ".browser-agent", "proxy-server.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = HandleCLIWithContext(context.Background(), []string{"session", "list"}, map[string]string{"HOME": home}, &out, &errBuf, RunOptions{})
	if err == nil {
		t.Fatal("want invalid config error")
	}
}

func TestProxyServerCLIHelpAndRejectsProxyFlags(t *testing.T) {
	var out, errBuf strings.Builder
	if err := HandleCLIWithContext(context.Background(), []string{"proxy-server", "serve", "--help"}, map[string]string{}, &out, &errBuf, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "--addr") || !strings.Contains(out.String(), "127.0.0.1:43762") {
		t.Fatalf("help = %q", out.String())
	}
	err := HandleCLIWithContext(context.Background(), []string{"proxy-server", "serve", "--proxy-server", "http://x"}, map[string]string{}, &out, &errBuf, RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "cannot be used") {
		t.Fatalf("proxy-server flag error = %v", err)
	}
}

func TestServeProxyServerStartsAndStops(t *testing.T) {
	// Reserve a loopback port, then serve on it; small race is acceptable in tests.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	ctx, cancel := context.WithCancel(context.Background())
	home := t.TempDir()
	done := make(chan error, 1)
	go func() {
		done <- ServeProxyServer(ctx, ProxyServerOptions{
			Addr:    addr,
			Home:    home,
			BaseDir: filepath.Join(home, ".tmp", "browser-agent"),
		})
	}()
	client, err := proxyserver.NewClient("http://" + addr)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		hctx, hcancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		err = client.Health(hctx)
		hcancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			cancel()
			t.Fatalf("proxy server did not become healthy: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("serve did not stop on context cancel")
	}
}
