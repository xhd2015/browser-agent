package browseragent

import (
	"io"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// mergeSessionInfoEnrichment copies enriched browser fields to the top level of
// session info --json output (tabs[], job_target, recommended_cli).
func mergeSessionInfoEnrichment(outObj, browser map[string]any) {
	core.MergeSessionInfoEnrichment(outObj, browser)
}

// FormatSessionInfoOptions controls human session info rendering.
type FormatSessionInfoOptions struct {
	Color serveColor
}

// FormatSessionInfo writes human-readable session info sections to w.
func FormatSessionInfo(w io.Writer, snap sessionSnapshot, browser map[string]any, opts FormatSessionInfoOptions) error {
	if w == nil {
		w = io.Discard
	}
	out := core.FormatSessionInfo(snap, browser, core.FormatSessionInfoOptions{
		Color: core.Color{Enabled: opts.Color.enabled},
		Now:   time.Now(),
	})
	_, err := io.WriteString(w, out)
	return err
}

func (c serveColor) enabledStatus(status, label string) string {
	if !c.enabled {
		return label
	}
	return statusColor(c, status, label)
}

func formatSessionCreated(t time.Time) string {
	return core.FormatSessionCreated(t, time.Now())
}

func formatSessionAge(t time.Time) string {
	return core.FormatSessionAge(t, time.Now())
}

func formatPageCountDisplay(count *int) string {
	return core.FormatPageCountDisplay(count)
}

func formatBrowserListDisplay(browsers []string) string {
	return core.FormatBrowserListDisplay(browsers)
}

func hasEnrichedTabIndex(tabs []any) bool {
	return core.HasEnrichedTabIndex(tabs)
}
