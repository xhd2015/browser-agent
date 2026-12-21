package core

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// DaemonMeta is written to {BaseDir}/server.json for daemon discovery.
type DaemonMeta struct {
	PID           int       `json:"pid"`
	Addr          string    `json:"addr"`
	BaseURL       string    `json:"base_url"`
	BaseDir       string    `json:"base_dir"`
	StartedAt     time.Time `json:"started_at"`
	DaemonVersion string    `json:"daemon_version,omitempty"`
}

// DaemonHealth is the /v1/health payload needed to identify which base dir
// owns a browser-agent daemon.
type DaemonHealth struct {
	OK            bool   `json:"ok"`
	Product       string `json:"product"`
	DaemonVersion string `json:"daemon_version"`
	BaseDir       string `json:"base_dir"`
}

// ForeignDaemonError reports a healthy browser-agent daemon that owns the
// requested control port but cannot be reused from this base directory.
type ForeignDaemonError struct {
	Addr               string
	BaseDir            string
	DaemonVersion      string
	ConnectedSessions  []string
	ConnectedInstances []string
	TakeoverRefused    bool
}

func (e *ForeignDaemonError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "browser-agent: error: control port %s is in use by another browser-agent daemon", e.Addr)
	if e.BaseDir != "" {
		fmt.Fprintf(&b, " (base_dir=%s)", e.BaseDir)
	}
	connected := len(e.ConnectedSessions) + len(e.ConnectedInstances)
	if connected > 0 {
		fmt.Fprintf(&b, " with %d extension-connected browser session(s)", connected)
		if len(e.ConnectedSessions) > 0 {
			fmt.Fprintf(&b, ": %s", strings.Join(e.ConnectedSessions, ", "))
		}
	}
	b.WriteString("\n")
	switch {
	case e.TakeoverRefused && connected > 0:
		b.WriteString("hint: cannot take over a daemon with connected browser sessions; close those browser windows first")
	case e.BaseDir != "":
		fmt.Fprintf(&b, "hint: stop it with `browser-agent serve --stop --base-dir %s`, or retry with --takeover-foreign-daemon when no browser session is connected", e.BaseDir)
	default:
		b.WriteString("hint: stop the existing daemon or use a different --server-port")
	}
	return b.String()
}

const generateSessionIDChars = "abcdefghijklmnopqrstuvwxyz0123456789"

// ValidateSessionID returns nil when id matches the allowed session id rules.
func ValidateSessionID(id string) error {
	if id == "" {
		return errors.New("session id is empty")
	}
	if strings.Contains(id, "..") {
		return fmt.Errorf("session id %q contains invalid sequence \"..\"", id)
	}
	if len(id) < 1 || len(id) > 64 {
		return fmt.Errorf("session id %q is invalid", id)
	}
	first := id[0]
	if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')) {
		return fmt.Errorf("session id %q is invalid", id)
	}
	for i := 1; i < len(id); i++ {
		c := id[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '-' {
			continue
		}
		return fmt.Errorf("session id %q is invalid", id)
	}
	return nil
}

// SessionIDFromBytes maps six random bytes to a sess-xxxxxx id without doing
// any random reads itself.
func SessionIDFromBytes(b []byte) string {
	n := 6
	if len(b) < n {
		n = len(b)
	}
	var out [6]byte
	for i := 0; i < n; i++ {
		out[i] = generateSessionIDChars[int(b[i])%len(generateSessionIDChars)]
	}
	for i := n; i < 6; i++ {
		out[i] = generateSessionIDChars[0]
	}
	return "sess-" + string(out[:])
}

// SessionDirPath returns the on-disk path for a session directory.
func SessionDirPath(baseDir, sessionID string) string {
	return filepath.Join(baseDir, "sessions", sessionID)
}

// SessionLogPath returns sessions/<id>/log.jsonl under baseDir.
func SessionLogPath(baseDir, sessionID string) string {
	return filepath.Join(SessionDirPath(baseDir, sessionID), "log.jsonl")
}

// DaemonMetaBaseURL returns the control-plane base URL from meta.
func DaemonMetaBaseURL(meta DaemonMeta) string {
	if strings.TrimSpace(meta.BaseURL) != "" {
		return strings.TrimSpace(meta.BaseURL)
	}
	if strings.TrimSpace(meta.Addr) != "" {
		return "http://" + strings.TrimSpace(meta.Addr)
	}
	return ""
}

// ComposeControlAddr joins host/port with defaults.
func ComposeControlAddr(host string, port int) string {
	host = strings.TrimSpace(host)
	if host == "" {
		host = DefaultControlHost
	}
	if port <= 0 {
		port = DefaultControlPort
	}
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return host + ":" + strconv.Itoa(port)
}

// ParseHostPortFromAddr parses host:port or URL-like addresses with defaults.
func ParseHostPortFromAddr(addr string) (host string, port int) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return DefaultControlHost, DefaultControlPort
	}
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		addr = strings.TrimPrefix(strings.TrimPrefix(addr, "https://"), "http://")
	}
	if strings.HasPrefix(addr, "[") {
		if end := strings.Index(addr, "]"); end > 0 {
			rest := strings.TrimPrefix(addr[end+1:], ":")
			p, _ := strconv.Atoi(rest)
			if p == 0 {
				p = DefaultControlPort
			}
			return addr[1:end], p
		}
		return DefaultControlHost, DefaultControlPort
	}
	i := strings.LastIndex(addr, ":")
	if i < 0 {
		return DefaultControlHost, DefaultControlPort
	}
	h := addr[:i]
	p, err := strconv.Atoi(addr[i+1:])
	if err != nil || h == "" {
		return DefaultControlHost, DefaultControlPort
	}
	if p == 0 {
		p = DefaultControlPort
	}
	return h, p
}

// NormalizeAddr normalizes an explicit control-plane address to a base URL.
func NormalizeAddr(addr string) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return "http://127.0.0.1:43761"
	}
	if strings.HasPrefix(addr, "http://") || strings.HasPrefix(addr, "https://") {
		return addr
	}
	return "http://" + addr
}

// DefaultCLIBaseDir returns ~/.tmp/browser-agent using an explicitly supplied home.
func DefaultCLIBaseDir(home string) string {
	return filepath.Join(home, ".tmp", "browser-agent")
}

// ResolveSessionID picks a session id from flag/env inputs (pure).
func ResolveSessionID(flagValue string, flagSet bool, envValue string, envSet bool) (string, error) {
	if flagSet {
		return flagValue, nil
	}
	if envSet {
		if v := strings.TrimSpace(envValue); v != "" {
			return v, nil
		}
	}
	return "", invalidArg("session id required: pass --session-id or set BROWSER_AGENT_SESSION_ID")
}
