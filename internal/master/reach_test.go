package master

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestReachScope(t *testing.T) {
	for ip, want := range map[string]string{"8.8.8.8": "internet", "192.168.5.10": "private", "100.64.1.1": "carrier-grade NAT",
		"169.254.1.1": "link-local", "127.0.0.1": "loopback", "fd00::1": "ULA", "fe80::1": "link-local", "2001:4860::8888": "internet"} {
		if got := addrScope(net.ParseIP(ip)); got != want {
			t.Errorf("%s: %s, want %s", ip, got, want)
		}
	}
}

func TestReachabilitizer(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	s.st.st.Agents["a_web"] = &Agent{ID: "a_web", Name: "web", Status: StatusActive, LastSeen: now, CoreVersion: "0.3.37",
		Facts: proto.Facts{IPs: []string{"192.168.77.10", "192.168.78.10", "fd00:77::10"}}}
	s.st.st.Agents["a_ro"] = &Agent{ID: "a_ro", Name: "ro", Status: StatusActive, LastSeen: now, CoreVersion: "0.3.37", ReportOnly: true,
		Facts: proto.Facts{IPs: []string{"192.168.77.11"}}}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcdef"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcdef"}`)

	if code, _ := ro.do("GET", "/api/ui/reach", ""); code != 403 {
		t.Errorf("read-only page: %d", code)
	}
	code, body := c.do("GET", "/api/ui/reach", "")
	if code != 200 {
		t.Fatalf("page: %d %s", code, body)
	}
	var d struct{ Sources, Destinations []reachEnd }
	json.Unmarshal([]byte(body), &d)
	if len(d.Sources) != 2 || d.Sources[0].ID != "master" || d.Sources[1].ID != "a_web" || len(d.Destinations) != 2 {
		t.Fatalf("lists: %+v", d)
	}
	for _, b := range []string{
		`{"attempt":1,"source":"a_web","addr":"127.0.0.1"}`,
		`{"attempt":1,"source":"a_web","addr":"localhost"}`,
		`{"attempt":1,"source":"a_web","addr":"::1"}`,
		`{"attempt":1,"source":"a_ro","addr":"8.8.8.8"}`,
		`{"attempt":1,"source":"a_web","src_addr":"10.9.9.9","addr":"8.8.8.8"}`,
		`{"attempt":1,"source":"a_web","dest":"a_ro","addr":"8.8.8.8"}`,
		`{"attempt":6,"source":"a_web","addr":"8.8.8.8"}`,
		`{"attempt":1,"source":"a_web","addr":"bad name!"}`,
	} {
		if code, _ := c.do("POST", "/api/ui/reach/ping", b); code < 400 {
			t.Errorf("accepted %s: %d", b, code)
		}
	}
	if code, body := c.do("POST", "/api/ui/reach/ping", `{"attempt":1,"source":"a_web","src_addr":"fd00:77::10","addr":"8.8.8.8"}`); code != 400 || !strings.Contains(body, "the source address is IPv6 but the destination is IPv4") {
		t.Errorf("mixed families: %d %s", code, body)
	}
	s.st.mu.Lock()
	open := s.openJobOf("a_web", proto.CmdNetPing)
	s.st.mu.Unlock()
	if open != nil {
		t.Fatal("a refused request queued a job")
	}
	go func() {
		for n := 0; n < 5; {
			time.Sleep(10 * time.Millisecond)
			s.st.mu.Lock()
			j := s.openJobOf("a_web", proto.CmdNetPing)
			s.st.mu.Unlock()
			if j == nil {
				continue
			}
			var p proto.NetPingParams
			json.Unmarshal(j.Params, &p)
			r := proto.NetPingResult{Addr: "93.184.215.14", Reply: n != 1, Ms: 12.5}
			if p.Source != "192.168.78.10" || p.Target != "example.com" {
				r.Reply = false
			}
			dd, _ := json.Marshal(r)
			s.resultCore("a_web", proto.Result{CommandID: j.ID, OK: true, Data: dd}, "127.0.0.1")
			n++
		}
	}()
	for i := 1; i <= 5; i++ {
		code, body := c.do("POST", "/api/ui/reach/ping", `{"attempt":`+string(rune('0'+i))+`,"source":"a_web","src_addr":"192.168.78.10","addr":"example.com"}`)
		if code != 200 || !strings.Contains(body, `"scope":"internet"`) || strings.Contains(body, `"reply":true`) == (i == 2) {
			t.Fatalf("attempt %d: %d %s", i, code, body)
		}
	}
	for _, j := range s.st.st.Jobs {
		if j.Type == proto.CmdNetPing {
			t.Fatalf("a ping job was kept: %+v", j)
		}
	}
	s.st.mu.Lock()
	s.st.st.Jobs = append(s.st.st.Jobs, &Job{ID: "j_np", AgentID: "a_web", Type: proto.CmdNetPing, Status: JobQueued, Created: now})
	s.st.mu.Unlock()
	for _, u := range []string{"/api/ui/jobs", "/api/ui/agents/a_web"} {
		if _, body := c.do("GET", u, ""); strings.Contains(body, "j_np") {
			t.Errorf("%s shows a ping job", u)
		}
	}
	for _, e := range s.audit.list("", "", 100) {
		if e.Action == "network.reach" {
			t.Fatalf("written to the audit log: %+v", e)
		}
	}
}

func TestReachRDNS(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	old := reachLookupAddr
	defer func() { reachLookupAddr = old }()
	reachLookupAddr = func(_ context.Context, addr string) ([]string, error) {
		if addr == "8.8.8.8" {
			return []string{"dns.google.", "other.example."}, nil
		}
		return nil, errors.New("no PTR")
	}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	if code, body := c.do("POST", "/api/ui/reach/rdns", `{"addr":"8.8.8.8"}`); code != 200 || !strings.Contains(body, `"names":["dns.google","other.example"]`) {
		t.Errorf("found: %d %s", code, body)
	}
	if code, body := c.do("POST", "/api/ui/reach/rdns", `{"addr":"192.0.2.9"}`); code != 200 || !strings.Contains(body, `"names":[]`) {
		t.Errorf("none: %d %s", code, body)
	}
	for _, b := range []string{`{"addr":"127.0.0.1"}`, `{"addr":"example.com"}`} {
		if code, _ := c.do("POST", "/api/ui/reach/rdns", b); code != 400 {
			t.Errorf("%s: %d", b, code)
		}
	}
}
