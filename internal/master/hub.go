package master

// Agent hub: registration, polls, commands and results.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"strings"
	"time"

	"coremon/internal/proto"
)

const maxJobLog = 20 << 20

func (s *Server) heartbeat() int { return s.st.st.Settings.HeartbeatSec }

func (s *Server) online(a *Agent, now int64) bool {
	return now-a.LastSeen < int64(3*s.heartbeat())
}

func readJSON(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, max)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		http.Error(w, "bad request: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) wake(agentID string) {
	ch := s.wakes[agentID]
	if ch == nil {
		return
	}
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (s *Server) enqueue(a *Agent, j *Job) *Job {
	j.ID = "j_" + randHex(8)
	j.AgentID = a.ID
	j.Status = JobQueued
	j.Created = time.Now().Unix()
	if j.Timeout <= 0 {
		j.Timeout = 600
	}
	s.st.addJob(j)
	s.wake(a.ID)
	return j
}

func jobAllowed(a *Agent, j *Job) bool {
	if j.Type == proto.CmdSetPins || j.Type == proto.CmdPing {
		return true
	}
	switch a.Status {
	case StatusActive:
		return true
	case StatusReportOnly:
		return j.Type != proto.CmdAction || readOnlyAction(j.Feature)
	}
	if j.Type == proto.CmdGuests {
		return false
	}
	return j.Type == proto.CmdUninstall
}

func readOnlyAction(feature string) bool { return feature == "apps" }

func (s *Server) lockIntake(a *Agent, locked bool) {
	if locked == a.ReportLock {
		return
	}
	a.ReportLock = locked
	s.st.markAgents()
	if !locked {
		s.audit.writeAgent("agent", "", "agent.report_unlocked", a, "report-only lock removed on the device; still report only until changes are allowed")
		return
	}
	detail := "already report only"
	if a.Status == StatusActive {
		a.Status = StatusReportOnly
		detail = "set to report only, " + plural(s.cancelQueued(a, "report only is locked on the device"), "queued job") + " cancelled"
		s.st.markDirty()
	}
	s.audit.writeAgent("agent", "", "agent.report_locked", a, "report-only locked on the device: "+detail)
}

func (s *Server) syncMode(a *Agent, actor string) *Job {
	if a.Status == StatusPending || a.Removing {
		return nil
	}
	want := a.Status == StatusReportOnly
	if a.ReportOnly == want || s.openJob(a.ID, proto.CmdSetMode, "") {
		return nil
	}
	p, _ := json.Marshal(proto.ModeParams{ReportOnly: want})
	return s.enqueue(a, &Job{Type: proto.CmdSetMode, Params: p, Actor: actor, Timeout: 60})
}

func (s *Server) cancelQueued(a *Agent, reason string) int {
	n := 0
	now := time.Now().Unix()
	for _, j := range s.st.st.Jobs {
		if j.AgentID == a.ID && j.Status == JobQueued && j.Type == proto.CmdAction {
			j.Status, j.Finished, j.Error = JobCancelled, now, "cancelled: "+reason
			n++
		}
	}
	if n > 0 {
		s.st.markJobs()
	}
	return n
}

func (s *Server) openJob(agentID, typ, feature string) bool {
	for i := len(s.st.st.Jobs) - 1; i >= 0; i-- {
		j := s.st.st.Jobs[i]
		if j.AgentID == agentID && j.Type == typ && j.Feature == feature && !j.done() {
			return true
		}
	}
	return false
}

func (s *Server) recentFailure(agentID, typ, feature string, d time.Duration) bool {
	cut := time.Now().Add(-d).Unix()
	for i := len(s.st.st.Jobs) - 1; i >= 0; i-- {
		j := s.st.st.Jobs[i]
		if j.Created < cut {
			break
		}
		if j.AgentID == agentID && j.Type == typ && j.Feature == feature && j.done() && j.Status != JobSuccess {
			return true
		}
	}
	return false
}

func (s *Server) recentDone(agentID, typ string, d time.Duration) bool {
	cut := time.Now().Add(-d).Unix()
	for i := len(s.st.st.Jobs) - 1; i >= 0; i-- {
		j := s.st.st.Jobs[i]
		if j.Created < cut {
			break
		}
		if j.AgentID == agentID && j.Type == typ && j.done() && (j.Status != JobCancelled || j.Started > 0) {
			return true
		}
	}
	return false
}

type apiError struct {
	code int
	msg  string
}

func (e *apiError) Error() string { return e.msg }

func (s *Server) enrollCore(req proto.EnrollRequest, ip, agentKey string) (*proto.EnrollResponse, error) {
	if agentKey == "" {
		return nil, &apiError{http.StatusBadRequest, "agent key missing"}
	}
	now := time.Now()

	if s.enrolls.over(ip, now) {
		s.enrolls.rejected(ip, now)
		return nil, &apiError{http.StatusTooManyRequests, "too many registration attempts; try again later"}
	}
	req.Facts = sanitizeFacts(req.Facts)
	req.CoreVersion = cleanText(req.CoreVersion, 32)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	h := sha256hex(strings.TrimSpace(req.Token))
	tok := s.st.st.Tokens[h]
	if tok == nil || now.Unix() > tok.Expires {
		if first, _ := s.enrolls.rejected(ip, now); first {
			s.audit.write("agent", ip, "enroll.rejected", cleanText(req.Facts.Hostname, 64), "invalid or expired token")
		}
		return nil, &apiError{http.StatusForbidden, "invalid or expired enrollment token"}
	}
	// The token is kept: it works once a place is free again.
	if len(s.st.st.Agents) >= maxAgentDevices {
		if first, earlier := s.limitLog.refused(now); first {
			s.limitRefusedLine(earlier)
			s.audit.write("agent", ip, "enroll.limit", cleanText(req.Facts.Hostname, 64), deviceLimitMsg)
		}
		return nil, &apiError{http.StatusConflict, deviceLimitMsg}
	}

	if ip != "" {
		for _, p := range s.st.st.Agents {
			if p.Status == StatusPending && p.EnrollIP == ip {
				if s.enrolls.noteWaiting(ip) {
					s.audit.write("agent", ip, "enroll.waiting", cleanText(req.Facts.Hostname, 64),
						"refused for now: "+p.Name+" from the same address is waiting for approval (approve or remove it first)")
				}
				return nil, &apiError{http.StatusTooManyRequests, "another device from this address is waiting for approval"}
			}
		}
		s.enrolls.clearWaiting(ip)
	}
	delete(s.st.st.Tokens, h)
	a := &Agent{
		EnrollIP:    ip,
		ID:          "a_" + randHex(8),
		Name:        cleanText(req.Facts.Hostname, maxSystemName),
		Status:      StatusPending,
		EnrolledAt:  time.Now().Unix(),
		LastSeen:    time.Now().Unix(),
		CoreVersion: req.CoreVersion,
		Facts:       req.Facts,
		Features:    []proto.FeatureInfo{},
		State:       map[string]json.RawMessage{},
		StateAt:     map[string]int64{},
		AgentKey:    agentKey,
	}
	resp := &proto.EnrollResponse{AgentID: a.ID, SigningKey: s.signingKeyB64}
	if tok.Note != "" && a.Name == "" {
		a.Name = tok.Note
	}
	a.Order = s.st.nextOrder("")
	s.st.st.Agents[a.ID] = a
	s.st.markDirty()
	s.audit.writeAgent("agent", ip, "agent.enrolled", a, fmt.Sprintf("token %s…", tok.Prefix))
	return resp, nil
}

func (s *Server) flushEnrolls(now time.Time) {
	s.limitRefusedLine(s.limitLog.flush(now))
	for ip, n := range s.enrolls.flush(now) {
		s.audit.write("agent", ip, "enroll.rejected", "", fmt.Sprintf("%s from this address in %d minutes", plural(n, "more rejected registration attempt"), int(enrollWindow/time.Minute)))
	}
}

func (s *Server) pollCore(ctx context.Context, agentID string, req proto.PollRequest) (*proto.PollResponse, error) {
	s.st.mu.Lock()
	a := s.st.st.Agents[agentID]
	if a == nil {
		s.st.mu.Unlock()
		return nil, &apiError{http.StatusUnauthorized, "unauthorized"}
	}
	now := time.Now().Unix()
	a.LastSeen = now
	a.CoreVersion = cleanText(req.CoreVersion, 32)
	a.Protocol = req.Protocol
	if len(req.Running) > 256 {
		req.Running = req.Running[:256]
	}
	if a.DesiredCore != "" && a.DesiredCore == a.CoreVersion {
		a.DesiredCore = ""
	}

	a.Pins = [2]string{clip(req.Pins[0], 256), clip(req.Pins[1], 256)}
	a.PinsAt = now
	if s.belowMin(a) {
		f := sanitizeFacts(proto.Facts{OS: req.Facts.OS, Arch: req.Facts.Arch})
		a.Facts.OS, a.Facts.Arch = f.OS, f.Arch
	} else {
		a.Facts = sanitizeFacts(req.Facts)
		if a.setBoot(now) {
			s.noteReboot(a.ID, time.Unix(now, 0))
			s.wantCheck(a.ID)
			go s.schedulerTick()
		}

		a.Features = sanitizeFeatures(req.Features)
		if a.Features == nil {
			a.Features = []proto.FeatureInfo{}
		}
		a.ReportOnly = req.ReportOnly
		s.lockIntake(a, req.ReportLocked)
		if a.ConsoleOff != req.ConsoleDisabled || a.RebootOff != req.RebootDisabled {
			a.ConsoleOff, a.RebootOff = req.ConsoleDisabled, req.RebootDisabled
			s.st.markAgents()
		}
		s.syncMode(a, "scheduler")
		if req.Probe != nil {
			s.probeIntake(a, req.Probe, time.Now())
			s.probeSync(a, time.Now())
		}
		s.metricIntake(a, req.Metrics, time.Now())
		s.guestIntake(a, req.Guests, time.Now())
		s.healthIntake(a, req.Health, time.Now())
		s.lldpIntake(a, req.LLDP, time.Now())
	}
	s.syncPins(a, "scheduler")

	running := map[string]bool{}
	for _, id := range req.Running {
		running[id] = true
	}
	for _, j := range s.st.st.Jobs {
		if j.AgentID == a.ID && j.Status == JobRunning && !running[j.ID] && now-j.Started > 45 {
			if j.Type == proto.CmdCoreUpdate && j.Artifact != nil && a.CoreVersion == j.Artifact.Version {
				j.Status, j.Finished = JobSuccess, now
				continue
			}
			j.Status, j.Finished, j.Error = JobFailed, now, "agent lost this command (restarted?)"
		}
	}
	s.st.markAgents()
	s.st.markJobs()
	ch := s.wakes[a.ID]
	if ch == nil {
		ch = make(chan struct{}, 1)
		s.wakes[a.ID] = ch
	}
	hb := s.heartbeat()

	if s.polls == nil {
		s.polls = map[string]chan struct{}{}
	}
	if old := s.polls[agentID]; old != nil {
		close(old)
	}
	mine := make(chan struct{})
	s.polls[agentID] = mine
	s.st.mu.Unlock()
	defer func() {
		s.st.mu.Lock()
		if s.polls[agentID] == mine {
			delete(s.polls, agentID)
		}
		s.st.mu.Unlock()
	}()

	deadline := time.NewTimer(time.Duration(hb) * time.Second)
	defer deadline.Stop()
	for {
		s.st.mu.Lock()
		cmds := s.takeCommands(agentID, connKeyOf(ctx))
		held := len(cmds) == 0 && s.keyJobHeld(agentID, connKeyOf(ctx))
		var want map[string]int64
		if a := s.st.st.Agents[agentID]; a != nil {
			want = s.healthWant(a)
		}
		lldp := !s.st.st.Settings.LLDPOff
		s.st.mu.Unlock()
		if len(cmds) > 0 || held || (req.Health != nil && !maps.Equal(want, req.Health.Asked)) || (req.LLDP != nil && req.LLDP.On != lldp) {
			// Held: answer now, so the agent polls again with the new key.
			return &proto.PollResponse{Commands: cmds, Heartbeat: hb, Health: want, LLDP: lldp}, nil
		}
		select {
		case <-ch:
		case <-mine:
			return &proto.PollResponse{Commands: []proto.Command{}, Heartbeat: hb, Health: want, LLDP: lldp}, nil
		case <-deadline.C:
			return &proto.PollResponse{Commands: []proto.Command{}, Heartbeat: hb, Health: want, LLDP: lldp}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

type connKeyCtx struct{}

func connKeyOf(ctx context.Context) string {
	k, _ := ctx.Value(connKeyCtx{}).(string)
	return k
}

// A master keys job that drops the key this poll was opened with would be
// refused by the agent; it waits for the next poll, made with the new key.
func dropsConnKey(j *Job, conn string) bool {
	if j.Type != proto.CmdSetPins || conn == "" {
		return false
	}
	var p proto.PinParams
	if json.Unmarshal(j.Params, &p) != nil {
		return false
	}
	return p.Pins[0] != conn && p.Pins[1] != conn
}

func (s *Server) keyJobHeld(agentID, conn string) bool {
	for _, j := range s.st.st.Jobs {
		if j.AgentID == agentID && j.Status == JobQueued && j.NotBefore <= time.Now().UnixMilli() && dropsConnKey(j, conn) {
			return true
		}
	}
	return false
}

func (s *Server) takeCommands(agentID string, conn ...string) []proto.Command {
	a := s.st.st.Agents[agentID]
	if a == nil {
		return nil
	}
	var out []proto.Command
	now, nowMs := time.Now().Unix(), time.Now().UnixMilli()
	for _, j := range s.st.st.Jobs {
		if j.AgentID != agentID || j.Status != JobQueued {
			continue
		}
		if !jobAllowed(a, j) || (s.belowMin(a) && !upgradeOnlyJob(j.Type)) {
			continue
		}
		if j.NotBefore > nowMs || (len(conn) > 0 && dropsConnKey(j, conn[0])) {
			continue
		}
		j.Status, j.Started = JobRunning, now
		params := j.Params
		if j.Type == proto.CmdProbeList {
			// Built when sent, so it is the current list; not kept in the job.
			params, _ = json.Marshal(s.probeList(a.ID))
		}
		out = append(out, proto.Command{
			ID: j.ID, Type: j.Type, Feature: j.Feature, Action: j.Action,
			Params: params, Artifact: j.Artifact, Timeout: j.Timeout,
		})
	}
	if len(out) > 0 {
		s.st.markJobs()
	}
	return append(out, s.consoleTake(a, now)...)
}

func (s *Server) outputCore(agentID string, req proto.OutputBatch) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.st.st.Agents[agentID]
	if a == nil {
		return
	}
	upgradeOnly := s.belowMin(a)
	for _, it := range req.Items {
		if s.consoleOutput(agentID, it.CommandID, it.Data) {
			continue
		}
		j := s.st.jobByID(it.CommandID)
		if j == nil || j.AgentID != agentID || j.Status != JobRunning || j.LogSize >= maxJobLog {
			continue
		}
		if upgradeOnly && !upgradeOnlyJob(j.Type) {
			continue
		}
		data := cleanLog(it.Data)
		if j.LogSize+int64(len(data)) > maxJobLog {
			data = clip(data, int(maxJobLog-j.LogSize)) + "\n[log truncated]\n"
		}
		f, err := os.OpenFile(s.st.jobLogPath(j.ID), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			continue
		}
		n, _ := f.WriteString(data)
		f.Close()
		j.LogSize += int64(n)
	}
}

func (s *Server) resultCore(agentID string, res proto.Result, ip string) {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.st.st.Agents[agentID]
	if a != nil && s.consoleResult(a.ID, res) {
		return
	}
	j := s.st.jobByID(res.CommandID)
	if a == nil || j == nil || j.AgentID != a.ID || j.done() {
		return
	}
	now := time.Now().Unix()
	j.Finished = now
	if s.belowMin(a) && !upgradeOnlyJob(j.Type) {
		j.Status, j.Error = JobFailed, "result discarded: the agent is older than the lowest allowed version"
		s.st.markJobs()
		return
	}
	if res.OK {
		j.Status = JobSuccess
	} else {
		j.Status, j.Error = JobFailed, clip(cleanLog(res.Error), maxResultErrLen)
	}
	switch {
	case j.Type == proto.CmdAction && len(res.Data) > 0:
		var d struct {
			State  json.RawMessage            `json:"state"`
			States map[string]json.RawMessage `json:"states"`
		}
		if json.Unmarshal(res.Data, &d) == nil && len(d.State) > 0 && string(d.State) != "null" {
			state, err := checkState(j.Feature, d.State)
			if err != nil {
				j.Status, j.Error = JobFailed, "result refused by the master: "+err.Error()
				break
			}
			a.State[j.Feature] = state
			a.StateAt[j.Feature] = now
			if j.Feature == "updates" {
				s.noteUpdates(a.ID, state, time.Unix(now, 0))
			}
		}
		for feat, raw := range d.States {
			if !extraStates[feat] || feat == j.Feature || len(raw) == 0 || string(raw) == "null" {
				continue
			}
			state, err := checkState(feat, raw)
			if err != nil {
				note := "application list refused by the master: " + err.Error()
				if j.Error == "" {
					j.Error = note
				} else {
					j.Error += "; " + note
				}
				log.Printf("agent %s: %s", a.Name, note)
				continue
			}
			a.State[feat] = state
			a.StateAt[feat] = now
			if feat == "updates" {
				s.noteUpdates(a.ID, state, time.Unix(now, 0))
			}
		}
		if _, ok := a.StateAt["apps"]; ok && a.StateAt["apps"] == now {
			s.kickVulns()
		}
	case j.Type == proto.CmdPing:
		s.pingAnswered(j, res)
	case j.Type == proto.CmdGuests:
		s.guestsAnswered(a, j, res, time.Unix(now, 0))
	case j.Type == proto.CmdUnitLog || j.Type == proto.CmdNetPing || j.Type == proto.CmdUPSList:
		s.unitLogAnswered(j, res)
	case j.Type == proto.CmdPortScan:
		s.portScanAnswered(a, j, res)
	case (j.Type == proto.CmdProbeList || j.Type == proto.CmdProbeClear) && res.OK:
		var ack proto.ProbeAck
		json.Unmarshal(res.Data, &ack)
		a.ProbeCap, a.ProbeVer, a.ProbeAt = true, clip(ack.Version, 64), now
		if j.Type == proto.CmdProbeClear {
			a.ProbeVer = ""
		}
	case j.Type == proto.CmdCoreUpdate && !res.OK:
		a.DesiredCore = ""
	case j.Type == proto.CmdUninstall && res.OK:
		s.audit.writeAgent("agent", ip, "agent.uninstalled", a, "")
		delete(s.st.st.Agents, a.ID)
		s.dropHistory(a.ID)
		delete(s.wakes, a.ID)
		s.dropVia(a.ID)
		s.markChecks()
		s.probeSyncAll(time.Unix(now, 0))
		s.kickVulns()
		s.st.markDirty()
	}
	s.st.markJobs()
	s.st.markAgents()
}

func writeAPIError(w http.ResponseWriter, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		http.Error(w, ae.msg, ae.code)
		return
	}
	http.Error(w, err.Error(), http.StatusBadRequest)
}

func (s *Server) serveArtifact(w http.ResponseWriter, r *http.Request, e *artifactEntry) {
	if e == nil {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(e.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", fmt.Sprint(e.Size))
	w.Header().Set("X-Checksum-Sha256", e.SHA256)
	io.Copy(w, f)
}

func (s *Server) handlePublicAgent(w http.ResponseWriter, r *http.Request) {
	goos, arch, ok := strings.Cut(r.PathValue("plat"), "-")
	if !ok {
		http.NotFound(w, r)
		return
	}
	s.serveArtifact(w, r, s.repo.find("core", s.repo.coreLatest(), goos, arch))
}

func (s *Server) requestCore(a *Agent, version, actor string) *Job {
	if (a.Status != StatusActive && a.Status != StatusReportOnly) || a.Removing || !s.online(a, time.Now().Unix()) || s.openJob(a.ID, proto.CmdCoreUpdate, "") {
		return nil
	}
	if a.CoreVersion != "" && !versionLess(a.CoreVersion, version) {
		return nil // only ever upward
	}
	goos, arch := a.Facts.OS, a.Facts.Arch
	if goos == "" {
		goos = "linux"
	}
	e := s.repo.find("core", version, goos, arch)
	if e == nil {
		return nil
	}
	art := e.Artifact
	return s.enqueueAt(a, &Job{Type: proto.CmdCoreUpdate, Artifact: &art, Actor: actor, Timeout: 900}, s.coreBurst.at(time.Now()))
}

func (s *Server) schedulerLoop(stop <-chan struct{}) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		s.schedulerTick()
		s.flushEnrolls(time.Now())
		s.sess.sweep()
		s.renewCertIfDue(time.Now())
		s.renewTicketKeys(time.Now())
		if due := s.nextPurgeAt(); !time.Now().Before(due) {
			s.purge()
			s.setNextPurge(nextFullHour(time.Now()))
		}
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

const purgeMinNotice = 3 * time.Minute

func nextFullHour(t time.Time) time.Time { return t.Truncate(time.Hour).Add(time.Hour) }

func purgeAfterChange(now time.Time) time.Time {
	n := nextFullHour(now)
	if n.Sub(now) < purgeMinNotice {
		n = n.Add(time.Hour)
	}
	return n
}

func (s *Server) nextPurgeAt() time.Time {
	s.purgeMu.Lock()
	defer s.purgeMu.Unlock()
	if s.nextPurge.IsZero() {
		s.nextPurge = nextFullHour(time.Now())
	}
	return s.nextPurge
}

func (s *Server) setNextPurge(t time.Time) {
	s.purgeMu.Lock()
	s.nextPurge = t
	s.purgeMu.Unlock()
}

func (s *Server) schedulerTick() {
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	nowU := time.Now().Unix()
	s.maintExpire(time.Now())
	interval := int64(s.st.st.Settings.CheckIntervalHours) * 3600
	round := nowU-s.st.st.CheckRoundAt >= interval
	if round {
		s.st.st.CheckRoundAt = nowU
		s.st.markAgents()
	}
	var checks []spreadJob

	for _, a := range s.st.st.Agents {
		if a.Removing || !s.online(a, nowU) {
			continue
		}
		if !s.recentFailure(a.ID, proto.CmdSetPins, "", 2*time.Minute) {
			s.syncPins(a, "scheduler")
		}
		if a.Status == StatusPending {
			continue
		}

		// Not again within 10 minutes of the last one, also after a success:
		// the agent restarts and only then reports its new version.
		if a.DesiredCore != "" && a.CoreVersion != a.DesiredCore &&
			!s.recentDone(a.ID, proto.CmdCoreUpdate, 10*time.Minute) {
			s.requestCore(a, a.DesiredCore, "scheduler")
		}
		if s.belowMin(a) {
			continue
		}
		if !s.recentFailure(a.ID, proto.CmdSetMode, "", 2*time.Minute) {
			s.syncMode(a, "scheduler")
		}
		if a.Status != StatusActive || a.Maint != nil {
			continue
		}

		first := len(a.StateAt) == 0 && !s.firstCheck[a.ID]
		if s.coreUpdating(a, nowU) {
			if round || first {
				s.wantCheck(a.ID)
			}
			continue
		}
		if s.bootCheck[a.ID] {
			first = true
			delete(s.bootCheck, a.ID)
		}
		for i := range a.Features {
			f := &a.Features[i]
			spec := f.Action("check")
			if spec == nil || !(round || first) {
				continue
			}
			if s.openJob(a.ID, proto.CmdAction, f.Name) || s.recentFailure(a.ID, proto.CmdAction, f.Name, 15*time.Minute) {
				continue
			}
			checks = append(checks, spreadJob{a, &Job{Type: proto.CmdAction, Feature: f.Name, Action: "check", Params: json.RawMessage("{}"), Actor: "scheduler", Timeout: spec.Timeout}})
			if first {
				if s.firstCheck == nil {
					s.firstCheck = map[string]bool{}
				}
				s.firstCheck[a.ID] = true
			}
		}
	}
	s.enqueueSpread(checks)
	s.probeSyncAll(time.Now())

	for _, j := range s.st.st.Jobs {
		switch {
		case s.updateLost(j, nowU):
			j.Status, j.Finished, j.Error = JobCancelled, nowU, "device is offline"
			s.st.markJobs()
		case j.Status == JobRunning && nowU > j.Started+int64(j.Timeout)+120:
			j.Status, j.Finished, j.Error = JobTimeout, nowU, "no result from agent within timeout"
			s.st.markJobs()
		case j.Status == JobQueued && nowU > j.Created+7*24*3600:
			j.Status, j.Finished, j.Error = JobFailed, nowU, "expired: agent never picked it up"
			s.st.markJobs()
		}
	}

	for h, t := range s.st.st.Tokens {
		if nowU > t.Expires {
			delete(s.st.st.Tokens, h)
			s.st.markDirty()
		}
	}
}

func (s *Server) wantCheck(id string) {
	if s.bootCheck == nil {
		s.bootCheck = map[string]bool{}
	}
	s.bootCheck[id] = true
}

// coreUpdating reports that the agent is about to restart for an update,
// which would cut off a check sent now.
func (s *Server) coreUpdating(a *Agent, now int64) bool {
	for i := len(s.st.st.Jobs) - 1; i >= 0; i-- {
		j := s.st.st.Jobs[i]
		if j.AgentID == a.ID && j.Type == proto.CmdCoreUpdate {
			return !j.done() || (j.Status == JobSuccess && now-j.Finished < 60 && a.DesiredCore != "" && a.CoreVersion != a.DesiredCore)
		}
	}
	return false
}

const updateOffline = 5 * 60 // seconds without contact that end an agent update under way

// updateLost reports an open agent update of a device that is gone: at once
// when it was never picked up, else after updateOffline, as the agent
// restarts during an update. DesiredCore stays, so it is requested again
// when the device is back.
func (s *Server) updateLost(j *Job, now int64) bool {
	if j.Type != proto.CmdCoreUpdate || j.done() || now-s.started < updateOffline {
		return false // after a start of the master the agents first have to call in
	}
	a := s.st.st.Agents[j.AgentID]
	if a == nil || s.online(a, now) {
		return false
	}
	return j.Status == JobQueued || now-a.LastSeen >= updateOffline
}

func retentionCutoff(t time.Time, days int) int64 {
	return t.Add(-time.Duration(days) * 24 * time.Hour).Unix()
}

func (s *Server) purgePreview(days int, at time.Time) (cutoff int64, audit, conn, jobs int) {
	cutoff = retentionCutoff(at, days)
	s.st.mu.Lock()
	for _, j := range s.st.st.Jobs {
		end := j.Finished
		if end == 0 {
			end = j.Created
		}
		if j.done() && end < cutoff {
			jobs++
		}
	}
	s.st.mu.Unlock()
	return cutoff, s.audit.countOlder(cutoff), s.conn.countOlder(cutoff), jobs
}

func (s *Server) purge() {
	s.st.mu.Lock()
	days := s.st.st.Settings.RetentionDays
	cutoff := retentionCutoff(time.Now(), days)
	jobs := s.st.purgeJobs(cutoff)
	histDays := s.st.st.Settings.CheckHistDays
	s.st.mu.Unlock()
	if n := s.purgeHistory(histDays, time.Now()); n > 0 {
		log.Printf("check history (%d days): removed %d day(s)", histDays, n)
	}
	entries, err := s.audit.purge(cutoff)
	if err != nil {
		log.Printf("audit purge: %v", err)
	}
	if _, err := s.conn.purge(cutoff); err != nil {
		log.Printf("connectivity purge: %v", err)
	}
	if jobs > 0 || entries > 0 {
		log.Printf("retention (%d days): removed %d job(s) and %d audit entries", days, jobs, entries)
	}
}
