package master

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gosnmp/gosnmp"

	"coremon/internal/proto"
)

// fakeSwitch answers SNMP on 127.0.0.1.
type fakeSwitch struct {
	conn   *net.UDPConn
	tables map[string]map[string]any // community or context, OID, value
	user   *gosnmp.UsmSecurityParameters
	noBulk bool
	less   func(a, b string) bool // its order, when that is not the usual one
	jump   map[string]string      // what it says comes next; "" is an error
}

const testEngine = "\x80\x00\x1f\x88\x04test1234"

func startSwitch(t *testing.T, f *fakeSwitch) *fakeSwitch {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f.conn = c
	t.Cleanup(func() { c.Close() })
	go f.serve()
	return f
}

func (f *fakeSwitch) serve() {
	less := f.less
	if less == nil {
		less = oidLess
	}
	buf := make([]byte, 65536)
	for {
		n, from, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		g := &gosnmp.GoSNMP{Version: gosnmp.Version2c, Logger: gosnmp.NewLogger(nil)}
		if f.user != nil {
			g.Version, g.SecurityModel, g.MsgFlags, g.SecurityParameters = gosnmp.Version3, gosnmp.UserSecurityModel, gosnmp.AuthPriv, f.user.Copy()
		}
		req, err := g.UnmarshalTrap(slices.Clone(buf[:n]), f.user != nil)
		if err != nil || (f.user != nil) != (req.Version == gosnmp.Version3) {
			continue
		}
		res := &gosnmp.SnmpPacket{Version: req.Version, Community: req.Community, RequestID: req.RequestID, MsgID: req.MsgID, MsgMaxSize: 65507,
			ContextEngineID: testEngine, ContextName: req.ContextName, PDUType: gosnmp.GetResponse, Logger: g.Logger}
		table := req.Community
		if f.user != nil {
			sp := f.user.Copy().(*gosnmp.UsmSecurityParameters)
			res.SecurityModel, res.SecurityParameters, res.MsgFlags, table = gosnmp.UserSecurityModel, sp, gosnmp.AuthPriv, req.ContextName
			if len(req.Variables) == 0 {
				res.PDUType, res.MsgFlags = gosnmp.Report, gosnmp.NoAuthNoPriv
				res.SecurityParameters = &gosnmp.UsmSecurityParameters{AuthoritativeEngineID: testEngine, AuthoritativeEngineBoots: 1, AuthoritativeEngineTime: 9, Logger: g.Logger}
				res.Variables = []gosnmp.SnmpPDU{{Name: ".1.3.6.1.6.3.15.1.1.4.0", Type: gosnmp.Counter32, Value: uint(1)}}
			} else if sp.InitSecurityKeys() != nil || sp.InitPacket(res) != nil {
				continue
			}
		}
		vals := f.tables[table]
		if vals == nil && len(res.Variables) == 0 {
			continue // like a real one with a wrong community
		}
		switch req.PDUType {
		case gosnmp.GetRequest:
			for _, v := range req.Variables {
				res.Variables = append(res.Variables, testPDU(v.Name, vals[v.Name]))
			}
		case gosnmp.GetNextRequest, gosnmp.GetBulkRequest:
			reps := 1
			if req.PDUType == gosnmp.GetBulkRequest {
				if f.noBulk {
					continue
				}
				reps = int(req.MaxRepetitions)
			}
			at := req.Variables[0].Name
			for range reps {
				next, odd := f.jump[at]
				if odd && next == "" {
					res.Error, res.ErrorIndex, res.Variables = gosnmp.GenErr, 1, req.Variables
					break
				}
				for o := range vals {
					if !odd && less(at, o) && (next == "" || less(o, next)) {
						next = o
					}
				}
				if next == "" {
					res.Variables = append(res.Variables, gosnmp.SnmpPDU{Name: at, Type: gosnmp.EndOfMibView})
					break
				}
				res.Variables = append(res.Variables, testPDU(next, vals[next]))
				at = next
			}
		}
		if b, err := res.MarshalMsg(); err == nil {
			_, _ = f.conn.WriteToUDP(b, from)
		}
	}
}

