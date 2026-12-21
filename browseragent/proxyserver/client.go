package proxyserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

const defaultMaxResponseBytes int64 = 32 << 20

// Client forwards typed operations to a remote proxy server over HTTP and
// implements Backend. Construction performs no network I/O.
type Client struct {
	BaseURL          string
	HTTPClient       *http.Client
	ProtocolVersion  int
	MaxResponseBytes int64
}

// ClientOption configures Client.
type ClientOption func(*Client)

func WithHTTPClient(h *http.Client) ClientOption {
	return func(c *Client) { c.HTTPClient = h }
}

func WithProtocolVersion(v int) ClientOption {
	return func(c *Client) {
		if v > 0 {
			c.ProtocolVersion = v
		}
	}
}

func WithMaxResponseBytes(n int64) ClientOption {
	return func(c *Client) {
		if n > 0 {
			c.MaxResponseBytes = n
		}
	}
}

// NewClient validates/normalizes baseURL and returns a proxy client.
// It performs no network requests.
func NewClient(baseURL string, opts ...ClientOption) (*Client, error) {
	normalized, err := core.ValidateProxyServerURL(baseURL)
	if err != nil {
		return nil, err
	}
	c := &Client{
		BaseURL:          normalized,
		ProtocolVersion:  core.WireProtocolVersion,
		MaxResponseBytes: defaultMaxResponseBytes,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	if c.ProtocolVersion <= 0 {
		c.ProtocolVersion = core.WireProtocolVersion
	}
	if c.MaxResponseBytes <= 0 {
		c.MaxResponseBytes = defaultMaxResponseBytes
	}
	return c, nil
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return http.DefaultClient
}

func (c *Client) call(ctx context.Context, op core.Op, in any, out any) error {
	var reqRaw json.RawMessage
	if in == nil {
		reqRaw = json.RawMessage("null")
	} else {
		b, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("marshal proxy request %s: %w", op, err)
		}
		reqRaw = b
	}
	envelope, err := json.Marshal(core.WireRequest{
		ProtocolVersion: c.ProtocolVersion,
		Op:              op,
		Request:         reqRaw,
	})
	if err != nil {
		return fmt.Errorf("marshal proxy envelope %s: %w", op, err)
	}
	u := strings.TrimRight(c.BaseURL, "/") + ProxyPath
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(envelope))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("proxy request failed: %w", err)
	}
	defer res.Body.Close()

	maxResp := c.MaxResponseBytes
	if maxResp <= 0 {
		maxResp = defaultMaxResponseBytes
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxResp+1))
	if err != nil {
		return fmt.Errorf("proxy response read failed: %w", err)
	}
	if int64(len(body)) > maxResp {
		return fmt.Errorf("proxy response exceeds %d bytes", maxResp)
	}

	var wire core.WireResponse
	decodeErr := json.Unmarshal(body, &wire)
	if res.StatusCode != http.StatusOK {
		if decodeErr == nil && wire.Error != nil {
			return wire.Error
		}
		msg := strings.TrimSpace(string(body))
		return fmt.Errorf("proxy request failed: status %d: %s", res.StatusCode, msg)
	}
	if decodeErr != nil {
		return fmt.Errorf("proxy server returned invalid JSON: %w", decodeErr)
	}
	if wire.ProtocolVersion != c.ProtocolVersion {
		return core.NewOpError(core.ErrorKindInvalidArgument, "protocol_mismatch",
			fmt.Sprintf("proxy server protocol version %d does not match client %d", wire.ProtocolVersion, c.ProtocolVersion))
	}
	if !wire.OK {
		if wire.Error != nil {
			return wire.Error
		}
		return core.NewOpError(core.ErrorKindFailed, "proxy_error", "proxy server returned error without details")
	}
	if out != nil {
		trimmed := bytes.TrimSpace(wire.Result)
		if len(trimmed) == 0 {
			return fmt.Errorf("proxy %s response missing result", op)
		}
		if !bytes.Equal(trimmed, []byte("null")) {
			if err := json.Unmarshal(trimmed, out); err != nil {
				return fmt.Errorf("proxy %s result decode failed: %w", op, err)
			}
		}
	}
	return nil
}

