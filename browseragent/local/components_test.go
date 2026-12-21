package local

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

func TestNewIsInert(t *testing.T) {
	home := t.TempDir()
	env := &countingEnv{home: home, vals: map[string]string{"X": "1"}}
	exec := &fakeExec{}
	assets := &fakeAssetSource{}
	proc := &fakeProcess{}
	spawned := 0
	_ = New(Options{
		Env: env, ExecRunner: exec, AssetSource: assets, ProcessOps: proc, Home: home,
		SpawnFn: func(ctx context.Context, req SpawnRequest) error { spawned++; return nil },
	})
	if env.lookupCalls+env.homeCalls+env.absCalls+env.argsCalls != 0 {
		t.Fatalf("constructor called env: %+v", env)
	}
	if exec.lookPathCalls+len(exec.startCalls)+len(exec.runCalls) != 0 {
		t.Fatalf("constructor called exec: %+v", exec)
	}
	if assets.chromeCalls+assets.firefoxCalls != 0 {
		t.Fatalf("constructor called assets: %+v", assets)
	}
	if proc.aliveCalls+proc.killCalls != 0 || spawned != 0 {
		t.Fatalf("constructor called process/spawn: proc=%+v spawned=%d", proc, spawned)
	}
	assertNoDirCreated(t, home)
}

func TestOSEnvironmentLazyCalls(t *testing.T) {
	env := &OSEnvironment{
		lookupEnv: func(k string) (string, bool) { return "v-" + k, true },
		homeDir:   func() (string, error) { return "/h", nil },
		absPath:   func(p string) (string, error) { return "/abs/" + p, nil },
		args:      func() []string { return []string{"a", "b"} },
	}
	if v, ok := env.LookupEnv("K"); !ok || v != "v-K" {
		t.Fatalf("lookup = %q %v", v, ok)
	}
	if h, err := env.HomeDir(); err != nil || h != "/h" {
		t.Fatalf("home = %q %v", h, err)
	}
	if p, err := env.AbsPath("x"); err != nil || p != "/abs/x" {
		t.Fatalf("abs = %q %v", p, err)
	}
	if args := env.Args(); len(args) != 2 {
		t.Fatalf("args = %v", args)
	}
}

