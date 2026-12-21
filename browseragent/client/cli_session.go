package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
)

func handleSessionCLI(ctx context.Context, args []string, env map[string]string, stdout, stderr io.Writer, runOpts RunOptions) error {
	if len(args) == 0 {
		_, _ = io.WriteString(stdout, clientHelp)
		return fmt.Errorf("session requires a subcommand")
	}
	if args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		_, _ = io.WriteString(stdout, clientHelp)
		return nil
	}
	sub := args[0]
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
	switch sub {
	case "new":
		return handleSessionNew(cc, rest)
	case "info":
		return handleSessionInfo(cc, rest)
	case "list":
		return handleSessionList(cc, rest)
	case "delete":
		return handleSessionDelete(cc, rest)
	case "eval":
		return handleSessionEval(cc, rest)
	case "run":
		return handleSessionRun(cc, rest)
	case "logs":
		return handleSessionLogs(cc, rest)
	case "screenshot":
		return handleSessionScreenshot(cc, rest)
	case "cdp":
		return handleSessionCDP(cc, rest)
	case "create-tab", "create_tab":
		return handleSessionCreateTab(cc, rest)
	case "log":
		return handleSessionLog(cc, rest)
	case "har":
		return handleSessionHAR(cc, rest)
	default:
		return fmt.Errorf("unknown session subcommand %q", sub)
	}
}

func isDaemonDownErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "connection refused") ||
		strings.Contains(msg, "dial tcp") ||
		strings.Contains(msg, "no such host") ||
		strings.Contains(msg, "connect: network is unreachable")
}

func writeJSONLine(w io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(raw))
	return err
}

func (c *cliCtx) tabTarget(args []string) (int64, int, error) {
	idStr, idSet := flagStringSet(args, "--tab-id")
	idx, idxSet, err := argInt(args, "--tab-index")
	if err != nil {
		return 0, 0, err
	}
	if idSet && idxSet {
		return 0, 0, fmt.Errorf("cannot use both --tab-id and --tab-index")
	}
	if idxSet {
		if idx < 1 {
			return 0, 0, fmt.Errorf("invalid --tab-index %d (must be 1-based positive integer)", idx)
		}
		_, _ = fmt.Fprintln(c.stderr, "warning: --tab-index is unstable; prefer --tab-id for job targeting")
		return 0, idx, nil
	}
	if idSet {
		id, err := strconv.ParseInt(strings.TrimSpace(idStr), 10, 64)
		if err != nil || id <= 0 {
			return 0, 0, fmt.Errorf("invalid --tab-id %q", idStr)
		}
		return id, 0, nil
	}
	return 0, 0, nil
}

func handleSessionNew(c *cliCtx, args []string) error {
	baseDir, err := c.baseDir(args)
	if err != nil {
		return err
	}
	addr := ""
	if !c.client.IsProxy() {
		if v := flagString(args, "--addr"); strings.TrimSpace(v) != "" {
			addr = strings.TrimSpace(v)
			addr = strings.TrimPrefix(strings.TrimPrefix(addr, "https://"), "http://")
		} else {
			h := flagString(args, "--host")
			p, _, perr := argInt(args, "--server-port")
			if perr != nil {
				return perr
			}
			if strings.TrimSpace(h) != "" || p > 0 {
				addr = core.ComposeControlAddr(h, p)
			}
		}
	}
	req := core.SessionNewRequest{
		BaseDir:               baseDir,
		Addr:                  addr,
		SessionID:             flagString(args, "--session-id"),
		Browser:               flagString(args, "--browser"),
		NoOpenChrome:          flagBool(args, "--no-open-chrome"),
		NoWait:                flagBool(args, "--no-wait"),
		NoWakeupWorkaround:    flagBool(args, "--no-wakeup-workaround"),
		AdhocBrowserProfile:   flagBool(args, "--adhoc-browser-profile"),
		TakeoverForeignDaemon: flagBool(args, "--takeover-foreign-daemon"),
		Home:                  c.runOpts.Home,
	}
	res, err := c.client.SessionNew(c.ctx, req)
	if err != nil {
		return err
	}
	if res.Output != "" {
		_, _ = io.WriteString(c.stdout, res.Output)
		if !strings.HasSuffix(res.Output, "\n") {
			_, _ = io.WriteString(c.stdout, "\n")
		}
	}
	if len(res.StderrLines) > 0 {
		for _, ln := range res.StderrLines {
			if strings.TrimSpace(ln) == "" {
				continue
			}
			_, _ = fmt.Fprintln(c.stderr, strings.TrimRight(ln, "\n"))
		}
	} else {
		for _, w := range res.Warnings {
			writeWarning(c.stderr, w)
		}
	}
	return nil
}

