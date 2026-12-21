package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Service orchestrates operations using only Deps interfaces.
type Service struct {
	deps Deps
}

// NewService stores dependencies; it performs no side effects.
func NewService(deps Deps) *Service {
	return &Service{deps: deps}
}

// ResolveProxyMode exposes proxy mode resolution through the service.
func (s *Service) ResolveProxyMode(in ResolveProxyModeInput) (ProxyModeResult, error) {
	return ResolveProxyMode(in, s.deps.Env, s.deps.Config)
}

func (s *Service) resolveControlBase(ctx context.Context, baseDir, addr, host string, port int) (string, error) {
	if strings.TrimSpace(addr) != "" {
		return NormalizeAddr(addr), nil
	}
	if strings.TrimSpace(host) != "" || port != 0 {
		return "http://" + ComposeControlAddr(host, port), nil
	}
	if s.deps.Config != nil && strings.TrimSpace(baseDir) != "" {
		meta, ok, err := s.deps.Config.ReadDaemonMeta(baseDir)
		if err != nil {
			return "", err
		}
		if ok && (meta.PID <= 0 || s.deps.Supervisor == nil || s.deps.Supervisor.IsAlive(meta.PID)) {
			baseURL := DaemonMetaBaseURL(meta)
			if baseURL != "" {
				if s.deps.Control == nil {
					return baseURL, nil
				}
				healthy, herr := s.deps.Control.Health(ctx, baseURL)
				if herr == nil && healthy {
					return baseURL, nil
				}
			}
		}
	}
	return NormalizeAddr(""), nil
}

func (s *Service) submitJob(ctx context.Context, baseURL string, req JobRequest) (JobResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return JobResult{}, invalidArg("session id required")
	}
	if !IsKnownJobType(req.Type) {
		return JobResult{}, invalidArg("unknown job type %q", req.Type)
	}
	if req.TimeoutMS <= 0 {
		req.TimeoutMS = DefaultJobTimeoutMS(req.Type)
	}
	req.BaseURL = strings.TrimSuffix(baseURL, "/")
	result, err := s.deps.Control.SubmitJob(ctx, req.BaseURL, req)
	if err != nil {
		return JobResult{}, err
	}
	if !result.OK {
		msg := strings.TrimSpace(result.Error)
		if msg == "" {
			msg = req.Type + " job failed"
		}
		return result, NewOpError(ErrorKindFailed, "job_failed", req.Type+" job failed: "+msg)
	}
	return result, nil
}

