package master

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestPortChanges(t *testing.T) {
	t0 := time.Now()
	port := &swPort{Index: 7, Name: "7", Type: 6}
	const boot = 100000000 // ticks: long before
	check := func(sec float64, p portNow) *portCheck {
		return &portCheck{at: t0.Add(time.Duration(sec * float64(time.Second))), uptime: boot + uint32(sec*100), ports: map[int]portNow{7: p}}
	}
	tick := func(sec float64) uint32 { return uint32(boot + sec*100) }
	up := func(speed int, changed uint32) portNow { return portNow{Up: true, Speed: speed, Changed: changed} }
	down := func(changed uint32) portNow { return portNow{Changed: changed} }
	off := portNow{Off: true}
	for _, x := range []struct {
		name string
		is   []*portCheck
		want string // seconds after t0 and text of each change
	}{
		{"nothing", []*portCheck{check(0, up(1000, 5)), check(60, up(1000, 5))}, ""},
		{"exact times", []*portCheck{check(0, up(1000, 5)), check(60, down(tick(55))), check(120, up(1000, tick(67)))}, "55 Down|67 Up, 1 Gbit/s, after being down for 12 seconds"},
		{"no times", []*portCheck{check(0, up(100, 0)), check(60, down(0)), check(360, up(100, 0))}, "60 Down|360 Up, 100 Mbit/s, after being down for about 5 minutes"},
		{"was already down", []*portCheck{check(0, down(tick(-3600*3))), check(60, up(2500, tick(40)))}, "40 Up, 2.5 Gbit/s, after being down for 3 hours"},
		{"already down, no times", []*portCheck{check(0, down(0)), check(60, up(1000, 0))}, "60 Up, 1 Gbit/s"},
		{"missed", []*portCheck{check(0, up(1000, 5)), check(60, up(1000, tick(38)))}, "38 Down for less than 38 seconds, up again, 1 Gbit/s"},
		{"missed, just before the check", []*portCheck{check(0, up(1000, 5)), check(60, up(1000, tick(59))), check(120, up(1000, tick(59)))}, "59 Down for less than 1 minute, up again, 1 Gbit/s"},
		{"always says now", []*portCheck{check(0, up(1000, tick(0))), check(60, up(1000, tick(60))), check(120, up(1000, tick(120)))}, ""},
		{"later than now", []*portCheck{check(0, up(1000, tick(1))), check(60, up(1000, tick(61))), check(120, up(1000, tick(122)))}, ""},
		{"up in between", []*portCheck{check(0, down(5)), check(60, down(tick(30)))}, "30 Up briefly, then down again"},
		{"speed", []*portCheck{check(0, up(1000, 5)), check(60, up(100, 5))}, "60 Speed changed from 1 Gbit/s to 100 Mbit/s"},
		{"off and on", []*portCheck{check(0, up(1000, 5)), check(60, off), check(120, off), check(180, up(1000, tick(170)))}, "60 Turned off in the switch|170 Turned on in the switch, up, 1 Gbit/s"},
		{"no answer for a while", []*portCheck{check(0, up(1000, 5)), check(4000, down(tick(100)))}, "100 Down"},
		{"restart", []*portCheck{check(0, up(1000, 5)), {at: t0.Add(200 * time.Second), uptime: 3000, ports: map[int]portNow{7: down(0)}}}, "170 The switch restarted"},
		{"497 days", []*portCheck{{at: t0, uptime: 1<<32 - 3000, ports: map[int]portNow{7: up(1000, 5)}}, {at: t0.Add(time.Minute), uptime: 3000, ports: map[int]portNow{7: up(1000, 5)}}}, ""},
	} {
		var got []string
		var old *portCheck
		for _, c := range x.is {
			for _, e := range c.changes(old, []*swPort{port}) {
				got = append(got, itoa(int(time.Unix(e.Time, 0).Sub(t0.Truncate(time.Second)).Round(time.Second)/time.Second))+" "+e.text())
			}
			old = c
		}
		want := strings.ReplaceAll(x.want, "less than 1 minute", "less than 60 seconds")
		if g := strings.Join(got, "|"); !sameTimes(g, want) {
			t.Errorf("%s: %q, not %q", x.name, g, want)
		}
	}
}

