package master

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestContainerCPU(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	old := now.Unix() - 3*daySec
	mk := func(id string) (*Agent, *Service) {
		sv := &Service{ID: "s_" + id + "0000000000", Name: "CPU load", Preset: metricLoad, Method: metricLoad, Limit: 4, Readings: 5, Interval: 60,
			Vals: []valSlot{{T: old - old%rttSlotSec, N: 1, Sum: 2, Min: 2, Max: 2}}}
		a := &Agent{ID: "a_" + id, Name: id, Status: StatusActive, LastSeen: now.Unix(), Checks: &Checks{Services: []*Service{sv}}}
		s.st.st.Agents[a.ID] = a
		return a, sv
	}
	s.st.mu.Lock()
	ct, own := mk("ct")
	vm, load := mk("vm")
	bare := &Agent{ID: "a_new", Name: "new", Status: StatusActive, LastSeen: now.Unix()}
	s.st.st.Agents["a_new"] = bare
	s.st.mu.Unlock()
	s.archiveHistory(now)

	// The load average of the host is far over the limit, the container is calm.
	send := func(a *Agent, pct *float64, at time.Time) {
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		s.metricIntake(a, &proto.Metrics{Samples: []proto.MetricSample{{CPUs: 2, Load1: 12, CPUPct: pct, MemTotal: 4 * gib, MemAvail: 2 * gib}}}, at)
	}
	p := func(v float64) *float64 { return &v }
	send(ct, p(35), now)
	send(vm, nil, now)
	send(bare, p(3), now)
	if own.LimitKind != loadCPU || own.Limit != 90 || own.Readings != 5 || !own.Up || own.Value != 35 || own.Banner != "35% used on 2 cores" || len(own.Vals) != 1 || own.metricUnit() != "% used" {
		t.Errorf("container: %+v", own)
	}
	if load.LimitKind != "" || load.Limit != 4 || load.Value != 6 || load.Fails != 1 || load.metricUnit() != "per core" || vm.OwnCPU {
		t.Errorf("VM: %+v", load)
	}
	for id, want := range map[string]int{ct.ID: 1, vm.ID: 2} {
		_, svcs, err := s.deviceHistory(id, old-daySec, now.Unix()+1)
		for _, h := range svcs {
			if err != nil || len(h.Vals) != want {
				t.Errorf("%s: %d points in the graph, want %d (%v)", id, len(h.Vals), want, err)
			}
		}
	}
	for i := 1; i <= 5; i++ {
		if !own.Up {
			t.Fatalf("down after %d readings", i-1)
		}
		send(ct, p(97), now.Add(time.Duration(i)*time.Minute))
	}
	if own.Up || own.LastError != "97% of the CPU used, more than 90%" {
		t.Errorf("busy container: %+v", own)
	}

	s.st.mu.Lock()
	today, _ := time.Parse(dayLayout, s.repDay(now))
	rep := s.healthOver(today, today.AddDate(0, 0, 1), now)
	s.st.mu.Unlock()
	units := map[string]string{}
	for _, l := range rep.Loads {
		units[l.Name] = l.Load.Unit
	}
	if units["ct"] != "% used" || units["vm"] != "per core" {
		t.Errorf("report units: %v", units)
	}

	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	for _, x := range []struct {
		path, body string
		want       int
	}{
		{"a_new/services", `{"preset":"load"}`, 200},
		{"a_ct/services/" + own.ID, `{"limit":100}`, 400},
		{"a_ct/services/" + own.ID, `{"limit":75}`, 200},
	} {
		if code, b := c.do("POST", "/api/ui/locals/"+x.path, x.body); code != x.want {
			t.Errorf("%s %s: %d %s", x.path, x.body, code, b)
		}
	}
	if own.Limit != 75 || own.LimitKind != loadCPU || !own.Checked {
		t.Errorf("after the change: %+v", own)
	}
	if n := bare.Checks.Services[0]; n.Limit != 90 || n.LimitKind != loadCPU {
		t.Errorf("new check on a container: %+v", n)
	}
	send(ct, p(80), now.Add(10*time.Minute))
	if own.Limit != 75 || own.Fails != 6 {
		t.Errorf("own limit: %+v", own)
	}
	js, _ := json.Marshal(own)
	var back Service
	json.Unmarshal(js, &back)
	if back.ValsFrom == 0 || back.LimitKind != loadCPU {
		t.Errorf("not kept: %s", js)
	}
}
