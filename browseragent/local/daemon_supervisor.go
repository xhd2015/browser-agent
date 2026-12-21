package local

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// LocalDaemonSupervisor implements core.DaemonSupervisor using detached serve
// processes, server.json discovery and HTTP health checks. Construction performs
// no probing/spawning/file writes.
type LocalDaemonSupervisor struct {
	Env                 core.Environment
	Config              core.ConfigStore
	Control             core.ControlPlane
	Clock               core.Clock
	Home                string
	SpawnFn             func(ctx context.Context, req SpawnRequest) error
	Process             ProcessOps
	Exec                ExecRunner
	HealthTimeoutMillis int64
}

func (s *LocalDaemonSupervisor) process() ProcessOps {
	if s.Process != nil {
		return s.Process
	}
	return osProcessOps{}
}

func (s *LocalDaemonSupervisor) clock() core.Clock {
	if s.Clock != nil {
		return s.Clock
	}
	return &SystemClock{}
}

func defaultHealthTimeout() time.Duration { return 5 * time.Second }

func parseHostPort(addr string) (string, string, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return core.DefaultControlHost, core.DefaultControlPortString(), nil
	}
	if strings.HasPrefix(addr, "http://") {
		addr = strings.TrimPrefix(addr, "http://")
	} else if strings.HasPrefix(addr, "https://") {
		addr = strings.TrimPrefix(addr, "https://")
	}
	h, p := core.ParseHostPortFromAddr(addr)
	if h == "" || p == 0 {
		return "", "", fmt.Errorf("invalid daemon address %q", addr)
	}
	return h, fmt.Sprintf("%d", p), nil
}

func (s *LocalDaemonSupervisor) spawnDefault(ctx context.Context, req SpawnRequest) error {
	host, port, err := parseHostPort(req.Addr)
	if err != nil {
		return err
	}
	bin, err := s.resolveServeBinary()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(req.BaseDir, 0o755); err != nil {
		return fmt.Errorf("mkdir base dir: %w", err)
	}
	logPath := filepath.Join(req.BaseDir, "serve.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open serve.log: %w", err)
	}
	defer logFile.Close()
	cmd := exec.CommandContext(ctx, bin, "serve", "--base-dir", req.BaseDir, "--host", host, "--port", port)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	detachProcess(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start detached serve: %w", err)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func (s *LocalDaemonSupervisor) resolveServeBinary() (string, error) {
	if s.Env != nil {
		args := s.Env.Args()
		if len(args) > 0 && args[0] != "" {
			base := filepath.Base(args[0])
			if strings.HasPrefix(base, "browser-agent") && !strings.Contains(base, ".test") {
				return args[0], nil
			}
		}
	}
	if path, err := exec.LookPath("browser-agent"); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("browser-agent binary not found for daemon spawn")
}

func (s *LocalDaemonSupervisor) spawn(ctx context.Context, req SpawnRequest) error {
	if s.SpawnFn != nil {
		return s.SpawnFn(ctx, req)
	}
	return s.spawnDefault(ctx, req)
}

func (s *LocalDaemonSupervisor) healthOK(ctx context.Context, baseURL string) bool {
	if s.Control == nil || strings.TrimSpace(baseURL) == "" {
		return false
	}
	ok, err := s.Control.Health(ctx, baseURL)
	return err == nil && ok
}

func (s *LocalDaemonSupervisor) readMeta(baseDir string) (core.DaemonMeta, bool, error) {
	if s.Config == nil {
		return core.DaemonMeta{}, false, nil
	}
	return s.Config.ReadDaemonMeta(baseDir)
}

func (s *LocalDaemonSupervisor) checkForeignPort(ctx context.Context, addr string) error {
	baseURL := "http://" + addr
	if s.healthOK(ctx, baseURL) {
		return nil
	}
	conn, err := net.DialTimeout("tcp", addr, 300*time.Millisecond)
	if err == nil {
		_ = conn.Close()
		msg := fmt.Sprintf("browser-agent: error: control port %s is in use by another process (not browser-agent daemon)", addr)
		hint := "stop the other process, or use --server-port <port> with matching serve --port <port>"
		return fmt.Errorf("%s\nhint: %s", msg, hint)
	}
	return nil
}

