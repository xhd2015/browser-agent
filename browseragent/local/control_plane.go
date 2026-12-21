package local

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// HTTPControlPlane implements core.ControlPlane against a local daemon HTTP API.
// Constructing it performs no network I/O.
type HTTPControlPlane struct {
	Client *http.Client
}

func (c *HTTPControlPlane) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return http.DefaultClient
}

func trimBase(base string) string {
	return strings.TrimRight(strings.TrimSpace(base), "/")
}

func (c *HTTPControlPlane) doJSON(ctx context.Context, method, rawURL string, body any) (int, []byte, error) {
	var rdr io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rdr = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, rdr)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.client().Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, out, nil
}

func apiError(status int, body []byte) error {
	msg := strings.TrimSpace(string(body))
	var obj map[string]any
	if json.Unmarshal(body, &obj) == nil {
		if m, _ := obj["message"].(string); strings.TrimSpace(m) != "" {
			msg = strings.TrimSpace(m)
		} else if m, _ := obj["error"].(string); strings.TrimSpace(m) != "" {
			msg = strings.TrimSpace(m)
		}
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	kind := core.ErrorKindFailed
	code := "http_error"
	switch status {
	case http.StatusBadRequest:
		kind, code = core.ErrorKindInvalidArgument, "invalid_argument"
	case http.StatusNotFound:
		kind, code = core.ErrorKindNotFound, "not_found"
	case http.StatusConflict:
		kind, code = core.ErrorKindConflict, "conflict"
	case http.StatusServiceUnavailable:
		kind, code = core.ErrorKindUnavailable, "unavailable"
	}
	return core.NewOpError(kind, code, fmt.Sprintf("status %d: %s", status, msg))
}

func (c *HTTPControlPlane) Health(ctx context.Context, baseURL string) (bool, error) {
	hp, err := c.DaemonHealth(ctx, baseURL)
	if err != nil {
		return false, err
	}
	if !hp.OK {
		return false, fmt.Errorf("health: daemon reported not ok")
	}
	if hp.Product != "" && hp.Product != core.ProductName {
		return false, fmt.Errorf("health: unexpected product %q", hp.Product)
	}
	return true, nil
}

// DaemonHealth reads the control-plane health payload, including the base
// directory that owns the daemon.
func (c *HTTPControlPlane) DaemonHealth(ctx context.Context, baseURL string) (core.DaemonHealth, error) {
	status, body, err := c.doJSON(ctx, http.MethodGet, trimBase(baseURL)+"/v1/health", nil)
	if err != nil {
		return core.DaemonHealth{}, err
	}
	if status != http.StatusOK {
		return core.DaemonHealth{}, fmt.Errorf("health: status %d", status)
	}
	var hp core.DaemonHealth
	if err := json.Unmarshal(body, &hp); err != nil {
		return core.DaemonHealth{}, fmt.Errorf("health: invalid JSON: %w", err)
	}
	return hp, nil
}

// ListExtensionConnections returns connected direct-mode extension instances
// from /v1/connections. Older daemons without this endpoint return none.
func (c *HTTPControlPlane) ListExtensionConnections(ctx context.Context, baseURL string) ([]string, error) {
	status, body, err := c.doJSON(ctx, http.MethodGet, trimBase(baseURL)+"/v1/connections", nil)
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("GET /v1/connections: status %d", status)
	}
	var payload struct {
		Connections []struct {
			InstanceID string `json:"instance_id"`
			Connected  bool   `json:"connected"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf("GET /v1/connections: invalid JSON: %w", err)
	}
	var out []string
	for _, connection := range payload.Connections {
		if connection.Connected {
			out = append(out, connection.InstanceID)
		}
	}
	return out, nil
}

func (c *HTTPControlPlane) CreateSession(ctx context.Context, baseURL string, req core.CreateSessionRequest) (core.CreateSessionResult, error) {
	payload := map[string]any{}
	if strings.TrimSpace(req.SessionID) != "" {
		payload["session_id"] = strings.TrimSpace(req.SessionID)
	}
	if strings.TrimSpace(req.Browser) != "" {
		payload["browser"] = strings.TrimSpace(req.Browser)
	}
	status, body, err := c.doJSON(ctx, http.MethodPost, trimBase(baseURL)+"/v1/sessions", payload)
	if err != nil {
		return core.CreateSessionResult{}, fmt.Errorf("POST /v1/sessions: %w", err)
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return core.CreateSessionResult{}, apiError(status, body)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		return core.CreateSessionResult{}, fmt.Errorf("POST /v1/sessions: invalid JSON: %w", err)
	}
	str := func(key string) string { s, _ := out[key].(string); return s }
	res := core.CreateSessionResult{
		SessionID:  str("session_id"),
		SessionURL: str("session_url"),
		SessionDir: str("session_dir"),
		MetaPath:   str("meta_path"),
		SystemPath: str("system_path"),
	}
	if res.SessionID == "" {
		return core.CreateSessionResult{}, fmt.Errorf("POST /v1/sessions: missing session_id")
	}
	return res, nil
}

func (c *HTTPControlPlane) GetSession(ctx context.Context, baseURL, sessionID string) (core.SessionSnapshot, error) {
	u := trimBase(baseURL) + "/v1/session?session=" + url.QueryEscape(sessionID)
	status, body, err := c.doJSON(ctx, http.MethodGet, u, nil)
	if err != nil {
		return core.SessionSnapshot{}, fmt.Errorf("GET /v1/session: %w", err)
	}
	if status != http.StatusOK {
		return core.SessionSnapshot{}, apiError(status, body)
	}
	var snap core.SessionSnapshot
	if err := json.Unmarshal(body, &snap); err != nil {
		return core.SessionSnapshot{}, fmt.Errorf("GET /v1/session: invalid JSON: %w", err)
	}
	return snap, nil
}

func (c *HTTPControlPlane) ListSessions(ctx context.Context, baseURL string) ([]core.SessionSnapshot, error) {
	status, body, err := c.doJSON(ctx, http.MethodGet, trimBase(baseURL)+"/v1/sessions", nil)
	if err != nil {
		return nil, fmt.Errorf("GET /v1/sessions: %w", err)
	}
	if status != http.StatusOK {
		return nil, apiError(status, body)
	}
	var list []core.SessionSnapshot
	if len(bytes.TrimSpace(body)) == 0 {
		return []core.SessionSnapshot{}, nil
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("GET /v1/sessions: invalid JSON: %w", err)
	}
	if list == nil {
		list = []core.SessionSnapshot{}
	}
	return list, nil
}

func (c *HTTPControlPlane) DeleteSession(ctx context.Context, baseURL, sessionID string) (core.DeleteSessionOutcome, error) {
	u := trimBase(baseURL) + "/v1/session?session=" + url.QueryEscape(sessionID)
	status, body, err := c.doJSON(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return core.DeleteSessionOutcome{}, fmt.Errorf("DELETE /v1/session: %w", err)
	}
	return core.DeleteSessionOutcome{Status: status, Body: string(body)}, nil
}

func (c *HTTPControlPlane) SubmitJob(ctx context.Context, baseURL string, req core.JobRequest) (core.JobResult, error) {
	if req.TabIndex > 0 {
		if req.TabID > 0 {
			return core.JobResult{}, core.NewOpError(core.ErrorKindInvalidArgument, "invalid_argument", "cannot use both tab_id and tab_index")
		}
		tabID, err := c.resolveTabIndex(ctx, baseURL, req.SessionID, req.TabIndex)
		if err != nil {
			return core.JobResult{}, err
		}
		req.TabID = tabID
	}
	return c.submitJobRaw(ctx, baseURL, req)
}

func (c *HTTPControlPlane) resolveTabIndex(ctx context.Context, baseURL, sessionID string, idx int) (int64, error) {
	if idx < 1 {
		return 0, core.NewOpError(core.ErrorKindInvalidArgument, "invalid_argument", fmt.Sprintf("invalid --tab-index %d (must be 1-based positive integer)", idx))
	}
	info, err := c.submitJobRaw(ctx, baseURL, core.JobRequest{
		SessionID: sessionID,
		Type:      core.JobTypeInfo,
		Params:    map[string]any{},
		TimeoutMS: 15000,
	})
	if err != nil {
		return 0, fmt.Errorf("resolve --tab-index: %w", err)
	}
	if !info.OK {
		return 0, fmt.Errorf("resolve --tab-index: info job failed: %s", info.Error)
	}
	tabs, _ := info.Data["tabs"].([]any)
	for _, item := range tabs {
		tab, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if int64Field(tab["index"]) == int64(idx) {
			id := int64Field(tab["id"])
			if id == 0 {
				id = int64Field(tab["tab_id"])
			}
			if id > 0 {
				return id, nil
			}
		}
	}
	return 0, fmt.Errorf("tab_index %d not found in session window tab list", idx)
}

func int64Field(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int:
		return int64(n)
	case int64:
		return n
	case json.Number:
		i, _ := n.Int64()
		return i
	default:
		return 0
	}
}

func (c *HTTPControlPlane) submitJobRaw(ctx context.Context, baseURL string, req core.JobRequest) (core.JobResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return core.JobResult{}, core.NewOpError(core.ErrorKindInvalidArgument, "invalid_argument", "session id required")
	}
	if !core.IsKnownJobType(req.Type) {
		return core.JobResult{}, core.NewOpError(core.ErrorKindInvalidArgument, "invalid_argument", fmt.Sprintf("unknown job type %q", req.Type))
	}
	timeoutMS := req.TimeoutMS
	if timeoutMS <= 0 {
		timeoutMS = core.DefaultJobTimeoutMS(req.Type)
	}
	params := req.Params
	if params == nil {
		params = map[string]any{}
	}
	payload := map[string]any{
		"session_id": strings.TrimSpace(req.SessionID),
		"type":       req.Type,
		"params":     params,
		"timeout_ms": timeoutMS,
	}
	if req.TabID > 0 {
		payload["tab_id"] = req.TabID
	}
	if req.WindowID != 0 {
		payload["window_id"] = req.WindowID
	}
	httpTO := time.Duration(timeoutMS)*time.Millisecond + 5*time.Second
	if httpTO < 20*time.Second {
		httpTO = 20 * time.Second
	}
	jobCtx, cancel := context.WithTimeout(ctx, httpTO)
	defer cancel()
	status, body, err := c.doJSON(jobCtx, http.MethodPost, trimBase(baseURL)+"/v1/jobs", payload)
	if err != nil {
		return core.JobResult{}, fmt.Errorf("%s request failed: %w", req.Type, err)
	}
	if status != http.StatusOK {
		return core.JobResult{}, apiError(status, body)
	}
	var result core.JobResult
	if err := json.Unmarshal(body, &result); err != nil {
		return core.JobResult{}, fmt.Errorf("%s returned invalid JSON: %w", req.Type, err)
	}
	return result, nil
}

func (c *HTTPControlPlane) DeleteHARCapture(ctx context.Context, baseURL, sessionID, captureID, token string) error {
	values := url.Values{}
	values.Set("session", sessionID)
	values.Set("capture", captureID)
	values.Set("token", token)
	u := trimBase(baseURL) + "/v1/har/capture?" + values.Encode()
	status, body, err := c.doJSON(ctx, http.MethodDelete, u, nil)
	if err != nil {
		return fmt.Errorf("HAR capture cleanup: %w", err)
	}
	if status != http.StatusOK {
		return apiError(status, body)
	}
	return nil
}

func (c *HTTPControlPlane) FetchArtifact(ctx context.Context, artifactURL string) ([]byte, error) {
	artCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(artCtx, http.MethodGet, artifactURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download artifact failed: status %d: %s", res.StatusCode, strings.TrimSpace(string(body)))
	}
	return body, nil
}
