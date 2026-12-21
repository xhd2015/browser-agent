package client

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

// Options configures a client backend selection.
type Options struct {
	ModeInput ModeInput

	// Local options used for local mode and proxy-server runtime.
	Local local.Options
	// ProxyClientOptions configure proxyserver.Client in proxy mode.
	ProxyClientOptions []proxyserver.ClientOption
}

// Client implements proxyserver.Backend and delegates to either local
// core.Service or a proxyserver.Client according to Mode.
type Client struct {
	Mode    ModeResult
	backend proxyserver.Backend
	local   proxyserver.Backend
	proxy   *proxyserver.Client
	isProxy bool
}

// New resolves mode and builds the selected backend. Construction performs only
// the explicit mode resolution env/config reads; it never starts daemons,
// browsers, extensions or local log/file stores in proxy mode.
func New(opts Options) (*Client, ModeResult, error) {
	modeRes, err := ResolveMode(opts.ModeInput)
	if err != nil {
		return nil, ModeResult{}, err
	}
	c := &Client{Mode: modeRes, isProxy: modeRes.Mode.Kind == core.ProxyModeProxy}
	if c.isProxy {
		pc, err := proxyserver.NewClient(modeRes.Mode.ServerURL, opts.ProxyClientOptions...)
		if err != nil {
			return nil, ModeResult{}, err
		}
		c.proxy = pc
		c.backend = pc
		return c, modeRes, nil
	}
	localOpts := opts.Local
	if localOpts.Env == nil {
		localOpts.Env = envForMode(opts.ModeInput)
	}
	if localOpts.Home == "" {
		localOpts.Home = strings.TrimSpace(opts.ModeInput.Home)
	}
	l := local.New(localOpts)
	svc := core.NewService(l.Deps())
	c.local = svc
	c.backend = svc
	return c, modeRes, nil
}

// NewLocalBackend constructs a local core.Service backend from local options,
// with lazy path defaults. It does not perform side effects at construction.
func NewLocalBackend(localOpts local.Options) proxyserver.Backend {
	return core.NewService(local.New(localOpts).Deps())
}

// IsProxy reports whether the client forwards to a proxy server.
func (c *Client) IsProxy() bool { return c.isProxy }

// Warnings returns mode-resolution warnings.
func (c *Client) Warnings() []string {
	if c == nil {
		return nil
	}
	return c.Mode.Warnings
}

func (c *Client) sanitizeSessionNew(r core.SessionNewRequest) core.SessionNewRequest {
	if c.isProxy {
		r.BaseDir = ""
		r.Addr = ""
		r.Home = ""
		r.TakeoverForeignDaemon = false
	}
	return r
}
func (c *Client) sanitizeSessionInfo(r core.SessionInfoRequest) core.SessionInfoRequest {
	if c.isProxy {
		r.BaseDir, r.Addr, r.Host, r.Port = "", "", "", 0
	}
	return r
}
func (c *Client) sanitizeSessionList(r core.SessionListRequest) core.SessionListRequest {
	if c.isProxy {
		r.BaseDir, r.Addr, r.Host, r.Port = "", "", "", 0
	}
	return r
}
func (c *Client) sanitizeSessionDelete(r core.SessionDeleteRequest) core.SessionDeleteRequest {
	if c.isProxy {
		r.BaseDir, r.Addr, r.Host, r.Port = "", "", "", 0
	}
	return r
}
func (c *Client) sanitizeSessionLog(r core.SessionLogRequest) core.SessionLogRequest {
	if c.isProxy {
		r.BaseDir = ""
	}
	return r
}
func (c *Client) sanitizeExtensionLog(r core.ExtensionLogRequest) core.ExtensionLogRequest {
	if c.isProxy {
		r.BaseDir = ""
	}
	return r
}
func (c *Client) sanitizeEval(r core.EvalRequest) core.EvalRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeRun(r core.RunRequest) core.RunRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeLogs(r core.LogsRequest) core.LogsRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeScreenshot(r core.ScreenshotRequest) core.ScreenshotRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeCDP(r core.CDPRequest) core.CDPRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeCreateTab(r core.CreateTabRequest) core.CreateTabRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeHARStart(r core.HARStartRequest) core.HARStartRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
	}
	return r
}
func (c *Client) sanitizeHAREnd(r core.HAREndRequest) core.HAREndRequest {
	if c.isProxy {
		r.Addr, r.Host, r.Port = "", "", 0
		r.OutputDir = ""
	}
	return r
}

