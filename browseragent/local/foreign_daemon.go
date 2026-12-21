package local

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

const foreignDaemonShutdownTimeout = 12 * time.Second

// daemonHealthProbe is implemented by HTTPControlPlane so the supervisor can
// tell which base directory owns the daemon holding the control port.
type daemonHealthProbe interface {
	DaemonHealth(ctx context.Context, baseURL string) (core.DaemonHealth, error)
}

type extensionConnectionLister interface {
	ListExtensionConnections(ctx context.Context, baseURL string) ([]string, error)
}

func (s *LocalDaemonSupervisor) execRunner() ExecRunner {
	if s.Exec != nil {
		return s.Exec
	}
	return OSExecRunner{}
}

func (s *LocalDaemonSupervisor) inspectForeignDaemon(ctx context.Context, addr, baseURL string) (*core.ForeignDaemonError, bool, error) {
	if s.Control == nil {
		return nil, false, nil
	}
	probe, ok := s.Control.(daemonHealthProbe)
	if !ok {
		return nil, false, nil
	}
	hp, err := probe.DaemonHealth(ctx, baseURL)
	if err != nil {
		return nil, false, nil
	}
	if !hp.OK || hp.Product != core.ProductName {
		return nil, false, nil
	}
	foreign := &core.ForeignDaemonError{
		Addr:          addr,
		BaseDir:       hp.BaseDir,
		DaemonVersion: hp.DaemonVersion,
	}
	sessions, err := s.Control.ListSessions(ctx, baseURL)
	if err != nil {
		return foreign, true, fmt.Errorf("inspect connected sessions: %w", err)
	}
	for _, session := range sessions {
		if session.Extension.Connected {
			foreign.ConnectedSessions = append(foreign.ConnectedSessions, session.SessionID)
		}
	}
	if lister, ok := s.Control.(extensionConnectionLister); ok {
		instances, err := lister.ListExtensionConnections(ctx, baseURL)
		if err != nil {
			return foreign, true, fmt.Errorf("inspect connected instances: %w", err)
		}
		for _, id := range instances {
			id = strings.TrimSpace(id)
			if id == "" {
				id = "instance"
			}
			foreign.ConnectedInstances = append(foreign.ConnectedInstances, id)
		}
	}
	return foreign, true, nil
}

func (s *LocalDaemonSupervisor) takeoverForeignDaemon(ctx context.Context, foreign *core.ForeignDaemonError) error {
	if ctx == nil {
		ctx = context.Background()
	}
	baseDir := strings.TrimSpace(foreign.BaseDir)
	if baseDir == "" {
		return fmt.Errorf("foreign browser-agent daemon base_dir is unknown")
	}
	bin, err := s.resolveServeBinary()
	if err != nil {
		return err
	}
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), foreignDaemonShutdownTimeout)
	defer cancel()
	out, err := s.execRunner().Run(stopCtx, bin, "serve", "--stop", "--base-dir", baseDir)
	if err != nil {
		detail := strings.TrimSpace(string(out))
		if i := strings.IndexByte(detail, '\n'); i >= 0 {
			detail = detail[:i]
		}
		if detail != "" {
			return fmt.Errorf("browser-agent serve --stop --base-dir %s: %w: %s", baseDir, err, detail)
		}
		return fmt.Errorf("browser-agent serve --stop --base-dir %s: %w", baseDir, err)
	}
	baseURL := "http://" + foreign.Addr
	deadline := s.clock().Now().Add(5 * time.Second)
	for s.healthOK(ctx, baseURL) {
		if !s.clock().Now().Before(deadline) {
			return fmt.Errorf("foreign browser-agent daemon still owns control port %s", foreign.Addr)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.clock().After(50 * time.Millisecond):
		}
	}
	return nil
}
