package core

import (
	"strings"
	"time"
)

// Attach stage pipeline for Chrome cold-start diagnosis.
const (
	AttachStageNoPage       = "no_page"
	AttachStagePageOpen     = "page_open"
	AttachStageRegisterSent = "register_sent"
	AttachStageSWAck        = "sw_ack"
	AttachStageWSConnecting = "ws_connecting"
	AttachStageWSOpen       = "ws_open"
	AttachStageHello        = "hello"
	AttachStageReady        = "ready"
)

// Default adaptive wait for session new (when WaitExtensionTimeout is unset).
const (
	DefaultAttachWaitBase  = 70 * time.Second
	DefaultAttachWaitGrant = 10 * time.Second
	DefaultAttachWaitCap   = 70 * time.Second
)

// SessionSnapshot is the wire/CLI-facing session state.
type SessionSnapshot struct {
	SessionID            string           `json:"session_id"`
	Phase                string           `json:"phase"`
	Hint                 string           `json:"hint,omitempty"`
	ExtensionInstallPath string           `json:"extension_install_path,omitempty"`
	FirefoxXPIPath       string           `json:"firefox_xpi_path,omitempty"`
	FirefoxXPIURL        string           `json:"firefox_xpi_url,omitempty"`
	FirefoxXPIHTTPURL    string           `json:"firefox_xpi_http_url,omitempty"`
	BundledExtension     BundledExtension `json:"bundled_extension"`
	Extension            SessionExtension `json:"extension"`
	ExtensionMatch       string           `json:"extension_match"`
	CreatedAt            time.Time        `json:"created_at"`
	SessionPageCount     *int             `json:"session_page_count,omitempty"`
	Browsers             []string         `json:"browsers,omitempty"`
	Status               string           `json:"status"`
	StatusLabel          string           `json:"status_label"`
	InflightJobs         int              `json:"inflight_jobs,omitempty"`
	SessionURL           string           `json:"session_url,omitempty"`
	SessionPages         []SessionPageTab `json:"session_pages,omitempty"`
	LastSeenAt           time.Time        `json:"last_seen_at,omitempty"`
	Attach               *SessionAttach   `json:"attach,omitempty"`
}

// BundledExtension describes the embedded extension identity.
type BundledExtension struct {
	Version string `json:"version"`
	MD5     string `json:"md5"`
	Path    string `json:"path"`
}

// SessionExtension describes the connected extension identity and features.
type SessionExtension struct {
	Connected            bool     `json:"connected"`
	Version              string   `json:"version"`
	Features             []string `json:"features"`
	BundleMD5            string   `json:"bundle_md5"`
	SupportsBrowserAgent bool     `json:"supports_browser_agent"`
}

// SessionPageTab is one session page reported by the extension.
type SessionPageTab struct {
	TabID int    `json:"tab_id,omitempty"`
	URL   string `json:"url,omitempty"`
	Title string `json:"title,omitempty"`
}

// SessionAttach is the JSON shape exposed on GET /v1/session.
type SessionAttach struct {
	Stage            string    `json:"stage,omitempty"`
	LastError        string    `json:"last_error,omitempty"`
	RegisterAttempts int       `json:"register_attempts,omitempty"`
	UpdatedAt        time.Time `json:"updated_at,omitempty"`
}

// AttachState is ephemeral per-session cold-start progress.
type AttachState struct {
	Stage            string
	LastError        string
	RegisterAttempts int
	UpdatedAt        time.Time
}

// AttachStageRank returns the monotonic rank of an attach stage.
func AttachStageRank(stage string) int {
	switch strings.TrimSpace(stage) {
	case AttachStageNoPage:
		return 0
	case AttachStagePageOpen:
		return 1
	case AttachStageRegisterSent:
		return 2
	case AttachStageSWAck:
		return 3
	case AttachStageWSConnecting:
		return 4
	case AttachStageWSOpen:
		return 5
	case AttachStageHello:
		return 6
	case AttachStageReady:
		return 7
	default:
		return -1
	}
}

// NormalizeAttachStage returns the trimmed stage when known, else "".
func NormalizeAttachStage(stage string) string {
	s := strings.TrimSpace(stage)
	if AttachStageRank(s) < 0 {
		return ""
	}
	return s
}

