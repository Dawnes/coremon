package master

// Failed systemd services of an agent device: an admin can ignore one (it
// then no longer makes the device a Problem) and ask the agent for its status
// and last log lines (CmdUnitLog). The lines go straight to the popup that
// asked: the master does not store them; the audit log records the request.

import (
	"encoding/json"
	"net/http"
	"slices"
	"time"

	"coremon/internal/proto"
)

const (
	unitLogWait     = 30 * time.Second
	maxIgnoredUnits = 100
	maxUnitLogText  = 40 << 10
)

// handleUnitIgnore: POST /api/ui/agents/{id}/units/ignore {unit, ignore}.
// Ignoring needs the unit to be failed now; watching again works for any
// ignored unit.
func (s *Server) handleUnitIgnore(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Unit   string `json:"unit"`
		Ignore bool   `json:"ignore"`
	}
	if !readJSON(w, r, &req, 1024) {
		return
	}
	unit := cleanText(req.Unit, 128)
	s.st.mu.Lock()
	defer s.st.mu.Unlock()
	a := s.agentOr404(w, r)
	if a == nil {
		return
	}
	has := slices.Contains(a.IgnoredUnits, unit)
	switch {
	case unit == "":
		http.Error(w, "no service given", http.StatusBadRequest)
		return
	case req.Ignore && !has:
		if h := a.Facts.Health; h == nil || !slices.Contains(h.Failed, unit) {
			http.Error(w, unit+" is not a failed service of this device now", http.StatusConflict)
			return
		}
		if len(a.IgnoredUnits) >= maxIgnoredUnits {
			http.Error(w, "at most 100 ignored services per device", http.StatusConflict)
			return
		}
		a.IgnoredUnits = append(a.IgnoredUnits, unit)
		s.audit.writeAgent(actor(r), clientIP(r), "agent.unit_ignored", a, unit)
	case !req.Ignore && has:
		a.IgnoredUnits = slices.DeleteFunc(a.IgnoredUnits, func(x string) bool { return x == unit })
		s.audit.writeAgent(actor(r), clientIP(r), "agent.unit_watched", a, unit)
	}
	s.st.markDirty()
	writeJSON(w, map[string]any{"ignored_units": a.IgnoredUnits})
}

// handleUnitLog: POST /api/ui/agents/{id}/units/log {unit}: asks the agent
// for the unit's status and last log lines and answers with them.
func (s *Server) handleUnitLog(w http.ResponseWriter, r *http.Request) {
	var req proto.UnitLogParams
	if !readJSON(w, r, &req, 1024) {
		return
	}
	unit := cleanText(req.Unit, 128)
	s.st.mu.Lock()
	a := s.agentOr404(w, r)
	if a == nil {
		s.st.mu.Unlock()
		return
	}
	if a.Status == StatusPending || a.Removing || s.belowMin(a) || !s.online(a, time.Now().Unix()) {
		s.st.mu.Unlock()
		http.Error(w, "this device cannot be asked now: its agent is not connected", http.StatusConflict)
		return
	}
	if h := a.Facts.Health; unit == "" || h == nil || !slices.Contains(h.Failed, unit) {
		s.st.mu.Unlock()
		http.Error(w, unit+" is not a failed service of this device now", http.StatusConflict)
		return
	}
	if s.openJobOf(a.ID, proto.CmdUnitLog) != nil {
		s.st.mu.Unlock()
		http.Error(w, "a log request to this device is already running", http.StatusConflict)
		return
	}
	params, _ := json.Marshal(proto.UnitLogParams{Unit: unit})
	j := s.enqueue(a, &Job{Type: proto.CmdUnitLog, Params: params, Actor: actor(r), Timeout: int(unitLogWait / time.Second)})
	ch := make(chan proto.Result, 1)
	if s.pings == nil {
		s.pings = map[string]chan proto.Result{}
	}
	s.pings[j.ID] = ch
	s.audit.writeAgent(actor(r), clientIP(r), "agent.unit_log", a, unit)
	s.st.mu.Unlock()

	timer := time.NewTimer(unitLogWait)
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
	delete(s.pings, j.ID)
	if !answered && !j.done() {
		j.Status, j.Finished, j.Error = JobCancelled, time.Now().Unix(), "no answer within 30 s"
		s.st.markJobs()
	}
	s.st.mu.Unlock()
	switch {
	case r.Context().Err() != nil:
		return
	case !answered:
		http.Error(w, "the agent did not answer within 30 s", http.StatusGatewayTimeout)
		return
	case !res.OK:
		http.Error(w, clip(res.Error, 300), http.StatusBadGateway)
		return
	}
	var l proto.UnitLog
	if err := json.Unmarshal(res.Data, &l); err != nil {
		http.Error(w, "the agent sent no readable answer", http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"unit": unit, "status": clip(cleanLog(l.Status), maxUnitLogText),
		"log": clip(cleanLog(l.Log), maxUnitLogText), "lines": l.Lines, "at": time.Now().Unix()})
}

// unitLogAnswered hands a CmdUnitLog result to the request that waits for
// it; nothing of it is kept. Caller holds s.st.mu.
func (s *Server) unitLogAnswered(j *Job, res proto.Result) {
	if ch := s.pings[j.ID]; ch != nil {
		select {
		case ch <- res:
		default:
		}
	}
}
