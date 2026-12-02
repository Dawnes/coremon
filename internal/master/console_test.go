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

// The remote console: off by default; when on, a line goes to the agent with
// the user's mode, its output comes back as it arrives, and nothing of it is
// a job or in the audit log (only opening the console is).
func TestConsole(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	a := &Agent{ID: "a_web", Name: "web", Status: StatusActive, LastSeen: time.Now().Unix(), CoreVersion: "0.3.25"}
	s.st.st.Agents[a.ID] = a
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)
	open := func(cl *uiClient) (int, string) {
		code, body := cl.do("POST", "/api/ui/agents/a_web/console/open", `{}`)
		var r struct{ Session string }
		json.Unmarshal([]byte(body), &r)
		return code, r.Session
	}

	// Off by default, for everyone; only admins change it.
	if code, _ := open(c); code != 403 {
		t.Fatalf("open while off: %d", code)
	}
	if code, _ := ro.do("POST", "/api/ui/settings/remote", `{"remote_commands":true}`); code != 403 {
		t.Fatalf("read-only user changed the setting: %d", code)
	}
	if code, _ := c.do("POST", "/api/ui/settings/remote", `{"remote_commands":true}`); code != 200 {
		t.Fatal("settings")
	}
	if _, body := c.do("GET", "/api/ui/agents/a_web", ""); !strings.Contains(body, `"console":true`) {
		t.Error("admin sees no console")
	}
	if code, _ := open(ro); code != 403 {
		t.Errorf("read-only user opened a console: %d", code)
	}

	code, ses := open(c)
	if code != 200 || ses == "" {
		t.Fatalf("open: %d", code)
	}
	if all := s.audit.list("a_web", "", 10); len(all) != 1 || all[0].Action != "agent.console" {
		t.Fatalf("audit: %+v", all)
	}
	// Another user cannot use the session.
	if code, _ := ro.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+ses+`","line":"uptime"}`); code != 410 {
		t.Errorf("someone else's session: %d", code)
	}

	// A line: to the agent in the admin mode, output as it comes, then the end.
	_, body := c.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+ses+`","line":"df -h"}`)
	var run struct{ Run string }
	json.Unmarshal([]byte(body), &run)
	if run.Run == "" {
		t.Fatalf("run: %s", body)
	}
	if code, _ := c.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+ses+`","line":"uptime"}`); code != 409 {
		t.Errorf("second line while one runs: %d", code)
	}
	s.st.mu.Lock()
	cmds := s.takeCommands("a_web")
	s.st.mu.Unlock()
	var p proto.ConsoleParams
	if len(cmds) != 1 || cmds[0].Type != proto.CmdConsole || json.Unmarshal(cmds[0].Params, &p) != nil || p.Line != "df -h" || p.Mode != proto.ConsoleFull {
		t.Fatalf("command: %+v", cmds)
	}
	s.outputCore("a_web", proto.OutputBatch{Items: []proto.OutputItem{{CommandID: run.Run, Data: "Filesystem  Size\n/dev/sda1 "}}})
	out := func(from int) map[string]any {
		_, b := c.do("GET", "/api/ui/agents/a_web/console/run/"+run.Run+"?from="+itoa(from), "")
		var m map[string]any
		json.Unmarshal([]byte(b), &m)
		return m
	}
	if m := out(0); m["out"] != "Filesystem  Size\n/dev/sda1 " || m["done"] != false {
		t.Fatalf("first part: %v", m)
	}
	s.outputCore("a_web", proto.OutputBatch{Items: []proto.OutputItem{{CommandID: run.Run, Data: "20G\x1b\n"}}})
	d, _ := json.Marshal(proto.ConsoleEnd{Code: 0, Cwd: "/var/log"})
	s.resultCore("a_web", proto.Result{CommandID: run.Run, OK: true, Data: d}, "127.0.0.1")
	if m := out(27); m["out"] != "20G\n" || m["done"] != true || m["code"] != float64(0) || m["cwd"] != "/var/log" {
		t.Fatalf("end: %v", m)
	}

	// Nothing of it is a job or in the audit log.
	s.st.mu.Lock()
	for _, j := range s.st.st.Jobs {
		if j.AgentID == "a_web" {
			t.Errorf("console line became a job: %+v", j)
		}
	}
	s.st.mu.Unlock()
	if all := s.audit.list("a_web", "", 10); len(all) != 1 {
		t.Errorf("audit has more than the opening: %+v", all)
	}

	// The next line goes with the current directory; stop takes a waiting line back.
	_, body = c.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+ses+`","line":"uptime"}`)
	json.Unmarshal([]byte(body), &run)
	c.do("POST", "/api/ui/agents/a_web/console/stop", `{"session":"`+ses+`"}`)
	if m := out(0); m["done"] != true || m["stopped"] != true {
		t.Errorf("stop before pickup: %v", m)
	}
	s.st.mu.Lock()
	if cmds := s.takeCommands("a_web"); len(cmds) != 0 {
		t.Errorf("stopped line still sent: %+v", cmds)
	}
	s.st.mu.Unlock()
	_, body = c.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+ses+`","line":"ls"}`)
	json.Unmarshal([]byte(body), &run)
	s.st.mu.Lock()
	cmds = s.takeCommands("a_web")
	s.st.mu.Unlock()
	if len(cmds) != 1 || json.Unmarshal(cmds[0].Params, &p) != nil || p.Cwd != "/var/log" {
		t.Fatalf("current directory not sent: %+v", cmds)
	}

	// Read-only users, once allowed: the read-only mode.
	c.do("POST", "/api/ui/settings/remote", `{"remote_commands":true,"remote_readonly":true}`)
	code, rses := open(ro)
	if code != 200 {
		t.Fatalf("read-only open: %d", code)
	}
	ro.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+rses+`","line":"uptime"}`)
	s.st.mu.Lock()
	cmds = s.takeCommands("a_web")
	s.st.mu.Unlock()
	p = proto.ConsoleParams{}
	if len(cmds) != 1 || json.Unmarshal(cmds[0].Params, &p) != nil || p.Mode != proto.ConsoleReadOnly || p.Cwd != "" {
		t.Fatalf("read-only mode: %+v", cmds)
	}
	// Report-only devices refuse; turning remote commands off ends the session.
	a.Status = StatusReportOnly
	if code, _ := open(c); code != 409 {
		t.Errorf("report-only device: %d", code)
	}
	a.Status = StatusActive
	c.do("POST", "/api/ui/settings/remote", `{"remote_commands":false}`)
	if code, _ := c.do("POST", "/api/ui/agents/a_web/console/run", `{"session":"`+ses+`","line":"uptime"}`); code != 410 {
		t.Errorf("session after turning off: %d", code)
	}
	if _, body := c.do("GET", "/api/ui/agents/a_web", ""); !strings.Contains(body, `"console":false`) {
		t.Error("console still offered")
	}
}
