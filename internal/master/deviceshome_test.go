package master

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The page the Devices menu opens on: Cards by default, List when chosen in
// History & display; the session tells the website.
func TestDevicesHome(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	if _, body := c.do("GET", "/api/ui/session", ""); !strings.Contains(body, `"devices_home":"cards"`) {
		t.Errorf("default: %s", body)
	}
	s.st.mu.Lock()
	set := s.st.st.Settings
	s.st.mu.Unlock()
	save := func(home string) (int, string) {
		return c.do("POST", "/api/ui/settings/history", fmt.Sprintf(`{"retention_days":%d,"check_history_days":%d,"devices_home":%q}`, set.RetentionDays, set.CheckHistDays, home))
	}
	if code, _ := save("map"); code != 400 {
		t.Errorf("unknown page accepted: %d", code)
	}
	if code, body := save("list"); code != 200 {
		t.Fatalf("save list: %d %s", code, body)
	}
	if _, body := c.do("GET", "/api/ui/session", ""); !strings.Contains(body, `"devices_home":"list"`) {
		t.Errorf("after list: %s", body)
	}
	if e := s.audit.list("", "", 1); len(e) == 0 || !strings.Contains(e[0].Detail, "devices-opens-on=list") {
		t.Errorf("audit: %+v", e)
	}
	if code, _ := save("cards"); code != 200 || s.st.st.Settings.DevicesHome != "" {
		t.Errorf("back to cards: %d %q", code, s.st.st.Settings.DevicesHome)
	}
}
