package master

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	followID  = "l_00000000000000d1"
	followSw  = "l_00000000000000d2"
	followMAC = "02:00:00:00:00:4d"
)

type followSim struct {
	s    *Server
	c    *uiClient
	mu   sync.Mutex
	up   map[string]bool
	arp  map[string]string
	data map[string]any
}

// set: which addresses answer, and the MAC addresses the master sees itself.
func (x *followSim) set(arp map[string]string, up ...string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.arp, x.up = arp, map[string]bool{}
	for _, ip := range up {
		x.up[ip] = true
	}
}

func (x *followSim) list(m map[string]string) {
	x.s.snmp.mu.Lock()
	defer x.s.snmp.mu.Unlock()
	st := x.s.snmp.m[followSw]
	st.addrs, st.addrsAt = m, time.Now()
}

func (x *followSim) addr() string {
	x.s.st.mu.Lock()
	defer x.s.st.mu.Unlock()
	return x.s.st.st.Locals[followID].Address
}

func newFollowSim(t *testing.T) *followSim {
	s, _, c, _ := healthHost(t)
	x := &followSim{s: s, c: c, data: testSwitch()}
	s.pinger = func(_ context.Context, ip net.IP, _ time.Duration) (time.Duration, error) {
		x.mu.Lock()
		defer x.mu.Unlock()
		if x.up[ip.String()] {
			return time.Millisecond, nil
		}
		return 0, errors.New("timeout")
	}
	oldN, oldR, oldW := neighbours, neighReachable, followWaits
	t.Cleanup(func() { neighbours, neighReachable, followWaits = oldN, oldR, oldW })
	neighbours = func() map[string]string {
		x.mu.Lock()
		defer x.mu.Unlock()
		return x.arp
	}
	neighReachable = func(string) bool { return false }
	followWaits = []time.Duration{10 * time.Millisecond, 10 * time.Millisecond}
	s.st.st.Locals = map[string]*LocalDevice{
		followID: {ID: followID, Name: "console", FollowMAC: followMAC, Checks: Checks{Address: "192.0.2.60", Checked: true, Hist: []histSlot{{T: 900, OK: 5, N: 5}}}},
		followSw: {ID: followSw, Name: "router", Checks: Checks{Address: "192.0.2.1"}, wiring: wiring{IsSwitch: true}},
	}
	s.st.st.SNMP = map[string]*snmpCfg{followSw: {Version: "2c", Community: "demo"}}
	s.snmp.m = map[string]*snmpState{followSw: {addr: "192.0.2.1"}}
	useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": x.data}}))
	return x
}

func TestSNMPAddresses(t *testing.T) {
	read := func(data map[string]any) map[string]string {
		t.Helper()
		useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": data}}))
		d, err := (&snmpCfg{Version: "2c", Community: "demo"}).read(context.Background(), "192.0.2.1")
		if err != nil {
			t.Fatal(err)
		}
		return d.Addrs
	}
	data := testSwitch()
	if m := read(data); len(m) != 0 {
		t.Errorf("a switch without a list: %v", m)
	}
	data[oidNeighbor+".5.1.4.192.0.2.61"] = mac(61)
	data[oidNeighbor+".5.2.16.32.1.13.184.0.0.0.0.0.0.0.0.0.0.0.1"] = mac(62)
	if m := read(data); len(m) != 1 || m["192.0.2.61"] != "02:00:00:00:00:3d" {
		t.Errorf("the newer table: %v", m)
	}
	data[oidARP+".5.192.0.2.60"], data[oidARP+".5.192.0.2.1"], data[oidARP+".5.192.0.2.9"] = mac(77), mac(100), []byte{}
	if m := read(data); len(m) != 1 || m["192.0.2.60"] != followMAC {
		t.Errorf("the usual table, without its own address: %v", m)
	}
}