// SessionNew ensures daemon, creates a session, prepares extension, optionally
// opens a browser and waits for the extension to attach.
func (s *Service) SessionNew(ctx context.Context, req SessionNewRequest) (SessionNewResult, error) {
	if err := ContextError(ctx); err != nil {
		return SessionNewResult{}, err
	}
	if strings.TrimSpace(req.BaseDir) == "" {
		return SessionNewResult{}, invalidArg("BaseDir is required")
	}
	browser, err := NormalizeBrowser(req.Browser)
	if err != nil {
		return SessionNewResult{}, err
	}
	if req.AdhocBrowserProfile && browser != "chrome" {
		return SessionNewResult{}, invalidArg("--adhoc-browser-profile requires chrome (got %s)", browser)
	}
	if s.deps.Supervisor == nil {
		return SessionNewResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "daemon supervisor is not configured")
	}
	if s.deps.Control == nil {
		return SessionNewResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	if s.deps.Extensions == nil {
		return SessionNewResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "extension provider is not configured")
	}
	if s.deps.Browser == nil || s.deps.Clock == nil {
		return SessionNewResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "browser launcher or clock is not configured")
	}

	meta, err := s.deps.Supervisor.Ensure(ctx, EnsureDaemonRequest{
		BaseDir:               req.BaseDir,
		Addr:                  req.Addr,
		Timeout:               5 * time.Second,
		TakeoverForeignDaemon: req.TakeoverForeignDaemon,
	})
	if err != nil {
		return SessionNewResult{}, err
	}
	baseURL := DaemonMetaBaseURL(meta)
	if baseURL == "" {
		return SessionNewResult{}, fmt.Errorf("daemon meta missing base URL")
	}

	extPath, err := s.deps.Extensions.EnsureExtension(ctx, ExtensionEnsureRequest{Browser: browser, Home: req.Home})
	if err != nil {
		return SessionNewResult{}, err
	}

	created, err := s.deps.Control.CreateSession(ctx, baseURL, CreateSessionRequest{
		SessionID: strings.TrimSpace(req.SessionID),
		Browser:   browser,
	})
	if err != nil {
		return SessionNewResult{}, err
	}

	res := SessionNewResult{
		SessionID:            created.SessionID,
		SessionURL:           created.SessionURL,
		BaseURL:              baseURL,
		Browser:              browser,
		ExtensionInstallPath: extPath,
	}

	if !req.NoOpenChrome {
		openReq := BrowserOpenRequest{
			SessionURL:           created.SessionURL,
			Browser:              browser,
			ExtensionInstallPath: extPath,
			AdhocBrowserProfile:  req.AdhocBrowserProfile,
		}
		var openErr error
		if browser == "firefox" {
			openErr = s.deps.Browser.OpenFirefox(ctx, openReq)
		} else {
			openErr = s.deps.Browser.OpenChrome(ctx, openReq)
		}
		level := "info"
		fields := map[string]any{"url": created.SessionURL}
		if openErr != nil {
			level = "warn"
			fields["error"] = openErr.Error()
			msg := fmt.Sprintf("browser-agent: warning: open %s: %v", browser, openErr)
			res.Warnings = append(res.Warnings, msg)
			res.StderrLines = append(res.StderrLines, msg)
		}
		if s.deps.SessionLogs != nil {
			msg := browser + "_open"
			_ = s.deps.SessionLogs.Append(ctx, req.BaseDir, created.SessionID, level, msg, fields)
		}
	}

	res.Output = FormatSessionNewOutput(res)

	if !req.NoOpenChrome && !req.NoWait {
		attached, waitWarnings, waitStderr, waitErr := s.waitForExtension(ctx, req, res, extPath, browser)
		res.Warnings = append(res.Warnings, waitWarnings...)
		res.StderrLines = append(res.StderrLines, waitStderr...)
		if waitErr != nil {
			return res, waitErr
		}
		res.Attached = attached
		res.Output = FormatSessionNewOutput(res)
	}
	return res, nil
}

