package master

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

func upsVal(v float64) *float64 { return &v }

func fakeUpsd(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				for sc := bufio.NewScanner(c); sc.Scan(); {
					if sc.Text() == "LIST UPS" {
						fmt.Fprint(c, "BEGIN LIST UPS\nUPS apc \"Rack\"\nEND LIST UPS\n")
					} else {
						fmt.Fprint(c, "BEGIN LIST VAR apc\nVAR apc ups.status \"OL\"\nVAR apc battery.runtime \"600\"\nEND LIST VAR apc\n")
					}
				}
			}()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func TestUPSService(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	s.st.mu.Lock()
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "127.0.0.1"}}
	s.st.mu.Unlock()
	srv := httptest.NewTLSServer(s.routes())
	defer srv.Close()
	pw, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "initial-password.txt"))
	c := newUIClient(t, srv.URL)
	c.do("POST", "/api/ui/login", `{"username":"admin","password":"`+strings.TrimSpace(string(pw))+`"}`)
	d := s.st.st.Locals["l_nas"]
	const base = "/api/ui/locals/l_nas/services"

	port := fakeUpsd(t)
	if code, b := c.do("POST", "/api/ui/locals/l_nas/ups", fmt.Sprintf(`{"port":%d}`, port)); code != 200 ||
		!strings.Contains(b, `"name":"apc"`) || !strings.Contains(b, `"text":"On mains power · runtime 10 min"`) || !strings.Contains(b, `"runtime":600`) {
		t.Errorf("list: %d %s", code, b)
	}
	if code, _ := c.do("POST", base, `{"preset":"ups"}`); code != 400 {
		t.Errorf("without a UPS name: %d", code)
	}
	if code, b := c.do("POST", base, `{"preset":"ups","ups":"apc","interval":900,"retries":9}`); code != 200 {
		t.Fatalf("add: %d %s", code, b)
	}
	sv := d.Services[0]
	if sv.Method != probe.MethodNUT || sv.Port != 3493 || sv.MinRuntime != 15 || sv.Interval != 60 || sv.Name != "UPS (NUT)" {
		t.Fatalf("defaults: %+v", sv)
	}
	if code, b := c.do("POST", base, `{"preset":"ups","ups":"other"}`); code != 409 || !strings.Contains(b, "at most one") {
		t.Errorf("a second UPS: %d %s", code, b)
	}

	at := time.Now()
	check := func(failed string, u *proto.UPSInfo) {
		t.Helper()
		at = at.Add(time.Minute)
		o := probe.Outcome{Failed: failed, UPS: u}
		if failed != "" {
			o.Err = errors.New(failed)
		}
		s.st.mu.Lock()
		s.loc.mu.Lock()
		s.recordService(sv, o, at)
		if next := s.loc.next[sv.ID]; !next.Equal(at.Add(time.Minute)) {
			t.Errorf("next check after %s", next.Sub(at))
		}
		s.loc.mu.Unlock()
		s.st.mu.Unlock()
	}
	ok := &proto.UPSInfo{Status: "OL", Charge: upsVal(100), Runtime: upsVal(1800), Load: upsVal(12)}
	check("", ok)
	for i := 1; i <= 3; i++ {
		check(probe.StepMains, ok)
		if sv.Up != (i < 3) {
			t.Errorf("on battery, check %d: up %v", i, sv.Up)
		}
	}
	check("", ok)
	check(probe.StepMains, ok)
	check(probe.StepAlarm, ok)
	if sv.Up {
		t.Error("battery low while on battery: still up")
	}
	check("", ok)
	check(probe.StepUPS, nil)
	if sv.Up || sv.UPSNow != nil {
		t.Error("no answer: still up")
	}
	check("", &proto.UPSInfo{Status: "OL\x07", Charge: upsVal(-3), Runtime: upsVal(1200)})
	if sv.UPSNow.Charge != nil || sv.UPSNow.Status != "OL" {
		t.Errorf("not cleaned: %+v", sv.UPSNow)
	}

	// Another limit keeps the history, another UPS starts over.
	if code, _ := c.do("POST", base+"/"+sv.ID, `{"preset":"ups","min_runtime":0,"port":3500}`); code != 200 || sv.MinRuntime != 0 || sv.Port != 3500 {
		t.Errorf("change: %+v", sv)
	}
	check("", ok)
	if code, _ := c.do("POST", base+"/"+sv.ID, `{"min_runtime":20}`); code != 200 || len(sv.Series[upsRuntime]) == 0 {
		t.Error("another limit removed the history")
	}
	s.st.mu.Lock()
	js, _ := s.checksJSON()
	v := s.localDeviceView(d, true).Local.Services[0]
	d.Probe = "a_probe"
	l := s.probeList("a_probe")
	d.Probe = ""
	s.st.mu.Unlock()
	if p := v.Series[upsRuntime]; len(p) == 0 || p[len(p)-1].Max != 30 || v.UPSNow == nil || v.UPS != "apc" || v.MinRuntime != 20 {
		t.Errorf("view: %+v", v)
	}
	var cd checksData
	json.Unmarshal(js, &cd)
	if r := cd.Devices["l_nas"].Services[sv.ID]; r.UPSNow == nil || len(r.Series[upsLoad]) == 0 {
		t.Errorf("checks.dat: %+v", r)
	}
	if x := l.Checks[1]; x.Kind != "nut" || x.UPS != "apc" || x.MinRun != 20 || x.Interval != 60 {
		t.Errorf("probe list: %+v", x)
	}
	if code, _ := c.do("POST", base+"/"+sv.ID, `{"ups":"second"}`); code != 200 || sv.Series != nil || sv.Checked {
		t.Error("another UPS keeps the old history")
	}
	if code, _ := c.do("POST", base+"/"+sv.ID, `{"preset":"ssh"}`); code != 200 || sv.UPS != "" || sv.Interval != defaultSvcInterval || sv.Port != 22 {
		t.Errorf("to SSH: %+v", sv)
	}
}

