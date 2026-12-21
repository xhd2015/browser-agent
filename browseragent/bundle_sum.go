package browseragent

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

// BundleSum is the identity pair stored in / parsed from bundle-sum.js.
type BundleSum = core.BundleSum

// Extension match statuses for GET /v1/session extension_match.
const (
	ExtensionMatchNotConnected    = core.ExtensionMatchNotConnected
	ExtensionMatchOK              = core.ExtensionMatchOK
	ExtensionMatchVersionMismatch = core.ExtensionMatchVersionMismatch
	ExtensionMatchMD5Mismatch     = core.ExtensionMatchMD5Mismatch
	ExtensionMatchMD5Unknown      = core.ExtensionMatchMD5Unknown
)

const bundleSumFileName = "bundle-sum.js"

// ParseBundleSumJS parses a SW-loadable bundle-sum.js without a JS engine.
func ParseBundleSumJS(data []byte) (BundleSum, error) {
	return core.ParseBundleSumJS(data)
}

// ReadBundleSumFromDir reads and parses dir/bundle-sum.js.
func ReadBundleSumFromDir(dir string) (BundleSum, error) {
	path := filepath.Join(dir, bundleSumFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return BundleSum{}, err
	}
	return ParseBundleSumJS(data)
}

// WriteBundleSumJS writes dir/bundle-sum.js with version + md5 assignments.
func WriteBundleSumJS(dir string, version, md5hex string) error {
	if strings.TrimSpace(dir) == "" {
		return fmt.Errorf("WriteBundleSumJS: dir is required")
	}
	version = strings.TrimSpace(version)
	md5hex = strings.ToLower(strings.TrimSpace(md5hex))
	if version == "" {
		return fmt.Errorf("WriteBundleSumJS: version is required")
	}
	if md5hex == "" {
		return fmt.Errorf("WriteBundleSumJS: md5 is required")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	js := FormatBundleSumJS(version, md5hex)
	return os.WriteFile(filepath.Join(dir, bundleSumFileName), []byte(js), 0o644)
}

// FormatBundleSumJS returns the generated JS body for bundle-sum.js.
func FormatBundleSumJS(version, md5hex string) string {
	return core.FormatBundleSumJS(version, md5hex)
}

// ComputeExtensionContentMD5 hashes extension dir contents with sorted relative
// paths. Basename bundle-sum.js is excluded so the sum file does not change the
// digest. The tracked embed placeholder.txt at the extension root is also
// excluded: it keeps git/embed dirs non-empty and is not extension content.
//
// Digest stream per file (slash-normalized relative path):
//
//	path + "\n" + file contents + "\n"
func ComputeExtensionContentMD5(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", fmt.Errorf("ComputeExtensionContentMD5: not a directory: %s", abs)
	}

	var paths []string
	err = filepath.Walk(abs, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if info.IsDir() {
			base := info.Name()
			if strings.HasPrefix(base, ".") && base != "." {
				return filepath.SkipDir
			}
			return nil
		}
		base := info.Name()
		if base == bundleSumFileName {
			return nil
		}
		if strings.HasPrefix(base, ".") {
			return nil
		}
		rel, err := filepath.Rel(abs, path)
		if err != nil {
			return err
		}
		// Normalize to slash paths for cross-platform stability.
		rel = filepath.ToSlash(rel)
		if rel == "placeholder.txt" {
			return nil
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.Strings(paths)

	h := md5.New()
	for _, rel := range paths {
		data, err := os.ReadFile(filepath.Join(abs, filepath.FromSlash(rel)))
		if err != nil {
			return "", err
		}
		_, _ = h.Write([]byte(rel))
		_, _ = h.Write([]byte("\n"))
		_, _ = h.Write(data)
		_, _ = h.Write([]byte("\n"))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// EnsureExtensionBundleSum (re)writes dir/bundle-sum.js from the content hash
// of the staged package (excluding the sum file). versionOverride (if non-empty)
// is preferred; otherwise manifest.json version is used.
func EnsureExtensionBundleSum(dir string, versionOverride string) (BundleSum, error) {
	version := strings.TrimSpace(versionOverride)
	if version == "" {
		version = readManifestVersion(dir)
	}
	if version == "" {
		version = "0.0.0"
	}
	md5hex, err := ComputeExtensionContentMD5(dir)
	if err != nil {
		return BundleSum{}, err
	}
	if err := WriteBundleSumJS(dir, version, md5hex); err != nil {
		return BundleSum{}, err
	}
	return BundleSum{Version: version, MD5: md5hex}, nil
}

func readManifestVersion(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return ""
	}
	var mani struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &mani); err != nil {
		return ""
	}
	return strings.TrimSpace(mani.Version)
}

// ComputeExtensionMatch compares loaded hello identity against the embedded package.
func ComputeExtensionMatch(connected bool, embedded, loaded BundleSum) string {
	return core.ComputeExtensionMatch(connected, embedded, loaded)
}

// FormatExtensionMismatchWarning builds a human-readable mismatch warning.
func FormatExtensionMismatchWarning(embedded, loaded BundleSum, installPath string) string {
	return core.FormatExtensionMismatchWarning(embedded, loaded, installPath)
}

// ColorOrangeIfTTY wraps s with 256-color orange SGR when isTTY; otherwise returns s unchanged.
func ColorOrangeIfTTY(s string, isTTY bool) string {
	return core.ColorOrangeIfTTY(s, isTTY)
}