func (s *Service) waitForExtension(ctx context.Context, req SessionNewRequest, res SessionNewResult, extPath, browser string) (bool, []string, []string, error) {
	explicit := time.Duration(req.WaitExtensionTimeoutMilliseconds) * time.Millisecond
	base, grant, cap := AttachDeadline(explicit)
	pollInterval := 500 * time.Millisecond
	started := s.deps.Clock.Now()
	deadline := started.Add(base)
	lastRank := -1
	wakeupOpened := false
	var warnings []string
	var stderrLines []string
	baseLabel := base.Truncate(time.Second)
	if baseLabel < time.Second {
		baseLabel = base
	}
	capLabel := cap.Truncate(time.Second)
	if capLabel < time.Second {
		capLabel = cap
	}
	stderrLines = append(stderrLines, fmt.Sprintf("Waiting for extension (adaptive, base %s, cap %s)…", baseLabel, capLabel))

	if s.deps.SessionLogs != nil {
		_ = s.deps.SessionLogs.Append(ctx, req.BaseDir, res.SessionID, "info", "wait_start", map[string]any{
			"base_ms": base.Milliseconds(),
			"cap_ms":  cap.Milliseconds(),
		})
	}

	for {
		if err := ContextError(ctx); err != nil {
			return false, warnings, stderrLines, err
		}
		snap, err := s.deps.Control.GetSession(ctx, res.BaseURL, res.SessionID)
		if err != nil {
			return false, warnings, stderrLines, fmt.Errorf("daemon unreachable during extension wait: %w", err)
		}
		stage := ""
		attempts := 0
		lastErr := ""
		if snap.Attach != nil {
			stage = snap.Attach.Stage
			attempts = snap.Attach.RegisterAttempts
			lastErr = snap.Attach.LastError
		}
		if snap.Extension.Connected {
			if snap.Extension.SupportsBrowserAgent {
				if s.deps.SessionLogs != nil {
					_ = s.deps.SessionLogs.Append(ctx, req.BaseDir, res.SessionID, "info", "wait_connected", map[string]any{
						"elapsed_ms": s.deps.Clock.Since(started).Milliseconds(),
						"stage":      stage,
					})
				}
				stderrLines = append(stderrLines, "Extension connected ✓")
				return true, warnings, stderrLines, nil
			}
			return false, warnings, stderrLines, NewOpError(ErrorKindFailed, "unsupported_extension", "Error: extension does not support browser-agent. Please install the bundled extension.")
		}

		elapsedNow := s.deps.Clock.Since(started)
		if !req.NoWakeupWorkaround && ShouldOpenSWWakeup(elapsedNow, stage, attempts, wakeupOpened) {
			wakeupOpened = true
			stderrLines = append(stderrLines, "  … waking extension service worker (background wakeup tab)")
			werr := s.deps.Browser.OpenWakeupTab(ctx, BrowserOpenRequest{
				SessionURL:           res.SessionURL,
				Browser:              browser,
				ExtensionInstallPath: extPath,
			})
			fields := map[string]any{"stage": stage, "attempts": attempts, "elapsed_ms": elapsedNow.Milliseconds()}
			if werr != nil {
				fields["error"] = werr.Error()
				msg := fmt.Sprintf("warning: extension wakeup open failed: %v", werr)
				warnings = append(warnings, msg)
				stderrLines = append(stderrLines, msg)
			}
			if s.deps.SessionLogs != nil {
				level := "info"
				if werr != nil {
					level = "warn"
				}
				_ = s.deps.SessionLogs.Append(ctx, req.BaseDir, res.SessionID, level, "sw_wakeup_open", fields)
			}
		}

		rank := AttachStageRank(stage)
		if rank > lastRank {
			lastRank = rank
			extended := s.deps.Clock.Now().Add(grant)
			hardCap := started.Add(cap)
			if extended.After(hardCap) {
				extended = hardCap
			}
			if extended.After(deadline) {
				deadline = extended
			}
		}

		now := s.deps.Clock.Now()
		if now.After(deadline) {
			elapsed := now.Sub(started).Truncate(time.Second)
			if elapsed < time.Second {
				elapsed = now.Sub(started)
			}
			var timeoutLines []string
			if stage != "" && stage != AttachStageNoPage {
				timeoutLines = append(timeoutLines, fmt.Sprintf("warning: extension attach stalled at stage=%s after %s", stage, elapsed))
				if lastErr != "" {
					timeoutLines = append(timeoutLines, "  last_error: "+lastErr)
				}
				if attempts > 0 {
					timeoutLines = append(timeoutLines, fmt.Sprintf("  register_attempts: %d", attempts))
				}
			}
			timeoutLines = append(timeoutLines, fmt.Sprintf("warning: extension did not connect within %s", elapsed))
			help := FormatExtensionTimeoutHelp(browser, extPath, res.SessionID, lastErr)
			timeoutLines = append(timeoutLines, strings.TrimRight(help, "\n"))
			warnings = append(warnings, timeoutLines...)
			stderrLines = append(stderrLines, timeoutLines...)
			if s.deps.SessionLogs != nil {
				fields := map[string]any{
					"elapsed_ms": elapsed.Milliseconds(),
					"stage":      stage,
					"attempts":   attempts,
				}
				if lastErr != "" {
					fields["last_error"] = lastErr
				}
				_ = s.deps.SessionLogs.Append(ctx, req.BaseDir, res.SessionID, "warn", "wait_timeout", fields)
			}
			return false, warnings, stderrLines, nil
		}

		select {
		case <-ctx.Done():
			return false, warnings, stderrLines, ContextError(ctx)
		case <-s.deps.Clock.After(pollInterval):
		}
	}
}

