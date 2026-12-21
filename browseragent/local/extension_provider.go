package local

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// LocalExtensionProvider extracts extension assets and prepares canonical paths.
// All asset reads and file writes happen inside explicit method calls.
type LocalExtensionProvider struct {
	Env    core.Environment
	Assets AssetSource
	Home   string
}

func (p *LocalExtensionProvider) homeDir() (string, error) {
	if strings.TrimSpace(p.Home) != "" {
		return strings.TrimSpace(p.Home), nil
	}
	if p.Env != nil {
		return p.Env.HomeDir()
	}
	return os.UserHomeDir()
}

func manifestVersion(manifest []byte) string {
	var obj struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(manifest, &obj) == nil {
		return strings.TrimSpace(obj.Version)
	}
	return ""
}

// EnsureExtension ensures the canonical extension directory for browser.
func (p *LocalExtensionProvider) EnsureExtension(ctx context.Context, req core.ExtensionEnsureRequest) (string, error) {
	if err := core.ContextError(ctx); err != nil {
		return "", err
	}
	browser, err := core.NormalizeBrowser(req.Browser)
	if err != nil {
		return "", err
	}
	if p.Assets == nil {
		return "", fmt.Errorf("extension assets are not configured")
	}
	home := strings.TrimSpace(req.Home)
	if home == "" {
		home, err = p.homeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home: %w", err)
		}
	}
	if browser == "firefox" {
		path, ok, err := p.ensureFirefoxXPI(home)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", fmt.Errorf("firefox XPI asset is not available")
		}
		return path, nil
	}
	files, version, err := p.Assets.ChromeExtensionFiles()
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", fmt.Errorf("embedded chrome extension is empty")
	}
	manifest, hasManifest := files["manifest.json"]
	if !hasManifest {
		return "", fmt.Errorf("embedded chrome extension missing manifest.json")
	}
	if err := core.ValidateExtensionManifestJSON(manifest); err != nil {
		return "", err
	}
	version = strings.TrimSpace(version)
	if version == "" {
		version = manifestVersion(manifest)
	}
	if version == "" {
		return "", fmt.Errorf("embedded chrome extension missing version")
	}
	dest := filepath.Join(home, ".browser-agent", "managed-chrome", "extensions", "browser-agent", version)
	for rel, data := range files {
		rel = filepath.Clean(rel)
		if rel == "." || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
			return "", fmt.Errorf("invalid asset path %q", rel)
		}
		target := filepath.Join(dest, rel)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return "", err
		}
	}
	return dest, nil
}

func (p *LocalExtensionProvider) ensureFirefoxXPI(home string) (string, bool, error) {
	if p.Assets == nil {
		return "", false, nil
	}
	data, version, ok, err := p.Assets.FirefoxXPI()
	if err != nil {
		return "", false, err
	}
	if !ok || len(data) == 0 {
		return "", false, nil
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return "", false, fmt.Errorf("firefox XPI asset missing version")
	}
	destDir := filepath.Join(home, ".browser-agent", "extensions", "browser-agent-firefox", version)
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", false, err
	}
	dest := filepath.Join(destDir, "browser-agent.xpi")
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return "", false, err
	}
	return dest, true, nil
}

// FirefoxXPIPath extracts the signed XPI and returns its path (if available).
func (p *LocalExtensionProvider) FirefoxXPIPath(ctx context.Context, home string) (string, error) {
	if err := core.ContextError(ctx); err != nil {
		return "", err
	}
	home = strings.TrimSpace(home)
	if home == "" {
		var err error
		home, err = p.homeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home: %w", err)
		}
	}
	path, ok, err := p.ensureFirefoxXPI(home)
	if err != nil || !ok {
		return "", err
	}
	return path, nil
}
