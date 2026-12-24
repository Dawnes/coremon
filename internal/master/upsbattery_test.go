package master

import (
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

func TestUPSBattery(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	ups := &Service{ID: "s_ups", Name: "UPS", Preset: "ups", Method: probe.MethodNUT, UPS: "apc", Port: 3493, Interval: 60, Timeout: 5, Retries: 2}
	d := &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "10.77.0.8", PingMode: pingRemoved}}
	s.st.mu.Lock()
	s.st.st.Locals["l_nas"] = d
	s.st.mu.Unlock()
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	const base = "/api/ui/locals/l_nas/services"
	add := func(want int, text string) {
		t.Helper()
		if code, b := c.do("POST", base, `{"preset":"ups_battery","readings":9}`); code != want || !strings.Contains(b, text) {
			t.Fatalf("add: %d %s", code, b)
		}
	}
	at := time.Now()
	charge := -1.0 // -1: no answer, -2: no percentage
	check := func() {
		t.Helper()
		at = at.Add(time.Minute)
		o := probe.Outcome{UPS: &proto.UPSInfo{Status: "OL", Charge: &charge}}
		if charge == -1 {
			o = probe.Outcome{Failed: probe.StepUPS, Err: errors.New("gone")}
		} else if charge == -2 {
			o.UPS.Charge = nil
		}
		s.st.mu.Lock()
		s.loc.mu.Lock()
		s.recordService(ups, o, at)
		s.loc.mu.Unlock()
		s.noteBattery(&d.Checks, ups, at)
		s.st.mu.Unlock()
	}
	view := func() serviceView {
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		l := s.localDeviceView(d, true).Local
		return l.Services[len(l.Services)-1]
	}
	cond := func() *ntfCond {
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		m := s.notifyConds(at, true)
		if x := m["service:l_nas"]; x.Down {
			t.Errorf("counted as a service: %+v", x)
		}
		return m["ups:l_nas"]
	}

	add(400, "UPS service")
	s.st.mu.Lock()
	d.Services = []*Service{ups}
	s.st.mu.Unlock()
	add(409, "no battery percentage")
	charge = -2
	check()
	add(409, "no battery percentage")
	charge = 80
	check()
	add(200, `"value":80`)
	add(409, "already watches")
	bat := d.Services[1]
	if bat.Limit != 50 || bat.Readings != 1 || !bat.Up || bat.Port != 0 || bat.Name != "UPS battery" {
		t.Fatalf("defaults: %+v", bat)
	}
	bat.LastCheck, bat.Vals = 0, nil

	charge = 50
	check()
	if v := view(); !v.Up || !v.Metric || v.Unit != "% charged" || len(v.Vals) != 1 || cond().Down {
		t.Errorf("at the limit: %+v", v)
	}
	charge = 48
	check()
	u := cond()
	if v := view(); v.Up || !v.Checked || v.LastError != "the battery is at 48%, less than 50%" || !ups.Up {
		t.Errorf("below the limit: %+v", v)
	}
	if !u.Down || u.stateTitle() != "UPS on nas: battery below 50%" || u.Detail != "On mains power · charge 48%." || u.Sev != sevCritical || u.Since != at.Unix() {
		t.Errorf("alert: %+v", u)
	}

	// Without an answer only the UPS is down; the battery is unknown.
	charge = -1
	check()
	if v, u := view(), cond(); !v.Stale || v.Checked || len(u.Items) != 1 || u.Items[0].ID != upsNoAnswer {
		t.Errorf("no answer: %+v, %+v", v, u)
	}
	charge = 60
	check()
	if v := view(); !v.Up || v.Stale || cond().Down {
		t.Errorf("back: %+v", v)
	}

	id := base + "/" + bat.ID
	if code, _ := c.do("POST", id, `{"limit":100}`); code != 400 {
		t.Errorf("limit 100: %d", code)
	}
	if code, _ := c.do("POST", id, `{"limit":70}`); code != 200 || bat.Limit != 70 || len(bat.Vals) == 0 {
		t.Errorf("another limit: %+v", bat)
	}
	if code, _ := c.do("POST", id+"/check", ""); code != 409 {
		t.Errorf("check now: %d", code)
	}
	// Pausing and removing it is always possible, also as the only other service.
	for _, x := range []string{`{"paused":true}`, `{"paused":false}`} {
		if code, b := c.do("POST", id+"/pause", x); code != 200 {
			t.Errorf("pause: %d %s", code, b)
		}
	}
	if code, _ := c.do("POST", base+"/s_ups/pause", `{"paused":true}`); code != 409 {
		t.Errorf("the battery counts as a check: %d", code)
	}
	if code, _ := c.do("POST", id+"/delete", ""); code != 200 || len(d.Services) != 1 {
		t.Errorf("delete: %d", code)
	}

	// It follows the UPS: another UPS starts it over, without a UPS it is gone.
	add(200, "")
	bat = d.Services[1]
	if code, _ := c.do("POST", base+"/s_ups", `{"ups":"second"}`); code != 200 || bat.Checked || bat.Vals != nil || !view().Stale {
		t.Errorf("another UPS: %+v", bat)
	}
	if code, _ := c.do("POST", base+"/s_ups", `{"preset":"ssh"}`); code != 200 || len(d.Services) != 1 {
		t.Errorf("UPS changed into SSH: %d services", len(d.Services))
	}
	s.st.mu.Lock()
	ups.Method, ups.UPS, ups.UPSNow = probe.MethodNUT, "apc", &proto.UPSInfo{Status: "OL", Charge: upsVal(90)}
	d.PingMode = ""
	s.st.mu.Unlock()
	add(200, "")
	if code, _ := c.do("POST", base+"/s_ups/delete", ""); code != 200 || len(d.Services) != 0 {
		t.Errorf("UPS removed: %d services left", len(d.Services))
	}
}
