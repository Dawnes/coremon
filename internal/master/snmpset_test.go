package master

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestSNMPSettings(t *testing.T) {
	s, _, c, _ := healthHost(t)
	do := func(path, body string, want int) {
		t.Helper()
		if code, b := c.do("POST", "/api/ui/"+path, body); code != want {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
	}
	data := testSwitch()
	learn(data, 1, 1)
	useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": data}}))
	do("locals", `{"name":"sw-core","address":"192.0.2.2","switch":true}`, 200)
	id := ""
	for k := range s.st.st.Locals {
		id = k
	}
	d := s.st.st.Locals[id]
	view := func() (v snmpView) {
		_, b := c.do("GET", "/api/ui/locals/"+id+"/snmp", "")
		_ = json.Unmarshal([]byte(b), &v)
		return v
	}
	read := func() snmpView {
		t.Helper()
		for range 100 {
			if v := view(); v.ReadAt > 0 && !v.Reading {
				return v
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("the switch was not read")
		return snmpView{}
	}
	nextIn := func(v snmpView) time.Duration { return time.Until(time.Unix(v.NextAt, 0)).Round(time.Minute) }
	due := func(at time.Duration) bool {
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		x := s.snmpData(id)
		return !x.tried.Add(at).Before(s.snmpDue(&x))
	}

	do("locals/"+id+"/snmp", `{"version":"2c","community":"demo"}`, 200)
	if v := read(); v.Off || v.Every != 15 || nextIn(v) != 15*time.Minute {
		t.Errorf("default: %+v", v)
	}
	for _, body := range []string{`{"lldp":true,"snmp":true}`, `{"lldp":true,"snmp":true,"snmp_min":1,"snmp_port_sec":60}`, `{"lldp":true,"snmp":true,"snmp_min":120,"snmp_port_sec":60}`} {
		do("settings/lldp", body, 400)
	}
	do("settings/lldp", `{"lldp":true,"snmp":true,"snmp_min":180,"snmp_port_sec":60}`, 200)
	if v := view(); v.Every != 180 || nextIn(v) != 3*time.Hour || due(3*time.Hour-time.Second) || !due(3*time.Hour) {
		t.Errorf("every 3 hours: %+v", v)
	}
	if _, b := c.do("GET", "/api/ui/upcoming", ""); !strings.Contains(b, "every 3 hours") {
		t.Errorf("upcoming: %s", b)
	}
	// The last reading is used until the next one.
	if f := s.snmpFresh(); f < 3*time.Hour+snmpRetry || f > 4*time.Hour {
		t.Errorf("results are used for %v", f)
	}

	// After a failed reading it tries sooner, but never later than the interval.
	s.snmp.m[id].err = "no answer"
	if v := view(); nextIn(v) != 15*time.Minute {
		t.Errorf("after an error: next in %v", nextIn(v))
	}
	do("settings/lldp", `{"lldp":true,"snmp":true,"snmp_min":5,"snmp_port_sec":60}`, 200)
	if v := view(); nextIn(v) != 5*time.Minute {
		t.Errorf("after an error, every 5 minutes: next in %v", nextIn(v))
	}
	d.Maint = &Maintenance{}
	if v := view(); v.NextAt != 0 {
		t.Error("a next reading during maintenance")
	}
	d.Maint = nil

	do("settings/lldp", `{"lldp":true,"snmp":false,"snmp_min":5,"snmp_port_sec":60}`, 200)
	if v := view(); !v.Off || !v.Set || len(v.Ports) != 0 || v.ReadAt != 0 || v.NextAt != 0 {
		t.Errorf("off: %+v", v)
	}
	s.snmpTick(time.Now().Add(time.Hour))
	if len(s.snmp.m) != 0 {
		t.Error("read a switch while SNMP is off")
	}
	do("locals/"+id+"/snmp/read", `{}`, 409)
	do("locals/"+id+"/snmp", `{"version":"2c","community":"demo","test":true}`, 409)
	if _, b := c.do("GET", "/api/ui/network/switches", ""); !strings.Contains(b, `"off":true`) || strings.Contains(b, `"ports"`) {
		t.Errorf("switchports: %s", b)
	}
	if _, b := c.do("GET", "/api/ui/upcoming", ""); strings.Contains(b, "SNMP") {
		t.Errorf("upcoming while off: %s", b)
	}
	if s.st.st.SNMP[id] == nil || s.st.st.SNMP[id].Community != "demo" {
		t.Error("the settings of the switch are gone")
	}
	do("settings/lldp", `{"lldp":true,"snmp":true,"snmp_min":1440,"snmp_port_sec":60}`, 200)
	s.snmpTick(time.Now())
	if v := read(); len(v.Ports) == 0 || nextIn(v) != 24*time.Hour {
		t.Errorf("on again: %+v", v)
	}
	for min, want := range map[int]string{5: "every 5 minutes", 60: "every hour", 720: "every 12 hours"} {
		if got := everyText(min); got != want {
			t.Errorf("%d: %q", min, got)
		}
	}
}
