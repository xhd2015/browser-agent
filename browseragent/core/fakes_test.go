package core

import (
	"context"
	"errors"
	"strings"
	"time"
)

type fakeEnv struct {
	vals  map[string]string
	calls []string
}

func (f *fakeEnv) LookupEnv(key string) (string, bool) {
	f.calls = append(f.calls, "LookupEnv:"+key)
	v, ok := f.vals[key]
	return v, ok
}
func (f *fakeEnv) HomeDir() (string, error) {
	f.calls = append(f.calls, "HomeDir")
	return "/home/test", nil
}
func (f *fakeEnv) AbsPath(path string) (string, error) {
	f.calls = append(f.calls, "AbsPath:"+path)
	return path, nil
}
func (f *fakeEnv) Args() []string { f.calls = append(f.calls, "Args"); return nil }

type fakeConfig struct {
	proxyCfg    ProxyConfig
	proxyOK     bool
	proxyErr    error
	meta        DaemonMeta
	metaOK      bool
	metaErr     error
	configReads int
	metaReads   int
}

func (f *fakeConfig) ReadProxyServerConfig() (ProxyConfig, bool, error) {
	f.configReads++
	return f.proxyCfg, f.proxyOK, f.proxyErr
}
func (f *fakeConfig) ReadDaemonMeta(baseDir string) (DaemonMeta, bool, error) {
	f.metaReads++
	return f.meta, f.metaOK, f.metaErr
}

type fakeClock struct {
	now    time.Time
	afters []time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Unix(1700000000, 0)}
}
func (f *fakeClock) Now() time.Time {
	if f.now.IsZero() {
		f.now = time.Unix(1700000000, 0)
	}
	return f.now
}
func (f *fakeClock) After(d time.Duration) <-chan time.Time {
	f.afters = append(f.afters, d)
	f.now = f.now.Add(d)
	ch := make(chan time.Time, 1)
	ch <- f.now
	return ch
}
func (f *fakeClock) Since(t time.Time) time.Duration { return f.Now().Sub(t) }

type fakeSupervisor struct {
	meta    DaemonMeta
	err     error
	ensured []EnsureDaemonRequest
	alive   bool
}

func (f *fakeSupervisor) Ensure(ctx context.Context, req EnsureDaemonRequest) (DaemonMeta, error) {
	f.ensured = append(f.ensured, req)
	return f.meta, f.err
}
func (f *fakeSupervisor) Kill(ctx context.Context, meta DaemonMeta) error { return nil }
func (f *fakeSupervisor) IsAlive(pid int) bool                            { return f.alive }

type fakeControl struct {
	healthOK      bool
	createResult  CreateSessionResult
	createErr     error
	snapshots     []SessionSnapshot
	getCalls      int
	list          []SessionSnapshot
	listErr       error
	deleteOutcome DeleteSessionOutcome
	deleteErr     error
	jobResult     JobResult
	jobErr        error
	jobs          []JobRequest
	artifactData  []byte
	artifactErr   error
	artifactURLs  []string
}

func (f *fakeControl) Health(ctx context.Context, baseURL string) (bool, error) {
	return f.healthOK, nil
}
func (f *fakeControl) CreateSession(ctx context.Context, baseURL string, req CreateSessionRequest) (CreateSessionResult, error) {
	return f.createResult, f.createErr
}
func (f *fakeControl) GetSession(ctx context.Context, baseURL, sessionID string) (SessionSnapshot, error) {
	f.getCalls++
	if len(f.snapshots) == 0 {
		return SessionSnapshot{}, errors.New("no snapshot")
	}
	idx := f.getCalls - 1
	if idx >= len(f.snapshots) {
		idx = len(f.snapshots) - 1
	}
	return f.snapshots[idx], nil
}
func (f *fakeControl) ListSessions(ctx context.Context, baseURL string) ([]SessionSnapshot, error) {
	return f.list, f.listErr
}
func (f *fakeControl) DeleteSession(ctx context.Context, baseURL, sessionID string) (DeleteSessionOutcome, error) {
	return f.deleteOutcome, f.deleteErr
}
func (f *fakeControl) SubmitJob(ctx context.Context, baseURL string, req JobRequest) (JobResult, error) {
	f.jobs = append(f.jobs, req)
	return f.jobResult, f.jobErr
}
func (f *fakeControl) FetchArtifact(ctx context.Context, artifactURL string) ([]byte, error) {
	f.artifactURLs = append(f.artifactURLs, artifactURL)
	return f.artifactData, f.artifactErr
}
func (f *fakeControl) DeleteHARCapture(ctx context.Context, baseURL, sessionID, captureID, token string) error {
	return nil
}

