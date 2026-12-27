package master

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestScanTimes(t *testing.T) {
	s, _, c, _ := healthHost(t)
	get := func() (v struct {
		Full, Quick   scanView
		Switches      int
		Off, Scanning bool
	}) {
		t.Helper()
		_, b := c.do("GET", "/api/ui/snmp/scans", "")
		if err := json.Unmarshal([]byte(b), &v); err != nil {
			t.Fatalf("%v: %s", err, b)
		}
		return v
	}
	useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": testSwitch()}}))
	ids := []string{"l_00000000000000e1", "l_00000000000000e2", "l_00000000000000e3"}
	s.st.mu.Lock()
	s.st.st.SNMP = map[string]*snmpCfg{}
	for i, id := range ids {
		s.st.st.Locals[id] = &LocalDevice{ID: id, Name: "sw" + itoa(i+1), Checks: Checks{Address: "192.0.2." + itoa(i+1)}, wiring: wiring{IsSwitch: true}}
		s.st.st.SNMP[id] = &snmpCfg{Version: "2c", Community: "demo"}
	}
	s.st.st.Locals[ids[2]].Maint = &Maintenance{}
	s.st.mu.Unlock()
	if v := get(); v.Switches != 2 || v.Full.At != 0 || v.Quick.At != 0 || v.Scanning {
		t.Errorf("before the first scan: %+v", v)
	}
	scan := func() {
		t.Helper()
		if code, b := c.do("POST", "/api/ui/snmp/scan", ""); code != 200 {
			t.Fatalf("scan now: %d %s", code, b)
		}
		for range 500 {
			if !get().Scanning {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("the scan does not end")
	}
	scan()
	v := get()
	if v.Full.Switches != 2 || len(v.Full.Failed) != 0 || v.Full.Slowest == "" || v.Full.MS < v.Full.SlowMS || time.Now().Unix()-v.Full.At > 30 || v.Quick.At != 0 {
		t.Errorf("full scan: %+v", v)
	}
	s.snmp.mu.Lock()
	read := s.snmp.m[ids[0]].okAt
	s.snmp.m[ids[1]].okAt = read
	s.snmp.mu.Unlock()
	s.st.mu.Lock()
	if next := s.portNext(read); !next.Equal(read.Add(firstCheckWait)) {
		t.Errorf("the first quick scan is planned %v after the full scan", next.Sub(read))
	}
	s.st.mu.Unlock()
	s.portCheckTick(read.Add(firstCheckWait - time.Second))
	if x := s.snmp.state(ids[0]); !x.asked.IsZero() {
		t.Error("the first quick scan does not wait")
	}
	s.portCheckTick(read.Add(firstCheckWait))
	for range 500 {
		if v = get(); v.Quick.Switches == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v.Quick.Switches != 2 {
		t.Errorf("the first quick scan: %+v", v)
	}
	s.snmp.mu.Lock()
	for _, x := range s.snmp.m {
		x.quick, x.asked = scanTime{}, time.Time{}
	}
	s.snmp.mu.Unlock()
	if c.do("POST", "/api/ui/connectivity/check", ""); get().Quick.Switches != 2 {
		t.Errorf("quick scan: %+v", get())
	}

	// On its schedule it is timed too.
	s.snmp.mu.Lock()
	for _, x := range s.snmp.m {
		x.full, x.tried = scanTime{}, time.Now().Add(-48*time.Hour)
	}
	s.snmp.mu.Unlock()
	s.snmpTick(time.Now())
	for range 500 {
		if v = get(); v.Full.Switches == 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if v.Full.Switches != 2 {
		t.Errorf("scheduled: %+v", v)
	}

	s.st.mu.Lock()
	s.snmp.mu.Lock()
	s.snmp.m[ids[0]].full = newScanTime(time.Now().Add(-9*time.Second), nil)
	s.snmp.m[ids[1]].full = newScanTime(time.Now(), errors.New("no answer"))
	s.snmp.mu.Unlock()
	s.st.mu.Unlock()
	if v := get().Full; v.Switches != 1 || v.Slowest != "sw1" || v.MS < 9000 || len(v.Failed) != 1 || v.Failed[0] != "sw2" {
		t.Errorf("one did not answer: %+v", v)
	}
	s.st.mu.Lock()
	s.st.st.Settings.SNMPOff = true
	s.st.mu.Unlock()
	if code, _ := c.do("POST", "/api/ui/snmp/scan", ""); code != 409 || !get().Off {
		t.Errorf("SNMP off: %d", code)
	}
	c.do("POST", "/api/ui/users", `{"name":"ro","role":"viewer","password":"abcdef"}`)
	ro := newUIClient(t, c.url)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcdef"}`)
	if code, _ := ro.do("POST", "/api/ui/snmp/scan", ""); code != 403 {
		t.Errorf("scan now by a viewer: %d", code)
	}
}

func TestLookupJobs(t *testing.T) {
	s, _, c, _ := healthHost(t)
	s.st.mu.Lock()
	d := &LocalDevice{ID: "l_00000000000000e1", Name: "sw1", wiring: wiring{IsSwitch: true}}
	s.st.st.Locals[d.ID] = d
	s.st.st.Jobs = nil
	s.st.addJob(&Job{ID: "j_update", Type: "action", Status: JobSuccess, Created: time.Now().Unix(), Finished: time.Now().Unix()})
	for range maxLookups + 5 {
		s.lookupState(s.newLookup(d, []connEntry{{Port: "1"}}), JobSuccess)
	}
	n := len(s.st.st.Jobs)
	first := s.st.st.Jobs[0].ID
	l := s.newLookup(d, []connEntry{{Port: "4"}, {Port: "5"}, {Port: "6"}, {Port: "7"}, {Port: "4"}})
	_, _, active := s.deviceViews()
	l.note([]connEntry{{Port: "4", DevName: "console"}, {Port: "5", MAC: "02:00:00:00:00:05"}, {Port: "6"}})
	s.lookupState(l, JobSuccess)
	s.st.mu.Unlock()
	if n != maxLookups+1 || first != "j_update" {
		t.Errorf("%d jobs kept, the first is %s", n, first)
	}
	if active != 0 {
		t.Errorf("counted as %d open jobs of agents", active)
	}
	if want := "port 4: console, port 5: 02:00:00:00:00:05, port 6: several devices, port 7: nothing found"; l.job.Result != want {
		t.Errorf("result %q", l.job.Result)
	}
	var v struct {
		Jobs  []jobEntry
		Names map[string]string
	}
	_, b := c.do("GET", "/api/ui/jobs?limit=5&agent="+d.ID, "")
	if err := json.Unmarshal([]byte(b), &v); err != nil || len(v.Jobs) != 5 || v.Jobs[0].Result != l.job.Result || v.Names[d.ID] != "sw1" {
		t.Errorf("the list: %v %s", err, b)
	}
}
