package proxyserver

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

func newProxyTestServer(t *testing.T, backend Backend, opts ...ServerOption) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(NewHandler(backend, opts...))
	t.Cleanup(srv.Close)
	c, err := NewClient(srv.URL, WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	return c, srv
}

func TestNewClientValidationAndHealth(t *testing.T) {
	if _, err := NewClient(""); err == nil {
		t.Fatal("want empty URL error")
	}
	if _, err := NewClient("ftp://host"); err == nil {
		t.Fatal("want invalid scheme error")
	}
	c, err := NewClient("http://host:1/")
	if err != nil {
		t.Fatal(err)
	}
	if c.BaseURL != "http://host:1" || c.ProtocolVersion != core.WireProtocolVersion {
		t.Fatalf("client = %#v", c)
	}
	fb := &fakeBackend{}
	pc, _ := newProxyTestServer(t, fb, WithProxyVersion("test-v"))
	if err := pc.Health(context.Background()); err != nil {
		t.Fatalf("health: %v", err)
	}
	if fb.calls != 0 {
		t.Fatal("health called backend")
	}
	pc2, _ := newProxyTestServer(t, fb)
	pc2.ProtocolVersion = 99
	if err := pc2.Health(context.Background()); err == nil || !strings.Contains(err.Error(), "protocol") {
		t.Fatalf("protocol health error = %v", err)
	}
}

func TestClientAllBackendMethodsRoundTrip(t *testing.T) {
	fb := &fakeBackend{}
	c, _ := newProxyTestServer(t, fb)
	ctx := context.Background()
	if r, err := c.SessionNew(ctx, core.SessionNewRequest{BaseDir: "/b", SessionID: "s1", Browser: "chrome"}); err != nil || r.SessionID != "s1" || r.Output != "/b" {
		t.Fatalf("SessionNew = %#v err=%v", r, err)
	}
	if r, err := c.SessionInfo(ctx, core.SessionInfoRequest{SessionID: "s2", FetchBrowser: true}); err != nil || r.Snapshot.SessionID != "s2" {
		t.Fatalf("SessionInfo = %#v err=%v", r, err)
	}
	if r, err := c.SessionList(ctx, core.SessionListRequest{BaseDir: "/l"}); err != nil || len(r.Sessions) != 1 || r.Sessions[0].SessionID != "/l" {
		t.Fatalf("SessionList = %#v err=%v", r, err)
	}
	if r, err := c.SessionDelete(ctx, core.SessionDeleteRequest{SessionID: "s3"}); err != nil || !r.Deleted {
		t.Fatalf("SessionDelete = %#v err=%v", r, err)
	}
	if r, err := c.SessionLogs(ctx, core.SessionLogRequest{SessionID: "s4", BaseDir: "/base"}); err != nil || len(r.Lines) != 1 {
		t.Fatalf("SessionLogs = %#v err=%v", r, err)
	}
	if r, err := c.ExtensionLogs(ctx, core.ExtensionLogRequest{Browser: "chrome"}); err != nil || len(r.Lines) != 1 {
		t.Fatalf("ExtensionLogs = %#v err=%v", r, err)
	}
	if r, err := c.Eval(ctx, core.EvalRequest{SessionID: "s4", Expression: "1+1", TabID: 8}); err != nil || r.JobID != "1+1" {
		t.Fatalf("Eval = %#v err=%v", r, err)
	}
	if r, err := c.Run(ctx, core.RunRequest{SessionID: "s4", Script: "script"}); err != nil || r.JobID != "script" {
		t.Fatalf("Run = %#v err=%v", r, err)
	}
	if r, err := c.Logs(ctx, core.LogsRequest{SessionID: "s4", Level: "warn"}); err != nil || r.JobID != "warn" {
		t.Fatalf("Logs = %#v err=%v", r, err)
	}
	if r, err := c.Screenshot(ctx, core.ScreenshotRequest{SessionID: "s5"}); err != nil || r.Base64 != "QUJD" || len(r.Data) != 2 {
		t.Fatalf("Screenshot = %#v err=%v", r, err)
	}
	if r, err := c.CDP(ctx, core.CDPRequest{SessionID: "s5", Method: "Page.navigate"}); err != nil || r.JobID != "Page.navigate" {
		t.Fatalf("CDP = %#v err=%v", r, err)
	}
	if r, err := c.CreateTab(ctx, core.CreateTabRequest{SessionID: "s6", URL: "https://x"}); err != nil || r.TabID != 42 {
		t.Fatalf("CreateTab = %#v err=%v", r, err)
	}
	if r, err := c.HARStart(ctx, core.HARStartRequest{SessionID: "s7"}); err != nil || r.Result.JobID != "s7" {
		t.Fatalf("HARStart = %#v err=%v", r, err)
	}
	if r, err := c.HAREnd(ctx, core.HAREndRequest{SessionID: "s7", OutputDir: "/out"}); err != nil || r.Manifest.SessionID != "s7" || len(r.Artifacts) != 1 || string(r.Artifacts[0].Data) != "har" {
		t.Fatalf("HAREnd = %#v err=%v", r, err)
	}
	if fb.calls != 14 {
		t.Fatalf("backend calls = %d", fb.calls)
	}
}

