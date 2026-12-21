package browseragent

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// embeddedExtensionAssetSource exposes the go:embed trees as an in-memory
// local.AssetSource without touching the filesystem. File extraction remains
// in browseragent/local.
type embeddedExtensionAssetSource struct{}

func (embeddedExtensionAssetSource) ChromeExtensionFiles() (map[string][]byte, string, error) {
	files := map[string][]byte{}
	manifest, err := embeddedExtension.ReadFile(embeddedExtensionRoot + "/manifest.json")
	if err != nil {
		return nil, "", fmt.Errorf("read embedded manifest.json: %w", err)
	}
	var mani struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(manifest, &mani); err != nil {
		return nil, "", fmt.Errorf("parse embedded manifest.json: %w", err)
	}
	version := strings.TrimSpace(mani.Version)
	if version == "" {
		return nil, "", fmt.Errorf("embedded manifest.json has empty version")
	}
	err = fs.WalkDir(embeddedExtension, embeddedExtensionRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(embeddedExtensionRoot, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		data, err := embeddedExtension.ReadFile(p)
		if err != nil {
			return err
		}
		files[rel] = data
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	for rel, data := range files {
		if rel == "manifest.json" {
			continue
		}
		if strings.HasPrefix(path.Base(rel), ".") {
			delete(files, rel)
			continue
		}
		if rel == "bundle-sum.js" || rel == "placeholder.txt" {
			if rel == "placeholder.txt" {
				delete(files, rel)
			}
			continue
		}
		_ = data
	}
	if _, ok := files["bundle-sum.js"]; !ok {
		// Compute content hash matching root ensure logic (exclude hidden files,
		// bundle-sum.js and root placeholder.txt).
		var rels []string
		for rel := range files {
			if rel == "bundle-sum.js" || strings.HasPrefix(path.Base(rel), ".") || rel == "placeholder.txt" {
				continue
			}
			rels = append(rels, rel)
		}
		sort.Strings(rels)
		h := md5.New()
		for _, rel := range rels {
			_, _ = h.Write([]byte(rel))
			_, _ = h.Write([]byte("\n"))
			_, _ = h.Write(files[rel])
			_, _ = h.Write([]byte("\n"))
		}
		files["bundle-sum.js"] = []byte(core.FormatBundleSumJS(version, hex.EncodeToString(h.Sum(nil))))
	}
	return files, version, nil
}

func (embeddedExtensionAssetSource) FirefoxXPI() ([]byte, string, bool, error) {
	data, err := embeddedFirefoxXPI.ReadFile(embeddedFirefoxXPIRoot + "/browser-agent.xpi")
	if err != nil || len(data) < 4 || data[0] != 'P' || data[1] != 'K' {
		return nil, "", false, nil
	}
	version := EmbeddedFirefoxXPIVersion()
	if version == "" {
		if raw, err := embeddedFirefoxExtension.ReadFile(embeddedFirefoxExtensionRoot + "/manifest.json"); err == nil {
			var mani struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(raw, &mani) == nil {
				version = strings.TrimSpace(mani.Version)
			}
		}
	}
	return data, version, true, nil
}
