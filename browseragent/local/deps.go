package local

import "github.com/xhd2015/browser-agent/browseragent/core"

// Local owns concrete local implementations of every core port.
type Local struct {
	env         core.Environment
	config      core.ConfigStore
	clock       core.Clock
	ids         core.IDSource
	control     core.ControlPlane
	supervisor  core.DaemonSupervisor
	browser     core.BrowserLauncher
	extensions  core.ExtensionProvider
	sessionLogs core.SessionLogStore
	extLogs     core.ExtensionLogStore
	har         core.HARStore
}

// New constructs Local without triggering any side effect.
func New(opts Options) *Local {
	env := opts.Env
	if env == nil {
		env = &OSEnvironment{}
	}
	clock := opts.Clock
	if clock == nil {
		clock = &SystemClock{}
	}
	ids := opts.IDs
	if ids == nil {
		ids = &CryptoIDSource{}
	}
	control := &HTTPControlPlane{Client: opts.HTTPClient}
	config := &FileConfigStore{Env: env, Home: opts.Home}
	supervisor := &LocalDaemonSupervisor{
		Env:                 env,
		Config:              config,
		Control:             control,
		Clock:               clock,
		Home:                opts.Home,
		SpawnFn:             opts.SpawnFn,
		Process:             opts.ProcessOps,
		Exec:                opts.ExecRunner,
		HealthTimeoutMillis: opts.HealthTimeoutMillis,
	}
	browser := &LocalBrowserLauncher{
		Env:             env,
		Exec:            opts.ExecRunner,
		Home:            opts.Home,
		openChromeHook:  opts.OpenChromeFn,
		openFirefoxHook: opts.OpenFirefoxFn,
		openWakeupHook:  opts.OpenWakeupFn,
	}
	extensions := &LocalExtensionProvider{
		Env:    env,
		Assets: opts.AssetSource,
		Home:   opts.Home,
	}
	har := &FileHARStore{Clock: clock}
	return &Local{
		env:         env,
		config:      config,
		clock:       clock,
		ids:         ids,
		control:     control,
		supervisor:  supervisor,
		browser:     browser,
		extensions:  extensions,
		sessionLogs: &FileSessionLogStore{Clock: clock},
		extLogs:     &FileExtensionLogStore{Clock: clock},
		har:         har,
	}
}

// Deps returns a core.Deps populated with local implementations. It performs no
// side effects.
func (l *Local) Deps() core.Deps {
	return core.Deps{
		Env:         l.env,
		Config:      l.config,
		Clock:       l.clock,
		IDs:         l.ids,
		Control:     l.control,
		Supervisor:  l.supervisor,
		Browser:     l.browser,
		Extensions:  l.extensions,
		SessionLogs: l.sessionLogs,
		ExtLogs:     l.extLogs,
		HAR:         l.har,
	}
}

// Accessors for callers that want the concrete capability objects.
func (l *Local) Environment() core.Environment             { return l.env }
func (l *Local) ConfigStore() core.ConfigStore             { return l.config }
func (l *Local) Clock() core.Clock                         { return l.clock }
func (l *Local) IDSource() core.IDSource                   { return l.ids }
func (l *Local) ControlPlane() core.ControlPlane           { return l.control }
func (l *Local) DaemonSupervisor() core.DaemonSupervisor   { return l.supervisor }
func (l *Local) BrowserLauncher() core.BrowserLauncher     { return l.browser }
func (l *Local) ExtensionProvider() core.ExtensionProvider { return l.extensions }
func (l *Local) SessionLogStore() core.SessionLogStore     { return l.sessionLogs }
func (l *Local) ExtensionLogStore() core.ExtensionLogStore { return l.extLogs }
func (l *Local) HARStore() core.HARStore                   { return l.har }

var (
	_ core.Environment       = (*OSEnvironment)(nil)
	_ core.ConfigStore       = (*FileConfigStore)(nil)
	_ core.Clock             = (*SystemClock)(nil)
	_ core.IDSource          = (*CryptoIDSource)(nil)
	_ core.ControlPlane      = (*HTTPControlPlane)(nil)
	_ core.DaemonSupervisor  = (*LocalDaemonSupervisor)(nil)
	_ core.BrowserLauncher   = (*LocalBrowserLauncher)(nil)
	_ core.ExtensionProvider = (*LocalExtensionProvider)(nil)
	_ core.SessionLogStore   = (*FileSessionLogStore)(nil)
	_ core.ExtensionLogStore = (*FileExtensionLogStore)(nil)
	_ core.HARStore          = (*FileHARStore)(nil)
)
