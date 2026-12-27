package master

// Website API: overview, systems, jobs and settings.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"coremon/internal/feature/updates"
	"coremon/internal/proto"
)

const (
	minPasswordLen = 6
	maxPasswordLen = 40
	maxTokenHours  = 3
)

type updatesSummary struct {
	Total           int   `json:"total"`
	Security        int   `json:"security"`
	RebootRequired  bool  `json:"reboot_required"`
	CheckedAt       int64 `json:"checked_at"`
	SecurityFromCVE bool  `json:"security_from_cve,omitempty"`
	NoSources       bool  `json:"no_sources,omitempty"`
}

type agentView struct {
	Maint        *Maintenance               `json:"maint,omitempty"` // in maintenance
	ID           string                     `json:"id"`
	Name         string                     `json:"name"`
	GroupID      string                     `json:"group_id"`
	Order        int                        `json:"order"`
	Status       string                     `json:"status"`
	Online       bool                       `json:"online"`
	LastSeen     int64                      `json:"last_seen"`
	EnrolledAt   int64                      `json:"enrolled_at"`
	CoreVersion  string                     `json:"core_version"`
	CoreLatest   string                     `json:"core_latest"`
	CoreIsLatest bool                       `json:"core_is_latest"`
	DesiredCore  string                     `json:"desired_core"`
	IsMaster     bool                       `json:"is_master"`
	AgentReport  bool                       `json:"agent_report_only"`
	ReportLock   bool                       `json:"report_locked,omitempty"` // report only, locked on the device itself
	ConsoleOff   bool                       `json:"console_disabled,omitempty"`
	RebootOff    bool                       `json:"reboot_disabled,omitempty"`
	OSSupport    *osSupport                 `json:"os_support,omitempty"`
	IgnoredUnits []string                   `json:"ignored_units,omitempty"` // failed services ignored by an admin
	BelowMin     bool                       `json:"below_min"`
	MinAgent     string                     `json:"min_agent,omitempty"`
	Facts        proto.Facts                `json:"facts"`
	Features     []string                   `json:"features"`
	Updates      *updatesSummary            `json:"updates,omitempty"`
	Vulns        *vulnView                  `json:"vulns,omitempty"`
	Busy         int                        `json:"busy"`
	Removing     bool                       `json:"removing"`
	State        map[string]json.RawMessage `json:"state,omitempty"`
	StateAt      map[string]int64           `json:"state_at,omitempty"`
	Monitor      string                     `json:"monitor"` // "agent" or "local"
	Local        *localView                 `json:"local,omitempty"`
	Conflicts    []ipConflict               `json:"ip_conflicts,omitempty"`
	Probe        *agentProbeView            `json:"probe,omitempty"`       // the agent checks agentless devices
	ProbeOn      bool                       `json:"probe_on,omitempty"`    // allowed to act as a remote probe
	Checks       *localView                 `json:"checks,omitempty"`      // agent device: its services, checked from outside
	CheckAddrs   []string                   `json:"check_addrs,omitempty"` // agent device page: addresses its checks can use
	Via          *devRef                    `json:"via,omitempty"`         // "Connected via"
	ViaChain     []devRef                   `json:"via_chain,omitempty"`   // device page: every device above it, nearest first
	Unreach      *devRef                    `json:"unreach,omitempty"`     // down, cut off behind this device (down or in maintenance)
	OwnCPU       bool                       `json:"own_cpu,omitempty"`     // agent device page: a container, its CPU check is a percentage
	Disks        []proto.DiskInfo           `json:"disks,omitempty"`       // agent device page: its filesystems, for a Disk space service
	Found        *healthFound               `json:"found,omitempty"`       // agent device page: disks and pools that could be checked
	SmartHint    bool                       `json:"smart_hint,omitempty"`  // agent device page: it has disks but no smartmontools
	Guests       *guestsView                `json:"guests,omitempty"`      // agent device page, Proxmox VE host: its containers and VMs
	Ports        *portsView                 `json:"ports,omitempty"`       // device page: the detailed scan
	wiring
	SNMPPorts int       `json:"snmp_ports,omitempty"` // a switch read over SNMP: how many ports it has
	Connected []connRef `json:"connected,omitempty"`  // device page of a switch: what is on it
	DevState  *devState `json:"dev_state,omitempty"`
}

