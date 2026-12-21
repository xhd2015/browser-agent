package client

const clientHelp = `Usage: browser-agent <command> [flags]

Client commands:
  session <cmd> [flags]      Session operations (new|info|list|delete|eval|run|log|logs|screenshot|cdp|create-tab|har)
  extension log [flags]      Extension-scoped unified log
  proxy-server serve [flags] Run a remote proxy server on a browser host

Proxy flags:
  --proxy-server <url>       Forward operations to a remote proxy server (http:// or https://).
                             Never reads or manages local daemon/session/browser state.
  --no-proxy-server          Ignore proxy flag/env/config and force local mode.
Proxy resolution: --proxy-server > BROWSER_AGENT_PROXY_SERVER > ~/.browser-agent/proxy-server.json
`

const proxyServerHelp = `Usage: browser-agent proxy-server serve [flags]

Run a proxy server that exposes browser-agent operations over the pure proxy wire.

Flags:
  --addr <host:port>         Listen address for the proxy server (default 127.0.0.1:43762)
  --base-dir <path>          Server-side session/log parent directory (default ~/.tmp/browser-agent)
  -h, --help                 Show this help
`
