package master

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFoldsPerUser(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.st.st.Groups = []*Group{{ID: "g_one", Name: "One"}, {ID: "g_two", Name: "Two"}}
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcdef"}`)
	ro := newUIClient(t, srv.URL)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcdef"}`)

	if code, body := c.do("POST", "/api/ui/account/folds", `{"page":"cards","folded":["g_one","","g_gone","g_one"]}`); code != 200 || !strings.Contains(body, `"cards":["g_one",""]`) {
		t.Fatalf("save: %d %s", code, body)
	}
	if code, _ := ro.do("POST", "/api/ui/account/folds", `{"page":"list","folded":["g_two"]}`); code != 200 {
		t.Fatalf("read-only user saves own folds: %d", code)
	}
	if code, _ := c.do("POST", "/api/ui/account/folds", `{"page":"network","folded":[]}`); code != 400 {
		t.Errorf("unknown page: %d", code)
	}
	if _, body := c.do("GET", "/api/ui/session", ""); !strings.Contains(body, `"folds":{"cards":["g_one",""],"list":[]}`) {
		t.Errorf("admin session: %s", body)
	}
	if _, body := ro.do("GET", "/api/ui/session", ""); !strings.Contains(body, `"folds":{"cards":[],"list":["g_two"]}`) {
		t.Errorf("read-only session: %s", body)
	}
	s.st.mu.Lock()
	s.st.st.Groups = s.st.st.Groups[1:]
	s.st.mu.Unlock()
	if _, body := c.do("GET", "/api/ui/session", ""); !strings.Contains(body, `"folds":{"cards":[""],"list":[]}`) {
		t.Errorf("deleted group still folded: %s", body)
	}
}
