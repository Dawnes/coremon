package master

// Reading a switch over SNMP: its ports, the MAC addresses on each port and the
// neighbours it hears. Coremon only ever reads; TestSNMPOnlyReads guards that.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gosnmp/gosnmp"

	"coremon/internal/proto"
)

type snmpCfg struct {
	Version   string `json:"version"` // "3" or "2c"
	Community string `json:"community,omitempty"`
	User      string `json:"user,omitempty"`
	Auth      string `json:"auth,omitempty"`
	AuthPass  string `json:"auth_pass,omitempty"`
	Priv      string `json:"priv,omitempty"`
	PrivPass  string `json:"priv_pass,omitempty"`
}

var snmpAuth = map[string]gosnmp.SnmpV3AuthProtocol{
	"SHA": gosnmp.SHA, "SHA-224": gosnmp.SHA224, "SHA-256": gosnmp.SHA256, "SHA-384": gosnmp.SHA384, "SHA-512": gosnmp.SHA512,
}

// Cisco and a few others make the longer keys in their own way.
var snmpPriv = map[string]gosnmp.SnmpV3PrivProtocol{
	"AES-128": gosnmp.AES, "AES-192": gosnmp.AES192, "AES-256": gosnmp.AES256, "AES-192-C": gosnmp.AES192C, "AES-256-C": gosnmp.AES256C,
	"DES": gosnmp.DES, // the only choice on some switches
}

const (
	snmpReadTime = 2 * time.Minute
	snmpTestTime = 20 * time.Second
	maxSNMPRows  = 20000
	maxSNMPPorts = 1024
	maxCiscoVLAN = 64
)

var snmpTarget = func(addr string) (string, uint16) { return addr, 161 }

const (
	oidSysDescr  = ".1.3.6.1.2.1.1.1.0"
	oidSysObject = ".1.3.6.1.2.1.1.2.0"
	oidSysName   = ".1.3.6.1.2.1.1.5.0"
	oidSysUpTime = ".1.3.6.1.2.1.1.3.0"

	oidIfDescr  = ".1.3.6.1.2.1.2.2.1.2"
	oidIfType   = ".1.3.6.1.2.1.2.2.1.3"
	oidIfSpeed  = ".1.3.6.1.2.1.2.2.1.5"
	oidIfMAC    = ".1.3.6.1.2.1.2.2.1.6"
	oidIfAdmin  = ".1.3.6.1.2.1.2.2.1.7"
	oidIfOper   = ".1.3.6.1.2.1.2.2.1.8"
	oidIfChange = ".1.3.6.1.2.1.2.2.1.9"
	oidIfName   = ".1.3.6.1.2.1.31.1.1.1.1"
	oidIfHigh   = ".1.3.6.1.2.1.31.1.1.1.15"
	oidIfAlias  = ".1.3.6.1.2.1.31.1.1.1.18"
	oidBridgeID = ".1.3.6.1.2.1.17.1.1.0"

	oidBasePort   = ".1.3.6.1.2.1.17.1.4.1.2"
	oidFdbPort    = ".1.3.6.1.2.1.17.4.3.1.2"
	oidFdbStatus  = ".1.3.6.1.2.1.17.4.3.1.3"
	oidQFdbPort   = ".1.3.6.1.2.1.17.7.1.2.2.1.2"
	oidQFdbStatus = ".1.3.6.1.2.1.17.7.1.2.2.1.3"

	oidARP      = ".1.3.6.1.2.1.4.22.1.2"
	oidNeighbor = ".1.3.6.1.2.1.4.35.1.4" // its successor

	oidLLDPChassis = ".1.0.8802.1.1.2.1.3.2.0"
	oidLLDPLocal   = ".1.0.8802.1.1.2.1.3.7.1"
	oidLLDPRemote  = ".1.0.8802.1.1.2.1.4.1.1"
	oidLLDPRemAddr = ".1.0.8802.1.1.2.1.4.2.1.3"

	oidCisco     = ".1.3.6.1.4.1.9."
	oidVTPStates = ".1.3.6.1.4.1.9.9.46.1.3.1.1.2"
)

type snmpClient struct {
	g      *gosnmp.GoSNMP
	noBulk bool // some small switches only answer one value at a time

	cut     bool // a list ended too early
	refused bool // or did not even start
}