func handleSessionInfo(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	baseDir, err := c.baseDir(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	req := core.SessionInfoRequest{
		BaseDir: baseDir, Addr: addr, Host: host, Port: port,
		SessionID: sessionID, JSON: flagBool(args, "--json"),
		FetchBrowser: true, BrowserTimeoutMillis: 15000,
	}
	res, err := c.client.SessionInfo(c.ctx, req)
	if err != nil {
		return err
	}
	if req.JSON {
		raw, err := json.Marshal(res.Snapshot)
		if err != nil {
			return err
		}
		var obj map[string]any
		if err := json.Unmarshal(raw, &obj); err != nil {
			return err
		}
		if res.Browser != nil {
			obj["browser"] = res.Browser
			core.MergeSessionInfoEnrichment(obj, res.Browser)
			delete(obj, "browser_error")
		} else {
			obj["browser"] = nil
			obj["browser_error"] = "extension not connected"
		}
		out, err := json.MarshalIndent(obj, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(c.stdout, string(out))
		return err
	}
	text := core.FormatSessionInfo(res.Snapshot, res.Browser, core.FormatSessionInfoOptions{
		Color: core.Color{},
		Now:   nowTime(),
	})
	_, err = io.WriteString(c.stdout, text)
	return err
}

func handleSessionList(c *cliCtx, args []string) error {
	baseDir, err := c.baseDir(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	res, err := c.client.SessionList(c.ctx, core.SessionListRequest{BaseDir: baseDir, Addr: addr, Host: host, Port: port})
	if err != nil {
		if !c.client.IsProxy() && isDaemonDownErr(err) {
			writeWarning(c.stderr, fmt.Sprintf("daemon not running in %s", baseDir))
			if flagBool(args, "--json") {
				_, _ = fmt.Fprintln(c.stdout, "[]")
				return nil
			}
			_, _ = io.WriteString(c.stdout, core.FormatSessionList(nil, core.FormatSessionListOptions{Color: core.Color{}, Now: nowTime()}))
			return nil
		}
		return err
	}
	if flagBool(args, "--json") {
		raw, err := json.MarshalIndent(res.Sessions, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(c.stdout, string(raw))
		return err
	}
	text := core.FormatSessionList(res.Sessions, core.FormatSessionListOptions{Color: core.Color{}, Now: nowTime()})
	_, err = io.WriteString(c.stdout, text)
	return err
}

func handleSessionDelete(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	baseDir, err := c.baseDir(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	_, err = c.client.SessionDelete(c.ctx, core.SessionDeleteRequest{BaseDir: baseDir, Addr: addr, Host: host, Port: port, SessionID: sessionID})
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(c.stdout, "deleted session %s\n", sessionID)
	return err
}

func handleSessionEval(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	expr := takePositional(args, 0)
	if strings.TrimSpace(expr) == "" {
		return fmt.Errorf("eval requires an expression argument")
	}
	tabID, tabIndex, err := c.tabTarget(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	res, err := c.client.Eval(c.ctx, core.EvalRequest{
		SessionID: sessionID, Addr: addr, Host: host, Port: port,
		Expression: expr, TabID: tabID, TabIndex: tabIndex,
		TimeoutMS: c.serverTimeout(args, 60000),
	})
	if err != nil {
		return err
	}
	return writeJSONLine(c.stdout, res)
}

func handleSessionRun(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	path := takePositional(args, 0)
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("run requires a .js file path argument")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		abs, aerr := filepath.Abs(path)
		if aerr == nil {
			data, err = os.ReadFile(abs)
			if err == nil {
				path = abs
			}
		}
		if err != nil {
			return fmt.Errorf("run: read %s: %w", path, err)
		}
	}
	tabID, tabIndex, err := c.tabTarget(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	res, err := c.client.Run(c.ctx, core.RunRequest{
		SessionID: sessionID, Addr: addr, Host: host, Port: port,
		Script: string(data), Path: path, TabID: tabID, TabIndex: tabIndex,
		TimeoutMS: c.serverTimeout(args, 60000),
	})
	if err != nil {
		return err
	}
	return writeJSONLine(c.stdout, res)
}

func handleSessionLogs(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	tabID, tabIndex, err := c.tabTarget(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	limit, _, err := argInt(args, "--limit")
	if err != nil {
		return err
	}
	level := flagString(args, "--level")
	res, err := c.client.Logs(c.ctx, core.LogsRequest{
		SessionID: sessionID, Addr: addr, Host: host, Port: port,
		TabID: tabID, TabIndex: tabIndex, Limit: limit, Level: level,
		TimeoutMS: c.serverTimeout(args, 30000),
	})
	if err != nil {
		return err
	}
	return writeJSONLine(c.stdout, res)
}

func handleSessionScreenshot(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	tabID, tabIndex, err := c.tabTarget(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	res, err := c.client.Screenshot(c.ctx, core.ScreenshotRequest{
		SessionID: sessionID, Addr: addr, Host: host, Port: port,
		TabID: tabID, TabIndex: tabIndex,
		TimeoutMS: c.serverTimeout(args, 30000),
	})
	if err != nil {
		return err
	}
	outPath := flagString(args, "-o")
	if outPath == "" {
		outPath = flagString(args, "--output")
	}
	if outPath != "" && res.Base64 != "" {
		b64 := res.Base64
		if i := strings.Index(b64, ","); i >= 0 && strings.Contains(b64[:i], "base64") {
			b64 = b64[i+1:]
		}
		raw, derr := base64.StdEncoding.DecodeString(b64)
		if derr != nil {
			raw, derr = base64.RawStdEncoding.DecodeString(b64)
		}
		if derr != nil {
			return fmt.Errorf("screenshot: decode base64 for -o: %w", derr)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil && filepath.Dir(outPath) != "." {
			return err
		}
		if err := os.WriteFile(outPath, raw, 0o644); err != nil {
			return err
		}
	}
	return writeJSONLine(c.stdout, res.Result)
}

func handleSessionCDP(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	method := takePositional(args, 0)
	if strings.TrimSpace(method) == "" {
		return fmt.Errorf("cdp requires a Method argument (e.g. Page.navigate)")
	}
	var params map[string]any
	if raw := takePositional(args, 1); strings.TrimSpace(raw) != "" {
		if err := json.Unmarshal([]byte(raw), &params); err != nil {
			return fmt.Errorf("cdp: invalid json params: %w", err)
		}
	}
	tabID, tabIndex, err := c.tabTarget(args)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	res, err := c.client.CDP(c.ctx, core.CDPRequest{
		SessionID: sessionID, Addr: addr, Host: host, Port: port,
		Method: method, Params: params, TabID: tabID, TabIndex: tabIndex,
		TimeoutMS: c.serverTimeout(args, 60000),
	})
	if err != nil {
		return err
	}
	return writeJSONLine(c.stdout, res)
}

func handleSessionCreateTab(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	url := flagString(args, "--url")
	if strings.TrimSpace(url) == "" {
		url = takePositional(args, 0)
	}
	addr, host, port, err := c.controlFields(args)
	if err != nil {
		return err
	}
	res, err := c.client.CreateTab(c.ctx, core.CreateTabRequest{
		SessionID: sessionID, Addr: addr, Host: host, Port: port, URL: strings.TrimSpace(url),
		TimeoutMS: c.serverTimeout(args, 30000),
	})
	if err != nil {
		return err
	}
	return writeJSONLine(c.stdout, res.Result)
}

func handleSessionLog(c *cliCtx, args []string) error {
	sessionID, err := c.sessionID(args)
	if err != nil {
		return err
	}
	baseDir, err := c.baseDir(args)
	if err != nil {
		return err
	}
	tail, _, err := argInt(args, "--tail")
	if err != nil {
		return err
	}
	res, err := c.client.SessionLogs(c.ctx, core.SessionLogRequest{BaseDir: baseDir, SessionID: sessionID, Tail: tail})
	if err != nil {
		return err
	}
	path := res.Path
	if path == "" {
		path = core.SessionLogPath(baseDir, sessionID)
	}
	_, _ = fmt.Fprintf(c.stdout, "  path  %s\n", path)
	if len(res.Lines) == 0 {
		_, _ = fmt.Fprintln(c.stdout, "(empty)")
		return nil
	}
	_, _ = fmt.Fprintln(c.stdout)
	asJSON := flagBool(args, "--json")
	for _, ln := range res.Lines {
		if asJSON {
			_, _ = fmt.Fprintln(c.stdout, ln)
		} else {
			_, _ = fmt.Fprintln(c.stdout, core.FormatSessionLogPretty(ln))
		}
	}
	return nil
}

func resolveHARSession(c *cliCtx, args []string) (string, error) {
	pos := strings.TrimSpace(takePositional(args, 0))
	flagVal, flagSet := flagStringSet(args, "--session-id")
	envVal, envSet := "", false
	if c.envMap != nil {
		envVal, envSet = c.envMap["BROWSER_AGENT_SESSION_ID"]
	} else {
		envVal, envSet = os.LookupEnv("BROWSER_AGENT_SESSION_ID")
	}
	if pos != "" {
		if flagSet && strings.TrimSpace(flagVal) != pos {
			return "", fmt.Errorf("session id was provided both positionally and with --session-id")
		}
		if !flagSet && envSet && strings.TrimSpace(envVal) != "" && strings.TrimSpace(envVal) != pos {
			return "", fmt.Errorf("session id was provided both positionally and through BROWSER_AGENT_SESSION_ID")
		}
		if err := core.ValidateSessionID(pos); err != nil {
			return "", err
		}
		return pos, nil
	}
	return core.ResolveSessionID(flagVal, flagSet, envVal, envSet)
}

func handleSessionHAR(c *cliCtx, args []string) error {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		_, _ = io.WriteString(c.stdout, clientHelp)
		return nil
	}
	sub := args[0]
	rest := args[1:]
	if hasHelpFlag(rest) {
		_, _ = io.WriteString(c.stdout, clientHelp)
		return nil
	}
	sessionID, err := resolveHARSession(c, rest)
	if err != nil {
		return err
	}
	addr, host, port, err := c.controlFields(rest)
	if err != nil {
		return err
	}
	switch sub {
	case "start":
		res, err := c.client.HARStart(c.ctx, core.HARStartRequest{
			SessionID: sessionID, Addr: addr, Host: host, Port: port,
			TimeoutMS: c.serverTimeout(rest, 60000),
		})
		if err != nil {
			return err
		}
		return writeJSONLine(c.stdout, res.Result)
	case "end":
		outputDir := flagString(rest, "--output-dir")
		if outputDir == "" {
			outputDir = flagString(rest, "-o")
		}
		isDefault := strings.TrimSpace(outputDir) == ""
		if isDefault {
			outputDir = core.DefaultHAROutputDir(sessionID)
		}
		req := core.HAREndRequest{
			SessionID: sessionID, Addr: addr, Host: host, Port: port,
			OutputDir: outputDir, TimeoutMS: c.serverTimeout(rest, 60000),
		}
		if c.client.IsProxy() {
			req.OutputDir = ""
		}
		res, err := c.client.HAREnd(c.ctx, req)
		if err != nil {
			return err
		}
		if c.client.IsProxy() && len(res.Artifacts) > 0 {
			store := &local.FileHARStore{Clock: &local.SystemClock{}}
			if err := store.Preflight(c.ctx, outputDir, sessionID, isDefault); err != nil {
				return fmt.Errorf("prepare HAR output: %w", err)
			}
			for _, art := range res.Artifacts {
				if err := store.WriteArtifact(c.ctx, outputDir, 0, art.Name, art.Data); err != nil {
					return err
				}
			}
			if err := store.WriteManifest(c.ctx, outputDir, res.Manifest); err != nil {
				return err
			}
			if err := store.Publish(c.ctx, outputDir, sessionID, isDefault); err != nil {
				return err
			}
			if res.Result.Data == nil {
				res.Result.Data = map[string]any{}
			}
			res.Result.Data["output_dir"] = outputDir
			res.Result.Data["manifest_path"] = filepath.Join(outputDir, "manifest.json")
		}
		return writeJSONLine(c.stdout, res.Result)
	default:
		return fmt.Errorf("unknown session har subcommand %q; try start or end", sub)
	}
}
