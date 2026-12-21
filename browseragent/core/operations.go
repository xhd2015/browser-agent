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
	BaseDir                          string
	Addr                             string
	SessionID                        string
	Browser                          string
	NoOpenChrome                     bool
	NoWait                           bool
	NoWakeupWorkaround               bool
	AdhocBrowserProfile              bool
	Home                             string
	WaitExtensionTimeoutMilliseconds int64
}

type SessionNewResult struct {
	SessionID            string
	SessionURL           string
	BaseURL              string
	Browser              string
	ExtensionInstallPath string
	AdhocDataDir         string
	Output               string
	Attached             bool
	Warnings             []string
}

type SessionInfoRequest struct {
	BaseDir              string
	Addr                 string
	Host                 string
	Port                 int
	SessionID            string
	JSON                 bool
	FetchBrowser         bool
	BrowserTimeoutMillis int64
}

type SessionInfoResult struct {
	Snapshot SessionSnapshot
	Browser  map[string]any
}

type SessionListRequest struct {
	BaseDir string
	Addr    string
	Host    string
	Port    int
}

type SessionListResult struct {
	Sessions []SessionSnapshot
}

type SessionDeleteRequest struct {
	BaseDir   string
	Addr      string
	Host      string
	Port      int
	SessionID string
}

type SessionDeleteResult struct {
	SessionID string
	Deleted   bool
}

type SessionLogRequest struct {
	BaseDir   string
	SessionID string
	Tail      int
}

type SessionLogResult struct {
	Path  string
	Lines []string
}

type ExtensionLogRequest struct {
	BaseDir string
	Browser string
	Tail    int
}

type ExtensionLogResult struct {
	Path  string
	Lines []string
}

// Job shorthand requests share JobRequest; typed aliases clarify call sites.
type EvalRequest struct {
	SessionID  string
	Addr       string
	Host       string
	Port       int
	Expression string
	TabID      int64
	TabIndex   int
	TimeoutMS  int64
}

type RunRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	Script    string
	Path      string
	TabID     int64
	TabIndex  int
	TimeoutMS int64
}

type LogsRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	TabID     int64
	TabIndex  int
	Limit     int
	Level     string
	TimeoutMS int64
}

type ScreenshotRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	TabID     int64
	TabIndex  int
	TimeoutMS int64
}

type ScreenshotResult struct {
	Result JobResult
	Base64 string
	Data   []byte
}

type CDPRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	Method    string
	Params    map[string]any
	TabID     int64
	TabIndex  int
	TimeoutMS int64
}

type CreateTabRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	URL       string
	TimeoutMS int64
}

type CreateTabResult struct {
	Result JobResult
	TabID  int64
}

type HARStartRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	TimeoutMS int64
}

type HARStartResult struct {
	Result JobResult
}

type HAREndRequest struct {
	SessionID string
	Addr      string
	Host      string
	Port      int
	OutputDir string
	TimeoutMS int64
}

type HAREndResult struct {
	Result       JobResult
	OutputDir    string
	Manifest     HARManifest
	ManifestPath string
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
