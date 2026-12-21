package core

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// SessionNewRequest is the transport-neutral session new input.
type SessionNewRequest struct {
	BaseDir                          string `json:"base_dir,omitempty"`
	Addr                             string `json:"addr,omitempty"`
	SessionID                        string `json:"session_id,omitempty"`
	Browser                          string `json:"browser,omitempty"`
	NoOpenChrome                     bool   `json:"no_open_chrome,omitempty"`
	NoWait                           bool   `json:"no_wait,omitempty"`
	NoWakeupWorkaround               bool   `json:"no_wakeup_workaround,omitempty"`
	AdhocBrowserProfile              bool   `json:"adhoc_browser_profile,omitempty"`
	TakeoverForeignDaemon            bool   `json:"takeover_foreign_daemon,omitempty"`
	Home                             string `json:"home,omitempty"`
	WaitExtensionTimeoutMilliseconds int64  `json:"wait_extension_timeout_ms,omitempty"`
}

type SessionNewResult struct {
	SessionID            string   `json:"session_id"`
	SessionURL           string   `json:"session_url,omitempty"`
	BaseURL              string   `json:"base_url,omitempty"`
	Browser              string   `json:"browser,omitempty"`
	ExtensionInstallPath string   `json:"extension_install_path,omitempty"`
	AdhocDataDir         string   `json:"adhoc_data_dir,omitempty"`
	Output               string   `json:"output,omitempty"`
	Attached             bool     `json:"attached,omitempty"`
	Warnings             []string `json:"warnings,omitempty"`
	StderrLines          []string `json:"stderr_lines,omitempty"`
}

type SessionInfoRequest struct {
	BaseDir              string `json:"base_dir,omitempty"`
	Addr                 string `json:"addr,omitempty"`
	Host                 string `json:"host,omitempty"`
	Port                 int    `json:"port,omitempty"`
	SessionID            string `json:"session_id"`
	JSON                 bool   `json:"json,omitempty"`
	FetchBrowser         bool   `json:"fetch_browser,omitempty"`
	BrowserTimeoutMillis int64  `json:"browser_timeout_ms,omitempty"`
}

type SessionInfoResult struct {
	Snapshot SessionSnapshot `json:"snapshot"`
	Browser  map[string]any  `json:"browser,omitempty"`
}

type SessionListRequest struct {
	BaseDir string `json:"base_dir,omitempty"`
	Addr    string `json:"addr,omitempty"`
	Host    string `json:"host,omitempty"`
	Port    int    `json:"port,omitempty"`
}

type SessionListResult struct {
	Sessions []SessionSnapshot `json:"sessions"`
}

type SessionDeleteRequest struct {
	BaseDir   string `json:"base_dir,omitempty"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	SessionID string `json:"session_id"`
}

type SessionDeleteResult struct {
	SessionID string `json:"session_id"`
	Deleted   bool   `json:"deleted"`
}

type SessionLogRequest struct {
	BaseDir   string `json:"base_dir,omitempty"`
	SessionID string `json:"session_id"`
	Tail      int    `json:"tail,omitempty"`
}

type SessionLogResult struct {
	Path  string   `json:"path,omitempty"`
	Lines []string `json:"lines,omitempty"`
}

type ExtensionLogRequest struct {
	BaseDir string `json:"base_dir,omitempty"`
	Browser string `json:"browser,omitempty"`
	Tail    int    `json:"tail,omitempty"`
}

type ExtensionLogResult struct {
	Path  string   `json:"path,omitempty"`
	Lines []string `json:"lines,omitempty"`
}

// Job shorthand requests share JobRequest; typed aliases clarify call sites.
type EvalRequest struct {
	SessionID  string `json:"session_id"`
	Addr       string `json:"addr,omitempty"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	Expression string `json:"expression"`
	TabID      int64  `json:"tab_id,omitempty"`
	TabIndex   int    `json:"tab_index,omitempty"`
	TimeoutMS  int64  `json:"timeout_ms,omitempty"`
}

