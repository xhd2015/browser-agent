package core

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestValidateSessionID(t *testing.T) {
	valid := []string{"a", "sess-abc123", "A.b_c-d", strings.Repeat("a", 64)}
	for _, id := range valid {
		if err := ValidateSessionID(id); err != nil {
			t.Errorf("ValidateSessionID(%q) = %v, want nil", id, err)
		}
	}
	invalid := []string{"", ".a", "-a", "a..b", "a/b", "a b", strings.Repeat("a", 65)}
	for _, id := range invalid {
		if err := ValidateSessionID(id); err == nil {
			t.Errorf("ValidateSessionID(%q) = nil, want error", id)
		}
	}
}

func TestValidateSessionIDErrorText(t *testing.T) {
	if err := ValidateSessionID(""); err == nil || err.Error() != "session id is empty" {
		t.Fatalf("empty id error = %v", err)
	}
	if err := ValidateSessionID("a..b"); err == nil || !strings.Contains(err.Error(), "contains invalid sequence") {
		t.Fatalf("dotdot error = %v", err)
	}
}

func TestSessionIDFromBytes(t *testing.T) {
	got := SessionIDFromBytes([]byte{0, 1, 2, 3, 4, 5})
	if !strings.HasPrefix(got, "sess-") || len(got) != 11 {
		t.Fatalf("SessionIDFromBytes = %q", got)
	}
	again := SessionIDFromBytes([]byte{0, 1, 2, 3, 4, 5})
	if got != again {
		t.Fatalf("not deterministic: %q vs %q", got, again)
	}
}

func TestAddressHelpers(t *testing.T) {
	if got := ComposeControlAddr("", 0); got != "127.0.0.1:43761" {
		t.Fatalf("default addr = %q", got)
	}
	if got := ComposeControlAddr("example.com", 9999); got != "example.com:9999" {
		t.Fatalf("compose = %q", got)
	}
	if got := ComposeControlAddr("::1", 43761); got != "[::1]:43761" {
		t.Fatalf("ipv6 compose = %q", got)
	}
	h, p := ParseHostPortFromAddr("https://host.example:1234")
	if h != "host.example" || p != 1234 {
		t.Fatalf("parse = %q %d", h, p)
	}
	if got := NormalizeAddr("host:1"); got != "http://host:1" {
		t.Fatalf("normalize = %q", got)
	}
	if got := NormalizeAddr("https://host:1/x"); got != "https://host:1/x" {
		t.Fatalf("normalize url = %q", got)
	}
}

func TestVersionHelpers(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0},
		{"1.2.3", "1.2.4", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.2.3-beta", "1.2.3", -1},
		{"1.2.3", "1.2.3-beta", 1},
		{"", "0.0.0", 0},
	}
	for _, c := range cases {
		if got := CompareVersion(c.a, c.b); got != c.want {
			t.Errorf("CompareVersion(%q,%q) = %d want %d", c.a, c.b, got, c.want)
		}
	}
	if EffectiveDaemonVersion(" ") != "0.0.0" {
		t.Fatal("EffectiveDaemonVersion empty")
	}
	if !VersionGTE("1.0.0", "0.9.0") || VersionGTE("0.1.0", "0.2.0") {
		t.Fatal("VersionGTE mismatch")
	}
}

