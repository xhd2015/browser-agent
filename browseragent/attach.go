package browseragent

import (
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// Attach stage pipeline for Chrome cold-start diagnosis.
// Monotonic while attaching; reset toward page_open on disconnect.
const (
	AttachStageNoPage       = core.AttachStageNoPage
	AttachStagePageOpen     = core.AttachStagePageOpen
	AttachStageRegisterSent = core.AttachStageRegisterSent
	AttachStageSWAck        = core.AttachStageSWAck
	AttachStageWSConnecting = core.AttachStageWSConnecting
	AttachStageWSOpen       = core.AttachStageWSOpen
	AttachStageHello        = core.AttachStageHello
	AttachStageReady        = core.AttachStageReady
)

// Default adaptive wait for session new (when WaitExtensionTimeout is unset).
// Base/cap are 1m+10s so a cold MV3 SW can be woken by the extension's 1-minute
// chrome.alarms heal before soft timeout (tab events alone do not start the SW).
const (
	DefaultAttachWaitBase  = core.DefaultAttachWaitBase
	DefaultAttachWaitGrant = core.DefaultAttachWaitGrant
	DefaultAttachWaitCap   = core.DefaultAttachWaitCap
)

// attachState is ephemeral per-session cold-start progress (not persisted).
type attachState struct {
	Stage            string
	LastError        string
	RegisterAttempts int
	UpdatedAt        time.Time
}

// sessionAttach is the JSON shape exposed on GET /v1/session.
type sessionAttach = core.SessionAttach

// AttachEvent is POST /v1/ext/attach body (page / content script / tests).
type AttachEvent struct {
	SessionID        string `json:"session_id"`
	Stage            string `json:"stage"`
	LastError        string `json:"last_error"`
	RegisterAttempts int    `json:"register_attempts"`
}

func attachStageRank(stage string) int {
	return core.AttachStageRank(stage)
}

func normalizeAttachStage(stage string) string {
	return core.NormalizeAttachStage(stage)
}

// applyAttachEvent merges an attach event. Stage only moves forward (or stays).
// last_error is replaced when non-empty; cleared when stage reaches sw_ack+.
// register_attempts uses max(current, incoming) when incoming > 0.
func (s *session) applyAttachEvent(ev AttachEvent) {
	stage := normalizeAttachStage(ev.Stage)
	s.mu.Lock()
	if s.attach.Stage == "" {
		s.attach.Stage = AttachStageNoPage
	}
	changed := false
	if stage != "" {
		if attachStageRank(stage) >= attachStageRank(s.attach.Stage) {
			if stage != s.attach.Stage {
				changed = true
			}
			s.attach.Stage = stage
		}
	}
	if ev.RegisterAttempts > s.attach.RegisterAttempts {
		s.attach.RegisterAttempts = ev.RegisterAttempts
		changed = true
	}
	if err := strings.TrimSpace(ev.LastError); err != "" {
		if err != s.attach.LastError {
			changed = true
		}
		s.attach.LastError = err
	} else if attachStageRank(s.attach.Stage) >= attachStageRank(AttachStageSWAck) && s.attach.LastError != "" {
		s.attach.LastError = ""
		changed = true
	}
	var snap attachState
	if changed {
		s.attach.UpdatedAt = time.Now()
		snap = s.attach
	}
	s.mu.Unlock()
	if changed {
		fields := map[string]any{
			"stage":    snap.Stage,
			"attempts": snap.RegisterAttempts,
		}
		level := "info"
		if snap.LastError != "" {
			fields["last_error"] = snap.LastError
			level = "warn"
		}
		s.sessionLog(level, "attach", fields)
	}
}

// setAttachStageLocked promotes stage if higher. Caller holds s.mu.
// Returns true when the stage string changed.
func (s *session) setAttachStageLocked(stage string) bool {
	stage = normalizeAttachStage(stage)
	if stage == "" {
		return false
	}
	if s.attach.Stage == "" {
		s.attach.Stage = AttachStageNoPage
	}
	if attachStageRank(stage) < attachStageRank(s.attach.Stage) {
		return false
	}
	changed := s.attach.Stage != stage
	s.attach.Stage = stage
	if attachStageRank(stage) >= attachStageRank(AttachStageSWAck) {
		s.attach.LastError = ""
	}
	s.attach.UpdatedAt = time.Now()
	return changed
}

func (s *session) setAttachStage(stage string) {
	s.mu.Lock()
	changed := s.setAttachStageLocked(stage)
	snap := s.attach
	s.mu.Unlock()
	if changed {
		s.sessionLog("info", "attach", map[string]any{
			"stage":    snap.Stage,
			"attempts": snap.RegisterAttempts,
		})
	}
}

func (s *session) resetAttachOnDisconnect() {
	s.mu.Lock()
	// Keep page_open if we already saw a page; otherwise no_page.
	prev := s.attach.Stage
	attempts := s.attach.RegisterAttempts
	s.attach = attachState{
		RegisterAttempts: attempts,
		UpdatedAt:        time.Now(),
	}
	if attachStageRank(prev) >= attachStageRank(AttachStagePageOpen) ||
		(s.sessionPageCount != nil && *s.sessionPageCount > 0) {
		s.attach.Stage = AttachStagePageOpen
	} else {
		s.attach.Stage = AttachStageNoPage
	}
	snap := s.attach
	s.mu.Unlock()
	s.sessionLog("warn", "attach_reset", map[string]any{
		"stage":    snap.Stage,
		"attempts": snap.RegisterAttempts,
		"prev":     prev,
	})
}

func (s *session) snapshotAttach() *sessionAttach {
	if s.attach.Stage == "" && s.attach.RegisterAttempts == 0 && s.attach.LastError == "" && s.attach.UpdatedAt.IsZero() {
		return nil
	}
	out := &sessionAttach{
		Stage:            s.attach.Stage,
		LastError:        s.attach.LastError,
		RegisterAttempts: s.attach.RegisterAttempts,
		UpdatedAt:        s.attach.UpdatedAt,
	}
	if out.Stage == "" {
		out.Stage = AttachStageNoPage
	}
	return out
}

// attachDeadline computes adaptive wait.
func attachDeadline(explicitTimeout time.Duration) (base, grant, cap time.Duration) {
	return core.AttachDeadline(explicitTimeout)
}
