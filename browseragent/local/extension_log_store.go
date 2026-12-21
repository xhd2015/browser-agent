package local

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// FileExtensionLogStore implements core.ExtensionLogStore on disk.
type FileExtensionLogStore struct {
	Clock core.Clock
	now   func() time.Time
}

func (s *FileExtensionLogStore) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	if s.Clock != nil {
		return s.Clock.Now()
	}
	return time.Now()
}

func (s *FileExtensionLogStore) Append(ctx context.Context, baseDir string, ev core.ExtensionLogEvent) error {
	if err := core.ContextError(ctx); err != nil {
		return err
	}
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		return fmt.Errorf("extension log: empty baseDir")
	}
	msg := strings.TrimSpace(ev.Msg)
	if msg == "" {
		return fmt.Errorf("extension log: empty msg")
	}
	browser := core.NormalizeExtensionLogBrowser(ev.Browser)
	level := strings.TrimSpace(ev.Level)
	if level == "" {
		level = "info"
	}
	ts := strings.TrimSpace(ev.TS)
	if ts == "" {
		ts = s.currentTime().Format(time.RFC3339Nano)
	}
	source := strings.TrimSpace(ev.Source)
	if source == "" {
		source = "extension"
	}
	rec := map[string]any{
		"ts":      ts,
		"level":   level,
		"msg":     msg,
		"browser": browser,
		"source":  source,
	}
	if sid := strings.TrimSpace(ev.SessionID); sid != "" {
		rec["session_id"] = sid
	}
	if ev.Detail != nil {
		rec["detail"] = ev.Detail
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("extension log: marshal: %w", err)
	}
	path := core.ExtensionLogPath(baseDir, browser)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(line, '\n'))
	return err
}

func (s *FileExtensionLogStore) ReadLines(ctx context.Context, baseDir, browser string, tail int) ([]string, error) {
	if err := core.ContextError(ctx); err != nil {
		return nil, err
	}
	path := core.ExtensionLogPath(baseDir, browser)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	raw := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	lines := make([]string, 0, len(raw))
	for _, ln := range raw {
		if strings.TrimSpace(ln) == "" {
			continue
		}
		lines = append(lines, ln)
	}
	if tail > 0 && len(lines) > tail {
		lines = lines[len(lines)-tail:]
	}
	return lines, nil
}
