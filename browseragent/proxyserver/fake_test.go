package proxyserver

import (
	"context"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

type fakeBackend struct {
	op      core.Op
	calls   int
	err     error
	errByOp map[core.Op]error
	lastReq any
}

func (f *fakeBackend) record(op core.Op, req any) error {
	f.op = op
	f.calls++
	f.lastReq = req
	if f.errByOp != nil {
		if err := f.errByOp[op]; err != nil {
			return err
		}
	}
	return f.err
}

func (f *fakeBackend) SessionNew(ctx context.Context, req core.SessionNewRequest) (core.SessionNewResult, error) {
	return core.SessionNewResult{SessionID: req.SessionID, Output: req.BaseDir, Browser: req.Browser}, f.record(core.OpSessionNew, req)
}
func (f *fakeBackend) SessionInfo(ctx context.Context, req core.SessionInfoRequest) (core.SessionInfoResult, error) {
	return core.SessionInfoResult{Snapshot: core.SessionSnapshot{SessionID: req.SessionID}, Browser: map[string]any{"fetch": req.FetchBrowser}}, f.record(core.OpSessionInfo, req)
}
func (f *fakeBackend) SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error) {
	return core.SessionListResult{Sessions: []core.SessionSnapshot{{SessionID: req.BaseDir}}}, f.record(core.OpSessionList, req)
}
func (f *fakeBackend) SessionDelete(ctx context.Context, req core.SessionDeleteRequest) (core.SessionDeleteResult, error) {
	return core.SessionDeleteResult{SessionID: req.SessionID, Deleted: true}, f.record(core.OpSessionDelete, req)
}
func (f *fakeBackend) SessionLogs(ctx context.Context, req core.SessionLogRequest) (core.SessionLogResult, error) {
	return core.SessionLogResult{Path: req.SessionID, Lines: []string{req.BaseDir}}, f.record(core.OpSessionLog, req)
}
func (f *fakeBackend) ExtensionLogs(ctx context.Context, req core.ExtensionLogRequest) (core.ExtensionLogResult, error) {
	return core.ExtensionLogResult{Path: req.Browser, Lines: []string{req.BaseDir}}, f.record(core.OpExtensionLog, req)
}
func (f *fakeBackend) Eval(ctx context.Context, req core.EvalRequest) (core.JobResult, error) {
	return core.JobResult{JobID: req.Expression, OK: true, Data: map[string]any{"tab_id": req.TabID}}, f.record(core.OpJobEval, req)
}
func (f *fakeBackend) Run(ctx context.Context, req core.RunRequest) (core.JobResult, error) {
	return core.JobResult{JobID: req.Script, OK: true, Data: map[string]any{"path": req.Path}}, f.record(core.OpJobRun, req)
}
func (f *fakeBackend) Logs(ctx context.Context, req core.LogsRequest) (core.JobResult, error) {
	return core.JobResult{JobID: req.Level, OK: true, Data: map[string]any{"limit": req.Limit}}, f.record(core.OpJobLogs, req)
}
func (f *fakeBackend) Screenshot(ctx context.Context, req core.ScreenshotRequest) (core.ScreenshotResult, error) {
	return core.ScreenshotResult{Result: core.JobResult{JobID: req.SessionID, OK: true}, Base64: "QUJD", Data: []byte{1, 2}}, f.record(core.OpJobScreenshot, req)
}
func (f *fakeBackend) CDP(ctx context.Context, req core.CDPRequest) (core.JobResult, error) {
	return core.JobResult{JobID: req.Method, OK: true, Data: map[string]any{"params": req.Params}}, f.record(core.OpJobCDP, req)
}
func (f *fakeBackend) CreateTab(ctx context.Context, req core.CreateTabRequest) (core.CreateTabResult, error) {
	return core.CreateTabResult{Result: core.JobResult{JobID: req.URL, OK: true}, TabID: 42}, f.record(core.OpJobCreateTab, req)
}
func (f *fakeBackend) HARStart(ctx context.Context, req core.HARStartRequest) (core.HARStartResult, error) {
	return core.HARStartResult{Result: core.JobResult{JobID: req.SessionID, OK: true}}, f.record(core.OpHARStart, req)
}
func (f *fakeBackend) HAREnd(ctx context.Context, req core.HAREndRequest) (core.HAREndResult, error) {
	return core.HAREndResult{
		Result:    core.JobResult{JobID: req.SessionID, OK: true},
		OutputDir: req.OutputDir,
		Manifest:  core.HARManifest{SchemaVersion: 1, SessionID: req.SessionID},
		Artifacts: []core.HARArtifactFile{{Name: "tab-1.har", Data: []byte("har")}},
	}, f.record(core.OpHAREnd, req)
}