func (c *snmpCfg) dial(ctx context.Context, addr, vlan string) (*snmpClient, error) {
	host, port := snmpTarget(addr)
	g := &gosnmp.GoSNMP{Target: host, Port: port, Transport: "udp", Context: ctx, Timeout: 3 * time.Second, Retries: 1,
		MaxOids: 60, MaxRepetitions: 20}
	if c.Version == "3" {
		g.Version, g.SecurityModel, g.MsgFlags = gosnmp.Version3, gosnmp.UserSecurityModel, gosnmp.AuthPriv
		g.SecurityParameters = &gosnmp.UsmSecurityParameters{UserName: c.User,
			AuthenticationProtocol: snmpAuth[c.Auth], AuthenticationPassphrase: c.AuthPass,
			PrivacyProtocol: snmpPriv[c.Priv], PrivacyPassphrase: c.PrivPass}
		if vlan != "" {
			g.ContextName = "vlan-" + vlan
		}
	} else {
		g.Version, g.Community = gosnmp.Version2c, c.Community
		if vlan != "" {
			g.Community += "@" + vlan
		}
	}
	if err := g.Connect(); err != nil {
		return nil, err
	}
	return &snmpClient{g: g}, nil
}

func (c *snmpClient) close() { _ = c.g.Close() }

func (c *snmpClient) get(oids ...string) (map[string]gosnmp.SnmpPDU, error) {
	res, err := c.g.Get(oids)
	if err != nil {
		return nil, err
	}
	out := map[string]gosnmp.SnmpPDU{}
	for _, v := range res.Variables {
		out[v.Name] = v
	}
	return out, nil
}

// walk calls f with the part of the OID below root. Not every switch keeps to
// the order of the numbers, so it goes on for as long as there is something new.
func (c *snmpClient) walk(root string, f func(idx string, v gosnmp.SnmpPDU)) error {
	seen := map[string]bool{}
	at, bulk, again := root, !c.noBulk, false
	early := func() error {
		if len(seen) > 0 {
			c.cut = true
		} else {
			c.refused = true
		}
		return nil
	}
	for {
		var res *gosnmp.SnmpPacket
		var err error
		if bulk {
			res, err = c.g.GetBulk([]string{at}, 0, c.g.MaxRepetitions)
		} else {
			res, err = c.g.GetNext([]string{at})
		}
		if err != nil {
			if bulk && len(seen) == 0 && c.g.Context.Err() == nil {
				c.noBulk, bulk = true, false
				continue
			}
			return err
		}
		if res.Error == gosnmp.NoSuchName {
			return nil
		}
		if res.Error != gosnmp.NoError || len(res.Variables) == 0 {
			if bulk {
				bulk = false
				continue
			}
			return early()
		}
		news := false
		for _, v := range res.Variables {
			idx, ok := strings.CutPrefix(v.Name, root+".")
			if !ok || v.Type == gosnmp.EndOfMibView || v.Type == gosnmp.NoSuchObject || v.Type == gosnmp.NoSuchInstance {
				return nil
			}
			at = v.Name
			if seen[idx] {
				continue
			}
			if len(seen) >= maxSNMPRows {
				return early()
			}
			seen[idx], news = true, true
			f(idx, v)
		}
		if news {
			again = false
			continue
		}
		// It goes round in circles: once more, from the highest number.
		last := root + "." + slices.MaxFunc(slices.Collect(maps.Keys(seen)), func(a, b string) int {
			return slices.Compare(oidNumbers(a), oidNumbers(b))
		})
		if again || at == last {
			return early()
		}
		at, again = last, true
	}
}
func pduInt(v gosnmp.SnmpPDU) int {
	switch v.Value.(type) {
	case int, uint, int32, uint32, int64, uint64:
		n := gosnmp.ToBigInt(v.Value)
		if n.IsInt64() {
			return int(n.Int64())
		}
	}
	return 0
}

func pduBytes(v gosnmp.SnmpPDU) []byte {
	b, _ := v.Value.([]byte)
	return b
}

func pduText(v gosnmp.SnmpPDU, max int) string { return cleanText(string(pduBytes(v)), max) }

func macText(b []byte) string {
	if len(b) != 6 || (b[0] == 0 && b[1] == 0 && b[2] == 0 && b[3] == 0 && b[4] == 0 && b[5] == 0) {
		return ""
	}
	return net.HardwareAddr(b).String()
}

