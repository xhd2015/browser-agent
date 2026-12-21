package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// FileHARStore implements core.HARStore with lazy staging and atomic publish.
type FileHARStore struct {
	Clock core.Clock
	now   func() time.Time

	mu     sync.Mutex
	stages map[string]string // cleaned outputDir -> staging dir
}

func (s *FileHARStore) currentTime() time.Time {
	if s.now != nil {
		return s.now()
	}
	if s.Clock != nil {
		return s.Clock.Now()
	}
	return time.Now()
}

func (s *FileHARStore) existingOwnedHAROutput(path, sessionID string) bool {
	raw, err := os.ReadFile(filepath.Join(path, "manifest.json"))
	if err != nil {
		return false
	}
	var owner struct {
		SchemaVersion int    `json:"schema_version"`
		SessionID     string `json:"session_id"`
	}
	return json.Unmarshal(raw, &owner) == nil && owner.SchemaVersion == 1 && owner.SessionID == sessionID
}

func (s *FileHARStore) prepareOutput(path, sessionID string) error {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("HAR output path exists and is not a directory: %s", path)
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return nil
	}
	if s.existingOwnedHAROutput(path, sessionID) {
		return nil
	}
	return fmt.Errorf("refusing to replace non-empty HAR output directory: %s", path)
}

func (s *FileHARStore) Preflight(ctx context.Context, outputDir, sessionID string, isDefault bool) error {
	if err := core.ContextError(ctx); err != nil {
		return err
	}
	_ = isDefault
	path := filepath.Clean(strings.TrimSpace(outputDir))
	if strings.TrimSpace(outputDir) == "" {
		return fmt.Errorf("HAR output dir is required")
	}
	if err := s.prepareOutput(path, sessionID); err != nil {
		return err
	}
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	probe, err := os.MkdirTemp(parent, ".browser-agent-har-preflight-")
	if err != nil {
		return err
	}
	return os.RemoveAll(probe)
}

func (s *FileHARStore) stageDir(outputDir string) (string, error) {
	key := filepath.Clean(outputDir)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stages == nil {
		s.stages = map[string]string{}
	}
	if dir := s.stages[key]; dir != "" {
		return dir, nil
	}
	parent := filepath.Dir(key)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(parent, ".browser-agent-har-staging-")
	if err != nil {
		return "", err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	s.stages[key] = dir
	return dir, nil
}

func (s *FileHARStore) WriteArtifact(ctx context.Context, outputDir string, tabID int, fileName string, data []byte) error {
	if err := core.ContextError(ctx); err != nil {
		return err
	}
	dir, err := s.stageDir(outputDir)
	if err != nil {
		return err
	}
	name := filepath.Base(strings.TrimSpace(fileName))
	if name == "" || name == "." || name == string(filepath.Separator) {
		return fmt.Errorf("invalid HAR artifact file name %q", fileName)
	}
	target := filepath.Join(dir, name)
	return os.WriteFile(target, data, 0o600)
}

func (s *FileHARStore) WriteManifest(ctx context.Context, outputDir string, manifest core.HARManifest) error {
	if err := core.ContextError(ctx); err != nil {
		return err
	}
	dir, err := s.stageDir(outputDir)
	if err != nil {
		return err
	}
	raw, err := core.MarshalHARManifest(manifest)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o600)
}

func (s *FileHARStore) Publish(ctx context.Context, outputDir, sessionID string, isDefault bool) error {
	if err := core.ContextError(ctx); err != nil {
		return err
	}
	_ = isDefault
	key := filepath.Clean(outputDir)
	s.mu.Lock()
	staging := s.stages[key]
	s.mu.Unlock()
	if staging == "" {
		return fmt.Errorf("no staged HAR output for %s", outputDir)
	}
	_, statErr := os.Stat(key)
	if errors.Is(statErr, os.ErrNotExist) {
		if err := os.Rename(staging, key); err != nil {
			return err
		}
		s.clearStage(key)
		return nil
	}
	if statErr != nil {
		return statErr
	}
	entries, err := os.ReadDir(key)
	if err != nil {
		return err
	}
	if len(entries) > 0 && !s.existingOwnedHAROutput(key, sessionID) {
		return fmt.Errorf("refusing to replace non-empty HAR output directory: %s", key)
	}
	backup := key + ".previous-" + fmt.Sprintf("%d", s.currentTime().UnixNano())
	if err := os.Rename(key, backup); err != nil {
		return err
	}
	if err := os.Rename(staging, key); err != nil {
		_ = os.Rename(backup, key)
		return err
	}
	s.clearStage(key)
	return os.RemoveAll(backup)
}

func (s *FileHARStore) clearStage(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.stages, key)
}