func (s *Server) setVia(v *agentView, via string, down, full bool) {
	if via != "" {
		v.Via = s.devRefOf(via)
	}
	if x := s.wire(v.ID); x != nil {
		v.wiring = *x
	}
	if v.IsSwitch {
		v.SNMPPorts = s.snmpPorts(v.ID)
	}
	if full {
		v.ViaChain = s.viaChain(v.ID)
		if v.IsSwitch {
			v.Connected = s.connected(v.ID)
		}
	}
	if !v.CanBeOff {
		v.Unreach = s.unreachable(v.ID, down)
	}
}

func (s *Server) view(a *Agent, full bool) agentView {
	now := time.Now().Unix()
	v := agentView{
		ID: a.ID, Name: a.Name, GroupID: a.GroupID, Order: a.Order, Status: a.Status, Online: s.online(a, now),
		LastSeen: a.LastSeen, EnrolledAt: a.EnrolledAt, CoreVersion: a.CoreVersion,
		Facts: a.Facts, Removing: a.Removing, DesiredCore: a.DesiredCore, Features: []string{}, Monitor: "agent",
		Maint: a.Maint,
	}
	v.Conflicts = s.agentConflicts(a)
	v.CoreLatest = s.repo.coreLatest()
	v.CoreIsLatest = v.CoreLatest != "" && a.CoreVersion == v.CoreLatest
	v.AgentReport = a.ReportOnly
	v.ReportLock = a.ReportLock
	v.ConsoleOff = a.ConsoleOff
	v.RebootOff = a.RebootOff
	v.OSSupport = s.supportFor(a.Facts.OSID, a.Facts.OSVersion, time.Now())
	v.IgnoredUnits = a.IgnoredUnits
	for _, f := range a.Features {
		v.Features = append(v.Features, f.Name)
	}
	own := s.ownIPs()
	for _, ip := range a.Facts.IPs {
		if own[ip] {
			v.IsMaster = true
		}
	}
	if raw, ok := a.State["updates"]; ok {
		var u updatesSummary
		if json.Unmarshal(raw, &u) == nil {
			v.Updates = &u
		}
	}
	if s.ovBusy != nil {
		v.Busy = s.ovBusy[a.ID]
	} else {
		for _, j := range s.st.st.Jobs {
			if j.AgentID == a.ID && !j.done() {
				v.Busy++
			}
		}
	}
	if full {
		v.State, v.StateAt = a.State, a.StateAt
	}
	v.Vulns = s.vulnsFor(a, full)
	if v.Updates != nil && v.Updates.SecurityFromCVE {
		v.Updates.Security = 0
		if v.Vulns != nil {
			v.Updates.Security = min(v.Vulns.fixPkgs, v.Updates.Total)
		}
	}
	if p := s.agentProbe(a, own); p != nil {
		v.ProbeOn = p.On
	}
	if full {
		v.Probe = s.agentProbe(a, own)
		v.CheckAddrs = agentAddresses(a)
	}
	if agentHasChecks(a) {
		v.Checks = s.checksView(a.Checks, full, !v.Online)
	}
	if full {
		v.OwnCPU, v.Disks, v.Found, v.SmartHint = a.OwnCPU, a.Disks, a.Found, a.smartHint()
		if p := a.Facts.Platform; p != nil && p.ID == "pve" {
			v.Guests = s.guestsViewOf(a)
		}
	}
	s.setVia(&v, a.Via, a.Maint == nil && a.Status != StatusPending && !v.Online, full)
	if s.belowMin(a) {
		v.BelowMin, v.MinAgent = true, s.minAgent()
		v.Facts = proto.Facts{OS: a.Facts.OS, Arch: a.Facts.Arch}
		v.Features, v.Updates, v.OSSupport, v.State, v.StateAt, v.Vulns = []string{}, nil, nil, nil, nil, nil
		v.AgentReport, v.IsMaster = false, false
	}
	v.DevState = v.state()
	return v
}

