package local

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// FileConfigStore reads ~/.browser-agent/proxy-server.json and {baseDir}/server.json.
// All file reads happen inside methods, never in a constructor.
type FileConfigStore struct {
	Env                core.Environment
	Home               string
	readFile           func(path string) ([]byte, error)
	configPathOverride string
}

func (s *FileConfigStore) readFileBytes(path string) ([]byte, error) {
	if s.readFile != nil {
		return s.readFile(path)
	}
	return os.ReadFile(path)
}

func (s *FileConfigStore) resolveHome() (string, error) {
	if strings.TrimSpace(s.Home) != "" {
		return strings.TrimSpace(s.Home), nil
	}
	if s.Env == nil {
		return os.UserHomeDir()
	}
	return s.Env.HomeDir()
}

func (s *FileConfigStore) proxyConfigPath() (string, error) {
	if strings.TrimSpace(s.configPathOverride) != "" {
		return s.configPathOverride, nil
	}
	home, err := s.resolveHome()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".browser-agent", "proxy-server.json"), nil
}

// ReadProxyServerConfig reads proxy-server.json. Missing file returns ok=false.
func (s *FileConfigStore) ReadProxyServerConfig() (core.ProxyConfig, bool, error) {
	path, err := s.proxyConfigPath()
	if err != nil {
		return core.ProxyConfig{}, false, fmt.Errorf("resolve proxy config path: %w", err)
	}
	raw, err := s.readFileBytes(path)
	if err != nil {
		if os.IsNotExist(err) {
			return core.ProxyConfig{}, false, nil
		}
		return core.ProxyConfig{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg core.ProxyConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return core.ProxyConfig{}, false, fmt.Errorf("read %s: invalid json: %w", path, err)
	}
	return cfg, true, nil
}

// ReadDaemonMeta reads {baseDir}/server.json. Missing file returns ok=false.
func (s *FileConfigStore) ReadDaemonMeta(baseDir string) (core.DaemonMeta, bool, error) {
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		return core.DaemonMeta{}, false, fmt.Errorf("daemon meta: baseDir is required")
	}
	path := filepath.Join(baseDir, "server.json")
	raw, err := s.readFileBytes(path)
	if err != nil {
		if os.IsNotExist(err) {
			return core.DaemonMeta{}, false, nil
		}
		return core.DaemonMeta{}, false, fmt.Errorf("read daemon meta: %w", err)
	}
	var meta core.DaemonMeta
	if err := json.Unmarshal(raw, &meta); err != nil {
		return core.DaemonMeta{}, false, fmt.Errorf("parse daemon meta: %w", err)
	}
	return meta, true, nil
}
