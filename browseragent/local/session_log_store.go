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

// FileSessionLogStore implements core.SessionLogStore on disk.
type FileSessionLogStore struct {
	Clock core.Clock
	now   func() time.Time
}

func (s *FileSessionLogStore) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	if s.Clock != nil {
		return s.Clock.Now()
	}
	return time.Now()
}

func (s *FileSessionLogStore) Append(ctx context.Context, baseDir, sessionID, level, msg string, fields map[string]any) error {
	if err := core.ContextError(ctx); err != nil {
		return err
	}
	baseDir = strings.TrimSpace(baseDir)
	sessionID = strings.TrimSpace(sessionID)
	if baseDir == "" || sessionID == "" {
		return nil
	}
	level = strings.TrimSpace(level)
	if level == "" {
		level = "info"
	}
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return fmt.Errorf("session log: empty msg")
	}
	rec := map[string]any{
		"ts":    s.currentTime().Format(time.RFC3339Nano),
		"level": level,
		"msg":   msg,
	}
	for k, v := range fields {
		k = strings.TrimSpace(k)
		if k == "" || k == "ts" || k == "level" || k == "msg" {
			continue
		}
		rec[k] = v
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return fmt.Errorf("session log: marshal: %w", err)
	}
	path := core.SessionLogPath(baseDir, sessionID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("session log: mkdir: %w", err)
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("session log: open: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("session log: write: %w", err)
	}
	return nil
}

func (s *FileSessionLogStore) ReadLines(ctx context.Context, baseDir, sessionID string, tail int) ([]string, error) {
	if err := core.ContextError(ctx); err != nil {
		return nil, err
	}
	path := core.SessionLogPath(baseDir, sessionID)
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

func (s *FileSessionLogStore) DirExists(ctx context.Context, baseDir, sessionID string) (bool, error) {
	if err := core.ContextError(ctx); err != nil {
		return false, err
	}
	info, err := os.Stat(core.SessionDirPath(baseDir, sessionID))
	if err != nil {
		return false, nil
	}
	return info.IsDir(), nil
}
