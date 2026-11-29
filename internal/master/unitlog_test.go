package master

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

// Failed services: admins ignore one and fetch its log from the agent; the
// log only goes to the request, the audit log records it.
func TestUnitIgnoreAndLog(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	a := &Agent{ID: "a_web", Name: "web", Status: StatusActive, LastSeen: time.Now().Unix(), CoreVersion: "0.3.21",
		Facts: proto.Facts{Health: &proto.Health{FailedCount: 2, Failed: []string{"kdump.service", "quotaon@srv-devx2ddisk.service"}}}}
	s.st.st.Agents[a.ID] = a
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)

	// Ignore: only a unit that is failed now; read-only users may not.
	if code, _ := ro.do("POST", "/api/ui/agents/a_web/units/ignore", `{"unit":"kdump.service","ignore":true}`); code != 403 {
		t.Errorf("read-only ignore: %d", code)
	}
	if code, _ := c.do("POST", "/api/ui/agents/a_web/units/ignore", `{"unit":"sshd.service","ignore":true}`); code != 409 {
		t.Errorf("ignore a unit that is not failed: %d", code)
	}
	if code, body := c.do("POST", "/api/ui/agents/a_web/units/ignore", `{"unit":"kdump.service","ignore":true}`); code != 200 || !strings.Contains(body, "kdump.service") {
		t.Fatalf("ignore: %d %s", code, body)
	}
	// It stays ignored after it recovered, until watched again.
	a.Facts.Health.Failed, a.Facts.Health.FailedCount = []string{"quotaon@srv-devx2ddisk.service"}, 1
	if _, body := c.do("GET", "/api/ui/agents/a_web", ""); !strings.Contains(body, `"ignored_units":["kdump.service"]`) {
		t.Fatalf("view: %s", body)
	}
	if code, body := c.do("POST", "/api/ui/agents/a_web/units/ignore", `{"unit":"kdump.service","ignore":false}`); code != 200 || strings.Contains(body, "kdump") {
		t.Fatalf("watch again: %d %s", code, body)
	}

	// The log: the agent answers once; read-only users may not ask.
	if code, _ := ro.do("POST", "/api/ui/agents/a_web/units/log", `{"unit":"quotaon@srv-devx2ddisk.service"}`); code != 403 {
		t.Errorf("read-only log: %d", code)
	}
	if code, _ := c.do("POST", "/api/ui/agents/a_web/units/log", `{"unit":"kdump.service"}`); code != 409 {
		t.Errorf("log of a unit that is not failed: %d", code)
	}
	go func() {
		for i := 0; i < 100; i++ {
			time.Sleep(20 * time.Millisecond)
			s.st.mu.Lock()
			j := s.openJobOf("a_web", proto.CmdUnitLog)
			s.st.mu.Unlock()
			if j != nil {
				var p proto.UnitLogParams
				json.Unmarshal(j.Params, &p)
				d, _ := json.Marshal(proto.UnitLog{Unit: p.Unit, Status: "Active: failed", Log: "line 1\nline 2\x1b[31m", Lines: 75})
				s.resultCore("a_web", proto.Result{CommandID: j.ID, OK: true, Data: d}, "127.0.0.1")
				return
			}
		}
	}()
	code, body := c.do("POST", "/api/ui/agents/a_web/units/log", `{"unit":"quotaon@srv-devx2ddisk.service"}`)
	if code != 200 || !strings.Contains(body, `"log":"line 1\nline 2[31m"`) || !strings.Contains(body, `"lines":75`) {
		t.Fatalf("log: %d %s", code, body)
	}
	if all := s.audit.list("a_web", "", 100); len(all) != 3 || all[0].Action != "agent.unit_log" {
		t.Fatalf("audit: %+v", all)
	}
	if b, _ := os.ReadFile(s.st.jobLogPath(s.openJobOrLast(t, "a_web").ID)); len(b) > 0 {
		t.Errorf("the log went into the job output: %q", b)
	}
}

func (s *Server) openJobOrLast(t *testing.T, agentID string) *Job {
	t.Helper()
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	var last *Job
	for _, j := range s.st.st.Jobs {
		if j.AgentID == agentID && j.Type == proto.CmdUnitLog {
			last = j
		}
	}
	if last == nil {
		t.Fatal("no log job")
	}
	return last
}
