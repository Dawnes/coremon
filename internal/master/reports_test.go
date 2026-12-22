package master

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"
)

func updState(pk ...string) json.RawMessage {
	type p struct {
		Name      string `json:"name"`
		Available string `json:"available"`
	}
	var list []p
	for i := 0; i+1 < len(pk); i += 2 {
		list = append(list, p{pk[i], pk[i+1]})
	}
	b, _ := json.Marshal(map[string]any{"packages": list})
	return b
}

func TestReportCounters(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	s.st.mu.Lock()
	s.st.st.Agents["a_1"] = &Agent{ID: "a_1", Name: "web-01", Status: StatusActive, LastSeen: now.Unix()}
	// The first check is only the starting point.
	s.noteUpdates("a_1", updState("curl", "8.1", "bash", "5.2"), now)
	// curl installed, bash replaced by a newer version (not installed), openssl new.
	s.noteUpdates("a_1", updState("bash", "5.3", "openssl", "3.1"), now)
	s.noteReboot("a_1", now)
	day := s.repDay(now)
	s.st.mu.Unlock()
	s.tickUptime(now, 60)
	s.st.mu.Lock()
	s.st.st.Agents["a_1"].LastSeen = now.Unix() - 3600
	s.st.mu.Unlock()
	s.tickUptime(now, 60)
	c := s.rep.f.Devices["a_1"].Days[day]
	if c.Recv != 2 || c.Inst != 1 || c.Boots != 1 || c.Up != 60 || c.Down != 60 {
		t.Fatalf("counters %+v", c)
	}

	s.rep.f.Devices["a_1"].Days["2000-01-01"] = &repDay{Recv: 9}
	s.rep.save(now)
	s.rep.f = repFile{}
	s.loadReports()
	d := s.rep.f.Devices["a_1"]
	if d == nil || d.Days["2000-01-01"] != nil || d.Days[day].Recv != 2 || !d.Based || len(d.Pending) != 2 {
		t.Fatalf("saved and loaded: %+v", d)
	}

	w := httptest.NewRecorder()
	s.handleTopLists(w, httptest.NewRequest("GET", "/api/ui/reports/top?period=last7", nil))
	var out struct {
		Rows []topRow `json:"rows"`
		To   string   `json:"to"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Rows) != 1 || out.To != day {
		t.Fatalf("top lists: %d %s", w.Code, w.Body)
	}
	if r := out.Rows[0]; !r.Agent || r.Recv != 2 || r.Inst != 1 || r.Boots != 1 || r.Up != 60 || r.Down != 60 || !r.HasData {
		t.Fatalf("row %+v", r)
	}
	w = httptest.NewRecorder()
	s.handleTopLists(w, httptest.NewRequest("GET", "/api/ui/reports/top?from=2026-01-10&to=2026-01-01", nil))
	if w.Code != 400 {
		t.Fatalf("reversed period: %d", w.Code)
	}
}

func TestReportPeriods(t *testing.T) {
	today := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC) // a Wednesday
	for name, want := range map[string][2]string{
		"last7":     {"2026-12-17", "2026-12-23"},
		"week":      {"2026-12-21", "2026-12-23"},
		"lastweek":  {"2026-12-14", "2026-12-20"},
		"month":     {"2026-12-01", "2026-12-23"},
		"lastmonth": {"2026-11-01", "2026-11-30"},
	} {
		f, l, ok := reportPeriod(name, today)
		if !ok || f.Format(dayLayout) != want[0] || l.Format(dayLayout) != want[1] {
			t.Errorf("%s: %s – %s", name, f.Format(dayLayout), l.Format(dayLayout))
		}
	}
}
