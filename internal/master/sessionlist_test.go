package master

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionList(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	signIn := func(name, pw string) *uiClient {
		t.Helper()
		c := newUIClient(t, srv.URL)
		if code, b := c.do("POST", "/api/ui/login", `{"username":"`+name+`","password":"`+pw+`"}`); code != 200 {
			t.Fatalf("sign in %s: %d %s", name, code, b)
		}
		return c
	}
	list := func(c *uiClient, path string) (out []sessionView) {
		t.Helper()
		code, b := c.do("GET", path, "")
		if code != 200 || json.Unmarshal([]byte(b), &out) != nil {
			t.Fatalf("list: %d %s", code, b)
		}
		return
	}
	signedIn := func(c *uiClient) bool {
		code, _ := c.do("GET", "/api/ui/account/sessions", "")
		return code == 200
	}
	admin := signIn("admin", strings.TrimSpace(string(pw)))
	admin.do("POST", "/api/ui/users", `{"name":"bob","role":"viewer","password":"secret1"}`)
	bob, bob2, bob3 := signIn("bob", "secret1"), signIn("bob", "secret1"), signIn("bob", "secret1")
	adminSess := list(admin, "/api/ui/account/sessions")
	mine := list(bob, "/api/ui/account/sessions")
	if len(adminSess) != 1 || len(mine) != 3 || !mine[0].Current || mine[1].Current || mine[0].IP != "127.0.0.1" {
		t.Fatalf("lists: %+v %+v", adminSess, mine)
	}
	for h := range s.sess.m {
		for _, x := range mine {
			if x.ID == h {
				t.Error("the list shows the stored fingerprint")
			}
		}
	}

	// Only your own sessions, and no look at those of others.
	if _, b := bob.do("POST", "/api/ui/account/sessions/end", `{"id":"`+adminSess[0].ID+`"}`); !strings.Contains(b, `"ended":0`) || !signedIn(admin) {
		t.Errorf("ended a session of someone else: %s", b)
	}
	s.st.mu.Lock()
	adminID, bobID := s.st.userByName("admin").ID, s.st.userByName("bob").ID
	s.st.mu.Unlock()
	if code, _ := bob.do("GET", "/api/ui/users/"+adminID+"/sessions", ""); code != 403 {
		t.Errorf("read-only user sees the sessions of others: %d", code)
	}
	if code, _ := bob.do("POST", "/api/ui/users/"+adminID+"/sessions/end", `{"all":true}`); code != 403 {
		t.Errorf("read-only user ends the sessions of others: %d", code)
	}
	for _, body := range []string{`{}`, `{"id":"x","all":true}`} {
		if code, _ := bob.do("POST", "/api/ui/account/sessions/end", body); code != 400 {
			t.Errorf("%s: %d", body, code)
		}
	}

	if _, b := bob.do("POST", "/api/ui/account/sessions/end", `{"id":"`+mine[1].ID+`"}`); !strings.Contains(b, `"ended":1`) || signedIn(bob2) == signedIn(bob3) {
		t.Errorf("end one: %s", b)
	}
	bob.do("POST", "/api/ui/account/sessions/end", `{"all":true}`)
	if !signedIn(bob) || signedIn(bob2) || signedIn(bob3) {
		t.Error("end all others")
	}
	if _, b := admin.do("GET", "/api/ui/users", ""); !strings.Contains(b, `"sessions":1`) {
		t.Errorf("no count: %s", b)
	}
	admin.do("POST", "/api/ui/users/"+bobID+"/sessions/end", `{"all":true}`)
	if signedIn(bob) || !signedIn(admin) {
		t.Error("ended by the administrator")
	}
}

func TestSessionLeavesTrustedNetwork(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	// The session was started at from; the request comes from 127.0.0.1.
	use := func(from string, nets ...string) int {
		t.Helper()
		c := newUIClient(t, srv.URL)
		if code, b := c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`); code != 200 {
			t.Fatalf("sign in: %d %s", code, b)
		}
		s.st.mu.Lock()
		s.st.st.Settings.TFATrusted = nets
		s.st.mu.Unlock()
		s.sess.mu.Lock()
		for h, se := range s.sess.m {
			se.ip = from
			s.sess.m[h] = se
		}
		s.sess.mu.Unlock()
		_, b := c.do("GET", "/api/ui/session", "")
		if strings.Contains(b, `"authenticated":true`) {
			return 200
		}
		return 401
	}
	for _, c := range []struct {
		name, from string
		nets       []string
		want       int
	}{
		{"no trusted networks", "192.0.2.5", nil, 200},
		{"between trusted networks", "192.0.2.5", []string{"192.0.2.0/24", "127.0.0.0/8"}, 200},
		{"into a trusted network", "192.0.2.5", []string{"127.0.0.0/8"}, 200},
		{"between untrusted networks", "192.0.2.5", []string{"198.51.100.0/24"}, 200},
		{"out of a trusted network", "192.0.2.5", []string{"192.0.2.0/24"}, 401},
	} {
		if code := use(c.from, c.nets...); code != c.want {
			t.Errorf("%s: %d, want %d", c.name, code, c.want)
		}
	}
	n := 0
	for _, e := range s.audit.list("", "", 100) {
		if e.Action == "session.ended" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d audit entries, want 1", n)
	}
}