func (s *Server) orderedAgents() []*Agent {
	gpos := map[string]int{"": len(s.st.st.Groups)}
	for i, g := range s.st.st.Groups {
		gpos[g.ID] = i
	}
	out := make([]*Agent, 0, len(s.st.st.Agents))
	for _, a := range s.st.st.Agents {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if gpos[a.GroupID] != gpos[b.GroupID] {
			return gpos[a.GroupID] < gpos[b.GroupID]
		}
		if a.Order != b.Order {
			return a.Order < b.Order
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return out
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	var upd map[string]any
	if u := userFrom(r); u != nil && u.Role == RoleAdmin {
		if o := s.currentOffer(); o != nil && versionLess(s.cfg.Version, o.Version) {
			upd = map[string]any{"version": o.Version, "test": o.Path != ""}
		}
	}
	updJSON, _ := json.Marshal(upd)
	s.ov.serve(w, r, updJSON, s.buildOverview)
}

// buildOverview: everything of the overview that is the same for every user.
func (s *Server) buildOverview() []byte {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	agents, virtuals, active := s.deviceViews()
	s.sortViews(agents)
	up := s.upstreamView()
	b, _ := json.Marshal(map[string]any{
		"agents": agents, "groups": s.st.st.Groups, "active_jobs": active, "server_time": time.Now().Unix(),
		"settings": s.st.st.Settings, "repo": s.repo.summary(),
		"virtuals": virtuals, "upstream": up, "gateway": s.gateway(), "health": totalsOf(agents, virtuals, up),
		"agent_max": maxAgentDevices, "via_tips": s.tipLinks(),
	})
	return b
}

// deviceViews: every device as the overview shows it, and the number of open
// jobs. The caller holds s.st.mu.
func (s *Server) deviceViews() ([]agentView, []virtualView, int) {
	active := 0
	s.ovBusy = map[string]int{}
	for _, j := range s.st.st.Jobs {
		if !j.done() && j.Type != jobLookup {
			active++
			s.ovBusy[j.AgentID]++
		}
	}
	defer func() { s.ovBusy = nil }()
	agents := make([]agentView, 0, len(s.st.st.Agents)+len(s.st.st.Locals))
	for _, a := range s.st.st.Agents {
		agents = append(agents, s.view(a, false))
	}
	for _, d := range s.st.st.Locals {
		agents = append(agents, s.localDeviceView(d, false))
	}
	return agents, s.virtualViews(), active
}

func (s *Server) agentOr404(w http.ResponseWriter, r *http.Request) *Agent {
	a := s.st.st.Agents[r.PathValue("id")]
	if a == nil {
		http.Error(w, "agent not found", http.StatusNotFound)
	}
	return a
}

func (s *Server) jobsFor(agentID string, limit int, activeOnly bool) []*Job {
	return s.jobsFiltered(agentID, "", limit, activeOnly)
}

func (s *Server) jobsFiltered(agentID, actor string, limit int, activeOnly bool) []*Job {
	out := []*Job{}
	for i := len(s.st.st.Jobs) - 1; i >= 0 && len(out) < limit; i-- {
		j := s.st.st.Jobs[i]
		if j.Type != proto.CmdNetPing && (agentID == "" || j.AgentID == agentID) && (actor == "" || strings.EqualFold(j.Actor, actor)) && (!activeOnly || !j.done()) {
			out = append(out, j)
		}
	}
	return out
}

func (s *Server) handleAgentGet(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	svcLimits := map[string]int{"interval_min": minSvcInterval, "interval_max": maxSvcInterval, "interval": defaultSvcInterval,
		"retries_max": maxSvcRetries, "retries": defaultSvcRetries, "timeout_min": minSvcTimeout, "timeout_max": maxSvcTimeout, "timeout": defaultSvcTimeout,
		"ping_interval": s.st.st.Local.IntervalSec, "ping_down_after": s.st.st.Local.DownAfter}
	if d := s.st.st.Locals[r.PathValue("id")]; d != nil {
		v := s.localDeviceView(d, true)
		v.Ports = s.portsFor(nil, d)
		writeJSON(w, map[string]any{"agent": v, "jobs": []*Job{}, "repo": s.repo.summary(), "groups": s.st.st.Groups,
			"presets": svcPresets, "svc_methods": svcMethods, "svc_limits": svcLimits})
		return
	}
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	v := s.view(a, true)
	if a.Status != StatusPending && !s.belowMin(a) {
		v.Ports = s.portsFor(a, nil)
	}
	writeJSON(w, map[string]any{"agent": v, "jobs": s.jobsFor(a.ID, 50, false),
		"repo": s.repo.summary(), "groups": s.st.st.Groups, "console": consoleMode(userFrom(r), s.st.st.Settings) != "", "console_why": consoleWhyNot(a, s.st.st.Settings),
		"presets": svcPresets, "svc_methods": svcMethods, "svc_limits": svcLimits})
}

var actionNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

const maxActionPackages = 5000

func checkActionParams(feature, action string, params json.RawMessage) error {
	if !actionNameRe.MatchString(feature) || !actionNameRe.MatchString(action) {
		return errors.New("invalid function or action name")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(params, &obj) != nil || obj == nil {
		return errors.New("parameters must be an object")
	}
	if raw, ok := obj["packages"]; ok {
		var pkgs []string
		if json.Unmarshal(raw, &pkgs) != nil {
			return errors.New("packages must be a list of names")
		}
		if len(pkgs) > maxActionPackages {
			return fmt.Errorf("at most %d packages at once", maxActionPackages)
		}
		for _, p := range pkgs {
			if !updates.PackageNameRe.MatchString(p) {
				return fmt.Errorf("invalid package name %q", clip(p, 64))
			}
		}
	}
	return nil
}

func (s *Server) setGroup(a *Agent, groupID string) error {
	if groupID != "" && s.st.group(groupID) == nil {
		return fmt.Errorf("group not found")
	}
	if a.GroupID != groupID {
		a.Order = s.st.nextOrder(groupID)
		a.GroupID = groupID
	}
	return nil
}

func (s *Server) handleAgentUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name       *string `json:"name"`
		GroupID    *string `json:"group_id"`
		ReportOnly *bool   `json:"report_only"`
		Via        *string `json:"via"`
		wireReq
	}
	if !readJSON(w, r, &req, 16<<10) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	via, err := a.Via, error(nil)
	if req.Via != nil {
		via, err = s.checkVia(a.ID, *req.Via)
	}
	wire := a.wiring
	if err == nil {
		wire, err = s.newWire(a.wiring, a.Via, via, req.wireReq)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if wire.CanBeOff && !a.CanBeOff && onMaster(a, s.ownIPs()) {
		http.Error(w, a.Name+" is the master's own system: it has to stay on", http.StatusConflict)
		return
	}
	var changes []string
	if via != a.Via {
		changes = append(changes, "connected via "+s.viaName(a.Via)+" → "+s.viaName(via))
		a.Via = via
	}
	if changes = append(changes, s.setWire(a.ID, wire)...); len(changes) > 0 {
		s.audit.writeAgent(actor(r), clientIP(r), "device.via_changed", a, strings.Join(changes, "; "))
	}
	if req.Name != nil {
		n, err := checkName("device name", *req.Name, maxSystemName)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if n != "" {
			a.Name = n
		}
	}
	if req.GroupID != nil {
		if err := s.setGroup(a, *req.GroupID); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	}
	if req.ReportOnly != nil && s.belowMin(a) {
		http.Error(w, upgradeOnlyMsg(a, s.minAgent()), http.StatusConflict)
		return
	}
	if req.ReportOnly != nil && a.Status != StatusPending {
		var j *Job
		switch {
		case *req.ReportOnly && a.Status != StatusReportOnly:
			a.Status = StatusReportOnly

			n := s.cancelQueued(a, "device set to report only")
			j = s.syncMode(a, actor(r))
			s.audit.writeJob(actor(r), clientIP(r), "agent.report_only", a, plural(n, "queued job")+" cancelled", j)
		case !*req.ReportOnly && a.Status != StatusActive:
			if a.ReportLock {
				http.Error(w, "report only is locked on the device itself (report_only_locked in its agent.json); remove the lock there first", http.StatusConflict)
				return
			}
			a.Status = StatusActive
			j = s.syncMode(a, actor(r))
			s.audit.writeJob(actor(r), clientIP(r), "agent.allow_changes", a, "", j)
		}
		s.wake(a.ID)
	}
	s.st.markDirty()
	writeJSON(w, s.view(a, false))
}

func (s *Server) handleApprove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		GroupID string `json:"group_id"`
	}
	if !readJSON(w, r, &req, 16<<10) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	if a.Status != "pending" {
		http.Error(w, "agent is not pending", http.StatusConflict)
		return
	}
	n, err := checkName("device name", req.Name, maxSystemName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if n != "" {
		a.Name = n
	}
	if err := s.setGroup(a, req.GroupID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.Status = StatusActive
	if a.ReportLock {
		a.Status = StatusReportOnly
	}
	s.osSupportCheck(a, time.Now())
	s.st.markDirty()
	s.wake(a.ID)
	s.audit.writeAgent(actor(r), clientIP(r), "agent.approved", a, "")
	go s.schedulerTick()
	writeJSON(w, s.view(a, false))
}

func (s *Server) handleRemove(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Uninstall bool `json:"uninstall"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	if req.Uninstall && s.online(a, time.Now().Unix()) {
		a.Removing = true
		j := s.enqueue(a, &Job{Type: proto.CmdUninstall, Actor: actor(r), Timeout: 120})
		s.audit.writeJob(actor(r), clientIP(r), "agent.uninstall", a, "", j)
		writeJSON(w, map[string]any{"job": j.ID})
		return
	}
	delete(s.st.st.Agents, a.ID)
	s.dropHistory(a.ID)
	delete(s.wakes, a.ID)
	s.dropVia(a.ID)
	s.st.markDirty()
	s.markChecks()
	s.probeSyncAll(time.Now())
	s.kickVulns()
	s.audit.writeAgent(actor(r), clientIP(r), "agent.removed", a, "")
	writeJSON(w, map[string]any{"removed": true})
}

func (s *Server) handleCoreUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Version string `json:"version"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	if s.maintOffline(a) {
		http.Error(w, a.Name+maintOfflineMsg, http.StatusConflict)
		return
	}
	if req.Version == "" {
		req.Version = s.repo.coreLatest()
	}
	if min := s.minAgent(); min != "" && versionLess(req.Version, min) {
		http.Error(w, fmt.Sprintf("agent %s is older than the lowest allowed version %s", req.Version, min), http.StatusBadRequest)
		return
	}
	goos, arch := a.Facts.OS, a.Facts.Arch
	if goos == "" {
		goos = "linux"
	}
	if s.repo.find("core", req.Version, goos, arch) == nil {
		http.Error(w, fmt.Sprintf("agent %s for %s-%s is not available on the master", req.Version, goos, arch), http.StatusBadRequest)
		return
	}
	if req.Version == a.CoreVersion {
		a.DesiredCore = ""
		s.st.markAgents()
		writeJSON(w, map[string]any{"agent": s.view(a, false)})
		return
	}
	// Agents only go up (the agent refuses anything else itself too).
	if a.CoreVersion != "" && !versionLess(a.CoreVersion, req.Version) {
		http.Error(w, fmt.Sprintf("agent %s is older than %s, which %s runs: agents only update to a higher version", req.Version, a.CoreVersion, a.Name), http.StatusConflict)
		return
	}
	a.DesiredCore = req.Version
	s.st.markAgents()
	from := a.CoreVersion
	res := map[string]any{"agent": s.view(a, false)}
	j := s.requestCore(a, req.Version, actor(r))
	if j != nil {
		res["job"] = j.ID
	}
	s.audit.writeJob(actor(r), clientIP(r), "agent.upgrade", a, from+" → "+req.Version, j)
	writeJSON(w, res)
}

func (s *Server) handleActions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AgentIDs []string        `json:"agent_ids"`
		Feature  string          `json:"feature"`
		Action   string          `json:"action"`
		Params   json.RawMessage `json:"params"`
	}
	if !readJSON(w, r, &req, 256<<10) {
		return
	}
	if len(req.Params) == 0 || string(req.Params) == "null" {
		req.Params = json.RawMessage("{}")
	}
	if err := checkActionParams(req.Feature, req.Action, req.Params); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.AgentIDs) > 10000 {
		http.Error(w, "too many devices", http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	jobs := []string{}
	errs := []string{}
	var batch []spreadJob
	mutating := false
	for _, id := range req.AgentIDs {
		a := s.st.st.Agents[id]
		if d := s.st.st.Locals[id]; d != nil {
			errs = append(errs, d.Name+": agentless, monitored by the master; agent actions do not apply")
			continue
		}
		if a == nil {
			errs = append(errs, cleanText(id, 32)+": not found")
			continue
		}
		if s.belowMin(a) {
			errs = append(errs, upgradeOnlyMsg(a, s.minAgent()))
			continue
		}
		if a.Status == StatusReportOnly && !readOnlyAction(req.Feature) {
			errs = append(errs, a.Name+": report only — allow changes first")
			continue
		}
		if a.Status != StatusActive && a.Status != StatusReportOnly {
			errs = append(errs, a.Name+": agent is "+a.Status)
			continue
		}
		if s.maintOffline(a) {
			errs = append(errs, a.Name+maintOfflineMsg)
			continue
		}
		if a.RebootOff && req.Feature == "system" && req.Action == "reboot" {
			errs = append(errs, a.Name+": "+rebootOffMsg)
			continue
		}
		f := a.feature(req.Feature)
		if f == nil {
			errs = append(errs, a.Name+": agent "+a.CoreVersion+" has no "+req.Feature+" function (update the agent)")
			continue
		}
		spec := f.Action(req.Action)
		if spec == nil {
			errs = append(errs, a.Name+": unknown action "+req.Action)
			continue
		}
		batch = append(batch, spreadJob{a, &Job{Type: proto.CmdAction, Feature: req.Feature, Action: req.Action, Params: req.Params, Actor: actor(r), Timeout: spec.Timeout}})
		mutating = mutating || spec.Mutating
	}
	for _, j := range s.enqueueSpread(batch) {
		jobs = append(jobs, j.ID)
		if mutating {
			s.audit.writeJob(actor(r), clientIP(r), req.Feature+"."+req.Action, s.st.st.Agents[j.AgentID], string(req.Params), j)
		}
	}
	writeJSON(w, map[string]any{"jobs": jobs, "errors": errs})
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q := r.URL.Query()
	beforeT, _ := strconv.ParseInt(q.Get("before_t"), 10, 64)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	var jobs any
	var more bool
	if q.Get("agent") == "" {
		jobs, more = s.jobsGrouped(q.Get("user"), q.Get("active") == "1", q.Get("before"), beforeT, limit)
	} else {
		jobs, more = s.jobsPage(q.Get("agent"), q.Get("user"), q.Get("active") == "1", q.Get("before"), beforeT, limit)
	}
	names := map[string]string{}
	for _, a := range s.st.st.Agents {
		names[a.ID] = a.Name
	}
	for _, j := range s.st.st.Jobs {
		if d := s.st.st.Locals[j.AgentID]; d != nil {
			names[d.ID] = d.Name
		}
	}
	users := []string{}
	for _, u := range s.st.st.Users {
		users = append(users, u.Name)
	}
	sort.Strings(users)
	writeJSON(w, map[string]any{"jobs": jobs, "names": names, "users": users, "more": more, "retention_days": s.st.st.Settings.RetentionDays})
}

func (s *Server) jobsStart(beforeID string, beforeT int64) int {
	if beforeID == "" {
		return len(s.st.st.Jobs) - 1
	}
	for i, j := range s.st.st.Jobs {
		if j.ID == beforeID {
			return i - 1
		}
	}
	if beforeT > 0 {
		for i := len(s.st.st.Jobs) - 1; i >= 0; i-- {
			if s.st.st.Jobs[i].Created < beforeT {
				return i
			}
		}
	}
	return -1
}

type jobEntry struct {
	*Job
	Batch []*Job `json:"batch,omitempty"`
}

const batchWindow = 10 // seconds between the first and last job of one batch

func batchKey(j *Job) string { return j.Actor + "|" + j.Type + "|" + j.Feature + "|" + j.Action }

func (s *Server) jobsGrouped(actor string, activeOnly bool, beforeID string, beforeT int64, limit int) ([]jobEntry, bool) {
	out := []jobEntry{}
	jobs := s.st.st.Jobs
	for i := s.jobsStart(beforeID, beforeT); i >= 0; {
		j := jobs[i]
		if j.Type == proto.CmdNetPing {
			i--
			continue
		}
		group := []*Job{j}
		seen := map[string]bool{j.AgentID: true}
		k := i - 1
		for ; k >= 0; k-- {
			o := jobs[k]
			if batchKey(o) != batchKey(j) || j.Created-o.Created > batchWindow || seen[o.AgentID] {
				break
			}
			seen[o.AgentID] = true
			group = append(group, o)
		}
		i = k
		if actor != "" && !strings.EqualFold(j.Actor, actor) {
			continue
		}
		if activeOnly {
			active := false
			for _, g := range group {
				if !g.done() {
					active = true
				}
			}
			if !active {
				continue
			}
		}
		if len(out) == limit {
			return out, true
		}
		e := jobEntry{Job: j}
		if len(group) > 1 {
			e.Batch = group
		}
		out = append(out, e)
	}
	return out, false
}

func (s *Server) jobsPage(agentID, actor string, activeOnly bool, beforeID string, beforeT int64, limit int) ([]*Job, bool) {
	out := []*Job{}
	start := s.jobsStart(beforeID, beforeT)
	for i := start; i >= 0; i-- {
		j := s.st.st.Jobs[i]
		if j.Type != proto.CmdNetPing && (agentID == "" || j.AgentID == agentID) && (actor == "" || strings.EqualFold(j.Actor, actor)) && (!activeOnly || !j.done()) {
			if len(out) == limit {
				return out, true
			}
			out = append(out, j)
		}
	}
	return out, false
}

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	off, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
	s.st.mu.Lock()
	j := s.st.jobByID(r.PathValue("id"))
	var jc Job
	name := ""
	if j != nil {
		jc = *j
		if a := s.st.st.Agents[j.AgentID]; a != nil {
			name = a.Name
		}
	}
	s.st.mu.Unlock()
	if j == nil {
		http.Error(w, "job not found", http.StatusNotFound)
		return
	}
	logData := ""
	if f, err := os.Open(s.st.jobLogPath(jc.ID)); err == nil {
		if off > 0 {
			f.Seek(off, io.SeekStart)
		}
		b, _ := io.ReadAll(io.LimitReader(f, 2<<20))
		f.Close()
		logData = string(b)
		off += int64(len(b))
	}
	writeJSON(w, map[string]any{"job": jc, "agent_name": name, "log": logData, "offset": off})
}