func TestBundleSumParsingMatching(t *testing.T) {
	js := FormatBundleSumJS("1.2.3", "AABBCC")
	got, err := ParseBundleSumJS([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != "1.2.3" || got.MD5 != "aabbcc" {
		t.Fatalf("parsed = %#v", got)
	}
	if _, err := ParseBundleSumJS(nil); err == nil {
		t.Fatal("want error for empty")
	}
	if m := ComputeExtensionMatch(false, got, got); m != ExtensionMatchNotConnected {
		t.Fatalf("not connected match = %s", m)
	}
	if m := ComputeExtensionMatch(true, got, got); m != ExtensionMatchOK {
		t.Fatalf("ok match = %s", m)
	}
	if m := ComputeExtensionMatch(true, got, BundleSum{Version: "9", MD5: "aabbcc"}); m != ExtensionMatchVersionMismatch {
		t.Fatalf("version mismatch = %s", m)
	}
	if m := ComputeExtensionMatch(true, got, BundleSum{Version: "1.2.3", MD5: ""}); m != ExtensionMatchMD5Unknown {
		t.Fatalf("md5 unknown = %s", m)
	}
	if m := ComputeExtensionMatch(true, got, BundleSum{Version: "1.2.3", MD5: "dead"}); m != ExtensionMatchMD5Mismatch {
		t.Fatalf("md5 mismatch = %s", m)
	}
}

func TestValidateExtensionManifestJSON(t *testing.T) {
	ok := map[string]any{
		"permissions":      []string{"debugger", "tabs", "alarms", "storage"},
		"host_permissions": []string{"http://127.0.0.1:43761/*", "<all_urls>"},
	}
	raw, _ := json.Marshal(ok)
	if err := ValidateExtensionManifestJSON(raw); err != nil {
		t.Fatalf("valid manifest rejected: %v", err)
	}
	bad := map[string]any{"permissions": []string{"tabs"}}
	raw, _ = json.Marshal(bad)
	if err := ValidateExtensionManifestJSON(raw); err == nil || !strings.Contains(err.Error(), "missing required permission") {
		t.Fatalf("missing perms error = %v", err)
	}
	if err := ValidateExtensionManifestJSON([]byte("{")); err == nil {
		t.Fatal("invalid json should fail")
	}
}

func TestSessionStatusAndAttach(t *testing.T) {
	zero, one, two := 0, 1, 2
	status, label := ComputeSessionStatus(nil, false, false)
	if status != "unknown" || label != "Unknown" {
		t.Fatalf("nil status = %s %s", status, label)
	}
	if s, _ := ComputeSessionStatus(&zero, true, true); s != "no_session_page" {
		t.Fatalf("zero = %s", s)
	}
	if s, _ := ComputeSessionStatus(&two, true, true); s != "multiple_pages" {
		t.Fatalf("two = %s", s)
	}
	if s, _ := ComputeSessionStatus(&one, false, false); s != "page_no_extension" {
		t.Fatalf("no ext = %s", s)
	}
	if s, _ := ComputeSessionStatus(&one, true, false); s != "unsupported_extension" {
		t.Fatalf("unsupported = %s", s)
	}
	if s, _ := ComputeSessionStatus(&one, true, true); s != "ready" {
		t.Fatalf("ready = %s", s)
	}
	if AttachStageRank(AttachStageReady) <= AttachStageRank(AttachStagePageOpen) {
		t.Fatal("rank order")
	}
	if NormalizeAttachStage("bogus") != "" || NormalizeAttachStage("hello") != AttachStageHello {
		t.Fatal("normalize stage")
	}
	base, grant, cap := AttachDeadline(3 * time.Second)
	if base > cap || cap != 3*time.Second || grant != DefaultAttachWaitGrant {
		t.Fatalf("deadline = %s %s %s", base, grant, cap)
	}
	now := time.Unix(1, 0)
	st := AttachState{}
	next, changed := AdvanceAttach(st, AttachStageRegisterSent, "err", 3, now)
	if !changed || next.Stage != AttachStageRegisterSent || next.RegisterAttempts != 3 || next.LastError != "err" {
		t.Fatalf("advance = %#v %v", next, changed)
	}
	next, _ = AdvanceAttach(next, AttachStageSWAck, "", 1, now.Add(time.Second))
	if next.LastError != "" || next.RegisterAttempts != 3 {
		t.Fatalf("advance sw_ack = %#v", next)
	}
	if !ShouldOpenSWWakeup(3*time.Second, AttachStageRegisterSent, 5, false) {
		t.Fatal("wakeup should open")
	}
	if ShouldOpenSWWakeup(time.Second, AttachStageRegisterSent, 5, false) ||
		ShouldOpenSWWakeup(3*time.Second, AttachStageHello, 5, false) ||
		ShouldOpenSWWakeup(3*time.Second, AttachStageRegisterSent, 4, false) ||
		ShouldOpenSWWakeup(3*time.Second, AttachStageRegisterSent, 5, true) {
		t.Fatal("wakeup should not open")
	}
}

func TestHARHelpers(t *testing.T) {
	if got := HARSlug("Session 1 / Test!", "session", 64); got != "session-1-test" {
		t.Fatalf("slug = %q", got)
	}
	if got := HARSlug("", "session", 64); got != "session" {
		t.Fatalf("fallback slug = %q", got)
	}
	if got := DefaultHAROutputDir("sess-abc"); got != "/tmp/browser-agent-sess-abc" {
		t.Fatalf("default dir = %q", got)
	}
	url := HARArtifactURL("http://h:1/", "s1", "cap", "tok", 7)
	if !strings.Contains(url, "/v1/har/artifact?") || !strings.Contains(url, "tab_id=7") {
		t.Fatalf("artifact url = %q", url)
	}
	payload := HAREndPayload{
		CaptureID: "cap", ArtifactToken: "tok",
		Tabs:      []HARExportTab{{TabID: 2, Title: "Two Tabs", RequestCount: 3, ErrorCount: 1}, {TabID: 1, Title: "One", RequestCount: 2}},
		Artifacts: []HARArtifactDescriptor{{TabID: 2, Size: 10}, {TabID: 1, Size: 20}},
	}
	manifest, p, err := PrepareHARExport("s1", payload)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.TabCount != 2 || manifest.RequestCount != 5 || manifest.ErrorCount != 1 || !manifest.Partial {
		t.Fatalf("manifest = %#v", manifest)
	}
	if manifest.Tabs[0].TabID != 1 || manifest.Tabs[0].File != "tab-1-one.har" || p.Tabs[0].TabID != 1 {
		t.Fatalf("tabs = %#v", manifest.Tabs)
	}
	raw, err := MarshalHARManifest(manifest)
	if err != nil || !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("manifest bytes err=%v body=%q", err, raw)
	}
	bad := payload
	bad.Artifacts = append([]HARArtifactDescriptor{{TabID: 1, Size: 0}}, bad.Artifacts[1:]...)
	if err := ValidateHAREndArtifacts(bad); err == nil {
		t.Fatal("want invalid artifact error")
	}
}

func TestProxyModeResolution(t *testing.T) {
	env := &fakeEnv{vals: map[string]string{EnvProxyServer: "http://env.example:43762"}}
	cfg := &fakeConfig{proxyCfg: ProxyConfig{ServerURL: "http://cfg.example:43763"}, proxyOK: true}

	// Flag wins; config not read and env is not consulted.
	res, err := ResolveProxyMode(ResolveProxyModeInput{ProxyServerFlag: "http://flag.example:43761", ProxyServerFlagSet: true}, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode.Kind != ProxyModeProxy || res.Mode.Source != ProxySourceFlag || res.Mode.ServerURL != "http://flag.example:43761" {
		t.Fatalf("flag mode = %#v", res.Mode)
	}
	if cfg.configReads != 0 || len(env.calls) != 0 {
		t.Fatalf("flag path touched env/config: env=%v cfg=%d", env.calls, cfg.configReads)
	}

	// Env wins over config; config not read.
	env = &fakeEnv{vals: map[string]string{EnvProxyServer: "http://env.example:43762"}}
	res, err = ResolveProxyMode(ResolveProxyModeInput{}, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode.Source != ProxySourceEnv || res.Mode.ServerURL != "http://env.example:43762" || cfg.configReads != 0 {
		t.Fatalf("env mode = %#v cfgReads=%d", res.Mode, cfg.configReads)
	}

	// Config used only when flag/env absent.
	env = &fakeEnv{}
	cfg = &fakeConfig{proxyCfg: ProxyConfig{ServerURL: "http://cfg.example:43763"}, proxyOK: true}
	res, err = ResolveProxyMode(ResolveProxyModeInput{}, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode.Source != ProxySourceConfig || res.Mode.ServerURL != "http://cfg.example:43763" || cfg.configReads != 1 {
		t.Fatalf("config mode = %#v reads=%d", res.Mode, cfg.configReads)
	}

	// NoProxy forces local, skips config, may warn if env set.
	env = &fakeEnv{vals: map[string]string{EnvProxyServer: "http://env.example:43762"}}
	cfg = &fakeConfig{proxyCfg: ProxyConfig{ServerURL: "http://cfg.example:43763"}, proxyOK: true}
	res, err = ResolveProxyMode(ResolveProxyModeInput{NoProxyServerFlag: true}, env, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if res.Mode.Kind != ProxyModeLocal || res.Mode.Source != ProxySourceNoProxy || cfg.configReads != 0 || len(res.Warnings) != 1 {
		t.Fatalf("no-proxy result = %#v cfgReads=%d", res, cfg.configReads)
	}

	// Conflict is an error and does not touch env/config.
	env = &fakeEnv{}
	cfg = &fakeConfig{proxyOK: true, proxyCfg: ProxyConfig{ServerURL: "http://cfg.example:43763"}}
	_, err = ResolveProxyMode(ResolveProxyModeInput{ProxyServerFlag: "http://x:1", ProxyServerFlagSet: true, NoProxyServerFlag: true}, env, cfg)
	if err == nil || cfg.configReads != 0 || len(env.calls) != 0 {
		t.Fatalf("conflict err=%v env=%v cfgReads=%d", err, env.calls, cfg.configReads)
	}

	// Invalid URL is an error.
	if _, err := ResolveProxyMode(ResolveProxyModeInput{ProxyServerFlag: "ftp://x", ProxyServerFlagSet: true}, &fakeEnv{}, &fakeConfig{}); err == nil {
		t.Fatal("want invalid scheme error")
	}
	// Malformed config is fatal, never falls back to local.
	if _, err := ResolveProxyMode(ResolveProxyModeInput{}, &fakeEnv{}, &fakeConfig{proxyErr: errBoom}); err == nil {
		t.Fatal("want config error")
	}
}

var errBoom = errString("config boom")

type errString string

func (e errString) Error() string { return string(e) }