// sameTimes allows a second of rounding.
func sameTimes(a, b string) bool {
	x, y := strings.Split(a, "|"), strings.Split(b, "|")
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		s, text, _ := strings.Cut(x[i], " ")
		s2, text2, _ := strings.Cut(y[i], " ")
		if text != text2 || (s != s2 && s != itoa(atoi(s2)-1) && s != itoa(atoi(s2)+1)) {
			return false
		}
	}
	return true
}

func atoi(s string) (n int) {
	_ = json.Unmarshal([]byte(s), &n)
	return n
}

func TestConnectivity(t *testing.T) {
	s, pve, c, _ := healthHost(t)
	do := func(method, path, body string, want int) string {
		t.Helper()
		code, b := c.do(method, "/api/ui/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
		return b
	}
	oldWaits := connNameWaits
	connNameWaits = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	defer func() { connNameWaits = oldWaits }()
	data := testSwitch()
	learn(data, 1, 1, 2) // pve1 with its guest
	learn(data, 2, 9)
	learn(data, 3, 4, 77)
	data[oidSysUpTime] = uint(5000000)
	f := startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": data}})
	useSwitch(t, f)
	pve.Facts.NIC = &proto.NIC{Iface: "vmbr0", MAC: "02:00:00:00:00:01"}
	pve.Guests.Guests[0].MACs = []string{"02:00:00:00:00:02"}
	s.net.mu.Lock()
	s.net.f.Hosts = map[string]*netHost{"192.0.2.9": {IP: "192.0.2.9", MAC: "02:00:00:00:00:04", Up: true}}
	s.net.mu.Unlock()
	do("POST", "locals", `{"name":"sw-core","address":"192.0.2.2","switch":true}`, 200)
	id := ""
	for k := range s.st.st.Locals {
		id = k
	}
	pve.Via, pve.ViaPort = id, "1"
	do("POST", "locals/"+id+"/snmp", `{"version":"2c","community":"demo"}`, 200)
	idle := func(done func(x snmpState) bool) {
		t.Helper()
		for range 200 {
			s.st.mu.Lock()
			x := s.snmpData(id)
			s.st.mu.Unlock()
			if done(x) && !x.reading && !x.checking {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("the switch was not read")
	}
	idle(func(x snmpState) bool { return x.data != nil })
	at := time.Now()
	check := func() {
		t.Helper()
		at = at.Add(time.Minute)
		s.portCheckTick(at)
		idle(func(x snmpState) bool { return x.asked.Equal(at) })
	}
	type page struct {
		Total    int       `json:"total"`
		Entries  []connRow `json:"entries"`
		Switches map[string]string
		Every    string
		Interval string
		Off      bool
	}
	get := func(q string) (p page) {
		t.Helper()
		if err := json.Unmarshal([]byte(do("GET", "connectivity?"+q, "", 200)), &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	check()
	if p := get(""); p.Total != 0 || p.Every != "every minute" || p.Switches[id] != "sw-core" {
		t.Errorf("first check: %+v", p)
	}
	s.portCheckTick(at.Add(30 * time.Second))
	if x := s.snmpData(id); !x.asked.Equal(at) {
		t.Error("checked too soon")
	}

	data[oidIfOper+".101"], data[oidIfOper+".103"], data[oidIfHigh+".102"], data[oidIfOper+".500"] = 2, 2, uint(100), 2
	check()
	p := get("")
	texts := map[string]connRow{}
	for _, e := range p.Entries {
		texts[e.Port] = e
	}
	if p.Total != 3 || texts["1"].Text != "Down" || texts["1"].DevName != "pve1" || texts["1"].Dev != pve.ID || texts["3"].DevName+texts["3"].MAC+texts["1"].MAC != "" || texts["2"].MAC != "02:00:00:00:00:09" || texts["3"].Alias != "Office" ||
		texts["2"].Text != "Speed changed from 1 Gbit/s to 100 Mbit/s" {
		t.Errorf("changes: %+v", p.Entries)
	}
	if v := s.snmpViewOf(id, maxPortShown); v.Ports[0].Up || v.Ports[1].Speed != 100 {
		t.Errorf("the page of the switch: %+v", v.Ports[:2])
	}
	for q, n := range map[string]int{"kind=down": 2, "kind=speed": 1, "kind=up": 0, "q=office": 1, "q=pve1+down": 1, "q=port+2": 1, "switch=" + id: 3, "switch=l_x": 0, "days=1": 3} {
		if p := get(q); p.Total != n {
			t.Errorf("%s: %d, not %d", q, p.Total, n)
		}
	}
	if b := do("GET", "upcoming", "", 200); !strings.Contains(b, "Switch quick scan (SNMP)") {
		t.Errorf("upcoming: %s", b)
	}

	// Check now: at once, without waiting for the interval.
	s.snmp.mu.Lock()
	s.snmp.m[id].asked = time.Now().Add(-time.Second)
	s.snmp.mu.Unlock()
	data[oidIfOper+".101"] = 1
	if b := do("POST", "connectivity/check", "", 200); b != `{"checked":1,"failed":[]}` {
		t.Errorf("check now: %s", b)
	}
	if p := get("kind=up"); p.Total != 1 || p.Interval != "1 minute" {
		t.Errorf("after check now: %+v", p)
	}
	// Who is on it now: the last full reading is from before.
	now := func(want string) {
		t.Helper()
		got := ""
		for range 200 {
			e := get("kind=up").Entries[0]
			if got = e.Dev + "|" + e.DevName + "|" + e.MAC; got == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("on the port: %q, not %q", got, want)
	}
	now(pve.ID + "|pve1|")
	s.snmp.mu.Lock()
	idx := slices.IndexFunc(s.snmp.m[id].data.Ports, func(p *swPort) bool { return p.Name == "6" })
	empty := len(s.snmp.m[id].data.Ports[idx].MACs) == 0
	s.snmp.mu.Unlock()
	learn(data, 6, 55)
	s.st.mu.Lock()
	s.noteConn(s.st.st.Locals[id], []connEntry{{Time: time.Now().Unix() + 5, Port: "6", Kind: connUp}})
	s.st.mu.Unlock()
	now("||02:00:00:00:00:37")
	lookups := func(want ...string) {
		t.Helper()
		var got []string
		for range 200 {
			got = nil
			s.st.mu.Lock()
			for _, j := range s.st.st.Jobs {
				if j.Type == jobLookup {
					got = append(got, j.Status+" "+j.Result+j.Error)
				}
			}
			s.st.mu.Unlock()
			if slices.Equal(got, want) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Errorf("lookups: %q, not %q", got, want)
	}
	lookups("success pve1", "success 02:00:00:00:00:37")
	look := func(maint *Maintenance) {
		ups := []connEntry{{Switch: id, Port: "7", Kind: connUp}}
		s.st.mu.Lock()
		s.st.st.Locals[id].Maint = maint
		l := s.newLookup(s.st.st.Locals[id], ups)
		s.st.mu.Unlock()
		s.nameConn(id, s.snmp.state(id), ups, l)
	}
	look(nil)
	look(&Maintenance{})
	s.st.st.Locals[id].Maint = nil
	lookups("success pve1", "success 02:00:00:00:00:37", "success nothing found", "cancelled ")
	if p := get("q=00:00:37"); !empty || p.Total != 1 {
		t.Errorf("found by its MAC address: %d", p.Total)
	}
	if err := s.conn.edit(func(l []byte) []byte {
		if strings.Contains(string(l), `:37"`) {
			return []byte("{}")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	b, _ := s.conn.raw()
	if os.WriteFile(s.conn.path, []byte(strings.Replace(string(b), "{}\n", "", 1)), 0o600) != nil {
		t.Fatal("cleaning up")
	}

	s.st.st.Locals[id].Maint = &Maintenance{}
	if b := do("POST", "connectivity/check", "", 200); b != `{"checked":0,"failed":[]}` {
		t.Errorf("check now in maintenance: %s", b)
	}
	s.st.st.Locals[id].Maint = nil
	do("POST", "users", `{"name":"ro","role":"viewer","password":"abcdef"}`, 200)
	ro := newUIClient(t, c.url)
	ro.do("POST", "/api/ui/login", `{"username":"ro","password":"abcdef"}`)
	if code, _ := ro.do("POST", "/api/ui/connectivity/check", ""); code != 403 {
		t.Errorf("check now by a viewer: %d", code)
	}
	if code, _ := ro.do("GET", "/api/ui/connectivity", ""); code != 200 {
		t.Errorf("the log for a viewer: %d", code)
	}
	s.st.st.SNMP[id].Community = "other"
	if b := do("POST", "connectivity/check", "", 200); b != `{"checked":0,"failed":["sw-core"]}` || get("").Total != 4 {
		t.Errorf("no answer: %s", b)
	}
	s.st.st.SNMP[id].Community = "demo"
	at = time.Now()
	s.snmp.mu.Lock()
	s.snmp.m[id].asked = at
	s.snmp.mu.Unlock()

	// Maintenance, no answer and SNMP off: nothing is logged.
	s.st.st.Locals[id].Maint = &Maintenance{}
	s.portCheckTick(at.Add(time.Hour))
	if x := s.snmpData(id); !x.asked.Equal(at) {
		t.Error("checked during maintenance")
	}
	s.st.st.Locals[id].Maint = nil
	for _, body := range []string{`{"lldp":true,"snmp":true,"snmp_min":15}`, `{"lldp":true,"snmp":true,"snmp_min":15,"snmp_port_sec":45}`} {
		do("POST", "settings/lldp", body, 400)
	}
	for _, sec := range []string{"120", "180", "900"} {
		do("POST", "settings/lldp", `{"lldp":true,"snmp":true,"snmp_min":15,"snmp_port_sec":`+sec+`}`, 200)
	}
	do("POST", "settings/lldp", `{"lldp":true,"snmp":true,"snmp_min":15,"snmp_port_sec":600}`, 200)
	s.portCheckTick(at.Add(5 * time.Minute))
	if x := s.snmpData(id); !x.asked.Equal(at) {
		t.Error("the interval is not used")
	}
	do("POST", "settings/lldp", `{"lldp":true,"snmp":false,"snmp_min":15,"snmp_port_sec":30}`, 200)
	s.portCheckTick(at.Add(time.Hour))
	if p := get(""); !p.Off || p.Total != 4 || p.Every != "every 30 seconds" || len(s.snmp.m) != 0 {
		t.Errorf("off: %+v", p)
	}

	// Kept without the switch, in backups, and as long as the audit log.
	do("POST", "locals/"+id+"/delete", `{}`, 200)
	if p := get(""); p.Total != 4 || p.Switches[id] != "sw-core" || p.Entries[0].Name != "sw-core" {
		t.Errorf("after deleting the switch: %+v", p)
	}
	files, _, err := s.snapshot()
	if err != nil || strings.Count(string(files[connFile]), "\n") != 4 {
		t.Errorf("backup: %v %q", err, files[connFile])
	}
	s.conn.append(connEntry{Time: time.Now().Unix() - 400*daySec, Switch: id, Name: "sw-core", Port: "1", Kind: connDown})
	if _, _, n, _ := s.purgePreview(s.st.st.Settings.RetentionDays, time.Now()); n != 1 {
		t.Errorf("%d old entries", n)
	}
	s.purge()
	if b, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, connFile)); strings.Count(string(b), "\n") != 4 {
		t.Errorf("after the cleanup: %s", b)
	}
}
