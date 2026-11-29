package master

// Proxmox guest services: a container or VM of a Proxmox VE host watched as
// a service on that host's device: up while it runs, down when it is
// stopped, paused or no longer on the node. Added and removed with the
// Monitor/Remove buttons of the host's Proxmox tab. The master decides it
// from the guest list the host's agent sends (on every change, and at least
// every 15 minutes); nothing is checked from outside. Its name follows the
// guest's name.

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

const (
	methodGuest      = "pve_guest"
	guestSvcReadings = 1
)

func (sv *Service) isGuest() bool { return sv.Method == methodGuest }

// guestSvcName: "LXC 106 kuma" or "VM 400 ha".
func guestSvcName(g *guestRec) string {
	t := "VM"
	if g.Type == "lxc" {
		t = "LXC"
	}
	n := fmt.Sprintf("%s %d", t, g.ID)
	if g.Name != "" {
		n += " " + g.Name
	}
	return clip(n, maxServiceName)
}

func (st *guestState) find(id int) *guestRec {
	if st == nil {
		return nil
	}
	for i := range st.Guests {
		if st.Guests[i].ID == id {
			return &st.Guests[i]
		}
	}
	return nil
}

// guestSvc: the device's service watching guest id, or nil.
func (c *Checks) guestSvc(id int) *Service {
	if c == nil {
		return nil
	}
	for _, sv := range c.Services {
		if sv.isGuest() && sv.Guest == id {
			return sv
		}
	}
	return nil
}

// guestReading: what the current list means for the service.
func guestReading(st *guestState, id int) (g *guestRec, text, fail string) {
	g = st.find(id)
	switch {
	case g == nil:
		return nil, "not on this node", "not on this node"
	case g.Status == "running":
		return g, "running", ""
	}
	return g, g.Status, g.Status
}

// decideGuests: one reading for every guest service of the host, from the
// list just received. Not while paused or in maintenance, nor when the list
// could not be read. Caller holds s.st.mu.
func (s *Server) decideGuests(a *Agent, now time.Time) {
	if !agentHasChecks(a) || a.Guests == nil || a.Guests.Error != "" || a.Maint != nil {
		return
	}
	for _, sv := range a.Checks.Services {
		if sv.isGuest() && !sv.Paused {
			s.decideGuest(a, sv, now)
		}
	}
}

// decideGuest stores one reading of a guest service. Caller holds s.st.mu.
func (s *Server) decideGuest(a *Agent, sv *Service, now time.Time) {
	g, text, fail := guestReading(a.Guests, sv.Guest)
	if g != nil {
		if n := guestSvcName(g); n != sv.Name {
			sv.Name = n
			s.st.markDirty()
		}
	}
	sv.Banner = text
	s.storeMetric(sv, 0, false, text, fail, now)
}

// applyGuest: only the readings before down can change; the name follows the guest.
func (req *serviceReq) applyGuest(sv *Service) error {
	if (req.Preset != nil && *req.Preset != "") || (req.Method != nil && *req.Method != methodGuest) {
		return errors.New("a Proxmox guest service cannot be changed into another check")
	}
	if req.Readings != nil {
		if *req.Readings < 1 || *req.Readings > maxReadings {
			return fmt.Errorf("the readings in a row must be 1-%d", maxReadings)
		}
		sv.Readings = *req.Readings
	}
	sv.Interval, sv.Retries, sv.Timeout = metricEverySec, 0, 0
	return nil
}

func (sv *Service) describeGuest() string {
	return fmt.Sprintf("%s (Proxmox guest %d), down after %d reading%s not running", sv.Name, sv.Guest, sv.Readings, map[bool]string{true: "", false: "s"}[sv.Readings == 1])
}

// handleGuestMonitor: POST /api/ui/agents/{id}/guests/{gid}/monitor adds a
// service for the guest to the host's device and decides it right away.
func (s *Server) handleGuestMonitor(w http.ResponseWriter, r *http.Request) {
	gid, err := strconv.Atoi(r.PathValue("gid"))
	if err != nil || gid <= 0 {
		http.Error(w, "unknown guest", http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	if a.Status == StatusPending {
		http.Error(w, a.Name+" is waiting for approval", http.StatusConflict)
		return
	}
	g := a.Guests.find(gid)
	if g == nil {
		http.Error(w, "this guest is not in the node's list", http.StatusNotFound)
		return
	}
	if g.Template {
		http.Error(w, "a template never runs: it cannot be monitored", http.StatusConflict)
		return
	}
	if a.Checks.guestSvc(gid) != nil {
		http.Error(w, "this guest is already monitored", http.StatusConflict)
		return
	}
	if a.Checks == nil {
		a.Checks = &Checks{PingMode: pingRemoved}
	}
	if len(a.Checks.Services) >= maxServices {
		http.Error(w, fmt.Sprintf("at most %d services per device", maxServices), http.StatusBadRequest)
		return
	}
	sv := &Service{ID: "s_" + randHex(8), Name: guestSvcName(g), Method: methodGuest, Guest: gid,
		Readings: guestSvcReadings, Interval: metricEverySec}
	a.Checks.Services = append(a.Checks.Services, sv)
	s.st.markDirty()
	if a.Guests.Error == "" && a.Maint == nil {
		s.decideGuest(a, sv, time.Now())
	}
	s.writeDevAudit(r, "device.service_added", a.ID, a.Name, sv.describe())
	writeJSON(w, s.view(a, true))
}
