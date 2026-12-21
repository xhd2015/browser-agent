package proxyserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

const (
	// ProxyPath is the single RPC entry point for forwarded operations.
	ProxyPath = "/v1/proxy"
	// HealthPath reports proxy protocol identity without invoking any Backend.
	HealthPath = "/v1/proxy/health"

	defaultMaxRequestBytes   = 8 << 20
	defaultReadHeaderTimeout = 10 * time.Second
)

type serverConfig struct {
	maxRequestBytes   int64
	proxyVersion      string
	readHeaderTimeout time.Duration
}

// ServerOption configures Handler and Serve.
type ServerOption func(*serverConfig)

func WithMaxRequestBytes(n int64) ServerOption {
	return func(c *serverConfig) {
		if n > 0 {
			c.maxRequestBytes = n
		}
	}
}

func WithProxyVersion(v string) ServerOption {
	return func(c *serverConfig) { c.proxyVersion = v }
}

func WithReadHeaderTimeout(d time.Duration) ServerOption {
	return func(c *serverConfig) {
		if d > 0 {
			c.readHeaderTimeout = d
		}
	}
}

func applyServerOptions(opts []ServerOption) serverConfig {
	cfg := serverConfig{
		maxRequestBytes:   defaultMaxRequestBytes,
		readHeaderTimeout: defaultReadHeaderTimeout,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg
}

// Handler is the http.Handler for the proxy protocol.
type Handler struct {
	backend         Backend
	maxRequestBytes int64
	proxyVersion    string
}

// NewHandler builds a proxy HTTP handler over backend. Construction has no side effects.
func NewHandler(backend Backend, opts ...ServerOption) *Handler {
	cfg := applyServerOptions(opts)
	return &Handler{
		backend:         backend,
		maxRequestBytes: cfg.maxRequestBytes,
		proxyVersion:    cfg.proxyVersion,
	}
}

type inputError struct{ err error }

func (e *inputError) Error() string { return e.err.Error() }
func (e *inputError) Unwrap() error { return e.err }

func decodeInput(raw json.RawMessage, out any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte("{}")
	}
	if err := json.Unmarshal(trimmed, out); err != nil {
		return &inputError{err: fmt.Errorf("invalid op request: %w", err)}
	}
	return nil
}

func (h *Handler) dispatch(ctx context.Context, op core.Op, raw json.RawMessage) (any, error) {
	switch op {
	case core.OpSessionNew:
		var req core.SessionNewRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.SessionNew(ctx, req)
	case core.OpSessionInfo:
		var req core.SessionInfoRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.SessionInfo(ctx, req)
	case core.OpSessionList:
		var req core.SessionListRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.SessionList(ctx, req)
	case core.OpSessionDelete:
		var req core.SessionDeleteRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.SessionDelete(ctx, req)
	case core.OpSessionLog:
		var req core.SessionLogRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.SessionLogs(ctx, req)
	case core.OpExtensionLog:
		var req core.ExtensionLogRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.ExtensionLogs(ctx, req)
	case core.OpJobEval:
		var req core.EvalRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.Eval(ctx, req)
	case core.OpJobRun:
		var req core.RunRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.Run(ctx, req)
	case core.OpJobLogs:
		var req core.LogsRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.Logs(ctx, req)
	case core.OpJobScreenshot:
		var req core.ScreenshotRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.Screenshot(ctx, req)
	case core.OpJobCDP:
		var req core.CDPRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.CDP(ctx, req)
	case core.OpJobCreateTab:
		var req core.CreateTabRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.CreateTab(ctx, req)
	case core.OpHARStart:
		var req core.HARStartRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.HARStart(ctx, req)
	case core.OpHAREnd:
		var req core.HAREndRequest
		if err := decodeInput(raw, &req); err != nil {
			return nil, err
		}
		return h.backend.HAREnd(ctx, req)
	default:
		return nil, &inputError{err: fmt.Errorf("unknown proxy op %q", op)}
	}
}

