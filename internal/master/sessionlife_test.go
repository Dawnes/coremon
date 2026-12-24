package master

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSessionLife(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	first := strings.TrimSpace(string(pw))
	c := newUIClient(t, srv.URL)
	signIn := func(pw string) {
		t.Helper()
		if code, b := c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+pw+`"}`); code != 200 {
			t.Fatalf("sign in: %d %s", code, b)
		}
	}
	age := func(d time.Duration) {
		s.sess.mu.Lock()
		for h, se := range s.sess.m {
			se.start = time.Now().Add(-d).Unix()
			s.sess.m[h] = se
		}
		s.sess.mu.Unlock()
	}
	get := func() int { code, _ := c.do("GET", "/api/ui/settings", ""); return code }

	signIn(first)
	age(11*time.Hour + 59*time.Minute)
	if code := get(); code != 200 {
		t.Fatalf("just under 12 hours: %d", code)
	}
	// Neither using the website nor a new password extends the session.
	if code, b := c.do("POST", "/api/ui/password", `{"current":"`+first+`","new":"second-pass"}`); code != 200 {
		t.Fatalf("password: %d %s", code, b)
	}
	s.sess.mu.Lock()
	for _, se := range s.sess.m {
		if left := se.start + s.sess.life - time.Now().Unix(); left > 60 {
			t.Errorf("extended: %d seconds left", left)
		}
	}
	s.sess.mu.Unlock()
	age(12 * time.Hour)
	if code := get(); code != 401 {
		t.Errorf("after 12 hours: %d", code)
	}

	signIn("second-pass")
	set := func(h int) int {
		code, _ := c.do("POST", "/api/ui/settings/security", `{"session_hours":`+strconv.Itoa(h)+`}`)
		return code
	}
	for _, h := range []int{0, 1, 48, -4} {
		if code := set(h); code != 400 {
			t.Errorf("%d hours: %d", h, code)
		}
	}
	if code := set(24); code != 200 {
		t.Fatalf("24 hours: %d", code)
	}
	if e := s.audit.list("", "", 1); len(e) == 0 || e[0].Detail != "sign out after 24 hours (was 12)" {
		t.Errorf("audit: %+v", e)
	}
	age(23 * time.Hour)
	if code := get(); code != 200 {
		t.Errorf("23 of 24 hours: %d", code)
	}
	age(5 * time.Hour)
	if code := set(4); code != 200 {
		t.Fatalf("4 hours: %d", code)
	}
	if code := get(); code != 401 {
		t.Errorf("a shorter time must end older sessions: %d", code)
	}
}
