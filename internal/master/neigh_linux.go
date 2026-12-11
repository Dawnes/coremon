package master

import (
	"encoding/binary"
	"net"
	"syscall"
	"time"
)

func neighReachableOS(ip string) bool {
	// Only REACHABLE: the device answered ARP moments ago. A known entry is
	// re-checked by the kernel some seconds after the ping (DELAY, PROBE):
	// wait for that outcome.
	want := net.ParseIP(ip).To4()
	if want == nil {
		return false
	}
	const nudReachable, nudDelay, nudProbe = 0x02, 0x08, 0x10
	for end := time.Now().Add(7 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		st, ok := neighState(want)
		switch {
		case ok && st&nudReachable != 0:
			return true
		case !ok || st&(nudDelay|nudProbe) == 0 || time.Now().After(end):
			return false
		}
	}
}

func neighState(want net.IP) (uint16, bool) {
	b, err := syscall.NetlinkRIB(syscall.RTM_GETNEIGH, syscall.AF_INET)
	if err != nil {
		return 0, false
	}
	msgs, err := syscall.ParseNetlinkMessage(b)
	if err != nil {
		return 0, false
	}
	const ndmsgLen, ndaDst = 12, 1
	for _, m := range msgs {
		d := m.Data
		if m.Header.Type != syscall.RTM_NEWNEIGH || len(d) < ndmsgLen || d[0] != syscall.AF_INET {
			continue
		}
		state := binary.NativeEndian.Uint16(d[8:10])
		for a := d[ndmsgLen:]; len(a) >= 4; {
			l := int(binary.NativeEndian.Uint16(a[0:2]))
			if l < 4 || l > len(a) {
				break
			}
			if binary.NativeEndian.Uint16(a[2:4]) == ndaDst && net.IP(a[4:l]).Equal(want) {
				return state, true
			}
			a = a[min((l+3)&^3, len(a)):]
		}
	}
	return 0, false
}
