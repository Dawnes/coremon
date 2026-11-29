//go:build !linux

package agent

import (
	"time"

	"coremon/internal/proto"
)

// unitLog on a development build: the made-up failed units of collectHealth.
func unitLog(want string) (*proto.UnitLog, error) {
	u := failedUnit(want, collectHealth().Failed)
	if u == "" {
		return nil, notFailed(want)
	}
	at := time.Now().Add(-2 * time.Hour).Format("2006-01-02T15:04:05-0700")
	return &proto.UnitLog{Unit: u, Lines: proto.UnitLogLines,
		Status: "× " + u + " - development build\n     Loaded: loaded\n     Active: failed (Result: exit-code) since " + at,
		Log:    at + " devhost systemd[1]: Starting " + u + "...\n" + at + " devhost systemd[1]: " + u + ": Main process exited, code=exited, status=1/FAILURE\n" + at + " devhost systemd[1]: " + u + ": Failed with result 'exit-code'."}, nil
}
