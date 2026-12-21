package client

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

// ProxyServerOptions configures ServeProxyServer.
type ProxyServerOptions struct {
	Addr    string
	BaseDir string
	Home    string

	LocalOptions      local.Options
	ProxyVersion      string
	MaxRequestBytes   int64
	ReadHeaderTimeout time.Duration
}

// ServeProxyServer starts the local proxy server using the local package for
// side effects. This is an explicit serving call: home/baseDir resolution and
// listening happen here, not in package init or constructors.
func ServeProxyServer(ctx context.Context, opts ProxyServerOptions) error {
	addr := strings.TrimSpace(opts.Addr)
	if addr == "" {
		addr = "127.0.0.1:43762"
	}
	localOpts := opts.LocalOptions
	env := localOpts.Env
	if env == nil {
		env = &local.OSEnvironment{}
		localOpts.Env = env
	}
	home := strings.TrimSpace(opts.Home)
	if home == "" {
		home = strings.TrimSpace(localOpts.Home)
	}
	if home == "" {
		h, err := env.HomeDir()
		if err != nil {
			return fmt.Errorf("proxy-server resolve home: %w", err)
		}
		home = h
	}
	baseDir := strings.TrimSpace(opts.BaseDir)
	if baseDir == "" {
		baseDir = strings.TrimSpace(localOpts.BaseDir)
	}
	if baseDir == "" {
		baseDir = core.DefaultCLIBaseDir(home)
	}
	localOpts.Home = home
	localOpts.BaseDir = baseDir

	l := local.New(localOpts)
	svc := core.NewService(l.Deps())
	backend := NewServerBackend(svc, baseDir)

	var serverOpts []proxyserver.ServerOption
	if strings.TrimSpace(opts.ProxyVersion) != "" {
		serverOpts = append(serverOpts, proxyserver.WithProxyVersion(opts.ProxyVersion))
	}
	if opts.MaxRequestBytes > 0 {
		serverOpts = append(serverOpts, proxyserver.WithMaxRequestBytes(opts.MaxRequestBytes))
	}
	if opts.ReadHeaderTimeout > 0 {
		serverOpts = append(serverOpts, proxyserver.WithReadHeaderTimeout(opts.ReadHeaderTimeout))
	}
	return proxyserver.Serve(ctx, addr, backend, serverOpts...)
}
