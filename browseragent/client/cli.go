package client

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

// HandleCLI handles client commands with a background context.
func HandleCLI(args []string, env map[string]string, stdout, stderr io.Writer) error {
	return HandleCLIWithContext(context.Background(), args, env, stdout, stderr, RunOptions{})
}

// HandleCLIWithContext handles session/extension/proxy-server client commands.
func HandleCLIWithContext(ctx context.Context, args []string, env map[string]string, stdout, stderr io.Writer, runOpts RunOptions) error {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	if len(args) == 0 {
		_, _ = io.WriteString(stdout, clientHelp)
		return fmt.Errorf("missing client command")
	}
	cmd := args[0]
	rest := args[1:]
	switch cmd {
	case "session":
		return handleSessionCLI(ctx, rest, env, stdout, stderr, runOpts)
	case "extension":
		return handleExtensionCLI(ctx, rest, env, stdout, stderr, runOpts)
	case "proxy-server":
		return handleProxyServerCLI(ctx, rest, env, stdout, stderr, runOpts)
	case "-h", "--help", "help":
		_, _ = io.WriteString(stdout, clientHelp)
		return nil
	default:
		return fmt.Errorf("unknown client command %q", cmd)
	}
}

type cliCtx struct {
	ctx     context.Context
	client  *Client
	mode    ModeResult
	envMap  map[string]string
	env     core.Environment
	runOpts RunOptions
	stdout  io.Writer
	stderr  io.Writer
}

func newCLIContext(args []string, env map[string]string, stdout, stderr io.Writer, runOpts RunOptions) (*cliCtx, error) {
	var modeRes ModeResult
	var err error
	if runOpts.Mode != nil {
		modeRes = *runOpts.Mode
	} else {
		modeRes, err = ResolveModeFromArgs(args, env, runOpts.Home)
		if err != nil {
			return nil, err
		}
	}
	for _, w := range modeRes.Warnings {
		writeWarning(stderr, w)
	}
	isProxy := modeRes.Mode.Kind == core.ProxyModeProxy
	if isProxy {
		for _, name := range []string{"--base-dir", "--host", "--server-port", "--addr", "--takeover-foreign-daemon"} {
			if flagPresent(args, name) {
				return nil, fmt.Errorf("Error: %s cannot be used with proxy mode", name)
			}
		}
		pc, err := proxyserver.NewClient(modeRes.Mode.ServerURL, runOpts.ProxyClientOptions...)
		if err != nil {
			return nil, err
		}
		return &cliCtx{
			ctx: context.Background(), client: &Client{Mode: modeRes, backend: pc, proxy: pc, isProxy: true},
			mode: modeRes, envMap: env, env: envAdapter(env, runOpts), runOpts: runOpts, stdout: stdout, stderr: stderr,
		}, nil
	}
	localOpts := runOpts.LocalOptions
	if localOpts.Env == nil {
		localOpts.Env = envAdapter(env, runOpts)
	}
	if localOpts.Home == "" {
		localOpts.Home = strings.TrimSpace(runOpts.Home)
	}
	if localOpts.AssetSource == nil {
		localOpts.AssetSource = runOpts.AssetSource
	}
	l := local.New(localOpts)
	svc := core.NewService(l.Deps())
	return &cliCtx{
		ctx: context.Background(), client: &Client{Mode: modeRes, backend: svc, local: svc},
		mode: modeRes, envMap: env, env: localOpts.Env, runOpts: runOpts, stdout: stdout, stderr: stderr,
	}, nil
}

func envAdapter(env map[string]string, runOpts RunOptions) core.Environment {
	if env != nil {
		return &mapEnvironment{vals: env, home: runOpts.Home}
	}
	return &local.OSEnvironment{}
}

func (c *cliCtx) withContext(ctx context.Context) *cliCtx {
	cp := *c
	cp.ctx = ctx
	return &cp
}

func writeWarning(w io.Writer, msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	if !strings.HasPrefix(strings.ToLower(msg), "warning:") {
		msg = "warning: " + msg
	}
	_, _ = fmt.Fprintln(w, msg)
}

func (c *cliCtx) baseDir(args []string) (string, error) {
	if v, ok := flagStringSet(args, "--base-dir"); ok {
		if c.client.IsProxy() {
			return "", fmt.Errorf("Error: --base-dir cannot be used with proxy mode")
		}
		return strings.TrimSpace(v), nil
	}
	if c.client.IsProxy() {
		return "", nil
	}
	home, err := c.env.HomeDir()
	if err != nil {
		return "", err
	}
	return core.DefaultCLIBaseDir(home), nil
}

