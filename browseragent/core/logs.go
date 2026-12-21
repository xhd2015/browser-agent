package core

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Extension log files under the daemon base dir (unified SW — not per-session).
const (
	ExtensionLogChromeFile  = "extension-chrome.log.jsonl"
	ExtensionLogFirefoxFile = "extension-firefox.log.jsonl"
)

// ExtensionLogEvent is POST /v1/ext/log body (and JSONL record shape).
type ExtensionLogEvent struct {
	Browser   string `json:"browser,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Level     string `json:"level,omitempty"`
	Msg       string `json:"msg"`
	Detail    any    `json:"detail,omitempty"`
	TS        string `json:"ts,omitempty"`
	Source    string `json:"source,omitempty"`
}

// NormalizeExtensionLogBrowser returns "chrome" or "firefox".
func NormalizeExtensionLogBrowser(browser string) string {
	switch strings.ToLower(strings.TrimSpace(browser)) {
	case "firefox", "ff":
		return "firefox"
	default:
		return "chrome"
	}
}

// ExtensionLogPath returns {baseDir}/extension-{chrome|firefox}.log.jsonl.
func ExtensionLogPath(baseDir, browser string) string {
	name := ExtensionLogChromeFile
	if NormalizeExtensionLogBrowser(browser) == "firefox" {
		name = ExtensionLogFirefoxFile
	}
	return filepath.Join(baseDir, name)
}

// FormatSessionLogPretty turns one JSONL object into a short human line.
func FormatSessionLogPretty(line string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		return line
	}
	ts, _ := m["ts"].(string)
	level, _ := m["level"].(string)
	msg, _ := m["msg"].(string)
	if ts == "" {
		ts = "-"
	}
	if level == "" {
		level = "info"
	}
	if msg == "" {
		msg = "?"
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if k == "ts" || k == "level" || k == "msg" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, m[k]))
	}
	if len(parts) == 0 {
		return fmt.Sprintf("%s %s %s", ts, level, msg)
	}
	return fmt.Sprintf("%s %s %s %s", ts, level, msg, strings.Join(parts, " "))
}