func (s *Server) handleTokens(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	out := []*EnrollToken{}
	for _, t := range s.st.st.Tokens {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	writeJSON(w, out)
}

func (s *Server) handleTokenCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Note     string `json:"note"`
		TTLHours int    `json:"ttl_hours"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}

	if req.TTLHours <= 0 {
		req.TTLHours = 1
	}
	if req.TTLHours > maxTokenHours {
		http.Error(w, fmt.Sprintf("an install command is valid for at most %d hours", maxTokenHours), http.StatusBadRequest)
		return
	}
	note, err := checkName("note", req.Note, maxNoteLen)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if s.baseURL(r) == "" {
		http.Error(w, badHostMsg, http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	full := len(s.st.st.Agents) >= maxAgentDevices
	s.st.mu.Unlock()
	if full {
		http.Error(w, fmt.Sprintf("The limit of %d agent devices is reached.", maxAgentDevices), http.StatusConflict)
		return
	}
	tok := randHex(16)
	t := &EnrollToken{Hash: sha256hex(tok), Prefix: tok[:6], Note: note,
		Created: time.Now().Unix(), Expires: time.Now().Add(time.Duration(req.TTLHours) * time.Hour).Unix()}
	s.st.mu.Lock()
	s.st.st.Tokens[t.Hash] = t
	s.st.markDirty()
	s.st.mu.Unlock()
	s.audit.write(actor(r), clientIP(r), "token.created", t.Prefix, t.Note)
	writeJSON(w, map[string]any{"token": tok, "command": s.installCommand(r, tok), "expires": t.Expires, "has_core": s.repo.coreLatest() != ""})
}

func (s *Server) handleTokenDelete(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	if t := s.st.st.Tokens[r.PathValue("hash")]; t != nil {
		delete(s.st.st.Tokens, t.Hash)
		s.st.markDirty()
		s.audit.write(actor(r), clientIP(r), "token.revoked", t.Prefix, t.Note)
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	url := s.indexURL()
	vs := s.vulnStatus(s.vulnDays())
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	tv := tfaView(s.st.st.Settings, clientIP(r))
	reg, conn := s.deviceCounts(time.Now().Unix())
	writeJSON(w, map[string]any{"settings": s.st.st.Settings, "devices": map[string]int{"registered": reg, "connected": conn, "max": maxAgentDevices}, "client_ip": tv["client_ip"], "client_trusted": tv["client_trusted"],
		"client_never": tv["client_never"], "tfa_never_unused": tv["tfa_never_unused"], "pin": s.currentPin(), "suggested_url": s.derivedURL(r), "suggested_outside": s.outsideBaseOf(Settings{MasterURL: s.st.st.Settings.MasterURL}, r), "index_url": url, "vulns": vs,
		"os_info": s.osInfoStatus(s.st.st.Settings.OSInfoDays), "os_info_choices": osInfoChoices,
		"vuln_choices":   vulnChoices,
		"agent_versions": s.repo.coreVersions(), "min_agent": s.minAgent(),
		"next_purge": s.nextPurgeAt().Unix(), "website_port": s.websitePort(), "outside_port": s.outsidePort(), "ui_port_error": s.uiPortError(),
		"limits": map[string]int{"heartbeat_min": minHeartbeat, "heartbeat_max": maxHeartbeat, "retention_min": minRetention, "retention_max": maxRetention,
			"check_history_min": minCheckHistDays, "check_history_max": maxCheckHistDays}})
}

func (s *Server) handleRetentionPreview(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	days = clamp(days, minRetention, maxRetention)
	s.st.mu.Lock()
	cur := s.st.st.Settings.RetentionDays
	s.st.mu.Unlock()
	at := s.nextPurgeAt()
	if days != cur {
		at = purgeAfterChange(time.Now())
	}
	cutoff, audit, conn, jobs := s.purgePreview(days, at)
	writeJSON(w, map[string]any{"days": days, "at": at.Unix(), "cutoff": cutoff, "audit": audit, "conn": conn, "jobs": jobs})
}

var masterURLRe = regexp.MustCompile(`^https://[A-Za-z0-9.\-\[\]:]+$`)

func (s *Server) handleGroupCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	name, err := checkName("group name", req.Name, maxGroupName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if name == "" {
		http.Error(w, "group name is required", http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	for _, g := range s.st.st.Groups {
		if strings.EqualFold(g.Name, name) {
			http.Error(w, "a group with this name exists", http.StatusConflict)
			return
		}
	}
	g := &Group{ID: "g_" + randHex(6), Name: name}
	s.st.st.Groups = append(s.st.st.Groups, g)
	s.st.markDirty()
	s.audit.write(actor(r), clientIP(r), "group.created", name, "")
	writeJSON(w, g)
}

func (s *Server) handleGroupUpdate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if !readJSON(w, r, &req, 4096) {
		return
	}
	name, err := checkName("group name", req.Name, maxGroupName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if name == "" {
		http.Error(w, "group name is required", http.StatusBadRequest)
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	g := s.st.group(r.PathValue("id"))
	if g == nil {
		http.Error(w, "group not found", http.StatusNotFound)
		return
	}
	old := g.Name
	g.Name = name
	s.st.markDirty()
	s.audit.write(actor(r), clientIP(r), "group.renamed", name, "was "+old)
	writeJSON(w, g)
}

func (s *Server) handleGroupDelete(w http.ResponseWriter, r *http.Request) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	id := r.PathValue("id")
	g := s.st.group(id)
	if g == nil {
		http.Error(w, "group not found", http.StatusNotFound)
		return
	}

	members := []*Agent{}
	for _, a := range s.orderedAgents() {
		if a.GroupID == id {
			members = append(members, a)
		}
	}
	next := s.st.nextOrder("")
	for _, a := range members {
		a.GroupID, a.Order = "", next
		next++
	}
	moved := len(members)
	for _, d := range s.st.st.Locals {
		if d.GroupID == id {
			d.GroupID, d.Order = "", next
			next++
			moved++
		}
	}
	for _, v := range s.st.st.Virtuals {
		if v.GroupID == id {
			v.GroupID, v.Order = "", next
			next++
			moved++
		}
	}
	groups := s.st.st.Groups[:0]
	for _, x := range s.st.st.Groups {
		if x.ID != id {
			groups = append(groups, x)
		}
	}
	s.st.st.Groups = groups
	s.st.markDirty()
	s.audit.write(actor(r), clientIP(r), "group.deleted", g.Name, plural(moved, "device")+" moved to Ungrouped")
	writeJSON(w, map[string]bool{"ok": true})
}

const rebootOffMsg = "reboot is switched off on the device itself"

func (s *Server) handleLayout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Groups []struct {
			ID     string   `json:"id"`
			Agents []string `json:"agents"`
		} `json:"groups"`
	}
	if !readJSON(w, r, &req, 256<<10) {
		return
	}
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	byID := map[string]*Group{}
	for _, g := range s.st.st.Groups {
		byID[g.ID] = g
	}
	order := []*Group{}
	seenG := map[string]bool{}
	seenA := map[string]bool{}
	for _, gl := range req.Groups {
		if gl.ID != "" {
			g := byID[gl.ID]
			if g == nil || seenG[gl.ID] {
				http.Error(w, "unknown or duplicate group "+gl.ID, http.StatusBadRequest)
				return
			}
			seenG[gl.ID] = true
			order = append(order, g)
		}
		for _, id := range gl.Agents {
			if (s.st.st.Agents[id] == nil && s.st.st.Locals[id] == nil && !s.isPlainVirtual(id)) || seenA[id] {
				http.Error(w, "unknown or duplicate device "+cleanText(id, 32), http.StatusBadRequest)
				return
			}
			seenA[id] = true
		}
	}

	for _, g := range s.st.st.Groups {
		if !seenG[g.ID] {
			order = append(order, g)
		}
	}
	s.st.st.Groups = order
	for _, gl := range req.Groups {
		for i, id := range gl.Agents {
			if a := s.st.st.Agents[id]; a != nil {
				a.GroupID, a.Order = gl.ID, i
			} else if d := s.st.st.Locals[id]; d != nil {
				d.GroupID, d.Order = gl.ID, i
			} else if v := s.st.st.Virtuals[id]; v != nil {
				v.GroupID, v.Order = gl.ID, i
			}
		}
	}

	for _, a := range s.st.st.Agents {
		if !seenA[a.ID] {
			a.Order += 100000
		}
	}
	for _, d := range s.st.st.Locals {
		if !seenA[d.ID] {
			d.Order += 100000
		}
	}
	for _, v := range s.st.st.Virtuals {
		if !seenA[v.ID] && v.Special == "" {
			v.Order += 100000
		}
	}
	s.st.markDirty()
	writeJSON(w, map[string]bool{"ok": true})
}
