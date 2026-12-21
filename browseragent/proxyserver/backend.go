package proxyserver

import (
	"context"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// Backend is the operation set shared by local execution (core.Service) and
// remote forwarding (Client). Both *core.Service and *Client implement it.
type Backend interface {
	SessionNew(ctx context.Context, req core.SessionNewRequest) (core.SessionNewResult, error)
	SessionInfo(ctx context.Context, req core.SessionInfoRequest) (core.SessionInfoResult, error)
	SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error)
	SessionDelete(ctx context.Context, req core.SessionDeleteRequest) (core.SessionDeleteResult, error)
	SessionLogs(ctx context.Context, req core.SessionLogRequest) (core.SessionLogResult, error)
	ExtensionLogs(ctx context.Context, req core.ExtensionLogRequest) (core.ExtensionLogResult, error)
	Eval(ctx context.Context, req core.EvalRequest) (core.JobResult, error)
	Run(ctx context.Context, req core.RunRequest) (core.JobResult, error)
	Logs(ctx context.Context, req core.LogsRequest) (core.JobResult, error)
	Screenshot(ctx context.Context, req core.ScreenshotRequest) (core.ScreenshotResult, error)
	CDP(ctx context.Context, req core.CDPRequest) (core.JobResult, error)
	CreateTab(ctx context.Context, req core.CreateTabRequest) (core.CreateTabResult, error)
	HARStart(ctx context.Context, req core.HARStartRequest) (core.HARStartResult, error)
	HAREnd(ctx context.Context, req core.HAREndRequest) (core.HAREndResult, error)
}

var (
	_ Backend = (*core.Service)(nil)
	_ Backend = (*Client)(nil)
)