type fakeBrowser struct {
	calls   []string
	openErr error
}

func (f *fakeBrowser) OpenChrome(ctx context.Context, req BrowserOpenRequest) error {
	f.calls = append(f.calls, "chrome:"+req.SessionURL)
	return f.openErr
}
func (f *fakeBrowser) OpenFirefox(ctx context.Context, req BrowserOpenRequest) error {
	f.calls = append(f.calls, "firefox:"+req.SessionURL)
	return f.openErr
}
func (f *fakeBrowser) OpenWakeupTab(ctx context.Context, req BrowserOpenRequest) error {
	f.calls = append(f.calls, "wakeup:"+req.ExtensionInstallPath)
	return nil
}

type fakeExtensions struct {
	path  string
	err   error
	calls int
}

func (f *fakeExtensions) EnsureExtension(ctx context.Context, req ExtensionEnsureRequest) (string, error) {
	f.calls++
	return f.path, f.err
}
func (f *fakeExtensions) FirefoxXPIPath(ctx context.Context, home string) (string, error) {
	return "", nil
}

type fakeSessionLogs struct {
	appends   []string
	lines     []string
	exists    bool
	existsErr error
}

func (f *fakeSessionLogs) Append(ctx context.Context, baseDir, sessionID, level, msg string, fields map[string]any) error {
	f.appends = append(f.appends, level+":"+msg)
	return nil
}
func (f *fakeSessionLogs) ReadLines(ctx context.Context, baseDir, sessionID string, tail int) ([]string, error) {
	return f.lines, nil
}
func (f *fakeSessionLogs) DirExists(ctx context.Context, baseDir, sessionID string) (bool, error) {
	return f.exists, f.existsErr
}

type fakeExtLogs struct {
	lines []string
	err   error
}

func (f *fakeExtLogs) Append(ctx context.Context, baseDir string, ev ExtensionLogEvent) error {
	return nil
}
func (f *fakeExtLogs) ReadLines(ctx context.Context, baseDir, browser string, tail int) ([]string, error) {
	return f.lines, f.err
}

type fakeHAR struct {
	preflight int
	artifacts []string
	manifests []HARManifest
	published []string
}

func (f *fakeHAR) Preflight(ctx context.Context, outputDir, sessionID string, isDefault bool) error {
	f.preflight++
	return nil
}
func (f *fakeHAR) WriteArtifact(ctx context.Context, outputDir string, tabID int, fileName string, data []byte) error {
	f.artifacts = append(f.artifacts, fileName)
	return nil
}
func (f *fakeHAR) WriteManifest(ctx context.Context, outputDir string, manifest HARManifest) error {
	f.manifests = append(f.manifests, manifest)
	return nil
}
func (f *fakeHAR) Publish(ctx context.Context, outputDir, sessionID string, isDefault bool) error {
	f.published = append(f.published, outputDir)
	return nil
}

func snapshotConnected(sid string) SessionSnapshot {
	return SessionSnapshot{SessionID: sid, Extension: SessionExtension{Connected: true, SupportsBrowserAgent: true}}
}

func containsCall(calls []string, prefix string) bool {
	for _, c := range calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}
