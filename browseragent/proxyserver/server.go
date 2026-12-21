package proxyserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// Serve listens on addr and serves the proxy protocol until ctx is cancelled.
// It is the only network-serving entry point; construction/NewHandler perform no I/O.
func Serve(ctx context.Context, addr string, backend Backend, opts ...ServerOption) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return fmt.Errorf("proxy-server: --addr is required")
	}
	if backend == nil {
		return fmt.Errorf("proxy-server: backend is required")
	}
	cfg := applyServerOptions(opts)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("proxy-server listen %s: %w", addr, err)
	}
	srv := &http.Server{
		Handler:           NewHandler(backend, opts...),
		ReadHeaderTimeout: cfg.readHeaderTimeout,
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.Serve(ln)
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		serr := <-errCh
		if errors.Is(serr, http.ErrServerClosed) {
			return nil
		}
		return serr
	case serr := <-errCh:
		if errors.Is(serr, http.ErrServerClosed) {
			return nil
		}
		return serr
	}
}
