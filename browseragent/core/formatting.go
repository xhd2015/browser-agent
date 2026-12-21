package core

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// MergeSessionInfoEnrichment copies enriched browser fields to the top level of
// session info --json output (tabs[], job_target, recommended_cli).
func MergeSessionInfoEnrichment(outObj, browser map[string]any) {
	if outObj == nil || browser == nil {
		return
	}
	for _, k := range []string{"tabs", "job_target", "recommended_cli"} {
		if v, ok := browser[k]; ok && v != nil {
			outObj[k] = v
		}
	}
}

// Color renders optional ANSI styling; Enabled is provided by the caller.
type Color struct {
	Enabled bool
}

func (c Color) Wrap(code, s string) string {
	if !c.Enabled || s == "" {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (c Color) Red(s string) string    { return c.Wrap("31", s) }
func (c Color) Green(s string) string  { return c.Wrap("32", s) }
func (c Color) Yellow(s string) string { return c.Wrap("33", s) }
func (c Color) Gray(s string) string   { return c.Wrap("90", s) }
func (c Color) Orange(s string) string { return c.Wrap("38;5;208", s) }

// StatusColor colors a session status label.
func StatusColor(colors Color, status, label string) string {
	switch status {
	case "no_session_page":
		return colors.Red(label)
	case "multiple_pages", "unsupported_extension":
		return colors.Orange(label)
	case "page_no_extension":
		return colors.Yellow(label)
	case "ready":
		return colors.Green(label)
	default:
		return colors.Gray(label)
	}
}

// FormatSessionInfoOptions controls human session info rendering.
type FormatSessionInfoOptions struct {
	Color Color
	Now   time.Time
}

// FormatSessionInfo renders human-readable session info sections.
func FormatSessionInfo(snap SessionSnapshot, browser map[string]any, opts FormatSessionInfoOptions) string {
	var b strings.Builder
	if browser != nil {
		if tabs, ok := browser["tabs"].([]any); ok && HasEnrichedTabIndex(tabs) {
			formatCompactEnrichedSessionInfo(&b, snap, browser, tabs, opts)
			return b.String()
		}
	}

	fmt.Fprintf(&b, "Session: %s\n", snap.SessionID)
	fmt.Fprintf(&b, "Created: %s\n", FormatSessionCreated(snap.CreatedAt, opts.Now))
	statusOut := snap.StatusLabel
	if statusOut == "" {
		statusOut = snap.Status
	}
	fmt.Fprintf(&b, "Status: %s\n", StatusColor(opts.Color, snap.Status, statusOut))

	if snap.Phase != "" {
		fmt.Fprintf(&b, "Phase: %s\n", snap.Phase)
	}

	extLine := "disconnected"
	if snap.Extension.Connected {
		extLine = "connected"
		if snap.Extension.Version != "" {
			extLine += " (v" + snap.Extension.Version + ")"
		}
	}
	fmt.Fprintf(&b, "Extension: %s\n", extLine)
	fmt.Fprintf(&b, "Pages: %s\n", FormatPageCountDisplay(snap.SessionPageCount))
	fmt.Fprintf(&b, "Browsers: %s\n", FormatBrowserListDisplay(snap.Browsers))
	fmt.Fprintf(&b, "Jobs: %d inflight\n", snap.InflightJobs)

	if snap.SessionURL != "" {
		fmt.Fprintf(&b, "Session URL (session_url): %s\n", snap.SessionURL)
	} else if snap.SessionID != "" {
		fmt.Fprintf(&b, "Session URL (session_url): /go?session=%s\n", snap.SessionID)
	}

	if len(snap.SessionPages) > 0 {
		fmt.Fprintln(&b, "Session pages:")
		for _, p := range snap.SessionPages {
			line := p.URL
			if line == "" && p.TabID > 0 {
				line = fmt.Sprintf("tab %d", p.TabID)
			}
			fmt.Fprintf(&b, "  - %s\n", line)
		}
	}

	if browser != nil {
		formatSessionTabsSection(&b, browser)
	}

	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "Next steps:")

	if snap.Extension.Connected {
		fmt.Fprintln(&b, "  - Extension connected; browser-agent jobs are ready.")
	} else if IsFirefoxSnapshot(snap) {
		fmt.Fprintln(&b, "  - Run: browser-agent install-firefox-extension")
		fmt.Fprintln(&b, "  - Open about:debugging#/runtime/this-firefox → Load Temporary Add-on…")
		if snap.ExtensionInstallPath != "" {
			fmt.Fprintf(&b, "  - Load Temporary Add-on from: %s\n", snap.ExtensionInstallPath)
		}
	} else {
		fmt.Fprintln(&b, "  - Run: browser-agent install-chrome-extension")
		if snap.ExtensionInstallPath != "" {
			fmt.Fprintf(&b, "  - Load unpacked from: %s\n", snap.ExtensionInstallPath)
		}
	}

	if snap.SessionPageCount != nil && *snap.SessionPageCount == 0 {
		fmt.Fprintf(&b, "  - No session pages open — run: browser-agent session delete --session-id %s\n", snap.SessionID)
	} else if !snap.Extension.Connected {
		fmt.Fprintf(&b, "  - To clean up an unused session: browser-agent session delete --session-id %s\n", snap.SessionID)
	}

	return b.String()
}

// FormatSessionCreated renders an RFC3339 timestamp with age relative to now.
func FormatSessionCreated(t, now time.Time) string {
	if t.IsZero() {
		return "—"
	}
	age := FormatSessionAge(t, now)
	ts := t.Format(time.RFC3339)
	if age != "" {
		return ts + " (" + age + ")"
	}
	return ts
}

// FormatSessionAge renders a relative age relative to now.
func FormatSessionAge(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := now.Sub(t)
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return "just now"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	days := int(d.Hours() / 24)
	if days < 30 {
		return fmt.Sprintf("%dd ago", days)
	}
	return ""
}

// FormatPageCountDisplay renders page count, using — for unknown.
func FormatPageCountDisplay(count *int) string {
	if count == nil {
		return "—"
	}
	return fmt.Sprintf("%d", *count)
}

// FormatBrowserListDisplay renders the browser list, using — when empty.
func FormatBrowserListDisplay(browsers []string) string {
	if len(browsers) == 0 {
		return "—"
	}
	return strings.Join(browsers, ", ")
}

func formatSessionTabsSection(b *strings.Builder, browser map[string]any) {
	tabs, ok := browser["tabs"].([]any)
	if !ok || len(tabs) == 0 {
		return
	}
	if HasEnrichedTabIndex(tabs) {
		formatEnrichedTabsTable(b, browser, tabs)
		return
	}
	fmt.Fprintln(b, "Browser tabs:")
	for _, item := range tabs {
		tab, ok := item.(map[string]any)
		if !ok {
			continue
		}
		title, _ := tab["title"].(string)
		url, _ := tab["url"].(string)
		if title == "" {
			title = url
		}
		if title == "" {
			continue
		}
		fmt.Fprintf(b, "  - %s\n", title)
	}
}

func formatCompactEnrichedSessionInfo(b *strings.Builder, snap SessionSnapshot, browser map[string]any, tabs []any, opts FormatSessionInfoOptions) {
	statusOut := snap.StatusLabel
	if statusOut == "" {
		statusOut = snap.Status
	}
	fmt.Fprintf(b, "Session %s                                    %s\n",
		snap.SessionID, StatusColor(opts.Color, snap.Status, statusOut))

	extLine := "Extension disconnected"
	if snap.Extension.Connected {
		extLine = "Extension connected"
		if snap.Extension.Version != "" {
			extLine += " (v" + snap.Extension.Version + ")"
		}
	}
	fmt.Fprintf(b, "%s\n", extLine)
	fmt.Fprintf(b, "  Idx  ID        Active  Role          Title\n")
	for _, item := range tabs {
		tab, ok := item.(map[string]any)
		if !ok {
			continue
		}
		writeEnrichedTabRow(b, tab)
	}
	writeEnrichedTabsFooter(b, browser)
}

func writeEnrichedTabRow(b *strings.Builder, tab map[string]any) {
	idx := TabIntField(tab, "index")
	id := TabIntField(tab, "id")
	if id == 0 {
		id = TabIntField(tab, "tab_id")
	}
	activeMark := " "
	if active, _ := tab["active"].(bool); active {
		activeMark = "*"
	}
	role := TabRoleDisplay(tab)
	title := TabStringField(tab, "title")
	if title == "" {
		title = TabStringField(tab, "url")
	}
	if len(title) > 40 {
		title = title[:37] + "..."
	}
	fmt.Fprintf(b, "  %-4d %-9d %-7s %-13s %s\n", idx, id, activeMark, role, title)
}

// HasEnrichedTabIndex reports whether any tab carries an index field.
func HasEnrichedTabIndex(tabs []any) bool {
	for _, item := range tabs {
		if tab, ok := item.(map[string]any); ok {
			if _, ok := tab["index"]; ok {
				return true
			}
		}
	}
	return false
}

func formatEnrichedTabsTable(b *strings.Builder, browser map[string]any, tabs []any) {
	windowID := "?"
	if v, ok := browser["window_id"]; ok {
		windowID = fmt.Sprintf("%v", v)
	} else if v, ok := browser["windowId"]; ok {
		windowID = fmt.Sprintf("%v", v)
	}
	fmt.Fprintf(b, "Tabs (window %s, %d capturable)\n", windowID, len(tabs))
	fmt.Fprintln(b, "  Idx  ID        Active  Role          Title")
	for _, item := range tabs {
		tab, ok := item.(map[string]any)
		if !ok {
			continue
		}
		writeEnrichedTabRow(b, tab)
	}
	writeEnrichedTabsFooter(b, browser)
}

func writeEnrichedTabsFooter(b *strings.Builder, browser map[string]any) {
	if jt, ok := browser["job_target"].(map[string]any); ok && jt != nil {
		tabIdx := TabIntField(jt, "tab_index")
		tabID := TabIntField(jt, "tab_id")
		reason, _ := jt["reason"].(string)
		if reason == "" {
			reason = "active in session window"
		} else {
			reason = strings.ReplaceAll(reason, "_", " ")
		}
		fmt.Fprintf(b, "Job target  idx %d / tab %d  (%s)\n", tabIdx, tabID, reason)
	}
	if hint, ok := browser["recommended_cli"].(string); ok && hint != "" {
		fmt.Fprintf(b, "Recommended: %s\n", hint)
	}
	fmt.Fprintln(b, "Keep the session page (/go?session=…) open — navigating it away disconnects the extension.")
}

// TabIntField reads an integer tab field from decoded JSON.
func TabIntField(tab map[string]any, key string) int {
	if tab == nil {
		return 0
	}
	switch v := tab[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

// TabStringField reads a string tab field from decoded JSON.
func TabStringField(tab map[string]any, key string) string {
	if tab == nil {
		return ""
	}
	if s, ok := tab[key].(string); ok {
		return s
	}
	return ""
}

// TabRoleDisplay normalizes a tab role for display.
func TabRoleDisplay(tab map[string]any) string {
	role := TabStringField(tab, "role")
	if role == "" {
		return "user"
	}
	return strings.ReplaceAll(role, "_", "-")
}

// FormatSessionListOptions controls human table rendering for session list.
type FormatSessionListOptions struct {
	Color Color
	Now   time.Time
}

// FormatSessionList renders a human-readable session table.
func FormatSessionList(sessions []SessionSnapshot, opts FormatSessionListOptions) string {
	var b strings.Builder
	if sessions == nil {
		sessions = []SessionSnapshot{}
	}
	sorted := make([]SessionSnapshot, len(sessions))
	copy(sorted, sessions)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].SessionID < sorted[j].SessionID
	})

	colID, colCreated, colPages, colBrowser, colStatus := "Session ID", "Created", "Pages", "Browser", "Status"
	idW, createdW, pagesW, browserW, statusW := len(colID), len(colCreated), len(colPages), len(colBrowser), len(colStatus)
	for _, snap := range sorted {
		if n := len(snap.SessionID); n > idW {
			idW = n
		}
		created := FormatSessionAge(snap.CreatedAt, opts.Now)
		if created == "" {
			created = "—"
		}
		if n := len(created); n > createdW {
			createdW = n
		}
		pages := FormatPageCountDisplay(snap.SessionPageCount)
		if n := len(pages); n > pagesW {
			pagesW = n
		}
		browser := FormatBrowserListDisplay(snap.Browsers)
		if n := len(browser); n > browserW {
			browserW = n
		}
		label := snap.StatusLabel
		if label == "" {
			label = snap.Status
		}
		if n := len(label); n > statusW {
			statusW = n
		}
	}
	idW += 2
	createdW += 2
	pagesW += 2
	browserW += 2
	statusW += 2

	fmt.Fprintf(&b, "%-*s %-*s %-*s %-*s %-*s\n",
		idW, colID, createdW, colCreated, pagesW, colPages, browserW, colBrowser, statusW, colStatus)
	for _, snap := range sorted {
		created := FormatSessionAge(snap.CreatedAt, opts.Now)
		if created == "" {
			created = "—"
		}
		pages := FormatPageCountDisplay(snap.SessionPageCount)
		browser := FormatBrowserListDisplay(snap.Browsers)
		label := snap.StatusLabel
		if label == "" {
			label = snap.Status
		}
		statusOut := StatusColor(opts.Color, snap.Status, label)
		fmt.Fprintf(&b, "%-*s %-*s %-*s %-*s %-*s\n",
			idW, snap.SessionID, createdW, created, pagesW, pages, browserW, browser, statusW, statusOut)
	}
	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "%d sessions\n", len(sorted))
	for _, snap := range sorted {
		if snap.SessionPageCount != nil && *snap.SessionPageCount == 0 {
			fmt.Fprintf(&b, "Hint: %s has 0 session pages — run 'browser-agent session delete --session-id %s' to clean up.\n",
				snap.SessionID, snap.SessionID)
		}
	}
	return b.String()
}