func oidLess(a, b string) bool {
	return slices.Compare(oidNumbers(a[1:]), oidNumbers(b[1:])) < 0
}

func testPDU(name string, v any) gosnmp.SnmpPDU {
	switch x := v.(type) {
	case int:
		return gosnmp.SnmpPDU{Name: name, Type: gosnmp.Integer, Value: x}
	case uint:
		return gosnmp.SnmpPDU{Name: name, Type: gosnmp.Gauge32, Value: uint32(x)}
	case string:
		if strings.HasPrefix(x, ".1.") {
			return gosnmp.SnmpPDU{Name: name, Type: gosnmp.ObjectIdentifier, Value: x}
		}
		return gosnmp.SnmpPDU{Name: name, Type: gosnmp.OctetString, Value: []byte(x)}
	case []byte:
		return gosnmp.SnmpPDU{Name: name, Type: gosnmp.OctetString, Value: x}
	}
	return gosnmp.SnmpPDU{Name: name, Type: gosnmp.NoSuchObject}
}

func mac(n byte) []byte { return []byte{0x02, 0, 0, 0, 0, n} }

func fdbIdx(n byte) string { return fmt.Sprintf("2.0.0.0.0.%d", n) }

// testSwitch has bridge ports that are not the interface numbers, a VLAN
// interface, and eight ports; 1 to 7 are up.
func testSwitch() map[string]any {
	m := map[string]any{oidSysDescr: "Test Switch 8 ports, fw 1.2", oidSysObject: ".1.3.6.1.4.1.99999.1", oidSysName: "sw-core",
		oidBridgeID: mac(100), oidLLDPChassis: mac(100)}
	set := func(col string, i int, v any) { m[fmt.Sprintf("%s.%d", col, i)] = v }
	for p := 1; p <= 8; p++ {
		i := 100 + p
		set(oidIfDescr, i, fmt.Sprintf("gigabitEthernet 1/0/%d : copper", p))
		set(oidIfName, i, fmt.Sprintf("gi1/0/%d", p))
		set(oidIfType, i, 6)
		set(oidIfSpeed, i, uint(4294967295))
		set(oidIfHigh, i, uint(1000))
		set(oidIfMAC, i, mac(100))
		set(oidIfAdmin, i, 1)
		set(oidIfOper, i, map[bool]int{true: 2, false: 1}[p == 8])
		set(oidIfAlias, i, map[bool]string{true: "Office"}[p == 3])
		set(oidBasePort, p, i)
	}
	set(oidIfType, 500, 53)
	set(oidIfDescr, 500, "Vlan1")
	set(oidIfType, 501, 6) // a real port, says TP-Link
	set(oidIfDescr, 501, "Vlan-interface1")
	return m
}

func learn(m map[string]any, port int, macs ...byte) {
	for _, n := range macs {
		m[oidQFdbPort+".1."+fdbIdx(n)] = port
		m[oidQFdbStatus+".1."+fdbIdx(n)] = 3
	}
}

func hears(m map[string]any, port, n int, chassis byte, name string, bits byte) {
	at := func(col int) string { return fmt.Sprintf("%s.%d.0.%d.%d", oidLLDPRemote, col, port, n) }
	m[at(4)], m[at(5)], m[at(6)], m[at(7)], m[at(9)], m[at(12)] = 4, mac(chassis), 5, "gi0/1", name, []byte{bits, 0}
	m[fmt.Sprintf("%s.2.%d", oidLLDPLocal, port)] = 5
	m[fmt.Sprintf("%s.3.%d", oidLLDPLocal, port)] = fmt.Sprintf("gi1/0/%d", port-20)
}

func useSwitch(t *testing.T, f *fakeSwitch) {
	old := snmpTarget
	snmpTarget = func(string) (string, uint16) { return "127.0.0.1", uint16(f.conn.LocalAddr().(*net.UDPAddr).Port) }
	t.Cleanup(func() { snmpTarget = old })
}

func portOf(d *swData, name string) *swPort {
	for _, p := range d.Ports {
		if p.is(name) {
			return p
		}
	}
	return &swPort{}
}

