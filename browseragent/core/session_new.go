package core

import (
	"fmt"
	"strings"
	"time"
)

const (
	swWakeupMinElapsed  = 2 * time.Second
	swWakeupMinAttempts = 5
)

// ShouldOpenSWWakeup reports whether the one-shot extension wakeup page should open.
func ShouldOpenSWWakeup(elapsed time.Duration, stage string, attempts int, alreadyOpened bool) bool {
	if alreadyOpened {
		return false
	}
	if stage != AttachStageRegisterSent {
		return false
	}
	if elapsed < swWakeupMinElapsed {
		return false
	}
	if attempts < swWakeupMinAttempts {
		return false
	}
	return true
}

// IsReceivingEndError reports Chrome's "service worker not listening" last_error.
func IsReceivingEndError(err string) bool {
	return strings.Contains(strings.ToLower(err), "receiving end does not exist")
}

const extensionTimeoutUserHandling = "Please run or ask user to run manually: this needs user handling"

// FormatExtensionTimeoutHelp returns stderr lines after the soft wait timeout warning.
func FormatExtensionTimeoutHelp(browser, extPath, sessionID, lastError string) string {
	browser = strings.ToLower(strings.TrimSpace(browser))
	extPath = strings.TrimSpace(extPath)
	sessionID = strings.TrimSpace(sessionID)

	var b strings.Builder
	b.WriteString(extensionTimeoutUserHandling)
	b.WriteByte('\n')
	b.WriteByte('\n')

	if browser != "firefox" && IsReceivingEndError(lastError) {
		b.WriteString("  Extension service worker looks asleep (Receiving end does not exist).\n")
		b.WriteString("  Open the Browser Agent toolbar popup, or chrome://extensions → Browser Agent → Reload.\n")
		b.WriteString("  Or omit --no-wakeup-workaround (background wakeup is on by default).\n")
		b.WriteString("  Keep the /go?session= tab open; do not run session new again.\n")
		b.WriteByte('\n')
	}

	if browser == "firefox" {
		b.WriteString("  browser-agent install-firefox-extension\n")
		b.WriteByte('\n')
		b.WriteString("  Or temporary add-on: about:debugging#/runtime/this-firefox → Load Temporary Add-on…\n")
		if extPath != "" {
			b.WriteString("    ")
			b.WriteString(extPath)
			b.WriteByte('\n')
		}
	} else {
		b.WriteString("  browser-agent install-chrome-extension\n")
		b.WriteByte('\n')
		b.WriteString("  Or load unpacked: chrome://extensions → Developer mode → Load unpacked →\n")
		if extPath != "" {
			b.WriteString("    ")
			b.WriteString(extPath)
			b.WriteByte('\n')
		}
	}

	b.WriteByte('\n')
	b.WriteString("  Then reuse the same session (do not session new again):\n")
	if sessionID != "" {
		b.WriteString("    browser-agent session info --session-id ")
		b.WriteString(sessionID)
		b.WriteByte('\n')
	} else {
		b.WriteString("    browser-agent session info --session-id <session-id>\n")
	}
	return b.String()
}

// FormatSessionNewOutput renders operator instructions returned by session new.
func FormatSessionNewOutput(result SessionNewResult) string {
	if strings.EqualFold(strings.TrimSpace(result.Browser), "firefox") {
		return formatSessionNewFirefoxOutput(result)
	}
	lines := []string{
		fmt.Sprintf("session-id: %s", result.SessionID),
		"",
		fmt.Sprintf("export BROWSER_AGENT_SESSION_ID=%s", result.SessionID),
		"",
		fmt.Sprintf("Session URL: %s", result.SessionURL),
		fmt.Sprintf("Control:     %s", result.BaseURL),
	}
	if strings.TrimSpace(result.AdhocDataDir) != "" {
		lines = append(lines,
			fmt.Sprintf("profile:     adhoc  %s", result.AdhocDataDir),
			"",
			"Extension:",
			fmt.Sprintf("  path    %s", result.ExtensionInstallPath),
			"  loaded  via --load-extension (adhoc profile; no Load unpacked needed)",
		)
	} else {
		lines = append(lines,
			"",
			"Extension:",
			fmt.Sprintf("  path    %s", result.ExtensionInstallPath),
			"  install browser-agent install-chrome-extension",
			"",
			"Note:",
			"  Chrome 137+ cannot auto-load extensions. Load unpacked once in your Chrome",
			"  (chrome://extensions → Developer mode → Load unpacked → path above).",
		)
	}
	lines = append(lines,
		"",
		"Next:",
		fmt.Sprintf("  browser-agent session info --session-id %s", result.SessionID),
		fmt.Sprintf("  browser-agent session eval --session-id %s 'document.title'", result.SessionID),
		fmt.Sprintf("  browser-agent session run --session-id %s script.js", result.SessionID),
		fmt.Sprintf("  browser-agent session log --session-id %s", result.SessionID),
		fmt.Sprintf("  browser-agent session logs --session-id %s", result.SessionID),
		fmt.Sprintf("  browser-agent session screenshot --session-id %s -o out.png", result.SessionID),
		fmt.Sprintf("  browser-agent session cdp --session-id %s Page.navigate '{\"url\":\"https://example.com\"}'", result.SessionID),
		"",
	)
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(strings.TrimRight(line, "\n"))
		b.WriteByte('\n')
	}
	return b.String()
}

func formatSessionNewFirefoxOutput(result SessionNewResult) string {
	lines := []string{
		fmt.Sprintf("session-id: %s", result.SessionID),
		"",
		fmt.Sprintf("export BROWSER_AGENT_SESSION_ID=%s", result.SessionID),
		"",
		fmt.Sprintf("Session URL: %s", result.SessionURL),
		fmt.Sprintf("Control:     %s", result.BaseURL),
		"browser:     firefox",
		"",
		"Extension:",
		fmt.Sprintf("  path    %s", result.ExtensionInstallPath),
		"  install browser-agent install-firefox-extension",
		"",
		"Install / load the temporary add-on:",
		"",
		"  1. Open about:debugging#/runtime/this-firefox",
		"     (or type about:debugging in the address bar → This Firefox)",
		"  2. Click Load Temporary Add-on…",
		"  3. Select this folder's manifest.json:",
		"",
		fmt.Sprintf("     %s", result.ExtensionInstallPath),
		"",
		"Note: temporary add-ons unload when Firefox restarts — re-run",
		"install-firefox-extension and Load Temporary Add-on after a restart.",
		"",
		"Next:",
		fmt.Sprintf("  browser-agent session info --session-id %s", result.SessionID),
		fmt.Sprintf("  browser-agent session eval --session-id %s 'document.title'", result.SessionID),
		fmt.Sprintf("  browser-agent session run --session-id %s script.js", result.SessionID),
		fmt.Sprintf("  browser-agent session log --session-id %s", result.SessionID),
		fmt.Sprintf("  browser-agent session logs --session-id %s", result.SessionID),
		fmt.Sprintf("  browser-agent session screenshot --session-id %s -o out.png", result.SessionID),
		fmt.Sprintf("  browser-agent session cdp --session-id %s Page.navigate '{\"url\":\"https://example.com\"}'", result.SessionID),
		"",
	}
	var b strings.Builder
	for _, line := range lines {
		b.WriteString(strings.TrimRight(line, "\n"))
		b.WriteByte('\n')
	}
	return b.String()
}