func oidNumbers(idx string) []int {
	var out []int
	for _, p := range strings.Split(idx, ".") {
		n, err := strconv.Atoi(p)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

// oidMAC: the last six numbers of a forwarding table index.
func oidMAC(idx string) string {
	n := oidNumbers(idx)
	if len(n) < 6 {
		return ""
	}
	b := make([]byte, 6)
	for i, x := range n[len(n)-6:] {
		if x < 0 || x > 255 {
			return ""
		}
		b[i] = byte(x)
	}
	return macText(b)
}

type swPort struct {
	Index     int
	Name      string // short, as in "Connected via … port …"
	Full      string // the whole name, when Name is only its number
	Names     []string
	Alias     string // given on the switch
	Type      int
	Off, Up   bool
	Speed     int // Mbit/s
	MACs      []string
	Neighbors []proto.Neighbor
}

func (p *swPort) physical() bool {
	return slices.Contains([]int{6, 62, 69, 117}, p.Type) && !vlanPort.MatchString(p.Name)
}

// swData is what one read of a switch gave. It never changes afterwards.
type swData struct {
	Name  string
	Info  devInfo
	Mute  bool               // it stopped answering before telling that
	Hears map[string]devInfo // what others announce to it, by MAC address; also see the neighbours of a port
	Ports []*swPort
	Own   map[string]bool   // its own MAC addresses
	Part  string            // what may be missing
	Addrs map[string]string // IP address to MAC address
}

func (c *snmpCfg) read(ctx context.Context, addr string) (*swData, error) {
	cl, err := c.dial(ctx, addr, "")
	if err != nil {
		return nil, err
	}
	defer cl.close()
	d := &swData{Own: map[string]bool{}}
	sys, err := cl.get(oidSysDescr, oidSysObject, oidSysName)
	if err != nil {
		return nil, err
	}
	d.Name = pduText(sys[oidSysName], 128)
	object, _ := sys[oidSysObject].Value.(string)

	ports, err := cl.ports(d)
	if err != nil {
		return nil, err
	}
	if v, err := cl.get(oidBridgeID, oidLLDPChassis); err == nil {
		for _, x := range v {
			if m := macText(pduBytes(x)); m != "" {
				d.Own[m] = true
			}
		}
	}
	if err := c.devices(ctx, cl, addr, object, d, ports); err != nil {
		return nil, err
	}
	d.Addrs, _ = cl.addrs()
	for ip, m := range d.Addrs {
		if d.Own[m] {
			delete(d.Addrs, ip)
		}
	}
	var ok bool
	d.Info, ok = cl.info(pduText(sys[oidSysDescr], 256), object)
	d.Mute = !ok
	if strings.HasPrefix(object, oidMikroTik) {
		d.Hears = cl.hears()
	}
	return d, nil
}

const allMACs = "the MAC addresses"

func addMAC(to map[int]map[string]bool, port int, m string) {
	if to[port] == nil {
		to[port] = map[string]bool{}
	}
	to[port][m] = true
}

// devices finds what is on each port, and fills d.Ports.
func (c *snmpCfg) devices(ctx context.Context, cl *snmpClient, addr, object string, d *swData, ports map[int]*swPort) error {
	base := map[int]int{}
	macs := map[int]map[string]bool{}
	cl.cut, cl.refused = false, false
	err := cl.macs(d, base, macs, oidQFdbPort, oidQFdbStatus)
	if ctx.Err() == nil { // the older list may know more
		known, older := map[string]bool{}, map[int]map[string]bool{}
		for _, m := range macs {
			maps.Copy(known, m)
		}
		err2 := cl.macs(d, base, older, oidFdbPort, oidFdbStatus)
		for i, l := range older {
			for m := range l {
				if !known[m] {
					addMAC(macs, i, m)
				}
			}
		}
		if len(known) == 0 && err == nil {
			err = err2
		}
	}
	if ctx.Err() == nil && strings.HasPrefix(object, oidCisco) {
		err = errors.Join(err, c.ciscoMACs(ctx, cl, addr, d, macs))
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	switch {
	case len(macs) == 0 && (err != nil || cl.cut || cl.refused):
		d.Part = allMACs
	case err != nil || cl.cut:
		d.Part = "some MAC addresses"
	}
	for i, m := range macs {
		if p := ports[i]; p != nil {
			p.MACs = slices.Sorted(maps.Keys(m))
		}
	}
	if err := cl.neighbors(ports, base); err != nil && ctx.Err() != nil {
		return err
	}
	for _, i := range slices.Sorted(maps.Keys(ports)) {
		if p := ports[i]; p.physical() || len(p.MACs)+len(p.Neighbors) > 0 {
			d.Ports = append(d.Ports, p)
		}
	}
	return nil
}

// readDevices only asks what is on the ports; the rest comes from old.
func (c *snmpCfg) readDevices(ctx context.Context, addr string, old *swData, noBulk bool) (*swData, error) {
	cl, err := c.dial(ctx, addr, "")
	if err != nil {
		return nil, err
	}
	defer cl.close()
	cl.noBulk = noBulk
	sys, err := cl.get(oidSysObject)
	if err != nil {
		return nil, err
	}
	object, _ := sys[oidSysObject].Value.(string)
	d := *old
	d.Ports, d.Part = nil, ""
	ports := map[int]*swPort{}
	for _, p := range old.Ports {
		n := *p
		n.MACs, n.Neighbors = nil, nil
		ports[p.Index] = &n
	}
	if err := c.devices(ctx, cl, addr, object, &d, ports); err != nil {
		return nil, err
	}
	if d.Part == allMACs {
		return nil, errors.New("could not read " + d.Part)
	}
	return &d, nil
}

// addrs: a router knows the MAC address of every device it talks to.
func (cl *snmpClient) addrs() (map[string]string, error) {
	out := map[string]string{}
	add := func(ip []int, v gosnmp.SnmpPDU) {
		m := macText(pduBytes(v))
		if a := canonIP(fmt.Sprintf("%d.%d.%d.%d", ip[0], ip[1], ip[2], ip[3])); a != "" && m != "" && m != "ff:ff:ff:ff:ff:ff" {
			out[a] = m
		}
	}
	err := cl.walk(oidARP, func(idx string, v gosnmp.SnmpPDU) {
		if n := oidNumbers(idx); len(n) == 5 { // interface, address
			add(n[1:], v)
		}
	})
	if err != nil || len(out) > 0 {
		return out, err
	}
	err = cl.walk(oidNeighbor, func(idx string, v gosnmp.SnmpPDU) {
		if n := oidNumbers(idx); len(n) == 7 && n[1] == 1 && n[2] == 4 { // interface, kind, length, address
			add(n[3:], v)
		}
	})
	return out, err
}

func (c *snmpCfg) readAddrs(ctx context.Context, addr string, noBulk bool) (map[string]string, error) {
	cl, err := c.dial(ctx, addr, "")
	if err != nil {
		return nil, err
	}
	defer cl.close()
	cl.noBulk = noBulk
	return cl.addrs()
}

func (cl *snmpClient) ports(d *swData) (map[int]*swPort, error) {
	ports := map[int]*swPort{}
	column := func(root string, f func(p *swPort, v gosnmp.SnmpPDU)) error {
		return cl.walk(root, func(idx string, v gosnmp.SnmpPDU) {
			if i, err := strconv.Atoi(idx); err == nil && ports[i] != nil {
				f(ports[i], v)
			}
		})
	}
	err := cl.walk(oidIfType, func(idx string, v gosnmp.SnmpPDU) {
		if i, err := strconv.Atoi(idx); err == nil && len(ports) < maxSNMPPorts {
			ports[i] = &swPort{Index: i, Type: pduInt(v)}
		}
	})
	if err != nil {
		return nil, err
	}
	if len(ports) == 0 {
		return nil, errNoPorts
	}
	ifName, ifDescr := map[int]string{}, map[int]string{}
	for _, c := range []struct {
		oid string
		f   func(p *swPort, v gosnmp.SnmpPDU)
	}{
		{oidIfDescr, func(p *swPort, v gosnmp.SnmpPDU) { ifDescr[p.Index] = pduText(v, 128) }},
		{oidIfAdmin, func(p *swPort, v gosnmp.SnmpPDU) { p.Off = pduInt(v) == 2 }},
		{oidIfOper, func(p *swPort, v gosnmp.SnmpPDU) { p.Up = pduInt(v) == 1 }},
		{oidIfSpeed, func(p *swPort, v gosnmp.SnmpPDU) { p.Speed = pduInt(v) / 1000000 }},
		{oidIfMAC, func(p *swPort, v gosnmp.SnmpPDU) {
			if m := macText(pduBytes(v)); m != "" {
				d.Own[m] = true
			}
		}},
		{oidIfName, func(p *swPort, v gosnmp.SnmpPDU) { ifName[p.Index] = pduText(v, 128) }},
		{oidIfHigh, func(p *swPort, v gosnmp.SnmpPDU) {
			if n := pduInt(v); n > 0 {
				p.Speed = n
			}
		}},
		{oidIfAlias, func(p *swPort, v gosnmp.SnmpPDU) { p.Alias = pduText(v, 64) }},
	} {
		if err := column(c.oid, c.f); err != nil && cl.g.Context.Err() != nil {
			return nil, err
		}
	}
	// Some switches give all ports the same name.
	count := map[string]int{}
	for _, n := range ifName {
		count[n]++
	}
	for i, p := range ports {
		name, descr := ifName[i], shortPort(ifDescr[i])
		if name == "" || count[name] > 1 {
			name = descr
		}
		if name = shortPort(name); name == "" {
			name = strconv.Itoa(i)
		}
		p.Name = name
		for _, n := range []string{ifName[i], ifDescr[i], descr, p.Alias} {
			if n = cleanPort(n); n != "" && !slices.Contains(p.Names, n) {
				p.Names = append(p.Names, n)
			}
		}
	}
	numberPorts(ports)
	return ports, nil
}

// checkPorts only asks for the state of the ports.
func (c *snmpCfg) checkPorts(ctx context.Context, addr string, noBulk bool) (*portCheck, bool, error) {
	cl, err := c.dial(ctx, addr, "")
	if err != nil {
		return nil, noBulk, err
	}
	defer cl.close()
	cl.noBulk = noBulk
	sys, err := cl.get(oidSysUpTime)
	if err != nil {
		return nil, noBulk, err
	}
	p := &portCheck{at: time.Now(), uptime: uint32(pduInt(sys[oidSysUpTime])), ports: map[int]portNow{}}
	column := func(root string, f func(n *portNow, v gosnmp.SnmpPDU)) error {
		return cl.walk(root, func(idx string, v gosnmp.SnmpPDU) {
			i, err := strconv.Atoi(idx)
			n, ok := p.ports[i]
			if err != nil || (!ok && root != oidIfOper) || len(p.ports) >= maxSNMPPorts && !ok {
				return
			}
			f(&n, v)
			p.ports[i] = n
		})
	}
	speeds := false
	for _, x := range []struct {
		oid string
		f   func(n *portNow, v gosnmp.SnmpPDU)
	}{
		{oidIfOper, func(n *portNow, v gosnmp.SnmpPDU) { n.Up = pduInt(v) == 1 }},
		{oidIfAdmin, func(n *portNow, v gosnmp.SnmpPDU) { n.Off = pduInt(v) == 2 }},
		{oidIfChange, func(n *portNow, v gosnmp.SnmpPDU) { n.Changed = uint32(pduInt(v)) }},
		{oidIfHigh, func(n *portNow, v gosnmp.SnmpPDU) {
			n.Speed = pduInt(v)
			speeds = speeds || n.Speed > 0
		}},
	} {
		if err := column(x.oid, x.f); err != nil {
			return nil, cl.noBulk, err
		}
	}
	if !speeds {
		if err := column(oidIfSpeed, func(n *portNow, v gosnmp.SnmpPDU) { n.Speed = pduInt(v) / 1000000 }); err != nil {
			return nil, cl.noBulk, err
		}
	}
	return p, cl.noBulk, nil
}

var (
	slotPort = regexp.MustCompile(`/(\d+)$`)
	vlanPort = regexp.MustCompile(`(?i)^vlan[-_ ]?(?:if|interface)?[-_ ]?\d+$`)
)

// numberPorts: "gigabitEthernet 1/0/9" is just port 9, as printed on the
// switch. Not when a number is there twice, as in a stack.
func numberPorts(ports map[int]*swPort) {
	number := map[*swPort]string{}
	count := map[string]int{}
	twice := false
	for _, p := range ports {
		if !p.physical() {
			continue
		}
		n := p.Name
		if m := slotPort.FindStringSubmatch(n); m != nil && m[1] != "0" {
			n = m[1]
			number[p] = n
		}
		count[n]++
		twice = twice || count[n] > 1
	}
	for p, n := range number {
		alias := cleanPort(p.Alias)
		if count[n] > 1 || (twice && alias != n) {
			continue
		}
		p.Full, p.Name = p.Name, n
		if alias == n || strings.EqualFold(shortPort(alias), p.Full) {
			p.Alias = ""
		}
	}
}

var portInText = regexp.MustCompile(`(?i)\bport:?\s*(\d+)\b`)

// shortPort: "gigabitEthernet 1/0/7 : copper" and "Slot: 0 Port: 7 Gigabit" are
// too long to be a port name.
func shortPort(p string) string {
	p, _, _ = strings.Cut(cleanPort(p), " : ")
	if len(strings.Fields(p)) > 2 {
		if m := portInText.FindStringSubmatch(p); m != nil {
			return m[1]
		}
	}
	return clipPort(p)
}

func clipPort(p string) string {
	if r := []rune(p); len(r) > maxPortName {
		p = string(r[:maxPortName])
	}
	return strings.TrimSpace(p)
}

// macs reads one forwarding table. base: bridge port to interface.
func (cl *snmpClient) macs(d *swData, base map[int]int, out map[int]map[string]bool, portOID, statusOID string) error {
	if len(base) == 0 {
		if err := cl.walk(oidBasePort, func(idx string, v gosnmp.SnmpPDU) {
			if i, err := strconv.Atoi(idx); err == nil {
				base[i] = pduInt(v)
			}
		}); err != nil {
			return err
		}
	}
	at := map[string]int{}
	if err := cl.walk(portOID, func(idx string, v gosnmp.SnmpPDU) { at[idx] = pduInt(v) }); err != nil {
		return err
	}
	if len(at) == 0 {
		return nil
	}
	if err := cl.walk(statusOID, func(idx string, v gosnmp.SnmpPDU) {
		if n := pduInt(v); n == 2 || n == 4 { // no longer valid, or its own
			delete(at, idx)
		}
	}); err != nil {
		return err
	}
	for idx, port := range at {
		m := oidMAC(idx)
		if m == "" || port <= 0 || d.Own[m] {
			continue
		}
		if i, ok := base[port]; ok {
			port = i
		}
		addMAC(out, port, m)
	}
	return nil
}

// ciscoMACs: many Cisco switches have a table per VLAN.
func (c *snmpCfg) ciscoMACs(ctx context.Context, cl *snmpClient, addr string, d *swData, out map[int]map[string]bool) error {
	var vlans []int
	if err := cl.walk(oidVTPStates, func(idx string, v gosnmp.SnmpPDU) {
		if n := oidNumbers(idx); len(n) == 2 && pduInt(v) == 1 && (n[1] < 1002 || n[1] > 1005) && len(vlans) < maxCiscoVLAN {
			vlans = append(vlans, n[1])
		}
	}); err != nil {
		return err
	}
	for _, v := range vlans {
		one, err := c.dial(ctx, addr, strconv.Itoa(v))
		if err != nil {
			return err
		}
		one.noBulk = cl.noBulk
		err = one.macs(d, map[int]int{}, out, oidFdbPort, oidFdbStatus)
		one.close()
		cl.cut = cl.cut || one.cut
		if err != nil {
			return err
		}
	}
	return nil
}

var lldpBits = []string{"", "repeater", "switch", "access point", "router", "phone", "cable modem", "host"}

func (cl *snmpClient) neighbors(ports map[int]*swPort, base map[int]int) error {
	type remote struct {
		n    proto.Neighbor
		port int
		kind int // of the chassis ID
		pk   int // of the port ID
		id   []byte
		pid  []byte
	}
	rem := map[string]*remote{}
	if err := cl.walk(oidLLDPRemote, func(idx string, v gosnmp.SnmpPDU) {
		n := oidNumbers(idx) // column, time, local port, number
		if len(n) != 4 || len(rem) > maxSNMPPorts {
			return
		}
		k := fmt.Sprintf("%d.%d", n[2], n[3])
		r := rem[k]
		if r == nil {
			r = &remote{port: n[2]}
			rem[k] = r
		}
		switch n[0] {
		case 4:
			r.kind = pduInt(v)
		case 5:
			r.id = pduBytes(v)
		case 6:
			r.pk = pduInt(v)
		case 7:
			r.pid = pduBytes(v)
		case 8:
			r.n.PortDesc = pduText(v, 128)
		case 9:
			r.n.Name = pduText(v, 128)
		case 10:
			r.n.Desc = pduText(v, 256)
		case 12:
			if b := pduBytes(v); len(b) > 0 {
				for i, t := range lldpBits {
					if t != "" && b[0]&(0x80>>i) != 0 {
						r.n.Types = append(r.n.Types, t)
					}
				}
			}
		}
	}); err != nil || len(rem) == 0 {
		return err
	}
	if err := cl.walk(oidLLDPRemAddr, func(idx string, _ gosnmp.SnmpPDU) {
		n := oidNumbers(idx) // time, local port, number, kind, length, address
		if len(n) != 9 || n[3] != 1 || n[4] != 4 {
			return
		}
		if r := rem[fmt.Sprintf("%d.%d", n[1], n[2])]; r != nil && len(r.n.IPs) < 8 {
			if ip := canonIP(fmt.Sprintf("%d.%d.%d.%d", n[5], n[6], n[7], n[8])); ip != "" {
				r.n.IPs = append(r.n.IPs, ip)
			}
		}
	}); err != nil {
		return err
	}
	// The port numbers of LLDP are its own: they are found by name first.
	local := map[int][]string{}
	if err := cl.walk(oidLLDPLocal, func(idx string, v gosnmp.SnmpPDU) {
		if n := oidNumbers(idx); len(n) == 2 && (n[0] == 3 || n[0] == 4) {
			local[n[1]] = append(local[n[1]], cleanPort(pduText(v, 128)))
		}
	}); err != nil {
		return err
	}
	byName := map[string]int{}
	for i, p := range ports {
		for _, n := range p.Names {
			if n = strings.ToLower(n); n == strings.ToLower(p.Alias) {
				continue
			}
			if _, twice := byName[n]; twice {
				byName[n] = 0
			} else {
				byName[n] = i
			}
		}
	}
	for _, k := range slices.Sorted(maps.Keys(rem)) {
		r, at := rem[k], 0
		for _, n := range local[r.port] {
			if at = byName[strings.ToLower(n)]; at != 0 {
				break
			}
		}
		if at == 0 {
			at = base[r.port]
		}
		if at == 0 {
			at = r.port
		}
		p := ports[at]
		if p == nil || len(p.Neighbors) >= maxNeighbors {
			continue
		}
		id := func(b []byte, mac bool) string {
			if m := macText(b); mac && m != "" {
				return m
			}
			return cleanText(string(b), 128)
		}
		r.n.Chassis, r.n.Port = strings.ToLower(id(r.id, r.kind == 4)), id(r.pid, r.pk == 3)
		r.n.Other = !slices.ContainsFunc(r.n.Types, func(t string) bool { return t == "switch" || t == "router" || t == "access point" })
		if r.n.Chassis != "" {
			p.Neighbors = append(p.Neighbors, r.n)
		}
	}
	return nil
}

var errNoPorts = errors.New("It answers, but shows no ports. Check what this user or community may read on the switch.")

func snmpErrText(err error, cfg *snmpCfg) string {
	t := err.Error()
	var dns *net.DNSError
	switch {
	case errors.Is(err, errNoPorts):
		return t
	case errors.As(err, &dns):
		return "The name of the switch was not found."
	case errors.Is(err, gosnmp.ErrUnknownUsername):
		return "The switch does not know this user name."
	case errors.Is(err, gosnmp.ErrWrongDigest), strings.Contains(t, "not authentic"):
		return "The first password or its type (SHA) is wrong."
	case errors.Is(err, gosnmp.ErrDecryption), strings.Contains(t, "decrypt"):
		return "The second password or the encryption is wrong."
	case errors.Is(err, gosnmp.ErrUnknownSecurityLevel):
		return "This user may not use a password with encryption (AuthPriv) on the switch."
	case strings.Contains(t, "refused"):
		return "SNMP is not switched on."
	case errors.Is(err, context.DeadlineExceeded), errors.Is(err, gosnmp.ErrMaxRetriesExceeded), strings.Contains(t, "timeout"):
		if cfg.Version == "3" {
			return "No answer. Check that SNMP v3 is switched on, that the switch allows the address of Coremon, and the passwords."
		}
		return "No answer. Check that SNMP v2c is switched on, that the switch allows the address of Coremon, and the community."
	}
	return "Reading failed: " + clip(cleanText(t, 200), 200)
}

// ---- brand, model and software version ----

const (
	oidMikroTik        = ".1.3.6.1.4.1.14988."
	oidMikroTikVersion = ".1.3.6.1.4.1.14988.1.1.4.4.0"
	oidMikroTikHears   = ".1.3.6.1.4.1.14988.1.1.11.1.1"

	oidTPLink         = ".1.3.6.1.4.1.11863."
	oidTPLinkHardware = ".1.3.6.1.4.1.11863.6.1.1.5.0"
	oidTPLinkSoftware = ".1.3.6.1.4.1.11863.6.1.1.6.0"

	// The list of hardware parts, the same for all brands.
	oidPartClass    = ".1.3.6.1.2.1.47.1.1.1.1.5"
	oidPartFirmware = ".1.3.6.1.2.1.47.1.1.1.1.9"
	oidPartSoftware = ".1.3.6.1.2.1.47.1.1.1.1.10"
	oidPartMaker    = ".1.3.6.1.2.1.47.1.1.1.1.12"
	oidPartModel    = ".1.3.6.1.2.1.47.1.1.1.1.13"

	partChassis = 3
)

// The registered numbers of the makers.
var brandNumbers = map[string]string{"9": "Cisco", "11": "HP", "674": "Dell", "4526": "Netgear", "6027": "Dell", "11863": "TP-Link",
	"14988": "MikroTik", "41112": "Ubiquiti", "47196": "HPE Aruba"}

var (
	// "USW-24P-250, 5.11.0.11599, Linux 3.6.5" and "ProCurve Switch 2626, revision H.10.83, ROM H.08.02"
	modelAndVersion = regexp.MustCompile(`^(.+?), (?i:revision |firmware |version )?[vV]?((?:[A-Z]{1,3}\.)?\d+(?:\.\w+)+)(?:,|\s|$)`)
	// "Ubiquiti UniFi UCG-Fiber 6.1.14 Linux 5.4.213 ipq9574"
	unifiLinux = regexp.MustCompile(`^(?:Ubiquiti )?UniFi (.+?) v?(\d+(?:\.\w+)+)(?: Linux .*)?$`)
	hwRevision = regexp.MustCompile(` [vV]?\d+(?:\.\d+)*$`) // "SG2016P 1.0"
	hasLetter  = regexp.MustCompile(`[A-Za-z]`)
	plainLinux = regexp.MustCompile(`^Linux \S+ \d+\.\d+`) // says nothing about the device
	ubiquiti   = regexp.MustCompile(`(?i)\bubnt\b|ubiquiti|^(?:us|usw)-\w|^usw `)
	noMaker    = regexp.MustCompile(`(?i)^0x|broadcom|^[^a-z]*$`)
)

type devInfo struct {
	Brand    string `json:"brand,omitempty"`
	Model    string `json:"model,omitempty"`
	Software string `json:"software,omitempty"`
}

func brandOf(object, text, maker string) string {
	if n, ok := strings.CutPrefix(object, ".1.3.6.1.4.1."); ok {
		n, _, _ = strings.Cut(n, ".")
		if b := brandNumbers[n]; b != "" && n != "41112" {
			return b
		} else if b != "" {
			maker = b
		}
	}
	all := text + " " + maker
	switch {
	case strings.Contains(strings.ToLower(all), "unifi"):
		return "Ubiquiti UniFi"
	case ubiquiti.MatchString(text) || ubiquiti.MatchString(maker):
		return "Ubiquiti"
	case noMaker.MatchString(maker):
		return ""
	}
	return maker
}

// readDescr: both is true when it clearly holds a model and a version.
func readDescr(descr string) (model, software string, both bool) {
	if m := modelAndVersion.FindStringSubmatch(descr); m != nil {
		return m[1], m[2], true
	}
	if m := unifiLinux.FindStringSubmatch(descr); m != nil {
		return m[1], m[2], true
	}
	if plainLinux.MatchString(descr) {
		return "", "", false
	}
	return descr, "", false
}

// info: what the switch says about itself. Not ok when it stopped answering.
func (cl *snmpClient) info(descr, object string) (i devInfo, ok bool) {
	if strings.HasPrefix(object, oidMikroTik) {
		v, err := cl.get(oidMikroTikVersion)
		if err != nil {
			return i, false
		}
		if ver := pduText(v[oidMikroTikVersion], 64); ver != "" {
			num, _, _ := strings.Cut(ver, " ")
			model, _, _ := strings.Cut(strings.TrimPrefix(descr, "RouterOS "), " "+num)
			return devInfo{brandOf(object, "", ""), model, "RouterOS " + ver}, true
		}
	}
	part, ok := cl.chassis()
	if !ok {
		return i, false
	}
	model, software, both := readDescr(descr)
	i = part
	if both {
		i.Model, i.Software = model, software
	} else if i.Model == "" {
		i.Model = model
	}
	i.Brand = brandOf(object, descr, part.Brand)
	if i.Brand == "" {
		i.Brand = brandOf("", part.Model, "")
	}
	if strings.HasPrefix(object, oidTPLink) {
		v, err := cl.get(oidTPLinkHardware, oidTPLinkSoftware)
		if err != nil {
			return devInfo{}, false
		}
		if hw := hwRevision.ReplaceAllString(pduText(v[oidTPLinkHardware], 128), ""); hasLetter.MatchString(hw) {
			i.Model = hw
		}
		i.Software = cmp.Or(pduText(v[oidTPLinkSoftware], 64), i.Software)
	}
	return i, true
}

func (cl *snmpClient) chassis() (i devInfo, ok bool) {
	first := ""
	err := cl.walk(oidPartClass, func(idx string, v gosnmp.SnmpPDU) {
		if pduInt(v) == partChassis && (first == "" || slices.Compare(oidNumbers(idx), oidNumbers(first)) < 0) {
			first = idx
		}
	})
	if err != nil || first == "" {
		return i, err == nil
	}
	at := func(col string) string { return col + "." + first }
	v, err := cl.get(at(oidPartMaker), at(oidPartModel), at(oidPartSoftware), at(oidPartFirmware))
	if err != nil {
		return i, false
	}
	i = devInfo{pduText(v[at(oidPartMaker)], 64), pduText(v[at(oidPartModel)], 128), pduText(v[at(oidPartSoftware)], 64)}
	if i.Software == "" { // some note it at a module
		if cl.walk(oidPartSoftware, func(_ string, v gosnmp.SnmpPDU) {
			if i.Software == "" {
				i.Software = pduText(v, 64)
			}
		}) != nil {
			return devInfo{}, false
		}
	}
	if i.Software == "" {
		i.Software = pduText(v[at(oidPartFirmware)], 64)
	}
	return i, true
}

// hears: a MikroTik has its own list of neighbours and what they announce.
func (cl *snmpClient) hears() map[string]devInfo {
	type row struct{ mac, version, platform string }
	rows := map[int]*row{}
	_ = cl.walk(oidMikroTikHears, func(idx string, v gosnmp.SnmpPDU) {
		n := oidNumbers(idx) // column, number
		if len(n) != 2 || n[0] < 3 || n[0] > 5 {
			return
		}
		r := rows[n[1]]
		if r == nil {
			r = &row{}
			rows[n[1]] = r
		}
		switch n[0] {
		case 3:
			r.mac = macText(pduBytes(v))
		case 4:
			r.version = pduText(v, 256)
		case 5:
			r.platform = pduText(v, 256)
		}
	})
	out := map[string]devInfo{}
	for _, r := range rows {
		i := announced(r.version, "")
		if r.version == "" || r.version[0] >= '0' && r.version[0] <= '9' { // only a number
			i = announced(r.platform, "")
			i.Software = cmp.Or(i.Software, r.version)
		} else if i.Model == "" {
			i = announced(r.platform, "")
		}
		if r.mac != "" && i.Model != "" {
			out[r.mac] = i
		}
	}
	return out
}

func announced(descr, maker string) devInfo {
	model, software, _ := readDescr(descr)
	return devInfo{brandOf("", descr, maker), model, software}
}