// SessionInfo fetches the session snapshot and optionally browser info.
func (s *Service) SessionInfo(ctx context.Context, req SessionInfoRequest) (SessionInfoResult, error) {
	if s.deps.Control == nil {
		return SessionInfoResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	if err := ValidateSessionID(req.SessionID); err != nil {
		return SessionInfoResult{}, err
	}
	base, err := s.resolveControlBase(ctx, req.BaseDir, req.Addr, req.Host, req.Port)
	if err != nil {
		return SessionInfoResult{}, err
	}
	snap, err := s.deps.Control.GetSession(ctx, base, req.SessionID)
	if err != nil {
		return SessionInfoResult{}, err
	}
	result := SessionInfoResult{Snapshot: snap}
	if req.FetchBrowser && snap.Extension.Connected {
		timeout := req.BrowserTimeoutMillis
		if timeout <= 0 {
			timeout = 15000
		}
		job, jerr := s.submitJob(ctx, base, JobRequest{
			SessionID: req.SessionID,
			Type:      JobTypeInfo,
			Params:    map[string]any{},
			TimeoutMS: timeout,
		})
		if jerr != nil {
			result.Browser = nil
			if result.Snapshot.Hint == "" {
				result.Snapshot.Hint = jerr.Error()
			}
		} else {
			browser := map[string]any{}
			if job.Data != nil {
				for k, v := range job.Data {
					browser[k] = v
				}
			}
			result.Browser = browser
		}
	}
	return result, nil
}

// SessionList lists sessions from the selected control plane.
func (s *Service) SessionList(ctx context.Context, req SessionListRequest) (SessionListResult, error) {
	if s.deps.Control == nil {
		return SessionListResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	base, err := s.resolveControlBase(ctx, req.BaseDir, req.Addr, req.Host, req.Port)
	if err != nil {
		return SessionListResult{}, err
	}
	sessions, err := s.deps.Control.ListSessions(ctx, base)
	if err != nil {
		return SessionListResult{}, err
	}
	return SessionListResult{Sessions: sessions}, nil
}

// SessionDelete deletes a session via the control plane.
func (s *Service) SessionDelete(ctx context.Context, req SessionDeleteRequest) (SessionDeleteResult, error) {
	if s.deps.Control == nil {
		return SessionDeleteResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	if err := ValidateSessionID(req.SessionID); err != nil {
		return SessionDeleteResult{}, err
	}
	base, err := s.resolveControlBase(ctx, req.BaseDir, req.Addr, req.Host, req.Port)
	if err != nil {
		return SessionDeleteResult{}, err
	}
	outcome, err := s.deps.Control.DeleteSession(ctx, base, req.SessionID)
	if err != nil {
		return SessionDeleteResult{}, err
	}
	return ApplyDeleteOutcome(req.SessionID, outcome)
}

// SessionLogs reads per-session log lines through the log store.
func (s *Service) SessionLogs(ctx context.Context, req SessionLogRequest) (SessionLogResult, error) {
	if s.deps.SessionLogs == nil {
		return SessionLogResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "session log store is not configured")
	}
	if err := ValidateSessionID(req.SessionID); err != nil {
		return SessionLogResult{}, err
	}
	exists, err := s.deps.SessionLogs.DirExists(ctx, req.BaseDir, req.SessionID)
	if err != nil {
		return SessionLogResult{}, err
	}
	if !exists {
		return SessionLogResult{}, NewOpError(ErrorKindNotFound, "session_not_found", "session not found: "+req.SessionID)
	}
	lines, err := s.deps.SessionLogs.ReadLines(ctx, req.BaseDir, req.SessionID, req.Tail)
	if err != nil {
		return SessionLogResult{}, err
	}
	return SessionLogResult{Path: SessionLogPath(req.BaseDir, req.SessionID), Lines: lines}, nil
}

// ExtensionLogs reads extension log lines through the log store.
func (s *Service) ExtensionLogs(ctx context.Context, req ExtensionLogRequest) (ExtensionLogResult, error) {
	if s.deps.ExtLogs == nil {
		return ExtensionLogResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "extension log store is not configured")
	}
	browser := NormalizeExtensionLogBrowser(req.Browser)
	lines, err := s.deps.ExtLogs.ReadLines(ctx, req.BaseDir, browser, req.Tail)
	if err != nil {
		return ExtensionLogResult{}, err
	}
	return ExtensionLogResult{Path: ExtensionLogPath(req.BaseDir, browser), Lines: lines}, nil
}

// RunJob validates and submits a generic job.
func (s *Service) RunJob(ctx context.Context, req JobRequest) (JobResult, error) {
	if s.deps.Control == nil {
		return JobResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	if req.Params == nil {
		req.Params = map[string]any{}
	}
	return s.submitJob(ctx, req.BaseURL, req)
}

// Eval submits an eval job.
func (s *Service) Eval(ctx context.Context, req EvalRequest) (JobResult, error) {
	if err := ValidateEvalRequest(req); err != nil {
		return JobResult{}, err
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return JobResult{}, err
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeEval)
	}
	return s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeEval, map[string]any{
		"expression": req.Expression,
		"expr":       req.Expression,
	}, timeout, req.TabID, req.TabIndex))
}

