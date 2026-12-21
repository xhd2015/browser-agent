package proxyserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

func encodeWire(t *testing.T, op core.Op, req any, version int) []byte {
	t.Helper()
	var reqRaw json.RawMessage
	if req == nil {
		reqRaw = json.RawMessage("null")
	} else {
		b, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("marshal req: %v", err)
		}
		reqRaw = b
	}
	if version == 0 {
		version = core.WireProtocolVersion
	}
	raw, err := json.Marshal(core.WireRequest{ProtocolVersion: version, Op: op, Request: reqRaw})
	if err != nil {
		t.Fatalf("marshal wire: %v", err)
	}
	return raw
}

func postProxy(t *testing.T, h http.Handler, raw []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, ProxyPath, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeWireResponse(t *testing.T, rec *httptest.ResponseRecorder) core.WireResponse {
	t.Helper()
	var resp core.WireResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode wire response %q: %v", rec.Body.String(), err)
	}
	return resp
}

func callOp[T any](t *testing.T, h http.Handler, op core.Op, req any) T {
	t.Helper()
	rec := postProxy(t, h, encodeWire(t, op, req, 0))
	if rec.Code != http.StatusOK {
		t.Fatalf("op %s status = %d body=%s", op, rec.Code, rec.Body.String())
	}
	resp := decodeWireResponse(t, rec)
	if !resp.OK || resp.Error != nil {
		t.Fatalf("op %s response OK=%v err=%#v", op, resp.OK, resp.Error)
	}
	var out T
	if err := json.Unmarshal(resp.Result, &out); err != nil {
		t.Fatalf("op %s decode result %s: %v", op, resp.Result, err)
	}
	return out
}

func TestHandlerHealthAndPaths(t *testing.T) {
	fb := &fakeBackend{}
	h := NewHandler(fb)
	req := httptest.NewRequest(http.MethodGet, HealthPath, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}
	if fb.calls != 0 {
		t.Fatal("health called backend")
	}
	var hr map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &hr); err != nil {
		t.Fatal(err)
	}
	if hr["ok"] != true || hr["product"] != core.ProductName || hr["proxy_protocol"].(float64) != float64(core.WireProtocolVersion) {
		t.Fatalf("health = %#v", hr)
	}
	// Wrong method on health.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, HealthPath, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("health POST status = %d", rec.Code)
	}
	// Unknown path.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown path status = %d", rec.Code)
	}
}

func TestHandlerDispatchesEveryOp(t *testing.T) {
	h := NewHandler(&fakeBackend{})
	if r := callOp[core.SessionNewResult](t, h, core.OpSessionNew, core.SessionNewRequest{BaseDir: "/b", SessionID: "s1", Browser: "firefox"}); r.SessionID != "s1" || r.Output != "/b" || r.Browser != "firefox" {
		t.Fatalf("session.new result = %#v", r)
	}
	if r := callOp[core.SessionInfoResult](t, h, core.OpSessionInfo, core.SessionInfoRequest{SessionID: "s2", FetchBrowser: true}); r.Snapshot.SessionID != "s2" || r.Browser["fetch"] != true {
		t.Fatalf("session.info result = %#v", r)
	}
	if r := callOp[core.SessionListResult](t, h, core.OpSessionList, core.SessionListRequest{BaseDir: "/list"}); len(r.Sessions) != 1 || r.Sessions[0].SessionID != "/list" {
		t.Fatalf("session.list result = %#v", r)
	}
	if r := callOp[core.SessionDeleteResult](t, h, core.OpSessionDelete, core.SessionDeleteRequest{SessionID: "s3"}); r.SessionID != "s3" || !r.Deleted {
		t.Fatalf("session.delete result = %#v", r)
	}
	if r := callOp[core.SessionLogResult](t, h, core.OpSessionLog, core.SessionLogRequest{SessionID: "logid", BaseDir: "/base"}); r.Path != "logid" || len(r.Lines) != 1 || r.Lines[0] != "/base" {
		t.Fatalf("session.log result = %#v", r)
	}
	if r := callOp[core.ExtensionLogResult](t, h, core.OpExtensionLog, core.ExtensionLogRequest{Browser: "firefox", BaseDir: "/base"}); r.Path != "firefox" || len(r.Lines) != 1 {
		t.Fatalf("extension.log result = %#v", r)
	}
	if r := callOp[core.JobResult](t, h, core.OpJobEval, core.EvalRequest{SessionID: "s4", Expression: "1+1", TabID: 7}); r.JobID != "1+1" || r.Data["tab_id"].(float64) != 7 {
		t.Fatalf("job.eval result = %#v", r)
	}
	if r := callOp[core.JobResult](t, h, core.OpJobRun, core.RunRequest{SessionID: "s4", Script: "src", Path: "x.js"}); r.JobID != "src" || r.Data["path"] != "x.js" {
		t.Fatalf("job.run result = %#v", r)
	}
	if r := callOp[core.JobResult](t, h, core.OpJobLogs, core.LogsRequest{SessionID: "s4", Level: "warn", Limit: 3}); r.JobID != "warn" || r.Data["limit"].(float64) != 3 {
		t.Fatalf("job.logs result = %#v", r)
	}
	if r := callOp[core.ScreenshotResult](t, h, core.OpJobScreenshot, core.ScreenshotRequest{SessionID: "s5"}); r.Base64 != "QUJD" || len(r.Data) != 2 {
		t.Fatalf("job.screenshot result = %#v", r)
	}
	if r := callOp[core.JobResult](t, h, core.OpJobCDP, core.CDPRequest{SessionID: "s5", Method: "Page.navigate", Params: map[string]any{"url": "u"}}); r.JobID != "Page.navigate" || r.Data["params"].(map[string]any)["url"] != "u" {
		t.Fatalf("job.cdp result = %#v", r)
	}
	if r := callOp[core.CreateTabResult](t, h, core.OpJobCreateTab, core.CreateTabRequest{SessionID: "s6", URL: "https://x"}); r.TabID != 42 || r.Result.JobID != "https://x" {
		t.Fatalf("job.create_tab result = %#v", r)
	}
	if r := callOp[core.HARStartResult](t, h, core.OpHARStart, core.HARStartRequest{SessionID: "s7"}); r.Result.JobID != "s7" {
		t.Fatalf("har.start result = %#v", r)
	}
	if r := callOp[core.HAREndResult](t, h, core.OpHAREnd, core.HAREndRequest{SessionID: "s7", OutputDir: "/out"}); r.Manifest.SessionID != "s7" || len(r.Artifacts) != 1 || string(r.Artifacts[0].Data) != "har" {
		t.Fatalf("har.end result = %#v", r)
	}
}

