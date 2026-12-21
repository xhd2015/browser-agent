package browseragent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/xhd2015/browser-agent/browseragent/core"
)

const defaultForeignDaemonShutdownTimeout = 5 * time.Second

// ForeignDaemonError aliases the shared model used by both the legacy and
// local supervisor paths.
type ForeignDaemonError = core.ForeignDaemonError

// foreignDaemonOnAddr returns the daemon occupying baseURL if it is healthy
// browser-agent control plane. The caller already checked for non-browser-agent
// listeners.
func foreignDaemonOnAddr(addr, baseURL string) (*ForeignDaemonError, bool, error) {
	hp, ok := fetchHealthPayload(baseURL)
	if !ok {
		return nil, false, nil
	}
	err := &ForeignDaemonError{
		Addr:          addr,
		BaseDir:       hp.BaseDir,
		DaemonVersion: hp.DaemonVersion,
	}
	sessions, errSessions := fetchDaemonSessions(baseURL)
	if errSessions != nil {
		return err, true, fmt.Errorf("inspect connected sessions: %w", errSessions)
	}
	for _, session := range sessions {
		if session.Extension.Connected {
			err.ConnectedSessions = append(err.ConnectedSessions, session.SessionID)
		}
	}
	connections, errConnections := fetchDaemonConnections(baseURL)
	if errConnections != nil {
		return err, true, fmt.Errorf("inspect connected instances: %w", errConnections)
	}
	for _, connection := range connections {
		if connection.Connected {
			id := strings.TrimSpace(connection.InstanceID)
			if id == "" {
				id = "instance"
			}
			err.ConnectedInstances = append(err.ConnectedInstances, id)
		}
	}
	return err, true, nil
}

func fetchDaemonConnections(baseURL string) ([]directConnView, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/v1/connections", nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /v1/connections status=%d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	var payload struct {
		Connections []directConnView `json:"connections"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	return payload.Connections, nil
}