// Run submits a run job with script content already read by the caller.
func (s *Service) Run(ctx context.Context, req RunRequest) (JobResult, error) {
	if err := ValidateRunRequest(req); err != nil {
		return JobResult{}, err
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return JobResult{}, err
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeRun)
	}
	return s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeRun, map[string]any{
		"source":     req.Script,
		"expression": req.Script,
		"path":       req.Path,
	}, timeout, req.TabID, req.TabIndex))
}

// Logs submits a console logs job.
func (s *Service) Logs(ctx context.Context, req LogsRequest) (JobResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return JobResult{}, invalidArg("session id required")
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return JobResult{}, err
	}
	params := map[string]any{}
	if req.Limit > 0 {
		params["limit"] = req.Limit
	}
	if strings.TrimSpace(req.Level) != "" {
		params["level"] = req.Level
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeLogs)
	}
	return s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeLogs, params, timeout, req.TabID, req.TabIndex))
}

// Screenshot submits a screenshot job and extracts base64 data.
func (s *Service) Screenshot(ctx context.Context, req ScreenshotRequest) (ScreenshotResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return ScreenshotResult{}, invalidArg("session id required")
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return ScreenshotResult{}, err
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeScreenshot)
	}
	res, err := s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeScreenshot, nil, timeout, req.TabID, req.TabIndex))
	if err != nil {
		return ScreenshotResult{Result: res}, err
	}
	return ScreenshotResult{Result: res, Base64: ExtractScreenshotBase64(res.Data)}, nil
}

// CDP submits a raw CDP job.
func (s *Service) CDP(ctx context.Context, req CDPRequest) (JobResult, error) {
	if err := ValidateCDPRequest(req); err != nil {
		return JobResult{}, err
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return JobResult{}, err
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeCDP)
	}
	params := map[string]any{"method": req.Method}
	if req.Params != nil {
		params["params"] = req.Params
	}
	return s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeCDP, params, timeout, req.TabID, req.TabIndex))
}

// CreateTab submits a create_tab job and extracts tab_id.
func (s *Service) CreateTab(ctx context.Context, req CreateTabRequest) (CreateTabResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return CreateTabResult{}, invalidArg("session id required")
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return CreateTabResult{}, err
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeCreateTab)
	}
	params := map[string]any{}
	if strings.TrimSpace(req.URL) != "" {
		params["url"] = req.URL
	}
	res, err := s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeCreateTab, params, timeout, 0, 0))
	if err != nil {
		return CreateTabResult{Result: res}, err
	}
	tabID, _ := ExtractCreateTabID(res)
	return CreateTabResult{Result: res, TabID: tabID}, nil
}

func (s *Service) requireChromeHARSession(ctx context.Context, base, sessionID string) error {
	if s.deps.Control == nil {
		return NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	snap, err := s.deps.Control.GetSession(ctx, base, sessionID)
	if err != nil {
		return err
	}
	if IsFirefoxSnapshot(snap) {
		return NewOpError(ErrorKindInvalidArgument, "har_chrome_only",
			fmt.Sprintf("HAR capture is currently supported only for Chrome; session %s uses Firefox", sessionID))
	}
	if snap.Extension.Connected {
		hasHAR := false
		for _, feature := range snap.Extension.Features {
			if feature == "har-capture" {
				hasHAR = true
				break
			}
		}
		if !hasHAR {
			return NewOpError(ErrorKindInvalidArgument, "har_feature_missing",
				"connected Chrome extension does not support HAR capture; reinstall or reload the current Browser Agent extension")
		}
	}
	return nil
}

// HARStart starts a HAR capture job.
func (s *Service) HARStart(ctx context.Context, req HARStartRequest) (HARStartResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return HARStartResult{}, invalidArg("session id required")
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return HARStartResult{}, err
	}
	if err := s.requireChromeHARSession(ctx, base, req.SessionID); err != nil {
		return HARStartResult{}, err
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeHARStart)
	}
	res, err := s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeHARStart, map[string]any{}, timeout, 0, 0))
	return HARStartResult{Result: res}, err
}

