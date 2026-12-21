package browseragent

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/client"
	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
)

type fixtureExtensionAssetSource struct{}

func (fixtureExtensionAssetSource) ChromeExtensionFiles() (map[string][]byte, string, error) {
	root := filepath.Join("fixtures", "extension")
	files := map[string][]byte{}
	err := filepath.Walk(root, func(p string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		files[filepath.ToSlash(rel)] = data
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	raw := files["manifest.json"]
	var mani struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &mani); err != nil {
		return nil, "", err
	}
	return files, strings.TrimSpace(mani.Version), nil
}

func (fixtureExtensionAssetSource) FirefoxXPI() ([]byte, string, bool, error) {
	return nil, "", false, nil
}

func TestProxyServerRealSessionLifecycle(t *testing.T) {
	// The local daemon defaults to 127.0.0.1:43761; skip only if something is
	// already listening there in the developer environment.
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:43761", 100*time.Millisecond); err == nil {
		_ = conn.Close()
		t.Skip("127.0.0.1:43761 already in use; skipping real proxy-server lifecycle test")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	proxyAddr := ln.Addr().String()
	_ = ln.Close()

	proxyHome := t.TempDir()
	proxyBase := t.TempDir()
	clientHome := t.TempDir()

	daemonCtx, daemonCancel := context.WithCancel(context.Background())
	t.Cleanup(daemonCancel)
	spawn := func(ctx context.Context, req local.SpawnRequest) error {
		go func() {
			_, _ = RunDaemon(daemonCtx, DaemonConfig{
				Addr:    req.Addr,
				BaseDir: req.BaseDir,
				Stdout:  io.Discard,
				Stderr:  io.Discard,
			})
		}()
		return nil
	}

	serveCtx, serveCancel := context.WithCancel(context.Background())
	t.Cleanup(serveCancel)
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- client.ServeProxyServer(serveCtx, client.ProxyServerOptions{
			Addr:    proxyAddr,
			Home:    proxyHome,
			BaseDir: proxyBase,
			LocalOptions: local.Options{
				AssetSource: fixtureExtensionAssetSource{},
				SpawnFn:     spawn,
			},
		})
	}()
	// Wait until proxy health responds.
	pc, _, err := client.New(client.Options{
		ModeInput: client.ModeInput{
			ProxyServerFlag:    "http://" + proxyAddr,
			ProxyServerFlagSet: true,
			EnvMap:             map[string]string{"HOME": clientHome},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for {
		hctx, hcancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		err = pc.Health(hctx)
		hcancel()
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("proxy server not healthy: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Verify the proxy-server host can create a real session through local
	// backend side effects while the client HOME stays untouched.
	created, err := pc.SessionNew(context.Background(), core.SessionNewRequest{NoOpenChrome: true, NoWait: true, Browser: "chrome"})
	if err != nil {
		t.Fatalf("proxy session new: %v", err)
	}
	if err := core.ValidateSessionID(created.SessionID); err != nil {
		t.Fatalf("session id %q: %v", created.SessionID, err)
	}
	if !strings.Contains(created.ExtensionInstallPath, proxyHome) || !strings.Contains(created.ExtensionInstallPath, "managed-chrome") {
		t.Fatalf("extension path = %q (want under proxy home %q)", created.ExtensionInstallPath, proxyHome)
	}
	if _, err := os.Stat(filepath.Join(created.ExtensionInstallPath, "manifest.json")); err != nil {
		t.Fatalf("proxy host extension missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(proxyBase, "server.json")); err != nil {
		t.Fatalf("proxy host daemon meta missing: %v", err)
	}
	sessionDir := filepath.Join(proxyBase, "sessions", created.SessionID)
	if _, err := os.Stat(filepath.Join(sessionDir, "meta.json")); err != nil {
		t.Fatalf("proxy host session dir missing: %v", err)
	}
	// Client HOME must remain free of browser-agent state.
	entries, _ := os.ReadDir(clientHome)
	if len(entries) != 0 {
		t.Fatalf("proxy client wrote local state in HOME: %v", entries)
	}

	list, err := pc.SessionList(context.Background(), core.SessionListRequest{})
	if err != nil || len(list.Sessions) == 0 || list.Sessions[0].SessionID != created.SessionID {
		t.Fatalf("proxy session list = %#v err=%v", list, err)
	}
	info, err := pc.SessionInfo(context.Background(), core.SessionInfoRequest{SessionID: created.SessionID})
	if err != nil || info.Snapshot.SessionID != created.SessionID {
		t.Fatalf("proxy session info = %#v err=%v", info, err)
	}
	logs, err := pc.SessionLogs(context.Background(), core.SessionLogRequest{SessionID: created.SessionID})
	if err != nil || len(logs.Lines) == 0 {
		t.Fatalf("proxy session log = %#v err=%v", logs, err)
	}
	var sawCreated bool
	for _, ln := range logs.Lines {
		if strings.Contains(ln, "session_created") {
			sawCreated = true
			break
		}
	}
	if !sawCreated {
		t.Fatalf("proxy session log missing session_created: %v", logs.Lines)
	}
	if _, err := pc.SessionDelete(context.Background(), core.SessionDeleteRequest{SessionID: created.SessionID}); err != nil {
		t.Fatalf("proxy session delete: %v", err)
	}
	after, err := pc.SessionList(context.Background(), core.SessionListRequest{})
	if err != nil || len(after.Sessions) != 0 {
		t.Fatalf("proxy list after delete = %#v err=%v", after, err)
	}

	serveCancel()
	select {
	case err := <-serveDone:
		if err != nil {
			t.Fatalf("proxy serve returned %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("proxy server did not stop")
	}
}
