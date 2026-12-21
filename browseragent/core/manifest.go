package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

var requiredExtensionPermissions = []string{
	"debugger",
	"tabs",
	"alarms",
	"storage",
}

// ValidateExtensionManifestJSON checks manifest JSON bytes against the
// production permission contract.
func ValidateExtensionManifestJSON(data []byte) error {
	if len(strings.TrimSpace(string(data))) == 0 {
		return fmt.Errorf("extension manifest: empty JSON")
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Errorf("extension manifest: invalid JSON: %w", err)
	}

	perms := stringSliceField(m, "permissions")
	permSet := make(map[string]struct{}, len(perms))
	for _, p := range perms {
		permSet[p] = struct{}{}
	}
	var missing []string
	for _, need := range requiredExtensionPermissions {
		if _, ok := permSet[need]; !ok {
			missing = append(missing, need)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("extension manifest: missing required permission %q (need debugger, tabs, alarms, storage; missing: %s)",
			missing[0], strings.Join(missing, ", "))
	}

	hosts := stringSliceField(m, "host_permissions")
	allHostLike := append([]string{}, hosts...)
	for _, p := range perms {
		if LooksLikeHostPattern(p) {
			allHostLike = append(allHostLike, p)
		}
	}

	if !HasControlHost43761(allHostLike) {
		return fmt.Errorf("extension manifest: missing host permission for control plane port 43761 (need http://127.0.0.1:43761/* and/or http://localhost:43761/*)")
	}
	if !HasBroadHostAccess(allHostLike) {
		return fmt.Errorf("extension manifest: missing broad host access (need <all_urls> or equivalent such as *://*/*)")
	}
	return nil
}

func stringSliceField(m map[string]any, key string) []string {
	if m == nil {
		return nil
	}
	raw, ok := m[key]
	if !ok || raw == nil {
		return nil
	}
	switch t := raw.(type) {
	case []any:
		out := make([]string, 0, len(t))
		for _, v := range t {
			if s, ok := v.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case []string:
		return append([]string(nil), t...)
	default:
		return nil
	}
}

// LooksLikeHostPattern reports whether s looks like an extension host pattern.
func LooksLikeHostPattern(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if s == "<all_urls>" {
		return true
	}
	return strings.Contains(s, "://") || strings.HasPrefix(s, "*")
}

// HasControlHost43761 reports whether a host pattern covers the control port.
func HasControlHost43761(hosts []string) bool {
	for _, h := range hosts {
		hl := strings.ToLower(strings.TrimSpace(h))
		if !strings.Contains(hl, "43761") {
			continue
		}
		if strings.Contains(hl, "127.0.0.1") || strings.Contains(hl, "localhost") {
			return true
		}
	}
	return false
}

// HasBroadHostAccess reports whether host patterns grant broad page access.
func HasBroadHostAccess(hosts []string) bool {
	hasHTTPStar, hasHTTPSStar := false, false
	for _, h := range hosts {
		hl := strings.TrimSpace(h)
		switch hl {
		case "<all_urls>", "*://*/*", "*://*/":
			return true
		case "http://*/*", "http://*/":
			hasHTTPStar = true
		case "https://*/*", "https://*/":
			hasHTTPSStar = true
		}
		low := strings.ToLower(hl)
		if low == "<all_urls>" || strings.HasPrefix(low, "*://*") {
			return true
		}
	}
	return hasHTTPStar && hasHTTPSStar
}
