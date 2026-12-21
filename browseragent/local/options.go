package local

import (
	"context"
	"io"
	"net/http"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// ExecRunner abstracts external process execution for browser launching.
type ExecRunner interface {
	LookPath(file string) (string, error)
	Start(ctx context.Context, name string, args []string) error
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// ProcessOps abstracts process liveness and forced termination.
type ProcessOps interface {
	IsAlive(pid int) bool
	Kill(pid int) error
}

// AssetSource supplies embedded/in-memory extension assets without performing
// filesystem side effects. Local performs extraction and file writes.
type AssetSource interface {
	ChromeExtensionFiles() (files map[string][]byte, version string, err error)
	FirefoxXPI() (data []byte, version string, ok bool, err error)
}

// SpawnRequest is the explicit request to start a detached daemon process.
type SpawnRequest struct {
	BaseDir string
	BaseURL string
	Addr    string
}

// Options configures Local. Zero-valued fields select production defaults that
// are only invoked lazily inside method calls.
type Options struct {
	Env         core.Environment
	Clock       core.Clock
	IDs         core.IDSource
	HTTPClient  *http.Client
	AssetSource AssetSource
	ExecRunner  ExecRunner
	ProcessOps  ProcessOps
	Home        string
	BaseDir     string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer

	// SpawnFn, when non-nil, replaces detached daemon spawning (tests).
	SpawnFn func(ctx context.Context, req SpawnRequest) error
	// Optional browser launch overrides (root CLI inject hooks / tests).
	OpenChromeFn  func(sessionURL, extensionInstallPath string) error
	OpenFirefoxFn func(sessionURL string) error
	OpenWakeupFn  func(extensionInstallPath string) error
	// HealthTimeout is the maximum wait for a freshly spawned daemon.
	HealthTimeoutMillis int64
}
