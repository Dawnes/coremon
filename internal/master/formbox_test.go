package master

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"coremon/internal/formbox"
)

var passwordForm = regexp.MustCompile(`^/api/ui/(login|password|users(/[^/]+)?)$`)

// sealWith encrypts a form with the answer of /api/ui/key, like the website.
func sealWith(t *testing.T, key, form string) string {
	var k struct{ K, T []byte }
	if err := json.Unmarshal([]byte(key), &k); err != nil {
		t.Errorf("key: %v in %s", err, key)
		return ""
	}
	d, err := formbox.Seal(k.K, k.T, []byte(form))
	if err != nil {
		t.Error(err)
	}
	b, _ := json.Marshal(map[string][]byte{"d": d})
	return string(b)
}

func sealed(t *testing.T, s *Server, form string) string {
	pub, ticket := s.forms.Ticket(time.Now())
	b, _ := json.Marshal(map[string][]byte{"k": pub, "t": ticket})
	return sealWith(t, string(b), form)
}

func TestPasswordForms(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pwb, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	pw := strings.TrimSpace(string(pwb))
	login := `{"username":"admin","password":"` + pw + `"}`
	c := newUIClient(t, srv.URL)

	_, k := c.do("GET", "/api/ui/key", "")
	form := sealWith(t, k, login)
	for _, word := range []string{"username", "password", "admin", pw} {
		if strings.Contains(form, word) {
			t.Errorf("%q can be read in %s", word, form)
		}
	}
	if code, _ := c.plain("POST", "/api/ui/login", form); code != 200 {
		t.Fatalf("sign in: %d", code)
	}
	// The same form from a log is worth nothing.
	if code, _ := newUIClient(t, srv.URL).plain("POST", "/api/ui/login", form); code != 400 {
		t.Errorf("a used form signs in again: %d", code)
	}
	if code, body := c.do("POST", "/api/ui/users", `{"name":"bob","role":"viewer","password":"secret1"}`); code != 200 {
		t.Fatalf("new user: %d %s", code, body)
	}
	id := s.st.userByName("bob").ID
	for path, body := range map[string]string{
		"login":       login,
		"password":    `{"current":"` + pw + `","new":"secret2"}`,
		"users":       `{"name":"eve","role":"admin","password":"secret1"}`,
		"users/" + id: `{"password":"secret2"}`,
	} {
		if code, answer := c.plain("POST", "/api/ui/"+path, body); code != 400 || answer != "reload the page and try again" {
			t.Errorf("%s takes a readable password: %d %s", path, code, answer)
		}
	}
	if code, _ := c.do("POST", "/api/ui/users/"+id, `{"password":"secret3"}`); code != 200 || !checkPassword(s.st.userByID(id).PasswordHash, "secret3") {
		t.Errorf("reset password: %d", code)
	}
	if code, _ := c.do("POST", "/api/ui/password", `{"current":"`+pw+`","new":"€€€€€€"}`); code != 200 {
		t.Errorf("change password: %d", code)
	}
}