func TestHandlerProtocolErrorsAndBackendErrors(t *testing.T) {
	h := NewHandler(&fakeBackend{})
	// Invalid JSON.
	rec := postProxy(t, h, []byte("{"))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad JSON status = %d", rec.Code)
	}
	if wr := decodeWireResponse(t, rec); wr.OK || wr.Error == nil || wr.Error.Code != "invalid_json" {
		t.Fatalf("bad JSON resp = %#v", wr)
	}
	// Version mismatch.
	rec = postProxy(t, h, encodeWire(t, core.OpSessionList, core.SessionListRequest{}, 99))
	if rec.Code != http.StatusBadRequest || decodeWireResponse(t, rec).Error.Code != "protocol_mismatch" {
		t.Fatalf("version mismatch: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Unknown op (bypass EncodeWireRequest validation).
	raw := []byte(`{"protocol_version":1,"op":"nope","request":{}}`)
	rec = postProxy(t, h, raw)
	if rec.Code != http.StatusBadRequest || decodeWireResponse(t, rec).Error.Code != "unknown_op" {
		t.Fatalf("unknown op: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Invalid typed request: session.new request is a JSON string.
	raw = []byte(`{"protocol_version":1,"op":"session.new","request":"bad"}`)
	rec = postProxy(t, h, raw)
	if rec.Code != http.StatusBadRequest || decodeWireResponse(t, rec).Error.Code != "invalid_request" {
		t.Fatalf("invalid typed request: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Method not allowed.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, ProxyPath, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET proxy status = %d", rec.Code)
	}
	// Content-Type enforcement.
	req := httptest.NewRequest(http.MethodPost, ProxyPath, bytes.NewReader(encodeWire(t, core.OpSessionList, core.SessionListRequest{}, 0)))
	req.Header.Set("Content-Type", "text/plain")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("content-type status = %d", rec.Code)
	}
	// Body too large.
	small := NewHandler(&fakeBackend{}, WithMaxRequestBytes(16))
	rec = postProxy(t, small, encodeWire(t, core.OpSessionList, core.SessionListRequest{BaseDir: strings.Repeat("x", 100)}, 0))
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("too large status = %d body=%s", rec.Code, rec.Body.String())
	}
	// Backend OpError -> HTTP 200 with envelope error preserving kind/code/message.
	fb := &fakeBackend{errByOp: map[core.Op]error{
		core.OpSessionDelete: core.NewOpError(core.ErrorKindConflict, "extension_connected", "cannot delete session: extension connected"),
		core.OpJobEval:       errors.New("boom"),
	}}
	h2 := NewHandler(fb)
	rec = postProxy(t, h2, encodeWire(t, core.OpSessionDelete, core.SessionDeleteRequest{SessionID: "s"}, 0))
	if rec.Code != http.StatusOK {
		t.Fatalf("backend error status = %d", rec.Code)
	}
	wr := decodeWireResponse(t, rec)
	if wr.OK || wr.Error == nil || wr.Error.Kind != core.ErrorKindConflict || wr.Error.Code != "extension_connected" || !strings.Contains(wr.Error.Message, "extension connected") {
		t.Fatalf("backend error resp = %#v", wr)
	}
	rec = postProxy(t, h2, encodeWire(t, core.OpJobEval, core.EvalRequest{SessionID: "s", Expression: "1"}, 0))
	wr = decodeWireResponse(t, rec)
	if rec.Code != http.StatusOK || wr.OK || wr.Error == nil || wr.Error.Kind != core.ErrorKindFailed || wr.Error.Message != "boom" {
		t.Fatalf("generic backend error resp = %#v", wr)
	}
	// nil backend.
	rec = postProxy(t, NewHandler(nil), encodeWire(t, core.OpSessionList, core.SessionListRequest{}, 0))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("nil backend status = %d", rec.Code)
	}
	_ = fmt.Sprint
}