// AttachDeadline computes adaptive wait: base with no progress, +grant per
// stage advance, hard-capped at cap.
func AttachDeadline(explicitTimeout time.Duration) (base, grant, cap time.Duration) {
	cap = DefaultAttachWaitCap
	base = DefaultAttachWaitBase
	grant = DefaultAttachWaitGrant
	if explicitTimeout > 0 {
		cap = explicitTimeout
	}
	if base > cap {
		base = cap
	}
	return base, grant, cap
}

// AdvanceAttach applies an attach event to current state purely.
func AdvanceAttach(cur AttachState, stage, lastError string, registerAttempts int, now time.Time) (AttachState, bool) {
	next := cur
	if next.Stage == "" {
		next.Stage = AttachStageNoPage
	}
	changed := false
	ns := NormalizeAttachStage(stage)
	if ns != "" && AttachStageRank(ns) >= AttachStageRank(next.Stage) {
		if ns != next.Stage {
			changed = true
		}
		next.Stage = ns
	}
	if registerAttempts > next.RegisterAttempts {
		next.RegisterAttempts = registerAttempts
		changed = true
	}
	if errStr := strings.TrimSpace(lastError); errStr != "" {
		if errStr != next.LastError {
			changed = true
		}
		next.LastError = errStr
	} else if AttachStageRank(next.Stage) >= AttachStageRank(AttachStageSWAck) && next.LastError != "" {
		next.LastError = ""
		changed = true
	}
	if changed {
		next.UpdatedAt = now
	}
	return next, changed
}

// ComputeSessionStatus derives status and a human label from page count and extension state.
func ComputeSessionStatus(pageCount *int, connected, supportsBA bool) (status, label string) {
	if pageCount == nil {
		return "unknown", "Unknown"
	}
	count := *pageCount
	if count == 0 {
		return "no_session_page", "No session page"
	}
	if count > 1 {
		return "multiple_pages", "Multiple pages"
	}
	if !connected {
		return "page_no_extension", "Page open, no extension"
	}
	if supportsBA {
		return "ready", "Ready"
	}
	return "unsupported_extension", "Unsupported extension"
}

// ComputeSupportsBrowserAgent requires feature "browser-agent" and version >= floor.
func ComputeSupportsBrowserAgent(version string, features []string) bool {
	has := false
	for _, f := range features {
		if f == FeatureBrowserAgent {
			has = true
			break
		}
	}
	if !has {
		return false
	}
	return VersionGTE(version, MinBrowserAgentVersion)
}

// BuildDisconnectedHint guides operators to keep the session page open.
func BuildDisconnectedHint(sessionID, baseURL string) string {
	goPath := "/go?session=" + sessionID
	return "Keep " + goPath + " open in this browser window. Do not close this tab or navigate to a different session in the same window. Open the session page at " + strings.TrimSuffix(baseURL, "/") + goPath + " and load the unpacked browser-agent extension."
}

// BuildHint returns the operator hint for extension state.
func BuildHint(connected, supports bool) string {
	if !connected {
		return "Waiting for browser-agent extension. Load unpacked extension and open this session page (control port " + DefaultControlPortString() + ")."
	}
	if !supports {
		return "Extension connected but does not support browser-agent (need feature browser-agent and version ≥ " + MinBrowserAgentVersion + ")."
	}
	return "Extension connected; browser-agent jobs are ready."
}

// DefaultControlPortString returns the default control port as decimal text.
func DefaultControlPortString() string {
	if DefaultControlPort == 0 {
		return "0"
	}
	n := DefaultControlPort
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// IsFirefoxSnapshot reports whether the snapshot's install path is Firefox.
func IsFirefoxSnapshot(snap SessionSnapshot) bool {
	for _, b := range snap.Browsers {
		if strings.EqualFold(strings.TrimSpace(b), "firefox") {
			return true
		}
	}
	path := snap.ExtensionInstallPath
	if path == "" {
		path = snap.BundledExtension.Path
	}
	lower := strings.ToLower(path)
	return strings.Contains(lower, "browser-agent-firefox") || snap.FirefoxXPIPath != ""
}
