package master

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAccountWaitSteps(t *testing.T) {
	for n, want := range map[int]time.Duration{0: 0, 4: 0, 5: time.Minute, 6: 2 * time.Minute, 10: 32 * time.Minute, 11: time.Hour, 40: time.Hour} {
		if got := acctWaitFor(n, false); got != want {
			t.Errorf("%d failures: %v, want %v", n, got, want)
		}
	}
	for n, want := range map[int]time.Duration{4: 0, 5: time.Minute, 6: 2 * time.Minute, 30: 2 * time.Minute} {
		if got := acctWaitFor(n, true); got != want {
			t.Errorf("%d failures, trusted: %v, want %v", n, got, want)
		}
	}
	ss := newSessions()
	now := time.Unix(1_800_000_000, 0)
	for i := 0; i < acctFreeTries; i++ {
		if ok, _ := ss.reserveAccount("bob", false, now); !ok {
			t.Fatalf("free try %d refused", i+1)
		}
	}
	if ok, _ := ss.reserveAccount("bob", false, now.Add(59*time.Second)); ok {
		t.Fatal("a try during the wait was let through")
	}
	ok, prev := ss.reserveAccount("bob", false, now.Add(61*time.Second))
	if !ok || prev.n != acctFreeTries {
		t.Fatal("a try after the wait was refused")
	}
	ss.forgiveAccount("bob", prev)
	if ss.acct["bob"].n != acctFreeTries {
		t.Fatal("forgiving did not undo the count")
	}
	if ok, _ := ss.reserveAccount("bob", false, now.Add(25*time.Hour)); !ok || ss.acct["bob"].n != 1 {
		t.Fatal("the count was not forgotten after 24 hours")
	}
}

func TestLoginKeyIPv6(t *testing.T) {
	if loginKey("2001:db8:1:2::5") != loginKey("2001:db8:1:2:ffff:ee:dd:1") {
		t.Error("addresses of one /64 count apart")
	}
	if loginKey("2001:db8:1:2::5") == loginKey("2001:db8:1:3::5") {
		t.Error("two /64s count as one")
	}
	if loginKey("192.168.5.7") != "192.168.5.7" || loginKey("192.168.5.7") == loginKey("192.168.5.8") {
		t.Error("IPv4 addresses must count one by one")
	}
}

// Rotating addresses does not get past the wait of an account; the wait
// holds even for the right password; coremon-reset -unblock clears it.
func TestAccountWaitOverHTTP(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	pwb, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	pw := strings.TrimSpace(string(pwb))
	login := func(ip, pass string) (int, string) {
		r := httptest.NewRequest("POST", "/api/ui/login", strings.NewReader(sealed(t, s, `{"username":"Admin","password":"`+pass+`"}`)))
		r.Header.Set("X-Coremon", "1")
		r.RemoteAddr = "[" + ip + "]:5000"
		w := httptest.NewRecorder()
		s.handleLogin(w, r)
		return w.Code, strings.TrimSpace(w.Body.String())
	}
	for i := 0; i < acctFreeTries; i++ {
		if code, _ := login("2001:db8:"+string(rune('a'+i))+"::1", "wrong-guess"); code != 401 {
			t.Fatalf("wrong password %d: %d", i+1, code)
		}
	}
	if code, body := login("2001:db8:ff::1", pw); code != 429 || body != tooManyText {
		t.Fatalf("right password during the wait: %d %q", code, body)
	}
	waits := 0
	for _, e := range s.audit.list("", "", 100) {
		if e.Action == "login.backoff" {
			waits++
		}
	}
	if waits != 1 {
		t.Errorf("%d login.backoff entries, want 1", waits)
	}
	if err := RequestUnblock(s.cfg.DataDir, "ADMIN"); err != nil {
		t.Fatal(err)
	}
	s.takeUnblocks()
	if code, body := login("2001:db8:ff::1", pw); code != 200 {
		t.Fatalf("right password after unblock: %d %q", code, body)
	}
	if left, _ := os.ReadDir(filepath.Join(s.cfg.DataDir, unblockDirName)); len(left) != 0 {
		t.Error("the unblock request was not removed")
	}
}