func (c *Client) SessionNew(ctx context.Context, req core.SessionNewRequest) (core.SessionNewResult, error) {
	var out core.SessionNewResult
	return out, c.call(ctx, core.OpSessionNew, req, &out)
}

func (c *Client) SessionInfo(ctx context.Context, req core.SessionInfoRequest) (core.SessionInfoResult, error) {
	var out core.SessionInfoResult
	return out, c.call(ctx, core.OpSessionInfo, req, &out)
}

func (c *Client) SessionList(ctx context.Context, req core.SessionListRequest) (core.SessionListResult, error) {
	var out core.SessionListResult
	return out, c.call(ctx, core.OpSessionList, req, &out)
}

func (c *Client) SessionDelete(ctx context.Context, req core.SessionDeleteRequest) (core.SessionDeleteResult, error) {
	var out core.SessionDeleteResult
	return out, c.call(ctx, core.OpSessionDelete, req, &out)
}

func (c *Client) SessionLogs(ctx context.Context, req core.SessionLogRequest) (core.SessionLogResult, error) {
	var out core.SessionLogResult
	return out, c.call(ctx, core.OpSessionLog, req, &out)
}

func (c *Client) ExtensionLogs(ctx context.Context, req core.ExtensionLogRequest) (core.ExtensionLogResult, error) {
	var out core.ExtensionLogResult
	return out, c.call(ctx, core.OpExtensionLog, req, &out)
}

func (c *Client) Eval(ctx context.Context, req core.EvalRequest) (core.JobResult, error) {
	var out core.JobResult
	return out, c.call(ctx, core.OpJobEval, req, &out)
}

func (c *Client) Run(ctx context.Context, req core.RunRequest) (core.JobResult, error) {
	var out core.JobResult
	return out, c.call(ctx, core.OpJobRun, req, &out)
}

func (c *Client) Logs(ctx context.Context, req core.LogsRequest) (core.JobResult, error) {
	var out core.JobResult
	return out, c.call(ctx, core.OpJobLogs, req, &out)
}

func (c *Client) Screenshot(ctx context.Context, req core.ScreenshotRequest) (core.ScreenshotResult, error) {
	var out core.ScreenshotResult
	return out, c.call(ctx, core.OpJobScreenshot, req, &out)
}

func (c *Client) CDP(ctx context.Context, req core.CDPRequest) (core.JobResult, error) {
	var out core.JobResult
	return out, c.call(ctx, core.OpJobCDP, req, &out)
}

func (c *Client) CreateTab(ctx context.Context, req core.CreateTabRequest) (core.CreateTabResult, error) {
	var out core.CreateTabResult
	return out, c.call(ctx, core.OpJobCreateTab, req, &out)
}

func (c *Client) HARStart(ctx context.Context, req core.HARStartRequest) (core.HARStartResult, error) {
	var out core.HARStartResult
	return out, c.call(ctx, core.OpHARStart, req, &out)
}

func (c *Client) HAREnd(ctx context.Context, req core.HAREndRequest) (core.HAREndResult, error) {
	var out core.HAREndResult
	return out, c.call(ctx, core.OpHAREnd, req, &out)
}

// Health checks proxy reachability and protocol version without invoking Backend.
func (c *Client) Health(ctx context.Context) error {
	u := strings.TrimRight(c.BaseURL, "/") + HealthPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.httpClient().Do(req)
	if err != nil {
		return fmt.Errorf("proxy health request failed: %w", err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("proxy health failed: status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	var out healthResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return fmt.Errorf("proxy health invalid JSON: %w", err)
	}
	if !out.OK || out.Product != core.ProductName {
		return fmt.Errorf("proxy health: unexpected identity (ok=%v product=%q)", out.OK, out.Product)
	}
	if out.ProxyProtocol != c.ProtocolVersion {
		return core.NewOpError(core.ErrorKindInvalidArgument, "protocol_mismatch",
			fmt.Sprintf("proxy health protocol %d does not match client %d", out.ProxyProtocol, c.ProtocolVersion))
	}
	return nil
}

// Ensure errors from a wire envelope always remain usable by core.AsOpError.
func AsOpError(err error) *core.OpError {
	var oe *core.OpError
	if errors.As(err, &oe) {
		return oe
	}
	return core.AsOpError(err)
}
