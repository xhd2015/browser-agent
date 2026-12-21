package browseragent

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/xhd2015/browser-agent/browseragent/client"
	"github.com/xhd2015/browser-agent/browseragent/core"
	inj "github.com/xhd2015/browser-agent/browseragent/inject"
	"github.com/xhd2015/browser-agent/browseragent/local"
)

func cliClientRunOptions() client.RunOptions {
	lo := local.Options{
		AssetSource:   embeddedExtensionAssetSource{},
		OpenChromeFn:  inj.SessionNewOpenChromeFn(),
		OpenFirefoxFn: inj.SessionNewOpenFirefoxFn(),
	}
	return client.RunOptions{AssetSource: embeddedExtensionAssetSource{}, LocalOptions: lo}
}

func cliProxyMode(args []string, env map[string]string, stderr io.Writer) (client.ModeResult, error) {
	res, err := client.ResolveModeFromArgs(args, env, "")
	if err != nil {
		return client.ModeResult{}, err
	}
	printProxyWarnings(stderr, res)
	return res, nil
}

func resolveCLIMode(args []string, env map[string]string) (client.ModeResult, error) {
	return client.ResolveModeFromArgs(args, env, "")
}

func printProxyWarnings(stderr io.Writer, res client.ModeResult) {
	for _, w := range res.Warnings {
		msg := w
		if len(msg) < 8 || msg[:8] != "warning:" {
			msg = "warning: " + msg
		}
		_, _ = fmt.Fprintln(stderr, msg)
	}
}

// HandleProxyServerWithContext runs the proxy-server command tree with a
// cancellable context (used by the binary's signal handler).
func HandleProxyServerWithContext(ctx context.Context, args []string, env map[string]string, stdout, stderr io.Writer) error {
	return client.HandleCLIWithContext(ctx, args, env, stdout, stderr, cliClientRunOptions())
}

func rejectProxyModeForLocalCommand(cmd string, res client.ModeResult) error {
	if res.Mode.Kind == core.ProxyModeProxy {
		return fmt.Errorf("Error: command %q cannot be used in proxy mode; use --no-proxy-server", cmd)
	}
	return nil
}

func stripProxyFlags(args []string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--no-proxy-server" || strings.HasPrefix(a, "--no-proxy-server=") {
			continue
		}
		if a == "--proxy-server" {
			if i+1 < len(args) {
				i++
			}
			continue
		}
		if strings.HasPrefix(a, "--proxy-server=") {
			continue
		}
		out = append(out, a)
	}
	return out
}
