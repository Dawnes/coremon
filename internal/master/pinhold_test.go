package master

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestKeyJobHeldForOldConnection(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	p, _ := json.Marshal(proto.PinParams{Pins: [2]string{"NEW", ""}})
	s.st.mu.Lock()
	s.st.st.Agents["a_1"] = &Agent{ID: "a_1", Name: "web-01", Status: StatusActive, CoreVersion: "0.3.34", Protocol: 5, LastSeen: now}
	s.st.st.Jobs = []*Job{{ID: "j_pins", AgentID: "a_1", Type: proto.CmdSetPins, Params: p, Status: JobQueued, Created: now, Timeout: 60}}
	s.st.mu.Unlock()

	// A poll opened with the old key: answered at once, without the job.
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), connKeyCtx{}, "OLD"), 3*time.Second)
	defer cancel()
	start := time.Now()
	resp, err := s.pollCore(ctx, "a_1", proto.PollRequest{Protocol: 5, CoreVersion: "0.3.34"})
	if err != nil || len(resp.Commands) != 0 || time.Since(start) > time.Second {
		t.Fatalf("old-key poll: %+v %v after %s", resp, err, time.Since(start))
	}
	s.st.mu.Lock()
	st := s.st.st.Jobs[0].Status
	s.st.mu.Unlock()
	if st != JobQueued {
		t.Fatalf("job handed out on the old key: %s", st)
	}

	// The next poll, with the new key, gets it.
	ctx2, cancel2 := context.WithTimeout(context.WithValue(context.Background(), connKeyCtx{}, "NEW"), 3*time.Second)
	defer cancel2()
	resp, err = s.pollCore(ctx2, "a_1", proto.PollRequest{Protocol: 5, CoreVersion: "0.3.34"})
	if err != nil || len(resp.Commands) != 1 || resp.Commands[0].Type != proto.CmdSetPins {
		t.Fatalf("new-key poll: %+v %v", resp, err)
	}
}
