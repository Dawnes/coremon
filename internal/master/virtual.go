package master

// Virtual devices: a place in the network Coremon cannot check, such as an
// unmanaged switch, so "Connected via" can still describe the network. It
// never causes "unreachable" itself. It can have Passive Pushes only.
// Upstream (the internet connection, internetcheck.go) is a special one.

import (
	"fmt"
	"net/http"
	"strings"
	"time"
)

type VirtualDevice struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	GroupID string `json:"group_id"`
	Order   int    `json:"order"`
	AddedAt int64  `json:"added_at"`
	Via     string `json:"via,omitempty"`
	wiring
	Special string         `json:"special,omitempty"`
	Checks  *Checks        `json:"checks,omitempty"`
	Sev     map[string]int `json:"sev,omitempty"` // notification severity per event; none: the group's
}

const (
	maxVirtualDevices = 200
	specialUpstream   = "upstream"
	upstreamID        = "v_upstream"
)

type virtualView struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	GroupID  string     `json:"group_id"`
	Order    int        `json:"order"`
	Via      *devRef    `json:"via,omitempty"`
	ViaChain []devRef   `json:"via_chain,omitempty"`
	Special  string     `json:"special,omitempty"`
	Unreach  *devRef    `json:"unreach,omitempty"` // a device above it is down or in maintenance
	Monitor  string     `json:"monitor"`           // always "virtual"
	Checks   *localView `json:"checks,omitempty"`
	wiring
	Connected []connRef `json:"connected,omitempty"` // a switch: what is on it
	DevState  *devState `json:"dev_state,omitempty"`
}

func (s *Server) virtualViews() []virtualView {
	out := []virtualView{}
	now := time.Now().Unix()
	for _, v := range s.st.st.Virtuals {
		out = append(out, s.virtualView(v, now))
	}
	sortByName(out, func(v virtualView) string { return v.Name })
	return out
}

func (s *Server) virtualView(v *VirtualDevice, now int64) virtualView {
	x := virtualView{ID: v.ID, Name: v.Name, GroupID: v.GroupID, Order: v.Order, Special: v.Special, Monitor: "virtual", wiring: v.wiring}
	if v.IsSwitch {
		x.Connected = s.connected(v.ID)
	}
	if v.Via != "" {
		x.Via = s.devRefOf(v.Via)
		x.ViaChain = s.viaChain(v.ID)
	}
	if v.Special == "" {
		x.Unreach = s.blockedBy(v.ID, now)
		if v.Checks != nil && len(v.Checks.Services) > 0 {
			x.Checks = s.checksView(v.Checks, true, false)
		}
		x.DevState = x.state()
	}
	return x
}

func (s *Server) isPlainVirtual(id string) bool {
	v := s.st.st.Virtuals[id]
	return v != nil && v.Special == ""
}

func sortByName[T any](xs []T, name func(T) string) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && strings.ToLower(name(xs[j])) < strings.ToLower(name(xs[j-1])); j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}

func (s *Server) virtualOr404(w http.ResponseWriter, r *http.Request) *VirtualDevice {
	v := s.st.st.Virtuals[r.PathValue("id")]
	if v == nil {
		http.Error(w, "device not found", http.StatusNotFound)
		return nil
	}
	if v.Special != "" {
		http.Error(w, "this device is managed in Settings → Upstream", http.StatusConflict)
		return nil
	}
	return v
}

type virtualReq struct {
	Name    *string `json:"name"`
	GroupID *string `json:"group_id"`
	Via     *string `json:"via"`
	wireReq
}

