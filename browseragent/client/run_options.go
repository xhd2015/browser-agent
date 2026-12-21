package client

import (
	"github.com/xhd2015/browser-agent/browseragent/local"
	"github.com/xhd2015/browser-agent/browseragent/proxyserver"
)

// RunOptions carries CLI integration dependencies supplied by the root binary
// (for example the embedded extension AssetSource).
type RunOptions struct {
	// Mode, when non-nil, is a mode already resolved by the caller.
	Mode               *ModeResult
	AssetSource        local.AssetSource
	LocalOptions       local.Options
	ProxyClientOptions []proxyserver.ClientOption
	Home               string
}
