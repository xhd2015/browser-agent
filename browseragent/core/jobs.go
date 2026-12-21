package core

import "time"

// Job is a unit of work for the extension agent.
type Job struct {
	ID        string         `json:"id"`
	SessionID string         `json:"session_id,omitempty"`
	Type      string         `json:"type"`
	WindowID  int64          `json:"window_id,omitempty"`
	TabID     int64          `json:"tab_id,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	TimeoutMS int64          `json:"timeout_ms,omitempty"`
	Status    string         `json:"status"`
	Result    *JobResult     `json:"result,omitempty"`
	CreatedAt time.Time      `json:"created_at,omitempty"`
}

// JobResult is the outcome of a job.
type JobResult struct {
	JobID      string         `json:"job_id"`
	OK         bool           `json:"ok"`
	Error      string         `json:"error,omitempty"`
	Data       map[string]any `json:"data,omitempty"`
	DurationMS int64          `json:"duration_ms,omitempty"`
}

// JobRequest is a transport-neutral job submission.
type JobRequest struct {
	BaseURL   string         `json:"-"`
	SessionID string         `json:"session_id"`
	Type      string         `json:"type"`
	TabID     int64          `json:"tab_id,omitempty"`
	TabIndex  int            `json:"tab_index,omitempty"`
	Template  string         `json:"template,omitempty"`
	WindowID  int64          `json:"window_id,omitempty"`
	Params    map[string]any `json:"params,omitempty"`
	TimeoutMS int64          `json:"timeout_ms,omitempty"`
}

// IsTerminalJobStatus reports whether st is a terminal job status.
func IsTerminalJobStatus(st string) bool {
	switch st {
	case JobStatusDone, JobStatusFailed, JobStatusExpired:
		return true
	default:
		return false
	}
}

// ResultOf derives a JobResult from a Job (pure).
func ResultOf(j *Job) JobResult {
	if j == nil {
		return JobResult{}
	}
	if j.Result != nil {
		return *j.Result
	}
	switch j.Status {
	case JobStatusExpired:
		return JobResult{JobID: j.ID, OK: false, Error: "timeout"}
	case JobStatusFailed:
		return JobResult{JobID: j.ID, OK: false, Error: "failed"}
	case JobStatusDone:
		return JobResult{JobID: j.ID, OK: true}
	default:
		return JobResult{JobID: j.ID, OK: false}
	}
}

// CopyJobResult returns a deep-enough copy of a JobResult map. Non-map values
// are shallow-copied; callers should treat nested maps as immutable.
func CopyJobResult(r JobResult) JobResult {
	out := r
	if r.Data != nil {
		out.Data = make(map[string]any, len(r.Data))
		for k, v := range r.Data {
			out.Data[k] = v
		}
	}
	return out
}
