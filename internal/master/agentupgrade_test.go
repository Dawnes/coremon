package master

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestAgentUpgradeOnly(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	storeVersions(s, "0.3.2", "0.3.3", "0.3.4", "0.3.5")
	s.st.mu.Lock()
	a := &Agent{ID: "a_up", Name: "up", Status: StatusActive, CoreVersion: "0.3.4", Protocol: 5, LastSeen: time.Now().Unix(),
		Facts: proto.Facts{OS: "linux", Arch: "amd64"}}
	s.st.st.Agents[a.ID] = a
	if j := s.requestCore(a, "0.3.3", "scheduler"); j != nil {
		t.Error("scheduler sent a lower agent version")
	}
	s.st.mu.Unlock()

	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	if code, body := c.do("POST", "/api/ui/agents/a_up/core", `{"version":"0.3.3"}`); code != 409 || !strings.Contains(body, "only update to a higher version") {
		t.Errorf("lower version: %d %s", code, body)
	}
	if code, body := c.do("POST", "/api/ui/agents/a_up/core", `{"version":"0.3.5"}`); code != 200 || a.DesiredCore != "0.3.5" {
		t.Errorf("higher version: %d %s", code, body)
	}
	if e := s.audit.list("", "", 1); len(e) == 0 || e[0].Action != "agent.upgrade" {
		t.Errorf("audit: %+v", e)
	}

	// The update succeeded and the agent restarts: no second update before
	// it reports its new version.
	count := func() int {
		n := 0
		for _, j := range s.st.st.Jobs {
			if j.AgentID == a.ID && j.Type == proto.CmdCoreUpdate {
				n++
			}
		}
		return n
	}
	s.st.mu.Lock()
	for _, j := range s.st.st.Jobs {
		if j.AgentID == a.ID && j.Type == proto.CmdCoreUpdate {
			j.Status, j.Finished = JobSuccess, time.Now().Unix()
		}
	}
	before := count()
	s.st.mu.Unlock()
	s.schedulerTick()
	s.st.mu.Lock()
	after := count()
	s.st.mu.Unlock()
	if after != before {
		t.Errorf("agent update sent again right after a success: %d → %d jobs", before, after)
	}
}

// A device that is gone does not keep an agent update open; the update is
// sent again when it is back.
func TestAgentUpgradeOffline(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	storeVersions(s, "0.3.4", "0.3.5")
	now := time.Now().Unix()
	s.started = now - 3600
	add := func(id string, seen int64) *Agent {
		a := &Agent{ID: id, Name: id, Status: StatusActive, CoreVersion: "0.3.4", DesiredCore: "0.3.5", Protocol: 5, LastSeen: seen,
			Facts: proto.Facts{OS: "linux", Arch: "amd64"}}
		s.st.st.Agents[id] = a
		return a
	}
	open := func(id string) int {
		n := 0
		for _, j := range s.st.st.Jobs {
			if j.AgentID == id && j.Type == proto.CmdCoreUpdate && !j.done() {
				n++
			}
		}
		return n
	}
	tick := func() { s.st.mu.Unlock(); s.schedulerTick(); s.st.mu.Lock() }
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	add("a_off", now-3600)
	gone := add("a_gone", now)
	busy := add("a_busy", now)
	tick()
	if open("a_off") != 0 || open("a_gone") != 1 || open("a_busy") != 1 {
		t.Fatalf("jobs: offline %d, online %d and %d", open("a_off"), open("a_gone"), open("a_busy"))
	}
	for _, j := range s.st.st.Jobs {
		if j.AgentID == "a_busy" {
			j.Status, j.Started = JobRunning, now
		}
	}
	gone.LastSeen, busy.LastSeen = now-200, now-200
	tick()
	if open("a_gone") != 0 || open("a_busy") != 1 {
		t.Errorf("offline 200 s: never picked up %d open, under way %d open", open("a_gone"), open("a_busy"))
	}
	busy.LastSeen = now - updateOffline
	s.started = now
	tick()
	if open("a_busy") != 1 {
		t.Error("ended right after a start of the master")
	}
	s.started = now - 3600
	tick()
	if open("a_busy") != 0 {
		t.Error("an update under way is still open after 5 minutes offline")
	}
	gone.LastSeen = time.Now().Unix()
	tick()
	if open("a_gone") != 1 {
		t.Error("no update when the device is back")
	}
}

// A device that is back with an agent update waiting gets the update first;
// the check is sent once the new version reports.
func TestAgentUpgradeBeforeCheck(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	storeVersions(s, "0.3.4", "0.3.5")
	now := time.Now().Unix()
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.st.st.CheckRoundAt = now
	a := &Agent{ID: "a_1", Name: "vpn", Status: StatusActive, CoreVersion: "0.3.4", DesiredCore: "0.3.5", Protocol: 5, LastSeen: now,
		Facts:    proto.Facts{OS: "linux", Arch: "amd64"},
		Features: []proto.FeatureInfo{{Name: "updates", Actions: []proto.ActionSpec{{Name: "check", Timeout: 60}}}},
		StateAt:  map[string]int64{"updates": now - 9000}}
	s.st.st.Agents[a.ID] = a
	s.wantCheck(a.ID) // just booted
	var core *Job
	tick := func() (checks int) {
		s.st.mu.Unlock()
		s.schedulerTick()
		s.st.mu.Lock()
		for _, j := range s.st.st.Jobs {
			if j.Type == proto.CmdCoreUpdate {
				core = j
			} else if j.Action == "check" {
				checks++
			}
		}
		return
	}
	if n := tick(); core == nil || n != 0 {
		t.Fatalf("update sent: %v, checks sent with it: %d", core != nil, n)
	}
	core.Status = JobRunning
	s.st.st.CheckRoundAt = 0 // a round during the update is not missed either
	if n := tick(); n != 0 {
		t.Errorf("%d checks during the update", n)
	}
	core.Status, core.Finished = JobSuccess, time.Now().Unix()
	if n := tick(); n != 0 {
		t.Errorf("%d checks before the restart", n)
	}
	a.CoreVersion, a.DesiredCore = "0.3.5", ""
	if n := tick(); n != 1 {
		t.Errorf("%d checks after the update, want 1", n)
	}
}
