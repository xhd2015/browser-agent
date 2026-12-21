package browseragent

import (
	_ "embed"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
	inj "github.com/xhd2015/browser-agent/browseragent/inject"
)

//go:embed VERSION.txt
// VERSION.txt is generated from the repo-root VERSION.txt by
// go run ./script/generate (install/bundle run generate first).
var embeddedVersion string

const (
	// DefaultControlHost is the default control plane bind host.
	DefaultControlHost = core.DefaultControlHost
	// DefaultControlPort is the default control plane TCP port.
	DefaultControlPort = core.DefaultControlPort
)

// DefaultAddr is the product control listen address (host:port).
const DefaultAddr = core.DefaultAddr

// ClientVersion returns the embedded CLI/daemon version from
// browseragent/VERSION.txt (synced from root VERSION.txt via script/generate).
func ClientVersion() string {
	if inj.ClientVersionOverride != nil {
		if v := strings.TrimSpace(inj.ClientVersionOverride()); v != "" {
			return v
		}
	}
	return strings.TrimSpace(embeddedVersion)
}

// EffectiveDaemonVersion normalizes a daemon version string; empty → "0.0.0".
func EffectiveDaemonVersion(v string) string {
	return core.EffectiveDaemonVersion(v)
}

// CompareVersion compares loose semver tuples major.minor.patch.
func CompareVersion(a, b string) int {
	return core.CompareVersion(a, b)
}

// DefaultControlPortString returns DefaultControlPort as a decimal string.
func DefaultControlPortString() string {
	return core.DefaultControlPortString()
}
