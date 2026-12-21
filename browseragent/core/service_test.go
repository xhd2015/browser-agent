package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func newTestService() (*Service, *fakeSupervisor, *fakeControl, *fakeBrowser, *fakeExtensions, *fakeSessionLogs, *fakeExtLogs, *fakeHAR, *fakeClock) {
	sup := &fakeSupervisor{meta: DaemonMeta{Addr: "127.0.0.1:43761", BaseURL: "http://127.0.0.1:43761"}}
	ctrl := &fakeControl{createResult: CreateSessionResult{SessionID: "sess-abc123", SessionURL: "http://127.0.0.1:43761/go?session=sess-abc123"}}
	browser := &fakeBrowser{}
	ext := &fakeExtensions{path: "/home/test/.browser-agent/ext"}
	slogs := &fakeSessionLogs{}
	extlogs := &fakeExtLogs{}
	har := &fakeHAR{}
	clock := newFakeClock()
	svc := NewService(Deps{
		Env:         &fakeEnv{},
		Config:      &fakeConfig{},
		Clock:       clock,
		Control:     ctrl,
		Supervisor:  sup,
		Browser:     browser,
		Extensions:  ext,
		SessionLogs: slogs,
		ExtLogs:     extlogs,
		HAR:         har,
	})
	return svc, sup, ctrl, browser, ext, slogs, extlogs, har, clock
}

func TestNewServiceConstructorIsInert(t *testing.T) {
	_, sup, ctrl, browser, ext, slogs, extlogs, har, clock := newTestService()
	// Simply constructing another service over the same fakes must not call anything.
	_ = NewService(Deps{
		Env: &fakeEnv{}, Config: &fakeConfig{}, Clock: clock, Control: ctrl, Supervisor: sup,
		Browser: browser, Extensions: ext, SessionLogs: slogs, ExtLogs: extlogs, HAR: har,
	})
	if len(sup.ensured) != 0 || ctrl.getCalls != 0 || len(ctrl.jobs) != 0 || len(browser.calls) != 0 ||
		ext.calls != 0 || len(slogs.appends) != 0 || har.preflight != 0 || len(clock.afters) != 0 {
		t.Fatalf("constructor triggered side effects")
	}
}

