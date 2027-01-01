package master

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestReportOutagesAndServices(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	web := &Service{ID: "s1", Name: "Web", Checked: true, Up: true}
	l := &LocalDevice{ID: "l_1", Name: "nas", Checks: Checks{Checked: true, Up: true, Services: []*Service{web}}}
	s.st.mu.Lock()
	s.st.st.Locals["l_1"] = l
	s.st.mu.Unlock()
	s.tickUptime(now, 60)
	l.Up, l.Since, web.Up = false, now.Unix()-120, false
	s.tickUptime(now, 60)
	s.tickUptime(now, 60) // still the same outage
	l.Maint = &Maintenance{}
	s.tickUptime(now, 60) // not counted
	l.Maint, l.Up, web.Up = nil, true, true
	s.tickUptime(now, 60)
	s.st.mu.Lock()
	c := s.rep.f.Devices["l_1"].Days[s.repDay(now)]
	s.st.mu.Unlock()
	if c.Up != 120 || c.Down != 120 || c.Outs != 1 || c.Long != 120 || c.SvcUp != 120 || c.SvcDown != 120 || c.SvcOuts != 1 {
		t.Fatalf("counters %+v", c)
	}
}

func TestReportOnlyAddedMetrics(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	const g = 1 << 30
	m := &proto.Metrics{Samples: []proto.MetricSample{{CPUs: 2, Load1: 1, MemTotal: 8 * g, MemAvail: 4 * g,
		Disks: []proto.DiskUse{{Mount: "/", Size: 100 * g, Free: 15 * g, Avail: 15 * g}, {Mount: "/var", Size: 100 * g, Free: 50 * g, Avail: 50 * g}}}}}
	a := &Agent{ID: "a_1", Name: "web-01", Status: StatusActive, LastSeen: now.Unix()}
	b := &Agent{ID: "a_2", Name: "db-01", Status: StatusActive, LastSeen: now.Unix()}
	disk := &Service{ID: "s1", Name: "Root", Method: metricDisk, Mount: "/", LimitKind: diskFree, Limit: 1, Readings: 3}
	a.Checks = &Checks{Services: []*Service{disk}}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	s.st.st.Agents["a_1"], s.st.st.Agents["a_2"] = a, b
	s.metricIntake(a, m, now)
	s.metricIntake(b, m, now)
	day := s.repDay(now)
	v := s.rep.f.Devices["a_1"].Days[day].Vals
	if len(v) != 1 || v["disk:/"] == nil || v["disk:/"].Last != 85 {
		t.Fatalf("kept %+v", v)
	}
	if s.rep.f.Devices["a_2"] != nil {
		t.Fatal("kept readings of a device without checks")
	}
	today, _ := time.Parse(dayLayout, day)
	s.st.mu.Unlock()
	s.captureOpen(now)
	s.st.mu.Lock()
	rep := s.healthOver(today, today, now)
	if r := rep.Rows; r[0].ID != "a_1" || r[0].Days != "a" || r[0].Why[day][0].Text != "Disk / 85% full" || r[1].Days != "g" || len(rep.Disks) != 1 || rep.Disks[0].Last != 85 {
		t.Fatalf("report %+v %+v %+v", r[0], r[1], rep.Disks)
	}
	prune := func() { s.st.mu.Unlock(); s.pruneReports(); s.st.mu.Lock() }
	disk.Paused = true
	prune()
	if len(s.rep.f.Devices["a_1"].Days[day].Vals) != 1 {
		t.Fatal("a paused check lost its readings")
	}
	a.Checks.Services = nil
	prune()
	if d := s.rep.f.Devices["a_1"]; len(d.Days[day].Vals) != 0 || len(d.Days[day].Why) != 0 || len(d.Keys) != 0 {
		t.Fatalf("a removed check kept its readings: %+v", d)
	}
	delete(s.st.st.Agents, "a_1")
	prune()
	if s.rep.f.Devices["a_1"] != nil {
		t.Fatal("a deleted device kept its counters")
	}
}