func TestFollowLook(t *testing.T) {
	x := newFollowSim(t)
	const old, new = "192.0.2.60", "192.0.2.74"
	other := "02:00:00:00:00:99"
	for _, k := range []struct {
		what string
		list map[string]string
		arp  map[string]string
		up   []string
		want string
	}{
		{"both listed, the old one answers", map[string]string{old: followMAC, new: followMAC}, nil, []string{old, new}, old},
		{"nobody answers", map[string]string{new: followMAC}, nil, nil, old},
		{"the new address is someone else's", map[string]string{new: followMAC}, map[string]string{new: other}, []string{new}, old},
		{"not listed", map[string]string{new: other}, nil, []string{new}, old},
		{"moved", map[string]string{old: followMAC, new: followMAC}, nil, []string{new}, new},
		{"moved, the old address answers for another device", map[string]string{new: followMAC}, map[string]string{old: other, new: followMAC}, []string{old, new}, new},
		{"the same, but only listed", map[string]string{old: other, new: followMAC}, nil, []string{old, new}, new},
	} {
		d := x.s.st.st.Locals[followID]
		d.Address = old
		x.list(k.list)
		x.set(k.arp, k.up...)
		x.s.followAll()
		if got := x.addr(); got != k.want {
			t.Errorf("%s: at %s", k.what, got)
		}
		if len(d.Hist) != 1 {
			t.Errorf("%s: lost its history", k.what)
		}
	}

	d := x.s.st.st.Locals[followID]
	x.list(map[string]string{new: followMAC})
	x.set(nil, new)
	for what, f := range map[string]func(){
		"maintenance": func() { d.Maint = &Maintenance{} },
		"paused":      func() { d.PingMode = pingPaused },
		"a probe":     func() { d.Probe = "a_00000000000000e1" },
		"a name":      func() { d.Address = "console.example.lan" },
		"SNMP off":    func() { x.s.st.st.Settings.SNMPOff = true },
	} {
		d.Address, d.Maint, d.PingMode, d.Probe, x.s.st.st.Settings.SNMPOff = old, nil, "", "", false
		f()
		x.s.followAll()
		if x.addr() == new {
			t.Errorf("%s: moved", what)
		}
	}
	d.Address, d.Maint, d.PingMode, d.Probe, x.s.st.st.Settings.SNMPOff = old, nil, "", "", false

	// The new address is in use in Coremon.
	x.s.st.st.Locals["l_00000000000000d3"] = &LocalDevice{ID: "l_00000000000000d3", Name: "tv", Checks: Checks{Address: new}}
	x.s.followAll()
	_, b := x.c.do("GET", "/api/ui/overview", "")
	if x.addr() != old || !strings.Contains(b, `"taken":{"ip":"192.0.2.74","id":"l_00000000000000d3","name":"tv"}`) {
		t.Errorf("an address of another device: at %s", x.addr())
	}
	delete(x.s.st.st.Locals, "l_00000000000000d3")
	x.s.followAll()
	_, b = x.c.do("GET", "/api/ui/overview", "")
	if x.addr() != new || strings.Contains(b, `"taken"`) {
		t.Errorf("free again: at %s", x.addr())
	}
	log, _ := os.ReadFile(filepath.Join(x.s.cfg.DataDir, "audit.jsonl"))
	if !strings.Contains(string(log), "address 192.0.2.60 → 192.0.2.74 (followed MAC address)") {
		t.Error("not in the audit log")
	}

	// From the network scan.
	x.list(nil)
	x.set(nil, old)
	x.s.net.mu.Lock()
	x.s.net.f.Hosts = map[string]*netHost{old: {IP: old, MAC: followMAC, Up: true}, "192.0.2.80": {IP: "192.0.2.80", MAC: followMAC}}
	x.s.net.mu.Unlock()
	x.s.followAll()
	if x.addr() != old {
		t.Errorf("after a scan: at %s", x.addr())
	}
}

