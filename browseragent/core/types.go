package core

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
)

const (
	// ProductName is the CLI / product display name.
	ProductName = "browser-agent"
	// FeatureBrowserAgent is the capability advertised by the extension hello.
	FeatureBrowserAgent = "browser-agent"
	// MinBrowserAgentVersion is the floor for supports_browser_agent.
	MinBrowserAgentVersion = "0.0.0"

	// Session phases.
	PhaseWaitingExtension   = "waiting_extension"
	PhaseExtensionConnected = "extension_connected"

	// Job statuses.
	JobStatusQueued  = "queued"
	JobStatusRunning = "running"
	JobStatusDone    = "done"
	JobStatusFailed  = "failed"
	JobStatusExpired = "expired"

	// Canonical job type strings.
	JobTypeInfo       = "info"
	JobTypeEval       = "eval"
	JobTypeRun        = "run"
	JobTypeLogs       = "logs"
	JobTypeScreenshot = "screenshot"
	JobTypeCDP        = "cdp"
	JobTypeCreateTab  = "create_tab"
	JobTypeHARStart   = "har_start"
	JobTypeHAREnd     = "har_end"

	// Default control-plane bind host/port.
	DefaultControlHost = "127.0.0.1"
	DefaultControlPort = 43761
	DefaultAddr        = DefaultControlHost + ":43761"
)

// IsKnownJobType reports whether s is a canonical job type string.
func IsKnownJobType(s string) bool {
	switch s {
	case JobTypeInfo, JobTypeEval, JobTypeRun, JobTypeLogs, JobTypeScreenshot, JobTypeCDP, JobTypeCreateTab, JobTypeHARStart, JobTypeHAREnd:
		return true
	default:
		return false
	}
}

// ErrorKind classifies a core operation error without changing its message.
type ErrorKind string

const (
	ErrorKindInvalidArgument ErrorKind = "invalid_argument"
	ErrorKindNotFound        ErrorKind = "not_found"
	ErrorKindConflict        ErrorKind = "conflict"
	ErrorKindUnavailable     ErrorKind = "unavailable"
	ErrorKindFailed          ErrorKind = "failed"
)

// OpError is a structured error shared by local and proxy transports.
type OpError struct {
	Kind    ErrorKind `json:"kind,omitempty"`
	Code    string    `json:"code,omitempty"`
	Message string    `json:"message"`
}

func (e *OpError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// NewOpError builds an OpError with a stable message.
func NewOpError(kind ErrorKind, code, message string) *OpError {
	return &OpError{Kind: kind, Code: code, Message: message}
}

// AsOpError converts an arbitrary error into an OpError when possible.
func AsOpError(err error) *OpError {
	if err == nil {
		return nil
	}
	var oe *OpError
	if errors.As(err, &oe) {
		return oe
	}
	return &OpError{Kind: ErrorKindFailed, Message: err.Error()}
}

func invalidArg(format string, args ...any) error {
	return NewOpError(ErrorKindInvalidArgument, "invalid_argument", fmt.Sprintf(format, args...))
}

// ValidateProxyServerURL validates an absolute http(s) base URL.
func ValidateProxyServerURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", invalidArg("proxy server URL is required")
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", invalidArg("invalid proxy server URL %q: want http://host:port", raw)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", invalidArg("invalid proxy server URL %q: scheme must be http or https", raw)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", invalidArg("invalid proxy server URL %q: query and fragment are not supported", raw)
	}
	u.Path = strings.TrimRight(u.Path, "/")
	return u.String(), nil
}