func (c *Client) SessionNew(ctx context.Context, req core.SessionNewRequest) (core.SessionNewResult, error) {
	return c.backend.SessionNew(ctx, c.sanitizeSessionNew(req))
}
func (c *Client) SessionInfo(ctx context.Context, req core.SessionInfoRequest) (core.SessionInfoResult, error) {
	return c.backend.SessionInfo(ctx, c.sanitizeSessionInfo(req))
}
func (c *Client) SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error) {
	return c.backend.SessionList(ctx, c.sanitizeSessionList(req))
}
func (c *Client) SessionDelete(ctx context.Context, req core.SessionDeleteRequest) (core.SessionDeleteResult, error) {
	return c.backend.SessionDelete(ctx, c.sanitizeSessionDelete(req))
}
func (c *Client) SessionLogs(ctx context.Context, req core.SessionLogRequest) (core.SessionLogResult, error) {
	return c.backend.SessionLogs(ctx, c.sanitizeSessionLog(req))
}
func (c *Client) ExtensionLogs(ctx context.Context, req core.ExtensionLogRequest) (core.ExtensionLogResult, error) {
	return c.backend.ExtensionLogs(ctx, c.sanitizeExtensionLog(req))
}
func (c *Client) Eval(ctx context.Context, req core.EvalRequest) (core.JobResult, error) {
	return c.backend.Eval(ctx, c.sanitizeEval(req))
}
func (c *Client) Run(ctx context.Context, req core.RunRequest) (core.JobResult, error) {
	return c.backend.Run(ctx, c.sanitizeRun(req))
}
func (c *Client) Logs(ctx context.Context, req core.LogsRequest) (core.JobResult, error) {
	return c.backend.Logs(ctx, c.sanitizeLogs(req))
}
func (c *Client) Screenshot(ctx context.Context, req core.ScreenshotRequest) (core.ScreenshotResult, error) {
	return c.backend.Screenshot(ctx, c.sanitizeScreenshot(req))
}
func (c *Client) CDP(ctx context.Context, req core.CDPRequest) (core.JobResult, error) {
	return c.backend.CDP(ctx, c.sanitizeCDP(req))
}
func (c *Client) CreateTab(ctx context.Context, req core.CreateTabRequest) (core.CreateTabResult, error) {
	return c.backend.CreateTab(ctx, c.sanitizeCreateTab(req))
}
func (c *Client) HARStart(ctx context.Context, req core.HARStartRequest) (core.HARStartResult, error) {
	return c.backend.HARStart(ctx, c.sanitizeHARStart(req))
}
func (c *Client) HAREnd(ctx context.Context, req core.HAREndRequest) (core.HAREndResult, error) {
	return c.backend.HAREnd(ctx, c.sanitizeHAREnd(req))
}

// Health checks remote proxy connectivity when running in proxy mode.
func (c *Client) Health(ctx context.Context) error {
	if c == nil || !c.isProxy || c.proxy == nil {
		return nil
	}
	return c.proxy.Health(ctx)
}

// Compile-time interface check.
var _ proxyserver.Backend = (*Client)(nil)

// ContextWithTimeout is a helper for CLI job calls.
func ContextWithTimeout(ctx context.Context, timeoutMS int64) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	if timeoutMS <= 0 {
		return context.WithCancel(ctx)
	}
	d := time.Duration(timeoutMS)*time.Millisecond + 5*time.Second
	if d < 20*time.Second {
		d = 20 * time.Second
	}
	return context.WithTimeout(ctx, d)
}

// Ensure fmt is referenced for future error wrapping compatibility.
var _ = fmt.Sprintf