func TestClientErrorMappingAndProtocol(t *testing.T) {
	// Business OpError preserved.
	fb := &fakeBackend{errByOp: map[core.Op]error{
		core.OpSessionDelete: core.NewOpError(core.ErrorKindConflict, "extension_connected", "cannot delete session: extension connected"),
	}}
	c, _ := newProxyTestServer(t, fb)
	_, err := c.SessionDelete(context.Background(), core.SessionDeleteRequest{SessionID: "s"})
	var oe *core.OpError
	if !errors.As(err, &oe) || oe.Kind != core.ErrorKindConflict || oe.Code != "extension_connected" || !strings.Contains(oe.Message, "extension connected") {
		t.Fatalf("business error = %#v", err)
	}
	// Generic backend error -> failed.
	fb2 := &fakeBackend{err: errors.New("backend boom")}
	c2, _ := newProxyTestServer(t, fb2)
	if _, err := c2.SessionList(context.Background(), core.SessionListRequest{}); err == nil || !strings.Contains(err.Error(), "backend boom") {
		t.Fatalf("generic error = %v", err)
	}
	// Protocol mismatch from server.
	c3, _ := newProxyTestServer(t, &fakeBackend{})
	c3.ProtocolVersion = 2
	_, err = c3.SessionList(context.Background(), core.SessionListRequest{})
	if !errors.As(err, &oe) || oe.Code != "protocol_mismatch" {
		t.Fatalf("protocol mismatch err = %#v", err)
	}
	// Connection refused.
	closed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := closed.URL
	closed.Close()
	cc, _ := NewClient(url)
	if _, err := cc.SessionList(context.Background(), core.SessionListRequest{}); err == nil || !strings.Contains(err.Error(), "proxy request failed") {
		t.Fatalf("connection error = %v", err)
	}
	// Invalid JSON 200.
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer badSrv.Close()
	bc, _ := NewClient(badSrv.URL, WithHTTPClient(badSrv.Client()))
	if _, err := bc.SessionList(context.Background(), core.SessionListRequest{}); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("bad JSON error = %v", err)
	}
	// HTTP 500 plain body.
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte("server broke"))
	}))
	defer errSrv.Close()
	ec, _ := NewClient(errSrv.URL, WithHTTPClient(errSrv.Client()))
	if _, err := ec.SessionList(context.Background(), core.SessionListRequest{}); err == nil || !strings.Contains(err.Error(), "status 500") {
		t.Fatalf("status error = %v", err)
	}
	// Response too large.
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req core.WireRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		resp := core.WireResponse{ProtocolVersion: core.WireProtocolVersion, OK: true, Result: json.RawMessage(`{"sessions":[]}`)}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer bigSrv.Close()
	lc, _ := NewClient(bigSrv.URL, WithHTTPClient(bigSrv.Client()), WithMaxResponseBytes(8))
	if _, err := lc.SessionList(context.Background(), core.SessionListRequest{}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("too large response error = %v", err)
	}
	// Cancelled context.
	c4, _ := newProxyTestServer(t, &fakeBackend{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c4.SessionList(ctx, core.SessionListRequest{}); err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled error = %v", err)
	}
	_ = time.Second
}