func TestFollowPortUp(t *testing.T) {
	x := newFollowSim(t)
	d := x.s.st.st.Locals[followID]
	x.s.noteSeen(followSw, &swData{Ports: []*swPort{{Name: "3", MACs: []string{followMAC}}, {Name: "4"}}})
	x.s.noteSeen(followSw, &swData{Ports: []*swPort{{Name: "3"}, {Name: "4"}}}) // off for a while
	x.list(map[string]string{"192.0.2.60": followMAC, "192.0.2.9": "02:00:00:00:00:09"})
	x.data[oidARP+".5.192.0.2.74"] = mac(77)
	x.set(nil, "192.0.2.74")
	port := func(p, kind string) bool {
		t.Helper()
		x.s.st.mu.Lock()
		x.s.followPorts(followSw, []connEntry{{Port: p, Kind: kind}})
		x.s.st.mu.Unlock()
		x.s.follow.mu.Lock()
		started := x.s.follow.waiting[followID]
		x.s.follow.mu.Unlock()
		for range 200 {
			x.s.follow.mu.Lock()
			busy := x.s.follow.waiting[followID]
			x.s.follow.mu.Unlock()
			if !busy {
				return started
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still looking")
		return false
	}
	if port("4", connUp) || port("3", connDown) {
		t.Error("looked for it without a reason")
	}
	if !port("3", connUp) || x.addr() != "192.0.2.74" {
		t.Errorf("after its port came up: at %s", x.addr())
	}

	// Nothing found: the network is scanned, but not every time.
	delete(x.data, oidARP+".5.192.0.2.74")
	x.set(nil)
	for i, want := range []int{1, 0} {
		port("3", connUp)
		if n := len(x.s.net.kick); n != want {
			t.Errorf("scan %d: %d, not %d", i, n, want)
		}
		select {
		case <-x.s.net.kick:
		default:
		}
	}

	// Where it was is not known: only the port set by hand, or any port while it is off.
	x.s.follow.seen = nil
	if !port("7", connUp) {
		t.Error("off, and its port not known")
	}
	d.Via, d.ViaPort = followSw, "5"
	if port("7", connUp) || !port("5", connUp) {
		t.Error("the port set by hand")
	}
}

func TestFollowSetting(t *testing.T) {
	x := newFollowSim(t)
	s := x.s
	x.set(nil, "192.0.2.60")
	do := func(path, body string, want int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		}
		code, b := x.c.do(method, "/api/ui/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
		return b
	}
	s.net.mu.Lock()
	s.net.f.Hosts = map[string]*netHost{"192.0.2.33": {IP: "192.0.2.33", MAC: "02:00:00:00:00:33", Up: true}}
	s.net.mu.Unlock()
	if b := do("network/mac?ip=192.0.2.33", "", 200); b != `{"mac":"02:00:00:00:00:33"}` {
		t.Errorf("known MAC address: %s", b)
	}
	do("locals", `{"name":"a","address":"192.0.2.34","follow":true}`, 400)
	do("locals", `{"name":"a","address":"192.0.2.34","follow":true,"mac":"nonsense"}`, 400)
	do("locals", `{"name":"a","address":"192.0.2.34","follow":true,"mac":"01:00:5e:00:00:01"}`, 400)
	do("locals", `{"name":"a","address":"a.example.lan","follow":true,"mac":"02:00:00:00:00:33"}`, 400)
	do("locals", `{"name":"a","address":"192.0.2.34","follow":true,"mac":"`+followMAC+`"}`, 409)
	var v struct{ ID string }
	json.Unmarshal([]byte(do("locals", `{"name":"a","address":"192.0.2.33","follow":true}`, 200)), &v)
	d := s.st.st.Locals[v.ID]
	if d.FollowMAC != "02:00:00:00:00:33" {
		t.Errorf("filled in: %q", d.FollowMAC)
	}
	do("locals/"+v.ID, `{"follow":true,"mac":"0200.0000.0034"}`, 200)
	do("locals/"+v.ID, `{"name":"b"}`, 200)
	if d.FollowMAC != "02:00:00:00:00:34" {
		t.Errorf("changed: %q", d.FollowMAC)
	}
	do("locals/"+v.ID, `{"address":"b.example.lan"}`, 200)
	if d.FollowMAC != "" {
		t.Error("a name cannot be followed")
	}
	log, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "audit.jsonl"))
	for _, want := range []string{"follows MAC address 02:00:00:00:00:33", "no longer follows its MAC address"} {
		if !strings.Contains(string(log), want) {
			t.Errorf("audit log: no %q", want)
		}
	}
	if p := s.viaPlaces(); p.mac[followMAC] != followID {
		t.Error("not recognized on a switch")
	}
}