func TestSNMPRead(t *testing.T) {
	data := testSwitch()
	learn(data, 3, 1, 2)
	learn(data, 0, 3)
	m := oidQFdbStatus + ".1." + fdbIdx(4)
	learn(data, 4, 4)
	data[m] = 4 // its own
	hears(data, 25, 1, 50, "sw-attic", 0x20)
	for _, tc := range []struct {
		name string
		f    *fakeSwitch
		cfg  snmpCfg
	}{
		{"v2c", &fakeSwitch{tables: map[string]map[string]any{"s3cret": data}}, snmpCfg{Version: "2c", Community: "s3cret"}},
		{"no bulk", &fakeSwitch{noBulk: true, tables: map[string]map[string]any{"s3cret": data}}, snmpCfg{Version: "2c", Community: "s3cret"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.f.noBulk && testing.Short() {
				t.Skip("waits for a timeout")
			}
			useSwitch(t, startSwitch(t, tc.f))
			checkRead(t, &tc.cfg)
		})
	}
	for auth := range snmpAuth {
		for priv := range snmpPriv {
			t.Run("v3 "+auth+" "+priv, func(t *testing.T) {
				f := &fakeSwitch{tables: map[string]map[string]any{"": data}, user: &gosnmp.UsmSecurityParameters{UserName: "coremon",
					AuthoritativeEngineID: testEngine, AuthoritativeEngineBoots: 1, AuthoritativeEngineTime: 10,
					AuthenticationProtocol: snmpAuth[auth], AuthenticationPassphrase: "first-pass", PrivacyProtocol: snmpPriv[priv], PrivacyPassphrase: "second-pass"}}
				useSwitch(t, startSwitch(t, f))
				checkRead(t, &snmpCfg{Version: "3", User: "coremon", Auth: auth, AuthPass: "first-pass", Priv: priv, PrivPass: "second-pass"})
			})
		}
	}
}

func checkRead(t *testing.T, cfg *snmpCfg) {
	t.Helper()
	d, err := cfg.read(t.Context(), "192.0.2.2")
	if err != nil {
		t.Fatal(err)
	}
	if d.Name != "sw-core" || len(d.Ports) != 8 || d.Ports[2].Name != "3" || d.Ports[2].Full != "gi1/0/3" || d.Part != "" {
		t.Fatalf("read %+v with %d ports", d, len(d.Ports))
	}
	p := portOf(d, "gi1/0/3")
	if !p.Up || p.Speed != 1000 || p.Alias != "Office" || !slices.Equal(p.MACs, []string{"02:00:00:00:00:01", "02:00:00:00:00:02"}) {
		t.Errorf("port 3: %+v", p)
	}
	if p := portOf(d, "gi1/0/8"); p.Up || len(p.MACs) != 0 {
		t.Errorf("port 8: %+v", p)
	}
	if p := portOf(d, "gi1/0/4"); len(p.MACs) != 0 {
		t.Errorf("took its own address: %+v", p)
	}
	if n := portOf(d, "gi1/0/5").Neighbors; len(n) != 1 || n[0].Name != "sw-attic" || n[0].Chassis != "02:00:00:00:00:32" || n[0].Other || n[0].Types[0] != "switch" {
		t.Errorf("neighbours: %+v", n)
	}
}

