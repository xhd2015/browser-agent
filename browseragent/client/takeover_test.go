package client

import (
	"context"
	"strings"
	"testing"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

type takeoverBackend struct {
	proxyserver.Backend
	req core.SessionNewRequest
}

func (b *takeoverBackend) SessionNew(ctx context.Context, req core.SessionNewRequest) (core.SessionNewResult, error) {
	b.req = req
	return core.SessionNewResult{SessionID: "s1"}, nil
}

func TestHandleSessionNewForwardsTakeoverForeignDaemon(t *testing.T) {
	backend := &takeoverBackend{}
	var out, errBuf strings.Builder
	c := &cliCtx{
		ctx:    context.Background(),
		client: &Client{backend: backend},
		envMap: map[string]string{},
		stdout: &out,
		stderr: &errBuf,
	}
	err := handleSessionNew(c, []string{
		"--base-dir", "/b",
		"--no-open-chrome",
		"--no-wait",
		"--takeover-foreign-daemon",
	})
	if err != nil {
		t.Fatalf("handleSessionNew = %v", err)
	}
	if !backend.req.TakeoverForeignDaemon || backend.req.BaseDir != "/b" {
		t.Fatalf("request = %#v", backend.req)
	}
}

func TestCLIProxyRejectsTakeoverForeignDaemonFlag(t *testing.T) {
	var out, errBuf strings.Builder
	err := HandleCLIWithContext(context.Background(), []string{
		"session", "new",
		"--proxy-server", "http://proxy.example:43762",
		"--takeover-foreign-daemon",
	}, map[string]string{}, &out, &errBuf, RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "--takeover-foreign-daemon cannot be used with proxy mode") {
		t.Fatalf("err = %v", err)
	}
}
