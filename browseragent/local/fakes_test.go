package local

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type countingEnv struct {
	vals        map[string]string
	home        string
	lookupCalls int
	homeCalls   int
	absCalls    int
	argsCalls   int
}

func (e *countingEnv) LookupEnv(key string) (string, bool) {
	e.lookupCalls++
	v, ok := e.vals[key]
	return v, ok
}
func (e *countingEnv) HomeDir() (string, error)            { e.homeCalls++; return e.home, nil }
func (e *countingEnv) AbsPath(path string) (string, error) { e.absCalls++; return filepath.Abs(path) }
func (e *countingEnv) Args() []string                      { e.argsCalls++; return []string{"browser-agent"} }

type fakeExec struct {
	lookPathCalls int
	startCalls    []string
	runCalls      []string
	lookPathPath  string
	lookPathErr   error
	startErr      error
	runOut        []byte
	runErr        error
}

func (e *fakeExec) LookPath(file string) (string, error) {
	e.lookPathCalls++
	return e.lookPathPath, e.lookPathErr
}
func (e *fakeExec) Start(ctx context.Context, name string, args []string) error {
	e.startCalls = append(e.startCalls, name+" "+joinArgs(args))
	return e.startErr
}
func (e *fakeExec) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	e.runCalls = append(e.runCalls, name+" "+joinArgs(args))
	return e.runOut, e.runErr
}

func joinArgs(args []string) string {
	out := ""
	for i, a := range args {
		if i > 0 {
			out += " "
		}
		out += a
	}
	return out
}

type fakeProcess struct {
	aliveCalls int
	killCalls  int
	alive      bool
}

func (p *fakeProcess) IsAlive(pid int) bool { p.aliveCalls++; return p.alive }
func (p *fakeProcess) Kill(pid int) error   { p.killCalls++; return nil }

type fakeAssetSource struct {
	chromeCalls  int
	firefoxCalls int
	files        map[string][]byte
	version      string
	xpi          []byte
	xpiVersion   string
	xpiOK        bool
	err          error
}

func (a *fakeAssetSource) ChromeExtensionFiles() (map[string][]byte, string, error) {
	a.chromeCalls++
	return a.files, a.version, a.err
}
func (a *fakeAssetSource) FirefoxXPI() ([]byte, string, bool, error) {
	a.firefoxCalls++
	return a.xpi, a.xpiVersion, a.xpiOK, a.err
}

func validManifestBytes() []byte {
	return []byte(`{"version":"1.0.0","permissions":["debugger","tabs","alarms","storage"],"host_permissions":["http://127.0.0.1:43761/*","<all_urls>"]}`)
}

func fakeClockAt(t time.Time) *coreClockFake { return &coreClockFake{now: t} }

type coreClockFake struct {
	now    time.Time
	afters int
}

func (c *coreClockFake) Now() time.Time                  { return c.now }
func (c *coreClockFake) Since(t time.Time) time.Duration { return c.now.Sub(t) }
func (c *coreClockFake) After(d time.Duration) <-chan time.Time {
	c.afters++
	c.now = c.now.Add(d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

func assertNoDirCreated(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected empty dir %s, got %v", dir, entries)
	}
}
