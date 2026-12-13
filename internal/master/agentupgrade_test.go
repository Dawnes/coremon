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
