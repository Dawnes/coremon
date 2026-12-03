package master

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Heartbeats: added like a service, on any device (also a virtual one, where
// it is the only kind); calls to the secret address count, others are
// answered 403; missed heartbeats and the fail address make it down.
func TestHeartbeats(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcde"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcde"}`)
	_, body := c.do("POST", "/api/ui/locals", `{"name":"nas","address":"10.0.0.5"}`)
	var dv agentView
	json.Unmarshal([]byte(body), &dv)
	base := "/api/ui/locals/" + dv.ID

	for b, want := range map[string]int{
		`{"method":"push","name":"Backup","interval":3600,"grace_pct":10}`: 200,
		`{"method":"push","interval":60}`:                                  400, // under 5 minutes
		`{"method":"push","grace_pct":15}`:                                 400,
		`{"method":"push","ips":["nas.lan"]}`:                              400,
	} {
		if code, out := c.do("POST", base+"/services", b); code != want {
			t.Errorf("%s: %d %s, want %d", b, code, out, want)
		}
	}
	s.st.mu.Lock()
	var hb *Service
	for _, sv := range s.st.st.Locals[dv.ID].Services {
		if sv.isPush() {
			hb = sv
		}
	}
	s.st.mu.Unlock()
	if hb == nil || len(hb.Secret) != 40 || hb.pushGrace() != 360 {
		t.Fatalf("heartbeat: %+v", hb)
	}
	if strings.Contains(body, hb.Secret) {
		t.Fatal("secret in a device view")
	}
	if _, b := c.do("GET", "/api/ui/agents/"+dv.ID, ""); strings.Contains(b, hb.Secret) {
		t.Fatal("secret in the device page")
	}
	// The address: for admins only.
	addr := base + "/services/" + hb.ID + "/push"
	if code, _ := ro.do("GET", addr, ""); code != 403 {
		t.Errorf("read-only user got the address: %d", code)
	}
	var a struct{ Base, Path string }
	_, b := c.do("GET", addr, "")
	json.Unmarshal([]byte(b), &a)
	if a.Path != "/api/push/"+hb.Secret {
		t.Fatalf("address: %s", b)
	}

	call := func(method, path string) int {
		req, _ := http.NewRequest(method, srv.URL+path, nil)
		resp, err := c.hc.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	state := func() (bool, bool, string) {
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		return hb.Checked, hb.Up, hb.LastError
	}
	// Waiting until the first heartbeat, also when its time has passed.
	s.st.mu.Lock()
	s.pushMissed(time.Now().Add(3 * time.Hour))
	s.st.mu.Unlock()
	if ck, _, _ := state(); ck {
		t.Fatal("decided before the first heartbeat")
	}
	if code := call("GET", a.Path); code != 200 {
		t.Fatalf("heartbeat: %d", code)
	}
	if ck, up, _ := state(); !ck || !up {
		t.Fatal("not up after a heartbeat")
	}
	if code := call("POST", "/api/push/"+strings.Repeat("0", 40)); code != 403 {
		t.Errorf("unknown secret: %d", code)
	}
	// Missed: down once the interval and the grace have passed.
	s.st.mu.Lock()
	s.pushMissed(time.Now().Add(3600 * time.Second))
	s.st.mu.Unlock()
	if _, up, _ := state(); !up {
		t.Fatal("down within the grace")
	}
	s.st.mu.Lock()
	s.pushMissed(time.Now().Add(3961 * time.Second))
	s.st.mu.Unlock()
	if _, up, why := state(); up || !strings.HasPrefix(why, "no heartbeat since") {
		t.Fatalf("missed heartbeat: up=%v %q", up, why)
	}
	call("GET", a.Path)
	if code := call("POST", a.Path+"/fail"); code != 200 {
		t.Fatalf("fail: %d", code)
	}
	if _, up, why := state(); up || why != pushFailText {
		t.Fatalf("fail address: up=%v %q", up, why)
	}
	// Only from the device's own address: the test calls come from 127.0.0.1.
	if code, out := c.do("POST", base+"/services/"+hb.ID, `{"only_ip":true}`); code != 200 {
		t.Fatalf("only_ip: %d %s", code, out)
	}
	if code := call("GET", a.Path); code != 403 {
		t.Errorf("call from another address: %d", code)
	}
	if _, b := c.do("GET", "/api/ui/agents/"+dv.ID, ""); !strings.Contains(b, `"refused":"127.0.0.1"`) {
		t.Errorf("refused call not shown: %s", b)
	}
	// A new secret: the old address stops working.
	old := a.Path
	_, b = c.do("POST", base+"/services/"+hb.ID+"/secret", "")
	json.Unmarshal([]byte(b), &a)
	c.do("POST", base+"/services/"+hb.ID, `{"only_ip":false}`)
	if call("GET", old) != 403 || call("GET", a.Path) != 200 {
		t.Error("new secret")
	}
	// Paused: a call is answered but changes nothing.
	c.do("POST", base+"/services/"+hb.ID+"/pause", `{"paused":true}`)
	call("POST", a.Path+"/fail")
	if _, up, _ := state(); !up {
		t.Error("paused heartbeat changed")
	}

	// A virtual device: heartbeats only; with "only from its address" a list is required.
	_, b = c.do("POST", "/api/ui/virtuals", `{"name":"cloud jobs"}`)
	var v VirtualDevice
	json.Unmarshal([]byte(b), &v)
	vb := "/api/ui/locals/" + v.ID + "/services"
	if code, _ := c.do("POST", vb, `{"preset":"ssh"}`); code != 400 {
		t.Errorf("check on a virtual device: %d", code)
	}
	if code, _ := c.do("POST", vb, `{"method":"push","only_ip":true}`); code != 400 {
		t.Errorf("virtual without addresses: %d", code)
	}
	if code, out := c.do("POST", vb, `{"method":"push","only_ip":true,"ips":["127.0.0.0/8"," 192.168.5.9 "]}`); code != 200 {
		t.Fatalf("virtual heartbeat: %d %s", code, out)
	}
	s.st.mu.Lock()
	vs := s.st.st.Virtuals[v.ID].Checks.Services[0]
	ips := strings.Join(vs.IPs, ",")
	s.st.mu.Unlock()
	if ips != "127.0.0.0/8,192.168.5.9" {
		t.Errorf("ips: %s", ips)
	}
	if call("GET", "/api/push/"+vs.Secret) != 200 {
		t.Error("call from an allowed range")
	}
	if _, b := c.do("GET", "/api/ui/overview", ""); !strings.Contains(b, `"svc_ok":1`) {
		t.Errorf("virtual heartbeat not in the overview: %s", b)
	}
	if code, _ := c.do("POST", "/api/ui/locals/"+v.ID+"/pingstate", `{"state":"on"}`); code != 409 {
		t.Errorf("ping on a virtual device: %d", code)
	}
}
