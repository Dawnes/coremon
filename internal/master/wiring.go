package master

// Switches and access points. Any device can be marked as one; a device that is connected via a
// switch can have the port it is on.

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"unicode/utf8"

	"coremon/internal/proto"
)

type wiring struct {
	IsSwitch    bool   `json:"switch,omitempty"`
	SwitchPorts int    `json:"switch_ports,omitempty"` // how many it has, when known
	ViaPort     string `json:"via_port,omitempty"`     // the port on the switch it is connected via
	IsAP        bool   `json:"ap,omitempty"`
	CanBeOff    bool   `json:"can_be_off,omitempty"` // being off is normal: never a problem
}

type wireReq struct {
	IsSwitch    *bool   `json:"switch"`
	SwitchPorts *int    `json:"switch_ports"`
	ViaPort     *string `json:"via_port"`
	IsAP        *bool   `json:"ap"`
	CanBeOff    *bool   `json:"can_be_off"`
}

const (
	minSwitchPorts = 2
	maxSwitchPorts = 512
	maxPortName    = 32
)

func (s *Server) wire(id string) *wiring {
	if d := s.st.st.Locals[id]; d != nil {
		return &d.wiring
	}
	if a := s.st.st.Agents[id]; a != nil {
		return &a.wiring
	}
	if v := s.st.st.Virtuals[id]; v != nil {
		return &v.wiring
	}
	return nil
}

func (s *Server) canBeOff(id string) bool {
	w := s.wire(id)
	return w != nil && w.CanBeOff
}

func (s *Server) isSwitch(id string) bool {
	w := s.wire(id)
	return w != nil && w.IsSwitch
}

// newWire: a port belongs to one switch, so another link clears it.
func (s *Server) newWire(w wiring, oldVia, via string, req wireReq) (wiring, error) {
	if req.IsSwitch != nil {
		w.IsSwitch = *req.IsSwitch
	}
	if req.IsAP != nil {
		w.IsAP = *req.IsAP
	}
	if req.CanBeOff != nil {
		w.CanBeOff = *req.CanBeOff
	}
	if req.SwitchPorts != nil {
		if n := *req.SwitchPorts; n != 0 && (n < minSwitchPorts || n > maxSwitchPorts) {
			return w, fmt.Errorf("the number of ports must be from %d to %d", minSwitchPorts, maxSwitchPorts)
		}
		w.SwitchPorts = *req.SwitchPorts
	}
	if !w.IsSwitch {
		w.SwitchPorts = 0
	}
	if via != oldVia {
		w.ViaPort = ""
	}
	if req.ViaPort != nil {
		p, err := checkName("port", cleanPort(*req.ViaPort), maxPortName)
		if err != nil {
			return w, err
		}
		w.ViaPort = p
	}
	if !s.isSwitch(via) {
		w.ViaPort = ""
	}
	return w, nil
}

// setWire returns what changed, for the audit log.
func (s *Server) setWire(id string, w wiring) (changes []string) {
	old := s.wire(id)
	switch {
	case w.IsSwitch && !old.IsSwitch:
		changes = append(changes, "marked as a switch")
	case !w.IsSwitch && old.IsSwitch:
		n := 0
		for _, c := range s.connected(id) {
			if c.Port != "" {
				s.wire(c.ID).ViaPort = ""
				n++
			}
		}
		changes = append(changes, "no longer a switch"+map[bool]string{true: ", " + plural(n, "port") + " cleared"}[n > 0])
		if s.dropSNMP(id) {
			changes = append(changes, "SNMP settings removed")
		}
	case w.SwitchPorts != old.SwitchPorts:
		changes = append(changes, fmt.Sprintf("number of ports %d → %d", old.SwitchPorts, w.SwitchPorts))
	}
	switch {
	case w.IsAP && !old.IsAP:
		changes = append(changes, "marked as an access point")
	case !w.IsAP && old.IsAP:
		changes = append(changes, "no longer an access point")
	}
	if w.CanBeOff != old.CanBeOff {
		changes = append(changes, map[bool]string{true: "can be switched off", false: "should always be on"}[w.CanBeOff])
	}
	if w.ViaPort != old.ViaPort {
		changes = append(changes, "port "+orNone(old.ViaPort)+" → "+orNone(w.ViaPort))
	}
	*old = w
	return changes
}

func (w wiring) detail() (t string) {
	if w.ViaPort != "" {
		t = ", port " + w.ViaPort
	}
	if w.IsSwitch {
		t += ", a switch"
	}
	if w.IsAP {
		t += ", an access point"
	}
	if w.CanBeOff {
		t += ", can be switched off"
	}
	return t
}

type connRef struct {
	devRef
	Kind string `json:"kind"` // agent, agentless or virtual
	Port string `json:"port,omitempty"`
}

func (s *Server) connected(id string) []connRef {
	out := []connRef{}
	for _, a := range s.st.st.Agents {
		if a.Via == id && a.Status != StatusPending {
			out = append(out, connRef{devRef{a.ID, a.Name}, "agent", a.ViaPort})
		}
	}
	for _, d := range s.st.st.Locals {
		if d.Via == id {
			out = append(out, connRef{devRef{d.ID, d.Name}, "agentless", d.ViaPort})
		}
	}
	for _, v := range s.st.st.Virtuals {
		if v.Via == id && v.Special == "" {
			out = append(out, connRef{devRef{v.ID, v.Name}, "virtual", v.ViaPort})
		}
	}
	sortByName(out, func(c connRef) string { return c.Name + c.ID })
	return out
}

func cleanPort(p string) string {
	p = strings.TrimSpace(p)
	if len(p) > 5 && strings.EqualFold(p[:5], "port ") {
		p = strings.TrimSpace(p[5:])
	}
	return p
}

// lldpPort: some switches send a MAC address as the port, and its name only
// in the description.
func lldpPort(n *proto.Neighbor) string {
	for _, p := range []string{n.Port, n.PortDesc} {
		p = cleanPort(p)
		if _, err := net.ParseMAC(p); err != nil && p != "" && utf8.RuneCountInString(p) <= maxPortName {
			return p
		}
	}
	return ""
}

func onPort(n *proto.Neighbor, p string) bool {
	return samePort(p, cleanPort(n.Port)) || samePort(p, cleanPort(n.PortDesc))
}

// looksSwitch: not for devices with an agent, as hosts with virtual machines
// call themselves a switch too, nor for access points.
func (s *Server) looksSwitch(id string, n *proto.Neighbor) bool {
	return s.wire(id) != nil && s.st.st.Agents[id] == nil && !n.Other && slices.Contains(n.Types, "switch") && !slices.Contains(n.Types, "access point")
}
