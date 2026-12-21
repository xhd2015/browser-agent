package proxyserver

import (
	"context"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
)

type parityControl struct {
	snapshot core.SessionSnapshot
}

func (p *parityControl) Health(ctx context.Context, baseURL string) (bool, error) { return true, nil }
func (p *parityControl) CreateSession(ctx context.Context, baseURL string, req core.CreateSessionRequest) (core.CreateSessionResult, error) {
	return core.CreateSessionResult{SessionID: "sess-1", SessionURL: "http://daemon/go?session=sess-1"}, nil
}
func (p *parityControl) GetSession(ctx context.Context, baseURL, sessionID string) (core.SessionSnapshot, error) {
	if p.snapshot.SessionID == "" {
		p.snapshot = core.SessionSnapshot{SessionID: sessionID, Extension: core.SessionExtension{Connected: true, Features: []string{"har-capture"}}}
	}
	return p.snapshot, nil
}
func (p *parityControl) ListSessions(ctx context.Context, baseURL string) ([]core.SessionSnapshot, error) {
	return []core.SessionSnapshot{{SessionID: "a"}, {SessionID: "b"}}, nil
}
func (p *parityControl) DeleteSession(ctx context.Context, baseURL, sessionID string) (core.DeleteSessionOutcome, error) {
	return core.DeleteSessionOutcome{Status: 204}, nil
}
func (p *parityControl) SubmitJob(ctx context.Context, baseURL string, req core.JobRequest) (core.JobResult, error) {
	_ = ctx
	switch req.Type {
	case core.JobTypeScreenshot:
		return core.JobResult{JobID: "j-shot", OK: true, Data: map[string]any{"base64": "QUJD"}}, nil
	case core.JobTypeCreateTab:
		return core.JobResult{JobID: "j-tab", OK: true, Data: map[string]any{"tab_id": float64(42)}}, nil
	default:
		return core.JobResult{JobID: "j-" + req.Type, OK: true, Data: map[string]any{"tab_id": float64(req.TabID)}}, nil
	}
}
func (p *parityControl) FetchArtifact(ctx context.Context, artifactURL string) ([]byte, error) {
	return []byte("har"), nil
}
func (p *parityControl) DeleteHARCapture(ctx context.Context, baseURL, sessionID, captureID, token string) error {
	return nil
}

type paritySupervisor struct{}

func (paritySupervisor) Ensure(ctx context.Context, req core.EnsureDaemonRequest) (core.DaemonMeta, error) {
	return core.DaemonMeta{Addr: "127.0.0.1:43761", BaseURL: "http://127.0.0.1:43761"}, nil
}
func (paritySupervisor) Kill(ctx context.Context, meta core.DaemonMeta) error { return nil }
func (paritySupervisor) IsAlive(pid int) bool                                 { return true }

