package core

import (
	"context"
	"time"
)

// Environment abstracts environment/process metadata reads.
type Environment interface {
	LookupEnv(key string) (string, bool)
	HomeDir() (string, error)
	AbsPath(path string) (string, error)
	Args() []string
}

// ConfigStore reads local configuration/discovery files.
type ConfigStore interface {
	ReadProxyServerConfig() (ProxyConfig, bool, error)
	ReadDaemonMeta(baseDir string) (DaemonMeta, bool, error)
}

// Clock abstracts time reads and waits.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
	Since(t time.Time) time.Duration
}

// IDSource produces session/job/token identifiers.
type IDSource interface {
	NewSessionID() (string, error)
	NewID(prefix string) (string, error)
	NewToken(nbytes int) (string, error)
}

// CreateSessionRequest is the control-plane create-session payload.
type CreateSessionRequest struct {
	SessionID string `json:"session_id,omitempty"`
	Browser   string `json:"browser,omitempty"`
}

// CreateSessionResult is the control-plane create-session result.
type CreateSessionResult struct {
	SessionID  string `json:"session_id"`
	SessionURL string `json:"session_url,omitempty"`
	SessionDir string `json:"session_dir,omitempty"`
	MetaPath   string `json:"meta_path,omitempty"`
	SystemPath string `json:"system_path,omitempty"`
}

// DeleteSessionOutcome captures the delete HTTP outcome categories.
type DeleteSessionOutcome struct {
	Status int    `json:"status"`
	Body   string `json:"body,omitempty"`
}

// ControlPlane is the daemon-facing HTTP capability.
type ControlPlane interface {
	Health(ctx context.Context, baseURL string) (bool, error)
	CreateSession(ctx context.Context, baseURL string, req CreateSessionRequest) (CreateSessionResult, error)
	GetSession(ctx context.Context, baseURL, sessionID string) (SessionSnapshot, error)
	ListSessions(ctx context.Context, baseURL string) ([]SessionSnapshot, error)
	DeleteSession(ctx context.Context, baseURL, sessionID string) (DeleteSessionOutcome, error)
	SubmitJob(ctx context.Context, baseURL string, req JobRequest) (JobResult, error)
	FetchArtifact(ctx context.Context, artifactURL string) ([]byte, error)
	DeleteHARCapture(ctx context.Context, baseURL, sessionID, captureID, token string) error
}

// EnsureDaemonRequest asks the supervisor to ensure a local daemon.
type EnsureDaemonRequest struct {
	BaseDir               string
	Addr                  string
	ClientVersion         string
	Timeout               time.Duration
	TakeoverForeignDaemon bool
}

// DaemonSupervisor manages the local daemon lifecycle.
type DaemonSupervisor interface {
	Ensure(ctx context.Context, req EnsureDaemonRequest) (DaemonMeta, error)
	Kill(ctx context.Context, meta DaemonMeta) error
	IsAlive(pid int) bool
}

// BrowserOpenRequest asks a browser launcher to open a session page.
type BrowserOpenRequest struct {
	SessionURL           string
	Browser              string
	ExtensionInstallPath string
	AdhocDataDir         string
	AdhocBrowserProfile  bool
}

// BrowserLauncher opens Chrome/Firefox or wakeup tabs.
type BrowserLauncher interface {
	OpenChrome(ctx context.Context, req BrowserOpenRequest) error
	OpenFirefox(ctx context.Context, req BrowserOpenRequest) error
	OpenWakeupTab(ctx context.Context, req BrowserOpenRequest) error
}

// ExtensionEnsureRequest asks for a canonical extension path for a browser.
type ExtensionEnsureRequest struct {
	Browser string
	Home    string
}

// ExtensionProvider prepares/extracts embedded extension assets.
type ExtensionProvider interface {
	EnsureExtension(ctx context.Context, req ExtensionEnsureRequest) (string, error)
	FirefoxXPIPath(ctx context.Context, home string) (string, error)
}

// SessionLogStore persists per-session JSONL logs.
type SessionLogStore interface {
	Append(ctx context.Context, baseDir, sessionID, level, msg string, fields map[string]any) error
	ReadLines(ctx context.Context, baseDir, sessionID string, tail int) ([]string, error)
	DirExists(ctx context.Context, baseDir, sessionID string) (bool, error)
}

// ExtensionLogStore persists extension-scoped JSONL logs.
type ExtensionLogStore interface {
	Append(ctx context.Context, baseDir string, ev ExtensionLogEvent) error
	ReadLines(ctx context.Context, baseDir, browser string, tail int) ([]string, error)
}

// HARStore handles output directory preflight/staging/publish for HAR exports.
type HARStore interface {
	Preflight(ctx context.Context, outputDir, sessionID string, isDefault bool) error
	WriteArtifact(ctx context.Context, outputDir string, tabID int, fileName string, data []byte) error
	WriteManifest(ctx context.Context, outputDir string, manifest HARManifest) error
	Publish(ctx context.Context, outputDir, sessionID string, isDefault bool) error
}

// Deps aggregates every side-effect capability used by Service.
type Deps struct {
	Env         Environment
	Config      ConfigStore
	Clock       Clock
	IDs         IDSource
	Control     ControlPlane
	Supervisor  DaemonSupervisor
	Browser     BrowserLauncher
	Extensions  ExtensionProvider
	SessionLogs SessionLogStore
	ExtLogs     ExtensionLogStore
	HAR         HARStore
}
