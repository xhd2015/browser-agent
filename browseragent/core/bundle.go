package core

import (
	"fmt"
	"regexp"
	"strings"
)

// BundleSum is the identity pair stored in / parsed from bundle-sum.js.
type BundleSum struct {
	Version string
	MD5     string
}

// Extension match statuses for GET /v1/session extension_match.
const (
	ExtensionMatchNotConnected    = "not_connected"
	ExtensionMatchOK              = "ok"
	ExtensionMatchVersionMismatch = "version_mismatch"
	ExtensionMatchMD5Mismatch     = "md5_mismatch"
	ExtensionMatchMD5Unknown      = "md5_unknown"
)

// ParseBundleSumJS parses a SW-loadable bundle-sum.js without a JS engine.
func ParseBundleSumJS(data []byte) (BundleSum, error) {
	if len(data) == 0 {
		return BundleSum{}, fmt.Errorf("bundle-sum.js: empty")
	}
	reVersion := regexp.MustCompile(`(?m)BROWSER_AGENT_BUNDLE_VERSION\s*=\s*["']([^"']*)["']`)
	reMD5 := regexp.MustCompile(`(?m)BROWSER_AGENT_BUNDLE_MD5\s*=\s*["']([^"']*)["']`)
	s := string(data)
	vm := reVersion.FindStringSubmatch(s)
	mm := reMD5.FindStringSubmatch(s)
	if vm == nil || mm == nil {
		return BundleSum{}, fmt.Errorf("bundle-sum.js: missing BROWSER_AGENT_BUNDLE_VERSION or BROWSER_AGENT_BUNDLE_MD5")
	}
	version := strings.TrimSpace(vm[1])
	md5hex := strings.ToLower(strings.TrimSpace(mm[1]))
	if version == "" {
		return BundleSum{}, fmt.Errorf("bundle-sum.js: empty version")
	}
	if md5hex == "" {
		return BundleSum{}, fmt.Errorf("bundle-sum.js: empty md5")
	}
	return BundleSum{Version: version, MD5: md5hex}, nil
}

// FormatBundleSumJS returns the generated JS body for bundle-sum.js.
func FormatBundleSumJS(version, md5hex string) string {
	return fmt.Sprintf(
		"// browser-agent bundle-sum — generated; do not edit\nvar BROWSER_AGENT_BUNDLE_VERSION = %q;\nvar BROWSER_AGENT_BUNDLE_MD5 = %q;\n",
		version, strings.ToLower(strings.TrimSpace(md5hex)),
	)
}

// ComputeExtensionMatch compares loaded hello identity against the embedded package.
// Priority: not_connected → version_mismatch → md5_unknown → md5_mismatch → ok.
func ComputeExtensionMatch(connected bool, embedded, loaded BundleSum) string {
	if !connected {
		return ExtensionMatchNotConnected
	}
	if strings.TrimSpace(loaded.Version) != strings.TrimSpace(embedded.Version) {
		return ExtensionMatchVersionMismatch
	}
	loadedMD5 := strings.ToLower(strings.TrimSpace(loaded.MD5))
	if loadedMD5 == "" {
		return ExtensionMatchMD5Unknown
	}
	if loadedMD5 != strings.ToLower(strings.TrimSpace(embedded.MD5)) {
		return ExtensionMatchMD5Mismatch
	}
	return ExtensionMatchOK
}

// FormatExtensionMismatchWarning builds a human-readable mismatch warning.
func FormatExtensionMismatchWarning(embedded, loaded BundleSum, installPath string) string {
	return fmt.Sprintf(
		"extension identity mismatch: embedded version=%s md5=%s; loaded version=%s md5=%s; match depends on install path %s",
		embedded.Version, embedded.MD5, loaded.Version, loaded.MD5, installPath,
	)
}

// ColorOrangeIfTTY wraps s with 256-color orange SGR when isTTY; otherwise returns s unchanged.
func ColorOrangeIfTTY(s string, isTTY bool) string {
	if !isTTY {
		return s
	}
	return "\x1b[38;5;208m" + s + "\x1b[0m"
}
