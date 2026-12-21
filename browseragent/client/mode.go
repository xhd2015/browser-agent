package client

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/core"
	"github.com/xhd2015/browser-agent/browseragent/local"
)

// ModeResult carries the resolved mode and non-fatal warnings.
type ModeResult struct {
	Mode     core.ProxyMode
	Warnings []string
}

// ModeInput carries explicit flag values plus environment/config plumbing.
type ModeInput struct {
	ProxyServerFlag    string
	ProxyServerFlagSet bool
	NoProxyServerFlag  bool

	// EnvMap is the injected CLI env map (nil means process env).
	EnvMap map[string]string
	// Env overrides EnvMap/process env for mode resolution when non-nil.
	Env core.Environment
	// Config overrides config file reading when non-nil.
	Config core.ConfigStore
	// Home overrides HOME for proxy config discovery.
	Home string
}

type mapEnvironment struct {
	vals map[string]string
	home string
}

func (e *mapEnvironment) LookupEnv(key string) (string, bool) {
	v, ok := e.vals[key]
	return v, ok
}
func (e *mapEnvironment) HomeDir() (string, error) {
	if strings.TrimSpace(e.home) != "" {
		return e.home, nil
	}
	if v, ok := e.vals["HOME"]; ok {
		return v, nil
	}
	return "", nil
}
func (e *mapEnvironment) AbsPath(p string) (string, error) { return filepath.Abs(p) }
func (e *mapEnvironment) Args() []string                   { return os.Args }

func envForMode(in ModeInput) core.Environment {
	if in.Env != nil {
		return in.Env
	}
	if in.EnvMap != nil {
		return &mapEnvironment{vals: in.EnvMap, home: in.Home}
	}
	return &local.OSEnvironment{}
}

// ResolveMode resolves local vs proxy mode using explicit flag values and the
// env/config sources. Config is read only by core.ResolveProxyMode when needed.
func ResolveMode(in ModeInput) (ModeResult, error) {
	env := envForMode(in)
	config := in.Config
	if config == nil {
		home := strings.TrimSpace(in.Home)
		// With an isolated env map and no HOME override, skip config discovery
		// so tests/CLI isolation never read a developer's real ~/.browser-agent.
		if home == "" && in.EnvMap != nil && in.Env == nil {
			if v, ok := in.EnvMap["HOME"]; ok {
				home = strings.TrimSpace(v)
			}
			if home == "" {
				config = nil
			}
		}
		if config == nil && (in.Env != nil || in.EnvMap == nil || home != "") {
			config = &local.FileConfigStore{Env: env, Home: home}
		}
	}
	coreRes, err := core.ResolveProxyMode(core.ResolveProxyModeInput{
		ProxyServerFlag:    in.ProxyServerFlag,
		ProxyServerFlagSet: in.ProxyServerFlagSet,
		NoProxyServerFlag:  in.NoProxyServerFlag,
	}, env, config)
	if err != nil {
		return ModeResult{}, err
	}
	return ModeResult{Mode: coreRes.Mode, Warnings: coreRes.Warnings}, nil
}

// ModeFlagsFromArgs scans CLI args for proxy mode flags (flag values only; no
// env/file reads).
func ModeFlagsFromArgs(args []string) (proxyVal string, proxySet bool, noProxy bool) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--no-proxy-server" || a == "--no-proxy-server=true" {
			noProxy = true
			continue
		}
		if a == "--proxy-server" {
			proxySet = true
			if i+1 < len(args) {
				proxyVal = args[i+1]
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "--proxy-server=") {
			proxySet = true
			proxyVal = strings.TrimPrefix(a, "--proxy-server=")
		}
	}
	return proxyVal, proxySet, noProxy
}

// ResolveModeFromArgs parses flags from args and resolves mode.
func ResolveModeFromArgs(args []string, env map[string]string, home string) (ModeResult, error) {
	val, set, no := ModeFlagsFromArgs(args)
	return ResolveMode(ModeInput{
		ProxyServerFlag:    val,
		ProxyServerFlagSet: set,
		NoProxyServerFlag:  no,
		EnvMap:             env,
		Home:               home,
	})
}

// HasProxyFlag reports whether args explicitly contain either proxy mode flag.
func HasProxyFlag(args []string) bool {
	_, set, no := ModeFlagsFromArgs(args)
	return set || no
}

// FormatModeError converts a mode error to a CLI-friendly error.
func FormatModeError(err error) error {
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "invalid proxy server URL") || strings.Contains(err.Error(), "proxy server URL") {
		return fmt.Errorf("Error: %v", err)
	}
	return err
}
