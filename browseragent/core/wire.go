package core

import (
	"encoding/json"
	"fmt"
	"strings"
)

// WireProtocolVersion is the proxy wire protocol version.
const WireProtocolVersion = 1

// Op identifies a forwarded operation over the proxy wire.
type Op string

const (
	OpSessionNew    Op = "session.new"
	OpSessionInfo   Op = "session.info"
	OpSessionList   Op = "session.list"
	OpSessionDelete Op = "session.delete"
	OpSessionLog    Op = "session.log"
	OpExtensionLog  Op = "extension.log"
	OpJobEval       Op = "job.eval"
	OpJobRun        Op = "job.run"
	OpJobLogs       Op = "job.logs"
	OpJobScreenshot Op = "job.screenshot"
	OpJobCDP        Op = "job.cdp"
	OpJobCreateTab  Op = "job.create_tab"
	OpHARStart      Op = "har.start"
	OpHAREnd        Op = "har.end"
)

// WireRequest is the proxy request envelope.
type WireRequest struct {
	ProtocolVersion int             `json:"protocol_version"`
	Op              Op              `json:"op"`
	Request         json.RawMessage `json:"request,omitempty"`
}

// WireResponse is the proxy response envelope.
type WireResponse struct {
	ProtocolVersion int             `json:"protocol_version"`
	OK              bool            `json:"ok"`
	Result          json.RawMessage `json:"result,omitempty"`
	Error           *OpError        `json:"error,omitempty"`
}

// ValidateWireRequest validates the envelope version and op.
func ValidateWireRequest(req WireRequest) error {
	if req.ProtocolVersion != WireProtocolVersion {
		return invalidArg("unsupported proxy protocol version %d (want %d)", req.ProtocolVersion, WireProtocolVersion)
	}
	if strings.TrimSpace(string(req.Op)) == "" {
		return invalidArg("proxy request op is required")
	}
	return nil
}

// ValidateOp checks a known operation name.
func ValidateOp(op Op) error {
	switch op {
	case OpSessionNew, OpSessionInfo, OpSessionList, OpSessionDelete, OpSessionLog, OpExtensionLog,
		OpJobEval, OpJobRun, OpJobLogs, OpJobScreenshot, OpJobCDP, OpJobCreateTab,
		OpHARStart, OpHAREnd:
		return nil
	default:
		return fmt.Errorf("unknown proxy op %q", op)
	}
}

// EncodeWireRequest marshals a request envelope with protocol version.
func EncodeWireRequest(op Op, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(WireRequest{ProtocolVersion: WireProtocolVersion, Op: op, Request: raw})
}
