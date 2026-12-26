package master

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"coremon/internal/proto"
)

func tipLines(l []viaTip) string {
	var out []string
	for _, t := range l {
		switch t.Kind {
		case tipLink:
			out = append(out, t.Device.Name+">"+t.To.Name)
		case tipNew:
			out = append(out, fmt.Sprintf("new %s %d", t.Name, len(t.Devices)))
		default:
			out = append(out, t.Kind+" "+t.Device.Name)
		}
	}
	return strings.Join(out, ",")
}

func TestViaTips(t *testing.T) {
	s, pve, c, now := healthHost(t)
	pve.Facts.NIC = &proto.NIC{Iface: "vmbr0", Phys: "eno1", MAC: "02:00:00:00:00:01"}
	agent := func(id, name, mac, ip string) *Agent {
		a := &Agent{ID: id, Name: name, Status: StatusActive, Facts: proto.Facts{IPs: []string{ip, "172.17.0.1"}, NIC: &proto.NIC{Iface: "eth0", MAC: mac}}}
		s.st.st.Agents[id] = a
		return a
	}
	web := agent("a_00000000000000e2", "web", "02:00:00:00:00:02", "192.168.5.20")
	nas := agent("a_00000000000000e3", "nas", "02:00:00:00:00:03", "192.168.5.30")
	s.st.st.Locals["l_00000000000000e4"] = &LocalDevice{ID: "l_00000000000000e4", Name: "tv", Checks: Checks{Address: "192.168.5.40"}}
	guests := func(g ...proto.Guest) {
		s.guestIntake(pve, &proto.GuestReport{Node: "pve1", Guests: g}, now)
	}
	hears := func(a *Agent, n ...proto.Neighbor) { s.lldpIntake(a, &proto.LLDPReport{On: true, Neighbors: n}, now) }
	want := func(what, w string) {
		t.Helper()
		if l, _ := s.openTips(); tipLines(l) != w {
			t.Errorf("%s: %q, want %q", what, tipLines(l), w)
		}
	}
	sw := proto.Neighbor{Iface: "eth0", Chassis: "02:AA:00:00:00:01", Name: "switch-x", Port: "gi7", IPs: []string{"192.168.5.2"}}
	swPVE := sw
	swPVE.Iface = "eno1"

	guests(proto.Guest{ID: 100, Name: "web", Type: "lxc", Status: "stopped", MACs: []string{"02:00:00:00:00:02"}},
		proto.Guest{ID: 101, Name: "docker", Type: "vm", Status: "running", MACs: []string{"02:00:00:00:00:99"}, IPs: []string{"172.17.0.1"}},
		proto.Guest{ID: 102, Name: "tv", Type: "vm", Status: "running", IPs: []string{"192.168.5.40"}})
	want("guests", "tv>pve1,web>pve1")

	hears(nas, sw)
	hears(pve, swPVE)
	hears(web, sw) // a guest: its host counts
	want("unknown switch", "tv>pve1,web>pve1,new switch-x 2")
	if _, b := c.do("GET", "/api/ui/overview", ""); !strings.Contains(b, `"via_tips":2`) {
		t.Error("the overview does not count just the two links")
	}
	s.st.st.Locals["l_00000000000000e5"] = &LocalDevice{ID: "l_00000000000000e5", Name: "Switch 1", Checks: Checks{Address: "192.168.5.2"}}
	want("known switch", "nas>Switch 1,pve1>Switch 1,tv>pve1,web>pve1")

	other := sw
	other.Chassis, other.Name, other.IPs = "02:aa:00:00:00:02", "switch-y", nil
	hears(nas, sw, other)
	want("two switches", "pve1>Switch 1,tv>pve1,web>pve1,unsure nas")
	other.Other = true
	hears(nas, sw, other)
	want("a switch and a PC", "nas>Switch 1,pve1>Switch 1,tv>pve1,web>pve1")
	quiet := sw
	quiet.Gone = true
	hears(nas, quiet)
	want("a switch that went quiet", "pve1>Switch 1,tv>pve1,web>pve1")
	storage := sw
	storage.Iface = "eth1"
	hears(nas, storage)
	want("another card", "pve1>Switch 1,tv>pve1,web>pve1")
	hears(nas, sw)

	if code, _ := c.do("POST", "/api/ui/via/accept", `{"keys":["a_00000000000000e2|l_00000000000000e5"]}`); code != 409 || web.Via != "" {
		t.Errorf("accepted what was not suggested: %d", code)
	}
	if code, b := c.do("POST", "/api/ui/via/accept", `{"keys":["a_00000000000000e2|a_00000000000000e1","l_00000000000000e4|a_00000000000000e1"]}`); code != 200 || web.Via != pve.ID || s.viaOf("l_00000000000000e4") != pve.ID {
		t.Fatalf("accept: %d %s", code, b)
	}
	want("after accepting", "nas>Switch 1,pve1>Switch 1")

	if code, _ := c.do("POST", "/api/ui/via/ignore", `{"key":"a_00000000000000e3|l_00000000000000e5"}`); code != 200 {
		t.Errorf("ignore: %d", code)
	}
	want("after ignoring", "pve1>Switch 1")
	var v struct {
		Tips    []viaTip
		Ignored int
	}
	_, b := c.do("GET", "/api/ui/via", "")
	if json.Unmarshal([]byte(b), &v) != nil || len(v.Tips) != 1 || v.Ignored != 1 {
		t.Errorf("list: %s", b)
	}
	c.do("POST", "/api/ui/via/ignore", `{"restore":true}`)
	want("restored", "nas>Switch 1,pve1>Switch 1")

	// A switch in between is right too; a wrong link is questioned.
	s.st.st.Virtuals["v_00000000000000e6"] = &VirtualDevice{ID: "v_00000000000000e6", Name: "desk switch", Via: "l_00000000000000e5"}
	nas.Via = "v_00000000000000e6"
	pve.Via = "v_00000000000000e6"
	want("in between", "")
	nas.Via = web.ID
	if l, _ := s.openTips(); len(l) != 1 || l[0].Now == nil || l[0].Now.Name != "web" {
		t.Errorf("not questioned: %+v", l)
	}
	nas.Via, pve.Via = "", ""
	s.st.st.Locals["l_00000000000000e5"].Via = nas.ID
	want("a loop", "pve1>Switch 1")

	// A second host with the same guest: nobody knows.
	h2 := agent("a_00000000000000e7", "pve2", "02:00:00:00:00:07", "192.168.5.8")
	web.Via = ""
	s.guestIntake(h2, &proto.GuestReport{Guests: []proto.Guest{{ID: 1, Name: "copy", MACs: []string{"02:00:00:00:00:02"}}}}, now)
	want("two hosts", "pve1>Switch 1")

	s.st.st.IgnoredTips = []string{"a_00000000000000e3|l_00000000000000e5", "new|x"}
	s.dropVia("l_00000000000000e5")
	if len(s.st.st.IgnoredTips) != 1 {
		t.Errorf("kept for a removed device: %v", s.st.st.IgnoredTips)
	}
}
