package master

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestLogPages(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas"}
	for i := 0; i < 1100; i++ {
		e := notifyLogEntry{At: now - int64(1100-i)*1800 + 60, Target: "ntfy", Event: "service", Status: "sent", Rule: "Day", Title: fmt.Sprintf("web %d is down", i), Body: "Group: Home."}
		if i%10 == 0 {
			e.Event, e.Dev, e.Target, e.Status, e.Error, e.Body = "ups", "l_nas", "log", "failed", "refused", "On battery"
		}
		s.ntf.logEntry(e)
	}
	type page struct {
		Entries                         []notifyLogEntry
		Page, Pages, Size, Total, Fresh int
		At                              int64
		Names                           map[string]string
		Targets                         []struct{ ID, Name string }
	}
	get := func(q string) page {
		t.Helper()
		w := httptest.NewRecorder()
		s.handleNotifyLog(w, httptest.NewRequest("GET", "/?"+q, nil))
		var p page
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := get("")
	if p.Total != 1000 || p.Pages != 20 || len(p.Entries) != 50 || p.Entries[0].Title != "web 1099 is down" || p.Names["l_nas"] != "nas" || p.At != p.Entries[0].At {
		t.Fatalf("first page: total %d, pages %d, %d rows, %+v", p.Total, p.Pages, len(p.Entries), p.Entries[0])
	}
	if l := p.Targets[len(p.Targets)-1]; l.Name != "Notification log" {
		t.Errorf("endpoints: %+v", p.Targets)
	}
	for q, want := range map[string]int{
		"event=ups": 100, "status=failed&target=log": 100, "dev=l_nas&event=service": 0, "q=REFUSED+battery": 100, "q=battery+home": 0,
		"q=web+1099": 1, "q=day&days=1": 48, "days=7": 336, "q=" + url.QueryEscape("no such text"): 0,
	} {
		if p := get(q); p.Total != want {
			t.Errorf("%s: %d, want %d", q, p.Total, want)
		}
	}
	if p := get("page=99"); p.Page != 20 || len(p.Entries) != 50 || p.Entries[49].Title != "web 100 is down" {
		t.Errorf("past the end: page %d", p.Page)
	}
	if p := get("page=-3&event=ups&until=x&days=-1"); p.Page != 1 || p.Total != 100 {
		t.Errorf("bad values: %+v", p)
	}

	// The second page stays the same while new messages come in.
	before := get(fmt.Sprint("page=2&until=", p.At))
	s.ntf.logEntry(notifyLogEntry{At: now, Event: "service", Status: "sent", Title: "new"})
	after := get(fmt.Sprint("page=2&until=", p.At))
	if after.Fresh != 1 || after.Entries[0].Title != before.Entries[0].Title || after.Entries[0].Title != "web 1049 is down" {
		t.Errorf("page 2 moved: %d fresh, %q then %q", after.Fresh, before.Entries[0].Title, after.Entries[0].Title)
	}
}

func TestAuditPages(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now().Unix()
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas"}
	f, _ := os.Create(s.audit.path)
	for i := 0; i < 120; i++ {
		e := auditEntry{Time: now - int64(120-i)*3600 + 60, Actor: "admin", IP: "10.77.0.9", Action: "login"}
		switch i % 4 {
		case 1:
			e = auditEntry{Time: e.Time, Actor: "agent", Action: "updates.upgrade_all", Agent: "l_nas", Target: "old name"}
		case 2:
			e.Action = "backup.created"
		}
		b, _ := json.Marshal(e)
		f.Write(append(b, '\n'))
	}
	f.Close()
	total := func(q string) (int, int) {
		w := httptest.NewRecorder()
		s.handleAudit(w, httptest.NewRequest("GET", "/?"+q, nil))
		var p struct {
			Entries []auditEntry
			Total   int
		}
		json.Unmarshal(w.Body.Bytes(), &p)
		return p.Total, len(p.Entries)
	}
	for q, want := range map[string][2]int{
		"": {120, 50}, "page=3": {120, 20}, "group=signin": {60, 50}, "group=jobs": {30, 30}, "group=backups&user=ADMIN": {30, 30}, "agent=l_nas": {30, 30},
		"q=nas+upgrade": {30, 30}, "q=10.77.0.9": {90, 50}, "days=1": {24, 24}, "group=network": {0, 0},
	} {
		if n, rows := total(q); n != want[0] || rows != want[1] {
			t.Errorf("%q: %d in total, %d rows, want %v", q, n, rows, want)
		}
	}
	for a, g := range map[string]string{"login.failed": "signin", "password.reset": "users", "device.service_added": "devices", "system.reboot": "jobs", "releases.check": "master", "receiver.paired": "settings"} {
		if auditGroup(a) != g {
			t.Errorf("%s is in %s", a, auditGroup(a))
		}
	}
}

func TestNotifyLogKeepsDevice(t *testing.T) {
	cfg := notifyCfg()
	n := newNotifyState(time.Now())
	n.put(cfg, notifyMsg{Target: "ntfy", Event: "ups", Dev: "l_nas", Title: "x", Sev: sevInfo}, time.Now())
	cfg.Quiet, cfg.QuietSch = true, []QuietSched{{Days: []int{0, 1, 2, 3, 4, 5, 6}}}
	n.put(cfg, notifyMsg{Target: "ntfy", Event: "ups", Dev: "l_nas", Title: "x", Sev: sevInfo}, time.Now())
	if len(n.f.Log) != 1 || n.f.Log[0].Dev != "l_nas" || !strings.Contains(n.f.Log[0].Status, "quiet") {
		t.Errorf("log: %+v", n.f.Log)
	}
}