func TestUPSHistory(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	sv := &Service{ID: "s_ups", Method: probe.MethodNUT, UPS: "apc", Port: 3493, Series: map[string][]valSlot{}}
	old := (dayOf(now.Unix())-3)*daySec + 7200
	sv.Series[upsCharge] = []valSlot{{T: old, N: 1, Sum: 80, Min: 80, Max: 80}, {T: now.Unix() - 600, N: 1, Sum: 90, Min: 90, Max: 90}}
	s.st.mu.Lock()
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "10.77.0.8", Services: []*Service{sv}}}
	s.st.mu.Unlock()
	s.archiveHistory(now)
	if len(sv.Series[upsCharge]) != 1 {
		t.Errorf("in memory: %+v", sv.Series)
	}
	_, svcs, err := s.deviceHistory("l_nas", old-3600, now.Unix())
	if err != nil || len(svcs["s_ups"].Series[upsCharge]) != 2 || svcs["s_ups"].Series[upsCharge][0].Sum != 80 {
		t.Errorf("history: %v %+v", err, svcs["s_ups"])
	}
}

func TestUPSRemote(t *testing.T) {
	pub, _ := keys(t)
	s := testServer(t, pub, "http://127.0.0.1:1/none", "0.3.0")
	now := time.Now()
	sv := &Service{ID: "s_ups", Name: "UPS", Method: probe.MethodNUT, UPS: "apc", Port: 3493, Interval: 60}
	s.st.mu.Lock()
	s.st.st.Agents["a_p"] = &Agent{ID: "a_p", Name: "probe", Status: StatusActive, LastSeen: now.Unix(), ProbeCap: true, ProbeOn: true}
	s.st.st.Locals["l_nas"] = &LocalDevice{ID: "l_nas", Name: "nas", Checks: Checks{Address: "10.77.0.8", Probe: "a_p", Services: []*Service{sv}}}
	s.probeIntake(s.st.st.Agents["a_p"], &proto.ProbeReport{Results: []proto.ProbeResult{{ID: "s_ups", Error: "the battery is low", Failed: probe.StepAlarm,
		Banner: "On battery · battery low", UPS: &proto.UPSInfo{Status: "OB LB", Runtime: upsVal(120)}}}}, now)
	s.st.mu.Unlock()
	if !sv.Checked || sv.Up || sv.UPSNow == nil || len(sv.Series[upsRuntime]) != 1 || sv.Failed != probe.StepAlarm {
		t.Errorf("result: %+v", sv)
	}

	r := httptest.NewRequest("POST", "/", nil)
	got := make(chan []proto.UPSItem, 1)
	go func() {
		l, _ := s.upsListFrom(r, "a_p", proto.UPSListParams{Address: "10.77.0.8", Port: 3493})
		got <- l
	}()
	for i := 0; ; i++ {
		s.st.mu.Lock()
		j := s.openJobOf("a_p", proto.CmdUPSList)
		if j != nil {
			s.unitLogAnswered(j, proto.Result{OK: true, Data: json.RawMessage(`{"list":[{"name":"apc"}]}`)})
		}
		s.st.mu.Unlock()
		if j != nil {
			break
		}
		if i > 200 {
			t.Fatal("no command for the agent")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if l := <-got; len(l) != 1 || l[0].Name != "apc" {
		t.Errorf("list through the agent: %+v", l)
	}
}
