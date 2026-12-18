package master

// Network → Reachabilitizer (admins only): one ping at a time from the master
// or an agent device (not report only) to a device or a typed address or host
// name. The page asks five times, a second apart, and meanwhile the master's
// own reverse DNS name of the address. Not in the audit log.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"coremon/internal/probe"
	"coremon/internal/proto"
)

const (
	reachAttempts = 5
	reachTimeout  = 2 * time.Second
	reachWait     = 10 * time.Second
	reachRDNSWait = 3 * time.Second
)

var reachHostRe = regexp.MustCompile(`^(?i)[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*\.?$`)

type reachEnd struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Kind  string   `json:"kind"` // master, agent, local
	Addrs []string `json:"addrs"`
	On    bool     `json:"online"`
}

func addrScope(ip net.IP) string {
	switch {
	case ip.IsLoopback():
		return "loopback"
	case ip.IsLinkLocalUnicast():
		return "link-local"
	case ip.IsPrivate():
		if ip.To4() == nil {
			return "ULA"
		}
		return "private"
	case ip.To4() != nil && ip.To4()[0] == 100 && ip.To4()[1]&0xc0 == 64:
		return "carrier-grade NAT"
	case ip.IsUnspecified() || ip.IsMulticast():
		return "special"
	}
	return "internet"
}

func masterAddrs() []string {
	addrs, _ := net.InterfaceAddrs()
	var v4, v6 []string
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok || n.IP.IsLoopback() || n.IP.IsLinkLocalUnicast() {
			continue
		}
		if n.IP.To4() != nil {
			v4 = append(v4, n.IP.String())
		} else {
			v6 = append(v6, n.IP.String())
		}
	}
	return append(v4, v6...)
}

func reachSource(a *Agent) bool {
	return a.Status == StatusActive && !a.ReportOnly && !a.Removing
}

func (s *Server) handleReachGet(w http.ResponseWriter, r *http.Request) {
	now := time.Now().Unix()
	srcs := []reachEnd{{ID: "master", Name: "Master", Kind: "master", Addrs: masterAddrs(), On: true}}
	var dsts []reachEnd
	s.st.mu.Lock()
	for _, a := range s.st.st.Agents {
		if a.Status == StatusPending || a.Removing {
			continue
		}
		e := reachEnd{ID: a.ID, Name: a.Name, Kind: "agent", Addrs: agentAddresses(a), On: s.online(a, now)}
		if e.Addrs == nil {
			e.Addrs = []string{}
		}
		if reachSource(a) && !s.belowMin(a) {
			srcs = append(srcs, e)
		}
		dsts = append(dsts, e)
	}
	for _, l := range s.st.st.Locals {
		if l.Address != "" {
			dsts = append(dsts, reachEnd{ID: l.ID, Name: l.Name, Kind: "local", Addrs: []string{l.Address}, On: true})
		}
	}
	s.st.mu.Unlock()
	byName := func(l []reachEnd) {
		sort.SliceStable(l, func(i, j int) bool {
			if (l[i].Kind == "master") != (l[j].Kind == "master") {
				return l[i].Kind == "master"
			}
			return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name)
		})
	}
	byName(srcs)
	byName(dsts)
	if dsts == nil {
		dsts = []reachEnd{}
	}
	writeJSON(w, map[string]any{"sources": srcs, "destinations": dsts, "attempts": reachAttempts, "timeout_ms": reachTimeout.Milliseconds()})
}