func TestFileConfigStoreLazyAndParsing(t *testing.T) {
	home := t.TempDir()
	env := &countingEnv{home: home}
	store := &FileConfigStore{Env: env}
	if env.homeCalls != 0 {
		t.Fatal("constructor read home")
	}
	// Missing file -> ok=false, no error.
	cfg, ok, err := store.ReadProxyServerConfig()
	if err != nil || ok {
		t.Fatalf("missing config = %#v ok=%v err=%v", cfg, ok, err)
	}
	if env.homeCalls != 1 {
		t.Fatalf("homeCalls = %d", env.homeCalls)
	}
	// Valid file.
	dir := filepath.Join(home, ".browser-agent")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "proxy-server.json"), []byte(`{"proxy_server":"http://h:1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, ok, err = store.ReadProxyServerConfig()
	if err != nil || !ok || cfg.ServerURL != "http://h:1" {
		t.Fatalf("config = %#v ok=%v err=%v", cfg, ok, err)
	}
	// Invalid file -> error.
	if err := os.WriteFile(filepath.Join(dir, "proxy-server.json"), []byte(`{`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ReadProxyServerConfig(); err == nil {
		t.Fatal("want invalid json error")
	}
	// Daemon meta read.
	base := t.TempDir()
	if _, ok, err := store.ReadDaemonMeta(base); err != nil || ok {
		t.Fatalf("missing meta ok=%v err=%v", ok, err)
	}
	metaRaw, _ := json.Marshal(core.DaemonMeta{PID: 42, Addr: "127.0.0.1:43761"})
	if err := os.WriteFile(filepath.Join(base, "server.json"), metaRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	meta, ok, err := store.ReadDaemonMeta(base)
	if err != nil || !ok || meta.PID != 42 || meta.Addr != "127.0.0.1:43761" {
		t.Fatalf("meta = %#v ok=%v err=%v", meta, ok, err)
	}
}

func TestCryptoIDSourceDeterministic(t *testing.T) {
	raw := []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	sid, err := (&CryptoIDSource{Reader: bytes.NewReader(raw)}).NewSessionID()
	if err != nil || sid != core.SessionIDFromBytes(raw[:6]) {
		t.Fatalf("session id = %q err=%v", sid, err)
	}
	id, err := (&CryptoIDSource{Reader: bytes.NewReader(raw)}).NewID("job")
	if err != nil || id != "job-"+hex.EncodeToString(raw[:8]) {
		t.Fatalf("id = %q err=%v", id, err)
	}
	tok, err := (&CryptoIDSource{Reader: bytes.NewReader(raw)}).NewToken(4)
	if err != nil || tok != "00010203" {
		t.Fatalf("token = %q err=%v", tok, err)
	}
	if _, err := (&CryptoIDSource{Reader: bytes.NewReader([]byte{1})}).NewToken(4); err == nil {
		t.Fatal("want short reader error")
	}
}

func TestHTTPControlPlaneEndpoints(t *testing.T) {
	var jobs []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/health":
			_, _ = io.WriteString(w, `{"ok":true,"product":"browser-agent"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/sessions":
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"session_id":"sess-x","session_url":"http://x/go?session=sess-x","session_dir":"/d","meta_path":"/d/meta.json","system_path":"/d/SYSTEM.md"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/session":
			if r.URL.Query().Get("session") == "missing" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"error":"session not found"}`)
				return
			}
			_, _ = io.WriteString(w, `{"session_id":"sess-x","extension":{"connected":true}}`)
		case r.Method == http.MethodGet && r.URL.Path == "/v1/sessions":
			_, _ = io.WriteString(w, `[{"session_id":"a"},{"session_id":"b"}]`)
		case r.Method == http.MethodDelete && r.URL.Path == "/v1/session":
			if r.URL.Query().Get("session") == "conflict" {
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, `{"error":"extension connected"}`)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/v1/jobs":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			jobs = append(jobs, body)
			if body["type"] == "info" {
				_, _ = io.WriteString(w, `{"job_id":"info1","ok":true,"data":{"tabs":[{"index":2,"id":777}]}}`)
				return
			}
			_, _ = io.WriteString(w, `{"job_id":"j1","ok":true,"data":{"base64":"QUJD"}}`)
		case r.URL.Path == "/artifact":
			_, _ = io.WriteString(w, "har-data")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	cp := &HTTPControlPlane{Client: srv.Client()}
	if ok, err := cp.Health(context.Background(), srv.URL); err != nil || !ok {
		t.Fatalf("health = %v %v", ok, err)
	}
	created, err := cp.CreateSession(context.Background(), srv.URL, core.CreateSessionRequest{SessionID: "sess-x", Browser: "chrome"})
	if err != nil || created.SessionID != "sess-x" || created.SessionURL == "" {
		t.Fatalf("create = %#v err=%v", created, err)
	}
	snap, err := cp.GetSession(context.Background(), srv.URL, "sess-x")
	if err != nil || !snap.Extension.Connected {
		t.Fatalf("get = %#v err=%v", snap, err)
	}
	if _, err := cp.GetSession(context.Background(), srv.URL, "missing"); err == nil || !strings.Contains(err.Error(), "404") {
		t.Fatalf("missing err = %v", err)
	}
	list, err := cp.ListSessions(context.Background(), srv.URL)
	if err != nil || len(list) != 2 {
		t.Fatalf("list = %#v err=%v", list, err)
	}
	out, err := cp.DeleteSession(context.Background(), srv.URL, "sess-x")
	if err != nil || out.Status != 204 {
		t.Fatalf("delete = %#v err=%v", out, err)
	}
	out, err = cp.DeleteSession(context.Background(), srv.URL, "conflict")
	if err != nil || out.Status != 409 {
		t.Fatalf("delete conflict = %#v err=%v", out, err)
	}
	res, err := cp.SubmitJob(context.Background(), srv.URL, core.JobRequest{SessionID: "sess-x", Type: core.JobTypeEval, TabIndex: 3})
	if err == nil {
		t.Fatalf("tab index 3 should not resolve; res=%#v", res)
	}
	jobs = nil
	res, err = cp.SubmitJob(context.Background(), srv.URL, core.JobRequest{SessionID: "sess-x", Type: core.JobTypeEval, TabIndex: 2, Params: map[string]any{"expression": "1+1"}, TimeoutMS: 1000})
	if err != nil || !res.OK || res.JobID != "j1" {
		t.Fatalf("submit = %#v err=%v", res, err)
	}
	if len(jobs) != 2 || jobs[0]["type"] != core.JobTypeInfo || jobs[1]["tab_id"].(float64) != 777 {
		t.Fatalf("jobs = %#v", jobs)
	}
	data, err := cp.FetchArtifact(context.Background(), srv.URL+"/artifact")
	if err != nil || string(data) != "har-data" {
		t.Fatalf("artifact = %q err=%v", data, err)
	}
	if _, err := cp.FetchArtifact(context.Background(), srv.URL+"/missing"); err == nil {
		t.Fatal("want artifact error")
	}
	// Error mapping from CreateSession.
	cpBad := &HTTPControlPlane{Client: srv.Client()}
	if _, err := cpBad.CreateSession(context.Background(), srv.URL+"/notfound", core.CreateSessionRequest{}); err == nil {
		// URL path /notfound/v1/sessions returns 404 from handler? default 404 yes
		t.Fatal("want create error")
	}
}

func TestSystemClockAndIDsBasic(t *testing.T) {
	c := &SystemClock{}
	t0 := c.Now()
	ch := c.After(time.Millisecond)
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("After did not fire")
	}
	if c.Since(t0) < 0 {
		t.Fatal("negative since")
	}
	ids := &CryptoIDSource{}
	sid, _ := ids.NewSessionID()
	if err := core.ValidateSessionID(sid); err != nil {
		t.Fatalf("generated session id %q: %v", sid, err)
	}
	jid, _ := ids.NewID("job")
	if !strings.HasPrefix(jid, "job-") || len(jid) != len("job-")+16 {
		t.Fatalf("job id = %q", jid)
	}
	tok, _ := ids.NewToken(16)
	if len(tok) != 32 {
		t.Fatalf("token = %q", tok)
	}
}