// Ensure returns an existing healthy daemon or spawns one and waits until ready.
func (s *LocalDaemonSupervisor) Ensure(ctx context.Context, req core.EnsureDaemonRequest) (core.DaemonMeta, error) {
	baseDir := strings.TrimSpace(req.BaseDir)
	if baseDir == "" {
		return core.DaemonMeta{}, core.NewOpError(core.ErrorKindInvalidArgument, "invalid_argument", "BaseDir is required")
	}
	addr := strings.TrimSpace(req.Addr)
	if addr == "" {
		addr = core.DefaultAddr
	}
	if err := s.checkForeignPort(ctx, addr); err != nil {
		return core.DaemonMeta{}, err
	}

	meta, ok, err := s.readMeta(baseDir)
	if err != nil {
		return core.DaemonMeta{}, err
	}
	if ok {
		pid := meta.PID
		if pid <= 0 || s.process().IsAlive(pid) {
			baseURL := core.DaemonMetaBaseURL(meta)
			if s.healthOK(ctx, baseURL) {
				daemonVer := core.EffectiveDaemonVersion(meta.DaemonVersion)
				clientVer := core.EffectiveDaemonVersion(req.ClientVersion)
				if req.ClientVersion != "" && core.CompareVersion(clientVer, daemonVer) > 0 {
					// Upgrade: best-effort prepare-upgrade, then kill and respawn.
					_ = postPrepareUpgrade(ctx, baseURL, 1000)
					wait := s.clock().After(time.Second)
					select {
					case <-ctx.Done():
						return core.DaemonMeta{}, ctx.Err()
					case <-wait:
					}
					if err := s.Kill(ctx, meta); err != nil {
						return core.DaemonMeta{}, fmt.Errorf("kill daemon for upgrade: %w", err)
					}
					ok = false
				} else {
					if meta.BaseDir == "" {
						meta.BaseDir = baseDir
					}
					if meta.Addr == "" {
						meta.Addr = addr
					}
					if meta.BaseURL == "" {
						meta.BaseURL = baseURL
					}
					return meta, nil
				}
			}
		}
	}

	if foreign, found, inspectErr := s.inspectForeignDaemon(ctx, addr, "http://"+addr); found {
		if inspectErr != nil {
			return core.DaemonMeta{}, fmt.Errorf("%s; %v", foreign.Error(), inspectErr)
		}
		connected := len(foreign.ConnectedSessions) + len(foreign.ConnectedInstances)
		if req.TakeoverForeignDaemon && connected == 0 {
			if err := s.takeoverForeignDaemon(ctx, foreign); err != nil {
				return core.DaemonMeta{}, fmt.Errorf("take over browser-agent daemon at %s: %w", addr, err)
			}
		} else {
			foreign.TakeoverRefused = req.TakeoverForeignDaemon
			return core.DaemonMeta{}, foreign
		}
	}

	spawnReq := SpawnRequest{BaseDir: baseDir, Addr: addr, BaseURL: "http://" + addr}
	if err := s.spawn(ctx, spawnReq); err != nil {
		return core.DaemonMeta{}, fmt.Errorf("spawn daemon: %w", err)
	}
	timeout := defaultHealthTimeout()
	if req.Timeout > 0 {
		timeout = req.Timeout
	}
	if s.HealthTimeoutMillis > 0 {
		timeout = time.Duration(s.HealthTimeoutMillis) * time.Millisecond
	}
	return s.waitReady(ctx, baseDir, addr, timeout)
}

func postPrepareUpgrade(ctx context.Context, baseURL string, delayMS int) error {
	raw, _ := json.Marshal(map[string]any{"delay_ms": delayMS})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/admin/prepare-upgrade", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	return nil
}

func (s *LocalDaemonSupervisor) waitReady(ctx context.Context, baseDir, addr string, timeout time.Duration) (core.DaemonMeta, error) {
	clock := s.clock()
	started := clock.Now()
	deadline := started.Add(timeout)
	for {
		meta, ok, err := s.readMeta(baseDir)
		if err == nil && ok {
			baseURL := core.DaemonMetaBaseURL(meta)
			if baseURL == "" {
				baseURL = "http://" + addr
			}
			if s.healthOK(ctx, baseURL) {
				if meta.BaseDir == "" {
					meta.BaseDir = baseDir
				}
				if meta.Addr == "" {
					meta.Addr = addr
				}
				if meta.BaseURL == "" {
					meta.BaseURL = baseURL
				}
				return meta, nil
			}
		}
		if !clock.Now().Before(deadline) {
			return core.DaemonMeta{}, core.NewOpError(core.ErrorKindUnavailable, "daemon_timeout", fmt.Sprintf("daemon did not become ready within %s", timeout))
		}
		select {
		case <-ctx.Done():
			return core.DaemonMeta{}, ctx.Err()
		case <-clock.After(250 * time.Millisecond):
		}
	}
}

// Kill shuts down the daemon gracefully then force-kills the pid if still alive.
func (s *LocalDaemonSupervisor) Kill(ctx context.Context, meta core.DaemonMeta) error {
	baseURL := core.DaemonMetaBaseURL(meta)
	if baseURL != "" {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(baseURL, "/")+"/v1/shutdown", nil)
		if err == nil {
			if res, derr := http.DefaultClient.Do(req); derr == nil {
				res.Body.Close()
			}
		}
	}
	clock := s.clock()
	deadline := clock.Now().Add(10 * time.Second)
	for meta.PID > 0 && s.process().IsAlive(meta.PID) && clock.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-clock.After(100 * time.Millisecond):
		}
	}
	if meta.PID > 0 && s.process().IsAlive(meta.PID) {
		if err := s.process().Kill(meta.PID); err != nil {
			return fmt.Errorf("force kill daemon pid %d: %w", meta.PID, err)
		}
	}
	if strings.TrimSpace(meta.BaseDir) != "" {
		if err := os.Remove(filepath.Join(meta.BaseDir, "server.json")); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

func (s *LocalDaemonSupervisor) IsAlive(pid int) bool {
	return s.process().IsAlive(pid)
}
