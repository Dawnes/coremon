package master

import (
	"strings"
	"testing"
	"time"

	"coremon/internal/proto"
)

func TestReadInfo(t *testing.T) {
	part := func(col, idx string) string { return col + "." + idx }
	for _, tc := range []struct {
		name string
		want devInfo
		set  map[string]any
	}{
		{"MikroTik", devInfo{"MikroTik", "RB4011iGS+", "RouterOS 7.16.1"}, map[string]any{oidSysDescr: "RouterOS RB4011iGS+", oidSysObject: oidMikroTik + "1", oidMikroTikVersion: "7.16.1"}},
		{"MikroTik with its version", devInfo{"MikroTik", "RB4011iGS+", "RouterOS 7.25.3 (stable)"}, map[string]any{oidSysDescr: "RouterOS RB4011iGS+ 7.25.3", oidSysObject: oidMikroTik + "1", oidMikroTikVersion: "7.25.3 (stable)"}},
		{"UniFi router", devInfo{"Ubiquiti UniFi", "UCG-Fiber", "6.1.14"}, map[string]any{oidSysDescr: "Ubiquiti UniFi UCG-Fiber 6.1.14 Linux 5.4.213 ipq9574", oidSysObject: ".1.3.6.1.4.1.8072.3.2.10"}},
		{"TP-Link", devInfo{"TP-Link", "SG2016P", "1.0.3 Build 20230823"}, map[string]any{oidSysDescr: "Omada 16-Port Gigabit Smart Switch with 8-Port PoE+", oidSysObject: oidTPLink + "5.1",
			oidTPLinkHardware: "SG2016P 1.0", oidTPLinkSoftware: "1.0.3 Build 20230823"}},
		{"TP-Link with only a number", devInfo{"TP-Link", "Omada 16-Port Gigabit Smart Switch with 8-Port PoE+", ""}, map[string]any{oidSysDescr: "Omada 16-Port Gigabit Smart Switch with 8-Port PoE+", oidSysObject: oidTPLink + "5.1",
			oidTPLinkHardware: "1.0"}},
		{"not a MikroTik", devInfo{"", "RouterOS lookalike", ""}, map[string]any{oidSysDescr: "RouterOS lookalike", oidMikroTikVersion: "7.16.1"}},
		{"in the description", devInfo{"Ubiquiti", "US-8-60W", "7.5.15.17146"}, map[string]any{oidSysDescr: "US-8-60W, 7.5.15.17146, Linux 3.6.5",
			part(oidPartClass, "1"): 3, part(oidPartModel, "1"): "UBNT-ES8", part(oidPartMaker, "1"): "0xbc00", part(oidPartSoftware, "1"): "7.5.15"}},
		{"with a word before it", devInfo{"Ubiquiti", "USW GigaBit Ethernet Switch", "6.5.32.14509"}, map[string]any{oidSysDescr: "USW GigaBit Ethernet Switch, firmware 6.5.32.14509"}},
		{"with letters", devInfo{"HP", "ProCurve J4900B Switch 2626", "H.10.83"}, map[string]any{oidSysDescr: "ProCurve J4900B Switch 2626, revision H.10.83, ROM H.08.02", oidSysObject: ".1.3.6.1.4.1.11.2.3"}},
		{"only Linux", devInfo{}, map[string]any{oidSysDescr: "Linux sw-attic 4.4.153 #0 Thu Aug 30 12:10:54 2018 mips", oidSysObject: ".1.3.6.1.4.1.8072.3.2.10"}},
		{"only a description", devInfo{"", "Smart Switch", ""}, map[string]any{oidSysDescr: "Smart Switch"}},
		{"parts", devInfo{"TP-Link", "SG2016P", "5.0.3 Build 1"}, map[string]any{oidSysObject: ".1.3.6.1.4.1.11863.5",
			part(oidPartClass, "1"): 9, part(oidPartModel, "1"): "a module",
			part(oidPartClass, "2"): 3, part(oidPartModel, "2"): "SG2016P", part(oidPartSoftware, "2"): "5.0.3 Build 1", part(oidPartFirmware, "2"): "boot 1",
			part(oidPartClass, "10"): 3, part(oidPartModel, "10"): "the next in the stack"}},
		{"version at a module", devInfo{"Example Inc.", "C2960", "15.2(7)E"}, map[string]any{
			part(oidPartClass, "1"): 3, part(oidPartModel, "1"): "C2960", part(oidPartFirmware, "1"): "boot 1", part(oidPartMaker, "1"): "Example Inc.",
			part(oidPartClass, "2"): 9, part(oidPartSoftware, "2"): "15.2(7)E"}},
		{"only firmware", devInfo{"Ubiquiti UniFi", "UniFi X1", "2.1"}, map[string]any{oidSysObject: ".1.3.6.1.4.1.41112.1", oidSysDescr: "UniFi X1, 2.1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := testSwitch()
			for k, v := range tc.set {
				data[k] = v
			}
			useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": data}}))
			d, err := (&snmpCfg{Version: "2c", Community: "demo"}).read(t.Context(), "192.0.2.2")
			if err != nil || d.Info != tc.want || d.Mute || len(d.Ports) != 8 {
				t.Errorf("%v %+v", err, d)
			}
		})
	}
}

