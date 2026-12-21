package core

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxHARArtifacts     = 128
	maxHARArtifactBytes = 256 << 20
	maxHARTotalBytes    = 512 << 20
)

// HARArtifactDescriptor identifies one HAR artifact by tab and size.
type HARArtifactDescriptor struct {
	TabID int   `json:"tab_id"`
	Size  int64 `json:"size"`
}

// HARExportTab describes one exported tab.
type HARExportTab struct {
	TabID        int      `json:"tab_id"`
	Title        string   `json:"title"`
	URL          string   `json:"url"`
	State        string   `json:"state"`
	RequestCount int      `json:"request_count"`
	ErrorCount   int      `json:"error_count"`
	Errors       []string `json:"errors,omitempty"`
	File         string   `json:"file"`
}

// HAREndPayload is the har_end job result payload.
type HAREndPayload struct {
	CaptureID     string                  `json:"capture_id"`
	ArtifactToken string                  `json:"artifact_token"`
	StartedAt     string                  `json:"started_at"`
	EndedAt       string                  `json:"ended_at"`
	Partial       bool                    `json:"partial"`
	Warnings      []string                `json:"warnings"`
	Tabs          []HARExportTab          `json:"tabs"`
	Artifacts     []HARArtifactDescriptor `json:"artifacts"`
}

// HARArtifactFile carries one exported HAR artifact across the proxy wire.
type HARArtifactFile struct {
	Name string `json:"name"`
	Data []byte `json:"data"`
}

// HARManifest is the exported manifest.json shape.
type HARManifest struct {
	SchemaVersion int            `json:"schema_version"`
	SessionID     string         `json:"session_id"`
	CaptureID     string         `json:"capture_id"`
	Browser       string         `json:"browser"`
	StartedAt     string         `json:"started_at"`
	EndedAt       string         `json:"ended_at"`
	Partial       bool           `json:"partial"`
	Warnings      []string       `json:"warnings,omitempty"`
	TabCount      int            `json:"tab_count"`
	RequestCount  int            `json:"request_count"`
	ErrorCount    int            `json:"error_count"`
	Tabs          []HARExportTab `json:"tabs"`
}

// HARSlug produces a filesystem-safe slug matching the CLI behavior.
func HARSlug(value, fallback string, max int) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var ascii strings.Builder
	prevDash := false
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			ascii.WriteRune(r)
			prevDash = false
		} else if !prevDash {
			ascii.WriteByte('-')
			prevDash = true
		}
	}
	slug := strings.Trim(ascii.String(), "-")
	// Collapse repeated dashes (mirrors regexp replacement).
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	if slug == "" {
		slug = fallback
	}
	if max > 0 && len(slug) > max {
		slug = strings.TrimRight(slug[:max], "-")
	}
	if slug == "" {
		return fallback
	}
	return slug
}

// DefaultHAROutputDir returns /tmp/browser-agent-<session-slug>.
func DefaultHAROutputDir(sessionID string) string {
	return filepath.Join("/tmp", "browser-agent-"+HARSlug(sessionID, "session", 64))
}

// HARArtifactURL builds the artifact download URL for a capture tab.
func HARArtifactURL(base, sessionID, captureID, token string, tabID int) string {
	values := url.Values{}
	values.Set("session", sessionID)
	values.Set("capture", captureID)
	values.Set("token", token)
	values.Set("tab_id", fmt.Sprintf("%d", tabID))
	return strings.TrimRight(base, "/") + "/v1/har/artifact?" + values.Encode()
}

// ValidateHAREndArtifacts checks artifact metadata bounds and duplicates.
func ValidateHAREndArtifacts(payload HAREndPayload) error {
	if len(payload.Artifacts) > maxHARArtifacts {
		return fmt.Errorf("HAR capture exceeds %d artifacts", maxHARArtifacts)
	}
	var totalBytes int64
	seen := make(map[int]struct{}, len(payload.Artifacts))
	for _, artifact := range payload.Artifacts {
		if artifact.TabID <= 0 || artifact.Size <= 0 || artifact.Size > maxHARArtifactBytes {
			return fmt.Errorf("invalid HAR artifact metadata for tab %d", artifact.TabID)
		}
		if _, exists := seen[artifact.TabID]; exists {
			return fmt.Errorf("duplicate HAR artifact metadata for tab %d", artifact.TabID)
		}
		seen[artifact.TabID] = struct{}{}
		if artifact.Size > maxHARTotalBytes-totalBytes {
			return fmt.Errorf("HAR capture exceeds %d total bytes", maxHARTotalBytes)
		}
		totalBytes += artifact.Size
	}
	return nil
}

// PrepareHARExport validates payload, assigns tab file names and builds the
// manifest without touching the filesystem.
func PrepareHARExport(sessionID string, payload HAREndPayload) (HARManifest, HAREndPayload, error) {
	if err := ValidateHAREndArtifacts(payload); err != nil {
		return HARManifest{}, payload, err
	}
	if payload.CaptureID == "" || payload.ArtifactToken == "" {
		return HARManifest{}, payload, fmt.Errorf("end HAR capture returned incomplete artifact metadata")
	}
	if len(payload.Tabs) != len(payload.Artifacts) {
		return HARManifest{}, payload, fmt.Errorf("HAR tab/artifact count mismatch: %d tabs, %d artifacts", len(payload.Tabs), len(payload.Artifacts))
	}
	artifacts := make(map[int]HARArtifactDescriptor, len(payload.Artifacts))
	for _, artifact := range payload.Artifacts {
		artifacts[artifact.TabID] = artifact
	}
	sort.Slice(payload.Tabs, func(i, j int) bool { return payload.Tabs[i].TabID < payload.Tabs[j].TabID })
	for i := range payload.Tabs {
		tab := &payload.Tabs[i]
		if _, ok := artifacts[tab.TabID]; !ok {
			return HARManifest{}, payload, fmt.Errorf("missing HAR artifact for tab %d", tab.TabID)
		}
		tab.File = fmt.Sprintf("tab-%d-%s.har", tab.TabID, HARSlug(tab.Title, "untitled", 60))
	}
	manifest := HARManifest{
		SchemaVersion: 1,
		SessionID:     sessionID,
		CaptureID:     payload.CaptureID,
		Browser:       "chrome",
		StartedAt:     payload.StartedAt,
		EndedAt:       payload.EndedAt,
		Partial:       payload.Partial,
		Warnings:      payload.Warnings,
		TabCount:      len(payload.Tabs),
		Tabs:          payload.Tabs,
	}
	for _, tab := range manifest.Tabs {
		manifest.RequestCount += tab.RequestCount
		manifest.ErrorCount += tab.ErrorCount
		if tab.ErrorCount > 0 {
			manifest.Partial = true
		}
	}
	return manifest, payload, nil
}

// MarshalHARManifest serializes manifest.json with indentation and trailing newline.
func MarshalHARManifest(manifest HARManifest) ([]byte, error) {
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// HARResultTabCount reads tab_count from a result data map when present.
func HARResultTabCount(data map[string]any) int {
	if data == nil {
		return 0
	}
	switch v := data["tab_count"].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

// HARResultData builds the outward har_end result data map.
func HARResultData(captureID, outputDir string, manifest HARManifest) map[string]any {
	return map[string]any{
		"type":          JobTypeHAREnd,
		"capture_id":    captureID,
		"output_dir":    outputDir,
		"manifest_path": filepath.Join(outputDir, "manifest.json"),
		"partial":       manifest.Partial,
		"tab_count":     manifest.TabCount,
		"request_count": manifest.RequestCount,
		"error_count":   manifest.ErrorCount,
	}
}
