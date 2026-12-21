package browseragent

import "github.com/xhd2015/browser-agent/browseragent/core"

// Package browseragent implements the browser-agent control plane:
// session resolve, job queue/RPC, WebSocket extension control, and session UI.

const (
	// ProductName is the CLI / product display name.
	ProductName = core.ProductName
	// FeatureBrowserAgent is the capability advertised by the extension hello.
	FeatureBrowserAgent = core.FeatureBrowserAgent
	// MinBrowserAgentVersion is the floor for supports_browser_agent.
	MinBrowserAgentVersion = core.MinBrowserAgentVersion

	// Session phases.
	PhaseWaitingExtension   = core.PhaseWaitingExtension
	PhaseExtensionConnected = core.PhaseExtensionConnected

	// Job statuses.
	JobStatusQueued  = core.JobStatusQueued
	JobStatusRunning = core.JobStatusRunning
	JobStatusDone    = core.JobStatusDone
	JobStatusFailed  = core.JobStatusFailed
	JobStatusExpired = core.JobStatusExpired

	// Canonical job type strings (shared with CLI / extension / react protocol).
	JobTypeInfo       = core.JobTypeInfo
	JobTypeEval       = core.JobTypeEval
	JobTypeRun        = core.JobTypeRun
	JobTypeLogs       = core.JobTypeLogs
	JobTypeScreenshot = core.JobTypeScreenshot
	JobTypeCDP        = core.JobTypeCDP
	JobTypeCreateTab  = core.JobTypeCreateTab
	JobTypeHARStart   = core.JobTypeHARStart
	JobTypeHAREnd     = core.JobTypeHAREnd
)

// IsKnownJobType reports whether s is a canonical job type string.
func IsKnownJobType(s string) bool {
	return core.IsKnownJobType(s)
}