func TestSNMPOddLists(t *testing.T) {
	const n = 50
	row := func(i byte) string { return oidQFdbPort + ".1." + fdbIdx(i) }
	old := func(data map[string]any, port int, i byte) {
		data[oidFdbPort+"."+fdbIdx(i)], data[oidFdbStatus+"."+fdbIdx(i)] = port, 3
	}
	backwards := func(a, b string) bool {
		if strings.HasPrefix(a, oidQFdbPort+".") && strings.HasPrefix(b, oidQFdbPort+".") {
			return oidLess(b, a)
		}
		return oidLess(a, b)
	}
	for _, tc := range []struct {
		name string
		less func(a, b string) bool
		jump map[string]string
		with func(data map[string]any)
		want int // on port 3
		p5   int
		part string
	}{
		{"usual", nil, nil, nil, n, 0, ""},
		{"other order", backwards, nil, nil, n, 0, ""},
		{"one step back", nil, map[string]string{row(30): row(10)}, nil, 30, 0, "some MAC addresses"},
		{"back and on from the highest", nil, map[string]string{row(9): row(50), row(50): row(10), row(49): row(10)}, nil, n, 0, "some MAC addresses"},
		{"error halfway", nil, map[string]string{row(30): ""}, nil, 30, 0, "some MAC addresses"},
		{"the older list knows more", nil, nil, func(d map[string]any) {
			old(d, 5, 60)
			old(d, 5, 1) // moved since
		}, n, 1, ""},
		{"error halfway, rest in the older list", nil, map[string]string{row(30): ""}, func(d map[string]any) {
			for i := byte(1); i <= n; i++ {
				old(d, 3, i)
			}
		}, n, 0, "some MAC addresses"},
		{"no newer list", nil, map[string]string{oidQFdbPort: ""}, func(d map[string]any) { old(d, 5, 60) }, 0, 1, ""},
		{"no list at all", nil, map[string]string{oidQFdbPort: "", oidFdbPort: ""}, nil, 0, 0, allMACs},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := testSwitch()
			for i := byte(1); i <= n; i++ {
				learn(data, 3, i)
			}
			if tc.with != nil {
				tc.with(data)
			}
			useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"pub": data}, less: tc.less, jump: tc.jump}))
			cfg := &snmpCfg{Version: "2c", Community: "pub"}
			d, err := cfg.read(t.Context(), "192.0.2.2")
			if err != nil {
				t.Fatal(err)
			}
			if a, b := len(portOf(d, "3").MACs), len(portOf(d, "5").MACs); a != tc.want || b != tc.p5 || d.Part != tc.part {
				t.Errorf("%d and %d addresses, %q", a, b, d.Part)
			}
			again, err := cfg.readDevices(t.Context(), "192.0.2.2", d, false)
			if (err != nil) != (tc.part == allMACs) || err == nil && (len(portOf(again, "3").MACs) != tc.want || again.Part != tc.part) {
				t.Errorf("only the devices: %v %+v", err, again)
			}
		})
	}
}

func TestSNMPCisco(t *testing.T) {
	data, vlan := testSwitch(), map[string]any{oidBasePort + ".7": 107, oidFdbPort + "." + fdbIdx(9): 7, oidFdbStatus + "." + fdbIdx(9): 3}
	data[oidSysObject] = oidCisco + "1.1208"
	data[oidVTPStates+".1.20"], data[oidVTPStates+".1.1002"] = 1, 1
	useSwitch(t, startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"pub": data, "pub@20": vlan}}))
	d, err := (&snmpCfg{Version: "2c", Community: "pub"}).read(t.Context(), "192.0.2.2")
	if err != nil || d.Part != "" || !slices.Equal(portOf(d, "gi1/0/7").MACs, []string{"02:00:00:00:00:09"}) {
		t.Fatalf("%v %+v", err, d)
	}
}