func (s *Server) handleVirtualCreate(w http.ResponseWriter, r *http.Request) {
	var req virtualReq
	if !readJSON(w, r, &req, 4096) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if len(s.st.st.Virtuals) >= maxVirtualDevices {
		http.Error(w, fmt.Sprintf("at most %d virtual devices", maxVirtualDevices), http.StatusBadRequest)
		return
	}
	v := &VirtualDevice{ID: "v_" + randHex(8), AddedAt: time.Now().Unix()}
	if err := s.applyVirtual(v, req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if v.Name == "" {
		http.Error(w, "a name is required", http.StatusBadRequest)
		return
	}
	var err error
	req.CanBeOff = nil
	if v.wiring, err = s.newWire(v.wiring, "", v.Via, req.wireReq); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	v.Order = s.st.nextOrder(v.GroupID)
	s.st.st.Virtuals[v.ID] = v
	s.st.markDirty()
	detail := "virtual device"
	if v.Via != "" {
		detail += ", connected via " + s.viaName(v.Via)
	}
	detail += v.detail()
	s.audit.add(auditEntry{Actor: actor(r), IP: clientIP(r), Action: "device.virtual_added", Agent: v.ID, Target: v.Name, Detail: detail})
	writeJSON(w, v)
}

func (s *Server) handleVirtualUpdate(w http.ResponseWriter, r *http.Request) {
	var req virtualReq
	if !readJSON(w, r, &req, 4096) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	v := s.virtualOr404(w, r)
	if v == nil {
		return
	}
	n := *v
	if err := s.applyVirtual(&n, req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req.CanBeOff = nil
	wire, err := s.newWire(v.wiring, v.Via, n.Via, req.wireReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var changes []string
	if n.Name != v.Name {
		changes = append(changes, "name "+v.Name+" → "+n.Name)
	}
	if n.Via != v.Via {
		changes = append(changes, "connected via "+s.viaName(v.Via)+" → "+s.viaName(n.Via))
	}
	if n.GroupID != v.GroupID {
		n.Order = s.st.nextOrder(n.GroupID)
	}
	*v = n
	changes = append(changes, s.setWire(v.ID, wire)...)
	s.st.markDirty()
	if len(changes) > 0 {
		s.audit.add(auditEntry{Actor: actor(r), IP: clientIP(r), Action: "device.virtual_changed", Agent: v.ID, Target: v.Name, Detail: strings.Join(changes, "; ")})
	}
	writeJSON(w, v)
}

func (s *Server) handleVirtualDelete(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	v := s.virtualOr404(w, r)
	if v == nil {
		return
	}
	delete(s.st.st.Virtuals, v.ID)
	s.dropVia(v.ID)
	if v.Checks != nil {
		s.markChecks()
		s.dropHistory(v.ID)
	}
	s.st.markDirty()
	s.audit.add(auditEntry{Actor: actor(r), IP: clientIP(r), Action: "device.virtual_removed", Agent: v.ID, Target: v.Name})
	writeJSON(w, map[string]bool{"removed": true})
}

type gatewayHint struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	IP    string `json:"ip"`
	Count int    `json:"count"`
	Done  bool   `json:"done"`
}

func (s *Server) gateway() *gatewayHint {
	count := map[string]int{}
	for _, a := range s.st.st.Agents {
		if a.Status != StatusPending && a.Facts.Gateway != "" {
			count[canonIP(a.Facts.Gateway)]++
		}
	}
	var best *gatewayHint
	for ip, n := range count {
		if ip == "" {
			continue
		}
		id, _ := s.ipOwner(ip, "", "")
		p := s.devRefOf(id)
		if id == "" || p == nil {
			continue
		}
		if best == nil || n > best.Count || (n == best.Count && ip < best.IP) {
			best = &gatewayHint{ID: p.ID, Name: p.Name, IP: ip, Count: n}
		}
	}
	if best != nil {
		best.Done = s.viaOf(best.ID) == upstreamID
	}
	return best
}

func (s *Server) applyVirtual(v *VirtualDevice, req virtualReq) error {
	if req.Name != nil {
		n, err := checkName("device name", *req.Name, maxSystemName)
		if err != nil {
			return err
		}
		if n == "" {
			return fmt.Errorf("a name is required")
		}
		v.Name = n
	}
	if req.GroupID != nil {
		if *req.GroupID != "" && s.st.group(*req.GroupID) == nil {
			return fmt.Errorf("group not found")
		}
		v.GroupID = *req.GroupID
	}
	if req.Via != nil {
		via, err := s.checkVia(v.ID, *req.Via)
		if err != nil {
			return err
		}
		v.Via = via
	}
	return nil
}