type RunRequest struct {
	SessionID string `json:"session_id"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	Script    string `json:"script"`
	Path      string `json:"path,omitempty"`
	TabID     int64  `json:"tab_id,omitempty"`
	TabIndex  int    `json:"tab_index,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

type LogsRequest struct {
	SessionID string `json:"session_id"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	TabID     int64  `json:"tab_id,omitempty"`
	TabIndex  int    `json:"tab_index,omitempty"`
	Limit     int    `json:"limit,omitempty"`
	Level     string `json:"level,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

type ScreenshotRequest struct {
	SessionID string `json:"session_id"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	TabID     int64  `json:"tab_id,omitempty"`
	TabIndex  int    `json:"tab_index,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

type ScreenshotResult struct {
	Result JobResult `json:"result"`
	Base64 string    `json:"base64,omitempty"`
	Data   []byte    `json:"data,omitempty"`
}

type CDPRequest struct {
	SessionID string         `json:"session_id"`
	Addr      string         `json:"addr,omitempty"`
	Host      string         `json:"host,omitempty"`
	Port      int            `json:"port,omitempty"`
	Method    string         `json:"method"`
	Params    map[string]any `json:"params,omitempty"`
	TabID     int64          `json:"tab_id,omitempty"`
	TabIndex  int            `json:"tab_index,omitempty"`
	TimeoutMS int64          `json:"timeout_ms,omitempty"`
}

type CreateTabRequest struct {
	SessionID string `json:"session_id"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	URL       string `json:"url,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

type CreateTabResult struct {
	Result JobResult `json:"result"`
	TabID  int64     `json:"tab_id,omitempty"`
}

type HARStartRequest struct {
	SessionID string `json:"session_id"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

type HARStartResult struct {
	Result JobResult `json:"result"`
}

type HAREndRequest struct {
	SessionID string `json:"session_id"`
	Addr      string `json:"addr,omitempty"`
	Host      string `json:"host,omitempty"`
	Port      int    `json:"port,omitempty"`
	OutputDir string `json:"output_dir,omitempty"`
	TimeoutMS int64  `json:"timeout_ms,omitempty"`
}

type HAREndResult struct {
	Result       JobResult         `json:"result"`
	OutputDir    string            `json:"output_dir,omitempty"`
	Manifest     HARManifest       `json:"manifest"`
	ManifestPath string            `json:"manifest_path,omitempty"`
	Artifacts    []HARArtifactFile `json:"artifacts,omitempty"`
}

// BuildJobRequest maps a typed request into a JobRequest.
func BuildJobRequest(sessionID, baseURL string, jobType string, params map[string]any, timeoutMS int64, tabID int64, tabIndex int) JobRequest {
	return JobRequest{
		SessionID: sessionID,
		Type:      jobType,
		TabID:     tabID,
		TabIndex:  tabIndex,
		Params:    params,
		TimeoutMS: timeoutMS,
	}
}

// NormalizeBrowser normalizes a session-new browser selector.
func NormalizeBrowser(browser string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(browser)) {
	case "", "chrome":
		return "chrome", nil
	case "firefox":
		return "firefox", nil
	default:
		return "", invalidArg("unknown browser %q", browser)
	}
}

// ResolveSessionIDForRequest picks --session-id or BROWSER_AGENT_SESSION_ID values.
func ResolveSessionIDForRequest(flagValue string, flagSet bool, envLookup func(string) (string, bool)) (string, error) {
	if flagSet {
		return flagValue, nil
	}
	if envLookup != nil {
		v, ok := envLookup("BROWSER_AGENT_SESSION_ID")
		if ok && strings.TrimSpace(v) != "" {
			return v, nil
		}
	}
	return "", errors.New("session id required: pass --session-id or set BROWSER_AGENT_SESSION_ID")
}

// ParseTimeoutMS parses an integer millisecond value or Go duration string,
// returning defaultMS when raw is empty or invalid.
func ParseTimeoutMS(raw string, defaultMS int64) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultMS
	}
	if n, err := strconv.ParseInt(raw, 10, 64); err == nil {
		if n <= 0 {
			return defaultMS
		}
		return n
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return defaultMS
	}
	return d.Milliseconds()
}

// DefaultJobTimeoutMS returns the default timeout for a job type.
func DefaultJobTimeoutMS(jobType string) int64 {
	switch jobType {
	case JobTypeEval, JobTypeRun, JobTypeCDP:
		return 60000
	case JobTypeLogs, JobTypeScreenshot, JobTypeCreateTab, JobTypeInfo:
		return 30000
	case JobTypeHARStart, JobTypeHAREnd:
		return 60000
	default:
		return 60000
	}
}

// ValidateEvalRequest validates a transport-neutral eval request.
func ValidateEvalRequest(req EvalRequest) error {
	if strings.TrimSpace(req.SessionID) == "" {
		return invalidArg("session id required")
	}
	if strings.TrimSpace(req.Expression) == "" {
		return invalidArg("eval requires an expression argument")
	}
	return nil
}

// ValidateRunRequest validates a run request carrying script content.
func ValidateRunRequest(req RunRequest) error {
	if strings.TrimSpace(req.SessionID) == "" {
		return invalidArg("session id required")
	}
	if strings.TrimSpace(req.Script) == "" {
		return invalidArg("run requires a non-empty script")
	}
	return nil
}

// ValidateCDPRequest validates a raw CDP request.
func ValidateCDPRequest(req CDPRequest) error {
	if strings.TrimSpace(req.SessionID) == "" {
		return invalidArg("session id required")
	}
	if strings.TrimSpace(req.Method) == "" {
		return invalidArg("cdp requires a method argument")
	}
	return nil
}

// ExtractScreenshotBase64 extracts PNG base64 from a job result map.
func ExtractScreenshotBase64(result map[string]any) string {
	if result == nil {
		return ""
	}
	if s, ok := result["base64"].(string); ok && s != "" {
		return s
	}
	if data, ok := result["data"].(map[string]any); ok {
		if s, ok := data["base64"].(string); ok && s != "" {
			return s
		}
		if s, ok := data["data"].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// ExtractCreateTabID extracts tab_id from a create_tab job result.
func ExtractCreateTabID(result JobResult) (int64, error) {
	if result.Data == nil {
		return 0, fmt.Errorf("create-tab result missing data")
	}
	if v, ok := result.Data["tab_id"]; ok {
		switch n := v.(type) {
		case float64:
			return int64(n), nil
		case int:
			return int64(n), nil
		case int64:
			return n, nil
		}
	}
	return 0, fmt.Errorf("create-tab result missing tab_id")
}

// ApplyDeleteOutcome maps a control-plane delete outcome to an error.
func ApplyDeleteOutcome(sessionID string, outcome DeleteSessionOutcome) (SessionDeleteResult, error) {
	if outcome.Status == 200 || outcome.Status == 204 {
		return SessionDeleteResult{SessionID: sessionID, Deleted: true}, nil
	}
	if outcome.Status == 404 {
		return SessionDeleteResult{}, NewOpError(ErrorKindNotFound, "session_not_found", "session not found: "+sessionID)
	}
	if outcome.Status == 409 {
		return SessionDeleteResult{}, NewOpError(ErrorKindConflict, "extension_connected", "cannot delete session: extension connected")
	}
	return SessionDeleteResult{}, fmt.Errorf("delete failed: status %d: %s", outcome.Status, strings.TrimSpace(outcome.Body))
}

// ContextError converts context cancellation to a core error.
func ContextError(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return NewOpError(ErrorKindUnavailable, "context", err.Error())
	}
	return nil
}