func TestCoreServiceClientParity(t *testing.T) {
	home := t.TempDir()
	base := t.TempDir()
	l := local.New(local.Options{Home: home})
	deps := l.Deps()
	deps.Control = &parityControl{}
	deps.Supervisor = paritySupervisor{}
	svc := core.NewService(deps)
	ctx := context.Background()

	if err := deps.SessionLogs.Append(ctx, base, "s1", "info", "session-log", nil); err != nil {
		t.Fatal(err)
	}
	if err := deps.ExtLogs.Append(ctx, base, core.ExtensionLogEvent{Msg: "ext-log"}); err != nil {
		t.Fatal(err)
	}

	srv := newHTTPTestServer(t, svc)
	client, err := NewClient(srv.URL, WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}

	addr := "http://daemon.example:43761"

	// SessionList
	directList, err := svc.SessionList(ctx, core.SessionListRequest{Addr: addr})
	if err != nil {
		t.Fatal(err)
	}
	proxyList, err := client.SessionList(ctx, core.SessionListRequest{Addr: addr})
	if err != nil || !reflect.DeepEqual(directList, proxyList) {
		t.Fatalf("list mismatch direct=%#v proxy=%#v err=%v", directList, proxyList, err)
	}

	// SessionDelete
	directDel, err := svc.SessionDelete(ctx, core.SessionDeleteRequest{Addr: addr, SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	proxyDel, err := client.SessionDelete(ctx, core.SessionDeleteRequest{Addr: addr, SessionID: "s1"})
	if err != nil || !reflect.DeepEqual(directDel, proxyDel) {
		t.Fatalf("delete mismatch direct=%#v proxy=%#v err=%v", directDel, proxyDel, err)
	}

	// SessionLogs
	directSL, err := svc.SessionLogs(ctx, core.SessionLogRequest{BaseDir: base, SessionID: "s1", Tail: 5})
	if err != nil {
		t.Fatal(err)
	}
	proxySL, err := client.SessionLogs(ctx, core.SessionLogRequest{BaseDir: base, SessionID: "s1", Tail: 5})
	if err != nil || !reflect.DeepEqual(directSL, proxySL) {
		t.Fatalf("session logs mismatch direct=%#v proxy=%#v err=%v", directSL, proxySL, err)
	}

	// ExtensionLogs
	directEL, err := svc.ExtensionLogs(ctx, core.ExtensionLogRequest{BaseDir: base, Browser: "chrome", Tail: 5})
	if err != nil {
		t.Fatal(err)
	}
	proxyEL, err := client.ExtensionLogs(ctx, core.ExtensionLogRequest{BaseDir: base, Browser: "chrome", Tail: 5})
	if err != nil || !reflect.DeepEqual(directEL, proxyEL) {
		t.Fatalf("extension logs mismatch direct=%#v proxy=%#v err=%v", directEL, proxyEL, err)
	}

	// Eval
	directEval, err := svc.Eval(ctx, core.EvalRequest{Addr: addr, SessionID: "s1", Expression: "1+1", TabID: 9})
	if err != nil {
		t.Fatal(err)
	}
	proxyEval, err := client.Eval(ctx, core.EvalRequest{Addr: addr, SessionID: "s1", Expression: "1+1", TabID: 9})
	if err != nil || !reflect.DeepEqual(directEval, proxyEval) {
		t.Fatalf("eval mismatch direct=%#v proxy=%#v err=%v", directEval, proxyEval, err)
	}

	// Screenshot
	directShot, err := svc.Screenshot(ctx, core.ScreenshotRequest{Addr: addr, SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	proxyShot, err := client.Screenshot(ctx, core.ScreenshotRequest{Addr: addr, SessionID: "s1"})
	if err != nil || !reflect.DeepEqual(directShot, proxyShot) {
		t.Fatalf("screenshot mismatch direct=%#v proxy=%#v err=%v", directShot, proxyShot, err)
	}

	// CreateTab
	directTab, err := svc.CreateTab(ctx, core.CreateTabRequest{Addr: addr, SessionID: "s1", URL: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	proxyTab, err := client.CreateTab(ctx, core.CreateTabRequest{Addr: addr, SessionID: "s1", URL: "https://example.com"})
	if err != nil || !reflect.DeepEqual(directTab, proxyTab) {
		t.Fatalf("create tab mismatch direct=%#v proxy=%#v err=%v", directTab, proxyTab, err)
	}

	// HARStart
	directHAR, err := svc.HARStart(ctx, core.HARStartRequest{Addr: addr, SessionID: "s1"})
	if err != nil {
		t.Fatal(err)
	}
	proxyHAR, err := client.HARStart(ctx, core.HARStartRequest{Addr: addr, SessionID: "s1"})
	if err != nil || !reflect.DeepEqual(directHAR, proxyHAR) {
		t.Fatalf("har start mismatch direct=%#v proxy=%#v err=%v", directHAR, proxyHAR, err)
	}

	// SessionInfo browser enrichment
	directInfo, err := svc.SessionInfo(ctx, core.SessionInfoRequest{Addr: addr, SessionID: "s1", FetchBrowser: true})
	if err != nil {
		t.Fatal(err)
	}
	proxyInfo, err := client.SessionInfo(ctx, core.SessionInfoRequest{Addr: addr, SessionID: "s1", FetchBrowser: true})
	if err != nil || !reflect.DeepEqual(directInfo, proxyInfo) {
		t.Fatalf("session info mismatch direct=%#v proxy=%#v err=%v", directInfo, proxyInfo, err)
	}
}

func newHTTPTestServer(t *testing.T, backend Backend) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(NewHandler(backend))
	t.Cleanup(srv.Close)
	return srv
}