func TestHealthVerdicts(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	ts := now.Unix()
	upd := json.RawMessage(`{"checked_at":1,"reboot_required":true,"packages":[{"name":"openssl","available":"3","security":true}]}`)
	a := &Agent{ID: "a_1", Name: "web-01", Status: StatusActive, LastSeen: ts, State: map[string]json.RawMessage{"updates": upd},
		IgnoredUnits: []string{"b.service"}}
	a.Facts.Health = &proto.Health{FailedCount: 2, Failed: []string{"a.service", "b.service"}}
	s.st.mu.Lock()
	s.st.st.Agents["a_1"] = a
	s.st.st.Jobs = append(s.st.st.Jobs, &Job{ID: "j1", AgentID: "a_1", Type: proto.CmdAction, Status: JobFailed, Finished: ts - 10})
	s.st.mu.Unlock()
	s.rep.f.JobsAt = ts - 60
	s.tickJobs(now)
	s.tickJobs(now) // counted once
	s.captureOpen(now)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	d := s.rep.f.Devices["a_1"]
	if c := d.Days[s.repDay(now)]; c.Jobs != 1 || c.Sec != 1 || !c.Rbt || c.Units != 1 || d.RbtSince != ts || d.SecSince["openssl"] != ts {
		t.Fatalf("captured %+v %+v", c, d)
	}
	day := s.repDay(now)
	texts := func() string {
		var out []string
		for _, r := range d.Days[day].reasons() {
			out = append(out, r.Level+": "+r.Text)
		}
		return strings.Join(out, "; ")
	}
	if r := texts(); r != "amber: 1 system service failed; amber: 1 job failed" {
		t.Fatalf("fresh: %s", r)
	}
	capture := func() { s.st.mu.Unlock(); s.captureOpen(now); s.st.mu.Lock() }
	d.RbtSince, d.SecSince["openssl"] = ts-10*daySec, ts-40*daySec
	capture()
	old := "red: Security updates open for 40 days; amber: 1 system service failed; amber: 1 job failed; amber: Waiting for a reboot for 10 days"
	if r := texts(); r != old {
		t.Fatalf("old: %s", r)
	}
	// Solved later that day: the day keeps its worst, the trend shows the end.
	a.State["updates"] = json.RawMessage(`{"checked_at":2,"packages":[]}`)
	capture()
	if r := texts(); r != old {
		t.Fatalf("after solving: %s", r)
	}
	today, _ := time.Parse(dayLayout, day)
	d.Days[today.AddDate(0, 0, -2).Format(dayLayout)] = &repDay{Sec: 4, Rbt: true, Up: 100}
	d.Days[today.AddDate(0, 0, -1).Format(dayLayout)] = &repDay{Down: 7200, Outs: 1}
	rep := s.healthOver(today.AddDate(0, 0, -3), today.AddDate(0, 0, 3), now)
	if rep.Rows[0].Days != "--rr" {
		t.Fatalf("days %q", rep.Rows[0].Days)
	}
	want := []healthTrend{{Sec: 4, Reboot: 1}, {Sec: 4, Reboot: 1}, {}}
	if len(rep.Trends) != len(want) {
		t.Fatalf("trends %+v", rep.Trends)
	}
	for i, x := range rep.Trends {
		x.Day = ""
		if x != want[i] {
			t.Errorf("trend %d: %+v", i, x)
		}
	}
}

func TestOutageColours(t *testing.T) {
	for _, x := range []struct {
		c    repDay
		want string
	}{
		{repDay{Up: 86400}, ""},
		{repDay{Down: 180, Outs: 1}, levelAmber},
		{repDay{Down: 7200, Outs: 1}, levelRed},
		{repDay{Down: 600, Outs: 5}, levelRed},
	} {
		got := ""
		if r := x.c.reasons(); len(r) > 0 {
			got = r[0].Level
		}
		if got != x.want {
			t.Errorf("%+v: %q", x.c, got)
		}
	}
}
func TestHealthMemoryAndLoad(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	today, _ := time.Parse(dayLayout, s.repDay(now))
	mem := &Service{ID: "s1", Method: metricMem, Limit: 90}
	load := &Service{ID: "s2", Method: metricLoad, Limit: 2}
	s.st.st.Agents["a_1"] = &Agent{ID: "a_1", Name: "calm", Status: StatusActive, Checks: &Checks{Services: []*Service{mem}}}
	s.st.st.Agents["a_2"] = &Agent{ID: "a_2", Name: "busy", Status: StatusActive, Checks: &Checks{Services: []*Service{mem, load}}}
	s.st.st.Agents["a_3"] = &Agent{ID: "a_3", Name: "none", Status: StatusActive}
	for i, k := range []string{today.AddDate(0, 0, -2).Format(dayLayout), today.Format(dayLayout)} {
		s.rep.day("a_1", k).Vals = map[string]*repVal{"memory": {N: 2, Sum: 40, Max: 30}}
		s.rep.day("a_2", k).Vals = map[string]*repVal{"memory": {N: 1, Sum: 20, Max: 20}, "load": {N: 1 + 2*i, Sum: 1 + 5*float64(i), Max: 3}}
	}
	l := s.healthOver(today.AddDate(0, 0, -6), today, now).Loads
	if len(l) != 2 || l[0].Name != "busy" || l[1].Name != "calm" || l[1].Load != nil {
		t.Fatalf("loads %+v", l)
	}
	if u := l[0].Load; u.Avg != 1.75 || u.Max != 3 || u.Limit != 2 || len(u.Days) != 2 || u.Days[1].Avg != 2 {
		t.Errorf("load %+v", u)
	}
	if u := l[1].Memory; u.Avg != 20 || u.Max != 30 {
		t.Errorf("memory %+v", u)
	}
}

func TestFullIn(t *testing.T) {
	x := []float64{-9, -8, -7, -6, -5, -4, -3, -2, -1, 0}
	grow := []float64{71, 72, 73, 74, 75, 76, 77, 78, 79, 80}
	flat := []float64{80, 80, 80.1, 80, 80, 80.2, 80, 80, 80, 80}
	if n := fullIn(x, grow); n != 20 {
		t.Errorf("growing: %d", n)
	}
	if n := fullIn(x, flat); n != 0 {
		t.Errorf("flat: %d", n)
	}
	if n := fullIn(x[:3], grow[:3]); n != 0 {
		t.Errorf("too few days: %d", n)
	}
}

func TestReportsAdminOnly(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	for _, p := range []string{"top?period=last7", "health?period=last30"} {
		for role, want := range map[string]int{RoleViewer: http.StatusForbidden, RoleAdmin: http.StatusOK} {
			s.st.mu.Lock()
			u := &User{ID: "u_" + role, Name: role + "x", Role: role}
			s.st.st.Users = append(s.st.st.Users, u)
			s.st.mu.Unlock()
			w := httptest.NewRecorder()
			r := httptest.NewRequest("GET", "/api/ui/reports/"+p, nil)
			r.Header.Set("X-Coremon", "1")
			r.AddCookie(&http.Cookie{Name: cookieName, Value: s.sess.create(u.ID, "192.0.2.1")})
			s.routes().ServeHTTP(w, r)
			if w.Code != want {
				t.Errorf("%s as %s: %d", p, role, w.Code)
			}
		}
	}
}
