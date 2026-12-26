package master

// Network → LLDP: what the agents hear from switches and other devices. It is
// only kept in memory.

import (
	"net/http"
	"strings"
	"time"

	"coremon/internal/proto"
)

const maxNeighbors = 32

type lldpState struct {
	At    time.Time
	Guest bool
	Cards []proto.LLDPCard
}

func (s *Server) lldpIntake(a *Agent, r *proto.LLDPReport, now time.Time) {
	if r == nil || !r.On || s.st.st.Settings.LLDPOff {
		return
	}
	a.LLDP, a.Neighbors = &lldpState{At: now, Guest: r.Guest}, nil
	for i, c := range r.Cards {
		if i >= maxNeighbors {
			break
		}
		a.LLDP.Cards = append(a.LLDP.Cards, proto.LLDPCard{Name: cleanText(c.Name, 32), State: cleanText(c.State, 16), Error: cleanText(c.Error, 200),
			SecS: max(c.SecS, 0), Count: max(c.Count, 0)})
	}
	for i, n := range r.Neighbors {
		if i >= maxNeighbors {
			break
		}
		c := proto.Neighbor{Iface: cleanText(n.Iface, 32), Chassis: strings.ToLower(cleanText(n.Chassis, 256)), Name: cleanText(n.Name, 256),
			Port: cleanText(n.Port, 256), PortDesc: cleanText(n.PortDesc, 256), Desc: cleanText(n.Desc, 256), VLAN: clamp(n.VLAN, 0, 4095),
			Maker: cleanText(n.Maker, 64), Model: cleanText(n.Model, 64), Serial: cleanText(n.Serial, 64), Firmware: cleanText(n.Firmware, 64),
			AgoS: clamp64(n.AgoS, 0, 10*86400), Other: n.Other, Gone: n.Gone}
		for j, t := range n.Types {
			if j < 16 {
				c.Types = append(c.Types, cleanText(t, 32))
			}
		}
		for j, ip := range n.IPs {
			if ip = canonIP(ip); j < 8 && ip != "" {
				c.IPs = append(c.IPs, ip)
			}
		}
		if c.Chassis != "" {
			a.Neighbors = append(a.Neighbors, c)
		}
	}
}

type lldpRow struct {
	proto.Neighbor
	By     devRef  `json:"by"`
	Online bool    `json:"online"`
	Known  *devRef `json:"known,omitempty"`
	Last   int64   `json:"last"`
}

type lldpCardRow struct {
	proto.LLDPCard
	By     devRef `json:"by"`
	Online bool   `json:"online"`
	Since  int64  `json:"since,omitempty"`
	Last   int64  `json:"last,omitempty"`
}

// lldpView: silent holds the cards that hear nothing now.
type lldpView struct {
	Off     bool          `json:"off,omitempty"`
	Rows    []lldpRow     `json:"rows"`
	Silent  []lldpCardRow `json:"silent"`
	Guests  []devRef      `json:"guests"`
	Waiting []devRef      `json:"waiting"`
}

func (s *Server) lldpView(now time.Time) lldpView {
	v := lldpView{Rows: []lldpRow{}, Silent: []lldpCardRow{}, Guests: []devRef{}, Waiting: []devRef{}}
	if v.Off = s.st.st.Settings.LLDPOff; v.Off {
		return v
	}
	p := s.viaPlaces()
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending {
			continue
		}
		by, online := devRef{ID: a.ID, Name: a.Name}, s.online(a, now.Unix())
		if a.LLDP == nil {
			v.Waiting = append(v.Waiting, by)
			continue
		}
		if a.LLDP.Guest {
			v.Guests = append(v.Guests, by)
			continue
		}
		at := a.LLDP.At.Unix()
		last, hears := map[string]int64{}, map[string]bool{}
		for _, n := range a.Neighbors {
			r := lldpRow{Neighbor: n, By: by, Online: online, Last: at - n.AgoS}
			if id := p.neighbor(&n); id != "" && id != a.ID {
				r.Known = s.devRefOf(id)
			}
			v.Rows = append(v.Rows, r)
			last[n.Iface] = max(last[n.Iface], r.Last)
			hears[n.Iface] = hears[n.Iface] || !n.Gone
		}
		for _, c := range a.LLDP.Cards {
			if hears[c.Name] {
				continue
			}
			r := lldpCardRow{LLDPCard: c, By: by, Online: online, Last: last[c.Name]}
			if c.State == proto.CardListens {
				r.Since = at - c.SecS
			}
			v.Silent = append(v.Silent, r)
		}
	}
	sortByName(v.Rows, func(r lldpRow) string { return r.By.Name + "\x00" + r.Iface + "\x00" + r.Name + r.Chassis + r.Port })
	sortByName(v.Silent, func(r lldpCardRow) string { return r.By.Name + "\x00" + r.LLDPCard.Name })
	sortByName(v.Guests, func(r devRef) string { return r.Name })
	sortByName(v.Waiting, func(r devRef) string { return r.Name })
	return v
}

func (s *Server) handleNetLLDP(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	writeJSON(w, s.lldpView(time.Now()))
}