// From a trusted network the wait is at most 2 minutes, only while trusted
// networks are in use for 2FA, and never for "never trust" addresses.
func TestAccountWaitTrusted(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.sess.acct["admin"] = &acctWait{n: 9, last: time.Now().Add(-3 * time.Minute).Unix()}
	try := func(ip string) int {
		r := httptest.NewRequest("POST", "/api/ui/login", strings.NewReader(sealed(t, s, `{"username":"admin","password":"wrong-guess"}`)))
		r.Header.Set("X-Coremon", "1")
		r.RemoteAddr = ip + ":5000"
		w := httptest.NewRecorder()
		s.handleLogin(w, r)
		return w.Code
	}
	set := func(mode string, never []string) {
		s.st.mu.Lock()
		s.st.st.Settings.TFAMode, s.st.st.Settings.TFATrusted, s.st.st.Settings.TFANever = mode, []string{"10.77.0.0/24"}, never
		s.st.mu.Unlock()
	}
	set(tfaAlways, nil)
	if code := try("10.77.0.5"); code != 429 {
		t.Fatalf("2FA always: trusted list ignored, want 429, got %d", code)
	}
	set(tfaUntrusted, []string{"10.77.0.9/32"})
	if code := try("10.77.0.9"); code != 429 {
		t.Fatalf("never trust: want 429, got %d", code)
	}
	if code := try("10.77.0.5"); code != 401 {
		t.Fatalf("trusted network after 3 minutes: want the password checked (401), got %d", code)
	}
}

// Wrong current passwords in My Account wait like failed sign-ins, and an
// administrator cannot go around it through the Users page.
func TestWrongCurrentPasswordWaits(t *testing.T) {
	s, _, admin, _ := healthHost(t)
	if code, body := admin.do("POST", "/api/ui/users", `{"name":"bob","role":"viewer","password":"abcdef"}`); code != 200 {
		t.Fatal(code, body)
	}
	bob := newUIClient(t, admin.url)
	if code, _ := bob.do("POST", "/api/ui/login", `{"username":"bob","password":"abcdef"}`); code != 200 {
		t.Fatal(code)
	}
	for i := range acctFreeTries {
		if code, _ := bob.do("POST", "/api/ui/password", `{"current":"wrong","new":"fghijk"}`); code != 403 {
			t.Fatalf("try %d: %d", i+1, code)
		}
	}
	right := `{"current":"abcdef","new":"fghijk"}`
	if code, body := bob.do("POST", "/api/ui/password", right); code != 429 || body != tooManyText {
		t.Fatalf("right password during the wait: %d %q", code, body)
	}
	if code, _ := newUIClient(t, admin.url).do("POST", "/api/ui/login", `{"username":"bob","password":"abcdef"}`); code != 200 {
		t.Errorf("signing in must not wait for it: %d", code)
	}
	wrong, waits := 0, 0
	for _, e := range s.audit.list("", "", 100) {
		switch e.Action {
		case "password.wrong":
			wrong++
		case "password.backoff":
			waits++
		}
	}
	if wrong != acctFreeTries || waits != 1 {
		t.Errorf("audit log: %d wrong, %d waits", wrong, waits)
	}
	if err := RequestUnblock(s.cfg.DataDir, "bob"); err != nil {
		t.Fatal(err)
	}
	s.takeUnblocks()
	if code, body := bob.do("POST", "/api/ui/password", right); code != 200 {
		t.Errorf("after unblock: %d %q", code, body)
	}

	s.st.mu.Lock()
	id := s.st.userByName("admin").ID
	hash := s.st.userByID(id).PasswordHash
	s.st.mu.Unlock()
	if code, _ := admin.do("POST", "/api/ui/users/"+id, `{"password":"another1"}`); code != 409 {
		t.Errorf("own password through Users: %d, want 409", code)
	}
	s.st.mu.Lock()
	if s.st.userByID(id).PasswordHash != hash {
		t.Error("the own password was changed without the current one")
	}
	s.st.mu.Unlock()
}
