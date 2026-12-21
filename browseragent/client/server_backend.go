package client

import (
	"context"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

// ServerBackend wraps a local Backend for proxy-server use, forcing all
// location fields to server-side defaults so remote clients cannot select
// paths/endpoints on the proxy-server host.
type ServerBackend struct {
	inner   proxyserver.Backend
	baseDir string
}

func NewServerBackend(inner proxyserver.Backend, baseDir string) *ServerBackend {
	return &ServerBackend{inner: inner, baseDir: baseDir}
}

func (b *ServerBackend) SessionNew(ctx context.Context, req core.SessionNewRequest) (core.SessionNewResult, error) {
	req.BaseDir = b.baseDir
	req.Addr = ""
	req.Home = ""
	return b.inner.SessionNew(ctx, req)
}
func (b *ServerBackend) SessionInfo(ctx context.Context, req core.SessionInfoRequest) (core.SessionInfoResult, error) {
	req.BaseDir, req.Addr, req.Host, req.Port = b.baseDir, "", "", 0
	return b.inner.SessionInfo(ctx, req)
}
func (b *ServerBackend) SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error) {
	req.BaseDir, req.Addr, req.Host, req.Port = b.baseDir, "", "", 0
	return b.inner.SessionList(ctx, req)
}
func (b *ServerBackend) SessionDelete(ctx context.Context, req core.SessionDeleteRequest) (core.SessionDeleteResult, error) {
	req.BaseDir, req.Addr, req.Host, req.Port = b.baseDir, "", "", 0
	return b.inner.SessionDelete(ctx, req)
}
func (b *ServerBackend) SessionLogs(ctx context.Context, req core.SessionLogRequest) (core.SessionLogResult, error) {
	req.BaseDir = b.baseDir
	return b.inner.SessionLogs(ctx, req)
}
func (b *ServerBackend) ExtensionLogs(ctx context.Context, req core.ExtensionLogRequest) (core.ExtensionLogResult, error) {
	req.BaseDir = b.baseDir
	return b.inner.ExtensionLogs(ctx, req)
}
func (b *ServerBackend) Eval(ctx context.Context, req core.EvalRequest) (core.JobResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.Eval(ctx, req)
}
func (b *ServerBackend) Run(ctx context.Context, req core.RunRequest) (core.JobResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.Run(ctx, req)
}
func (b *ServerBackend) Logs(ctx context.Context, req core.LogsRequest) (core.JobResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.Logs(ctx, req)
}
func (b *ServerBackend) Screenshot(ctx context.Context, req core.ScreenshotRequest) (core.ScreenshotResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.Screenshot(ctx, req)
}
func (b *ServerBackend) CDP(ctx context.Context, req core.CDPRequest) (core.JobResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.CDP(ctx, req)
}
func (b *ServerBackend) CreateTab(ctx context.Context, req core.CreateTabRequest) (core.CreateTabResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.CreateTab(ctx, req)
}
func (b *ServerBackend) HARStart(ctx context.Context, req core.HARStartRequest) (core.HARStartResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	return b.inner.HARStart(ctx, req)
}
func (b *ServerBackend) HAREnd(ctx context.Context, req core.HAREndRequest) (core.HAREndResult, error) {
	req.Addr, req.Host, req.Port = "", "", 0
	req.OutputDir = ""
	return b.inner.HAREnd(ctx, req)
}

var _ proxyserver.Backend = (*ServerBackend)(nil)