// A switch that does not tell its model over SNMP does announce it to its neighbour.
func TestAnnouncedModel(t *testing.T) {
	data := testSwitch()
	data[oidSysDescr], data[oidSysObject], data[oidMikroTikVersion] = "RouterOS RB4011iGS+", oidMikroTik+"1", "7.16.1"
	row := func(n int, m byte, version, platform string) {
		for col, v := range map[int]any{1: n, 3: mac(m), 4: version, 5: platform} {
			data[oidMikroTikHears+"."+itoa(col)+"."+itoa(n)] = v
		}
	}
	row(1, 11, "UBNT-USL8L", "")
	row(2, 12, "6.5.59", "USW-Flex")
	row(3, 13, "Linux sw 4.4.153 #0 mips", "")
	useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": data}}))
	router, err := (&snmpCfg{Version: "2c", Community: "demo"}).read(t.Context(), "192.0.2.1")
	if err != nil || len(router.Hears) != 2 {
		t.Fatalf("%v %+v", err, router)
	}

	s, pve, _, _ := healthHost(t)
	s.st.mu.Lock()
	s.st.st.SNMP = map[string]*snmpCfg{}
	s.snmp.m = map[string]*snmpState{}
	add := func(id string, old devInfo, x *swData) *LocalDevice {
		d := &LocalDevice{ID: id, Name: id, Checks: Checks{Address: "192.0.2.9"}, devInfo: old}
		d.IsSwitch = true
		s.st.st.Locals[id], s.st.st.SNMP[id] = d, &snmpCfg{}
		s.snmp.m[id] = &snmpState{addr: d.Address, data: x}
		return d
	}
	own := func(n string) map[string]bool { return map[string]bool{"02:00:00:00:00:" + n: true} }
	linux := devInfo{"", "Linux sw 4.4.153", ""}
	a := add("a", linux, &swData{Own: own("0b")})
	b := add("b", devInfo{}, &swData{Own: own("0c")})
	c := add("c", linux, &swData{Own: own("0d")})
	e := add("e", devInfo{}, &swData{Own: own("0b"), Info: devInfo{"TP-Link", "SG2016P", ""}})
	m := add("m", linux, &swData{Own: own("0b"), Mute: true})
	g := add("g", devInfo{}, &swData{Own: own("0e")})
	pve.Neighbors = []proto.Neighbor{{Chassis: "02:00:00:00:00:0e", Desc: "ExtremeXOS", Model: "X440", Firmware: "16.2", Maker: "Extreme"}}
	r := add("r", devInfo{}, nil)
	s.st.mu.Unlock()

	s.noteInfo()
	if a.devInfo != (devInfo{"", "Linux sw 4.4.153", ""}) {
		t.Errorf("the router is still to be read: %+v", a.devInfo)
	}
	s.snmp.m["r"].data = router
	s.noteInfo()
	for d, want := range map[*LocalDevice]devInfo{
		a: {"Ubiquiti", "UBNT-USL8L", ""}, b: {"Ubiquiti", "USW-Flex", "6.5.59"}, c: {}, e: {"TP-Link", "SG2016P", ""}, m: linux,
		g: {"Extreme", "X440", "16.2"}, r: {"MikroTik", "RB4011iGS+", "RouterOS 7.16.1"},
	} {
		if d.devInfo != want {
			t.Errorf("%s: %+v", d.ID, d.devInfo)
		}
	}
	// After a restart the router may be read last: what is known stays.
	s.snmp.m["r"].data = nil
	s.noteInfo()
	if a.Model != "UBNT-USL8L" || b.Software != "6.5.59" {
		t.Errorf("forgotten: %+v %+v", a.devInfo, b.devInfo)
	}
}
func TestSoftwareChange(t *testing.T) {
	s, _, c, _ := healthHost(t)
	do := func(method, path, body string) string {
		t.Helper()
		code, b := c.do(method, "/api/ui/"+path, body)
		if code != 200 {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
		return b
	}
	do("POST", "locals", `{"name":"router","address":"192.0.2.2","switch":true}`)
	id := ""
	for k := range s.st.st.Locals {
		id = k
	}
	// read starts a full scan of a device that reports this.
	read := func(descr, version string) {
		t.Helper()
		data := testSwitch()
		data[oidSysDescr], data[oidSysObject] = descr, oidMikroTik+"1"
		if version != "" {
			data[oidMikroTikVersion] = version
		}
		useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"demo": data}}))
		from := time.Now()
		do("POST", "locals/"+id+"/snmp", `{"version":"2c","community":"demo"}`)
		for range 250 {
			s.st.mu.Lock()
			x := s.snmpData(id)
			s.st.mu.Unlock()
			if x.okAt.After(from) {
				s.noteInfo() // certainly done, and twice is no second line
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("not read")
	}
	is := func(what, model, software string, lines int) {
		t.Helper()
		s.st.mu.Lock()
		d := *s.st.st.Locals[id]
		s.st.mu.Unlock()
		if d.Model != model || d.Software != software {
			t.Errorf("%s: %q %q", what, d.Model, d.Software)
		}
		if n := strings.Count(do("GET", "connectivity?kind=software", ""), `"kind":"software"`); n != lines {
			t.Errorf("%s: %d lines", what, n)
		}
	}
	read("RouterOS RB4011iGS+", "7.15")
	is("first time", "RB4011iGS+", "RouterOS 7.15", 0)
	if b := do("GET", "agents/"+id, ""); !strings.Contains(b, `"model":"RB4011iGS+"`) || !strings.Contains(b, `"software":"RouterOS 7.15"`) {
		t.Errorf("device page: %s", b)
	}
	read("RouterOS RB4011iGS+", "7.16")
	is("update", "RB4011iGS+", "RouterOS 7.16", 1)
	if b := do("GET", "connectivity", ""); !strings.Contains(b, "Software version changed from RouterOS 7.15 to RouterOS 7.16") {
		t.Errorf("log: %s", b)
	}
	read("RouterOS RB5009", "7.17")
	is("another device", "RB5009", "RouterOS 7.17", 1)
	s.snmp.state(id).data = &swData{Mute: true}
	s.noteInfo()
	is("no answer", "RB5009", "RouterOS 7.17", 1)
	do("POST", "locals/"+id+"/snmp/remove", "")
	is("SNMP removed", "", "", 1)
}
