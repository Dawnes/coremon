package master

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Final days go to the day files and out of memory; the window the website
// asks for comes back from both, in buckets of at most one per pixel.
func TestCheckHistory(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	today := dayOf(now.Unix())
	start := (today - 4) * daySec
	sv := &Service{ID: "s_0123456789abcdef", Name: "IPP", Port: 631, Interval: 300, Retries: 3, Timeout: 5}
	d := &LocalDevice{ID: "l_0123456789abcdef", Name: "printer", Checks: Checks{Address: "10.0.0.7", Services: []*Service{sv}}}
	// One quarter hour and one five-minute slot per hour, from 4 days ago until now.
	hours := 0
	for t0 := start; t0 <= now.Unix(); t0 += 3600 {
		d.Hist = append(d.Hist, histSlot{T: t0, OK: 3, N: 4})
		d.RTT = append(d.RTT, rttSlot{T: t0, N: 2, Sum: 4000, Min: 1000, Max: 3000})
		sv.Hist = append(sv.Hist, histSlot{T: t0, OK: 1, N: 1})
		sv.Vals = append(sv.Vals, valSlot{T: t0, N: 1, Sum: 50, Min: 50, Max: 50})
		hours++
	}
	s.st.mu.Lock()
	s.st.st.Locals[d.ID] = d
	s.st.mu.Unlock()

	s.archiveHistory(now)
	for day := today - 4; day <= today; day++ {
		if done := s.dayDone(day); done != (day <= today-2) {
			t.Errorf("day %s done=%v", dayName(day), done)
		}
	}
	if len(d.Hist) != hours-72 || dayOf(d.Hist[0].T) != today-1 || len(sv.Vals) != hours-72 {
		t.Fatalf("memory after archiving: %d of %d slots, first %s", len(d.Hist), hours, dayName(dayOf(d.Hist[0].T)))
	}
	if !s.checksDirty {
		t.Error("archiving must save checks.dat")
	}
	s.archiveHistory(now) // nothing left to do
	if len(d.Hist) != hours-72 {
		t.Fatal("second run changed memory")
	}

	// Everything comes back, from the files and from memory.
	ping, svcs, err := s.deviceHistory(d.ID, start, now.Unix()+1)
	if err != nil || len(ping.Hist) != hours || len(ping.RTT) != hours || len(svcs[sv.ID].Hist) != hours || len(svcs[sv.ID].Vals) != hours {
		t.Fatalf("history: %v, ping %d/%d, service %d/%d of %d", err, len(ping.Hist), len(ping.RTT), len(svcs[sv.ID].Hist), len(svcs[sv.ID].Vals), hours)
	}
	for i := 1; i < len(ping.Hist); i++ {
		if ping.Hist[i].T <= ping.Hist[i-1].T {
			t.Fatal("history out of order")
		}
	}

	// Over the website: 7 days is the default setting.
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	var res struct {
		Days     int                `json:"days"`
		Bar      histWindow         `json:"bar"`
		Graph    histWindow         `json:"graph"`
		Ping     histOut            `json:"ping"`
		Services map[string]histOut `json:"services"`
	}
	get := func(from, to, px int64) {
		t.Helper()
		code, body := c.do("GET", "/api/ui/history/"+d.ID+"?from="+strconv.FormatInt(from, 10)+"&to="+strconv.FormatInt(to, 10)+"&px="+strconv.FormatInt(px, 10), "")
		if code != 200 {
			t.Fatalf("history: %d %s", code, body)
		}
		res.Ping, res.Services = histOut{}, nil
		json.Unmarshal([]byte(body), &res)
	}
	get(start, now.Unix(), 400)
	if res.Days != 7 || res.Graph.BW%rttSlotSec != 0 || res.Bar.BW%histSlotSec != 0 || (res.Graph.To-res.Graph.From)/res.Graph.BW > 401 || (res.Bar.To-res.Bar.From)/res.Bar.BW > 101 {
		t.Fatalf("windows: graph %+v bar %+v", res.Graph, res.Bar)
	}
	n, ok := 0, 0
	for _, h := range res.Ping.Hist {
		n, ok = n+h.N, ok+h.OK
	}
	if n != hours*4 || ok != hours*3 || res.Ping.Uptime != 0.75 {
		t.Fatalf("buckets lose nothing: %d/%d, uptime %v", ok, n, res.Ping.Uptime)
	}
	var rn int
	for _, r := range res.Ping.RTT {
		rn += r.N
		if r.Avg != 2000 || r.Min != 1000 || r.Max != 3000 {
			t.Fatalf("rtt bucket: %+v", r)
		}
	}
	if rn != hours*2 || len(res.Services[sv.ID].Vals) == 0 || res.Services[sv.ID].Vals[0].Avg != 50 {
		t.Fatalf("rtt %d of %d, vals %+v", rn, hours*2, res.Services[sv.ID].Vals)
	}
	// Zoomed in to two hours: every slot.
	get(start+3600, start+3*3600, 800)
	if res.Graph.BW != rttSlotSec || res.Bar.BW != histSlotSec || len(res.Ping.RTT) != 2 {
		t.Fatalf("zoomed in: graph %+v bar %+v rtt %+v", res.Graph, res.Bar, res.Ping.RTT)
	}
	if code, _ := c.do("GET", "/api/ui/history/l_nothere?from=0&to=1&px=100", ""); code != 404 {
		t.Errorf("unknown device: %d", code)
	}

	// A restart: the files stay, memory only has the last days.
	keyPath := filepath.Join(filepath.Dir(s.cfg.DataDir), "signing.pub")
	s.st.mu.Lock()
	s.st.markDirty()
	s.st.writeNow()
	s.st.mu.Unlock()
	s.saveChecks()
	s2, err := New(Config{DataDir: s.cfg.DataDir, SigningKeyPath: keyPath, Version: "0.3.0"})
	if err != nil {
		t.Fatal(err)
	}
	if ping, _, _ := s2.deviceHistory(d.ID, start, now.Unix()+1); len(ping.Hist) != hours {
		t.Fatalf("after a restart: %d of %d", len(ping.Hist), hours)
	}

	// Clean-up: days before the setting go, whole.
	old := today - 20
	os.MkdirAll(s.dayDir(old), 0o700)
	os.WriteFile(filepath.Join(s.dayDir(old), dayDoneName), []byte("x"), 0o600)
	if st := s.histStats(7, now); st["remove"] != 1 || st["stored"] != 4 {
		t.Fatalf("preview: %+v", st)
	}
	if n := s.purgeHistory(7, now); n != 1 || s.dayDone(old) || !s.dayDone(today-4) {
		t.Fatalf("purge removed %d", n)
	}
	if n := s.purgeHistory(3, now); n != 1 || s.dayDone(today-4) || !s.dayDone(today-3) {
		t.Fatalf("purge with 3 days removed %d", n)
	}
}