func (s *Server) handleReachPing(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Attempt int    `json:"attempt"`
		Source  string `json:"source"`
		SrcAddr string `json:"src_addr"`
		Dest    string `json:"dest"` // a device id, or "" for a typed address
		Addr    string `json:"addr"`
	}
	if !readJSON(w, r, &req, 2048) {
		return
	}
	bad := func(code int, msg string) { http.Error(w, msg, code) }
	addr := strings.TrimSpace(req.Addr)
	if req.Attempt < 1 || req.Attempt > reachAttempts {
		bad(http.StatusBadRequest, "bad request")
		return
	}
	if ip := net.ParseIP(addr); ip != nil {
		if ip.IsLoopback() || ip.IsUnspecified() {
			bad(http.StatusBadRequest, "loopback addresses are not allowed")
			return
		}
	} else if len(addr) > 253 || !reachHostRe.MatchString(addr) {
		bad(http.StatusBadRequest, "enter an IP address or a host name")
		return
	}
	if strings.EqualFold(strings.TrimSuffix(addr, "."), "localhost") {
		bad(http.StatusBadRequest, "loopback addresses are not allowed")
		return
	}

	if sip, dip := net.ParseIP(req.SrcAddr), net.ParseIP(addr); sip != nil && dip != nil && probe.Family(sip) != probe.Family(dip) {
		bad(http.StatusBadRequest, fmt.Sprintf("the source address is %s but the destination is %s", probe.Family(sip), probe.Family(dip)))
		return
	}

	s.st.mu.Lock()
	destName := addr
	if req.Dest != "" {
		var addrs []string
		if a := s.st.st.Agents[req.Dest]; a != nil {
			addrs, destName = agentAddresses(a), a.Name
		} else if l := s.st.st.Locals[req.Dest]; l != nil {
			addrs, destName = []string{l.Address}, l.Name
		} else {
			s.st.mu.Unlock()
			bad(http.StatusNotFound, "unknown destination device")
			return
		}
		if !slices.Contains(addrs, addr) {
			s.st.mu.Unlock()
			bad(http.StatusBadRequest, "that is not an address of "+destName)
			return
		}
	}
	var job *Job
	var ch chan proto.Result
	if req.Source != "master" {
		a := s.st.st.Agents[req.Source]
		switch {
		case a == nil || !reachSource(a) || s.belowMin(a):
			s.st.mu.Unlock()
			bad(http.StatusBadRequest, "this device cannot be a source (report only, not active, or unknown)")
			return
		case !s.online(a, time.Now().Unix()):
			s.st.mu.Unlock()
			bad(http.StatusConflict, a.Name+" is not connected")
			return
		case req.SrcAddr != "" && !slices.Contains(agentAddresses(a), req.SrcAddr):
			s.st.mu.Unlock()
			bad(http.StatusBadRequest, "that is not an address of "+a.Name)
			return
		}
		params, _ := json.Marshal(proto.NetPingParams{Target: addr, Source: req.SrcAddr, TimeoutMs: int(reachTimeout.Milliseconds())})
		job = s.enqueue(a, &Job{Type: proto.CmdNetPing, Params: params, Actor: actor(r), Timeout: int(reachWait / time.Second)})
		ch = make(chan proto.Result, 1)
		if s.pings == nil {
			s.pings = map[string]chan proto.Result{}
		}
		s.pings[job.ID] = ch
	} else if req.SrcAddr != "" && !slices.Contains(masterAddrs(), req.SrcAddr) {
		s.st.mu.Unlock()
		bad(http.StatusBadRequest, "that is not an address of the master")
		return
	}

	s.st.mu.Unlock()

	var res proto.NetPingResult
	var err error
	if job == nil {
		ctx, cancel := context.WithTimeout(r.Context(), reachWait)
		res, err = probe.NetPing(ctx, proto.NetPingParams{Target: addr, Source: req.SrcAddr, TimeoutMs: int(reachTimeout.Milliseconds())})
		cancel()
	} else {
		res, err = s.reachAgentWait(r.Context(), job, ch)
	}
	if err != nil {
		bad(http.StatusBadGateway, clip(err.Error(), 300))
		return
	}
	scope := ""
	if ip := net.ParseIP(res.Addr); ip != nil {
		scope = addrScope(ip)
	}
	writeJSON(w, map[string]any{"addr": res.Addr, "reply": res.Reply, "ms": res.Ms, "error": res.Error, "scope": scope})
}

var reachLookupAddr = net.DefaultResolver.LookupAddr

func (s *Server) handleReachRDNS(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Addr string `json:"addr"`
	}
	if !readJSON(w, r, &req, 512) {
		return
	}
	ip := net.ParseIP(strings.TrimSpace(req.Addr))
	if ip == nil || ip.IsLoopback() || ip.IsUnspecified() {
		http.Error(w, "not an address that can be looked up", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reachRDNSWait)
	defer cancel()
	names, _ := reachLookupAddr(ctx, ip.String())
	out := []string{}
	for _, n := range names {
		if n = strings.TrimSuffix(n, "."); n != "" && len(out) < 10 {
			out = append(out, clip(n, 253))
		}
	}
	writeJSON(w, map[string]any{"addr": ip.String(), "names": out})
}

func (s *Server) reachAgentWait(ctx context.Context, j *Job, ch chan proto.Result) (proto.NetPingResult, error) {
	var out proto.NetPingResult
	timer := time.NewTimer(reachWait)
	defer timer.Stop()
	var res proto.Result
	answered := false
	select {
	case res = <-ch:
		answered = true
	case <-timer.C:
	case <-ctx.Done():
	}
	s.st.mu.Lock()
	delete(s.pings, j.ID)
	s.st.dropJob(j.ID) // never shown and never kept: it would only push real jobs out of the history
	s.st.mu.Unlock()
	switch {
	case !answered:
		return out, fmt.Errorf("the agent did not answer within %s", reachWait)
	case !res.OK:
		return out, fmt.Errorf("%s", res.Error)
	}
	if err := json.Unmarshal(res.Data, &out); err != nil {
		return out, fmt.Errorf("the agent sent no readable answer")
	}
	return out, nil
}
