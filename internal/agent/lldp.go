package agent

// LLDP: many switches announce their name and port every 30 seconds. The agent
// only listens, on the physical network cards, and never sends anything.

import (
	"encoding/binary"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"coremon/internal/proto"
)

const (
	lldpType     = 0x88cc
	maxNeighbors = 32
	keepGone     = 24 * time.Hour
)

type lldpWatch struct {
	mu    sync.Mutex
	on    bool // only after the master says so
	turn  chan struct{}
	guest bool
	seen  map[string]heard
	cards map[string]*lldpCard
}

type heard struct {
	n           proto.Neighbor
	last, until time.Time
}

type lldpCard struct {
	state, err string
	since      time.Time
	count      int64
}

func newLLDPWatch() *lldpWatch {
	return &lldpWatch{turn: make(chan struct{}, 1), seen: map[string]heard{}, cards: map[string]*lldpCard{}}
}

func (w *lldpWatch) set(on bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.on == on {
		return
	}
	w.on = on
	clear(w.seen)
	clear(w.cards)
	select {
	case w.turn <- struct{}{}:
	default:
	}
}

func (w *lldpWatch) isOn() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.on
}

func (w *lldpWatch) setCard(name, state, err string, now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.on {
		return
	}
	c := w.cards[name]
	if c == nil {
		c = &lldpCard{}
		w.cards[name] = c
	}
	if state == proto.CardListens && c.state != state {
		c.since, c.count = now, 0
	}
	c.state, c.err = state, err
}

func (w *lldpWatch) keepCards(have map[string]bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for name := range w.cards {
		if !have[name] {
			delete(w.cards, name)
		}
	}
}

func (w *lldpWatch) hear(iface string, frame []byte, now time.Time) {
	n, ttl, ok := parseLLDP(frame)
	if !ok {
		return
	}
	n.Iface = iface
	key := iface + "|" + n.Chassis + "|" + n.Port
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.on {
		return
	}
	if c := w.cards[iface]; c != nil {
		c.count++
	}
	old, known := w.seen[key]
	if ttl == 0 { // it says goodbye, without its details
		if known {
			old.last, old.until = now, now
			w.seen[key] = old
		}
		return
	}
	if !known && len(w.seen) >= maxNeighbors && !w.dropGone(now) {
		return
	}
	w.seen[key] = heard{n, now, now.Add(ttl)}
}

// dropGone makes room: the one that is gone the longest.
func (w *lldpWatch) dropGone(now time.Time) bool {
	oldest := ""
	for k, h := range w.seen {
		if !now.Before(h.until) && (oldest == "" || h.until.Before(w.seen[oldest].until)) {
			oldest = k
		}
	}
	delete(w.seen, oldest)
	return oldest != ""
}

func (w *lldpWatch) report(now time.Time) *proto.LLDPReport {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := &proto.LLDPReport{On: w.on, Guest: w.on && w.guest}
	for k, h := range w.seen {
		if now.Sub(h.until) > keepGone {
			delete(w.seen, k)
			continue
		}
		n := h.n
		n.AgoS, n.Gone = max(int64(now.Sub(h.last).Seconds()), 0), !now.Before(h.until)
		r.Neighbors = append(r.Neighbors, n)
	}
	sort.Slice(r.Neighbors, func(i, j int) bool {
		a, b := r.Neighbors[i], r.Neighbors[j]
		return a.Iface+"|"+a.Chassis+"|"+a.Port < b.Iface+"|"+b.Chassis+"|"+b.Port
	})
	for name, c := range w.cards {
		x := proto.LLDPCard{Name: name, State: c.state, Error: c.err, Count: c.count}
		if c.state == proto.CardListens {
			x.SecS = max(int64(now.Sub(c.since).Seconds()), 0)
		}
		r.Cards = append(r.Cards, x)
	}
	sort.Slice(r.Cards, func(i, j int) bool { return r.Cards[i].Name < r.Cards[j].Name })
	return r
}

var lldpTypes = []string{"other", "repeater", "switch", "access point", "router", "phone", "cable modem", "computer"}

func parseLLDP(b []byte) (n proto.Neighbor, ttl time.Duration, ok bool) {
	if len(b) < 14 || binary.BigEndian.Uint16(b[12:]) != lldpType {
		return n, 0, false
	}
	hasTTL := false
	for b = b[14:]; len(b) >= 2; {
		head := binary.BigEndian.Uint16(b)
		kind, size := head>>9, int(head&0x1ff)
		if len(b) < 2+size {
			return n, 0, false
		}
		v := b[2 : 2+size]
		b = b[2+size:]
		if kind == 0 {
			break
		}
		switch {
		case kind == 1 && size > 1:
			n.Chassis = lldpID(v[0], v[1:], 4, 5)
		case kind == 2 && size > 1:
			n.Port = lldpID(v[0], v[1:], 3, 4)
		case kind == 3 && size >= 2:
			ttl, hasTTL = time.Duration(binary.BigEndian.Uint16(v))*time.Second, true
		case kind == 4:
			n.PortDesc = lldpText(v)
		case kind == 5:
			n.Name = lldpText(v)
		case kind == 6:
			n.Desc = lldpText(v)
		case kind == 7 && size >= 4:
			on := binary.BigEndian.Uint16(v[2:])
			n.Other = on&0x1c == 0 // no switch, access point or router
			n.Types = nil
			for i, t := range lldpTypes {
				if on&(1<<i) != 0 {
					n.Types = append(n.Types, t)
				}
			}
		case kind == 8 && size >= 2:
			if l := int(v[0]); l > 1 && l < size && len(n.IPs) < 8 {
				if ip := lldpIP(v[1 : 1+l]); ip != "" {
					n.IPs = append(n.IPs, ip)
				}
			}
		case kind == 127 && size == 6 && string(v[:4]) == "\x00\x80\xc2\x01":
			n.VLAN = int(binary.BigEndian.Uint16(v[4:]))
		case kind == 127 && size > 4 && string(v[:3]) == "\x00\x12\xbb": // LLDP-MED inventory
			switch s := lldpText(v[4:]); v[3] {
			case 6:
				n.Firmware = s
			case 7:
				if n.Firmware == "" {
					n.Firmware = s
				}
			case 8:
				n.Serial = s
			case 9:
				n.Maker = s
			case 10:
				n.Model = s
			}
		}
	}
	return n, ttl, n.Chassis != "" && n.Port != "" && hasTTL
}

func lldpID(sub byte, v []byte, mac, addr byte) string {
	switch {
	case sub == mac && len(v) == 6:
		return net.HardwareAddr(v).String()
	case sub == addr:
		return lldpIP(v)
	}
	return lldpText(v)
}

func lldpIP(v []byte) string {
	if (v[0] == 1 && len(v) == 5) || (v[0] == 2 && len(v) == 17) {
		return net.IP(v[1:]).String()
	}
	return ""
}

func lldpText(v []byte) string {
	s := strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, strings.ToValidUTF8(string(v), "")))
	if r := []rune(s); len(r) > 256 {
		s = string(r[:256])
	}
	return s
}
