package master

// Proxmox VE guests: the containers and VMs an agent on a Proxmox VE host
// reports (only the latest list is kept), and whether each one is also a
// device in Coremon ("known": same MAC as an agent's network card, or else
// the same IP address as a device).

import (
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"coremon/internal/proto"
)

const (
	maxGuests  = 2000
	guestsWait = 30 * time.Second
	startedJit = 120 // seconds a computed start time may move without counting as a restart
)

type guestState struct {
	At     int64      `json:"at"` // when the master received it
	Node   string     `json:"node"`
	Error  string     `json:"error,omitempty"`
	Guests []guestRec `json:"guests"`
}

type guestRec struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Type      string   `json:"type"`
	Status    string   `json:"status"`
	Template  bool     `json:"template,omitempty"`
	CPUs      int      `json:"cpus,omitempty"`
	MaxMem    uint64   `json:"max_mem,omitempty"`
	Mem       uint64   `json:"mem,omitempty"`
	StartedAt int64    `json:"started_at,omitempty"` // running or paused: when it started
	MACs      []string `json:"macs,omitempty"`
	IPs       []string `json:"ips,omitempty"`
}

var guestMACRe = regexp.MustCompile(`^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)

// guestIntake keeps the latest list. Caller holds s.st.mu.
func (s *Server) guestIntake(a *Agent, r *proto.GuestReport, now time.Time) {
	if r == nil {
		return
	}
	prev := map[int]int64{}
	if a.Guests != nil {
		for _, g := range a.Guests.Guests {
			prev[g.ID] = g.StartedAt
		}
	}
	st := &guestState{At: now.Unix(), Node: cleanText(r.Node, 64), Error: clip(cleanText(r.Error, 300), 300), Guests: []guestRec{}}
	for i, g := range r.Guests {
		if i >= maxGuests || g.ID <= 0 || g.ID > 999999999 {
			continue
		}
		rec := guestRec{ID: g.ID, Name: cleanText(g.Name, 128), Type: "vm", Status: cleanText(strings.ToLower(g.Status), 16),
			Template: g.Template, CPUs: min(max(g.CPUs, 0), 4096), MaxMem: g.MaxMem, Mem: g.Mem}
		if g.Type == "lxc" {
			rec.Type = "lxc"
		}
		if rec.Status == "" {
			rec.Status = "unknown"
		}
		if (rec.Status == "running" || rec.Status == "paused") && g.Uptime > 0 {
			rec.StartedAt = now.Unix() - g.Uptime
			// Keep the earlier start time unless it really moved (a restart).
			if p := prev[g.ID]; p > 0 && abs64(p-rec.StartedAt) <= startedJit {
				rec.StartedAt = p
			}
		}
		for j, m := range g.MACs {
			if m = strings.ToLower(m); j < 32 && guestMACRe.MatchString(m) {
				rec.MACs = append(rec.MACs, m)
			}
		}
		for j, ip := range g.IPs {
			if p := net.ParseIP(ip); j < 32 && p != nil {
				rec.IPs = append(rec.IPs, p.String())
			}
		}
		st.Guests = append(st.Guests, rec)
	}
	sort.Slice(st.Guests, func(i, j int) bool { return st.Guests[i].ID < st.Guests[j].ID })
	a.Guests = st
	s.st.markAgents()
	s.decideGuests(a, now)
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

type guestView struct {
	guestRec
	Known *devRef `json:"known,omitempty"`
	By    string  `json:"by,omitempty"`  // "mac" or "ip"
	Svc   string  `json:"svc,omitempty"` // the service watching it on this device (Monitor/Remove)
}

type guestsView struct {
	At     int64       `json:"at"`
	Node   string      `json:"node"`
	Error  string      `json:"error,omitempty"`
	Guests []guestView `json:"guests"`
}

// guestsViewOf: the guest list with "known" filled in. Caller holds s.st.mu.
func (s *Server) guestsViewOf(a *Agent) *guestsView {
	if a.Guests == nil {
		return nil
	}
	macs, ips := map[string]*devRef{}, map[string]*devRef{}
	for _, o := range s.st.st.Agents {
		if o.ID == a.ID || o.Status == StatusPending {
			continue
		}
		ref := &devRef{ID: o.ID, Name: o.Name}
		if n := o.Facts.NIC; n != nil && n.MAC != "" {
			macs[strings.ToLower(n.MAC)] = ref
		}
		for _, ip := range o.Facts.IPs {
			ips[ip] = ref
		}
	}
	for _, d := range s.st.st.Locals {
		ref := &devRef{ID: d.ID, Name: d.Name}
		if ip := net.ParseIP(d.Address); ip != nil {
			ips[ip.String()] = ref
		} else if d.Resolved != "" {
			ips[d.Resolved] = ref
		}
	}
	v := &guestsView{At: a.Guests.At, Node: a.Guests.Node, Error: a.Guests.Error, Guests: []guestView{}}
	for _, g := range a.Guests.Guests {
		gv := guestView{guestRec: g}
		if sv := a.Checks.guestSvc(g.ID); sv != nil {
			gv.Svc = sv.ID
		}
		for _, m := range g.MACs {
			if r := macs[m]; r != nil {
				gv.Known, gv.By = r, "mac"
				break
			}
		}
		if gv.Known == nil {
			for _, ip := range g.IPs {
				if r := ips[ip]; r != nil {
					gv.Known, gv.By = r, "ip"
					break
				}
			}
		}
		v.Guests = append(v.Guests, gv)
	}
	return v
}

// handleGuestsRefresh: POST /api/ui/agents/{id}/guests asks the agent for
// its list right away and answers with it (read-only users too: it only
// reads).
func (s *Server) handleGuestsRefresh(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	a := s.agentOr404(w, r)
	if a == nil {
		s.st.mu.Unlock()
		return
	}
	if a.Status == StatusPending || a.Removing || s.belowMin(a) {
		s.st.mu.Unlock()
		http.Error(w, "this device cannot be asked now", http.StatusConflict)
		return
	}
	if a.Facts.Platform == nil || a.Facts.Platform.ID != "pve" {
		s.st.mu.Unlock()
		http.Error(w, "this device is not a Proxmox VE host", http.StatusConflict)
		return
	}
	if s.openJobOf(a.ID, proto.CmdGuests) != nil {
		s.st.mu.Unlock()
		http.Error(w, "a refresh of this list is already running", http.StatusConflict)
		return
	}
	j := s.enqueue(a, &Job{Type: proto.CmdGuests, Actor: actor(r), Timeout: int(guestsWait / time.Second)})
	ch := make(chan proto.Result, 1)
	if s.pings == nil {
		s.pings = map[string]chan proto.Result{}
	}
	s.pings[j.ID] = ch
	agentID := a.ID
	s.st.mu.Unlock()

	timer := time.NewTimer(guestsWait)
	defer timer.Stop()
	var res proto.Result
	answered := false
	select {
	case res = <-ch:
		answered = true
	case <-timer.C:
	case <-r.Context().Done():
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	delete(s.pings, j.ID)
	if r.Context().Err() != nil {
		return
	}
	if !answered {
		if !j.done() {
			j.Status, j.Finished, j.Error = JobCancelled, time.Now().Unix(), "no answer within 30 s"
			s.st.markJobs()
		}
		http.Error(w, "the agent did not answer within 30 s", http.StatusGatewayTimeout)
		return
	}
	if !res.OK {
		http.Error(w, clip(res.Error, 300), http.StatusBadGateway)
		return
	}
	a = s.st.st.Agents[agentID]
	if a == nil {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	writeJSON(w, s.guestsViewOf(a))
}

// guestsAnswered: the result of a CmdGuests job. Caller holds s.st.mu.
func (s *Server) guestsAnswered(a *Agent, j *Job, res proto.Result, now time.Time) {
	if res.OK {
		var r proto.GuestReport
		if json.Unmarshal(res.Data, &r) == nil {
			s.guestIntake(a, &r, now)
		}
	}
	if ch := s.pings[j.ID]; ch != nil {
		select {
		case ch <- res:
		default:
		}
	}
}

// openJobOf: a queued or running job of this type for the agent.
func (s *Server) openJobOf(agentID, typ string) *Job {
	for _, j := range s.st.st.Jobs {
		if j.AgentID == agentID && j.Type == typ && !j.done() {
			return j
		}
	}
	return nil
}