func TestSNMPPortNames(t *testing.T) {
	for in, want := range map[string]string{"gigabitEthernet 1/0/7 : copper": "gigabitEthernet 1/0/7", "Slot: 0 Port: 7 Gigabit - Level": "7",
		"RMON Port 12 on Unit 1": "12", "Port 5": "5", "ether3": "ether3", "GigabitEthernet1/0/24": "GigabitEthernet1/0/24", "": ""} {
		if got := shortPort(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
	for _, x := range []struct {
		a, b string
		same bool
	}{{"gi0/7", "7", true}, {"7", "7", true}, {"GI0/7", "gi0/7", true}, {"gigabitEthernet 1/0/7", "7", true}, {"gi1/0/7", "gi2/0/7", false},
		{"SFP1", "1", false}, {"te1/0/1", "1", false}, {"7", "8", false}, {"", "", false}, {"ether3", "3", true}} {
		if samePort(x.a, x.b) != x.same {
			t.Errorf("%q and %q", x.a, x.b)
		}
	}
}

func TestSNMPNumberedPorts(t *testing.T) {
	ports := map[int]*swPort{1: {Name: "0/8", Alias: "Port 8"}, 2: {Name: "0/3", Alias: "Port 4"}, 3: {Name: "0/5", Alias: "Printer"},
		7: {Name: "0/9"}, 4: {Name: "1/0/1", Alias: "Port 1"}, 5: {Name: "2/0/1", Alias: "Port 1"}, 6: {Name: "sfp1", Alias: "Port 1"}}
	for _, p := range ports {
		p.Type = 6
	}
	numberPorts(ports)
	for i, want := range map[int]string{7: "0/9 ", 1: "8 ", 2: "0/3 Port 4", 3: "0/5 Printer", 4: "1/0/1 Port 1", 5: "2/0/1 Port 1", 6: "sfp1 Port 1"} {
		if got := ports[i].Name + " " + ports[i].Alias; got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
	if !ports[1].is("0/8") || !ports[1].is("8") || ports[1].is("0/7") {
		t.Error("port 8 by its other names")
	}
	ports = map[int]*swPort{1: {Name: "gigabitEthernet 1/0/1", Type: 6}, 2: {Name: "gigabitEthernet 1/0/9", Alias: "gigabitEthernet 1/0/9", Type: 6},
		3: {Name: "Te1/0/25", Alias: "NAS", Type: 6}, 4: {Name: "Vlan-interface1", Type: 6}, 5: {Name: "3/1", Type: 161}, 6: {Name: "ether3", Type: 6}}
	numberPorts(ports)
	for i, want := range map[int]string{1: "1 ", 2: "9 ", 3: "25 NAS", 4: "Vlan-interface1 ", 5: "3/1 ", 6: "ether3 "} {
		if got := ports[i].Name + " " + ports[i].Alias; got != want {
			t.Errorf("%q, not %q", got, want)
		}
	}
	if !ports[2].is("gigabitEthernet 1/0/9") || !ports[3].is("te1/0/25") {
		t.Error("the whole name is not known")
	}
	for n, want := range map[string]bool{"Vlan-interface1": false, "Vlan1": false, "vlan 20": false, "vlan-trunk": true, "ether1": true} {
		if (&swPort{Name: n, Type: 6}).physical() != want {
			t.Errorf("%s: a port is %v", n, !want)
		}
	}
}

func TestSNMPErrors(t *testing.T) {
	user := &gosnmp.UsmSecurityParameters{UserName: "coremon", AuthoritativeEngineID: testEngine, AuthoritativeEngineBoots: 1, AuthoritativeEngineTime: 10,
		AuthenticationProtocol: gosnmp.SHA, AuthenticationPassphrase: "first-pass", PrivacyProtocol: gosnmp.AES, PrivacyPassphrase: "second-pass"}
	useSwitch(t, startSwitch(t, &fakeSwitch{user: user, tables: map[string]map[string]any{"": testSwitch()}}))
	cfg := &snmpCfg{Version: "3", User: "coremon", Auth: "SHA", AuthPass: "wrong-pass", Priv: "AES-128", PrivPass: "second-pass"}
	if _, err := cfg.read(t.Context(), "192.0.2.2"); err == nil || !strings.HasPrefix(snmpErrText(err, cfg), "No answer.") {
		t.Errorf("wrong password: %v", err)
	}
}

func TestSNMPSuggestions(t *testing.T) {
	s, pve, c, now := healthHost(t)
	do := func(path, body string, want int) string {
		t.Helper()
		m := "POST"
		if body == "" {
			m = "GET"
		}
		code, b := c.do(m, "/api/ui/"+path, body)
		if code != want {
			t.Fatalf("%s %s: %d %s", path, body, code, b)
		}
		return b
	}
	add := func(body string) string {
		t.Helper()
		var v struct{ ID string }
		_ = json.Unmarshal([]byte(do("locals", body, 200)), &v)
		return v.ID
	}
	sw := add(`{"name":"sw-core","address":"192.0.2.2","switch":true}`)
	attic := add(`{"name":"sw-attic","address":"192.0.2.3","switch":true}`)
	nas := add(`{"name":"nas","address":"192.0.2.30"}`)
	tv := add(`{"name":"tv","address":"192.0.2.31"}`)
	cam := add(`{"name":"cam","address":"192.0.2.32"}`)
	pve.Facts.NIC = &proto.NIC{Iface: "vmbr0", MAC: "02:00:00:00:00:01"}
	pve.Guests.Guests[0].MACs = []string{"02:00:00:00:00:02"}
	s.net.mu.Lock()
	s.net.f.Hosts = map[string]*netHost{"192.0.2.30": {IP: "192.0.2.30", MAC: "02:00:00:00:00:03", Up: true},
		"192.0.2.31": {IP: "192.0.2.31", MAC: "02:00:00:00:00:04", Up: true}, "192.0.2.32": {IP: "192.0.2.32", MAC: "02:00:00:00:00:05", Up: true}}
	s.net.mu.Unlock()
	old := ownMACs
	ownMACs = func() map[string]bool { return map[string]bool{"02:00:00:00:00:02": true} } // the master is a guest of pve1
	t.Cleanup(func() { ownMACs = old })

	data := testSwitch()
	learn(data, 1, 1, 2)      // pve1 with its guest
	learn(data, 2, 3)         // nas alone
	learn(data, 3, 4, 77)     // tv and something unknown
	learn(data, 5, 50, 5, 60) // sw-attic, with cam behind it
	hears(data, 25, 1, 50, "sw-attic", 0x20)
	f := startSwitch(t, &fakeSwitch{tables: map[string]map[string]any{"s3cret": data}})
	useSwitch(t, f)

	do("locals/"+nas+"/snmp", `{"version":"2c","community":"s3cret"}`, 409)
	do("locals/"+sw+"/snmp", `{"version":"2c"}`, 400)
	do("locals/"+sw+"/snmp", `{"version":"3","user":"u","auth":"MD5","auth_pass":"12345678","priv":"AES-128","priv_pass":"12345678"}`, 400)
	do("locals/"+sw+"/snmp", `{"version":"3","user":"u","auth":"SHA","auth_pass":"1234567","priv":"AES-128","priv_pass":"12345678"}`, 400)
	if b := do("locals/"+sw+"/snmp", `{"version":"2c","community":"s3cret","test":true}`, 200); !strings.Contains(b, `"ports":8,"up":7`) || s.st.st.SNMP[sw] != nil {
		t.Fatalf("test: %s", b)
	}
	do("locals/"+sw+"/snmp", `{"version":"2c","community":"s3cret"}`, 200)
	wait := func() {
		t.Helper()
		for range 200 {
			s.st.mu.Lock()
			st := s.snmpData(sw)
			s.st.mu.Unlock()
			if !st.reading && (st.data != nil || st.err != "") {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("not read")
	}
	wait()

	tips := func() map[string]string {
		s.st.mu.Lock()
		defer s.st.mu.Unlock()
		out := map[string]string{}
		for _, x := range s.viaTips() {
			if x.Kind == tipLink {
				out[x.Device.Name] = x.To.Name + " " + x.Port
			}
		}
		return out
	}
	got := tips()
	if len(got) != 3 || got["pve1"] != "sw-core 1" || got["nas"] != "sw-core 2" || got["sw-attic"] != "sw-core 5" {
		t.Fatalf("suggestions: %v", got)
	}
	// Not known where the master is: a switch can be on either side.
	ownMACs = func() map[string]bool { return nil }
	if got := tips(); got["sw-attic"] != "" || got["nas"] == "" {
		t.Errorf("without the master: %v", got)
	}
	ownMACs = func() map[string]bool { return map[string]bool{"02:00:00:00:00:32": true} } // behind sw-attic
	if got := tips(); got["sw-attic"] != "" {
		t.Errorf("the wrong way round: %v", got)
	}

	do("via/accept", `{"keys":["`+nas+"|"+sw+`"]}`, 200)
	if w := s.wire(nas); w.ViaPort != "2" || s.viaOf(nas) != sw {
		t.Errorf("accepted: %+v", w)
	}
	do("locals/"+nas, `{"via_port":"2"}`, 200)
	do("locals/"+tv, `{"via":"`+sw+`","via_port":"77"}`, 200)
	do("locals/"+cam, `{"via":"`+sw+`"}`, 200)
	if got := tips(); got["cam"] != "" {
		t.Errorf("cam can be behind sw-attic: %v", got)
	}
	do("locals/"+cam, `{"via":"`+attic+`"}`, 200)
	if got := tips(); got["nas"] != "" {
		t.Errorf("port 2 is gi1/0/2: %v", got)
	}
	// Connected, but without a port: also when it is not alone there.
	do("locals/"+tv, `{"via_port":""}`, 200)
	if got := tips(); got["tv"] != "sw-core 3" {
		t.Errorf("port of a connected device: %v", got)
	}
	if v := s.snmpViewOf(sw, maxPortShown); len(v.Elsewhere) != 0 || !v.Ports[2].Devices[0].NoPort || v.Ports[2].Devices[0].Name != "tv" || v.Ports[2].Uplink {
		t.Errorf("no port set: %+v", v)
	}
	do("locals/"+sw, `{"via":"`+attic+`"}`, 200)
	if v := s.snmpViewOf(sw, maxPortShown); !v.Ports[4].Uplink || v.Ports[4].Devices[0].Name != "sw-attic" || v.Ports[0].Uplink {
		t.Errorf("uplink: %+v", v.Ports[4])
	}
	do("locals/"+sw, `{"via":""}`, 200)
	if n, at := s.snmpNext(now); n != 1 || at.Before(now.Add(15*time.Minute)) || at.After(now.Add(16*time.Minute)) {
		t.Errorf("next reading: %d %v", n, at)
	}
	if _, b := c.do("GET", "/api/ui/upcoming", ""); !strings.Contains(b, "1 switch · every 15 minutes") {
		t.Errorf("upcoming: %s", b)
	}
	do("locals/"+tv, `{"via_port":"77"}`, 200)
	do("locals/"+nas, `{"via_port":"4"}`, 200)
	if got := tips(); got["nas"] != "sw-core 2" {
		t.Errorf("moved to another port: %v", got)
	}
	do("locals/"+nas, `{"via_port":"2"}`, 200)

	if b := do("agents/"+sw, "", 200); !strings.Contains(b, `"snmp_ports":8`) {
		t.Errorf("number of ports from the switch: %s", b)
	}
	var page switchesView
	s.st.st.Locals[cam].IsSwitch = true
	if b := do("network/switches", "", 200); strings.Contains(b, "s3cret") || json.Unmarshal([]byte(b), &page) != nil || len(page.Switches) != 1 ||
		page.Switches[0].Dev.ID != sw || len(page.Switches[0].SNMP.Ports) != 8 || !slices.ContainsFunc(page.Without, func(r devRef) bool { return r.ID == cam }) {
		t.Errorf("all switches: %s", b)
	}
	s.st.st.Locals[cam].IsSwitch = false

	// The tv as an access point: alone on port 3 with something unknown.
	behind := func(id string) (v apView) {
		t.Helper()
		if err := json.Unmarshal([]byte(do("network/behind/"+id, "", 200)), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := behind(tv); v.Switch != nil {
		t.Errorf("not marked: %+v", v)
	}
	do("locals/"+tv, `{"ap":true}`, 200)
	if v := behind(tv); v.Switch == nil || v.Switch.ID != sw || v.Port != "3" || len(v.Others) != 0 || len(v.Devices) != 1 || v.Devices[0].MAC != "02:00:00:00:00:4d" {
		t.Errorf("behind the access point: %+v", v)
	}
	do("locals/"+tv, `{"ap":false}`, 200)
	// cam shares port 5 with sw-attic, until that is connected via cam.
	camVia := s.viaOf(cam)
	do("locals/"+cam, `{"ap":true,"via":""}`, 200)
	if v := behind(cam); !slices.Equal(v.Others, []string{"sw-attic"}) || len(v.Devices) != 0 {
		t.Errorf("shared port: %+v", v)
	}
	do("locals/"+attic, `{"via":"`+cam+`"}`, 200)
	if v := behind(cam); len(v.Others) != 0 || len(v.Devices) != 2 || v.Devices[0].ID != attic {
		t.Errorf("behind it in Coremon: %+v", v)
	}
	do("locals/"+attic, `{"via":""}`, 200)
	do("locals/"+cam, `{"ap":false,"via":"`+camVia+`"}`, 200)
	var v snmpView
	b := do("locals/"+sw+"/snmp", "", 200)
	if err := json.Unmarshal([]byte(b), &v); err != nil || strings.Contains(b, "s3cret") || strings.Contains(b, "community") {
		t.Fatalf("view: %v %s", err, b)
	}
	if len(v.Ports) != 8 || len(v.Elsewhere) != 1 || v.Elsewhere[0].Name != "tv" {
		t.Fatalf("view: %s", b)
	}
	if d := v.Ports[1].Devices; len(d) != 1 || d[0].Name != "nas" || !d[0].Set {
		t.Errorf("port 2: %+v", d)
	}
	if d := v.Ports[0].Devices; len(d) != 2 || d[0].Name != "pve1" || d[1].Name != "web" || d[1].On != "pve1" {
		t.Errorf("port 1: %+v", d)
	}
	if d := v.Ports[4].Devices; len(d) != 3 || d[0].Name != "sw-attic" || !d[0].LLDP || d[1].Name != "cam" || d[2].MAC != "02:00:00:00:00:3c" {
		t.Errorf("port 5: %+v", d)
	}

	// An hour old: shown, but no longer used.
	s.st.mu.Lock()
	if x := s.snmpFinds(s.viaPlaces(), now.Add(2*time.Hour)); len(x) != 0 {
		t.Errorf("used old results: %v", x)
	}
	raw, _ := json.Marshal(s.st.st)
	s.st.mu.Unlock()
	if !strings.Contains(string(raw), "s3cret") {
		t.Error("the settings are not kept")
	}
	if _, b := c.do("GET", "/api/ui/overview", ""); strings.Contains(b, "s3cret") {
		t.Error("the community is in the overview")
	}

	do("locals/"+sw+"/snmp", `{"version":"2c"}`, 200) // keeps the community
	if s.st.st.SNMP[sw].Community != "s3cret" {
		t.Error("lost the community")
	}
	wait()
	do("locals/"+sw, `{"switch":false}`, 200)
	if s.st.st.SNMP[sw] != nil || s.snmpData(sw).data != nil {
		t.Error("kept the settings of a device that is no switch")
	}
	log, _ := os.ReadFile(filepath.Join(s.cfg.DataDir, "audit.jsonl"))
	if !strings.Contains(string(log), "device.snmp_set") || !strings.Contains(string(log), "SNMP settings removed") || strings.Contains(string(log), "s3cret") {
		t.Error("audit log")
	}
}

// A device on another network can have the same address as one on ours.
func TestSNMPNotThroughProbe(t *testing.T) {
	s, _, c, _ := healthHost(t)
	s.st.st.Locals = map[string]*LocalDevice{"l_00000000000000e5": {ID: "l_00000000000000e5", Name: "far", Checks: Checks{Address: "192.0.2.2", Probe: "a_00000000000000e1"}, wiring: wiring{IsSwitch: true}}}
	if code, _ := c.do("POST", "/api/ui/locals/l_00000000000000e5/snmp", `{"version":"2c","community":"x"}`); code != 409 {
		t.Errorf("set up for a device behind a probe: %d", code)
	}
	s.st.st.SNMP = map[string]*snmpCfg{"l_00000000000000e5": {Version: "2c", Community: "x"}}
	s.snmpTick(time.Now())
	if len(s.snmp.m) != 0 {
		t.Error("read a device behind a probe")
	}
}

func TestSNMPOnlyReads(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	writes := regexp.MustCompile(`\.Set\(|SetRequest|SendTrap|InformRequest|SnmpEncodePacket`)
	n := 0
	for _, f := range files {
		b, _ := os.ReadFile(f)
		if strings.HasSuffix(f, "_test.go") || !strings.Contains(string(b), `"github.com/gosnmp/gosnmp"`) {
			continue
		}
		n++
		if m := writes.Find(b); m != nil {
			t.Errorf("%s: %s", f, m)
		}
	}
	if n != 1 {
		t.Errorf("%d files use SNMP", n)
	}
}
