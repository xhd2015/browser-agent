package core

import "strings"

// EnvProxyServer is the environment variable holding the proxy server URL.
const EnvProxyServer = "BROWSER_AGENT_PROXY_SERVER"

// ProxyConfig is the schema of ~/.browser-agent/proxy-server.json.
type ProxyConfig struct {
	ServerURL string `json:"proxy_server"`
}

// ProxyModeKind is the resolved client mode.
type ProxyModeKind string

const (
	ProxyModeLocal ProxyModeKind = "local"
	ProxyModeProxy ProxyModeKind = "proxy"
)

// ProxyModeSource records which input selected the mode.
type ProxyModeSource string

const (
	ProxySourceDefault ProxyModeSource = "default"
	ProxySourceFlag    ProxyModeSource = "flag"
	ProxySourceEnv     ProxyModeSource = "env"
	ProxySourceConfig  ProxyModeSource = "config"
	ProxySourceNoProxy ProxyModeSource = "no_proxy_server"
)

// ProxyMode is the resolved mode result.
type ProxyMode struct {
	Kind      ProxyModeKind   `json:"kind"`
	ServerURL string          `json:"server_url,omitempty"`
	Source    ProxyModeSource `json:"source"`
}

// ResolveProxyModeInput carries explicit flag values (already parsed).
type ResolveProxyModeInput struct {
	ProxyServerFlag    string
	ProxyServerFlagSet bool
	NoProxyServerFlag  bool
}

// ProxyModeResult includes the resolved mode and non-fatal warnings. Warnings
// are returned as data; callers decide whether/how to print them.
type ProxyModeResult struct {
	Mode     ProxyMode `json:"mode"`
	Warnings []string  `json:"warnings,omitempty"`
}

// ResolveProxyMode selects local vs proxy mode:
//   - --no-proxy-server forces local; conflict with --proxy-server is an error.
//   - --proxy-server > BROWSER_AGENT_PROXY_SERVER > config file > local.
//   - The config file is read only when neither flag nor env selects a mode.
func ResolveProxyMode(in ResolveProxyModeInput, env Environment, config ConfigStore) (ProxyModeResult, error) {
	if in.NoProxyServerFlag {
		if in.ProxyServerFlagSet {
			return ProxyModeResult{}, invalidArg("--proxy-server and --no-proxy-server cannot be combined")
		}
		var warnings []string
		if env != nil {
			if v, ok := env.LookupEnv(EnvProxyServer); ok && strings.TrimSpace(v) != "" {
				warnings = append(warnings, "--no-proxy-server overrides "+EnvProxyServer+"; using local mode")
			}
		}
		return ProxyModeResult{
			Mode:     ProxyMode{Kind: ProxyModeLocal, Source: ProxySourceNoProxy},
			Warnings: warnings,
		}, nil
	}
	if in.ProxyServerFlagSet {
		u, err := ValidateProxyServerURL(in.ProxyServerFlag)
		if err != nil {
			return ProxyModeResult{}, err
		}
		return ProxyModeResult{Mode: ProxyMode{Kind: ProxyModeProxy, ServerURL: u, Source: ProxySourceFlag}}, nil
	}
	if env != nil {
		if v, ok := env.LookupEnv(EnvProxyServer); ok && strings.TrimSpace(v) != "" {
			u, err := ValidateProxyServerURL(v)
			if err != nil {
				return ProxyModeResult{}, err
			}
			return ProxyModeResult{Mode: ProxyMode{Kind: ProxyModeProxy, ServerURL: u, Source: ProxySourceEnv}}, nil
		}
	}
	if config != nil {
		cfg, ok, err := config.ReadProxyServerConfig()
		if err != nil {
			return ProxyModeResult{}, err
		}
		if ok && strings.TrimSpace(cfg.ServerURL) != "" {
			u, err := ValidateProxyServerURL(cfg.ServerURL)
			if err != nil {
				return ProxyModeResult{}, err
			}
			return ProxyModeResult{Mode: ProxyMode{Kind: ProxyModeProxy, ServerURL: u, Source: ProxySourceConfig}}, nil
		}
	}
	return ProxyModeResult{Mode: ProxyMode{Kind: ProxyModeLocal, Source: ProxySourceDefault}}, nil
}
