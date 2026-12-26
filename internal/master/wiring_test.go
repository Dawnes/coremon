package master

import (
	"encoding/json"
	"strings"
	"testing"

	"coremon/internal/proto"
)

func TestSwitchPorts(t *testing.T) {
	s, pve, c, _ := healthHost(t)
	do := func(path, body string, want int) string {
		t.Helper()
		code, b := c.do("POST", "/api/ui/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
		return b
	}
	add := func(path, body string) string {
		t.Helper()
		var v struct{ ID string }
		if json.Unmarshal([]byte(do(path, body, 200)), &v); v.ID == "" {
			t.Fatal("no id")
		}
		return v.ID
	}
	sw := add("virtuals", `{"name":"desk switch","switch":true,"switch_ports":8}`)
	nas := add("locals", `{"name":"nas","address":"192.0.2.30","via":"`+sw+`","via_port":"Port 7"}`)
	do("agents/"+pve.ID, `{"via":"`+sw+`","via_port":"7"}`, 200)
	if p := s.wire(nas).ViaPort; p != "7" || pve.ViaPort != "7" {
		t.Fatalf("ports %q and %q", p, pve.ViaPort)
	}
	if l := s.connected(sw); len(l) != 2 || l[0].Name != "nas" || l[0].Kind != "agentless" || l[1].Port != "7" {
		t.Errorf("on the switch: %+v", l)
	}
	if _, b := c.do("GET", "/api/ui/overview", ""); !strings.Contains(b, `"switch":true,"switch_ports":8`) || !strings.Contains(b, `"via_port":"7"`) {
		t.Error("not in the overview")
	}

	do("locals/"+nas, `{"name":"nas2"}`, 200)
	if s.wire(nas).ViaPort != "7" {
		t.Error("another change cleared the port")
	}
	do("locals/"+nas, `{"via_port":"<b>"}`, 400)
	do("locals/"+nas, `{"via_port":"`+strings.Repeat("x", 33)+`"}`, 400)
	for _, n := range []string{"513", "1", "-2"} {
		do("virtuals/"+sw, `{"switch_ports":`+n+`}`, 400)
	}
	do("virtuals/"+sw, `{"switch_ports":2}`, 200)
	do("virtuals/"+sw, `{"switch_ports":0}`, 200)
	do("virtuals/"+sw, `{"switch_ports":512}`, 200)

	// No switch, no port.
	router := add("locals", `{"name":"router","address":"192.0.2.1"}`)
	do("locals/"+nas, `{"via":"`+router+`"}`, 200)
	if s.wire(nas).ViaPort != "" {
		t.Error("took the port along")
	}
	do("locals/"+nas, `{"via_port":"3"}`, 200)
	if s.wire(nas).ViaPort != "" {
		t.Error("a port on a device that is no switch")
	}

	do("virtuals/"+sw, `{"switch":false}`, 200)
	if w := s.wire(sw); w.IsSwitch || w.SwitchPorts != 0 || pve.ViaPort != "" || pve.Via != sw {
		t.Errorf("unmarked: %+v, port %q via %q", w, pve.ViaPort, pve.Via)
	}

	do("virtuals/"+sw, `{"switch":true}`, 200)
	do("agents/"+pve.ID, `{"via_port":"SFP1"}`, 200)
	b, err := json.Marshal(pve)
	if err != nil || !strings.Contains(string(b), `"via_port":"SFP1"`) {
		t.Errorf("not stored: %s", b)
	}
	do("virtuals/"+sw+"/delete", "", 200)
	if pve.Via != "" || pve.ViaPort != "" {
		t.Error("kept the port of a deleted switch")
	}
}

func TestSwitchTips(t *testing.T) {
	s, pve, c, now := healthHost(t)
	pve.Facts.NIC = &proto.NIC{Iface: "vmbr0", Phys: "eno1", MAC: "02:00:00:00:00:01"}
	const id = "l_00000000000000e5"
	s.st.st.Locals[id] = &LocalDevice{ID: id, Name: "sw1", Checks: Checks{Address: "192.0.2.2"}}
	hears := func(port, desc string, types ...string) {
		s.lldpIntake(pve, &proto.LLDPReport{On: true, Neighbors: []proto.Neighbor{{Iface: "eno1", Chassis: "02:aa:00:00:00:01", Port: port, PortDesc: desc, Types: types, IPs: []string{"192.0.2.2"}}}}, now)
	}
	tips := func(what string, n int) []viaTip {
		t.Helper()
		l, _ := s.openTips()
		if len(l) != n {
			t.Fatalf("%s: %+v", what, l)
		}
		return l
	}
	accept := func(k string) {
		t.Helper()
		if code, b := c.do("POST", "/api/ui/via/accept", `{"keys":["`+k+`"]}`); code != 200 {
			t.Fatalf("accept: %d %s", code, b)
		}
	}
	hears("02:aa:00:00:00:07", "Port 7", "switch", "access point")
	ap := tips("an access point", 2)
	if ap[0].Marks || ap[0].Port != "" || ap[1].Kind != tipAP || s.tipLinks() != 1 {
		t.Errorf("an access point: %+v", ap)
	}
	accept(ap[1].Key)
	if w := s.wire(id); !w.IsAP || w.IsSwitch || pve.Via != "" {
		t.Errorf("marked: %+v", w)
	}
	tips("marked as an access point", 1)
	s.wire(id).IsAP = false
	hears("02:aa:00:00:00:07", "Port 7", "switch")
	l := tips("new link", 1)
	if !l[0].Marks || l[0].Port != "7" {
		t.Fatalf("new link: %+v", l[0])
	}
	accept(l[0].Key)
	if pve.Via != id || pve.ViaPort != "7" || !s.isSwitch(id) {
		t.Fatalf("accepted: via %q port %q", pve.Via, pve.ViaPort)
	}
	tips("done", 0)

	hears("gi0/9", "Port 9", "switch")
	l = tips("moved", 1)
	if l[0].Port != "gi0/9" || l[0].NowPort != "7" || s.tipLinks() != 1 {
		t.Fatalf("moved: %+v", l[0])
	}
	c.do("POST", "/api/ui/via/ignore", `{"key":"`+l[0].Key+`"}`)
	tips("ignored", 0)
	hears("gi0/11", "", "switch")
	accept(tips("moved again", 1)[0].Key)
	if pve.ViaPort != "gi0/11" || pve.Via != id {
		t.Errorf("port %q", pve.ViaPort)
	}
	pve.ViaPort = "9"
	hears("gi0/9", "Port 9", "switch")
	tips("the same port by its other name", 0)

	s.st.st.IgnoredTips = nil
	s.wire(id).IsSwitch, pve.ViaPort = false, ""
	l = tips("not marked", 1)
	if l[0].Kind != tipMark || s.tipLinks() != 0 {
		t.Fatalf("not marked: %+v", l[0])
	}
	accept(l[0].Key)
	if !s.isSwitch(id) || pve.ViaPort != "" {
		t.Error("only the mark was asked for")
	}
	if l = tips("port still unknown", 1); l[0].Port != "gi0/9" || l[0].NowPort != "" {
		t.Errorf("port: %+v", l[0])
	}
}
