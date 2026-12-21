package browseragent

import "github.com/xhd2015/browser-agent/browseragent/core"

// ComputeSessionStatus derives status and a human label from page count and extension state.
// pageCount nil means unknown telemetry (display —).
func ComputeSessionStatus(pageCount *int, connected, supportsBA bool) (status, label string) {
	return core.ComputeSessionStatus(pageCount, connected, supportsBA)
}

func statusColor(colors serveColor, status string, label string) string {
	switch status {
	case "no_session_page":
		return colors.red(label)
	case "multiple_pages", "unsupported_extension":
		return colors.orange(label)
	case "page_no_extension":
		return colors.yellow(label)
	case "ready":
		return colors.green(label)
	default:
		return colors.gray(label)
	}
}
