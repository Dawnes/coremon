package probe

// Names a device announces on its own network, for addresses without a
// reverse-DNS name: mDNS (Bonjour, Avahi: "name.local") and NetBIOS
// (Windows, Samba). Both are asked directly at the device's address.

import (
	"context"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"net"
	"strings"
	"time"
)

// LocalName: the device's mDNS name, else its NetBIOS name, else "".
func LocalName(ctx context.Context, ip string, timeout time.Duration) string {
	if n := mdnsName(ctx, ip, timeout); n != "" {
		return n
	}
	return netbiosName(ctx, ip, timeout)
}

// mdnsName asks the device on port 5353 for the name of its own address
// (a reverse lookup); responders answer such a direct query to the sender.
func mdnsName(ctx context.Context, ip string, timeout time.Duration) string {
	x := net.ParseIP(ip).To4()
	if x == nil {
		return ""
	}
	id := uint16(rand.UintN(65536))
	name := fmt.Sprintf("%d.%d.%d.%d.in-addr.arpa", x[3], x[2], x[1], x[0])
	rep, err := dnsUDP(ctx, ip, 5353, dnsQuery(id, name, 12), id, timeout)
	if err != nil || rep.rcode != 0 {
		return ""
	}
	for _, a := range rep.answers {
		if a.typ == 12 && a.val != "" {
			return strings.TrimSuffix(a.val, ".")
		}
	}
	return ""
}

// netbiosName sends a NetBIOS node status request to port 137 and returns
// the first unique name the device has (its computer name).
func netbiosName(ctx context.Context, ip string, timeout time.Duration) string {
	id := uint16(rand.UintN(65536))
	q := make([]byte, 12, 50)
	binary.BigEndian.PutUint16(q, id)
	binary.BigEndian.PutUint16(q[4:], 1) // one question
	// The name "*" padded with zero bytes, first-level encoded.
	q = append(q, 32)
	for i := 0; i < 16; i++ {
		c := byte(0)
		if i == 0 {
			c = '*'
		}
		q = append(q, 'A'+c>>4, 'A'+c&0x0f)
	}
	q = append(q, 0, 0, 0x21, 0, 1) // end of name, type NBSTAT, class IN

	d := net.Dialer{Timeout: timeout}
	c, err := d.DialContext(ctx, "udp", net.JoinHostPort(ip, "137"))
	if err != nil {
		return ""
	}
	defer c.Close()
	c.SetDeadline(dnsDeadline(ctx, timeout))
	if _, err := c.Write(q); err != nil {
		return ""
	}
	buf := make([]byte, 2048)
	for {
		n, err := c.Read(buf)
		if err != nil {
			return ""
		}
		if n >= 2 && binary.BigEndian.Uint16(buf) == id {
			return parseNBStat(buf[:n])
		}
	}
}

// parseNBStat reads the name table of a node status answer.
func parseNBStat(m []byte) string {
	if len(m) < 12 || binary.BigEndian.Uint16(m[6:]) == 0 {
		return ""
	}
	off := 12
	for off < len(m) && m[off] != 0 { // the answer's name
		off += 1 + int(m[off])
	}
	off += 1 + 2 + 2 + 4 + 2 // end, type, class, TTL, data length
	if off >= len(m) {
		return ""
	}
	count := int(m[off])
	off++
	for i := 0; i < count && off+18 <= len(m); i++ {
		e := m[off : off+18]
		off += 18
		suffix, group := e[15], e[16]&0x80 != 0
		if suffix == 0 && !group {
			name := strings.TrimRight(string(e[:15]), " \x00")
			if name != "" && !strings.ContainsFunc(name, func(r rune) bool { return r < 32 || r > 126 }) {
				return name
			}
		}
	}
	return ""
}