func errorFromBackend(err error) *core.OpError {
	if err == nil {
		return nil
	}
	var oe *core.OpError
	if errors.As(err, &oe) {
		return oe
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return core.NewOpError(core.ErrorKindUnavailable, "context", err.Error())
	}
	return core.AsOpError(err)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeWireError(w http.ResponseWriter, status int, kind core.ErrorKind, code, message string) {
	writeJSON(w, status, core.WireResponse{
		ProtocolVersion: core.WireProtocolVersion,
		OK:              false,
		Error: &core.OpError{
			Kind:    kind,
			Code:    code,
			Message: message,
		},
	})
}

type healthResponse struct {
	OK            bool   `json:"ok"`
	Product       string `json:"product"`
	ProxyProtocol int    `json:"proxy_protocol"`
	ProxyVersion  string `json:"proxy_version,omitempty"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case HealthPath:
		if r.Method != http.MethodGet {
			writeWireError(w, http.StatusMethodNotAllowed, core.ErrorKindInvalidArgument, "method_not_allowed", "GET required")
			return
		}
		writeJSON(w, http.StatusOK, healthResponse{
			OK:            true,
			Product:       core.ProductName,
			ProxyProtocol: core.WireProtocolVersion,
			ProxyVersion:  h.proxyVersion,
		})
		return
	case ProxyPath:
		h.handleProxy(w, r)
		return
	default:
		writeWireError(w, http.StatusNotFound, core.ErrorKindNotFound, "not_found", "not found")
	}
}

func (h *Handler) handleProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeWireError(w, http.StatusMethodNotAllowed, core.ErrorKindInvalidArgument, "method_not_allowed", "POST required")
		return
	}
	ct := r.Header.Get("Content-Type")
	if mt, _, err := mime.ParseMediaType(ct); err != nil || mt != "application/json" {
		writeWireError(w, http.StatusUnsupportedMediaType, core.ErrorKindInvalidArgument, "unsupported_media_type", "Content-Type must be application/json")
		return
	}
	if h.backend == nil {
		writeWireError(w, http.StatusServiceUnavailable, core.ErrorKindUnavailable, "no_backend", "proxy backend is not configured")
		return
	}
	body := http.MaxBytesReader(w, r.Body, h.maxRequestBytes)
	raw, err := io.ReadAll(body)
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeWireError(w, http.StatusRequestEntityTooLarge, core.ErrorKindInvalidArgument, "request_too_large", fmt.Sprintf("request body exceeds %d bytes", h.maxRequestBytes))
			return
		}
		writeWireError(w, http.StatusBadRequest, core.ErrorKindInvalidArgument, "invalid_body", "read request body: "+err.Error())
		return
	}
	var req core.WireRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		writeWireError(w, http.StatusBadRequest, core.ErrorKindInvalidArgument, "invalid_json", "invalid wire request JSON: "+err.Error())
		return
	}
	if req.ProtocolVersion != core.WireProtocolVersion {
		writeWireError(w, http.StatusBadRequest, core.ErrorKindInvalidArgument, "protocol_mismatch",
			fmt.Sprintf("unsupported proxy protocol version %d (server uses %d)", req.ProtocolVersion, core.WireProtocolVersion))
		return
	}
	if err := core.ValidateOp(req.Op); err != nil {
		writeWireError(w, http.StatusBadRequest, core.ErrorKindInvalidArgument, "unknown_op", err.Error())
		return
	}

	result, err := h.dispatch(r.Context(), req.Op, req.Request)
	if err != nil {
		var ie *inputError
		if errors.As(err, &ie) {
			writeWireError(w, http.StatusBadRequest, core.ErrorKindInvalidArgument, "invalid_request", ie.Error())
			return
		}
		writeJSON(w, http.StatusOK, core.WireResponse{
			ProtocolVersion: core.WireProtocolVersion,
			OK:              false,
			Error:           errorFromBackend(err),
		})
		return
	}
	resultRaw, err := json.Marshal(result)
	if err != nil {
		writeWireError(w, http.StatusInternalServerError, core.ErrorKindFailed, "marshal_result", "marshal result: "+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, core.WireResponse{
		ProtocolVersion: core.WireProtocolVersion,
		OK:              true,
		Result:          resultRaw,
	})
}