// HAREnd ends a HAR capture job, downloads artifacts through the control plane
// and publishes them through HARStore.
func (s *Service) HAREnd(ctx context.Context, req HAREndRequest) (HAREndResult, error) {
	if strings.TrimSpace(req.SessionID) == "" {
		return HAREndResult{}, invalidArg("session id required")
	}
	if s.deps.Control == nil {
		return HAREndResult{}, NewOpError(ErrorKindUnavailable, "missing_dep", "control plane is not configured")
	}
	base, err := s.resolveControlBase(ctx, "", req.Addr, req.Host, req.Port)
	if err != nil {
		return HAREndResult{}, err
	}
	if err := s.requireChromeHARSession(ctx, base, req.SessionID); err != nil {
		return HAREndResult{}, err
	}
	outputDir := strings.TrimSpace(req.OutputDir)
	isDefault := outputDir == ""
	if isDefault {
		outputDir = DefaultHAROutputDir(req.SessionID)
	}
	if s.deps.HAR != nil {
		if err := s.deps.HAR.Preflight(ctx, outputDir, req.SessionID, isDefault); err != nil {
			return HAREndResult{}, fmt.Errorf("prepare HAR output: %w", err)
		}
	}
	timeout := req.TimeoutMS
	if timeout <= 0 {
		timeout = DefaultJobTimeoutMS(JobTypeHAREnd)
	}
	job, err := s.submitJob(ctx, base, BuildJobRequest(req.SessionID, base, JobTypeHAREnd, map[string]any{}, timeout, 0, 0))
	if err != nil {
		return HAREndResult{}, fmt.Errorf("end HAR capture: %w", err)
	}
	raw, err := json.Marshal(job.Data)
	if err != nil {
		return HAREndResult{}, err
	}
	var payload HAREndPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return HAREndResult{}, fmt.Errorf("end HAR capture returned invalid artifact metadata: %w", err)
	}
	manifest, payload, err := PrepareHARExport(req.SessionID, payload)
	if err != nil {
		return HAREndResult{}, err
	}
	var files []HARArtifactFile
	if s.deps.HAR != nil {
		artifacts := make(map[int]HARArtifactDescriptor, len(payload.Artifacts))
		for _, a := range payload.Artifacts {
			artifacts[a.TabID] = a
		}
		for _, tab := range manifest.Tabs {
			artifact := artifacts[tab.TabID]
			artifactURL := HARArtifactURL(base, req.SessionID, payload.CaptureID, payload.ArtifactToken, artifact.TabID)
			data, ferr := s.deps.Control.FetchArtifact(ctx, artifactURL)
			if ferr != nil {
				return HAREndResult{}, fmt.Errorf("download HAR for tab %d failed: %w", tab.TabID, ferr)
			}
			if err := s.deps.HAR.WriteArtifact(ctx, outputDir, tab.TabID, tab.File, data); err != nil {
				return HAREndResult{}, err
			}
			files = append(files, HARArtifactFile{Name: tab.File, Data: append([]byte(nil), data...)})
		}
		if err := s.deps.HAR.WriteManifest(ctx, outputDir, manifest); err != nil {
			return HAREndResult{}, err
		}
		if err := s.deps.HAR.Publish(ctx, outputDir, req.SessionID, isDefault); err != nil {
			return HAREndResult{}, err
		}
		if err := s.deps.Control.DeleteHARCapture(ctx, base, req.SessionID, payload.CaptureID, payload.ArtifactToken); err != nil {
			return HAREndResult{}, fmt.Errorf("HAR export published but daemon cleanup failed: %w", err)
		}
	}
	job.Data = HARResultData(payload.CaptureID, outputDir, manifest)
	return HAREndResult{
		Result:       job,
		OutputDir:    outputDir,
		Manifest:     manifest,
		ManifestPath: outputDir + "/manifest.json",
		Artifacts:    files,
	}, nil
}