func TestSessionNewOrchestration(t *testing.T) {
	svc, sup, ctrl, browser, ext, slogs, _, _, _ := newTestService()
	res, err := svc.SessionNew(context.Background(), SessionNewRequest{
		BaseDir: "/tmp/base", Browser: "", NoWait: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.SessionID != "sess-abc123" || res.Browser != "chrome" || res.ExtensionInstallPath != "/home/test/.browser-agent/ext" {
		t.Fatalf("result = %#v", res)
	}
	if len(sup.ensured) != 1 || sup.ensured[0].BaseDir != "/tmp/base" {
		t.Fatalf("ensure calls = %#v", sup.ensured)
	}
	if ext.calls != 1 || len(ctrl.jobs) != 0 {
		t.Fatalf("ext counts=%d jobs=%d", ext.calls, len(ctrl.jobs))
	}
	if len(browser.calls) != 1 || !strings.HasPrefix(browser.calls[0], "chrome:") {
		t.Fatalf("browser calls = %v", browser.calls)
	}
	if !containsCall(slogs.appends, "info:chrome_open") {
		t.Fatalf("logs = %v", slogs.appends)
	}
	if !strings.Contains(res.Output, "session-id: sess-abc123") || !strings.Contains(res.Output, "export BROWSER_AGENT_SESSION_ID=sess-abc123") {
		t.Fatalf("output = %q", res.Output)
	}
	if res.Attached {
		t.Fatal("NoWait should not attach")
	}
}

func TestSessionNewNoOpenAndFirefoxValidation(t *testing.T) {
	svc, _, _, browser, _, _, _, _, _ := newTestService()
	res, err := svc.SessionNew(context.Background(), SessionNewRequest{BaseDir: "/b", NoOpenChrome: true, NoWait: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(browser.calls) != 0 || res.Attached {
		t.Fatalf("browser called: %v", browser.calls)
	}
	if _, err := svc.SessionNew(context.Background(), SessionNewRequest{BaseDir: "/b", Browser: "firefox", AdhocBrowserProfile: true}); err == nil {
		t.Fatal("want adhoc+firefox error")
	}
	if _, err := svc.SessionNew(context.Background(), SessionNewRequest{BaseDir: "/b", Browser: "wat"}); err == nil {
		t.Fatal("want unknown browser error")
	}
	if _, err := svc.SessionNew(context.Background(), SessionNewRequest{}); err == nil {
		t.Fatal("want missing BaseDir error")
	}
}

func TestSessionNewWaitsAndWakesExtension(t *testing.T) {
	svc, _, ctrl, browser, _, slogs, _, _, clock := newTestService()
	disconnected := SessionSnapshot{SessionID: "sess-abc123", Extension: SessionExtension{Connected: false}, Attach: &SessionAttach{Stage: AttachStageRegisterSent, RegisterAttempts: 5}}
	ctrl.snapshots = []SessionSnapshot{disconnected, disconnected, disconnected, disconnected, disconnected, snapshotConnected("sess-abc123")}
	res, err := svc.SessionNew(context.Background(), SessionNewRequest{BaseDir: "/b", WaitExtensionTimeoutMilliseconds: 3000})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Attached {
		t.Fatalf("want attached, result=%#v", res)
	}
	if len(clock.afters) == 0 {
		t.Fatal("wait should use Clock.After, not real sleep")
	}
	hasWakeup := false
	for _, c := range browser.calls {
		if strings.HasPrefix(c, "wakeup:") {
			hasWakeup = true
		}
	}
	if !hasWakeup {
		t.Fatalf("expected wakeup tab call, browser=%v", browser.calls)
	}
	if !containsCall(slogs.appends, "info:wait_connected") {
		t.Fatalf("missing wait_connected log: %v", slogs.appends)
	}
}

func TestSessionNewTimeoutUsesClock(t *testing.T) {
	svc, _, ctrl, _, _, slogs, _, _, clock := newTestService()
	ctrl.snapshots = []SessionSnapshot{{SessionID: "sess-abc123", Attach: &SessionAttach{Stage: AttachStageNoPage}}}
	res, err := svc.SessionNew(context.Background(), SessionNewRequest{BaseDir: "/b", NoWakeupWorkaround: true, WaitExtensionTimeoutMilliseconds: 1})
	if err != nil {
		t.Fatal(err)
	}
	if res.Attached {
		t.Fatal("timeout should leave unattached")
	}
	foundTimeout := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "did not connect") {
			foundTimeout = true
		}
	}
	if !foundTimeout {
		t.Fatalf("warnings = %v", res.Warnings)
	}
	if len(clock.afters) == 0 || !containsCall(slogs.appends, "warn:wait_timeout") {
		t.Fatalf("clock=%v logs=%v", clock.afters, slogs.appends)
	}
}

func TestSessionCommandsUsePorts(t *testing.T) {
	svc, _, ctrl, _, _, slogs, extlogs, _, _ := newTestService()

	// Session info + browser enrichment.
	ctrl.snapshots = []SessionSnapshot{snapshotConnected("sess-abc123")}
	ctrl.jobResult = JobResult{OK: true, Data: map[string]any{"title": "hello", "tabs": []any{}}}
	info, err := svc.SessionInfo(context.Background(), SessionInfoRequest{SessionID: "sess-abc123", FetchBrowser: true})
	if err != nil {
		t.Fatal(err)
	}
	if !info.Snapshot.Extension.Connected || info.Browser == nil || info.Browser["title"] != "hello" {
		t.Fatalf("info = %#v", info)
	}
	if len(ctrl.jobs) != 1 || ctrl.jobs[0].Type != JobTypeInfo {
		t.Fatalf("info jobs = %#v", ctrl.jobs)
	}

	// Session list.
	ctrl.list = []SessionSnapshot{snapshotConnected("a"), snapshotConnected("b")}
	listed, err := svc.SessionList(context.Background(), SessionListRequest{})
	if err != nil || len(listed.Sessions) != 2 {
		t.Fatalf("list = %#v err=%v", listed, err)
	}

	// Delete outcomes.
	ctrl.deleteOutcome = DeleteSessionOutcome{Status: 404}
	if _, err := svc.SessionDelete(context.Background(), SessionDeleteRequest{SessionID: "sess-abc123"}); err == nil {
		t.Fatal("want not found")
	}
	ctrl.deleteOutcome = DeleteSessionOutcome{Status: 409}
	if _, err := svc.SessionDelete(context.Background(), SessionDeleteRequest{SessionID: "sess-abc123"}); err == nil {
		t.Fatal("want conflict")
	}
	ctrl.deleteOutcome = DeleteSessionOutcome{Status: 204}
	del, err := svc.SessionDelete(context.Background(), SessionDeleteRequest{SessionID: "sess-abc123"})
	if err != nil || !del.Deleted {
		t.Fatalf("delete = %#v err=%v", del, err)
	}

	// Logs.
	slogs.exists = true
	slogs.lines = []string{"line1"}
	sl, err := svc.SessionLogs(context.Background(), SessionLogRequest{BaseDir: "/b", SessionID: "sess-abc123", Tail: 5})
	if err != nil || len(sl.Lines) != 1 || !strings.Contains(sl.Path, "log.jsonl") {
		t.Fatalf("session logs = %#v err=%v", sl, err)
	}
	slogs.exists = false
	if _, err := svc.SessionLogs(context.Background(), SessionLogRequest{BaseDir: "/b", SessionID: "sess-abc123"}); err == nil {
		t.Fatal("want session not found")
	}
	extlogs.lines = []string{"ext1"}
	el, err := svc.ExtensionLogs(context.Background(), ExtensionLogRequest{BaseDir: "/b", Browser: "ff"})
	if err != nil || len(el.Lines) != 1 || !strings.Contains(el.Path, "extension-firefox.log.jsonl") {
		t.Fatalf("extension logs = %#v err=%v", el, err)
	}
}

func TestJobOperationsUseControlPlane(t *testing.T) {
	svc, _, ctrl, _, _, _, _, _, _ := newTestService()
	ctrl.jobResult = JobResult{JobID: "j1", OK: true, Data: map[string]any{"base64": "QUJD"}}
	got, err := svc.Eval(context.Background(), EvalRequest{SessionID: "sess-abc123", Expression: "1+1", TabID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if got.JobID != "j1" || len(ctrl.jobs) != 1 || ctrl.jobs[0].Type != JobTypeEval || ctrl.jobs[0].TabID != 7 {
		t.Fatalf("eval = %#v jobs=%#v", got, ctrl.jobs)
	}
	if gotParams := ctrl.jobs[0].Params; gotParams["expression"] != "1+1" || gotParams["expr"] != "1+1" {
		t.Fatalf("eval params = %#v", gotParams)
	}

	ctrl.jobs = nil
	if _, err := svc.Run(context.Background(), RunRequest{SessionID: "sess-abc123", Script: "document.title"}); err != nil {
		t.Fatal(err)
	}
	if ctrl.jobs[0].Params["source"] != "document.title" || ctrl.jobs[0].Params["expression"] != "document.title" {
		t.Fatalf("run params = %#v", ctrl.jobs[0].Params)
	}
	if _, err := svc.Run(context.Background(), RunRequest{SessionID: "sess-abc123", Script: "  "}); err == nil {
		t.Fatal("want empty script error")
	}

	ctrl.jobs = nil
	shot, err := svc.Screenshot(context.Background(), ScreenshotRequest{SessionID: "sess-abc123", TabID: 7})
	if err != nil || shot.Base64 != "QUJD" || ctrl.jobs[0].Type != JobTypeScreenshot {
		t.Fatalf("screenshot = %#v jobs=%#v err=%v", shot, ctrl.jobs, err)
	}

	ctrl.jobs = nil
	ctrl.jobResult = JobResult{OK: true, Data: map[string]any{"tab_id": float64(99)}}
	ct, err := svc.CreateTab(context.Background(), CreateTabRequest{SessionID: "sess-abc123", URL: "https://example.com"})
	if err != nil || ct.TabID != 99 || ctrl.jobs[0].Type != JobTypeCreateTab || ctrl.jobs[0].Params["url"] != "https://example.com" {
		t.Fatalf("create-tab = %#v jobs=%#v err=%v", ct, ctrl.jobs, err)
	}

	ctrl.jobs = nil
	ctrl.jobResult = JobResult{OK: true}
	if _, err := svc.CDP(context.Background(), CDPRequest{SessionID: "sess-abc123", Method: "Page.navigate", Params: map[string]any{"url": "https://x"}}); err != nil {
		t.Fatal(err)
	}
	if ctrl.jobs[0].Type != JobTypeCDP || ctrl.jobs[0].Params["method"] != "Page.navigate" {
		t.Fatalf("cdp job = %#v", ctrl.jobs[0])
	}
	if _, err := svc.CDP(context.Background(), CDPRequest{SessionID: "sess-abc123"}); err == nil {
		t.Fatal("want missing method error")
	}

	ctrl.jobs = nil
	ctrl.jobResult = JobResult{OK: true}
	if _, err := svc.Logs(context.Background(), LogsRequest{SessionID: "sess-abc123", Limit: 10, Level: "warn"}); err != nil {
		t.Fatal(err)
	}
	if ctrl.jobs[0].Type != JobTypeLogs || ctrl.jobs[0].Params["limit"] != 10 || ctrl.jobs[0].Params["level"] != "warn" {
		t.Fatalf("logs job = %#v", ctrl.jobs[0])
	}
}

func TestHARStartAndEndOrchestration(t *testing.T) {
	svc, _, ctrl, _, _, _, _, har, _ := newTestService()
	ctrl.snapshots = []SessionSnapshot{{SessionID: "sess-abc123", Browsers: []string{"Chrome"}}}
	ctrl.jobResult = JobResult{OK: true}
	if _, err := svc.HARStart(context.Background(), HARStartRequest{SessionID: "sess-abc123"}); err != nil {
		t.Fatal(err)
	}
	if ctrl.jobs[0].Type != JobTypeHARStart {
		t.Fatalf("har start job = %#v", ctrl.jobs[0])
	}

	payload := HAREndPayload{
		CaptureID: "cap1", ArtifactToken: "tok1",
		Tabs:      []HARExportTab{{TabID: 1, Title: "App", RequestCount: 2}},
		Artifacts: []HARArtifactDescriptor{{TabID: 1, Size: 10}},
	}
	raw, _ := json.Marshal(payload)
	var data map[string]any
	_ = json.Unmarshal(raw, &data)
	ctrl.jobResult = JobResult{OK: true, Data: data}
	ctrl.artifactData = []byte("har-bytes")
	res, err := svc.HAREnd(context.Background(), HAREndRequest{SessionID: "sess-abc123", OutputDir: "/tmp/out"})
	if err != nil {
		t.Fatal(err)
	}
	if res.OutputDir != "/tmp/out" || res.Manifest.TabCount != 1 || res.Manifest.RequestCount != 2 {
		t.Fatalf("har end result = %#v", res)
	}
	if har.preflight != 1 || len(har.artifacts) != 1 || len(har.manifests) != 1 || len(har.published) != 1 {
		t.Fatalf("har store calls = %#v", har)
	}
	if len(ctrl.artifactURLs) != 1 || !strings.Contains(ctrl.artifactURLs[0], "capture=cap1") {
		t.Fatalf("artifact urls = %v", ctrl.artifactURLs)
	}
	if res.Result.Data["output_dir"] != "/tmp/out" || res.ManifestPath != "/tmp/out/manifest.json" {
		t.Fatalf("result data = %#v", res.Result.Data)
	}
	// Missing capture metadata fails purely before touching the store.
	ctrl.artifactData = nil
	ctrl.jobResult = JobResult{OK: true, Data: map[string]any{}}
	if _, err := svc.HAREnd(context.Background(), HAREndRequest{SessionID: "sess-abc123", OutputDir: "/tmp/out2"}); err == nil {
		t.Fatal("want incomplete metadata error")
	}
}

func TestServiceResolveProxyModeUsesDeps(t *testing.T) {
	env := &fakeEnv{vals: map[string]string{}}
	cfg := &fakeConfig{proxyCfg: ProxyConfig{ServerURL: "http://cfg:1"}, proxyOK: true}
	svc := NewService(Deps{Env: env, Config: cfg})
	res, err := svc.ResolveProxyMode(ResolveProxyModeInput{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode.Source != ProxySourceConfig || cfg.configReads != 1 {
		t.Fatalf("res=%#v reads=%d", res, cfg.configReads)
	}
}
