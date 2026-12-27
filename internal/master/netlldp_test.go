package master

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestNetLLDP(t *testing.T) {
	s, a, c, now := healthHost(t)
	get := func() (v lldpView) {
		t.Helper()
		code, b := c.do("GET", "/api/ui/network/lldp", "")
		if code != 200 || json.Unmarshal([]byte(b), &v) != nil {
			t.Fatalf("%d %s", code, b)
		}
		return v
	}
	if v := get(); len(v.Waiting) != 1 || len(v.Rows)+len(v.Silent) != 0 {
		t.Errorf("before the first report: %+v", v)
	}
	s.st.st.Locals["l_00000000000000e5"] = &LocalDevice{ID: "l_00000000000000e5", Name: "Switch 1", Checks: Checks{Address: "192.168.5.2"}}
	s.lldpIntake(a, &proto.LLDPReport{On: true, Cards: []proto.LLDPCard{
		{Name: "eno1", State: proto.CardListens, SecS: 600, Count: 20}, {Name: "eno2", State: proto.CardListens, SecS: 300}, {Name: "eno3", State: proto.CardNoLink},
		{Name: "eno4", State: proto.CardListens, SecS: 900, Count: 3}},
		Neighbors: []proto.Neighbor{
			{Iface: "eno1", Chassis: "02:AA:00:00:00:01", Name: "sw\x1b[31m", Port: "7", IPs: []string{"192.168.5.2", "junk"}, AgoS: 12},
			{Iface: "eno4", Chassis: "02:aa:00:00:00:02", Port: "1", AgoS: 200, Gone: true}}}, now)
	v := get()
	if len(v.Rows) != 2 || v.Rows[0].Known == nil || v.Rows[0].Known.Name != "Switch 1" || v.Rows[0].Last != now.Unix()-12 || !v.Rows[0].Online ||
		strings.Contains(v.Rows[0].Name, "\x1b") || len(v.Rows[0].IPs) != 1 || v.Rows[1].Known != nil || !v.Rows[1].Gone {
		t.Errorf("rows: %+v", v.Rows)
	}
	if len(v.Silent) != 3 || v.Silent[0].LLDPCard.Name != "eno2" || v.Silent[0].Since != now.Unix()-300 || v.Silent[1].Since != 0 || v.Silent[2].Last != now.Unix()-200 {
		t.Errorf("silent: %+v", v.Silent)
	}
	s.lldpIntake(a, &proto.LLDPReport{On: true, Guest: true}, now.Add(time.Minute))
	if v := get(); len(v.Rows)+len(v.Silent)+len(v.Waiting) != 0 {
		t.Errorf("a guest: %+v", v)
	}
	s.lldpIntake(a, &proto.LLDPReport{On: true, Neighbors: make([]proto.Neighbor, 100), Cards: make([]proto.LLDPCard, 100)}, now)
	if len(a.Neighbors) != 0 || len(a.LLDP.Cards) != maxNeighbors {
		t.Errorf("%d %d", len(a.Neighbors), len(a.LLDP.Cards))
	}
	c.do("POST", "/api/ui/logout", "")
	if code, _ := c.do("GET", "/api/ui/network/lldp", ""); code == 200 {
		t.Error("open without signing in")
	}
}

func TestLLDPSetting(t *testing.T) {
	s, a, c, now := healthHost(t)
	poll := func(on bool, wait time.Duration) *proto.PollResponse {
		ctx, stop := context.WithTimeout(context.Background(), wait)
		defer stop()
		r, _ := s.pollCore(ctx, a.ID, proto.PollRequest{Protocol: 5, CoreVersion: "0.3.50", Facts: a.Facts, LLDP: &proto.LLDPReport{On: on}})
		return r
	}
	poll(true, 200*time.Millisecond) // its keys
	if r := poll(false, time.Second); r == nil || !r.LLDP {
		t.Fatalf("not on by default: %+v", r)
	}
	if r := poll(true, 200*time.Millisecond); r != nil {
		t.Fatalf("answered without a reason: %+v", r)
	}
	heard := &proto.LLDPReport{On: true, Neighbors: []proto.Neighbor{{Iface: "eno1", Chassis: "02:aa:00:00:00:01", Port: "7"}}}
	s.lldpIntake(a, heard, now)

	got := make(chan *proto.PollResponse, 1)
	go func() { got <- poll(true, 5*time.Second) }()
	time.Sleep(100 * time.Millisecond)
	if code, b := c.do("POST", "/api/ui/settings/lldp", `{"lldp":false,"snmp":true,"snmp_min":15,"snmp_port_sec":60}`); code != 200 {
		t.Fatalf("switch off: %d %s", code, b)
	}
	if r := <-got; r == nil || r.LLDP {
		t.Fatalf("not told at once: %+v", r)
	}
	s.lldpIntake(a, heard, now)
	if a.LLDP != nil || a.Neighbors != nil {
		t.Error("kept what was heard")
	}
	if _, b := c.do("GET", "/api/ui/network/lldp", ""); !strings.Contains(b, `"off":true`) {
		t.Errorf("page: %s", b)
	}
	if r := poll(false, 200*time.Millisecond); r != nil {
		t.Errorf("told twice: %+v", r)
	}
	c.do("POST", "/api/ui/settings/lldp", `{"lldp":true,"snmp":true,"snmp_min":15,"snmp_port_sec":60}`)
	if r := poll(false, time.Second); r == nil || !r.LLDP {
		t.Errorf("not on again: %+v", r)
	}
}
