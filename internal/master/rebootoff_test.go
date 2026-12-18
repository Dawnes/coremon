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

func TestRebootOffOnDevice(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	feats := []proto.FeatureInfo{{Name: "system", Actions: []proto.ActionSpec{{Name: "reboot", Mutating: true, Timeout: 60}}}}
	for _, x := range []struct {
		id, name string
		off      bool
	}{{"a_1", "web-01", true}, {"a_2", "web-02", false}} {
		s.st.st.Agents[x.id] = &Agent{ID: x.id, Name: x.name, Status: StatusActive, CoreVersion: "0.3.39", Protocol: 5, LastSeen: time.Now().Unix(),
			Features: feats, RebootOff: x.off, State: map[string]json.RawMessage{}, StateAt: map[string]int64{}}
	}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)

	_, body := c.do("POST", "/api/ui/actions", `{"agent_ids":["a_1","a_2"],"feature":"system","action":"reboot","params":{}}`)
	var res struct{ Jobs, Errors []string }
	json.Unmarshal([]byte(body), &res)
	if len(res.Jobs) != 1 || len(res.Errors) != 1 || res.Errors[0] != "web-01: reboot is switched off on the device itself" {
		t.Fatalf("reboot of a selection: %s", body)
	}
	s.st.mu.Lock()
	j := s.openJobOf("a_2", proto.CmdAction)
	none := s.openJobOf("a_1", proto.CmdAction)
	s.st.mu.Unlock()
	if j == nil || none != nil {
		t.Fatal("the allowed device got no reboot job, or the locked one got one")
	}
	if _, body := c.do("GET", "/api/ui/agents/a_1", ""); !strings.Contains(body, `"reboot_disabled":true`) {
		t.Fatalf("view: %s", body)
	}
}