func (c *cliCtx) controlFields(args []string) (addr, host string, port int, err error) {
	if c.client.IsProxy() {
		return "", "", 0, nil
	}
	if v := flagString(args, "--addr"); strings.TrimSpace(v) != "" {
		return core.NormalizeAddr(v), "", 0, nil
	}
	if h := flagString(args, "--host"); strings.TrimSpace(h) != "" {
		host = strings.TrimSpace(h)
	}
	if p, ok, perr := argInt(args, "--server-port"); perr != nil {
		return "", "", 0, perr
	} else if ok {
		port = p
	}
	return "", host, port, nil
}

func (c *cliCtx) sessionID(args []string) (string, error) {
	val, set := flagStringSet(args, "--session-id")
	var envVal string
	var envSet bool
	if c.envMap != nil {
		envVal, envSet = c.envMap["BROWSER_AGENT_SESSION_ID"]
	} else {
		envVal, envSet = os.LookupEnv("BROWSER_AGENT_SESSION_ID")
	}
	return core.ResolveSessionID(val, set, envVal, envSet)
}

func (c *cliCtx) serverTimeout(args []string, defaultMS int64) int64 {
	return core.ParseTimeoutMS(flagString(args, "--timeout"), defaultMS)
}

func handleProxyServerCLI(ctx context.Context, args []string, env map[string]string, stdout, stderr io.Writer, runOpts RunOptions) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = io.WriteString(stdout, proxyServerHelp)
		if len(args) == 0 {
			return fmt.Errorf("proxy-server requires a subcommand: serve")
		}
		return nil
	}
	if args[0] != "serve" {
		return fmt.Errorf("unknown proxy-server subcommand %q; try serve", args[0])
	}
	rest := args[1:]
	if hasHelpFlag(rest) {
		_, _ = io.WriteString(stdout, proxyServerHelp)
		return nil
	}
	if flagPresent(rest, "--proxy-server") || flagBool(rest, "--no-proxy-server") {
		return fmt.Errorf("Error: proxy flags cannot be used with proxy-server serve")
	}
	if extra := positionalArgs(rest); len(extra) > 0 {
		return fmt.Errorf("proxy-server serve: unexpected argument %q", extra[0])
	}
	addr := flagString(rest, "--addr")
	if strings.TrimSpace(addr) == "" {
		addr = "127.0.0.1:43762"
	}
	baseDir := flagString(rest, "--base-dir")
	localOpts := runOpts.LocalOptions
	if localOpts.AssetSource == nil {
		localOpts.AssetSource = runOpts.AssetSource
	}
	if localOpts.Env == nil {
		localOpts.Env = envAdapter(env, runOpts)
	}
	if localOpts.Home == "" {
		localOpts.Home = runOpts.Home
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return ServeProxyServer(ctx, ProxyServerOptions{
		Addr:         addr,
		BaseDir:      baseDir,
		Home:         runOpts.Home,
		LocalOptions: localOpts,
	})
}

func handleExtensionCLI(ctx context.Context, args []string, env map[string]string, stdout, stderr io.Writer, runOpts RunOptions) error {
	if len(args) == 0 {
		_, _ = io.WriteString(stdout, clientHelp)
		return fmt.Errorf("extension requires a subcommand: log")
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = io.WriteString(stdout, clientHelp)
		return nil
	}
	if args[0] != "log" {
		return fmt.Errorf("unknown extension subcommand %q; try log", args[0])
	}
	rest := args[1:]
	if hasHelpFlag(rest) {
		_, _ = io.WriteString(stdout, clientHelp)
		return nil
	}
	cc, err := newCLIContext(args, env, stdout, stderr, runOpts)
	if err != nil {
		return err
	}
	cc = cc.withContext(ctx)
	baseDir, err := cc.baseDir(rest)
	if err != nil {
		return err
	}
	browser := flagString(rest, "--browser")
	if browser == "" {
		browser = "chrome"
	}
	tail, _, err := argInt(rest, "--tail")
	if err != nil {
		return err
	}
	req := core.ExtensionLogRequest{BaseDir: baseDir, Browser: browser, Tail: tail}
	res, err := cc.client.ExtensionLogs(cc.ctx, req)
	if err != nil {
		return err
	}
	path := res.Path
	if path == "" {
		path = core.ExtensionLogPath(baseDir, browser)
	}
	_, _ = fmt.Fprintf(stdout, "  path  %s\n", path)
	if len(res.Lines) == 0 {
		_, _ = fmt.Fprintln(stdout, "(empty)")
		return nil
	}
	_, _ = fmt.Fprintln(stdout)
	asJSON := flagBool(rest, "--json")
	for _, ln := range res.Lines {
		if asJSON {
			_, _ = fmt.Fprintln(stdout, ln)
		} else {
			_, _ = fmt.Fprintln(stdout, core.FormatSessionLogPretty(ln))
		}
	}
	return nil
}

func nowTime() time.Time { return time.Now() }
